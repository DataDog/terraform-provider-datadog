package planmodifiers

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ReplacementSet prevents a set from inheriting computed fields from the
// previous occupant of a list position during a full replacement.
func ReplacementSet() planmodifier.Set {
	return replacementSet{}
}

type replacementSet struct{}

func (replacementSet) Description(context.Context) string {
	return "Recompute omitted set fields when replacing the enclosing list."
}

func (m replacementSet) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (replacementSet) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.Plan.Raw.IsNull() ||
		req.State.Raw.IsNull() || req.Plan.Raw.Equal(req.State.Raw) {
		return
	}

	// Framework looks up configuration by the entire planned set element.
	// An element with populated server fields won't match the configured
	// element, so those fields can stay known even on a parent reorder.
	// Start from config instead: never correlate set elements by index.
	set, diags := req.Plan.Schema.AttributeAtPath(ctx, req.Path)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config, err := req.ConfigValue.ToTerraformValue(ctx)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Cannot read configured set", err.Error())
		return
	}
	planned, err := tftypes.Transform(config, func(path *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
		if _, field := path.LastStep().(tftypes.AttributeName); !field || !value.IsNull() {
			return value, nil
		}
		field, _, err := tftypes.WalkAttributePath(set, path)
		if err != nil {
			return value, err
		}
		if a, ok := field.(schema.Attribute); ok && a.IsComputed() {
			return tftypes.NewValue(value.Type(), tftypes.UnknownValue), nil
		}
		return value, nil
	})
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Cannot plan replacement set", err.Error())
		return
	}
	result, err := req.ConfigValue.Type(ctx).ValueFromTerraform(ctx, planned)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Cannot decode replacement set", err.Error())
		return
	}
	resp.PlanValue = result.(types.Set)
}
