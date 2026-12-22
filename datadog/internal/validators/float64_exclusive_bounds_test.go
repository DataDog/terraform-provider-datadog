package validators

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFloat64GreaterThan(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		bound     float64
		val       types.Float64
		expectErr bool
	}{
		{"null is skipped", 0, types.Float64Null(), false},
		{"unknown is skipped", 0, types.Float64Unknown(), false},
		{"strictly greater passes", 0, types.Float64Value(0.0001), false},
		{"equal fails", 0, types.Float64Value(0), true},
		{"less fails", 0, types.Float64Value(-1.5), true},
		{"negative bound strictly greater passes", -5.5, types.Float64Value(-5.4), false},
		{"negative bound equal fails", -5.5, types.Float64Value(-5.5), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := Float64GreaterThan(tc.bound)
			req := validator.Float64Request{
				Path:        path.Root("test"),
				ConfigValue: tc.val,
			}
			resp := &validator.Float64Response{}
			v.ValidateFloat64(context.Background(), req, resp)
			if tc.expectErr && !resp.Diagnostics.HasError() {
				t.Fatalf("expected error for value %v with bound > %v, got none", tc.val, tc.bound)
			}
			if !tc.expectErr && resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error for value %v with bound > %v: %v", tc.val, tc.bound, resp.Diagnostics)
			}
		})
	}
}

func TestFloat64LessThan(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		bound     float64
		val       types.Float64
		expectErr bool
	}{
		{"null is skipped", 100, types.Float64Null(), false},
		{"unknown is skipped", 100, types.Float64Unknown(), false},
		{"strictly less passes", 100, types.Float64Value(99.9999), false},
		{"equal fails", 100, types.Float64Value(100), true},
		{"greater fails", 100, types.Float64Value(100.5), true},
		{"negative bound strictly less passes", -1.5, types.Float64Value(-1.6), false},
		{"negative bound equal fails", -1.5, types.Float64Value(-1.5), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := Float64LessThan(tc.bound)
			req := validator.Float64Request{
				Path:        path.Root("test"),
				ConfigValue: tc.val,
			}
			resp := &validator.Float64Response{}
			v.ValidateFloat64(context.Background(), req, resp)
			if tc.expectErr && !resp.Diagnostics.HasError() {
				t.Fatalf("expected error for value %v with bound < %v, got none", tc.val, tc.bound)
			}
			if !tc.expectErr && resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error for value %v with bound < %v: %v", tc.val, tc.bound, resp.Diagnostics)
			}
		})
	}
}
