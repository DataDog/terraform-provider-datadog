package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestBuildAiGatewayRateLimitUpdateAttributes(t *testing.T) {
	const teamID = "55555555-5555-5555-5555-555555555555"
	ctx := context.Background()

	tests := []struct {
		name  string
		state aiGatewayRateLimitModel
		want  map[string]interface{}
	}{
		{
			name: "removed fields are sent as their clear values",
			state: aiGatewayRateLimitModel{
				Name:                  types.StringValue("coding"),
				Mode:                  types.StringValue("ENFORCE"),
				Enabled:               types.BoolValue(true),
				RequestsPerMinute:     types.Int64Value(100),
				InputTokensPerMinute:  types.Int64Null(),
				OutputTokensPerMinute: types.Int64Null(),
				TeamID:                types.StringNull(),
				UserID:                types.StringNull(),
				Tags:                  types.MapNull(types.StringType),
			},
			want: map[string]interface{}{
				"name":                     "coding",
				"mode":                     "ENFORCE",
				"enabled":                  true,
				"requests_per_minute":      float64(100),
				"input_tokens_per_minute":  float64(0),
				"output_tokens_per_minute": float64(0),
				"team_id":                  "",
				"user_id":                  "",
				"tags":                     map[string]interface{}{},
			},
		},
		{
			name: "configured fields are sent as configured",
			state: aiGatewayRateLimitModel{
				Name:                  types.StringValue("coding"),
				Mode:                  types.StringUnknown(),
				Enabled:               types.BoolValue(false),
				RequestsPerMinute:     types.Int64Null(),
				InputTokensPerMinute:  types.Int64Value(5000),
				OutputTokensPerMinute: types.Int64Value(1000),
				TeamID:                types.StringValue(teamID),
				UserID:                types.StringNull(),
				Tags:                  types.MapValueMust(types.StringType, map[string]attr.Value{"provider": types.StringValue("openai")}),
			},
			want: map[string]interface{}{
				"name":                     "coding",
				"enabled":                  false,
				"requests_per_minute":      float64(0),
				"input_tokens_per_minute":  float64(5000),
				"output_tokens_per_minute": float64(1000),
				"team_id":                  teamID,
				"user_id":                  "",
				"tags":                     map[string]interface{}{"provider": "openai"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attributes, diags := buildAiGatewayRateLimitUpdateAttributes(ctx, &tt.state)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			body, err := json.Marshal(attributes)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got map[string]interface{}
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(tt.want)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("request body\n got: %s\nwant: %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestBuildAiGatewayRateLimitUpdateAttributesRejectsInvalidTeamID(t *testing.T) {
	state := aiGatewayRateLimitModel{
		Name:                  types.StringValue("coding"),
		Mode:                  types.StringNull(),
		Enabled:               types.BoolValue(true),
		RequestsPerMinute:     types.Int64Value(1),
		InputTokensPerMinute:  types.Int64Null(),
		OutputTokensPerMinute: types.Int64Null(),
		TeamID:                types.StringValue("not-a-uuid"),
		UserID:                types.StringNull(),
		Tags:                  types.MapNull(types.StringType),
	}
	if _, diags := buildAiGatewayRateLimitUpdateAttributes(context.Background(), &state); !diags.HasError() {
		t.Fatal("expected an error for a team_id that is not a UUID")
	}
}

func TestUpdateAiGatewayRateLimitStateKeepsUUIDSpelling(t *testing.T) {
	const upper = "BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"
	teamID := uuid.MustParse(upper)
	attributes := datadogV2.NewAiGatewayRateLimitAttributesWithDefaults()
	attributes.TeamId = *datadog.NewNullableUUID(&teamID)
	data := *datadogV2.NewAiGatewayRateLimitResource(*attributes, uuid.New(), datadogV2.AIGATEWAYRATELIMITTYPE_RATE_LIMITS)

	state := aiGatewayRateLimitModel{TeamID: types.StringValue(upper), UserID: types.StringNull(), Tags: types.MapNull(types.StringType)}
	if diags := updateAiGatewayRateLimitState(context.Background(), &state, data); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got := state.TeamID.ValueString(); got != upper {
		t.Errorf("team_id = %q, want the configured spelling %q", got, upper)
	}

	imported := aiGatewayRateLimitModel{TeamID: types.StringNull(), UserID: types.StringNull(), Tags: types.MapNull(types.StringType)}
	updateAiGatewayRateLimitState(context.Background(), &imported, data)
	if got := imported.TeamID.ValueString(); got != teamID.String() {
		t.Errorf("imported team_id = %q, want the API's %q", got, teamID.String())
	}
}

func TestValidateAiGatewayRateLimitTagKey(t *testing.T) {
	for key, valid := range map[string]bool{
		"provider":        true,
		"ml_app":          true,
		"team-name":       true,
		"Provider":        false,
		" provider":       false,
		"provider ":       false,
		"x-dd-tag-ml_app": false,
		"":                false,
	} {
		if err := validateAiGatewayRateLimitTagKey(key); (err == nil) != valid {
			t.Errorf("%q: err = %v, want valid = %t", key, err, valid)
		}
	}
}

func aiGatewayRateLimitTestSelector(entries ...map[string]attr.Value) types.Set {
	values := make([]attr.Value, 0, len(entries))
	for _, entry := range entries {
		values = append(values, types.ObjectValueMust(aiGatewaySelectorAttrTypes, entry))
	}
	return types.SetValueMust(aiGatewaySelectorType, values)
}

// claudeCodePerUserSelector gives each user its own allowance for requests tagged ml_app = claude-code.
func claudeCodePerUserSelector() types.Set {
	return aiGatewayRateLimitTestSelector(
		map[string]attr.Value{"dim": types.StringValue("user_id"), "per_value": types.BoolValue(true), "values": types.SetNull(types.StringType)},
		map[string]attr.Value{
			"dim":       types.StringValue("tag:ml_app"),
			"per_value": types.BoolValue(false),
			"values":    types.SetValueMust(types.StringType, []attr.Value{types.StringValue("claude-code")}),
		},
	)
}

func marshalAiGatewayRateLimitAttributes(t *testing.T, attributes interface{}) map[string]interface{} {
	t.Helper()
	body, err := json.Marshal(attributes)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return got
}

func TestBuildAiGatewayRateLimitCreateAttributesSendsSelector(t *testing.T) {
	state := aiGatewayRateLimitModel{
		Name:                  types.StringValue("claude-code-per-user"),
		Mode:                  types.StringValue("ALERT"),
		Enabled:               types.BoolValue(true),
		RequestsPerMinute:     types.Int64Value(500),
		InputTokensPerMinute:  types.Int64Null(),
		OutputTokensPerMinute: types.Int64Null(),
		TeamID:                types.StringNull(),
		UserID:                types.StringNull(),
		Tags:                  types.MapNull(types.StringType),
		Selector:              claudeCodePerUserSelector(),
	}
	attributes, diags := buildAiGatewayRateLimitCreateAttributes(context.Background(), &state)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	got := marshalAiGatewayRateLimitAttributes(t, attributes)
	for _, field := range []string{"user_id", "team_id", "tags"} {
		if _, ok := got[field]; ok {
			t.Errorf("%s sent with a selector: %v", field, got[field])
		}
	}
	selector, _ := got["selector"].([]interface{})
	if len(selector) != 2 {
		t.Fatalf("selector = %v, want 2 entries", got["selector"])
	}
	byDim := map[string]map[string]interface{}{}
	for _, entry := range selector {
		entry := entry.(map[string]interface{})
		byDim[entry["dim"].(string)] = entry
	}
	if user := byDim["user_id"]; user["per_value"] != true || user["values"] != nil {
		t.Errorf("user_id entry = %v, want per_value with any value", user)
	}
	mlApp := byDim["tag:ml_app"]
	if mlApp["per_value"] != false || len(mlApp["values"].([]interface{})) != 1 || mlApp["values"].([]interface{})[0] != "claude-code" {
		t.Errorf("tag:ml_app entry = %v, want pooled claude-code", mlApp)
	}
}

// The API rejects user_id, team_id and tags in an update of a template, even their clear values, so changing a
// template's mode or limits must leave them out.
func TestBuildAiGatewayRateLimitUpdateAttributesOmitsScopeForTemplate(t *testing.T) {
	state := aiGatewayRateLimitModel{
		Name:                  types.StringValue("claude-code-per-user"),
		Mode:                  types.StringValue("ENFORCE"),
		Enabled:               types.BoolValue(true),
		RequestsPerMinute:     types.Int64Value(500),
		InputTokensPerMinute:  types.Int64Null(),
		OutputTokensPerMinute: types.Int64Null(),
		TeamID:                types.StringNull(),
		UserID:                types.StringNull(),
		Tags:                  types.MapNull(types.StringType),
		Selector:              claudeCodePerUserSelector(),
	}
	attributes, diags := buildAiGatewayRateLimitUpdateAttributes(context.Background(), &state)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	gotJSON, _ := json.Marshal(marshalAiGatewayRateLimitAttributes(t, attributes))
	wantJSON, _ := json.Marshal(map[string]interface{}{
		"name":                     "claude-code-per-user",
		"mode":                     "ENFORCE",
		"enabled":                  true,
		"requests_per_minute":      float64(500),
		"input_tokens_per_minute":  float64(0),
		"output_tokens_per_minute": float64(0),
	})
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("request body\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func TestUpdateAiGatewayRateLimitStateReadsSelector(t *testing.T) {
	attributes := datadogV2.NewAiGatewayRateLimitAttributesWithDefaults()
	mlApp := datadogV2.NewAiGatewayRateLimitSelectorEntry("tag:ml_app", false)
	mlApp.SetValues([]string{"claude-code"})
	attributes.Selector = []datadogV2.AiGatewayRateLimitSelectorEntry{
		*mlApp,
		*datadogV2.NewAiGatewayRateLimitSelectorEntry("user_id", true),
	}
	data := *datadogV2.NewAiGatewayRateLimitResource(*attributes, uuid.New(), datadogV2.AIGATEWAYRATELIMITTYPE_RATE_LIMITS)

	state := aiGatewayRateLimitModel{TeamID: types.StringNull(), UserID: types.StringNull()}
	if diags := updateAiGatewayRateLimitState(context.Background(), &state, data); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !state.Selector.Equal(claudeCodePerUserSelector()) {
		t.Errorf("selector = %v, want %v", state.Selector, claudeCodePerUserSelector())
	}

	plain := *datadogV2.NewAiGatewayRateLimitResource(*datadogV2.NewAiGatewayRateLimitAttributesWithDefaults(), uuid.New(), datadogV2.AIGATEWAYRATELIMITTYPE_RATE_LIMITS)
	if diags := updateAiGatewayRateLimitState(context.Background(), &state, plain); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !state.Selector.IsNull() {
		t.Errorf("selector = %v, want null for a rule with one shared allowance", state.Selector)
	}
}

func TestValidateAiGatewaySelector(t *testing.T) {
	entry := func(dim string, perValue bool, values ...string) aiGatewaySelectorModel {
		model := aiGatewaySelectorModel{Dim: types.StringValue(dim), PerValue: types.BoolValue(perValue), Values: types.SetNull(types.StringType)}
		if values != nil {
			elements := make([]attr.Value, 0, len(values))
			for _, value := range values {
				elements = append(elements, types.StringValue(value))
			}
			model.Values = types.SetValueMust(types.StringType, elements)
		}
		return model
	}
	for name, tt := range map[string]struct {
		entries []aiGatewaySelectorModel
		valid   bool
	}{
		"per user for one ml_app": {[]aiGatewaySelectorModel{entry("user_id", true), entry("tag:ml_app", false, "claude-code")}, true},
		"duplicate dim":           {[]aiGatewaySelectorModel{entry("user_id", true), entry("user_id", false, "a")}, false},
		"matches everything":      {[]aiGatewaySelectorModel{entry("model", false)}, false},
		"single value split":      {[]aiGatewaySelectorModel{entry("tag:ml_app", true, "claude-code")}, false},
		"header prefix in tag":    {[]aiGatewaySelectorModel{entry("tag:x-dd-tag-ml_app", true)}, false},
		"unknown dim":             {[]aiGatewaySelectorModel{entry("session", true)}, false},
	} {
		if diags := validateAiGatewaySelector(tt.entries); diags.HasError() == tt.valid {
			t.Errorf("%s: diagnostics = %v, want valid = %t", name, diags, tt.valid)
		}
	}
}
