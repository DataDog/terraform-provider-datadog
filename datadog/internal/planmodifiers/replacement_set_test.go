package planmodifiers

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestReplacementSet(t *testing.T) {
	ctx := context.Background()
	weights := schema.SetNestedAttribute{
		Required: true,
		NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"id":    schema.StringAttribute{Computed: true},
			"key":   schema.StringAttribute{Optional: true, Computed: true},
			"value": schema.Int64Attribute{Required: true},
			"note":  schema.StringAttribute{Optional: true},
		}},
	}
	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"rules": schema.ListNestedAttribute{
			Required: true,
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"name":    schema.StringAttribute{Required: true},
				"weights": weights,
			}},
		},
	}}
	weightType := weights.GetType().(types.SetType).ElemType.(types.ObjectType)
	weight := func(id, key types.String, value int64) attr.Value {
		return types.ObjectValueMust(weightType.AttrTypes, map[string]attr.Value{
			"id": id, "key": key, "value": types.Int64Value(value), "note": types.StringNull(),
		})
	}
	null, unknown, key := types.StringNull(), types.StringUnknown(), types.StringValue("explicit")
	config := types.SetValueMust(weightType, []attr.Value{weight(null, key, 25), weight(null, null, 75)})
	prior := types.SetValueMust(weightType, []attr.Value{
		weight(types.StringValue("old-75"), types.StringValue("resolved"), 75),
		weight(types.StringValue("old-25"), key, 25),
	})
	// A different rule at the same position has identical configured weights.
	// Terraform's proposal can retain all computed fields from the first rule.
	type rule struct {
		Name    string    `tfsdk:"name"`
		Weights types.Set `tfsdk:"weights"`
	}
	plan := func(name string) tfsdk.Plan {
		p := tfsdk.Plan{Schema: s}
		require.Empty(t, p.Set(ctx, struct {
			Rules []rule `tfsdk:"rules"`
		}{Rules: []rule{{Name: name, Weights: prior}}}))
		return p
	}
	before := plan("staff")
	req := planmodifier.SetRequest{
		Path:        path.Root("rules").AtListIndex(0).AtName("weights"),
		State:       tfsdk.State{Schema: s, Raw: before.Raw},
		Plan:        before,
		ConfigValue: config,
		PlanValue:   prior,
		StateValue:  prior,
	}
	resp := planmodifier.SetResponse{PlanValue: prior}
	ReplacementSet().PlanModifySet(ctx, req, &resp)
	require.Empty(t, resp.Diagnostics)
	require.True(t, prior.Equal(resp.PlanValue), "unchanged plans must stay clean")

	req.Plan = plan("beta")
	ReplacementSet().PlanModifySet(ctx, req, &resp)
	require.Empty(t, resp.Diagnostics)
	want := types.SetValueMust(weightType, []attr.Value{weight(unknown, key, 25), weight(unknown, unknown, 75)})
	require.True(t, want.Equal(resp.PlanValue), "unexpected plan: %s", resp.PlanValue)
}
