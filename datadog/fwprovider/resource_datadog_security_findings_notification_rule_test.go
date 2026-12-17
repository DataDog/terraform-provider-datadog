package fwprovider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFindingsNotificationRuleWindowValidator(t *testing.T) {
	for name, tt := range map[string]struct {
		value   types.Int64
		invalid bool
	}{
		"zero":           {value: types.Int64Value(0)},
		"thirty minutes": {value: types.Int64Value(1800000)},
		"fourteen days":  {value: types.Int64Value(1209600000)},
		"one":            {value: types.Int64Value(1), invalid: true},
		"below range":    {value: types.Int64Value(1799999), invalid: true},
		"above range":    {value: types.Int64Value(1209600001), invalid: true},
		"null":           {value: types.Int64Null()},
		"unknown":        {value: types.Int64Unknown()},
	} {
		t.Run(name, func(t *testing.T) {
			resp := &validator.Int64Response{}
			findingsNotificationRuleWindowValidator{}.ValidateInt64(context.Background(), validator.Int64Request{
				Path:        path.Root("window"),
				ConfigValue: tt.value,
			}, resp)
			if resp.Diagnostics.HasError() != tt.invalid {
				t.Errorf("error = %v, want invalid = %t", resp.Diagnostics, tt.invalid)
			}
		})
	}
}

func TestFindingsNotificationRuleRoutingValidator(t *testing.T) {
	manual := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("manual"),
			"targets":  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("@slack-test")}),
			"fallback": types.StringNull(),
		},
	)
	manualWithoutTargets := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("manual"),
			"targets":  types.SetNull(types.StringType),
			"fallback": types.StringNull(),
		},
	)
	dynamic := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("dynamic"),
			"targets":  types.SetNull(types.StringType),
			"fallback": types.StringValue("@slack-fallback"),
		},
	)
	dynamicWithTargets := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("dynamic"),
			"targets":  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("@slack-test")}),
			"fallback": types.StringValue("@slack-fallback"),
		},
	)
	manualUnknownTargets := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("manual"),
			"targets":  types.SetUnknown(types.StringType),
			"fallback": types.StringNull(),
		},
	)
	manualUnknownFallback := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("manual"),
			"targets":  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("@slack-test")}),
			"fallback": types.StringUnknown(),
		},
	)
	dynamicUnknownTargets := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("dynamic"),
			"targets":  types.SetUnknown(types.StringType),
			"fallback": types.StringValue("@slack-fallback"),
		},
	)

	for name, tt := range map[string]struct {
		value   types.Object
		invalid bool
	}{
		"manual":                  {value: manual},
		"manual without targets":  {value: manualWithoutTargets, invalid: true},
		"manual unknown targets":  {value: manualUnknownTargets},
		"manual unknown fallback": {value: manualUnknownFallback},
		"dynamic":                 {value: dynamic},
		"dynamic with targets":    {value: dynamicWithTargets, invalid: true},
		"dynamic unknown targets": {value: dynamicUnknownTargets},
		"null":                    {value: types.ObjectNull(map[string]attr.Type{"mode": types.StringType})},
	} {
		t.Run(name, func(t *testing.T) {
			resp := &validator.ObjectResponse{}
			findingsNotificationRuleRoutingValidator{}.ValidateObject(context.Background(), validator.ObjectRequest{
				Path:        path.Root("routing"),
				ConfigValue: tt.value,
			}, resp)
			if resp.Diagnostics.HasError() != tt.invalid {
				t.Errorf("error = %v, want invalid = %t", resp.Diagnostics, tt.invalid)
			}
		})
	}
}
