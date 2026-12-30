package fwprovider

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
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
	_ resource.ResourceWithConfigure   = &securityMonitoringSignalGroupingStrategyConfigurationResource{}
	_ resource.ResourceWithImportState = &securityMonitoringSignalGroupingStrategyConfigurationResource{}
)

type signalGroupingStrategyConfigurationModel struct {
	Id         types.String         `tfsdk:"id"`
	StrategyId types.String         `tfsdk:"strategy_id"`
	Values     jsontypes.Normalized `tfsdk:"values"`
	Default    types.Bool           `tfsdk:"default"`
	Version    types.Int64          `tfsdk:"version"`
}

type securityMonitoringSignalGroupingStrategyConfigurationResource struct {
	api  *datadogV2.SecurityMonitoringApi
	auth context.Context
}

func NewSecurityMonitoringSignalGroupingStrategyConfigurationResource() resource.Resource {
	return &securityMonitoringSignalGroupingStrategyConfigurationResource{}
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_monitoring_signal_grouping_strategy_configuration"
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.api = providerData.DatadogApiInstances.GetSecurityMonitoringApiV2()
	r.auth = providerData.Auth
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages the configuration of a built-in Datadog Security Monitoring signal grouping strategy, such as `repeated_detection`. " +
			"The configuration always exists: creating the resource overwrites its current values, including values set in the Datadog app, and the plan does not show the values it replaces. " +
			"To see the current values in a plan first, import the resource before the first apply. " +
			"Destroy resets it to the default.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"strategy_id": schema.StringAttribute{
				Required:      true,
				Description:   "The ID of the built-in strategy, for example `repeated_detection`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"values": schema.StringAttribute{
				Required:    true,
				CustomType:  jsontypes.NormalizedType{},
				Description: "The configuration values, as a JSON object. Allowed keys depend on the strategy.",
				Validators:  []validator.String{jsonObjectValidator{}},
			},
			"default": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the strategy uses its default configuration.",
			},
			"version": schema.Int64Attribute{
				Computed:    true,
				Description: "The version of the configuration, sent on update and delete to detect changes made outside Terraform.",
			},
		},
	}
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("strategy_id"), request, response)
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan signalGroupingStrategyConfigurationModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	current, _, err := r.api.GetSignalGroupingStrategyConfiguration(r.auth, plan.StrategyId.ValueString())
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading signal grouping strategy configuration"))
		return
	}
	if err := utils.CheckForUnparsed(current); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}
	plan.Version = types.Int64Null()
	if v, ok := current.Data.Attributes.GetVersionOk(); ok {
		plan.Version = types.Int64PointerValue(v)
	}
	response.Diagnostics.Append(r.put(&plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state signalGroupingStrategyConfigurationModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	res, httpResp, err := r.api.GetSignalGroupingStrategyConfiguration(r.auth, state.StrategyId.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading signal grouping strategy configuration"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}
	response.Diagnostics.Append(updateSignalGroupingStrategyConfigurationState(&state, &res.Data)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state signalGroupingStrategyConfigurationModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	plan.Version = state.Version
	response.Diagnostics.Append(r.put(&plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state signalGroupingStrategyConfigurationModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	if state.Version.IsNull() {
		return
	}
	httpResp, err := r.api.DeleteSignalGroupingStrategyConfiguration(r.auth, state.StrategyId.ValueString(), state.Version.ValueInt64())
	if err != nil && (httpResp == nil || httpResp.StatusCode != http.StatusNotFound) {
		response.Diagnostics.Append(signalGroupingErrorDiag(err, httpResp, "error resetting signal grouping strategy configuration"))
	}
}

func (r *securityMonitoringSignalGroupingStrategyConfigurationResource) put(plan *signalGroupingStrategyConfigurationModel) diag.Diagnostics {
	var diags diag.Diagnostics
	values, ok := parseJSONObject(plan.Values.ValueString())
	if !ok {
		diags.AddError("invalid values", "values must be a JSON object")
		return diags
	}
	var version *int64
	if !plan.Version.IsNull() {
		v := plan.Version.ValueInt64()
		version = &v
	}
	strategyId := plan.StrategyId.ValueString()
	res, httpResp, err := r.api.UpdateSignalGroupingStrategyConfiguration(r.auth, strategyId, datadogV2.SignalGroupingStrategyConfigurationUpdateRequest{
		Data: datadogV2.SignalGroupingStrategyConfigurationUpdateData{
			Id:         strategyId,
			Type:       datadogV2.SIGNALGROUPINGSTRATEGIESCONFIGURATIONTYPE_SIGNAL_GROUPING_STRATEGIES_CONFIGURATION,
			Attributes: datadogV2.SignalGroupingStrategyConfigurationUpdateAttributes{Values: values, Version: version},
		},
	})
	if err != nil {
		diags.Append(signalGroupingErrorDiag(err, httpResp, "error updating signal grouping strategy configuration"))
		return diags
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return diags
	}
	diags.Append(updateSignalGroupingStrategyConfigurationState(plan, &res.Data)...)
	return diags
}

func updateSignalGroupingStrategyConfigurationState(state *signalGroupingStrategyConfigurationModel, data *datadogV2.SignalGroupingStrategyConfigurationData) diag.Diagnostics {
	var diags diag.Diagnostics
	values, err := json.Marshal(data.Attributes.Values)
	if err != nil {
		diags.AddError("invalid values in response", err.Error())
		return diags
	}
	state.Id = types.StringValue(data.Id)
	state.StrategyId = types.StringValue(data.Id)
	state.Values = jsontypes.NewNormalizedValue(string(values))
	state.Default = types.BoolValue(data.Attributes.Default)
	state.Version = types.Int64Null()
	if v, ok := data.Attributes.GetVersionOk(); ok {
		state.Version = types.Int64PointerValue(v)
	}
	return diags
}

func parseJSONObject(s string) (map[string]interface{}, bool) {
	var values map[string]interface{}
	return values, json.Unmarshal([]byte(s), &values) == nil && values != nil
}

type jsonObjectValidator struct{}

func (jsonObjectValidator) Description(context.Context) string {
	return "value must be a JSON object"
}

func (v jsonObjectValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (jsonObjectValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || !json.Valid([]byte(req.ConfigValue.ValueString())) {
		return
	}
	if _, ok := parseJSONObject(req.ConfigValue.ValueString()); !ok {
		resp.Diagnostics.AddAttributeError(req.Path, "invalid values", "values must be a JSON object")
	}
}
