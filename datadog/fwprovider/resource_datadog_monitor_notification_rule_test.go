package fwprovider

import (
	"context"
	"reflect"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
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

func TestMonitorNotificationRuleRecipientsValidator(t *testing.T) {
	stringSet := func(values ...string) types.Set {
		elems := make([]attr.Value, 0, len(values))
		for _, v := range values {
			elems = append(elems, types.StringValue(v))
		}
		return types.SetValueMust(types.StringType, elems)
	}
	dynamicRecipients := &MonitorNotificationRuleDynamicRecipients{
		Type:               types.StringValue("team"),
		FallbackRecipients: stringSet("slack-foo"),
		ChannelTypes:       types.SetNull(types.StringType),
	}
	conditionalRecipients := &MonitorNotificationRuleConditionalRecipients{
		MonitorNotificationRuleConditionalRecipientsConditions: []MonitorNotificationRuleConditionalRecipientsCondition{
			{Scope: types.StringValue("priority:p1"), Recipients: stringSet("slack-foo")},
		},
		FallbackRecipients: types.SetNull(types.StringType),
	}

	cases := []struct {
		name                  string
		recipients            types.Set
		conditionalRecipients *MonitorNotificationRuleConditionalRecipients
		dynamicRecipients     *MonitorNotificationRuleDynamicRecipients
		wantError             bool
	}{
		{name: "recipients only", recipients: stringSet("slack-foo")},
		{name: "conditional_recipients only", recipients: types.SetNull(types.StringType), conditionalRecipients: conditionalRecipients},
		{name: "dynamic_recipients only", recipients: types.SetNull(types.StringType), dynamicRecipients: dynamicRecipients},
		{name: "none", recipients: types.SetNull(types.StringType), wantError: true},
		{name: "recipients and dynamic_recipients", recipients: stringSet("slack-foo"), dynamicRecipients: dynamicRecipients, wantError: true},
		{
			name:                  "conditional_recipients and dynamic_recipients",
			recipients:            types.SetNull(types.StringType),
			conditionalRecipients: conditionalRecipients,
			dynamicRecipients:     dynamicRecipients,
			wantError:             true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := MonitorNotificationRuleModel{
				Name:       types.StringValue("rule"),
				Recipients: tc.recipients,
				MonitorNotificationRuleFilter: &MonitorNotificationRuleFilter{
					Scope: types.StringNull(),
					Tags:  stringSet("env:prod"),
				},
				MonitorNotificationRuleConditionalRecipients: tc.conditionalRecipients,
				DynamicRecipients: tc.dynamicRecipients,
				RuleOptions:       types.ObjectNull(monitorNotificationRuleOptionsAttrTypes),
			}
			diags := validateMonitorNotificationRuleConfig(t, model)
			if tc.wantError != diags.HasError() {
				t.Fatalf("expected error=%v, got %v", tc.wantError, diags)
			}
		})
	}
}

func TestMonitorNotificationRuleBuildDynamicRecipientsRequest(t *testing.T) {
	ctx := context.Background()
	r := &MonitorNotificationRuleResource{}
	fallback := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("slack-foo")})

	if got := r.buildDynamicRecipientsRequest(ctx, nil); got != nil {
		t.Fatalf("expected nil request for null dynamic_recipients, got %+v", got)
	}

	cases := []struct {
		name             string
		channelTypes     types.Set
		wantChannelTypes []datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType
	}{
		{name: "null channel_types is not sent", channelTypes: types.SetNull(types.StringType)},
		// A channel_types value that comes from an unknown expression.
		{name: "unknown channel_types is not sent", channelTypes: types.SetUnknown(types.StringType)},
		{
			name: "channel_types are sent sorted",
			channelTypes: types.SetValueMust(types.StringType, []attr.Value{
				types.StringValue("slack"), types.StringValue("email"),
			}),
			wantChannelTypes: []datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType{
				datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSCHANNELTYPE_EMAIL,
				datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSCHANNELTYPE_SLACK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := r.buildDynamicRecipientsRequest(ctx, &MonitorNotificationRuleDynamicRecipients{
				Type:               types.StringValue("service"),
				FallbackRecipients: fallback,
				ChannelTypes:       tc.channelTypes,
			})
			if got.GetType() != datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSTYPE_SERVICE {
				t.Fatalf("unexpected type %q", got.GetType())
			}
			if !reflect.DeepEqual(got.GetFallbackRecipients(), []string{"slack-foo"}) {
				t.Fatalf("unexpected fallback_recipients %v", got.GetFallbackRecipients())
			}
			if tc.wantChannelTypes == nil {
				if got.HasChannelTypes() {
					t.Fatalf("expected channel_types unset, got %v", got.GetChannelTypes())
				}
				return
			}
			if !reflect.DeepEqual(got.GetChannelTypes(), tc.wantChannelTypes) {
				t.Fatalf("expected channel_types %v, got %v", tc.wantChannelTypes, got.GetChannelTypes())
			}
		})
	}
}

func TestMonitorNotificationRuleUpdateDynamicRecipientsState(t *testing.T) {
	ctx := context.Background()
	r := &MonitorNotificationRuleResource{}

	t.Run("absent clears state", func(t *testing.T) {
		state := &MonitorNotificationRuleModel{DynamicRecipients: &MonitorNotificationRuleDynamicRecipients{}}
		r.updateDynamicRecipientsState(ctx, state, datadogV2.MonitorNotificationRuleResponseAttributes{})
		if state.DynamicRecipients != nil {
			t.Fatalf("expected nil dynamic_recipients, got %+v", state.DynamicRecipients)
		}
	})

	t.Run("present is read back", func(t *testing.T) {
		attributes := datadogV2.MonitorNotificationRuleResponseAttributes{}
		dynamicRecipients := datadogV2.NewMonitorNotificationRuleDynamicRecipients(
			[]string{"slack-foo"}, datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSTYPE_TEAM)
		dynamicRecipients.SetChannelTypes([]datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType{
			datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSCHANNELTYPE_MICROSOFT_TEAMS,
		})
		attributes.SetDynamicRecipients(*dynamicRecipients)

		state := &MonitorNotificationRuleModel{}
		r.updateDynamicRecipientsState(ctx, state, attributes)

		want := &MonitorNotificationRuleDynamicRecipients{
			Type:               types.StringValue("team"),
			FallbackRecipients: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("slack-foo")}),
			ChannelTypes:       types.SetValueMust(types.StringType, []attr.Value{types.StringValue("microsoft-teams")}),
		}
		if !reflect.DeepEqual(state.DynamicRecipients, want) {
			t.Fatalf("expected %+v, got %+v", want, state.DynamicRecipients)
		}
	})

	allChannelTypes := func() *datadogV2.MonitorNotificationRuleDynamicRecipients {
		dynamicRecipients := datadogV2.NewMonitorNotificationRuleDynamicRecipients(
			[]string{"slack-foo"}, datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSTYPE_TEAM)
		var channelType datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType
		dynamicRecipients.SetChannelTypes(channelType.GetAllowedValues())
		return dynamicRecipients
	}

	t.Run("every channel type stays null when channel_types is not configured", func(t *testing.T) {
		attributes := datadogV2.MonitorNotificationRuleResponseAttributes{}
		attributes.SetDynamicRecipients(*allChannelTypes())

		state := &MonitorNotificationRuleModel{DynamicRecipients: &MonitorNotificationRuleDynamicRecipients{
			ChannelTypes: types.SetNull(types.StringType),
		}}
		r.updateDynamicRecipientsState(ctx, state, attributes)
		if !state.DynamicRecipients.ChannelTypes.IsNull() {
			t.Fatalf("expected null channel_types, got %v", state.DynamicRecipients.ChannelTypes)
		}
	})

	t.Run("every channel type is read back when channel_types is configured", func(t *testing.T) {
		attributes := datadogV2.MonitorNotificationRuleResponseAttributes{}
		attributes.SetDynamicRecipients(*allChannelTypes())

		state := &MonitorNotificationRuleModel{DynamicRecipients: &MonitorNotificationRuleDynamicRecipients{
			ChannelTypes: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("slack")}),
		}}
		r.updateDynamicRecipientsState(ctx, state, attributes)
		var channelType datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType
		if got, want := len(state.DynamicRecipients.ChannelTypes.Elements()), len(channelType.GetAllowedValues()); got != want {
			t.Fatalf("expected %d channel_types, got %v", want, state.DynamicRecipients.ChannelTypes)
		}
	})

	t.Run("absent channel_types is a known null", func(t *testing.T) {
		attributes := datadogV2.MonitorNotificationRuleResponseAttributes{}
		attributes.SetDynamicRecipients(*datadogV2.NewMonitorNotificationRuleDynamicRecipients(
			[]string{"slack-foo"}, datadogV2.MONITORNOTIFICATIONRULEDYNAMICRECIPIENTSTYPE_TEAM))

		state := &MonitorNotificationRuleModel{}
		r.updateDynamicRecipientsState(ctx, state, attributes)
		if !state.DynamicRecipients.ChannelTypes.IsNull() {
			t.Fatalf("expected null channel_types, got %v", state.DynamicRecipients.ChannelTypes)
		}
	})
}
