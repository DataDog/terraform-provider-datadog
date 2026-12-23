package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestActionExecutionPolicyTargetUsesSetSemantics(t *testing.T) {
	t.Parallel()

	r := &actionExecutionPolicyResource{}
	var response resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &response)

	target, ok := response.Schema.Blocks["target"].(resourceschema.SetNestedBlock)
	if !ok {
		t.Fatalf("target block has type %T, want schema.SetNestedBlock", response.Schema.Blocks["target"])
	}
	if _, ok := target.NestedObject.Attributes["agent_tags"].(resourceschema.SetAttribute); !ok {
		t.Fatalf("target.agent_tags has type %T, want schema.SetAttribute", target.NestedObject.Attributes["agent_tags"])
	}
}

func TestActionExecutionPolicyWriteUsesCanonicalResponseState(t *testing.T) {
	const policyID = "7f8396a4-cbba-4a5e-8b77-eefa9e535899"
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v2/actions/execution-policies" && request.URL.Path != "/api/v2/actions/execution-policies/"+policyID {
			t.Fatalf("unexpected request path: %s", request.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{
			"data": {
				"id": %q,
				"type": "execution_policy",
				"attributes": {
					"action_pattern": {"integration": "INTEGRATION_SCRIPT", "action_fqns": ["*"]},
					"created_at": "2026-08-25T10:00:00Z",
					"created_by": "test-user",
					"effect": "allow",
					"name": "canonical-state-test",
					"targets": [{"name": "test-agents", "agent_tags": ["env:test", "service:web"]}],
					"updated_at": "2026-08-25T10:00:00Z",
					"updated_by": "test-user",
					"version": 1
				}
			}
		}`, policyID)
	}))
	defer server.Close()

	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	config.SetUnstableOperationEnabled("v2.CreateExecutionPolicy", true)
	config.SetUnstableOperationEnabled("v2.UpdateExecutionPolicy", true)
	r := &actionExecutionPolicyResource{
		Api:  datadogV2.NewExecutionPolicyApi(datadog.NewAPIClient(config)),
		Auth: ctx,
	}

	var schemaResponse resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)

	plannedTags, diags := types.SetValueFrom(ctx, types.StringType, []string{"service:web", "env:test"})
	if diags.HasError() {
		t.Fatalf("building planned tags: %v", diags.Errors())
	}
	actionFQNs, diags := types.ListValueFrom(ctx, types.StringType, []string{"*"})
	if diags.HasError() {
		t.Fatalf("building action FQNs: %v", diags.Errors())
	}
	planModel := actionExecutionPolicyModel{
		ID:        types.StringValue(policyID),
		Name:      types.StringValue("canonical-state-test"),
		Effect:    types.StringValue("allow"),
		Version:   types.Int32Unknown(),
		CreatedAt: types.StringUnknown(),
		CreatedBy: types.StringUnknown(),
		UpdatedAt: types.StringUnknown(),
		UpdatedBy: types.StringUnknown(),
		ActionPattern: &executionPolicyActionPatternModel{
			Integration: types.StringValue("INTEGRATION_SCRIPT"),
			ActionFqns:  actionFQNs,
		},
		Target: []*executionPolicyTargetModel{{
			Name:      types.StringValue("test-agents"),
			AgentTags: plannedTags,
		}},
	}

	plan := tfsdk.Plan{Schema: schemaResponse.Schema}
	if diags := plan.Set(ctx, &planModel); diags.HasError() {
		t.Fatalf("building plan: %v", diags.Errors())
	}
	priorState := tfsdk.State{Schema: schemaResponse.Schema}
	if diags := priorState.Set(ctx, &planModel); diags.HasError() {
		t.Fatalf("building prior state: %v", diags.Errors())
	}

	tests := []struct {
		name string
		run  func() (tfsdk.State, bool)
	}{
		{
			name: "create",
			run: func() (tfsdk.State, bool) {
				response := resource.CreateResponse{State: tfsdk.State{Raw: plan.Raw, Schema: schemaResponse.Schema}}
				r.Create(ctx, resource.CreateRequest{Plan: plan}, &response)
				return response.State, response.Diagnostics.HasError()
			},
		},
		{
			name: "update",
			run: func() (tfsdk.State, bool) {
				response := resource.UpdateResponse{State: tfsdk.State{Raw: plan.Raw, Schema: schemaResponse.Schema}}
				r.Update(ctx, resource.UpdateRequest{Plan: plan, State: priorState}, &response)
				return response.State, response.Diagnostics.HasError()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state, hasError := test.run()
			if hasError {
				t.Fatal("write returned diagnostics")
			}

			var got actionExecutionPolicyModel
			if diags := state.Get(ctx, &got); diags.HasError() {
				t.Fatalf("reading state: %v", diags.Errors())
			}
			var gotTags []string
			if diags := got.Target[0].AgentTags.ElementsAs(ctx, &gotTags, false); diags.HasError() {
				t.Fatalf("reading target tags: %v", diags.Errors())
			}
			if len(gotTags) != 2 || !slices.Contains(gotTags, "env:test") || !slices.Contains(gotTags, "service:web") {
				t.Fatalf("target tags = %v, want set containing env:test and service:web", gotTags)
			}
		})
	}
}

func TestUpdateExecutionPolicyStateFromResponseDropsEmptyScope(t *testing.T) {
	t.Parallel()

	actionPattern := datadogV2.NewExecutionPolicyActionPattern(
		[]string{"*"},
		datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_SCRIPT,
	)
	attributes := datadogV2.NewExecutionPolicyAttributesWithDefaults()
	attributes.SetActionPattern(*actionPattern)
	attributes.SetScope(*datadogV2.NewExecutionPolicyScope())
	data := datadogV2.NewExecutionPolicyResponseData(
		*attributes,
		"policy-id",
		datadogV2.EXECUTIONPOLICYTYPE_EXECUTION_POLICY,
	)
	state := actionExecutionPolicyModel{
		Scope: &executionPolicyScopeModel{},
	}
	var diagnostics diag.Diagnostics

	updateExecutionPolicyStateFromResponse(context.Background(), &state, data, &diagnostics)

	if diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diagnostics.Errors())
	}
	if state.Scope != nil {
		t.Fatalf("scope = %#v, want nil for an empty API scope", state.Scope)
	}
}

func TestActionExecutionPolicyCloudScopeRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var diagnostics diag.Diagnostics
	strList := func(values ...string) types.List {
		return executionPolicyStringListValue(ctx, values, &diagnostics)
	}

	r := &actionExecutionPolicyResource{}
	var schemaResponse resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)

	for _, tc := range []struct {
		integration string
		scope       *executionPolicyScopeModel
		tags        []string
		attributes  string
	}{
		{
			integration: "INTEGRATION_AWS",
			scope: &executionPolicyScopeModel{AWS: &executionPolicyAWSScopeModel{
				Rule: []*executionPolicyAWSScopeRuleModel{
					{TargetRegions: strList("us-east-1", "us-west-2")},
					{TargetRegions: strList("eu-west-1")},
				},
			}},
			tags: []string{"aws_integration_id:34d69378-e778-4bfc-a513-4c8b49ca2676"},
			attributes: `{
				"name": "test", "effect": "deny",
				"action_pattern": {"integration": "INTEGRATION_AWS", "action_fqns": ["*"]},
				"scope": {"aws": {"rules": [{"target_regions": ["us-east-1", "us-west-2"]}, {"target_regions": ["eu-west-1"]}]}},
				"targets": [{"agent_tags": ["aws_integration_id:34d69378-e778-4bfc-a513-4c8b49ca2676"]}]
			}`,
		},
		{
			integration: "INTEGRATION_AZURE",
			scope: &executionPolicyScopeModel{Azure: &executionPolicyAzureScopeModel{
				Rule: []*executionPolicyAzureScopeRuleModel{{TargetSubscriptions: strList("11111111-1111-1111-1111-111111111111")}},
			}},
			tags: []string{"azure_client_id:33333333-3333-3333-3333-333333333333", "azure_tenant_id:22222222-2222-2222-2222-222222222222"},
			attributes: `{
				"name": "test", "effect": "deny",
				"action_pattern": {"integration": "INTEGRATION_AZURE", "action_fqns": ["*"]},
				"scope": {"azure": {"rules": [{"target_subscriptions": ["11111111-1111-1111-1111-111111111111"]}]}},
				"targets": [{"agent_tags": ["azure_client_id:33333333-3333-3333-3333-333333333333", "azure_tenant_id:22222222-2222-2222-2222-222222222222"]}]
			}`,
		},
	} {
		t.Run(tc.integration, func(t *testing.T) {
			model := actionExecutionPolicyModel{
				Name:   types.StringValue("test"),
				Effect: types.StringValue("deny"),
				ActionPattern: &executionPolicyActionPatternModel{
					Integration: types.StringValue(tc.integration),
					ActionFqns:  strList("*"),
				},
				Scope:  tc.scope,
				Target: []*executionPolicyTargetModel{{AgentTags: executionPolicyStringSetValue(ctx, tc.tags, &diagnostics)}},
			}
			require.False(t, diagnostics.HasError(), "%v", diagnostics)
			plan := tfsdk.Plan{Schema: schemaResponse.Schema}
			require.Empty(t, plan.Set(ctx, &model))
			var validation resource.ValidateConfigResponse
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: tfsdk.Config{Raw: plan.Raw, Schema: plan.Schema}}, &validation)
			require.Empty(t, validation.Diagnostics)

			var decoded actionExecutionPolicyModel
			require.Empty(t, plan.Get(ctx, &decoded))
			body, err := json.Marshal(buildExecutionPolicyWriteAttributes(ctx, &decoded, &diagnostics))
			require.NoError(t, err)
			require.JSONEq(t, tc.attributes, string(body))

			var response datadogV2.ExecutionPolicyResponseData
			responseJSON := `{"id":"policy-id","type":"execution_policy","attributes":{
				"created_at":"2026-12-07T17:02:08Z", "created_by":"test-user",
				"updated_at":"2026-12-07T17:02:08Z", "updated_by":"test-user", "version":1,` + strings.TrimPrefix(tc.attributes, "{") + `}`
			require.NoError(t, json.Unmarshal([]byte(responseJSON), &response))
			require.Nil(t, response.UnparsedObject)
			var state actionExecutionPolicyModel
			updateExecutionPolicyStateFromResponse(ctx, &state, &response, &diagnostics)
			require.False(t, diagnostics.HasError(), "%v", diagnostics)
			require.Equal(t, model.ActionPattern, state.ActionPattern)
			require.Equal(t, model.Scope, state.Scope)
			require.True(t, model.Target[0].AgentTags.Equal(state.Target[0].AgentTags))
		})
	}
}

func TestActionExecutionPolicyCloudScopeValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := &actionExecutionPolicyResource{}
	var schemaResponse resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)

	aws := &executionPolicyAWSScopeModel{Rule: []*executionPolicyAWSScopeRuleModel{{TargetRegions: types.ListUnknown(types.StringType)}}}
	azure := &executionPolicyAzureScopeModel{Rule: []*executionPolicyAzureScopeRuleModel{{TargetSubscriptions: types.ListUnknown(types.StringType)}}}
	for _, tc := range []struct {
		name, integration, want string
		scope                   *executionPolicyScopeModel
	}{
		{"conflicting", "INTEGRATION_AWS", "Conflicting scope blocks", &executionPolicyScopeModel{AWS: aws, Azure: azure}},
		{"aws mismatch", "INTEGRATION_AZURE", "Scope does not match integration", &executionPolicyScopeModel{AWS: aws}},
		{"azure mismatch", "INTEGRATION_AWS", "Scope does not match integration", &executionPolicyScopeModel{Azure: azure}},
		{"aws without rules", "INTEGRATION_AWS", "Missing scope rule block", &executionPolicyScopeModel{AWS: &executionPolicyAWSScopeModel{}}},
		{"azure without rules", "INTEGRATION_AZURE", "Missing scope rule block", &executionPolicyScopeModel{Azure: &executionPolicyAzureScopeModel{}}},
		{"no scope", "INTEGRATION_AWS", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := tfsdk.Plan{Schema: schemaResponse.Schema}
			require.Empty(t, plan.Set(ctx, &actionExecutionPolicyModel{
				ActionPattern: &executionPolicyActionPatternModel{
					Integration: types.StringValue(tc.integration),
					ActionFqns:  types.ListUnknown(types.StringType),
				},
				Scope: tc.scope,
			}))
			var response resource.ValidateConfigResponse
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: tfsdk.Config{Raw: plan.Raw, Schema: plan.Schema}}, &response)
			if tc.want == "" {
				require.Empty(t, response.Diagnostics)
			} else {
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Equal(t, tc.want, response.Diagnostics.Errors()[0].Summary())
			}
		})
	}
}

func TestExecutionPolicySlackScopeRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	selectors, diags := types.ListValueFrom(ctx, types.StringType, []string{"incident-*", "ops"})
	if diags.HasError() {
		t.Fatalf("building selectors: %v", diags.Errors())
	}
	var diagnostics diag.Diagnostics
	apiScope := expandExecutionPolicyScope(ctx, &executionPolicyScopeModel{
		Slack: &executionPolicySlackScopeModel{
			Rule: []*executionPolicySlackScopeRuleModel{{ChannelNameSelectors: selectors}},
		},
	}, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected expand diagnostics: %v", diagnostics.Errors())
	}
	if apiScope == nil || apiScope.Slack == nil || len(apiScope.Slack.Rules) != 1 {
		t.Fatalf("expanded scope = %#v, want one Slack rule", apiScope)
	}
	if got := apiScope.Slack.Rules[0].ChannelNameSelectors; !slices.Equal(got, []string{"incident-*", "ops"}) {
		t.Fatalf("expanded selectors = %v, want [incident-* ops]", got)
	}

	model := flattenExecutionPolicyScope(ctx, apiScope, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("unexpected flatten diagnostics: %v", diagnostics.Errors())
	}
	if model == nil || model.Slack == nil || len(model.Slack.Rule) != 1 {
		t.Fatalf("flattened scope = %#v, want one Slack rule", model)
	}
	if !model.Slack.Rule[0].ChannelNameSelectors.Equal(selectors) {
		t.Fatalf("flattened selectors = %v, want %v", model.Slack.Rule[0].ChannelNameSelectors, selectors)
	}
}
