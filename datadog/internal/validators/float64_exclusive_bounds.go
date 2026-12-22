package validators

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var (
	_ validator.Float64 = float64GreaterThanValidator{}
	_ validator.Float64 = float64LessThanValidator{}
)

// Float64GreaterThan validates that a float64 value is strictly greater than
// minVal, matching OpenAPI exclusiveMinimum semantics.
func Float64GreaterThan(minVal float64) validator.Float64 {
	return float64GreaterThanValidator{minVal: minVal}
}

type float64GreaterThanValidator struct {
	minVal float64
}

func (v float64GreaterThanValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be strictly greater than %s", strconv.FormatFloat(v.minVal, 'g', -1, 64))
}

func (v float64GreaterThanValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v float64GreaterThanValidator) ValidateFloat64(_ context.Context, req validator.Float64Request, resp *validator.Float64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueFloat64()
	if raw <= v.minVal {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Value %s must be strictly greater than %s.",
				strconv.FormatFloat(raw, 'g', -1, 64),
				strconv.FormatFloat(v.minVal, 'g', -1, 64),
			),
		)
	}
}

// Float64LessThan validates that a float64 value is strictly less than maxVal,
// matching OpenAPI exclusiveMaximum semantics.
func Float64LessThan(maxVal float64) validator.Float64 {
	return float64LessThanValidator{maxVal: maxVal}
}

type float64LessThanValidator struct {
	maxVal float64
}

func (v float64LessThanValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be strictly less than %s", strconv.FormatFloat(v.maxVal, 'g', -1, 64))
}

func (v float64LessThanValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v float64LessThanValidator) ValidateFloat64(_ context.Context, req validator.Float64Request, resp *validator.Float64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueFloat64()
	if raw >= v.maxVal {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Value %s must be strictly less than %s.",
				strconv.FormatFloat(raw, 'g', -1, 64),
				strconv.FormatFloat(v.maxVal, 'g', -1, 64),
			),
		)
	}
}
