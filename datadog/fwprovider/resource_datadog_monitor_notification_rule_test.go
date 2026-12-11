package fwprovider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// validateMonitorNotificationRuleConfig runs every config validator of the resource
// against a config built from the given model.
func validateMonitorNotificationRuleConfig(t *testing.T, model MonitorNotificationRuleModel) diag.Diagnostics {
	t.Helper()
	ctx := context.Background()
	r := &MonitorNotificationRuleResource{}

	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)

	// tfsdk.State is used only to encode the model into a raw config value.
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Fatalf("failed to build config: %v", diags)
	}

	req := resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: state.Raw}}
	diags := diag.Diagnostics{}
	for _, v := range r.ConfigValidators(ctx) {
		resp := &resource.ValidateConfigResponse{}
		v.ValidateResource(ctx, req, resp)
		diags.Append(resp.Diagnostics...)
	}
	return diags
}

func TestMonitorNotificationRuleBundleConfigValidator(t *testing.T) {
	newModel := func(bundleConfig *MonitorNotificationRuleBundleConfig) MonitorNotificationRuleModel {
		return MonitorNotificationRuleModel{
			Name:       types.StringValue("rule"),
			Recipients: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("slack-foo")}),
			MonitorNotificationRuleFilter: &MonitorNotificationRuleFilter{
				Scope: types.StringNull(),
				Tags:  types.SetValueMust(types.StringType, []attr.Value{types.StringValue("env:prod")}),
			},
			MonitorNotificationRuleBundleConfig: bundleConfig,
			RuleOptions:                         types.ObjectNull(monitorNotificationRuleOptionsAttrTypes),
		}
	}

	cases := []struct {
		name         string
		bundleConfig *MonitorNotificationRuleBundleConfig
		wantError    bool
	}{
		{name: "no bundle_config"},
		{
			name:         "duration only",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Value(3600), Enabled: types.BoolNull()},
		},
		{
			name:         "enabled only",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolValue(true)},
		},
		{
			name:         "enabled false only",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolValue(false)},
		},
		{
			name:         "duration and enabled",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Value(3600), Enabled: types.BoolValue(true)},
		},
		{
			name:         "empty bundle_config",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolNull()},
			wantError:    true,
		},
		{
			name:         "unknown enabled is not validated",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolUnknown()},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := validateMonitorNotificationRuleConfig(t, newModel(tc.bundleConfig))
			if tc.wantError != diags.HasError() {
				t.Fatalf("expected error=%v, got %v", tc.wantError, diags)
			}
		})
	}
}
