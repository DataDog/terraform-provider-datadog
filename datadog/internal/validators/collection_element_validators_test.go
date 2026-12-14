package validators

import (
	"context"
	"math"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestCanonicalUUIDValidator(t *testing.T) {
	ctx := context.Background()
	v := CanonicalUUIDValidator()
	for _, tc := range []struct {
		val     types.String
		wantErr bool
	}{
		{types.StringNull(), false},
		{types.StringUnknown(), false},
		{types.StringValue("550e8400-e29b-41d4-a716-446655440000"), false},
		{types.StringValue("550E8400-E29B-41D4-A716-446655440000"), true},
		{types.StringValue("not-a-uuid"), true},
	} {
		resp := &validator.StringResponse{}
		v.ValidateString(ctx, validator.StringRequest{Path: path.Root("id"), ConfigValue: tc.val}, resp)
		if resp.Diagnostics.HasError() != tc.wantErr {
			t.Fatalf("val=%v: got HasError=%v, want %v (%v)", tc.val, resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
		}
	}
}

func TestCanonicalRFC3339Validator(t *testing.T) {
	ctx := context.Background()
	v := CanonicalRFC3339Validator()
	for _, tc := range []struct {
		val     types.String
		wantErr bool
	}{
		{types.StringNull(), false},
		{types.StringUnknown(), false},
		{types.StringValue("2025-01-02T03:04:05Z"), false},
		{types.StringValue("2025-01-02T03:04:05.123Z"), false},
		{types.StringValue("2025-01-02T03:04:05.000Z"), true},
		{types.StringValue("2025-01-02T03:04:05+02:00"), true},
		{types.StringValue("not-a-time"), true},
	} {
		resp := &validator.StringResponse{}
		v.ValidateString(ctx, validator.StringRequest{Path: path.Root("ts"), ConfigValue: tc.val}, resp)
		if resp.Diagnostics.HasError() != tc.wantErr {
			t.Fatalf("val=%v: got HasError=%v, want %v (%v)", tc.val, resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
		}
	}
}

func TestFloat32RoundTripValidator(t *testing.T) {
	ctx := context.Background()
	v := Float32RoundTripValidator()
	for _, tc := range []struct {
		val     types.Float64
		wantErr bool
	}{
		{types.Float64Null(), false},
		{types.Float64Unknown(), false},
		{types.Float64Value(0.0), false},
		{types.Float64Value(0.1), false},
		{types.Float64Value(1.5), false},
		{types.Float64Value(0.123456789), true},
		{types.Float64Value(1e300), true},
	} {
		resp := &validator.Float64Response{}
		v.ValidateFloat64(ctx, validator.Float64Request{Path: path.Root("ratio"), ConfigValue: tc.val}, resp)
		if resp.Diagnostics.HasError() != tc.wantErr {
			t.Fatalf("val=%v: got HasError=%v, want %v (%v)", tc.val, resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
		}
	}
}

func TestInt32RangeValidator(t *testing.T) {
	ctx := context.Background()
	v := Int32RangeValidator()
	for _, tc := range []struct {
		val     types.Int64
		wantErr bool
	}{
		{types.Int64Null(), false},
		{types.Int64Unknown(), false},
		{types.Int64Value(0), false},
		{types.Int64Value(math.MinInt32), false},
		{types.Int64Value(math.MaxInt32), false},
		{types.Int64Value(math.MaxInt32 + 1), true},
		{types.Int64Value(math.MinInt32 - 1), true},
	} {
		resp := &validator.Int64Response{}
		v.ValidateInt64(ctx, validator.Int64Request{Path: path.Root("id"), ConfigValue: tc.val}, resp)
		if resp.Diagnostics.HasError() != tc.wantErr {
			t.Fatalf("val=%v: got HasError=%v, want %v (%v)", tc.val, resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
		}
	}
}
