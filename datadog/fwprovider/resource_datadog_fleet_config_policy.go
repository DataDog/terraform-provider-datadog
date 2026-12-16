package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &fleetConfigPolicyResource{}
	_ resource.ResourceWithImportState = &fleetConfigPolicyResource{}
)

type fleetConfigPolicyResource struct {
	Api  fleetConfigPoliciesAPI
	Auth context.Context
}

func NewFleetConfigPolicyResource() resource.Resource {
	return &fleetConfigPolicyResource{}
}

func (r *fleetConfigPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	providerData, ok := request.ProviderData.(*FrameworkProvider)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *FrameworkProvider, got %T. Please report this issue to the provider developers.", request.ProviderData),
		)
		return
	}
	r.Api = providerData.DatadogApiInstances.GetFleetAutomationApiV2()
	r.Auth = providerData.Auth
}

func (r *fleetConfigPolicyResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "fleet_config_policy"
}

func (r *fleetConfigPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Fleet Automation configuration policy. Configuration policy endpoints are in Preview and require an application key with both the `fleet_policies_write` and `hosts_read` permissions. For secret values in `config_operations`, use external `ENC[...]` secret handles so secrets remain outside Terraform state.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Description: "Non-empty human-readable name for the configuration policy.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					fleetConfigPolicyNonBlankValidator{},
				},
			},
			"description": schema.StringAttribute{
				Description: "Description of the configuration policy. Defaults to an empty string when omitted.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"status": schema.StringAttribute{
				Description: "Lifecycle status of the configuration policy. Valid values are `active` and `inactive`. Defaults to `active`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(fleetConfigPolicyDefaultStatus),
				Validators:  []validator.String{stringvalidator.OneOf("active", "inactive")},
			},
			"query": schema.StringAttribute{
				Description: "Fleet host filter query. An empty string matches all hosts. Defaults to an empty string when omitted.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"tags": schema.SetAttribute{
				Description: "Policy metadata tags, separate from Agent configuration tags inside `config_operations`. Defaults to an empty set when omitted.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
			},
			"config_operations": schema.StringAttribute{
				Description: "JSON-encoded non-empty array of installer file operations (`delete`, `merge-patch`, or `jq`). Each `file_path` must be a canonical POSIX path starting with `/` relative to the Agent configuration directory (for example `/datadog.yaml`). Use external `ENC[...]` handles for secrets; `SEC[...]` and `RES[...]` references are rejected.",
				Required:    true,
				CustomType:  jsontypes.NormalizedType{},
				Validators:  []validator.String{fleetConfigOperationsValidator{}},
			},
			"target_packages": schema.ListNestedAttribute{
				Description: "Target APM packages (`datadog-apm*`) to manage alongside the configuration operations. Do not include `datadog-apm-inject`; Datadog automatically appends the latest available injector when any `datadog-apm-library*` package is configured and exposes the full list in `resolved_target_packages`.",
				Optional:    true,
				Computed:    true,
				Default:     listdefault.StaticValue(fleetConfigPolicyEmptyTargetPackagesList()),
				Validators:  []validator.List{fleetTargetPackagesUniqueNamesValidator{}},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "Package name starting with the case-sensitive prefix `datadog-apm` (excluding `datadog-apm-inject`).",
							Required:    true,
							Validators:  []validator.String{fleetTargetPackageNameValidator{}},
						},
						"version": schema.StringAttribute{
							Description: "Target package version or major/minor version alias available in the organization's catalog.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
								fleetConfigPolicyNonBlankValidator{},
							},
						},
					},
				},
			},
			"resolved_target_packages": schema.ListNestedAttribute{
				Description: "Full list of prepared APM packages returned by Datadog, including any server-selected `datadog-apm-inject` package.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "Prepared APM package name.",
							Computed:    true,
						},
						"version": schema.StringAttribute{
							Description: "Prepared APM package version or major/minor version alias.",
							Computed:    true,
						},
					},
				},
			},
			"version": schema.Int64Attribute{
				Description: "Server-owned policy version, starting at 1 and incremented on each update.",
				Computed:    true,
			},
		},
	}
}

func (r *fleetConfigPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *fleetConfigPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan fleetConfigPolicyResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	body, diags := buildFleetConfigPolicyCreateRequest(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.Api.CreateFleetConfigPolicyV2(r.Auth, body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error creating Fleet Automation configuration policy"), ""))
		return
	}

	response.Diagnostics.Append(updateFleetConfigPolicyResourceModelFromWrite(ctx, &plan, apiResponse.GetData())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *fleetConfigPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state fleetConfigPolicyResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.Api.GetFleetConfigPolicyV2(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error retrieving Fleet Automation configuration policy"), ""))
		return
	}

	response.Diagnostics.Append(updateFleetConfigPolicyResourceModelFromRead(ctx, &state, apiResponse.GetData())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *fleetConfigPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state fleetConfigPolicyResourceModel
	var plan fleetConfigPolicyResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	body, diags := buildFleetConfigPolicyUpdateRequest(ctx, &state, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.Api.UpdateFleetConfigPolicyV2(r.Auth, state.ID.ValueString(), body)
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusConflict {
			response.Diagnostics.AddError(
				"Fleet Automation configuration policy version conflict",
				fmt.Sprintf("Configuration policy %q changed outside Terraform since version %d was read. Run `terraform plan` to refresh state and apply again.", state.ID.ValueString(), state.Version.ValueInt64()),
			)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error updating Fleet Automation configuration policy"), ""))
		return
	}

	response.Diagnostics.Append(updateFleetConfigPolicyResourceModelFromWrite(ctx, &plan, apiResponse.GetData())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *fleetConfigPolicyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state fleetConfigPolicyResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResponse, err := r.Api.DeleteFleetConfigPolicyV2(r.Auth, state.ID.ValueString())
	if err != nil && (httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound) {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error deleting Fleet Automation configuration policy"), ""))
	}
}
