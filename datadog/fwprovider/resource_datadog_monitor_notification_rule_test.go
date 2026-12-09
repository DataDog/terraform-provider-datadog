package fwprovider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// newMonitorNotificationRuleTestModel returns a minimal valid model with the given bundle_config.
func newMonitorNotificationRuleTestModel(bundleConfig *MonitorNotificationRuleBundleConfig) MonitorNotificationRuleModel {
	return MonitorNotificationRuleModel{
		ID:         types.StringNull(),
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

// validateMonitorNotificationRuleConfig runs the resource's config validators against a
// config built from the given model.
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
	var diags diag.Diagnostics
	for _, v := range r.ConfigValidators(ctx) {
		resp := &resource.ValidateConfigResponse{}
		v.ValidateResource(ctx, req, resp)
		diags.Append(resp.Diagnostics...)
	}
	return diags
}

func TestMonitorNotificationRuleBundleConfigValidator(t *testing.T) {
	cases := []struct {
		name         string
		bundleConfig *MonitorNotificationRuleBundleConfig
		wantError    bool
	}{
		{
			name:         "block omitted",
			bundleConfig: nil,
		},
		{
			name:         "duration with enabled unset",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Value(3600), Enabled: types.BoolNull()},
			wantError:    true,
		},
		{
			name:         "enabled false only",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolValue(false)},
		},
		{
			name:         "enabled true only",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolValue(true)},
		},
		{
			name:         "duration with enabled true",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Value(3600), Enabled: types.BoolValue(true)},
		},
		{
			name:         "duration with enabled false",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Value(3600), Enabled: types.BoolValue(false)},
			wantError:    true,
		},
		{
			name:         "unknown enabled is not validated",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Value(3600), Enabled: types.BoolUnknown()},
		},
		{
			name:         "unknown duration is not validated",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Unknown(), Enabled: types.BoolValue(false)},
		},
		{
			name:         "empty block",
			bundleConfig: &MonitorNotificationRuleBundleConfig{Duration: types.Int32Null(), Enabled: types.BoolNull()},
			wantError:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := validateMonitorNotificationRuleConfig(t, newMonitorNotificationRuleTestModel(tc.bundleConfig))
			if tc.wantError {
				if !diags.HasError() {
					t.Fatalf("expected a validation error")
				}
				found := false
				for _, d := range diags.Errors() {
					if strings.Contains(d.Detail(), "bundle_config") {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected an error about bundle_config, got %v", diags)
				}
				return
			}
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
		})
	}
}
