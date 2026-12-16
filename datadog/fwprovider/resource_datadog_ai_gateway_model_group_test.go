package fwprovider

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func aiGatewayModelGroupTestJSON(t *testing.T, value interface{}) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	// Round-trip through a map so keys are compared in a stable order.
	var decoded map[string]interface{}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	normalized, _ := json.Marshal(decoded)
	return string(normalized)
}

func TestBuildAiGatewayModelGroupUpdateAttributes(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name  string
		state aiGatewayModelGroupModel
		want  map[string]interface{}
	}{
		{
			name: "removed fields are sent as their clear values",
			state: aiGatewayModelGroupModel{
				ID:                types.StringValue("7"),
				Name:              types.StringValue("coding"),
				ModelIDs:          types.SetNull(types.Int64Type),
				ProviderIDs:       types.SetNull(types.Int64Type),
				RoutingRuleSlugs:  types.SetNull(types.StringType),
				AllowFastMode:     types.BoolValue(true),
				MaxReasoningLevel: types.StringNull(),
			},
			want: map[string]interface{}{
				"name":                "coding",
				"allow_fast_mode":     true,
				"model_ids":           []interface{}{},
				"provider_ids":        []interface{}{},
				"routing_rule_slugs":  []interface{}{},
				"max_reasoning_level": nil,
			},
		},
		{
			name: "fields configured as empty sets are sent as []",
			state: aiGatewayModelGroupModel{
				ID:                types.StringValue("7"),
				Name:              types.StringValue("coding"),
				ModelIDs:          types.SetValueMust(types.Int64Type, []attr.Value{}),
				ProviderIDs:       types.SetValueMust(types.Int64Type, []attr.Value{}),
				RoutingRuleSlugs:  types.SetValueMust(types.StringType, []attr.Value{}),
				AllowFastMode:     types.BoolValue(false),
				MaxReasoningLevel: types.StringNull(),
			},
			want: map[string]interface{}{
				"name":                "coding",
				"allow_fast_mode":     false,
				"model_ids":           []interface{}{},
				"provider_ids":        []interface{}{},
				"routing_rule_slugs":  []interface{}{},
				"max_reasoning_level": nil,
			},
		},
		{
			name: "configured fields are sent as configured",
			state: aiGatewayModelGroupModel{
				ID:                types.StringValue("7"),
				Name:              types.StringValue("coding"),
				ModelIDs:          types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(101)}),
				ProviderIDs:       types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(3)}),
				RoutingRuleSlugs:  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("coding-route")}),
				AllowFastMode:     types.BoolValue(false),
				MaxReasoningLevel: types.StringValue("high"),
			},
			want: map[string]interface{}{
				"name":                "coding",
				"allow_fast_mode":     false,
				"model_ids":           []interface{}{float64(101)},
				"provider_ids":        []interface{}{float64(3)},
				"routing_rule_slugs":  []interface{}{"coding-route"},
				"max_reasoning_level": "high",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attributes, diags := buildAiGatewayModelGroupUpdateAttributes(ctx, &tt.state, nil)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			got := aiGatewayModelGroupTestJSON(t, attributes)
			wantJSON, _ := json.Marshal(tt.want)
			if got != string(wantJSON) {
				t.Errorf("request body\n got: %s\nwant: %s", got, wantJSON)
			}
		})
	}
}

func TestBuildAiGatewayModelGroupCreateAttributes(t *testing.T) {
	state := aiGatewayModelGroupModel{
		Name:              types.StringValue("coding"),
		ModelIDs:          types.SetNull(types.Int64Type),
		ProviderIDs:       types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(3)}),
		RoutingRuleSlugs:  types.SetNull(types.StringType),
		AllowFastMode:     types.BoolValue(false),
		MaxReasoningLevel: types.StringNull(),
	}
	attributes, diags := buildAiGatewayModelGroupCreateAttributes(context.Background(), &state)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	got := aiGatewayModelGroupTestJSON(t, attributes)
	want := `{"allow_fast_mode":false,"name":"coding","provider_ids":[3]}`
	if got != want {
		t.Errorf("request body\n got: %s\nwant: %s", got, want)
	}
}

func TestUpdateAiGatewayModelGroupState(t *testing.T) {
	ctx := context.Background()
	var response datadogV2.AiGatewayModelGroupResponse
	body := `{"data":{"id":"7","type":"model-groups","attributes":{
		"name":"coding","allow_fast_mode":false,"max_reasoning_level":null,
		"model_ids":[101,102],"models":[],"provider_ids":[],"providers":[],
		"routing_rules":[{"slug":"coding-route"}],
		"created_at":"2026-11-01T00:00:00Z","updated_at":"2026-11-01T00:00:00Z"}}}`
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	tests := []struct {
		name          string
		priorProvider types.Set
		wantProvider  types.Set
	}{
		{"an omitted selection that the API returns empty is null", types.SetNull(types.Int64Type), types.SetNull(types.Int64Type)},
		{"a selection configured as empty stays empty", types.SetValueMust(types.Int64Type, []attr.Value{}), types.SetValueMust(types.Int64Type, []attr.Value{})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := aiGatewayModelGroupModel{
				ModelIDs:          types.SetNull(types.Int64Type),
				ProviderIDs:       tt.priorProvider,
				RoutingRuleSlugs:  types.SetNull(types.StringType),
				MaxReasoningLevel: types.StringValue("high"),
			}
			if diags := updateAiGatewayModelGroupState(ctx, &state, response.GetData()); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			want := aiGatewayModelGroupModel{
				ID:                types.StringValue("7"),
				Name:              types.StringValue("coding"),
				ModelIDs:          types.SetValueMust(types.Int64Type, []attr.Value{types.Int64Value(101), types.Int64Value(102)}),
				ProviderIDs:       tt.wantProvider,
				RoutingRuleSlugs:  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("coding-route")}),
				AllowFastMode:     types.BoolValue(false),
				MaxReasoningLevel: types.StringNull(),
			}
			for _, field := range []struct {
				name      string
				got, want attr.Value
			}{
				{"id", state.ID, want.ID},
				{"name", state.Name, want.Name},
				{"model_ids", state.ModelIDs, want.ModelIDs},
				{"provider_ids", state.ProviderIDs, want.ProviderIDs},
				{"routing_rule_slugs", state.RoutingRuleSlugs, want.RoutingRuleSlugs},
				{"allow_fast_mode", state.AllowFastMode, want.AllowFastMode},
				{"max_reasoning_level", state.MaxReasoningLevel, want.MaxReasoningLevel},
			} {
				if !field.got.Equal(field.want) {
					t.Errorf("%s: got %s, want %s", field.name, field.got, field.want)
				}
			}
		})
	}
}

func TestAiGatewayDefaultModelGroupRenameDiagnostic(t *testing.T) {
	tests := []struct {
		name      string
		id        string
		planName  types.String
		wantError bool
	}{
		{"default group keeps its name", aiGatewayDefaultModelGroupID, types.StringValue("Org-wide access"), false},
		{"default group renamed", aiGatewayDefaultModelGroupID, types.StringValue("Renamed org-wide access"), true},
		{"default group name unknown", aiGatewayDefaultModelGroupID, types.StringUnknown(), false},
		{"other group renamed", "7", types.StringValue("Renamed"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := aiGatewayModelGroupModel{ID: types.StringValue(tt.id), Name: types.StringValue("Org-wide access")}
			plan := aiGatewayModelGroupModel{ID: types.StringValue(tt.id), Name: tt.planName}
			if got := aiGatewayDefaultModelGroupRenameDiagnostic(state, plan); (got != nil) != tt.wantError {
				t.Errorf("got %v, want error %t", got, tt.wantError)
			}
		})
	}
}

func TestBuildAiGatewayModelGroupExpiresAt(t *testing.T) {
	ctx := context.Background()
	base := aiGatewayModelGroupModel{
		ID:                types.StringValue("7"),
		Name:              types.StringValue("trial"),
		ModelIDs:          types.SetNull(types.Int64Type),
		ProviderIDs:       types.SetNull(types.Int64Type),
		RoutingRuleSlugs:  types.SetNull(types.StringType),
		AllowFastMode:     types.BoolValue(true),
		MaxReasoningLevel: types.StringNull(),
	}
	withExpiry := func(value types.String) aiGatewayModelGroupModel {
		model := base
		model.ExpiresAt = value
		return model
	}
	expiresAtField := func(t *testing.T, attributes interface{}) (interface{}, bool) {
		t.Helper()
		var decoded map[string]interface{}
		if err := json.Unmarshal([]byte(aiGatewayModelGroupTestJSON(t, attributes)), &decoded); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		value, ok := decoded["expires_at"]
		return value, ok
	}

	created, diags := buildAiGatewayModelGroupCreateAttributes(ctx, aiGatewayModelGroupPtr(withExpiry(types.StringValue("2027-01-31T18:00:00+01:00"))))
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if value, _ := expiresAtField(t, created); value != "2027-01-31T18:00:00+01:00" {
		t.Errorf("create expires_at = %v", value)
	}
	created, _ = buildAiGatewayModelGroupCreateAttributes(ctx, aiGatewayModelGroupPtr(withExpiry(types.StringNull())))
	if _, ok := expiresAtField(t, created); ok {
		t.Error("create must omit an unset expires_at")
	}

	for _, tt := range []struct {
		name     string
		plan     types.String
		prior    types.String
		wantSent bool
		want     interface{}
	}{
		{"a configured expiry is sent", types.StringValue("2027-01-31T17:00:00Z"), types.StringNull(), true, "2027-01-31T17:00:00Z"},
		{"a removed expiry is sent as null", types.StringNull(), types.StringValue("2027-01-31T17:00:00Z"), true, nil},
		{"no expiry before or after is omitted", types.StringNull(), types.StringNull(), false, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan, prior := withExpiry(tt.plan), withExpiry(tt.prior)
			attributes, diags := buildAiGatewayModelGroupUpdateAttributes(ctx, &plan, &prior)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			value, sent := expiresAtField(t, attributes)
			if sent != tt.wantSent || value != tt.want {
				t.Errorf("expires_at sent=%v value=%v, want sent=%v value=%v", sent, value, tt.wantSent, tt.want)
			}
		})
	}
}

func TestAiGatewayModelGroupExpiresAtValue(t *testing.T) {
	instant := time.Date(2027, 1, 31, 17, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name      string
		prior     types.String
		expiresAt *time.Time
		want      types.String
	}{
		{"no expiry is null", types.StringValue("2027-01-31T17:00:00Z"), nil, types.StringNull()},
		{"an offset naming the same instant is kept", types.StringValue("2027-01-31T18:00:00+01:00"), &instant, types.StringValue("2027-01-31T18:00:00+01:00")},
		{"fractional seconds the API truncated are kept", types.StringValue("2027-01-31T17:00:00.5Z"), &instant, types.StringValue("2027-01-31T17:00:00.5Z")},
		{"a changed expiry takes the API value", types.StringValue("2027-02-01T17:00:00Z"), &instant, types.StringValue("2027-01-31T17:00:00Z")},
		{"an imported expiry uses UTC", types.StringNull(), &instant, types.StringValue("2027-01-31T17:00:00Z")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := aiGatewayModelGroupExpiresAtValue(tt.prior, tt.expiresAt); !got.Equal(tt.want) {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestUpdateAiGatewayModelGroupStateExpiry(t *testing.T) {
	var response datadogV2.AiGatewayModelGroupResponse
	body := `{"data":{"id":"7","type":"model-groups","attributes":{
		"name":"trial","allow_fast_mode":true,"max_reasoning_level":null,
		"model_ids":[],"models":[],"provider_ids":[],"providers":[],"routing_rules":[],
		"expires_at":"2027-01-31T17:00:00Z","expired":true,
		"created_at":"2026-11-01T00:00:00Z","updated_at":"2026-11-01T00:00:00Z"}}}`
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	state := aiGatewayModelGroupModel{ModelIDs: types.SetNull(types.Int64Type), ProviderIDs: types.SetNull(types.Int64Type), RoutingRuleSlugs: types.SetNull(types.StringType)}
	if diags := updateAiGatewayModelGroupState(context.Background(), &state, response.GetData()); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !state.ExpiresAt.Equal(types.StringValue("2027-01-31T17:00:00Z")) || !state.Expired.Equal(types.BoolValue(true)) {
		t.Errorf("expires_at=%s expired=%s", state.ExpiresAt, state.Expired)
	}
}

func aiGatewayModelGroupPtr[T any](value T) *T { return &value }
