package fwprovider

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/customtypes"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &securityMonitoringSignalGroupingStrategyResource{}
	_ resource.ResourceWithImportState = &securityMonitoringSignalGroupingStrategyResource{}
)

type signalGroupingStrategyModel struct {
	Id          types.String                     `tfsdk:"id"`
	Name        customtypes.TrimSpaceStringValue `tfsdk:"name"`
	Description customtypes.TrimSpaceStringValue `tfsdk:"description"`
	Spec        *signalGroupingSpecModel         `tfsdk:"spec"`
	Version     types.Int64                      `tfsdk:"version"`
}

type signalGroupingSpecModel struct {
	TriggeringQuery types.String                 `tfsdk:"triggering_query"`
	RelatedQuery    types.String                 `tfsdk:"related_query"`
	RelatedLookback types.Int64                  `tfsdk:"related_lookback"`
	Condition       types.String                 `tfsdk:"condition"`
	KeyParts        []signalGroupingKeyPartModel `tfsdk:"key_parts"`
}

type signalGroupingKeyPartModel struct {
	Name             types.String   `tfsdk:"name"`
	SourceAttributes []types.String `tfsdk:"source_attributes"`
}

type securityMonitoringSignalGroupingStrategyResource struct {
	api  *datadogV2.SecurityMonitoringApi
	auth context.Context
}

func NewSecurityMonitoringSignalGroupingStrategyResource() resource.Resource {
	return &securityMonitoringSignalGroupingStrategyResource{}
}

func (r *securityMonitoringSignalGroupingStrategyResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_monitoring_signal_grouping_strategy"
}

func (r *securityMonitoringSignalGroupingStrategyResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.api = providerData.DatadogApiInstances.GetSecurityMonitoringApiV2()
	r.auth = providerData.Auth
}

func (r *securityMonitoringSignalGroupingStrategyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Security Monitoring signal grouping strategy.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Required:    true,
				CustomType:  customtypes.TrimSpaceStringType{},
				Description: "The name of the strategy. Must be unique in the org.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				CustomType:  customtypes.TrimSpaceStringType{},
				Description: "A description of the strategy.",
			},
			"version": schema.Int64Attribute{
				Computed:    true,
				Description: "The version of the strategy, sent on update and delete to detect changes made outside Terraform.",
			},
			"spec": schema.SingleNestedAttribute{
				Required:    true,
				Description: "How the strategy groups signals.",
				Attributes: map[string]schema.Attribute{
					"triggering_query": schema.StringAttribute{
						Required:    true,
						Description: "Query that selects the signals that trigger the grouping.",
					},
					"related_query": schema.StringAttribute{
						Required:    true,
						Description: "Query that selects the related signals.",
					},
					"related_lookback": schema.Int64Attribute{
						Optional:      true,
						Computed:      true,
						Description:   "How far back to look for related signals, in seconds. The API sets a default when not set.",
						PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
					},
					"condition": schema.StringAttribute{
						Required:    true,
						Description: "Boolean expression over the key part names.",
					},
					"key_parts": schema.ListNestedAttribute{
						Required:    true,
						Description: "The key parts used to group signals.",
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									Required:    true,
									Description: "The key part name, used in the condition.",
								},
								"source_attributes": schema.ListAttribute{
									Required:    true,
									ElementType: types.StringType,
									Description: "The signal attributes that feed this key part.",
								},
							},
						},
					},
				},
			},
		},
	}
}

func (r *securityMonitoringSignalGroupingStrategyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *securityMonitoringSignalGroupingStrategyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state signalGroupingStrategyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	attributes := datadogV2.SignalGroupingStrategyCreateAttributes{
		Name:        state.Name.ValueString(),
		Description: state.Description.ValueStringPointer(),
		Spec:        buildSignalGroupingSpec(*state.Spec),
	}
	res, _, err := r.api.CreateSignalGroupingStrategy(r.auth, datadogV2.SignalGroupingStrategyCreateRequest{
		Data: datadogV2.SignalGroupingStrategyCreateData{Type: datadogV2.SIGNALGROUPINGSTRATEGIESTYPE_SIGNAL_GROUPING_STRATEGIES, Attributes: attributes},
	})
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating signal grouping strategy"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}

	updateSignalGroupingStrategyState(&state, &res.Data)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityMonitoringSignalGroupingStrategyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state signalGroupingStrategyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	res, httpResp, err := r.api.GetSignalGroupingStrategy(r.auth, state.Id.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading signal grouping strategy"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}
	if res.Data.Attributes.StrategyType != datadogV2.SIGNALGROUPINGSTRATEGYTYPE_USER_DEFINED {
		response.Diagnostics.AddError("unsupported signal grouping strategy", fmt.Sprintf("%s is a built-in strategy managed by Datadog, so this resource cannot manage it. Use datadog_security_monitoring_signal_grouping_strategy_configuration to configure it.", state.Id.ValueString()))
		return
	}

	updateSignalGroupingStrategyState(&state, &res.Data)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityMonitoringSignalGroupingStrategyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state signalGroupingStrategyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	spec := buildSignalGroupingSpec(*plan.Spec)
	attributes := datadogV2.SignalGroupingStrategyUpdateAttributes{
		Name:        plan.Name.ValueStringPointer(),
		Description: plan.Description.ValueStringPointer(),
		Spec:        &spec,
		Version:     state.Version.ValueInt64(),
	}
	res, httpResp, err := r.api.UpdateSignalGroupingStrategy(r.auth, state.Id.ValueString(), datadogV2.SignalGroupingStrategyUpdateRequest{
		Data: datadogV2.SignalGroupingStrategyUpdateData{Id: state.Id.ValueString(), Type: datadogV2.SIGNALGROUPINGSTRATEGIESTYPE_SIGNAL_GROUPING_STRATEGIES, Attributes: attributes},
	})
	if err != nil {
		response.Diagnostics.Append(signalGroupingErrorDiag(err, httpResp, "error updating signal grouping strategy"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}

	updateSignalGroupingStrategyState(&plan, &res.Data)
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *securityMonitoringSignalGroupingStrategyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state signalGroupingStrategyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.api.DeleteSignalGroupingStrategy(r.auth, state.Id.ValueString(), state.Version.ValueInt64())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			return
		}
		response.Diagnostics.Append(signalGroupingErrorDiag(err, httpResp, "error deleting signal grouping strategy"))
	}
}

func signalGroupingErrorDiag(err error, httpResp *http.Response, msg string) diag.Diagnostic {
	var apiErr datadog.GenericOpenAPIError
	if httpResp != nil && httpResp.StatusCode == http.StatusConflict && errors.As(err, &apiErr) {
		if body, ok := apiErr.Model().(datadogV2.JSONAPIErrorResponse); ok {
			for _, e := range body.Errors {
				if e.GetCode() == "version_conflict" {
					return diag.NewErrorDiagnostic(msg, "It was changed outside Terraform. Run terraform plan to review the changes, then run the command again.")
				}
			}
		}
	}
	return utils.FrameworkErrorDiag(err, msg)
}

func buildSignalGroupingSpec(m signalGroupingSpecModel) datadogV2.SignalGroupingStrategySpec {
	spec := datadogV2.SignalGroupingStrategySpec{
		Triggering: datadogV2.SignalGroupingSignalSelection{Query: m.TriggeringQuery.ValueString()},
		Related:    datadogV2.SignalGroupingRelatedSignals{Query: m.RelatedQuery.ValueString()},
		Condition:  m.Condition.ValueString(),
		KeyParts:   []datadogV2.SignalGroupingStrategySpecKeyPart{},
	}
	if !m.RelatedLookback.IsNull() && !m.RelatedLookback.IsUnknown() {
		spec.Related.Lookback = m.RelatedLookback.ValueInt64Pointer()
	}
	for _, kp := range m.KeyParts {
		attrs := make([]string, 0, len(kp.SourceAttributes))
		for _, a := range kp.SourceAttributes {
			attrs = append(attrs, a.ValueString())
		}
		spec.KeyParts = append(spec.KeyParts, datadogV2.SignalGroupingStrategySpecKeyPart{Name: kp.Name.ValueString(), SourceAttributes: attrs})
	}
	return spec
}

func updateSignalGroupingStrategyState(state *signalGroupingStrategyModel, data *datadogV2.SignalGroupingStrategyData) {
	attributes := data.Attributes
	state.Id = types.StringValue(data.Id)
	state.Name = customtypes.TrimSpaceStringValue{StringValue: types.StringValue(attributes.Name)}
	state.Description = customtypes.TrimSpaceStringValue{StringValue: types.StringValue(attributes.Description)}
	state.Version = types.Int64Value(attributes.GetVersion())
	spec, ok := attributes.GetSpecOk()
	if !ok {
		return
	}
	if state.Spec == nil {
		state.Spec = &signalGroupingSpecModel{}
	}
	state.Spec.TriggeringQuery = types.StringValue(spec.Triggering.Query)
	state.Spec.RelatedQuery = types.StringValue(spec.Related.Query)
	state.Spec.RelatedLookback = types.Int64PointerValue(spec.Related.Lookback)
	state.Spec.Condition = types.StringValue(spec.Condition)
	state.Spec.KeyParts = make([]signalGroupingKeyPartModel, 0, len(spec.KeyParts))
	for _, kp := range spec.KeyParts {
		attrs := make([]types.String, 0, len(kp.SourceAttributes))
		for _, a := range kp.SourceAttributes {
			attrs = append(attrs, types.StringValue(a))
		}
		state.Spec.KeyParts = append(state.Spec.KeyParts, signalGroupingKeyPartModel{Name: types.StringValue(kp.Name), SourceAttributes: attrs})
	}
}
