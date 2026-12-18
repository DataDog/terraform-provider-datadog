package fwprovider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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
	manualWithFallback := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("manual"),
			"targets":  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("@slack-test")}),
			"fallback": types.StringValue("@slack-fallback"),
		},
	)
	dynamicWithoutFallback := types.ObjectValueMust(
		map[string]attr.Type{
			"mode":     types.StringType,
			"targets":  types.SetType{ElemType: types.StringType},
			"fallback": types.StringType,
		},
		map[string]attr.Value{
			"mode":     types.StringValue("dynamic"),
			"targets":  types.SetNull(types.StringType),
			"fallback": types.StringNull(),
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
		"manual":                   {value: manual},
		"manual without targets":   {value: manualWithoutTargets, invalid: true},
		"manual with fallback":     {value: manualWithFallback, invalid: true},
		"manual unknown targets":   {value: manualUnknownTargets},
		"manual unknown fallback":  {value: manualUnknownFallback},
		"dynamic":                  {value: dynamic},
		"dynamic with targets":     {value: dynamicWithTargets, invalid: true},
		"dynamic without fallback": {value: dynamicWithoutFallback, invalid: true},
		"dynamic unknown targets":  {value: dynamicUnknownTargets},
		"null":                     {value: types.ObjectNull(map[string]attr.Type{"mode": types.StringType})},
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

func TestFindingsNotificationRuleValidateConfig(t *testing.T) {
	ctx := context.Background()
	r := &securityFindingsNotificationRuleResource{}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	routingType := objType.AttributeTypes["routing"].(tftypes.Object)
	aggregationType := objType.AttributeTypes["aggregation"].(tftypes.Object)
	ruleType := objType.AttributeTypes["rule"].(tftypes.Object)

	root := func(routing, aggregation, rule tftypes.Value) tftypes.Value {
		m := map[string]tftypes.Value{}
		for k, ty := range objType.AttributeTypes {
			m[k] = tftypes.NewValue(ty, nil)
		}
		m["name"] = tftypes.NewValue(tftypes.String, "test rule")
		m["routing"] = routing
		m["aggregation"] = aggregation
		m["rule"] = rule
		return tftypes.NewValue(objType, m)
	}

	routing := func(mode string) tftypes.Value {
		m := map[string]tftypes.Value{}
		for k, ty := range routingType.AttributeTypes {
			m[k] = tftypes.NewValue(ty, nil)
		}
		m["mode"] = tftypes.NewValue(tftypes.String, mode)
		return tftypes.NewValue(routingType, m)
	}

	aggregation := func(window int64) tftypes.Value {
		m := map[string]tftypes.Value{}
		for k, ty := range aggregationType.AttributeTypes {
			m[k] = tftypes.NewValue(ty, nil)
		}
		m["window"] = tftypes.NewValue(tftypes.Number, window)
		return tftypes.NewValue(aggregationType, m)
	}

	rule := func() tftypes.Value {
		m := map[string]tftypes.Value{}
		for k, ty := range ruleType.AttributeTypes {
			m[k] = tftypes.NewValue(ty, nil)
		}
		m["finding_types"] = tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{
			tftypes.NewValue(tftypes.String, "misconfiguration"),
		})
		m["query"] = tftypes.NewValue(tftypes.String, "env:prod")
		return tftypes.NewValue(ruleType, m)
	}

	tests := []struct {
		name    string
		routing tftypes.Value
		window  *int64
		invalid bool
	}{
		{name: "unknown routing", routing: tftypes.NewValue(routingType, tftypes.UnknownValue), window: nil},
		{name: "unknown aggregation", routing: routing("dynamic"), window: nil, invalid: false},
		{name: "dynamic with window", routing: routing("dynamic"), window: int64Ptr(3600000), invalid: true},
		{name: "dynamic with zero window", routing: routing("dynamic"), window: int64Ptr(0)},
		{name: "manual with window", routing: routing("manual"), window: int64Ptr(3600000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var agg tftypes.Value
			if tt.window == nil {
				agg = tftypes.NewValue(aggregationType, tftypes.UnknownValue)
			} else {
				agg = aggregation(*tt.window)
			}
			resp := &resource.ValidateConfigResponse{}
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: root(tt.routing, agg, rule())},
			}, resp)
			if resp.Diagnostics.HasError() != tt.invalid {
				t.Errorf("error = %v, want invalid = %t", resp.Diagnostics, tt.invalid)
			}
		})
	}
}

func int64Ptr(i int64) *int64 { return &i }
