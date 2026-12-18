package validators

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExactlyOneOfNested(t *testing.T) {
	blockType := types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{}}}
	attrTypes := map[string]attr.Type{
		"include": blockType,
		"exclude": blockType,
		"all":     types.BoolType,
	}
	block := types.ListValueMust(blockType.ElemType, []attr.Value{types.ObjectValueMust(map[string]attr.Type{}, map[string]attr.Value{})})
	nullBlock := types.ListNull(blockType.ElemType)

	obj := func(include, exclude attr.Value, all types.Bool) types.Object {
		return types.ObjectValueMust(attrTypes, map[string]attr.Value{
			"include": include,
			"exclude": exclude,
			"all":     all,
		})
	}

	cases := []struct {
		name      string
		value     types.Object
		wantError string
	}{
		{"one block set", obj(block, nullBlock, types.BoolNull()), ""},
		{"only bool set", obj(nullBlock, nullBlock, types.BoolValue(true)), ""},
		{"bool set to false counts as set", obj(nullBlock, nullBlock, types.BoolValue(false)), ""},
		{"none set", obj(nullBlock, nullBlock, types.BoolNull()), "No attribute specified when one (and only one) of"},
		{"two set", obj(block, nullBlock, types.BoolValue(true)), "2 attributes specified when one (and only one) of"},
		{"three set", obj(block, block, types.BoolValue(true)), "3 attributes specified when one (and only one) of"},
		{"unknown member delays validation", obj(nullBlock, nullBlock, types.BoolUnknown()), ""},
		{"null object is skipped", types.ObjectNull(attrTypes), ""},
		{"unknown object is skipped", types.ObjectUnknown(attrTypes), ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := path.Root("scope").AtListIndex(0)
			req := validator.ObjectRequest{Path: p, PathExpression: p.Expression(), ConfigValue: tc.value}
			resp := &validator.ObjectResponse{}
			ExactlyOneOfNested("include", "exclude", "all").ValidateObject(context.Background(), req, resp)

			if tc.wantError == "" {
				if resp.Diagnostics.HasError() {
					t.Fatalf("unexpected error: %v", resp.Diagnostics)
				}
				return
			}
			if resp.Diagnostics.ErrorsCount() != 1 {
				t.Fatalf("expected 1 error, got %v", resp.Diagnostics)
			}
			d := resp.Diagnostics.Errors()[0]
			if d.Summary() != "Invalid Attribute Combination" {
				t.Errorf("unexpected summary %q", d.Summary())
			}
			if !strings.Contains(d.Detail(), tc.wantError) || !strings.Contains(d.Detail(), "scope[0].include,scope[0].exclude,scope[0].all") {
				t.Errorf("unexpected detail %q", d.Detail())
			}
		})
	}
}
