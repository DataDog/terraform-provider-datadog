package fwprovider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryRumRetentionFilterOperation(t *testing.T) {
	attempts := 0

	err := retryRumRetentionFilterOperation(t.Context(), func() (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return &http.Response{StatusCode: http.StatusConflict}, datadog.GenericOpenAPIError{
				ErrorMessage: "409 Conflict",
				ErrorBody:    []byte("ConcurrentModification: retry"),
			}
		}
		return nil, nil
	})

	require.NoError(t, err)
	assert.Equal(t, 2, attempts)
}

func TestIsRumRetentionFilterConcurrentModification(t *testing.T) {
	tests := map[string]struct {
		err       error
		httpResp  *http.Response
		wantRetry bool
	}{
		"concurrent modification conflict": {
			err:       datadog.GenericOpenAPIError{ErrorMessage: "409 Conflict", ErrorBody: []byte("ConcurrentModification: retry")},
			httpResp:  &http.Response{StatusCode: http.StatusConflict},
			wantRetry: true,
		},
		"other conflict": {
			err:       errors.New("duplicate retention filter"),
			httpResp:  &http.Response{StatusCode: http.StatusConflict},
			wantRetry: false,
		},
		"plain concurrency error": {
			err:       errors.New("ConcurrentModification: retry"),
			httpResp:  &http.Response{StatusCode: http.StatusConflict},
			wantRetry: false,
		},
		"server error": {
			err:       errors.New("ConcurrentModification: retry"),
			httpResp:  &http.Response{StatusCode: http.StatusInternalServerError},
			wantRetry: false,
		},
		"missing response": {
			err:       errors.New("ConcurrentModification: retry"),
			wantRetry: false,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.wantRetry, isRumRetentionFilterConcurrentModification(test.err, test.httpResp))
		})
	}
}

func rumRetentionFilterTestModel(t *testing.T, cps *rumRetentionFilterCrossProductSamplingModel) *rumRetentionFilterModel {
	t.Helper()

	obj := types.ObjectUnknown(rumRetentionFilterCrossProductSamplingAttrTypes)
	if cps != nil {
		v, d := types.ObjectValueFrom(context.Background(), rumRetentionFilterCrossProductSamplingAttrTypes, *cps)
		require.False(t, d.HasError(), "building object: %v", d)
		obj = v
	}

	return &rumRetentionFilterModel{
		ID:                   types.StringValue("filter-id"),
		ApplicationID:        types.StringValue("app-id"),
		Name:                 types.StringValue("name"),
		EventType:            types.StringValue("session"),
		SampleRate:           types.Float64Value(25),
		Query:                types.StringValue(""),
		Enabled:              types.BoolValue(true),
		CrossProductSampling: obj,
	}
}

func TestRumRetentionFilterCreateBodyNeverSendsCrossProductSampling(t *testing.T) {
	r := &rumRetentionFilterResource{}
	model := rumRetentionFilterTestModel(t, &rumRetentionFilterCrossProductSamplingModel{
		TraceEnabled:            types.BoolValue(true),
		TraceSampleRate:         types.Float64Value(40.5),
		SessionReplayEnabled:    types.BoolUnknown(),
		SessionReplaySampleRate: types.Float64Unknown(),
	})
	// Even when configured: the create endpoint would also require session_replay_sample_rate, so Create applies
	// cross_product_sampling with a follow-up update.
	body, diags := r.buildRumRetentionFilterCreateRequestBody(model)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	attrs := body.Data.GetAttributes()
	_, ok := attrs.GetCrossProductSamplingOk()
	assert.False(t, ok, "cross_product_sampling must not be sent on create")
}

func TestRumRetentionFilterUpdateBodySendsPartialCrossProductSampling(t *testing.T) {
	r := &rumRetentionFilterResource{}
	// Only trace_enabled configured on a new filter: trace_sample_rate is unknown in the plan and must be left out,
	// so the API keeps its current value.
	model := rumRetentionFilterTestModel(t, &rumRetentionFilterCrossProductSamplingModel{
		TraceEnabled:            types.BoolValue(true),
		TraceSampleRate:         types.Float64Unknown(),
		SessionReplayEnabled:    types.BoolUnknown(),
		SessionReplaySampleRate: types.Float64Unknown(),
	})
	body, diags := r.buildRumRetentionFilterUpdateRequestBody(context.Background(), model, true)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	attrs := body.Data.GetAttributes()
	cps, ok := attrs.GetCrossProductSamplingOk()
	require.True(t, ok, "cross_product_sampling must be sent when configured")
	assert.True(t, cps.GetTraceEnabled())
	_, ok = cps.GetTraceSampleRateOk()
	assert.False(t, ok, "trace_sample_rate must not be sent when it is not configured")
}

func TestRumRetentionFilterUpdateBodyOnlySendsConfiguredCrossProductSampling(t *testing.T) {
	r := &rumRetentionFilterResource{}
	model := rumRetentionFilterTestModel(t, &rumRetentionFilterCrossProductSamplingModel{
		TraceEnabled:            types.BoolValue(true),
		TraceSampleRate:         types.Float64Value(12),
		SessionReplayEnabled:    types.BoolValue(true),
		SessionReplaySampleRate: types.Float64Value(100),
	})

	// Omitted from configuration: the plan holds refreshed live values, which must not be written back.
	body, diags := r.buildRumRetentionFilterUpdateRequestBody(context.Background(), model, false)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	attrs := body.Data.GetAttributes()
	_, ok := attrs.GetCrossProductSamplingOk()
	assert.False(t, ok, "cross_product_sampling must not be sent when it is not configured")

	// Configured: send only the writable fields. The API does not accept session_replay_*.
	body, diags = r.buildRumRetentionFilterUpdateRequestBody(context.Background(), model, true)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	attrs = body.Data.GetAttributes()
	cps, ok := attrs.GetCrossProductSamplingOk()
	require.True(t, ok, "cross_product_sampling must be sent when configured")
	assert.Equal(t, 12.0, cps.GetTraceSampleRate())
	assert.True(t, cps.GetTraceEnabled())
	payload, err := json.Marshal(cps)
	require.NoError(t, err)
	assert.NotContains(t, string(payload), "session_replay", "session_replay_* must not be sent")
}

func TestRumRetentionFilterUpdateStateMapsCrossProductSampling(t *testing.T) {
	r := &rumRetentionFilterResource{}
	cps := datadogV2.NewRumCrossProductSampling()
	cps.SetTraceEnabled(true)
	cps.SetTraceSampleRate(33.33)
	cps.SetSessionReplayEnabled(true)
	cps.SetSessionReplaySampleRate(100)

	attrs := datadogV2.NewRumRetentionFilterAttributes()
	attrs.SetName("name")
	attrs.SetEventType(datadogV2.RUMRETENTIONFILTEREVENTTYPE_SESSION)
	attrs.SetSampleRate(25)
	attrs.SetCrossProductSampling(*cps)

	data := datadogV2.NewRumRetentionFilterData()
	data.SetId("filter-id")
	data.SetAttributes(*attrs)
	resp := datadogV2.NewRumRetentionFilterResponse()
	resp.SetData(*data)

	state := rumRetentionFilterTestModel(t, nil)
	diags := r.updateState(context.Background(), state, resp)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)

	require.False(t, state.CrossProductSampling.IsNull() || state.CrossProductSampling.IsUnknown(),
		"cross_product_sampling must be known after a response that contains it")
	var got rumRetentionFilterCrossProductSamplingModel
	diags = state.CrossProductSampling.As(context.Background(), &got, basetypes.ObjectAsOptions{})
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	assert.Equal(t, 33.33, got.TraceSampleRate.ValueFloat64())
	assert.True(t, got.TraceEnabled.ValueBool())
	assert.Equal(t, 100.0, got.SessionReplaySampleRate.ValueFloat64())
	assert.True(t, got.SessionReplayEnabled.ValueBool())

	// A response without the object must resolve to null, never stay unknown.
	attrs2 := datadogV2.NewRumRetentionFilterAttributes()
	attrs2.SetName("name")
	attrs2.SetEventType(datadogV2.RUMRETENTIONFILTEREVENTTYPE_SESSION)
	attrs2.SetSampleRate(25)
	data2 := datadogV2.NewRumRetentionFilterData()
	data2.SetId("filter-id")
	data2.SetAttributes(*attrs2)
	resp2 := datadogV2.NewRumRetentionFilterResponse()
	resp2.SetData(*data2)

	state2 := rumRetentionFilterTestModel(t, nil)
	diags = r.updateState(context.Background(), state2, resp2)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	assert.True(t, state2.CrossProductSampling.IsNull(), "cross_product_sampling must be null when the API does not return it")
}

func TestFloat64MaxDecimalPlaces(t *testing.T) {
	cases := []struct {
		name      string
		value     types.Float64
		wantError bool
	}{
		{name: "integer", value: types.Float64Value(25), wantError: false},
		{name: "one decimal", value: types.Float64Value(50.5), wantError: false},
		{name: "two decimals not exact in binary", value: types.Float64Value(33.33), wantError: false},
		{name: "two decimals near the upper bound", value: types.Float64Value(99.99), wantError: false},
		{name: "three decimals", value: types.Float64Value(33.333), wantError: true},
		{name: "tiny fraction", value: types.Float64Value(0.001), wantError: true},
		{name: "null", value: types.Float64Null(), wantError: false},
		{name: "unknown", value: types.Float64Unknown(), wantError: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.Float64Request{Path: path.Root("rate"), ConfigValue: tc.value}
			resp := &validator.Float64Response{}
			float64MaxDecimalPlaces{places: 2}.ValidateFloat64(context.Background(), req, resp)
			assert.Equal(t, tc.wantError, resp.Diagnostics.HasError(), "diagnostics: %v", resp.Diagnostics)
		})
	}
}
