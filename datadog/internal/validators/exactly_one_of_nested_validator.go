package validators

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/helpers/validatordiag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.Object = exactlyOneOfNestedValidator{}

type exactlyOneOfNestedValidator struct {
	names []string
}

// ExactlyOneOfNested returns an object validator that checks that exactly one of
// the given attributes or blocks of the object is set (not null).
//
// It works like listvalidator.ExactlyOneOf with MatchRelative().AtParent()
// expressions, but only reads the object's own value. Path expressions are
// resolved against the whole resource config, so attaching them to a block
// that repeats N times makes validation O(N^2); this validator is O(1) per object.
func ExactlyOneOfNested(names ...string) validator.Object {
	return exactlyOneOfNestedValidator{names: names}
}

func (v exactlyOneOfNestedValidator) Description(ctx context.Context) string {
	return v.MarkdownDescription(ctx)
}

func (v exactlyOneOfNestedValidator) MarkdownDescription(_ context.Context) string {
	return fmt.Sprintf("Ensure that one and only one of these is set: %s", strings.Join(v.names, ", "))
}

func (v exactlyOneOfNestedValidator) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	attrs := req.ConfigValue.Attributes()
	paths := make([]string, 0, len(v.names))
	count := 0
	for _, name := range v.names {
		paths = append(paths, req.Path.AtName(name).String())
		val, ok := attrs[name]
		if !ok {
			continue
		}
		// Delay validation until every involved value is known.
		if val.IsUnknown() {
			return
		}
		if !val.IsNull() {
			count++
		}
	}

	expressions := "[" + strings.Join(paths, ",") + "]"
	if count == 0 {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeCombinationDiagnostic(
			req.Path,
			fmt.Sprintf("No attribute specified when one (and only one) of %s is required", expressions),
		))
	}
	if count > 1 {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeCombinationDiagnostic(
			req.Path,
			fmt.Sprintf("%d attributes specified when one (and only one) of %s is required", count, expressions),
		))
	}
}
