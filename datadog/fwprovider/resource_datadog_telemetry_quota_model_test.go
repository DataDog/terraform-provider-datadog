package fwprovider

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

const telemetryQuotaTestID = "3f1b2c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"

func telemetryQuotaTestThresholds(t *testing.T, thresholds map[int64][]string, order ...int64) types.List {
	t.Helper()
	values := make([]attr.Value, 0, len(order))
	for _, threshold := range order {
		targets, d := types.ListValueFrom(context.Background(), types.StringType, thresholds[threshold])
		require.False(t, d.HasError(), "%v", d)
		obj, d := types.ObjectValue(telemetryQuotaNotificationThresholdObjectType.AttrTypes, map[string]attr.Value{
			"threshold": types.Int64Value(threshold),
			"targets":   targets,
		})
		require.False(t, d.HasError(), "%v", d)
		values = append(values, obj)
	}
	list, d := types.ListValue(telemetryQuotaNotificationThresholdObjectType, values)
	require.False(t, d.HasError(), "%v", d)
	return list
}

func telemetryQuotaTestModel() telemetryQuotaModel {
	return telemetryQuotaModel{
		ID:                     types.StringValue(telemetryQuotaTestID),
		Origin:                 types.StringValue("logs"),
		Granularity:            types.StringValue("daily"),
		Name:                   types.StringValue("quota"),
		Limit:                  types.Int64Value(1000),
		SamplingRate:           types.Int64Value(50),
		SamplingThreshold:      types.Int64Value(100),
		DroppingThreshold:      types.Int64Value(120),
		Enabled:                types.BoolValue(false),
		NotificationThresholds: types.ListNull(telemetryQuotaNotificationThresholdObjectType),
		Status:                 types.StringValue("disabled"),
		CreatedBy:              types.StringValue("11111111-2222-3333-4444-555555555555"),
		CreatedAt:              types.StringValue("2026-12-16T10:00:00Z"),
		UpdatedAt:              types.StringValue("2026-12-16T10:00:00Z"),
	}
}

// telemetryQuotaUpdateJSON returns the attributes the update request would send.
func telemetryQuotaUpdateJSON(t *testing.T, req datadogV2.TelemetryQuotaUpdateRequest) map[string]interface{} {
	t.Helper()
	encoded, err := json.Marshal(req)
	require.NoError(t, err)
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(encoded, &body))
	data := body["data"].(map[string]interface{})
	require.Equal(t, "telemetry_quota", data["type"])
	require.Equal(t, telemetryQuotaTestID, data["id"])
	return data["attributes"].(map[string]interface{})
}

func TestTelemetryQuotaUpdateSendsOnlyChangedFields(t *testing.T) {
	ctx := context.Background()
	state := telemetryQuotaTestModel()

	plan := state
	_, changed, diags := buildTelemetryQuotaUpdate(ctx, plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.False(t, changed, "identical plan and state must not send a PATCH")

	plan.Name = types.StringValue("renamed")
	plan.Limit = types.Int64Value(2000)
	req, changed, diags := buildTelemetryQuotaUpdate(ctx, plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, changed)
	require.Equal(t, map[string]interface{}{"name": "renamed", "limit": float64(2000)}, telemetryQuotaUpdateJSON(t, req))
}

func TestTelemetryQuotaUpdateNeverSendsOriginOrGranularity(t *testing.T) {
	state := telemetryQuotaTestModel()
	plan := state
	plan.Origin = types.StringValue("spans")
	plan.Granularity = types.StringValue("monthly")
	plan.Enabled = types.BoolValue(true)
	req, changed, diags := buildTelemetryQuotaUpdate(context.Background(), plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, changed)
	attrs := telemetryQuotaUpdateJSON(t, req)
	require.Equal(t, map[string]interface{}{"enabled": true}, attrs)
}

func TestTelemetryQuotaUpdateRemovingSamplingAndDroppingSendsZero(t *testing.T) {
	state := telemetryQuotaTestModel()
	plan := state
	plan.SamplingRate = types.Int64Null()
	plan.SamplingThreshold = types.Int64Null()
	plan.DroppingThreshold = types.Int64Null()
	req, changed, diags := buildTelemetryQuotaUpdate(context.Background(), plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, changed)
	require.Equal(t, map[string]interface{}{
		"sampling_rate":      float64(0),
		"sampling_threshold": float64(0),
		"dropping_threshold": float64(0),
	}, telemetryQuotaUpdateJSON(t, req))
}

func TestTelemetryQuotaUpdateSendsBothSamplingFieldsWhenOneChanges(t *testing.T) {
	state := telemetryQuotaTestModel()
	plan := state
	plan.SamplingRate = types.Int64Value(25)
	req, _, diags := buildTelemetryQuotaUpdate(context.Background(), plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, map[string]interface{}{"sampling_rate": float64(25), "sampling_threshold": float64(100)}, telemetryQuotaUpdateJSON(t, req))
}

func TestTelemetryQuotaUpdateReplacesNotificationThresholds(t *testing.T) {
	state := telemetryQuotaTestModel()
	state.NotificationThresholds = telemetryQuotaTestThresholds(t, map[int64][]string{80: {"@a@example.com"}, 100: {"@b@example.com"}}, 80, 100)

	plan := state
	plan.NotificationThresholds = telemetryQuotaTestThresholds(t, map[int64][]string{90: {"@c@example.com", "@slack-ops"}}, 90)
	req, changed, diags := buildTelemetryQuotaUpdate(context.Background(), plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, changed)
	require.Equal(t, map[string]interface{}{
		"notification_thresholds": []interface{}{
			map[string]interface{}{"threshold": float64(90), "targets": []interface{}{"@c@example.com", "@slack-ops"}},
		},
	}, telemetryQuotaUpdateJSON(t, req))

	// Removing the attribute clears every threshold.
	plan.NotificationThresholds = types.ListNull(telemetryQuotaNotificationThresholdObjectType)
	req, changed, diags = buildTelemetryQuotaUpdate(context.Background(), plan, state)
	require.False(t, diags.HasError(), "%v", diags)
	require.True(t, changed)
	require.Equal(t, map[string]interface{}{"notification_thresholds": []interface{}{}}, telemetryQuotaUpdateJSON(t, req))
}

func TestTelemetryQuotaCreateRequest(t *testing.T) {
	plan := telemetryQuotaTestModel()
	plan.ID = types.StringUnknown()
	plan.NotificationThresholds = telemetryQuotaTestThresholds(t, map[int64][]string{80: {"@a@example.com"}}, 80)
	req, diags := buildTelemetryQuotaCreate(context.Background(), plan)
	require.False(t, diags.HasError(), "%v", diags)
	encoded, err := json.Marshal(req)
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"type":"telemetry_quota","attributes":{
		"origin":"logs","granularity":"daily","name":"quota","limit":1000,"enabled":false,
		"sampling_rate":50,"sampling_threshold":100,"dropping_threshold":120,
		"notification_thresholds":[{"threshold":80,"targets":["@a@example.com"]}]}}}`, string(encoded))

	plan = telemetryQuotaTestModel()
	plan.Origin = types.StringValue("metrics")
	plan.SamplingRate = types.Int64Null()
	plan.SamplingThreshold = types.Int64Null()
	plan.DroppingThreshold = types.Int64Null()
	req, diags = buildTelemetryQuotaCreate(context.Background(), plan)
	require.False(t, diags.HasError(), "%v", diags)
	encoded, err = json.Marshal(req)
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"type":"telemetry_quota","attributes":{
		"origin":"metrics","granularity":"daily","name":"quota","limit":1000,"enabled":false}}}`, string(encoded))
}

func TestTelemetryQuotaValidateConfig(t *testing.T) {
	ctx := context.Background()
	valid := telemetryQuotaTestModel()
	valid.NotificationThresholds = telemetryQuotaTestThresholds(t, map[int64][]string{80: {"@a"}, 100: {"@b"}}, 80, 100)
	require.False(t, validateTelemetryQuotaConfig(ctx, valid).HasError())

	metrics := telemetryQuotaTestModel()
	metrics.Origin = types.StringValue("metrics")
	diags := validateTelemetryQuotaConfig(ctx, metrics)
	require.Equal(t, 2, diags.ErrorsCount(), "%v", diags)

	metrics.SamplingRate = types.Int64Null()
	metrics.SamplingThreshold = types.Int64Null()
	require.False(t, validateTelemetryQuotaConfig(ctx, metrics).HasError(), "metrics quotas can still drop")

	dropping := telemetryQuotaTestModel()
	dropping.DroppingThreshold = types.Int64Value(100)
	require.True(t, validateTelemetryQuotaConfig(ctx, dropping).HasError(), "dropping_threshold must exceed sampling_threshold")

	unknown := telemetryQuotaTestModel()
	unknown.SamplingThreshold = types.Int64Unknown()
	require.False(t, validateTelemetryQuotaConfig(ctx, unknown).HasError())

	duplicate := telemetryQuotaTestModel()
	duplicate.NotificationThresholds = telemetryQuotaTestThresholds(t, map[int64][]string{80: {"@a"}}, 80, 80)
	require.True(t, validateTelemetryQuotaConfig(ctx, duplicate).HasError())
}

func TestTelemetryQuotaFlatten(t *testing.T) {
	ctx := context.Background()
	created := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	attrs := datadogV2.NewTelemetryQuotaAttributes(created, true, datadogV2.TELEMETRYQUOTAGRANULARITY_MONTHLY, 500, "flattened",
		[]datadogV2.TelemetryQuotaNotificationThreshold{}, datadogV2.TELEMETRYQUOTAORIGIN_SPANS, created.Add(time.Hour))
	attrs.SetDroppingThreshold(130)
	data := datadogV2.NewTelemetryQuotaData(*attrs, uuid.MustParse(telemetryQuotaTestID), datadogV2.TELEMETRYQUOTATYPE_TELEMETRY_QUOTA)

	state := telemetryQuotaTestModel()
	require.False(t, flattenTelemetryQuota(ctx, &state, *data).HasError())
	require.Equal(t, "spans", state.Origin.ValueString())
	require.Equal(t, "monthly", state.Granularity.ValueString())
	require.Equal(t, int64(500), state.Limit.ValueInt64())
	require.True(t, state.SamplingRate.IsNull())
	require.True(t, state.SamplingThreshold.IsNull())
	require.Equal(t, int64(130), state.DroppingThreshold.ValueInt64())
	require.True(t, state.CreatedBy.IsNull())
	require.Equal(t, "2026-12-16T11:00:00Z", state.UpdatedAt.ValueString())
	require.Equal(t, "disabled", state.Status.ValueString(), "status is kept when the response omits it")
	require.True(t, state.NotificationThresholds.IsNull(), "an empty list stays null when not configured")

	// An unknown status becomes null when the response omits it, and an empty list stays
	// empty when it was configured as empty.
	state.Status = types.StringUnknown()
	state.NotificationThresholds = telemetryQuotaTestThresholds(t, nil)
	attrs.SetStatus(datadogV2.TELEMETRYQUOTASTATUS_OK)
	attrs.Status = nil
	data.Attributes = *attrs
	require.False(t, flattenTelemetryQuota(ctx, &state, *data).HasError())
	require.True(t, state.Status.IsNull())
	require.False(t, state.NotificationThresholds.IsNull())
	require.Empty(t, state.NotificationThresholds.Elements())

	attrs.SetStatus(datadogV2.TELEMETRYQUOTASTATUS_SAMPLING)
	attrs.NotificationThresholds = []datadogV2.TelemetryQuotaNotificationThreshold{*datadogV2.NewTelemetryQuotaNotificationThreshold([]string{"@a"}, 75)}
	data.Attributes = *attrs
	require.False(t, flattenTelemetryQuota(ctx, &state, *data).HasError())
	require.Equal(t, "sampling", state.Status.ValueString())
	require.Equal(t, telemetryQuotaTestThresholds(t, map[int64][]string{75: {"@a"}}, 75), state.NotificationThresholds)

	// `0` is the API's "off" value; if a response echoes it, state stays null.
	attrs.SetSamplingRate(0)
	attrs.SetSamplingThreshold(0)
	attrs.SetDroppingThreshold(0)
	data.Attributes = *attrs
	require.False(t, flattenTelemetryQuota(ctx, &state, *data).HasError())
	require.True(t, state.SamplingRate.IsNull())
	require.True(t, state.SamplingThreshold.IsNull())
	require.True(t, state.DroppingThreshold.IsNull())
}
