package planmodifiers

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestMarkComputedUnknownOnClear(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	etagObject := map[string]schema.Attribute{"etag": schema.StringAttribute{Computed: true}}
	resourceSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"id":       schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"name":     schema.StringAttribute{Required: true},
		"revision": schema.StringAttribute{Computed: true},
		"mode":     schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("auto")},
		"team_id":  schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{ClearableString()}},
		// Unconfigured and kept whole from state by its own modifier.
		"settings": schema.SingleNestedAttribute{
			Optional: true, Computed: true, Attributes: etagObject,
			PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
		},
		// Configured, so its Computed child is the server's to change.
		"options": schema.SingleNestedAttribute{Optional: true, Attributes: etagObject},
	}}
	etagType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"etag": tftypes.String}}
	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"id": tftypes.String, "name": tftypes.String, "revision": tftypes.String, "mode": tftypes.String,
		"team_id": tftypes.String, "settings": etagType, "options": etagType,
	}}
	str := func(v any) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	etag := func(v any) tftypes.Value {
		return tftypes.NewValue(etagType, map[string]tftypes.Value{"etag": str(v)})
	}
	object := func(values map[string]tftypes.Value) tftypes.Value {
		all := map[string]tftypes.Value{
			"id": str("w-1"), "name": str("widget"), "revision": str("3"), "mode": str("auto"),
			"team_id": str("team"), "settings": etag("s-1"), "options": etag("o-1"),
		}
		for k, v := range values {
			all[k] = v
		}
		return tftypes.NewValue(objectType, all)
	}
	unknown := str(tftypes.UnknownValue)

	state := object(nil)
	config := object(map[string]tftypes.Value{
		"id": str(nil), "revision": str(nil), "mode": str(nil), "team_id": str(nil),
		"settings": tftypes.NewValue(etagType, nil), "options": etag(nil),
	})
	// What the Framework hands ModifyPlan after the attribute modifiers ran
	// on a removal-only plan: ClearableString planned team_id unknown, and
	// nothing else was marked.
	clearingPlan := object(map[string]tftypes.Value{"team_id": unknown})

	run := func(state, plan tftypes.Value) tftypes.Value {
		request := resource.ModifyPlanRequest{
			Config: tfsdk.Config{Schema: resourceSchema, Raw: config},
			State:  tfsdk.State{Schema: resourceSchema, Raw: state},
			Plan:   tfsdk.Plan{Schema: resourceSchema, Raw: plan},
		}
		response := &resource.ModifyPlanResponse{Plan: request.Plan}
		MarkComputedUnknownOnClear(ctx, request, response, "team_id")
		require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
		return response.Plan.Raw
	}

	t.Run("clearing marks unconfigured computed values unknown", func(t *testing.T) {
		t.Parallel()
		require.True(t, run(state, clearingPlan).Equal(object(map[string]tftypes.Value{
			"team_id":  unknown,
			"revision": unknown,
			"options":  etag(tftypes.UnknownValue),
		})))
	})
	t.Run("no clear leaves the plan alone", func(t *testing.T) {
		t.Parallel()
		require.True(t, run(state, state).Equal(state))
	})
	t.Run("an unknown team_id with no prior value is not a clear", func(t *testing.T) {
		t.Parallel()
		noTeam := object(map[string]tftypes.Value{"team_id": str(nil)})
		require.True(t, run(noTeam, clearingPlan).Equal(clearingPlan))
	})
	t.Run("create leaves the plan alone", func(t *testing.T) {
		t.Parallel()
		require.True(t, run(tftypes.NewValue(objectType, nil), clearingPlan).Equal(clearingPlan))
	})
	t.Run("destroy leaves the plan alone", func(t *testing.T) {
		t.Parallel()
		destroy := tftypes.NewValue(objectType, nil)
		require.True(t, run(state, destroy).Equal(destroy))
	})
}
