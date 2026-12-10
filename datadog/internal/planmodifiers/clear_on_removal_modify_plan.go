package planmodifiers

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// MarkComputedUnknownOnClear is called from the resource-level ModifyPlan of
// a resource with Clearable* attributes. names are the Terraform names of
// those top-level attributes.
//
// Removing a configured Optional+Computed attribute is often the only change
// in a plan. Terraform proposes the prior state value for it, so the
// Framework sees no change and skips marking Computed attributes that are
// null in configuration as unknown. That marking runs before attribute plan
// modifiers, so it does not run again when a Clearable* modifier then plans
// the attribute as unknown. Computed values that Update changes (a revision,
// a modification time) would stay planned at their prior state values, and
// apply would fail with "Provider produced inconsistent result after apply".
// See hashicorp/terraform-plugin-framework#456.
//
// When one of names is being cleared (planned unknown while prior state holds
// a value), this marks those Computed values unknown, using the same rule as
// the Framework: Computed, null in configuration, and no schema default.
// Attributes with their own plan modifiers (UseStateForUnknown, Clearable*,
// ...) and their descendants are skipped: their modifiers already ran and
// chose their planned values. If the Framework already marked the values,
// because something else in the plan changed too, this changes nothing.
func MarkComputedUnknownOnClear(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse, names ...string) {
	if request.State.Raw.IsNull() || request.Plan.Raw.IsNull() {
		return // Create or destroy.
	}
	clearing, diags := anyClearing(ctx, request, names)
	response.Diagnostics.Append(diags...)
	if diags.HasError() || !clearing {
		return
	}

	schema := request.Plan.Schema
	config := request.Config.Raw
	modified, err := tftypes.Transform(response.Plan.Raw, func(p *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
		steps := p.Steps()
		if len(steps) == 0 || !value.IsKnown() {
			return value, nil
		}
		attribute, err := schema.AttributeAtTerraformPath(ctx, p)
		if err != nil {
			// Blocks, elements of a primitive collection, and values inside a
			// dynamic attribute have no schema attribute of their own; the
			// Framework does not mark them either.
			return value, nil
		}
		if !attribute.IsComputed() || hasDefault(attribute) || hasPlanModifiers(attribute) {
			return value, nil
		}
		configNull, err := configIsNull(config, p)
		if err != nil {
			return value, err
		}
		if !configNull {
			return value, nil
		}
		// The Framework marked an unconfigured ancestor with plan modifiers
		// unknown too, and those modifiers then replaced it whole (with its
		// prior state value, for UseStateForUnknown).
		for i := len(steps) - 1; i > 0; i-- {
			ancestorPath := tftypes.NewAttributePathWithSteps(steps[:i])
			ancestor, err := schema.AttributeAtTerraformPath(ctx, ancestorPath)
			if err != nil || !ancestor.IsComputed() || !hasPlanModifiers(ancestor) {
				continue
			}
			ancestorConfigNull, err := configIsNull(config, ancestorPath)
			if err != nil {
				return value, err
			}
			if ancestorConfigNull {
				return value, nil
			}
		}
		valueType := value.Type()
		if _, dynamic := attribute.GetType().(basetypes.DynamicTypable); dynamic {
			valueType = tftypes.DynamicPseudoType
		}
		return tftypes.NewValue(valueType, tftypes.UnknownValue), nil
	})
	if err != nil {
		response.Diagnostics.AddError("unable to mark computed attributes unknown for a cleared attribute", err.Error())
		return
	}
	response.Plan.Raw = modified
}

// anyClearing reports whether a Clearable* modifier planned one of names as
// unknown to clear it: unknown in the plan, a value in prior state, and null
// in configuration.
func anyClearing(ctx context.Context, request resource.ModifyPlanRequest, names []string) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	for _, name := range names {
		var config, state, plan attr.Value
		diags.Append(request.Config.GetAttribute(ctx, path.Root(name), &config)...)
		diags.Append(request.State.GetAttribute(ctx, path.Root(name), &state)...)
		diags.Append(request.Plan.GetAttribute(ctx, path.Root(name), &plan)...)
		if diags.HasError() {
			return false, diags
		}
		if config == nil || state == nil || plan == nil {
			continue
		}
		if config.IsNull() && !state.IsNull() && !state.IsUnknown() && plan.IsUnknown() {
			return true, diags
		}
	}
	return false, diags
}

// configIsNull follows the Framework: a path that walks off the configuration
// (tftypes.ErrInvalidStep) is judged by the value where the walk stopped.
func configIsNull(config tftypes.Value, p *tftypes.AttributePath) (bool, error) {
	found, _, err := tftypes.WalkAttributePath(config, p)
	if err != nil && err != tftypes.ErrInvalidStep {
		return false, fmt.Errorf("walking configuration at %s: %w", p, err)
	}
	value, ok := found.(tftypes.Value)
	if !ok {
		return false, fmt.Errorf("unexpected configuration type %T at %s", found, p)
	}
	return value.IsNull(), nil
}

// hasDefault reports whether a schema attribute declares a Default, matching
// the Framework's internal fwschema.AttributeWith*DefaultValue interfaces.
func hasDefault(attribute any) bool {
	switch a := attribute.(type) {
	case interface{ BoolDefaultValue() defaults.Bool }:
		return a.BoolDefaultValue() != nil
	case interface{ Float32DefaultValue() defaults.Float32 }:
		return a.Float32DefaultValue() != nil
	case interface{ Float64DefaultValue() defaults.Float64 }:
		return a.Float64DefaultValue() != nil
	case interface{ Int32DefaultValue() defaults.Int32 }:
		return a.Int32DefaultValue() != nil
	case interface{ Int64DefaultValue() defaults.Int64 }:
		return a.Int64DefaultValue() != nil
	case interface{ ListDefaultValue() defaults.List }:
		return a.ListDefaultValue() != nil
	case interface{ MapDefaultValue() defaults.Map }:
		return a.MapDefaultValue() != nil
	case interface{ NumberDefaultValue() defaults.Number }:
		return a.NumberDefaultValue() != nil
	case interface{ ObjectDefaultValue() defaults.Object }:
		return a.ObjectDefaultValue() != nil
	case interface{ SetDefaultValue() defaults.Set }:
		return a.SetDefaultValue() != nil
	case interface{ StringDefaultValue() defaults.String }:
		return a.StringDefaultValue() != nil
	case interface{ DynamicDefaultValue() defaults.Dynamic }:
		return a.DynamicDefaultValue() != nil
	}
	return false
}

// hasPlanModifiers reports whether a schema attribute declares plan
// modifiers, matching the Framework's internal
// fwxschema.AttributeWith*PlanModifiers interfaces.
func hasPlanModifiers(attribute any) bool {
	switch a := attribute.(type) {
	case interface{ BoolPlanModifiers() []planmodifier.Bool }:
		return len(a.BoolPlanModifiers()) > 0
	case interface{ Float32PlanModifiers() []planmodifier.Float32 }:
		return len(a.Float32PlanModifiers()) > 0
	case interface{ Float64PlanModifiers() []planmodifier.Float64 }:
		return len(a.Float64PlanModifiers()) > 0
	case interface{ Int32PlanModifiers() []planmodifier.Int32 }:
		return len(a.Int32PlanModifiers()) > 0
	case interface{ Int64PlanModifiers() []planmodifier.Int64 }:
		return len(a.Int64PlanModifiers()) > 0
	case interface{ ListPlanModifiers() []planmodifier.List }:
		return len(a.ListPlanModifiers()) > 0
	case interface{ MapPlanModifiers() []planmodifier.Map }:
		return len(a.MapPlanModifiers()) > 0
	case interface{ NumberPlanModifiers() []planmodifier.Number }:
		return len(a.NumberPlanModifiers()) > 0
	case interface{ ObjectPlanModifiers() []planmodifier.Object }:
		return len(a.ObjectPlanModifiers()) > 0
	case interface{ SetPlanModifiers() []planmodifier.Set }:
		return len(a.SetPlanModifiers()) > 0
	case interface{ StringPlanModifiers() []planmodifier.String }:
		return len(a.StringPlanModifiers()) > 0
	case interface{ DynamicPlanModifiers() []planmodifier.Dynamic }:
		return len(a.DynamicPlanModifiers()) > 0
	}
	return false
}
