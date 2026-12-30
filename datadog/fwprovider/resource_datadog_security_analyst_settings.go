package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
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
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure        = &securityAnalystSettingsResource{}
	_ resource.ResourceWithConfigValidators = &securityAnalystSettingsResource{}
	_ resource.ResourceWithImportState      = &securityAnalystSettingsResource{}
)

type securityAnalystSettingsResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type securityAnalystSettingsModel struct {
	ID              types.String `tfsdk:"id"`
	MinimumSeverity types.String `tfsdk:"minimum_severity"`
	QueryFilter     types.String `tfsdk:"query_filter"`
}

func NewSecurityAnalystSettingsResource() resource.Resource {
	return &securityAnalystSettingsResource{}
}

func (r *securityAnalystSettingsResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *securityAnalystSettingsResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_settings"
}

func (r *securityAnalystSettingsResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.AtLeastOneOf(path.MatchRoot("minimum_severity"), path.MatchRoot("query_filter")),
	}
}

func (r *securityAnalystSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Bits Security Analyst settings resource. " +
			"The settings are one object per organization that always exists, so declare this resource at most once per organization. " +
			"Set at least one setting. A setting that is not in the configuration keeps its current value, so removing one from the configuration does not reset it. " +
			"The first apply overwrites the current value of each setting in the configuration, including changes made in the Datadog app: to see them in a plan first, import the resource before the first apply. " +
			"Destroying the resource only removes it from the Terraform state: the organization keeps its settings. " +
			"Changes made in the Datadog app show as drift in the next plan, and so does the reset to `medium` and no query filter when Bits Security Analyst is turned off. " +
			"Not available in the US1-FED and US2-FED sites.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the organization that owns the settings.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"minimum_severity": schema.StringAttribute{
				Description: "The lowest signal severity that Bits Security Analyst investigates automatically. " +
					"It does not turn on any detection rule: a lower severity adds investigations only for rules that Bits Security Analyst is already turned on for. " +
					"The query filter and the supported sources still apply. " +
					"It does not apply to investigations started by a person or through the API.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					validators.NewEnumValidator[validator.String](datadogV2.NewSecurityAgentMinimumSeverityFromValue),
				},
			},
			"query_filter": schema.StringAttribute{
				Description: "The query that a signal must match for Bits Security Analyst to investigate it automatically. " +
					"It uses the signal search syntax, without the full-text search on all attributes (`*:`). Values are case-sensitive, and operators such as `AND` and `OR` must be uppercase. " +
					"Set it to an empty string to remove the filter: removing the attribute from the configuration keeps the saved filter. " +
					"The API checks the syntax during the apply. " +
					"A valid query that matches no signal stops all automatic investigations. " +
					"The minimum severity and the supported sources still apply. " +
					"It does not apply to investigations that a person or an API call starts on a specific signal.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.UTF8LengthAtMost(512),
				},
			},
		},
	}
}

func (r *securityAnalystSettingsResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *securityAnalystSettingsResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state securityAnalystSettingsModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.GetSecurityAgentSettings(r.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security analyst settings"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	updateSecurityAnalystSettingsState(&state, &resp)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystSettingsResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var config securityAnalystSettingsModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	state, diags := r.write(&config)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystSettingsResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var config securityAnalystSettingsModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	state, diags := r.write(&config)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

// write takes the configuration, not the plan: the plan also holds the last read value of a setting that is not configured,
// and sending it could overwrite a change made in the Datadog app.
func (r *securityAnalystSettingsResource) write(config *securityAnalystSettingsModel) (securityAnalystSettingsModel, diag.Diagnostics) {
	var state securityAnalystSettingsModel
	var diags diag.Diagnostics

	attributes := datadogV2.NewSecurityAgentSettingsUpdateAttributes()
	if !config.MinimumSeverity.IsNull() {
		attributes.SetMinimumSeverity(datadogV2.SecurityAgentMinimumSeverity(config.MinimumSeverity.ValueString()))
	}
	if !config.QueryFilter.IsNull() {
		attributes.SetQueryFilter(config.QueryFilter.ValueString())
	}
	data := datadogV2.NewSecurityAgentSettingsUpdateData(*attributes, datadogV2.SECURITYAGENTSETTINGSTYPE_SETTINGS)
	body := datadogV2.NewSecurityAgentSettingsUpdateRequest(*data)

	resp, _, err := r.Api.UpdateSecurityAgentSettings(r.Auth, *body)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error writing security analyst settings"))
		return state, diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return state, diags
	}

	updateSecurityAnalystSettingsState(&state, &resp)
	return state, diags
}

func updateSecurityAnalystSettingsState(state *securityAnalystSettingsModel, resp *datadogV2.SecurityAgentSettingsResponse) {
	data := resp.GetData()
	attributes := data.GetAttributes()
	state.ID = types.StringValue(data.GetId())
	state.MinimumSeverity = types.StringValue(string(attributes.GetMinimumSeverity()))
	state.QueryFilter = types.StringValue(attributes.GetQueryFilter())
}
