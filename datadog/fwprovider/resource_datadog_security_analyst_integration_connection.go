package fwprovider

import (
	"context"
	"regexp"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &securityAnalystIntegrationConnectionResource{}
	_ resource.ResourceWithImportState = &securityAnalystIntegrationConnectionResource{}
)

type securityAnalystIntegrationConnectionResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type securityAnalystIntegrationConnectionModel struct {
	ID           types.String `tfsdk:"id"`
	Source       types.String `tfsdk:"source"`
	ConnectionID types.String `tfsdk:"connection_id"`
}

func NewSecurityAnalystIntegrationConnectionResource() resource.Resource {
	return &securityAnalystIntegrationConnectionResource{}
}

func (r *securityAnalystIntegrationConnectionResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *securityAnalystIntegrationConnectionResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_integration_connection"
}

func (r *securityAnalystIntegrationConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Bits Security Analyst integration connection resource: the Action Platform connection that Bits Security Analyst uses for an external tool. " +
			"Declare at most one resource per tool. " +
			"The first apply replaces the connection chosen in the Datadog app: to see it in a plan first, import the resource before the first apply. " +
			"Destroying the resource does not delete the connection. Bits Security Analyst stops using it for the tool, and no longer investigates the signals of a tool that needs a connection for investigations, such as CrowdStrike or SentinelOne. " +
			"The application key needs Actions API access. " +
			"Not available in the US1-FED and US2-FED sites.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"source": schema.StringAttribute{
				Description: "The external tool: `aws`, `azure`, `cloudflare`, `crowdstrike`, `gcp`, `github`, `gitlab`, `googleworkspace`, `kubernetes`, `okta`, or `sentinelone`. Changing it replaces the resource.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"connection_id": schema.StringAttribute{
				Description: "The ID of the Action Platform connection. Its credentials are not checked. Its type must fit the tool, and connection groups are not supported. " +
					"If access to the connection is restricted, applying this resource also gives Bits Security Analyst the `resolver` relation in the connection's restriction policy. " +
					"If a `datadog_restriction_policy` resource manages that policy, its next plan shows this relation as removed: add it to its bindings to keep the access. This resource does not detect access removed later.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`), "must be a lowercase UUID"),
				},
			},
		},
	}
}

func (r *securityAnalystIntegrationConnectionResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *securityAnalystIntegrationConnectionResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state securityAnalystIntegrationConnectionModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, httpResp, err := r.Api.GetSecurityAgentIntegrationConnection(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security analyst integration connection"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	updateSecurityAnalystIntegrationConnectionState(&state, &resp)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystIntegrationConnectionResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state securityAnalystIntegrationConnectionModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(&state)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystIntegrationConnectionResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state securityAnalystIntegrationConnectionModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(&state)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystIntegrationConnectionResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state securityAnalystIntegrationConnectionModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.Api.DeleteSecurityAgentIntegrationConnection(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting security analyst integration connection"))
	}
}

func (r *securityAnalystIntegrationConnectionResource) write(state *securityAnalystIntegrationConnectionModel) diag.Diagnostics {
	var diags diag.Diagnostics

	source := state.Source.ValueString()
	attributes := datadogV2.NewSecurityAgentIntegrationConnectionAttributes(state.ConnectionID.ValueString())
	data := datadogV2.NewSecurityAgentIntegrationConnectionData(*attributes, source, datadogV2.SECURITYAGENTINTEGRATIONCONNECTIONTYPE_INTEGRATION_CONNECTIONS)
	body := datadogV2.NewSecurityAgentIntegrationConnectionUpdateRequest(*data)

	resp, _, err := r.Api.UpdateSecurityAgentIntegrationConnection(r.Auth, source, *body)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error writing security analyst integration connection"))
		return diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return diags
	}

	updateSecurityAnalystIntegrationConnectionState(state, &resp)
	return diags
}

func updateSecurityAnalystIntegrationConnectionState(state *securityAnalystIntegrationConnectionModel, resp *datadogV2.SecurityAgentIntegrationConnectionResponse) {
	data := resp.GetData()
	attributes := data.GetAttributes()
	state.ID = types.StringValue(data.GetId())
	state.Source = types.StringValue(data.GetId())
	state.ConnectionID = types.StringValue(attributes.GetConnectionId())
}
