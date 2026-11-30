package fwprovider

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const RumRetentionFilterImportIdDelimiter = ":"

const rumRetentionFilterOperationRetryTimeout = time.Minute

var (
	_ resource.ResourceWithConfigure   = &rumRetentionFilterResource{}
	_ resource.ResourceWithImportState = &rumRetentionFilterResource{}
)

type rumRetentionFilterResource struct {
	Api  *datadogV2.RumRetentionFiltersApi
	Auth context.Context
}

type rumRetentionFilterModel struct {
	ID            types.String  `tfsdk:"id"` // retention_filter_id
	ApplicationID types.String  `tfsdk:"application_id"`
	Name          types.String  `tfsdk:"name"`
	EventType     types.String  `tfsdk:"event_type"`
	SampleRate    types.Float64 `tfsdk:"sample_rate"`
	Query         types.String  `tfsdk:"query"`   // Optional
	Enabled       types.Bool    `tfsdk:"enabled"` // Optional

	CrossProductSampling types.Object `tfsdk:"cross_product_sampling"` // Optional, Computed
}

type rumRetentionFilterCrossProductSamplingModel struct {
	TraceEnabled            types.Bool    `tfsdk:"trace_enabled"`
	TraceSampleRate         types.Float64 `tfsdk:"trace_sample_rate"`
	SessionReplayEnabled    types.Bool    `tfsdk:"session_replay_enabled"`
	SessionReplaySampleRate types.Float64 `tfsdk:"session_replay_sample_rate"`
}

var rumRetentionFilterCrossProductSamplingAttrTypes = map[string]attr.Type{
	"trace_enabled":              types.BoolType,
	"trace_sample_rate":          types.Float64Type,
	"session_replay_enabled":     types.BoolType,
	"session_replay_sample_rate": types.Float64Type,
}

func NewRumRetentionFilterResource() resource.Resource {
	return &rumRetentionFilterResource{}
}

func (r *rumRetentionFilterResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetRumRetentionFiltersApiV2()
	r.Auth = providerData.Auth
}

func (r *rumRetentionFilterResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "rum_retention_filter"
}

func (r *rumRetentionFilterResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog RumRetentionFilter resource. This can be used to create and manage Datadog rum_retention_filter.",
		Attributes: map[string]schema.Attribute{
			"application_id": schema.StringAttribute{
				Description: "RUM application ID.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of a RUM retention filter.",
				Required:    true,
			},
			"event_type": schema.StringAttribute{
				Description: "The type of RUM events to filter on.",
				Required:    true,
			},
			"sample_rate": schema.Float64Attribute{
				Description: "The sample rate for a RUM retention filter, between 0.1 and 100. Supports one decimal place (for example, 50.5).",
				Required:    true,
			},
			"query": schema.StringAttribute{
				Description: "The Query string for a RUM retention filter.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the retention filter is to be enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"cross_product_sampling": schema.SingleNestedAttribute{
				Description: "Cross-product sampling settings for the retention filter. The API returns this object for every retention filter, so it is computed when unset. Omitting it leaves the live settings untouched. When set on creation, `trace_sample_rate` is required.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"trace_enabled": schema.BoolAttribute{
						Description: "Whether the cross-product retention filter for APM traces is enabled.",
						Optional:    true,
						Computed:    true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"trace_sample_rate": schema.Float64Attribute{
						Description: "The sample rate for the APM cross-product retention filter, between 0 and 100. The API rounds values to two decimal places.",
						Optional:    true,
						Computed:    true,
						Validators: []validator.Float64{
							float64validator.Between(0, 100),
						},
						PlanModifiers: []planmodifier.Float64{
							float64planmodifier.UseStateForUnknown(),
						},
					},
					"session_replay_enabled": schema.BoolAttribute{
						Description: "Whether the cross-product retention filter for Session Replay is enabled. This value is read-only because the API does not accept it on create or update.",
						Computed:    true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseStateForUnknown(),
						},
					},
					"session_replay_sample_rate": schema.Float64Attribute{
						Description: "The percentage (0-100) of retained sessions with an ingested replay that keep their replay data. This value is read-only because the API does not accept it on create or update.",
						Computed:    true,
						PlanModifiers: []planmodifier.Float64{
							float64planmodifier.UseStateForUnknown(),
						},
					},
				},
			},
			"id": utils.ResourceIDAttribute(),
		},
	}
}

func (r *rumRetentionFilterResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	appId, retentionFilterId, err := ParseRumRetentionFilterImportId(request.ID)
	if err != nil {
		response.Diagnostics.AddError(err.Error(), "")
		return
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), retentionFilterId)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("application_id"), appId)...)
}

func (r *rumRetentionFilterResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state rumRetentionFilterModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	appID, ok := parseRUMApplicationID(state.ApplicationID, &response.Diagnostics)
	if !ok {
		return
	}

	resp, httpResp, err := r.Api.GetRetentionFilter(r.Auth, appID, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving RumRetentionFilter"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *rumRetentionFilterResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state rumRetentionFilterModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	body, diags := r.buildRumRetentionFilterCreateRequestBody(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	appId, ok := parseRUMApplicationID(state.ApplicationID, &response.Diagnostics)
	if !ok {
		return
	}

	var resp datadogV2.RumRetentionFilterResponse
	err := retryRumRetentionFilterOperation(ctx, func() (*http.Response, error) {
		var httpResp *http.Response
		var err error
		resp, httpResp, err = r.Api.CreateRetentionFilter(r.Auth, appId, *body)
		return httpResp, err
	})
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving RumRetentionFilter"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}
	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func retryRumRetentionFilterOperation(ctx context.Context, operation func() (*http.Response, error)) error {
	return retry.RetryContext(ctx, rumRetentionFilterOperationRetryTimeout, func() *retry.RetryError {
		httpResp, err := operation()
		if err == nil {
			return nil
		}
		if isRumRetentionFilterConcurrentModification(err, httpResp) {
			return retry.RetryableError(err)
		}
		return retry.NonRetryableError(err)
	})
}

func isRumRetentionFilterConcurrentModification(err error, httpResp *http.Response) bool {
	if err == nil || httpResp == nil || httpResp.StatusCode != http.StatusConflict {
		return false
	}

	var bodyError interface{ Body() []byte }
	if !errors.As(err, &bodyError) {
		return false
	}
	return strings.Contains(string(bodyError.Body()), "ConcurrentModification")
}

func (r *rumRetentionFilterResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state rumRetentionFilterModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	appID, ok := parseRUMApplicationID(state.ApplicationID, &response.Diagnostics)
	if !ok {
		return
	}

	// Only send cross_product_sampling when it is in the configuration. When it is
	// omitted, the plan carries the refreshed live values, which must not be
	// written back.
	var configuredCrossProductSampling types.Object
	response.Diagnostics.Append(request.Config.GetAttribute(ctx, path.Root("cross_product_sampling"), &configuredCrossProductSampling)...)
	if response.Diagnostics.HasError() {
		return
	}

	body, diags := r.buildRumRetentionFilterUpdateRequestBody(ctx, &state, !configuredCrossProductSampling.IsNull())
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	var resp datadogV2.RumRetentionFilterResponse
	err := retryRumRetentionFilterOperation(ctx, func() (*http.Response, error) {
		var httpResp *http.Response
		var err error
		resp, httpResp, err = r.Api.UpdateRetentionFilter(r.Auth, appID, state.ID.ValueString(), *body)
		return httpResp, err
	})
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving RumRetentionFilter"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}
	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *rumRetentionFilterResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state rumRetentionFilterModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	appID, ok := parseRUMApplicationID(state.ApplicationID, &response.Diagnostics)
	if !ok {
		return
	}

	var httpResp *http.Response
	err := retryRumRetentionFilterOperation(ctx, func() (*http.Response, error) {
		var err error
		httpResp, err = r.Api.DeleteRetentionFilter(r.Auth, appID, state.ID.ValueString())
		return httpResp, err
	})
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting rum_metric"))
		return
	}
}

func (r *rumRetentionFilterResource) updateState(ctx context.Context, state *rumRetentionFilterModel, resp *datadogV2.RumRetentionFilterResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	data := resp.GetData()
	attributes := data.GetAttributes()

	state.ID = types.StringValue(data.GetId())
	state.EventType = types.StringValue(string(attributes.GetEventType()))
	state.Name = types.StringValue(attributes.GetName())
	state.SampleRate = types.Float64Value(attributes.GetSampleRate())
	state.Query = types.StringValue(attributes.GetQuery())
	state.Enabled = types.BoolValue(attributes.GetEnabled())

	if cps, ok := attributes.GetCrossProductSamplingOk(); ok && cps != nil {
		model := rumRetentionFilterCrossProductSamplingModel{
			TraceEnabled:            types.BoolNull(),
			TraceSampleRate:         types.Float64Null(),
			SessionReplayEnabled:    types.BoolNull(),
			SessionReplaySampleRate: types.Float64Null(),
		}
		if v, ok := cps.GetTraceEnabledOk(); ok {
			model.TraceEnabled = types.BoolValue(*v)
		}
		if v, ok := cps.GetTraceSampleRateOk(); ok {
			model.TraceSampleRate = types.Float64Value(*v)
		}
		if v, ok := cps.GetSessionReplayEnabledOk(); ok {
			model.SessionReplayEnabled = types.BoolValue(*v)
		}
		if v, ok := cps.GetSessionReplaySampleRateOk(); ok {
			model.SessionReplaySampleRate = types.Float64Value(*v)
		}
		obj, d := types.ObjectValueFrom(ctx, rumRetentionFilterCrossProductSamplingAttrTypes, model)
		diags.Append(d...)
		state.CrossProductSampling = obj
	} else {
		state.CrossProductSampling = types.ObjectNull(rumRetentionFilterCrossProductSamplingAttrTypes)
	}

	return diags
}

func (r *rumRetentionFilterResource) buildRumRetentionFilterCreateRequestBody(ctx context.Context, state *rumRetentionFilterModel) (*datadogV2.RumRetentionFilterCreateRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	attributes := datadogV2.NewRumRetentionFilterCreateAttributesWithDefaults()
	attributes.SetName(state.Name.ValueString())
	attributes.SetEventType(datadogV2.RumRetentionFilterEventType(state.EventType.ValueString()))
	attributes.SetSampleRate(state.SampleRate.ValueFloat64())

	if !state.Query.IsNull() {
		attributes.SetQuery(state.Query.ValueString())
	}

	if !state.Enabled.IsNull() {
		attributes.SetEnabled(state.Enabled.ValueBool())
	}

	// The plan holds an unknown object when cross_product_sampling is not configured.
	if !state.CrossProductSampling.IsNull() && !state.CrossProductSampling.IsUnknown() {
		var cps rumRetentionFilterCrossProductSamplingModel
		diags.Append(state.CrossProductSampling.As(ctx, &cps, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return nil, diags
		}
		if cps.TraceSampleRate.IsNull() || cps.TraceSampleRate.IsUnknown() {
			diags.AddAttributeError(
				path.Root("cross_product_sampling").AtName("trace_sample_rate"),
				"Missing trace_sample_rate",
				"trace_sample_rate is required when cross_product_sampling is set on a new retention filter.",
			)
			return nil, diags
		}
		createCps := datadogV2.NewRumCrossProductSamplingCreate(cps.TraceSampleRate.ValueFloat64())
		if !cps.TraceEnabled.IsNull() && !cps.TraceEnabled.IsUnknown() {
			createCps.SetTraceEnabled(cps.TraceEnabled.ValueBool())
		}
		attributes.SetCrossProductSampling(*createCps)
	}

	req := datadogV2.NewRumRetentionFilterCreateRequestWithDefaults()
	req.Data = *datadogV2.NewRumRetentionFilterCreateDataWithDefaults()

	req.Data.SetType(datadogV2.RUMRETENTIONFILTERTYPE_RETENTION_FILTERS)
	req.Data.SetAttributes(*attributes)

	req.Data.AdditionalProperties = make(map[string]any)
	req.Data.AdditionalProperties["meta"] = r.composeMeta()

	return req, diags
}

func (r *rumRetentionFilterResource) buildRumRetentionFilterUpdateRequestBody(ctx context.Context, state *rumRetentionFilterModel, sendCrossProductSampling bool) (*datadogV2.RumRetentionFilterUpdateRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	attributes := datadogV2.NewRumRetentionFilterUpdateAttributesWithDefaults()

	attributes.SetName(state.Name.ValueString())
	attributes.SetEventType(datadogV2.RumRetentionFilterEventType(state.EventType.ValueString()))
	attributes.SetSampleRate(state.SampleRate.ValueFloat64())

	if !state.Query.IsNull() {
		attributes.SetQuery(state.Query.ValueString())
	}

	if !state.Enabled.IsNull() {
		attributes.SetEnabled(state.Enabled.ValueBool())
	}

	if sendCrossProductSampling && !state.CrossProductSampling.IsNull() && !state.CrossProductSampling.IsUnknown() {
		var cps rumRetentionFilterCrossProductSamplingModel
		diags.Append(state.CrossProductSampling.As(ctx, &cps, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return nil, diags
		}
		updateCps := datadogV2.NewRumCrossProductSamplingUpdate()
		if !cps.TraceEnabled.IsNull() && !cps.TraceEnabled.IsUnknown() {
			updateCps.SetTraceEnabled(cps.TraceEnabled.ValueBool())
		}
		if !cps.TraceSampleRate.IsNull() && !cps.TraceSampleRate.IsUnknown() {
			updateCps.SetTraceSampleRate(cps.TraceSampleRate.ValueFloat64())
		}
		attributes.SetCrossProductSampling(*updateCps)
	}

	req := datadogV2.NewRumRetentionFilterUpdateRequestWithDefaults()
	req.Data = *datadogV2.NewRumRetentionFilterUpdateDataWithDefaults()

	req.Data.SetId(state.ID.ValueString())
	req.Data.SetType(datadogV2.RUMRETENTIONFILTERTYPE_RETENTION_FILTERS)
	req.Data.SetAttributes(*attributes)

	req.Data.AdditionalProperties = make(map[string]any)
	req.Data.AdditionalProperties["meta"] = r.composeMeta()

	return req, diags
}

func (r *rumRetentionFilterResource) composeMeta() map[string]any {
	meta := make(map[string]any)
	meta["source"] = "terraform"
	return meta
}

func ParseRumRetentionFilterImportId(id string) (appId string, retentionFilterId string, err error) {
	result := strings.SplitN(id, RumRetentionFilterImportIdDelimiter, 2)
	if len(result) != 2 {
		return "", "", errors.New("error parsing id into application_id and retention_filter_id")
	}
	return result[0], result[1], nil
}
