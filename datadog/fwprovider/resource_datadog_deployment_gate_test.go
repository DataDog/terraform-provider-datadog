package fwprovider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDeploymentGateConflictDetection(t *testing.T) {
	cases := []struct {
		name   string
		status int
		err    error
		want   bool
	}{
		{"400 existing gate", http.StatusBadRequest, datadog.GenericOpenAPIError{ErrorMessage: "400 Bad Request", ErrorBody: []byte(`{"errors":["Gate already exists for this service"]}`)}, true},
		{"400 unrelated validation", http.StatusBadRequest, datadog.GenericOpenAPIError{ErrorMessage: "400 Bad Request", ErrorBody: []byte(`{"errors":["Missing service"]}`)}, false},
		{"409 conflict", http.StatusConflict, errors.New("conflict"), true},
		{"500", http.StatusInternalServerError, errors.New("conflict"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDeploymentGateConflict(&http.Response{StatusCode: tc.status}, tc.err); got != tc.want {
				t.Errorf("isDeploymentGateConflict() = %t, want %t", got, tc.want)
			}
		})
	}
	if isDeploymentGateConflict(nil, errors.New("conflict")) {
		t.Fatal("a missing HTTP response cannot indicate a gate conflict")
	}
}

func testRuleOptions() *deploymentGateRuleOptionsModel {
	return &deploymentGateRuleOptionsModel{
		AllowedResources: types.ListNull(types.StringType), ExcludedResources: types.ListNull(types.StringType),
		Duration: types.Int64Null(), FailOnNoData: types.BoolNull(),
		FailOnNoGroupsFound: types.BoolNull(), Query: types.StringNull(), Warmup: types.Int64Null(),
	}
}

func TestDeploymentGateRuleOptionsRoundTrip(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, ruleType string
		options        *deploymentGateRuleOptionsModel
		want           map[string]interface{}
	}{
		{
			name: "allowed resources", ruleType: "faulty_deployment_detection",
			options: func() *deploymentGateRuleOptionsModel {
				o := testRuleOptions()
				o.AllowedResources, _ = types.ListValueFrom(ctx, types.StringType, []string{"GET /health"})
				return o
			}(),
			want: map[string]interface{}{"allowed_resources": []interface{}{"GET /health"}},
		},
		{
			name: "monitor query", ruleType: "monitor",
			options: func() *deploymentGateRuleOptionsModel {
				o := testRuleOptions()
				o.Query = types.StringValue("service:web")
				o.FailOnNoData = types.BoolValue(false)
				o.FailOnNoGroupsFound = types.BoolValue(true)
				o.Warmup = types.Int64Value(30)
				return o
			}(),
			want: map[string]interface{}{"query": "service:web", "fail_on_no_data": false, "fail_on_no_groups_found": true, "warmup": float64(30)},
		},
		{
			name: "monitor ids with empty groups", ruleType: "monitor",
			options: func() *deploymentGateRuleOptionsModel {
				o := testRuleOptions()
				o.MonitorIDs = []deploymentGateMonitorIDModel{{ID: types.StringValue("123"), Groups: types.ListValueMust(types.StringType, nil)}}
				o.FailOnNoData = types.BoolValue(true)
				return o
			}(),
			want: map[string]interface{}{"monitor_ids": []interface{}{map[string]interface{}{"id": "123", "groups": []interface{}{}}}, "fail_on_no_data": true},
		},
		{
			name: "bits deployment analysis duration", ruleType: "bits_deployment_analysis",
			options: func() *deploymentGateRuleOptionsModel {
				o := testRuleOptions()
				o.Duration = types.Int64Value(900)
				return o
			}(),
			want: map[string]interface{}{"duration": float64(900)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := deploymentGateRuleModel{Name: types.StringValue("rule"), Type: types.StringValue(tc.ruleType), Options: tc.options}
			if d := (&deploymentGateResource{}).validateRules(ctx, &deploymentGateModel{Rules: []deploymentGateRuleModel{rule}}); d.HasError() {
				t.Fatalf("unexpected validation diagnostics: %v", d)
			}
			for _, update := range []bool{false, true} {
				var raw []byte
				if update {
					body, d := (&deploymentGateResource{}).buildRuleUpdateRequestBody(ctx, &rule)
					if d.HasError() {
						t.Fatalf("update: %v", d)
					}
					attributes := body.Data.GetAttributes()
					raw, _ = json.Marshal(attributes.GetOptions())
				} else {
					body, d := (&deploymentGateResource{}).buildRuleRequestBody(ctx, &rule)
					if d.HasError() {
						t.Fatalf("create: %v", d)
					}
					attributes := body.Data.GetAttributes()
					raw, _ = json.Marshal(attributes.GetOptions())
				}
				var got map[string]interface{}
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				for key, want := range tc.want {
					gotJSON, _ := json.Marshal(got[key])
					wantJSON, _ := json.Marshal(want)
					if string(gotJSON) != string(wantJSON) {
						t.Errorf("%s: got %s, want %s", key, gotJSON, wantJSON)
					}
				}
			}
			attributes := datadogV2.DeploymentRuleResponseDataAttributes{}
			responseOptions := make(map[string]interface{}, len(tc.want))
			for key, value := range tc.want {
				responseOptions[key] = value
			}
			// Staging omits monitor options set to their API defaults.
			if responseOptions["warmup"] == float64(0) {
				delete(responseOptions, "warmup")
			}
			if responseOptions["fail_on_no_data"] == true {
				delete(responseOptions, "fail_on_no_data")
			}
			if responseOptions["fail_on_no_groups_found"] == false {
				delete(responseOptions, "fail_on_no_groups_found")
			}
			attributes.SetOptions(datadogV2.DeploymentRulesOptions{UnparsedObject: responseOptions})
			attributes.SetType(datadogV2.DeploymentRuleResponseDataAttributesType(tc.ruleType))
			(&deploymentGateResource{}).updateRuleStateFromAttributes(ctx, &rule, &attributes, false)
			options, d := buildRuleOptions(ctx, &rule)
			if d.HasError() {
				t.Fatalf("read options: %v", d)
			}
			after, _ := json.Marshal(options)
			var actual map[string]interface{}
			if err := json.Unmarshal(after, &actual); err != nil {
				t.Fatal(err)
			}
			for key, want := range tc.want {
				gotJSON, _ := json.Marshal(actual[key])
				wantJSON, _ := json.Marshal(want)
				if string(gotJSON) != string(wantJSON) {
					t.Errorf("round trip %s: got %s, want %s", key, gotJSON, wantJSON)
				}
			}
		})
	}
}

func TestDeploymentGateTypedMonitorIdsResponse(t *testing.T) {
	ctx := context.Background()
	initial := testRuleOptions()
	initial.MonitorIDs = []deploymentGateMonitorIDModel{{
		ID:     types.StringValue("123"),
		Groups: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("host:test")}),
	}}
	initial.FailOnNoData = types.BoolValue(false)
	initial.FailOnNoGroupsFound = types.BoolValue(true)
	initial.Warmup = types.Int64Value(60)

	options, diags := buildRuleOptions(ctx, &deploymentGateRuleModel{Type: types.StringValue("monitor"), Options: initial})
	if diags.HasError() || options.DeploymentRuleOptionsMonitorIds == nil || options.UnparsedObject != nil {
		t.Fatalf("expected typed monitor IDs variant, got options=%#v diagnostics=%v", options, diags)
	}
	attributes := datadogV2.DeploymentRuleResponseDataAttributes{}
	attributes.SetType("monitor")
	attributes.SetOptions(options)
	rule := deploymentGateRuleModel{Type: types.StringValue("monitor"), Options: initial}
	(&deploymentGateResource{}).updateRuleStateFromAttributes(ctx, &rule, &attributes, false)
	if len(rule.Options.MonitorIDs) != 1 || rule.Options.MonitorIDs[0].ID.ValueString() != "123" ||
		len(rule.Options.MonitorIDs[0].Groups.Elements()) != 1 ||
		rule.Options.FailOnNoData.ValueBool() || !rule.Options.FailOnNoGroupsFound.ValueBool() || rule.Options.Warmup.ValueInt64() != 60 {
		t.Fatalf("typed monitor IDs response was not mapped: %#v", rule.Options)
	}
}

func TestDeploymentGateRefreshDetectsOmittedOptionDrift(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name, ruleType string
		response       map[string]interface{}
		check          func(*deploymentGateRuleOptionsModel) bool
	}{
		{
			name: "monitor non-defaults", ruleType: "monitor",
			response: map[string]interface{}{"query": "service:web", "fail_on_no_data": false, "fail_on_no_groups_found": true, "warmup": 15},
			check: func(o *deploymentGateRuleOptionsModel) bool {
				return !o.FailOnNoData.ValueBool() && o.FailOnNoGroupsFound.ValueBool() && o.Warmup.ValueInt64() == 15 &&
					!o.FailOnNoData.IsNull() && !o.FailOnNoGroupsFound.IsNull() && !o.Warmup.IsNull()
			},
		},
		{
			name: "allowed resources", ruleType: "faulty_deployment_detection",
			response: map[string]interface{}{"allowed_resources": []string{"GET /api/status"}},
			check: func(o *deploymentGateRuleOptionsModel) bool {
				return !o.AllowedResources.IsNull() && len(o.AllowedResources.Elements()) == 1
			},
		},
		{
			name: "monitor ids", ruleType: "monitor",
			response: map[string]interface{}{"monitor_ids": []interface{}{map[string]interface{}{"id": "123", "groups": []string{}}}},
			check: func(o *deploymentGateRuleOptionsModel) bool {
				return len(o.MonitorIDs) == 1 && o.MonitorIDs[0].ID.ValueString() == "123"
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			attributes := datadogV2.DeploymentRuleResponseDataAttributes{}
			attributes.SetType(datadogV2.DeploymentRuleResponseDataAttributesType(tc.ruleType))
			attributes.SetOptions(datadogV2.DeploymentRulesOptions{UnparsedObject: tc.response})
			for _, refresh := range []bool{false, true} {
				rule := deploymentGateRuleModel{Type: types.StringValue(tc.ruleType), Options: testRuleOptions()}
				(&deploymentGateResource{}).updateRuleStateFromAttributes(ctx, &rule, &attributes, refresh)
				if got := tc.check(rule.Options); got != refresh {
					t.Errorf("refresh=%t: observed out-of-band options=%t, want %t", refresh, got, refresh)
				}
			}
		})
	}
	attributes := datadogV2.DeploymentRuleResponseDataAttributes{}
	attributes.SetType("monitor")
	attributes.SetOptions(datadogV2.DeploymentRulesOptions{UnparsedObject: map[string]interface{}{
		"query": "service:web", "fail_on_no_data": true, "fail_on_no_groups_found": false, "warmup": 0,
	}})
	rule := deploymentGateRuleModel{Type: types.StringValue("monitor"), Options: testRuleOptions()}
	(&deploymentGateResource{}).updateRuleStateFromAttributes(ctx, &rule, &attributes, true)
	if !rule.Options.FailOnNoData.IsNull() || !rule.Options.FailOnNoGroupsFound.IsNull() || !rule.Options.Warmup.IsNull() {
		t.Fatalf("default values should not populate omitted options: %#v", rule.Options)
	}
}

func TestDeploymentGateRuleOptionsValidation(t *testing.T) {
	ctx := context.Background()
	options := testRuleOptions()
	options.Query = types.StringValue("service:web")
	options.MonitorIDs = []deploymentGateMonitorIDModel{{ID: types.StringValue("123"), Groups: types.ListValueMust(types.StringType, nil)}}
	options.AllowedResources = types.ListValueMust(types.StringType, nil)
	options.ExcludedResources = types.ListValueMust(types.StringType, nil)
	rule := deploymentGateRuleModel{Name: types.StringValue("rule"), Type: types.StringValue("monitor"), Options: options}
	if diags := (&deploymentGateResource{}).validateRules(ctx, &deploymentGateModel{Rules: []deploymentGateRuleModel{rule}}); !diags.HasError() {
		t.Fatal("expected mutually exclusive options to fail validation")
	}
}

func TestDeploymentGateBitsDeploymentAnalysisRejectsOtherOptions(t *testing.T) {
	ctx := context.Background()
	options := testRuleOptions()
	options.Query = types.StringValue("service:web")
	rule := deploymentGateRuleModel{Name: types.StringValue("rule"), Type: types.StringValue("bits_deployment_analysis"), Options: options}
	if diags := (&deploymentGateResource{}).validateRules(ctx, &deploymentGateModel{Rules: []deploymentGateRuleModel{rule}}); !diags.HasError() {
		t.Fatal("expected monitor options on a bits_deployment_analysis rule to fail validation")
	}
}

func TestDeploymentGateBitsDeploymentAnalysisResponseDecode(t *testing.T) {
	ctx := context.Background()
	rulePayload := []byte(`{
		"data": {
			"id": "rule-123",
			"type": "deployment_rule",
			"attributes": {
				"created_at": "2026-11-10T16:00:00Z",
				"created_by": {"id": "user-1", "name": "Test User"},
				"dry_run": false,
				"gate_id": "gate-1",
				"name": "bda-rule",
				"options": {"duration": 900},
				"type": "bits_deployment_analysis"
			}
		}
	}`)
	var ruleResp datadogV2.DeploymentRuleResponse
	if err := json.Unmarshal(rulePayload, &ruleResp); err != nil {
		t.Fatalf("unmarshal DeploymentRuleResponse: %v", err)
	}
	rule := deploymentGateRuleModel{Name: types.StringValue("bda-rule"), Type: types.StringValue("bits_deployment_analysis"), Options: testRuleOptions()}
	(&deploymentGateResource{}).updateRuleState(ctx, &rule, &ruleResp)
	if rule.ID.ValueString() != "rule-123" || rule.Type.ValueString() != "bits_deployment_analysis" || rule.Options == nil || rule.Options.Duration.ValueInt64() != 900 {
		t.Fatalf("unexpected rule state after create/update decode: id=%v type=%v options=%#v", rule.ID, rule.Type, rule.Options)
	}

	listPayload := []byte(`{
		"data": {
			"id": "gate-1",
			"type": "deployment_rules",
			"attributes": {
				"rules": [{
					"id": "rule-123",
					"created_at": "2026-11-10T16:00:00Z",
					"created_by": {"id": "user-1", "name": "Test User"},
					"dry_run": true,
					"gate_id": "gate-1",
					"name": "bda-rule",
					"options": {"duration": 600},
					"type": "bits_deployment_analysis"
				}]
			}
		}
	}`)
	var listResp datadogV2.DeploymentGateRulesResponse
	if err := json.Unmarshal(listPayload, &listResp); err != nil {
		t.Fatalf("unmarshal DeploymentGateRulesResponse: %v", err)
	}
	listData := listResp.GetData()
	listAttrs := listData.GetAttributes()
	rules, ok := listAttrs.GetRulesOk()
	if !ok || rules == nil || len(*rules) != 1 {
		t.Fatalf("expected 1 rule in list response, got %#v", rules)
	}
	var refreshed deploymentGateRuleModel
	(&deploymentGateResource{}).updateRuleStateFromAttributes(ctx, &refreshed, &(*rules)[0], true)
	if refreshed.ID.ValueString() != "rule-123" || refreshed.Type.ValueString() != "bits_deployment_analysis" || !refreshed.DryRun.ValueBool() || refreshed.Options == nil || refreshed.Options.Duration.ValueInt64() != 600 {
		t.Fatalf("unexpected rule state after list decode: id=%v type=%v dry_run=%v options=%#v", refreshed.ID, refreshed.Type, refreshed.DryRun, refreshed.Options)
	}
}

// The API reads `_metadata` as a JSON:API attribute, so it must be nested in
// `data.attributes` rather than set directly on `data`.
func TestDeploymentGateRequestMetadataInAttributes(t *testing.T) {
	ctx := context.Background()
	r := &deploymentGateResource{}
	gate := &deploymentGateModel{
		DryRun: types.BoolValue(false), Env: types.StringValue("prod"),
		Identifier: types.StringValue("default"), Service: types.StringValue("svc"),
	}
	rule := &deploymentGateRuleModel{
		Name: types.StringValue("r"), Type: types.StringValue("faulty_deployment_detection"),
		DryRun: types.BoolValue(false), Options: testRuleOptions(),
	}

	createGate, diags := r.buildDeploymentGateRequestBody(ctx, gate)
	if diags.HasError() {
		t.Fatal(diags)
	}
	updateGate, diags := r.buildDeploymentGateUpdateRequestBody(ctx, gate)
	if diags.HasError() {
		t.Fatal(diags)
	}
	createRule, diags := r.buildRuleRequestBody(ctx, rule)
	if diags.HasError() {
		t.Fatal(diags)
	}
	updateRule, diags := r.buildRuleUpdateRequestBody(ctx, rule)
	if diags.HasError() {
		t.Fatal(diags)
	}

	cases := []struct {
		name string
		body interface{}
		key  string
	}{
		{"create gate", createGate, "created_from"},
		{"update gate", updateGate, "updated_from"},
		{"create rule", createRule, "created_from"},
		{"update rule", updateRule, "updated_from"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			var decoded struct {
				Data struct {
					Metadata   map[string]string `json:"_metadata"`
					Attributes struct {
						Metadata map[string]string `json:"_metadata"`
					} `json:"attributes"`
				} `json:"data"`
			}
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Data.Metadata != nil {
				t.Errorf("_metadata must not be set on data: %s", raw)
			}
			if got := decoded.Data.Attributes.Metadata[tc.key]; got != "terraform" {
				t.Errorf("expected data.attributes._metadata.%s=terraform, got %q: %s", tc.key, got, raw)
			}
		})
	}
}
