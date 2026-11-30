package fwprovider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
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
		if d.HasError() {
			t.Fatalf("building object: %v", d)
		}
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

func TestRumRetentionFilterCreateBodyOmitsUnsetCrossProductSampling(t *testing.T) {
	r := &rumRetentionFilterResource{}
	body, diags := r.buildRumRetentionFilterCreateRequestBody(context.Background(), rumRetentionFilterTestModel(t, nil))
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	attrs := body.Data.GetAttributes()
	if _, ok := attrs.GetCrossProductSamplingOk(); ok {
		t.Fatal("cross_product_sampling must not be sent when it is not configured")
	}
}

func TestRumRetentionFilterCreateBodySendsCrossProductSampling(t *testing.T) {
	r := &rumRetentionFilterResource{}
	model := rumRetentionFilterTestModel(t, &rumRetentionFilterCrossProductSamplingModel{
		TraceEnabled:            types.BoolValue(true),
		TraceSampleRate:         types.Float64Value(40.5),
		SessionReplayEnabled:    types.BoolUnknown(),
		SessionReplaySampleRate: types.Float64Unknown(),
	})
	body, diags := r.buildRumRetentionFilterCreateRequestBody(context.Background(), model)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	attrs := body.Data.GetAttributes()
	cps, ok := attrs.GetCrossProductSamplingOk()
	if !ok {
		t.Fatal("cross_product_sampling must be sent when configured")
	}
	if cps.TraceSampleRate != 40.5 {
		t.Errorf("trace_sample_rate = %v, want 40.5", cps.TraceSampleRate)
	}
	if !cps.GetTraceEnabled() {
		t.Error("trace_enabled = false, want true")
	}
}

func TestRumRetentionFilterCreateBodyRequiresTraceSampleRate(t *testing.T) {
	r := &rumRetentionFilterResource{}
	model := rumRetentionFilterTestModel(t, &rumRetentionFilterCrossProductSamplingModel{
		TraceEnabled:            types.BoolValue(false),
		TraceSampleRate:         types.Float64Unknown(),
		SessionReplayEnabled:    types.BoolUnknown(),
		SessionReplaySampleRate: types.Float64Unknown(),
	})
	_, diags := r.buildRumRetentionFilterCreateRequestBody(context.Background(), model)
	if !diags.HasError() {
		t.Fatal("expected an error when trace_sample_rate is unknown on create")
	}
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
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	attrs := body.Data.GetAttributes()
	if _, ok := attrs.GetCrossProductSamplingOk(); ok {
		t.Fatal("cross_product_sampling must not be sent when it is not configured")
	}

	// Configured: send only the writable fields. The API does not accept session_replay_*.
	body, diags = r.buildRumRetentionFilterUpdateRequestBody(context.Background(), model, true)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	attrs = body.Data.GetAttributes()
	cps, ok := attrs.GetCrossProductSamplingOk()
	if !ok {
		t.Fatal("cross_product_sampling must be sent when configured")
	}
	if cps.GetTraceSampleRate() != 12 || !cps.GetTraceEnabled() {
		t.Errorf("unexpected cross_product_sampling: %+v", cps)
	}
	payload, err := json.Marshal(cps)
	if err != nil {
		t.Fatalf("marshalling cross_product_sampling: %v", err)
	}
	if strings.Contains(string(payload), "session_replay") {
		t.Errorf("session_replay_* must not be sent, got %s", payload)
	}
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
	if diags := r.updateState(context.Background(), state, resp); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	if state.CrossProductSampling.IsNull() || state.CrossProductSampling.IsUnknown() {
		t.Fatal("cross_product_sampling must be known after a response that contains it")
	}
	var got rumRetentionFilterCrossProductSamplingModel
	if diags := state.CrossProductSampling.As(context.Background(), &got, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got.TraceSampleRate.ValueFloat64() != 33.33 || !got.TraceEnabled.ValueBool() ||
		got.SessionReplaySampleRate.ValueFloat64() != 100 || !got.SessionReplayEnabled.ValueBool() {
		t.Errorf("unexpected state: %+v", got)
	}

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
	if diags := r.updateState(context.Background(), state2, resp2); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !state2.CrossProductSampling.IsNull() {
		t.Fatal("cross_product_sampling must be null when the API does not return it")
	}
}
