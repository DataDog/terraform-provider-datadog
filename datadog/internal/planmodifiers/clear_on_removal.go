package planmodifiers

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ClearableConfiguredKey is the resource private state key recording which
// clearable attributes were set in configuration at the last successful apply.
// Its value is a JSON object mapping each top-level attribute name to a bool.
//
// Terraform state cannot tell a value the practitioner removed from
// configuration apart from a value the server populated (or an import adopted)
// that was never configured: both are null in configuration and set in state.
// Only the first should be cleared, so the decision is made from this record
// rather than from prior state.
const ClearableConfiguredKey = "clearable_configured"

// PrivateStateGetter is satisfied by the Framework's resource private state
// (request.Private in plan modifiers and CRUD requests).
type PrivateStateGetter interface {
	GetKey(ctx context.Context, key string) ([]byte, diag.Diagnostics)
}

// PrivateStateSetter is satisfied by the Framework's resource private state
// (response.Private in Create and Update).
type PrivateStateSetter interface {
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}

// ClearableConfigured returns the recorded configured flags. A resource with
// no record (created by an older provider version, or imported and not yet
// applied) yields an empty map: no attribute is treated as configured, so no
// clear value is ever sent for it.
func ClearableConfigured(ctx context.Context, private PrivateStateGetter) (map[string]bool, diag.Diagnostics) {
	configured := map[string]bool{}
	if private == nil {
		return configured, nil
	}
	raw, diags := private.GetKey(ctx, ClearableConfiguredKey)
	if diags.HasError() || len(raw) == 0 {
		return configured, diags
	}
	if err := json.Unmarshal(raw, &configured); err != nil {
		// A malformed record is treated as absent: failing closed means not
		// clearing, which is the behavior without this feature.
		return map[string]bool{}, diags
	}
	return configured, diags
}

// SetClearableConfigured records, for each named top-level attribute, whether
// config sets it. Generated Create and Update call it after a successful apply.
func SetClearableConfigured(ctx context.Context, private PrivateStateSetter, config tfsdk.Config, names ...string) diag.Diagnostics {
	var diags diag.Diagnostics
	configured := make(map[string]bool, len(names))
	for _, name := range names {
		var value attr.Value
		diags.Append(config.GetAttribute(ctx, path.Root(name), &value)...)
		if diags.HasError() {
			return diags
		}
		configured[name] = value != nil && !value.IsNull()
	}
	raw, err := json.Marshal(configured)
	if err != nil {
		diags.AddError("unable to record configured clearable attributes", err.Error())
		return diags
	}
	diags.Append(private.SetKey(ctx, ClearableConfiguredKey, raw)...)
	return diags
}

const clearableDescription = "When a value previously set in configuration is removed, plans the attribute as unknown so Update sends its clear value. Otherwise keeps the prior state value, like UseStateForUnknown."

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

type clearableAction int

const (
	clearableKeep     clearableAction = iota // leave the planned value alone
	clearableUseState                        // plan the prior state value
	clearableUnknown                         // plan unknown so Update runs and clears
)

// clearableDecide holds the decision shared by every typed modifier.
//
//   - Create, an unknown configuration, or a configured value: Framework
//     behavior is kept.
//   - Configuration null, the attribute was configured at the last apply, and
//     state still holds a value: plan unknown. This creates a diff even when
//     nothing else changed (Terraform proposes the prior value for a null
//     Optional+Computed attribute, so the plan would otherwise equal prior
//     state and Update would never run), and Update sends the clear value.
//     Unknown, not null, because the API may answer a clear with an empty
//     value ("" or {}) rather than omitting the field.
//   - Otherwise (never configured, for example populated by the server or
//     adopted by import): keep the prior state value, like UseStateForUnknown,
//     so an unrelated update neither shows a diff for it nor clears it.
func clearableDecide(ctx context.Context, req clearableRequest) (clearableAction, diag.Diagnostics) {
	if req.stateRawNull || req.config.IsUnknown() || !req.config.IsNull() {
		return clearableKeep, nil
	}
	configured, diags := ClearableConfigured(ctx, req.private)
	if diags.HasError() {
		return clearableKeep, diags
	}
	if configured[req.path.String()] && !req.state.IsNull() {
		return clearableUnknown, diags
	}
	if req.plan.IsUnknown() {
		return clearableUseState, diags
	}
	return clearableKeep, diags
}

type clearableRequest struct {
	path         path.Path
	stateRawNull bool
	config       attr.Value
	state        attr.Value
	plan         attr.Value
	private      PrivateStateGetter
}

func (clearableModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.StringUnknown()
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}

func (clearableModifier) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.Int64Unknown()
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}

func (clearableModifier) PlanModifyFloat64(ctx context.Context, req planmodifier.Float64Request, resp *planmodifier.Float64Response) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.Float64Unknown()
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}

func (clearableModifier) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.BoolUnknown()
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}

func (clearableModifier) PlanModifyMap(ctx context.Context, req planmodifier.MapRequest, resp *planmodifier.MapResponse) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.MapUnknown(req.PlanValue.ElementType(ctx))
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}

func (clearableModifier) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.SetUnknown(req.PlanValue.ElementType(ctx))
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}

func (clearableModifier) PlanModifyList(ctx context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	action, diags := clearableDecide(ctx, clearableRequest{req.Path, req.State.Raw.IsNull(), req.ConfigValue, req.StateValue, req.PlanValue, req.Private})
	resp.Diagnostics.Append(diags...)
	switch action {
	case clearableUnknown:
		resp.PlanValue = types.ListUnknown(req.PlanValue.ElementType(ctx))
	case clearableUseState:
		resp.PlanValue = req.StateValue
	}
}
