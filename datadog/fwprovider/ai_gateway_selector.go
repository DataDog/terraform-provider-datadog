package fwprovider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// aiGatewaySelectorModel is one entry of an AI Gateway template selector, shared by budgets and rate limits.
type aiGatewaySelectorModel struct {
	Dim      types.String `tfsdk:"dim"`
	PerValue types.Bool   `tfsdk:"per_value"`
	Values   types.Set    `tfsdk:"values"`
}

var aiGatewaySelectorAttrTypes = map[string]attr.Type{
	"dim":       types.StringType,
	"per_value": types.BoolType,
	"values":    types.SetType{ElemType: types.StringType},
}

var aiGatewaySelectorType = types.ObjectType{AttrTypes: aiGatewaySelectorAttrTypes}

// aiGatewaySelectorNestedObject is the schema of a selector entry. unit names what each matched value gets, such as
// "budget instance" or "allowance", and pooled names what is shared when per_value is false, such as "spend".
func aiGatewaySelectorNestedObject(unit, pooled string) schema.NestedAttributeObject {
	return schema.NestedAttributeObject{
		Attributes: map[string]schema.Attribute{
			"dim": schema.StringAttribute{
				Description: "Dimension to match: `user_id`, `team_id`, `model`, `provider`, or `tag:<key>` with a lowercase key.",
				Required:    true,
			},
			"per_value": schema.BoolAttribute{
				Description: fmt.Sprintf("Whether each matched value gets its own %s. When `false`, %s is pooled across all matched values.", unit, pooled),
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"values": schema.SetAttribute{
				Description: "Values the dimension must have. Omit to match any value, including requests that don't have the dimension.",
				Optional:    true,
				ElementType: types.StringType,
				Validators:  []validator.Set{setvalidator.SizeAtLeast(1)},
			},
		},
	}
}

// validateAiGatewaySelector rejects selector entries the API would rewrite on create. A selector can't change after
// creation, so a rewritten entry would plan a replacement on every run.
func validateAiGatewaySelector(entries []aiGatewaySelectorModel) diag.Diagnostics {
	var diags diag.Diagnostics
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.Dim.IsUnknown() || entry.PerValue.IsUnknown() || entry.Values.IsUnknown() {
			continue
		}
		dim := entry.Dim.ValueString()
		if err := validateAiGatewaySelectorDim(dim); err != nil {
			diags.AddAttributeError(path.Root("selector"), "invalid selector dim", err.Error())
			continue
		}
		if seen[dim] {
			diags.AddAttributeError(path.Root("selector"), "invalid selector", fmt.Sprintf("dim %q appears more than once", dim))
		}
		seen[dim] = true

		perValue := entry.PerValue.ValueBool()
		values := len(entry.Values.Elements())
		switch {
		case entry.Values.IsNull() && !perValue:
			diags.AddAttributeError(path.Root("selector"), "invalid selector",
				fmt.Sprintf("dim %q has no values and per_value = false, so it matches everything; remove it", dim))
		case values == 1 && perValue:
			diags.AddAttributeError(path.Root("selector"), "invalid selector",
				fmt.Sprintf("dim %q has a single value, which can't be split; set per_value = false", dim))
		}
	}
	return diags
}

func validateAiGatewaySelectorDim(dim string) error {
	switch dim {
	case "user_id", "team_id", "model", "provider":
		return nil
	}
	key, isTag := strings.CutPrefix(dim, "tag:")
	if !isTag || key == "" {
		return fmt.Errorf("dim %q must be user_id, team_id, model, provider, or tag:<key>", dim)
	}
	if err := validateAiGatewayBudgetTagKey(key); err != nil {
		return fmt.Errorf("dim %q: %w", dim, err)
	}
	return nil
}

// aiGatewaySelectorEntry is the part of an API selector entry that state reads. Budget and rate limit entries are
// distinct API types with the same fields.
type aiGatewaySelectorEntry interface {
	GetDim() string
	GetPerValue() bool
	GetValues() []string
}

// aiGatewaySelectorValue maps an API selector to state. No selector, or an empty one, is null.
func aiGatewaySelectorValue[E any, P interface {
	*E
	aiGatewaySelectorEntry
}](ctx context.Context, selector []E) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	if len(selector) == 0 {
		return types.SetNull(aiGatewaySelectorType), diags
	}
	entries := make([]aiGatewaySelectorModel, 0, len(selector))
	for i := range selector {
		entry := P(&selector[i])
		model := aiGatewaySelectorModel{
			Dim:      types.StringValue(entry.GetDim()),
			PerValue: types.BoolValue(entry.GetPerValue()),
			Values:   types.SetNull(types.StringType),
		}
		if values := entry.GetValues(); len(values) > 0 {
			value, d := types.SetValueFrom(ctx, types.StringType, values)
			diags.Append(d...)
			model.Values = value
		}
		entries = append(entries, model)
	}
	value, d := types.SetValueFrom(ctx, aiGatewaySelectorType, entries)
	diags.Append(d...)
	return value, diags
}

// aiGatewaySelectorEntries maps a configured selector to API entries built by newEntry.
func aiGatewaySelectorEntries[E any](ctx context.Context, selector types.Set, newEntry func(dim string, perValue bool, values []string) E) ([]E, diag.Diagnostics) {
	var diags diag.Diagnostics
	var entries []aiGatewaySelectorModel
	diags.Append(selector.ElementsAs(ctx, &entries, false)...)
	out := make([]E, 0, len(entries))
	for _, entry := range entries {
		var values []string
		if !entry.Values.IsNull() {
			diags.Append(entry.Values.ElementsAs(ctx, &values, false)...)
		}
		out = append(out, newEntry(entry.Dim.ValueString(), entry.PerValue.ValueBool(), values))
	}
	return out, diags
}
