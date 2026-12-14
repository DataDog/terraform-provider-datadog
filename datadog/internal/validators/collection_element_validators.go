package validators

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var (
	_ validator.String  = canonicalUUIDValidator{}
	_ validator.String  = canonicalRFC3339Validator{}
	_ validator.Float64 = float32RoundTripValidator{}
	_ validator.Int64   = int32RangeValidator{}
)

// CanonicalUUIDValidator validates that a string is a valid UUID in canonical
// lowercase form, matching uuid.UUID.String() returned by API state mapping.
func CanonicalUUIDValidator() validator.String {
	return canonicalUUIDValidator{}
}

type canonicalUUIDValidator struct{}

func (v canonicalUUIDValidator) Description(_ context.Context) string {
	return "value must be a valid canonical lowercase UUID"
}

func (v canonicalUUIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v canonicalUUIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueString()
	parsed, err := uuid.Parse(raw)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid UUID", err.Error())
		return
	}
	if canonical := parsed.String(); canonical != raw {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Non-canonical UUID",
			fmt.Sprintf("Expected canonical lowercase UUID %q, got %q.", canonical, raw),
		)
	}
}

// CanonicalRFC3339Validator validates that a string is a valid RFC 3339
// timestamp in canonical UTC time.RFC3339Nano form, matching API state mapping.
func CanonicalRFC3339Validator() validator.String {
	return canonicalRFC3339Validator{}
}

type canonicalRFC3339Validator struct{}

func (v canonicalRFC3339Validator) Description(_ context.Context) string {
	return "value must be a valid canonical RFC 3339 timestamp"
}

func (v canonicalRFC3339Validator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v canonicalRFC3339Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueString()
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid RFC 3339 timestamp", err.Error())
		return
	}
	if canonical := parsed.UTC().Format(time.RFC3339Nano); canonical != raw {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Non-canonical RFC 3339 timestamp",
			fmt.Sprintf("Expected canonical UTC RFC 3339 timestamp %q, got %q.", canonical, raw),
		)
	}
}

// Float32RoundTripValidator validates that a float64 value can be represented
// accurately as a 32-bit float and round-trips through its shortest float32
// decimal form without precision loss or overflow.
func Float32RoundTripValidator() validator.Float64 {
	return float32RoundTripValidator{}
}

type float32RoundTripValidator struct{}

func (v float32RoundTripValidator) Description(_ context.Context) string {
	return "value must be representable as a finite 32-bit float without precision loss"
}

func (v float32RoundTripValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v float32RoundTripValidator) ValidateFloat64(_ context.Context, req validator.Float64Request, resp *validator.Float64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueFloat64()
	f32 := float32(raw)
	if math.IsInf(float64(f32), 0) || math.IsNaN(float64(f32)) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Float32 overflow",
			fmt.Sprintf("Value %g cannot be represented as a finite 32-bit float.", raw),
		)
		return
	}
	roundTripped, err := strconv.ParseFloat(strconv.FormatFloat(float64(f32), 'g', -1, 32), 64)
	if err != nil || roundTripped != raw {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Float32 precision loss",
			fmt.Sprintf("Value %g loses precision as a 32-bit float (nearest 32-bit value is %g).", raw, roundTripped),
		)
	}
}

// Int32RangeValidator validates that an int64 value fits in a signed 32-bit
// integer ([math.MinInt32, math.MaxInt32]) without truncation or wraparound.
func Int32RangeValidator() validator.Int64 {
	return int32RangeValidator{}
}

type int32RangeValidator struct{}

func (v int32RangeValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be between %d and %d", math.MinInt32, math.MaxInt32)
}

func (v int32RangeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v int32RangeValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueInt64()
	if raw < math.MinInt32 || raw > math.MaxInt32 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Int32 overflow",
			fmt.Sprintf("Value %d must be between %d and %d.", raw, math.MinInt32, math.MaxInt32),
		)
	}
}
