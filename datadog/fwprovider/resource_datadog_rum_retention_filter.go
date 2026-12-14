package fwprovider

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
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
	Api  *datadogV2.RUMRetentionFiltersApi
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
				Description: "Cross-product sampling settings for the retention filter. Omitting the block, or leaving one of its fields unset, keeps the live value. A new retention filter starts with `trace_enabled = false` and `trace_sample_rate = 100`.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseNonNullStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"trace_enabled": schema.BoolAttribute{
						Description: "Whether the cross-product retention filter for APM traces is enabled.",
						Optional:    true,
						Computed:    true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseNonNullStateForUnknown(),
						},
					},
					"trace_sample_rate": schema.Float64Attribute{
						Description: "The percentage of retained sessions with ingested traces whose traces are indexed. Supports up to two decimal places.",
						Optional:    true,
						Computed:    true,
						Validators: []validator.Float64{
							float64validator.Between(0, 100),
							float64MaxDecimalPlaces{places: 2},
						},
						PlanModifiers: []planmodifier.Float64{
							float64planmodifier.UseNonNullStateForUnknown(),
						},
					},
					"session_replay_enabled": schema.BoolAttribute{
						Description: "Whether the cross-product retention filter for Session Replay is enabled. Read-only: the public API does not expose this setting for writes.",
						Computed:    true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseNonNullStateForUnknown(),
						},
					},
					"session_replay_sample_rate": schema.Float64Attribute{
						Description: "The percentage (0-100) of retained sessions with an ingested replay that keep their replay data. Read-only: the public API does not expose this setting for writes.",
						Computed:    true,
						PlanModifiers: []planmodifier.Float64{
							float64planmodifier.UseNonNullStateForUnknown(),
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
	var plan rumRetentionFilterModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	crossProductSamplingConfigured, diags := isCrossProductSamplingConfigured(ctx, request.Config)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	state := plan
	body, diags := r.buildRumRetentionFilterCreateRequestBody(&state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	appId, ok := parseRUMApplicationID(state.ApplicationID, &response.Diagnostics)
	if !ok {
		return
	}

	var resp datadogV2.RUMRetentionFilterResponse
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
	if response.Diagnostics.HasError() || !crossProductSamplingConfigured {
		return
	}

	// cross_product_sampling is applied in a second call, not by preference: when the object is present, the create
	// endpoint also requires session_replay_sample_rate, which the public API doesn't expose. The update endpoint
	// accepts the trace fields alone and keeps the other fields. If it fails, the state saved above keeps the filter
	// tracked, and Terraform marks it tainted.
	plan.ID = state.ID
	response.Diagnostics.Append(r.updateFilter(ctx, &plan, true, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

// updateFilter writes plan to the existing filter and refreshes state from the response.
func (r *rumRetentionFilterResource) updateFilter(ctx context.Context, plan *rumRetentionFilterModel, sendCrossProductSampling bool, state *rumRetentionFilterModel) diag.Diagnostics {
	var diags diag.Diagnostics
	appID, ok := parseRUMApplicationID(plan.ApplicationID, &diags)
	if !ok {
		return diags
	}
	body, bodyDiags := r.buildRumRetentionFilterUpdateRequestBody(ctx, plan, sendCrossProductSampling)
	diags.Append(bodyDiags...)
	if diags.HasError() {
		return diags
	}
	var resp datadogV2.RUMRetentionFilterResponse
	err := retryRumRetentionFilterOperation(ctx, func() (*http.Response, error) {
		var httpResp *http.Response
		var err error
		resp, httpResp, err = r.Api.UpdateRetentionFilter(r.Auth, appID, plan.ID.ValueString(), *body)
		return httpResp, err
	})
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error updating RumRetentionFilter"))
		return diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsedObject", err.Error())
		return diags
	}
	diags.Append(r.updateState(ctx, state, &resp)...)
	return diags
}

// isCrossProductSamplingConfigured reports whether cross_product_sampling is set in the configuration. The plan can't
// tell: when the block is omitted, it holds the refreshed live values, or unknown on create, and those must not be
// written back.
func isCrossProductSamplingConfigured(ctx context.Context, config tfsdk.Config) (bool, diag.Diagnostics) {
	var configured types.Object
	diags := config.GetAttribute(ctx, path.Root("cross_product_sampling"), &configured)
	return !configured.IsNull(), diags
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

	crossProductSamplingConfigured, diags := isCrossProductSamplingConfigured(ctx, request.Config)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.updateFilter(ctx, &state, crossProductSamplingConfigured, &state)...)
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

func (r *rumRetentionFilterResource) updateState(ctx context.Context, state *rumRetentionFilterModel, resp *datadogV2.RUMRetentionFilterResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	data := resp.GetData()
	attributes := data.GetAttributes()

	state.ID = types.StringValue(data.GetId())
	state.EventType = types.StringValue(string(attributes.GetEventType()))
	state.Name = types.StringValue(attributes.GetName())
	state.SampleRate = types.Float64Value(attributes.GetSampleRate())
	state.Query = types.StringValue(attributes.GetQuery())
	state.Enabled = types.BoolValue(attributes.GetEnabled())

	state.CrossProductSampling, diags = crossProductSamplingState(ctx, attributes)
	return diags
}

func crossProductSamplingState(ctx context.Context, attributes datadogV2.RUMRetentionFilterAttributes) (types.Object, diag.Diagnostics) {
	cps, ok := attributes.GetCrossProductSamplingOk()
	if !ok {
		return types.ObjectNull(rumRetentionFilterCrossProductSamplingAttrTypes), nil
	}
	model := rumRetentionFilterCrossProductSamplingModel{
		TraceEnabled:            types.BoolPointerValue(cps.TraceEnabled),
		TraceSampleRate:         types.Float64PointerValue(cps.TraceSampleRate),
		SessionReplayEnabled:    types.BoolPointerValue(cps.SessionReplayEnabled),
		SessionReplaySampleRate: types.Float64PointerValue(cps.SessionReplaySampleRate),
	}
	return types.ObjectValueFrom(ctx, rumRetentionFilterCrossProductSamplingAttrTypes, model)
}

func (r *rumRetentionFilterResource) buildRumRetentionFilterCreateRequestBody(state *rumRetentionFilterModel) (*datadogV2.RUMRetentionFilterCreateRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	attributes := datadogV2.NewRUMRetentionFilterCreateAttributesWithDefaults()
	attributes.SetName(state.Name.ValueString())
	attributes.SetEventType(datadogV2.RUMRetentionFilterEventType(state.EventType.ValueString()))
	attributes.SetSampleRate(state.SampleRate.ValueFloat64())

	if !state.Query.IsNull() {
		attributes.SetQuery(state.Query.ValueString())
	}

	if !state.Enabled.IsNull() {
		attributes.SetEnabled(state.Enabled.ValueBool())
	}

	req := datadogV2.NewRUMRetentionFilterCreateRequestWithDefaults()
	req.Data = *datadogV2.NewRUMRetentionFilterCreateDataWithDefaults()

	req.Data.SetType(datadogV2.RUMRETENTIONFILTERTYPE_RETENTION_FILTERS)
	req.Data.SetAttributes(*attributes)

	req.Data.AdditionalProperties = make(map[string]any)
	req.Data.AdditionalProperties["meta"] = r.composeMeta()

	return req, diags
}

func (r *rumRetentionFilterResource) buildRumRetentionFilterUpdateRequestBody(ctx context.Context, state *rumRetentionFilterModel, sendCrossProductSampling bool) (*datadogV2.RUMRetentionFilterUpdateRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	attributes := datadogV2.NewRUMRetentionFilterUpdateAttributesWithDefaults()

	attributes.SetName(state.Name.ValueString())
	attributes.SetEventType(datadogV2.RUMRetentionFilterEventType(state.EventType.ValueString()))
	attributes.SetSampleRate(state.SampleRate.ValueFloat64())

	if !state.Query.IsNull() {
		attributes.SetQuery(state.Query.ValueString())
	}

	if !state.Enabled.IsNull() {
		attributes.SetEnabled(state.Enabled.ValueBool())
	}

	if sendCrossProductSampling && !state.CrossProductSampling.IsNull() && !state.CrossProductSampling.IsUnknown() {
		updateCps, cpsDiags := crossProductSamplingUpdate(ctx, state.CrossProductSampling)
		diags.Append(cpsDiags...)
		if diags.HasError() {
			return nil, diags
		}
		attributes.SetCrossProductSampling(*updateCps)
	}

	req := datadogV2.NewRUMRetentionFilterUpdateRequestWithDefaults()
	req.Data = *datadogV2.NewRUMRetentionFilterUpdateDataWithDefaults()

	req.Data.SetId(state.ID.ValueString())
	req.Data.SetType(datadogV2.RUMRETENTIONFILTERTYPE_RETENTION_FILTERS)
	req.Data.SetAttributes(*attributes)

	req.Data.AdditionalProperties = make(map[string]any)
	req.Data.AdditionalProperties["meta"] = r.composeMeta()

	return req, diags
}

// crossProductSamplingUpdate keeps only the writable fields the plan knows, so the API leaves the others as they are.
func crossProductSamplingUpdate(ctx context.Context, planned types.Object) (*datadogV2.RUMCrossProductSamplingUpdate, diag.Diagnostics) {
	var cps rumRetentionFilterCrossProductSamplingModel
	diags := planned.As(ctx, &cps, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}
	update := datadogV2.NewRUMCrossProductSamplingUpdate()
	if !cps.TraceEnabled.IsNull() && !cps.TraceEnabled.IsUnknown() {
		update.SetTraceEnabled(cps.TraceEnabled.ValueBool())
	}
	if !cps.TraceSampleRate.IsNull() && !cps.TraceSampleRate.IsUnknown() {
		update.SetTraceSampleRate(cps.TraceSampleRate.ValueFloat64())
	}
	return update, diags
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

// float64MaxDecimalPlaces rejects values with more decimal places than the API keeps: it rounds rates on write, so a
// more precise value read back would differ from the configuration.
type float64MaxDecimalPlaces struct {
	places int
}

// float64DecimalPlacesTolerance absorbs binary rounding: 33.33 * 100 is 3332.9999999999995, not 3333.
const float64DecimalPlacesTolerance = 1e-6

func (v float64MaxDecimalPlaces) Description(context.Context) string {
	return fmt.Sprintf("value must have at most %d decimal places", v.places)
}

func (v float64MaxDecimalPlaces) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v float64MaxDecimalPlaces) ValidateFloat64(ctx context.Context, req validator.Float64Request, resp *validator.Float64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueFloat64()
	scaled := value * math.Pow10(v.places)
	if math.Abs(scaled-math.Round(scaled)) > float64DecimalPlacesTolerance {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Too many decimal places",
			fmt.Sprintf("%s must have at most %d decimal places, got %v", req.Path, v.places, value),
		)
	}
}
