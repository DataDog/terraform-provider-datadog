package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const hcpTerraformMappingVisibilityTimeout = 30 * time.Second

var (
	_ resource.ResourceWithConfigure   = &hcpTerraformIdentityMappingResource{}
	_ resource.ResourceWithImportState = &hcpTerraformIdentityMappingResource{}
)

type hcpTerraformIdentityMappingResource struct {
	Api  *datadogV2.CloudAuthenticationApi
	Auth context.Context
}

type hcpTerraformIdentityMappingModel struct {
	ID                types.String `tfsdk:"id"`
	AccountIdentifier types.String `tfsdk:"account_identifier"`
	AccountUUID       types.String `tfsdk:"account_uuid"`
	Audience          types.String `tfsdk:"audience"`
	IssuerURL         types.String `tfsdk:"issuer_url"`
	SubPattern        types.String `tfsdk:"sub_pattern"`
}

func NewHcpTerraformIdentityMappingResource() resource.Resource {
	return &hcpTerraformIdentityMappingResource{}
}

func (r *hcpTerraformIdentityMappingResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "hcp_terraform_identity_mapping"
}

func (r *hcpTerraformIdentityMappingResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides an HCP Terraform Workload Identity Federation (WIF) identity mapping (called a persona mapping in the Datadog API). The mapping allows an HCP Terraform workspace run or module test run whose workload identity token matches `issuer_url` and `sub_pattern` to authenticate as the Datadog user or service account identified by `account_identifier`. The identity creating the mapping must have every permission assigned to the target identity. Creating the initial mapping requires credentials with the Workload Identity Federation write permission; a provider already using HCP Terraform dynamic credentials cannot bootstrap its own mapping. Mappings cannot be updated; changing any configured attribute replaces the mapping. If the mapping being replaced authenticates the current HCP Terraform workspace, plan for temporary interruption or create a non-overlapping mapping first. This resource uses a preview API and is subject to change.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"account_identifier": schema.StringAttribute{
				Description: "The email or handle of the Datadog user or service account that the HCP Terraform workload authenticates as. For a Terraform-managed service account, prefer the stable UUID exported by `datadog_service_account.id`; Datadog accepts it as the service account identifier. Datadog normalizes an email to the account's handle, so the handle form is the only value that survives `terraform import` unchanged — importing a mapping configured by email produces a diff on this attribute, which forces replacement.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"account_uuid": schema.StringAttribute{
				Description: "The UUID of the Datadog user or service account resolved from `account_identifier`.",
				Computed:    true,
			},
			"audience": schema.StringAttribute{
				Description: "The Datadog-computed audience (`datadog/<organization UUID>`) to configure as `TFC_WORKLOAD_IDENTITY_AUDIENCE_DATADOG` in HCP Terraform.",
				Computed:    true,
			},
			"issuer_url": schema.StringAttribute{
				Description: "The HCP Terraform workload identity token issuer URL. Must be `https://app.terraform.io` for HCP Terraform US or `https://app.eu.terraform.io` for HCP Terraform EU.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(
						string(datadogV2.TERRAFORMCLOUDAUTHISSUERURL_US),
						string(datadogV2.TERRAFORMCLOUDAUTHISSUERURL_EU),
					),
				},
			},
			"sub_pattern": schema.StringAttribute{
				Description: "The pattern matched against the `sub` claim of HCP Terraform workload identity tokens. Use `organization:<org>:project:<project>:workspace:<workspace>:run_phase:<plan|apply>` for workspace runs, or `organization:<org>:module:<module>:operation:test_run` for module test runs. Segments are HCP Terraform names, not IDs; any segment except the organization may be `*`.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

func (r *hcpTerraformIdentityMappingResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}

	providerData, ok := request.ProviderData.(*FrameworkProvider)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *FrameworkProvider, got: %T. Please report this issue to the provider developers.", request.ProviderData),
		)
		return
	}

	r.Api = providerData.DatadogApiInstances.GetCloudAuthenticationApiV2()
	r.Auth = providerData.Auth
}

func (r *hcpTerraformIdentityMappingResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *hcpTerraformIdentityMappingResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state hcpTerraformIdentityMappingModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	issuerURL, err := datadogV2.NewTerraformCloudAuthIssuerURLFromValue(state.IssuerURL.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Invalid issuer_url", err.Error())
		return
	}

	attributes := datadogV2.NewTerraformCloudAuthPersonaMappingCreateAttributes(
		state.AccountIdentifier.ValueString(),
		*issuerURL,
		state.SubPattern.ValueString(),
	)
	data := datadogV2.NewTerraformCloudAuthPersonaMappingCreateData(
		*attributes,
		datadogV2.TERRAFORMCLOUDAUTHPERSONAMAPPINGTYPE_TERRAFORM_CLOUD_AUTH_CONFIG,
	)
	body := datadogV2.NewTerraformCloudAuthPersonaMappingCreateRequest(*data)

	apiResponse, httpResponse, err := r.Api.CreateTerraformCloudAuthPersonaMapping(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(
			utils.TranslateClientError(err, httpResponse, "error creating HCP Terraform identity mapping"),
			"Error creating HCP Terraform identity mapping",
		))
		return
	}
	unparsedErr := utils.CheckForUnparsed(apiResponse)
	createdData := apiResponse.GetData()
	mappingID := createdData.GetId()
	if unparsedErr == nil {
		r.updateState(&state, &apiResponse)
	} else if mappingID != "" {
		// Preserve enough state to track and destroy a mapping when the SDK can
		// still expose its ID from an otherwise unparsed preview response.
		state.ID = types.StringValue(mappingID)
		createdAttributes := createdData.GetAttributes()
		if accountUUID := createdAttributes.GetAccountUuid(); accountUUID != "" {
			state.AccountUUID = types.StringValue(accountUUID)
		}
		if audience, ok := createdAttributes.GetAudienceOk(); ok && audience != nil {
			state.Audience = types.StringValue(*audience)
		}
	}
	if mappingID != "" {
		response.Diagnostics.Append(response.State.Set(ctx, &state)...)
	}
	if response.Diagnostics.HasError() {
		return
	}
	if unparsedErr != nil {
		response.Diagnostics.AddError("response contains unparsed object", unparsedErr.Error())
		return
	}
	if mappingID == "" {
		response.Diagnostics.AddError("response contains no mapping ID", "The API created an HCP Terraform identity mapping but returned an empty ID, so Terraform cannot track it.")
		return
	}

	apiResponse, httpResponse, err = r.readWithRetry(ctx, mappingID)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(
			utils.TranslateClientError(err, httpResponse, "error waiting for HCP Terraform identity mapping to become visible"), "",
		))
		return
	}
	if err := utils.CheckForUnparsed(apiResponse); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	r.updateState(&state, &apiResponse)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *hcpTerraformIdentityMappingResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state hcpTerraformIdentityMappingModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.readWithRetry(ctx, state.ID.ValueString())
	if err != nil {
		if ctx.Err() == nil && httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(
			utils.TranslateClientError(err, httpResponse, "error retrieving HCP Terraform identity mapping"), "",
		))
		return
	}
	if err := utils.CheckForUnparsed(apiResponse); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	r.updateState(&state, &apiResponse)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *hcpTerraformIdentityMappingResource) readWithRetry(ctx context.Context, id string) (datadogV2.TerraformCloudAuthPersonaMappingResponse, *http.Response, error) {
	return readCloudAuthMappingWithRetry(ctx, hcpTerraformMappingVisibilityTimeout, func() (datadogV2.TerraformCloudAuthPersonaMappingResponse, *http.Response, error) {
		return r.Api.GetTerraformCloudAuthPersonaMapping(r.Auth, id)
	})
}

func (r *hcpTerraformIdentityMappingResource) Update(_ context.Context, _ resource.UpdateRequest, response *resource.UpdateResponse) {
	response.Diagnostics.AddError("Update not supported", "HCP Terraform identity mappings cannot be updated; changing any configured attribute replaces the mapping.")
}

func (r *hcpTerraformIdentityMappingResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state hcpTerraformIdentityMappingModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResponse, err := r.Api.DeleteTerraformCloudAuthPersonaMapping(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(
			utils.TranslateClientError(err, httpResponse, "error deleting HCP Terraform identity mapping"), "",
		))
	}
}

func (r *hcpTerraformIdentityMappingResource) updateState(state *hcpTerraformIdentityMappingModel, apiResponse *datadogV2.TerraformCloudAuthPersonaMappingResponse) {
	data := apiResponse.GetData()
	attributes := data.GetAttributes()

	state.ID = types.StringValue(data.GetId())
	state.AccountUUID = types.StringValue(attributes.GetAccountUuid())
	state.SubPattern = types.StringValue(attributes.GetSubPattern())

	if issuerURL, ok := attributes.GetIssuerUrlOk(); ok && issuerURL != nil && *issuerURL != "" {
		state.IssuerURL = types.StringValue(*issuerURL)
	} else {
		state.IssuerURL = types.StringNull()
	}

	if audience, ok := attributes.GetAudienceOk(); ok && audience != nil {
		state.Audience = types.StringValue(*audience)
	} else {
		state.Audience = types.StringNull()
	}

	// The API normalizes an email identifier to the resolved handle. Preserve the
	// configured value to prevent an inconsistent-apply error or perpetual
	// replacement; imports start with no value.
	if state.AccountIdentifier.IsNull() || state.AccountIdentifier.IsUnknown() {
		state.AccountIdentifier = types.StringValue(attributes.GetAccountIdentifier())
	}
}
