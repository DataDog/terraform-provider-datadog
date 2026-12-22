package fwprovider

import (
	"context"
	"fmt"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

const (
	telemetryQuotaMaxLimit                  = 1_000_000_000_000
	telemetryQuotaMaxNotificationThresholds = 10
	telemetryQuotaMaxNotificationTargets    = 10
)

type telemetryQuotaModel struct {
	ID                     types.String `tfsdk:"id"`
	Origin                 types.String `tfsdk:"origin"`
	Granularity            types.String `tfsdk:"granularity"`
	Name                   types.String `tfsdk:"name"`
	Limit                  types.Int64  `tfsdk:"limit"`
	SamplingRate           types.Int64  `tfsdk:"sampling_rate"`
	SamplingThreshold      types.Int64  `tfsdk:"sampling_threshold"`
	DroppingThreshold      types.Int64  `tfsdk:"dropping_threshold"`
	Enabled                types.Bool   `tfsdk:"enabled"`
	NotificationThresholds types.List   `tfsdk:"notification_thresholds"`
	Status                 types.String `tfsdk:"status"`
	CreatedBy              types.String `tfsdk:"created_by"`
	CreatedAt              types.String `tfsdk:"created_at"`
	UpdatedAt              types.String `tfsdk:"updated_at"`
}

// telemetryQuotaNotificationThresholdModel mirrors datadogV2.TelemetryQuotaNotificationThreshold.
type telemetryQuotaNotificationThresholdModel struct {
	Threshold types.Int64 `tfsdk:"threshold"`
	Targets   types.List  `tfsdk:"targets"`
}

var telemetryQuotaNotificationThresholdObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"threshold": types.Int64Type,
	"targets":   types.ListType{ElemType: types.StringType},
}}

func telemetryQuotaSchema() schema.Schema {
	return schema.Schema{
		Description: "Provides a Datadog Telemetry Quota resource. Telemetry quotas cap the number of logs, spans, or metrics an organization ingests in each daily or monthly window, and can notify, sample, or drop events as usage approaches or exceeds the limit. " +
			"This resource is in Preview and may change. " +
			"Managing quotas requires the `telemetry_quota_write` permission. Creating or enabling a quota that samples or drops events (one that sets `sampling_rate`/`sampling_threshold` or `dropping_threshold`) also requires the `telemetry_quotas_enforce` permission. " +
			"A `409 Conflict` error on create means a quota with the same origin, granularity, and scope already exists; import it instead of creating a new one.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The UUID of the telemetry quota.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"origin": schema.StringAttribute{
				Required:      true,
				Description:   "The telemetry source the quota applies to. Changing this value replaces the quota.",
				Validators:    []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewTelemetryQuotaOriginFromValue)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"granularity": schema.StringAttribute{
				Required:      true,
				Description:   "The length of the quota window. Changing this value replaces the quota.",
				Validators:    []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewTelemetryQuotaGranularityFromValue)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the quota. At most 200 characters.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 200)},
			},
			"limit": schema.Int64Attribute{
				Required:    true,
				Description: "The maximum number of events allowed in each quota window.",
				Validators:  []validator.Int64{int64validator.Between(1, telemetryQuotaMaxLimit)},
			},
			"sampling_rate": schema.Int64Attribute{
				Optional:    true,
				Description: "The percentage of events to keep while the quota is sampling. Must be set together with `sampling_threshold`. Not supported when `origin` is `metrics`. Removing it turns sampling off.",
				Validators: []validator.Int64{
					int64validator.Between(1, 99),
					int64validator.AlsoRequires(path.MatchRoot("sampling_threshold")),
				},
			},
			"sampling_threshold": schema.Int64Attribute{
				Optional:    true,
				Description: "The percentage of the limit above which events are sampled. Must be set together with `sampling_rate`. Not supported when `origin` is `metrics`. Removing it turns sampling off.",
				Validators: []validator.Int64{
					int64validator.Between(1, 149),
					int64validator.AlsoRequires(path.MatchRoot("sampling_rate")),
				},
			},
			"dropping_threshold": schema.Int64Attribute{
				Optional:    true,
				Description: "The percentage of the limit above which all events are dropped. Must be greater than `sampling_threshold` when both are set. Removing it turns dropping off.",
				Validators:  []validator.Int64{int64validator.Between(1, 150)},
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the quota is enforced.",
			},
			"notification_thresholds": schema.ListNestedAttribute{
				Optional:    true,
				Description: "The usage percentages at which notifications are sent, and the targets that receive them. Updating this list replaces all of the quota's notification thresholds. At most 10 thresholds, each unique.",
				Validators:  []validator.List{listvalidator.SizeAtMost(telemetryQuotaMaxNotificationThresholds)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"threshold": schema.Int64Attribute{
							Required:    true,
							Description: "The percentage of the quota limit at which notifications are sent.",
							Validators:  []validator.Int64{int64validator.Between(0, 150)},
						},
						"targets": schema.ListAttribute{
							Required:    true,
							ElementType: types.StringType,
							Description: "The notification targets, such as `@user@example.com` or `@slack-channel`. Between 1 and 10 targets, each at most 200 characters.",
							Validators: []validator.List{
								listvalidator.SizeBetween(1, telemetryQuotaMaxNotificationTargets),
								listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 200)),
							},
						},
					},
				},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The current enforcement status of the quota: `ok` (no notification threshold crossed), `notified` (a notification threshold was crossed, but events aren't limited), `quota_met` (usage reached the limit, but no sampling or dropping applies yet), `sampling`, `dropping`, or `disabled`.",
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				Description:   "The UUID of the user who created the quota.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				Description:   "The time the quota was created, in RFC 3339 format.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "The time the quota was last updated, in RFC 3339 format.",
			},
		},
	}
}

func telemetryQuotaKnown(v attr.Value) bool {
	return !v.IsNull() && !v.IsUnknown()
}

// validateTelemetryQuotaConfig checks the cross-attribute rules that the per-attribute
// validators can't express. Unknown values are skipped; the API validates them at apply time.
func validateTelemetryQuotaConfig(ctx context.Context, config telemetryQuotaModel) diag.Diagnostics {
	var diags diag.Diagnostics

	if config.Origin.ValueString() == string(datadogV2.TELEMETRYQUOTAORIGIN_METRICS) {
		for _, attribute := range []struct {
			name  string
			value types.Int64
		}{
			{"sampling_rate", config.SamplingRate},
			{"sampling_threshold", config.SamplingThreshold},
		} {
			if !attribute.value.IsNull() {
				diags.AddAttributeError(path.Root(attribute.name), "Sampling not supported for metrics quotas", fmt.Sprintf("%#q can't be set when `origin` is `metrics`.", attribute.name))
			}
		}
	}

	if telemetryQuotaKnown(config.DroppingThreshold) && telemetryQuotaKnown(config.SamplingThreshold) &&
		config.DroppingThreshold.ValueInt64() <= config.SamplingThreshold.ValueInt64() {
		diags.AddAttributeError(path.Root("dropping_threshold"), "Invalid dropping threshold", "`dropping_threshold` must be greater than `sampling_threshold`.")
	}

	if telemetryQuotaKnown(config.NotificationThresholds) {
		var thresholds []telemetryQuotaNotificationThresholdModel
		diags.Append(config.NotificationThresholds.ElementsAs(ctx, &thresholds, true)...)
		if diags.HasError() {
			return diags
		}
		seen := make(map[int64]bool, len(thresholds))
		for i, t := range thresholds {
			if !telemetryQuotaKnown(t.Threshold) {
				continue
			}
			if seen[t.Threshold.ValueInt64()] {
				diags.AddAttributeError(path.Root("notification_thresholds").AtListIndex(i).AtName("threshold"), "Duplicate notification threshold", fmt.Sprintf("Each notification threshold must be unique; %d is set more than once.", t.Threshold.ValueInt64()))
			}
			seen[t.Threshold.ValueInt64()] = true
		}
	}

	return diags
}

func buildTelemetryQuotaNotificationThresholds(ctx context.Context, list types.List) ([]datadogV2.TelemetryQuotaNotificationThreshold, diag.Diagnostics) {
	// A non-nil empty slice is serialized as `[]`, which clears the thresholds on update.
	out := []datadogV2.TelemetryQuotaNotificationThreshold{}
	if list.IsNull() || list.IsUnknown() {
		return out, nil
	}
	var thresholds []telemetryQuotaNotificationThresholdModel
	diags := list.ElementsAs(ctx, &thresholds, false)
	if diags.HasError() {
		return nil, diags
	}
	for _, t := range thresholds {
		targets := []string{}
		diags.Append(t.Targets.ElementsAs(ctx, &targets, false)...)
		if diags.HasError() {
			return nil, diags
		}
		out = append(out, *datadogV2.NewTelemetryQuotaNotificationThreshold(targets, telemetryQuotaInt32(t.Threshold)))
	}
	return out, diags
}

func buildTelemetryQuotaCreate(ctx context.Context, plan telemetryQuotaModel) (datadogV2.TelemetryQuotaCreateRequest, diag.Diagnostics) {
	attributes := datadogV2.NewTelemetryQuotaCreateAttributes(
		datadogV2.TelemetryQuotaGranularity(plan.Granularity.ValueString()),
		plan.Limit.ValueInt64(),
		plan.Name.ValueString(),
		datadogV2.TelemetryQuotaOrigin(plan.Origin.ValueString()),
	)
	if telemetryQuotaKnown(plan.Enabled) {
		attributes.SetEnabled(plan.Enabled.ValueBool())
	}
	if telemetryQuotaKnown(plan.SamplingRate) {
		attributes.SetSamplingRate(telemetryQuotaInt32(plan.SamplingRate))
	}
	if telemetryQuotaKnown(plan.SamplingThreshold) {
		attributes.SetSamplingThreshold(telemetryQuotaInt32(plan.SamplingThreshold))
	}
	if telemetryQuotaKnown(plan.DroppingThreshold) {
		attributes.SetDroppingThreshold(telemetryQuotaInt32(plan.DroppingThreshold))
	}

	var diags diag.Diagnostics
	if telemetryQuotaKnown(plan.NotificationThresholds) {
		thresholds, d := buildTelemetryQuotaNotificationThresholds(ctx, plan.NotificationThresholds)
		diags.Append(d...)
		if diags.HasError() {
			return datadogV2.TelemetryQuotaCreateRequest{}, diags
		}
		attributes.SetNotificationThresholds(thresholds)
	}

	data := datadogV2.NewTelemetryQuotaCreateData(*attributes, datadogV2.TELEMETRYQUOTATYPE_TELEMETRY_QUOTA)
	return *datadogV2.NewTelemetryQuotaCreateRequest(*data), diags
}

// buildTelemetryQuotaUpdate builds a PATCH body containing only the attributes that differ
// between plan and state. `origin` and `granularity` are never sent: changing them replaces
// the quota. Sampling and dropping are turned off by sending `0`. The boolean result reports
// whether any attribute changed.
func buildTelemetryQuotaUpdate(ctx context.Context, plan, state telemetryQuotaModel) (datadogV2.TelemetryQuotaUpdateRequest, bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	attributes := datadogV2.NewTelemetryQuotaUpdateAttributes()
	changed := false

	if !plan.Name.Equal(state.Name) {
		attributes.SetName(plan.Name.ValueString())
		changed = true
	}
	if !plan.Limit.Equal(state.Limit) {
		attributes.SetLimit(plan.Limit.ValueInt64())
		changed = true
	}
	if !plan.Enabled.Equal(state.Enabled) && telemetryQuotaKnown(plan.Enabled) {
		attributes.SetEnabled(plan.Enabled.ValueBool())
		changed = true
	}
	// Sampling rate and threshold are set and cleared together, so send both when either changes.
	if !plan.SamplingRate.Equal(state.SamplingRate) || !plan.SamplingThreshold.Equal(state.SamplingThreshold) {
		attributes.SetSamplingRate(telemetryQuotaInt32(plan.SamplingRate))
		attributes.SetSamplingThreshold(telemetryQuotaInt32(plan.SamplingThreshold))
		changed = true
	}
	if !plan.DroppingThreshold.Equal(state.DroppingThreshold) {
		attributes.SetDroppingThreshold(telemetryQuotaInt32(plan.DroppingThreshold))
		changed = true
	}
	if !plan.NotificationThresholds.Equal(state.NotificationThresholds) {
		thresholds, d := buildTelemetryQuotaNotificationThresholds(ctx, plan.NotificationThresholds)
		diags.Append(d...)
		if diags.HasError() {
			return datadogV2.TelemetryQuotaUpdateRequest{}, false, diags
		}
		attributes.SetNotificationThresholds(thresholds)
		changed = true
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		diags.AddError("Invalid telemetry quota ID", fmt.Sprintf("%q is not a valid UUID: %s", state.ID.ValueString(), err))
		return datadogV2.TelemetryQuotaUpdateRequest{}, false, diags
	}
	data := datadogV2.NewTelemetryQuotaUpdateData(*attributes, id, datadogV2.TELEMETRYQUOTATYPE_TELEMETRY_QUOTA)
	return *datadogV2.NewTelemetryQuotaUpdateRequest(*data), changed, diags
}

// flattenTelemetryQuota copies an API quota into state. `status` is only returned by GET,
// so it is only updated when the response includes it.
func flattenTelemetryQuota(ctx context.Context, state *telemetryQuotaModel, data datadogV2.TelemetryQuotaData) diag.Diagnostics {
	var diags diag.Diagnostics
	if data.UnparsedObject != nil || data.Attributes.UnparsedObject != nil {
		diags.AddError("Invalid telemetry quota response", "Unable to decode the telemetry quota response.")
		return diags
	}
	attributes := data.Attributes

	state.ID = types.StringValue(data.Id.String())
	state.Origin = types.StringValue(string(attributes.Origin))
	state.Granularity = types.StringValue(string(attributes.Granularity))
	state.Name = types.StringValue(attributes.Name)
	state.Limit = types.Int64Value(attributes.Limit)
	state.Enabled = types.BoolValue(attributes.Enabled)
	state.SamplingRate = telemetryQuotaOptionalInt(attributes.SamplingRate)
	state.SamplingThreshold = telemetryQuotaOptionalInt(attributes.SamplingThreshold)
	state.DroppingThreshold = telemetryQuotaOptionalInt(attributes.DroppingThreshold)
	if attributes.Status != nil {
		state.Status = types.StringValue(string(*attributes.Status))
	} else if !telemetryQuotaKnown(state.Status) {
		state.Status = types.StringNull()
	}
	if attributes.CreatedBy != nil {
		state.CreatedBy = types.StringValue(attributes.CreatedBy.String())
	} else {
		state.CreatedBy = types.StringNull()
	}
	state.CreatedAt = types.StringValue(attributes.CreatedAt.Format(time.RFC3339))
	state.UpdatedAt = types.StringValue(attributes.UpdatedAt.Format(time.RFC3339))

	// The API always returns a list. Keep the attribute null when it's empty and wasn't
	// configured, so configurations that omit notification_thresholds show no diff.
	if len(attributes.NotificationThresholds) == 0 && (state.NotificationThresholds.IsNull() || state.NotificationThresholds.IsUnknown()) {
		state.NotificationThresholds = types.ListNull(telemetryQuotaNotificationThresholdObjectType)
		return diags
	}
	thresholds := make([]telemetryQuotaNotificationThresholdModel, 0, len(attributes.NotificationThresholds))
	for _, t := range attributes.NotificationThresholds {
		targets, d := types.ListValueFrom(ctx, types.StringType, t.Targets)
		diags.Append(d...)
		thresholds = append(thresholds, telemetryQuotaNotificationThresholdModel{
			Threshold: types.Int64Value(int64(t.Threshold)),
			Targets:   targets,
		})
	}
	list, d := types.ListValueFrom(ctx, telemetryQuotaNotificationThresholdObjectType, thresholds)
	diags.Append(d...)
	state.NotificationThresholds = list
	return diags
}

// telemetryQuotaInt32 converts a percentage attribute to the API's int32. The schema limits
// these attributes to 0-150, and a null value converts to 0, which turns the setting off.
func telemetryQuotaInt32(v types.Int64) int32 {
	return int32(v.ValueInt64()) //nolint:gosec // schema-validated range 0-150 fits int32
}

// telemetryQuotaOptionalInt maps an optional percentage from the API into state. `0` is the
// API's "off" value and never valid in the schema (minimum 1), so it is treated as unset;
// otherwise an echoed `0` after turning sampling or dropping off would make state disagree
// with a configuration that omits the attribute.
func telemetryQuotaOptionalInt(v *int32) types.Int64 {
	if v == nil || *v == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*v))
}
