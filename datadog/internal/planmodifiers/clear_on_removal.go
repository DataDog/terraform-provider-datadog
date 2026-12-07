package planmodifiers

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

const clearableDescription = "Preserves prior state when unset in configuration and null in state, but leaves the plan unknown when a previously set value is removed from configuration so Update can send its clear value."

// ClearableString returns a plan modifier for Optional+Computed string
// attributes that have an Update clear value.
func ClearableString() planmodifier.String { return clearableModifier{} }

// ClearableInt64 returns a plan modifier for Optional+Computed int64
// attributes that have an Update clear value.
func ClearableInt64() planmodifier.Int64 { return clearableModifier{} }

// ClearableFloat64 returns a plan modifier for Optional+Computed float64
// attributes that have an Update clear value.
func ClearableFloat64() planmodifier.Float64 { return clearableModifier{} }

// ClearableBool returns a plan modifier for Optional+Computed bool
// attributes that have an Update clear value.
func ClearableBool() planmodifier.Bool { return clearableModifier{} }

// ClearableMap returns a plan modifier for Optional+Computed map
// attributes that have an Update clear value.
func ClearableMap() planmodifier.Map { return clearableModifier{} }

// ClearableSet returns a plan modifier for Optional+Computed set
// attributes that have an Update clear value.
func ClearableSet() planmodifier.Set { return clearableModifier{} }

// ClearableList returns a plan modifier for Optional+Computed list (including
// ListNestedAttribute) attributes that have an Update clear value.
func ClearableList() planmodifier.List { return clearableModifier{} }

type clearableModifier struct{}

func (clearableModifier) Description(_ context.Context) string { return clearableDescription }
func (clearableModifier) MarkdownDescription(ctx context.Context) string {
	return clearableDescription
}

func (clearableModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (clearableModifier) PlanModifyInt64(_ context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (clearableModifier) PlanModifyFloat64(_ context.Context, req planmodifier.Float64Request, resp *planmodifier.Float64Response) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (clearableModifier) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (clearableModifier) PlanModifyMap(_ context.Context, req planmodifier.MapRequest, resp *planmodifier.MapResponse) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (clearableModifier) PlanModifySet(_ context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (clearableModifier) PlanModifyList(_ context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	if req.State.Raw.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		return
	}
	resp.PlanValue = req.StateValue
}
