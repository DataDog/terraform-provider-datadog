package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestOnCallEscalationPolicyAgentRoundTrip(t *testing.T) {
	ctx := context.Background()
	r := &onCallEscalationPolicyResource{}
	var resp datadogV2.EscalationPolicy
	// Decode the wire response to exercise both generated unions, including the
	// included agent resource used by create, update, read and import refresh.
	require.NoError(t, json.Unmarshal([]byte(`{
  "data":{"id":"policy-id","type":"policies","attributes":{"name":"policy","retries":0,"resolve_page_on_policy_end":false},"relationships":{"teams":{"data":[]},"steps":{"data":[{"id":"step-id","type":"steps"},{"id":"human-step-id","type":"steps"}]}}},
  "included":[
   {"id":"step-id","type":"steps","attributes":{"assignment":"default","escalate_after_seconds":60},"relationships":{"targets":{"data":[{"id":"agent-id","type":"agent"}]}}},
   {"id":"human-step-id","type":"steps","attributes":{"assignment":"default","escalate_after_seconds":60},"relationships":{"targets":{"data":[{"id":"user-id","type":"users"},{"id":"team-id","type":"teams"},{"id":"schedule-id","type":"schedules"},{"id":"configured-id","type":"schedule_target"}]}}},
   {"id":"agent-id","type":"agent","attributes":{"display_name":"Bits Investigation"}},
   {"id":"configured-id","type":"schedule_target","attributes":{"position":"next"},"relationships":{"schedule":{"data":{"id":"next-schedule-id","type":"schedules"}}}}
  ]
 }`), &resp))
	require.NoError(t, utils.CheckForUnparsed(resp))
	state := r.stateFromResponse(&resp)
	targets := state.Steps[0].Targets
	require.Equal(t, types.StringValue("agent-id"), targets[0].Agent.ID)
	require.Equal(t, types.StringValue("Bits Investigation"), targets[0].Agent.DisplayName)
	targets = state.Steps[1].Targets
	require.Equal(t, types.StringValue("user-id"), targets[0].User)
	require.Equal(t, types.StringValue("team-id"), targets[1].Team)
	require.Equal(t, types.StringValue("schedule-id"), targets[2].Schedule)
	require.Equal(t, types.StringValue("next-schedule-id"), targets[3].Schedule)
	require.Equal(t, types.StringValue("next"), targets[3].SchedulePosition)

	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError())
	stepSchema := schemaResp.Schema.Blocks["step"].(schema.ListNestedBlock)
	targetSchema := stepSchema.NestedObject.Blocks["target"].(schema.ListNestedBlock)
	agentSchema := targetSchema.NestedObject.Attributes["agent"].(schema.SingleNestedAttribute)
	displayNameSchema := agentSchema.Attributes["display_name"].(schema.StringAttribute)
	require.True(t, displayNameSchema.Computed)
	require.False(t, displayNameSchema.Optional)
	require.False(t, displayNameSchema.Required)

	tfState := tfsdk.State{Schema: schemaResp.Schema}
	diags := tfState.Set(ctx, &state)
	require.False(t, diags.HasError(), "%v", diags)
	var decoded onCallEscalationPolicyModel
	require.False(t, tfState.Get(ctx, &decoded).HasError())
	require.Equal(t, state, decoded)
	importResp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "policy-id"}, importResp)
	require.False(t, importResp.Diagnostics.HasError(), "%v", importResp.Diagnostics)
	var importedID string
	require.False(t, importResp.State.GetAttribute(ctx, frameworkPath.Root("id"), &importedID).HasError())
	require.Equal(t, "policy-id", importedID)

	create, diags := r.buildOnCallEscalationPolicyRequestBody(ctx, &decoded)
	require.False(t, diags.HasError(), "%v", diags)
	update, diags := r.buildOnCallEscalationPolicyUpdateRequestBody(ctx, &decoded)
	require.False(t, diags.HasError(), "%v", diags)
	for _, body := range []interface{}{create, update} {
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		var wire map[string]interface{}
		require.NoError(t, json.Unmarshal(payload, &wire))
		attrs := wire["data"].(map[string]interface{})["attributes"].(map[string]interface{})
		step := attrs["steps"].([]interface{})[0].(map[string]interface{})
		target := step["targets"].([]interface{})[0]
		require.Equal(t, map[string]interface{}{"id": "agent-id", "type": "agent"}, target)
	}
}

func TestOnCallEscalationPolicyAgentRequestDefaults(t *testing.T) {
	r := &onCallEscalationPolicyResource{}
	for _, value := range []types.String{types.StringNull(), types.StringUnknown()} {
		plan := &onCallEscalationPolicyModel{
			ID: types.StringValue("policy-id"), Name: types.StringValue("policy"),
			Teams: types.ListValueMust(types.StringType, []attr.Value{}),
			Steps: []*escalationStepModel{{EscalateAfter: types.Int64Value(60), Targets: []*escalationTargetModel{{Agent: &escalationAgentTargetModel{ID: value, DisplayName: value}}}}},
		}
		create, diags := r.buildOnCallEscalationPolicyRequestBody(context.Background(), plan)
		require.False(t, diags.HasError(), "%v", diags)
		target := create.Data.Attributes.Steps[0].Targets[0]
		require.Equal(t, datadogV2.ESCALATIONPOLICYSTEPTARGETTYPE_AGENT, target.GetType())
		require.Nil(t, target.Id)
		require.Nil(t, target.Config)
	}
}

func TestOnCallEscalationPolicyTargetValidation(t *testing.T) {
	for name, target := range map[string]*escalationTargetModel{
		"empty":              {},
		"agent and user":     {Agent: &escalationAgentTargetModel{}, User: types.StringValue("user-id")},
		"agent and team":     {Agent: &escalationAgentTargetModel{}, Team: types.StringValue("team-id")},
		"agent and schedule": {Agent: &escalationAgentTargetModel{}, Schedule: types.StringValue("schedule-id")},
		"agent and position": {Agent: &escalationAgentTargetModel{}, SchedulePosition: types.StringValue("next")},
	} {
		t.Run(name, func(t *testing.T) {
			diags := diag.Diagnostics{}
			require.Nil(t, createTarget(target, &diags))
			require.True(t, diags.HasError())
		})
	}
}
