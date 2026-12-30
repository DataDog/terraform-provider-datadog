package datadog

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV1"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSyntheticsConfigVariableSecureDiff(t *testing.T) {
	resource := &schema.Resource{Schema: map[string]*schema.Schema{"config_variable": syntheticsConfigVariable()}}
	for _, variableType := range []string{"global", "text"} {
		for _, old := range []bool{false, true} {
			for _, configured := range []interface{}{true, false, nil} {
				variable := map[string]interface{}{"name": "TEST_VAR", "type": variableType, "secure": old}
				config := map[string]interface{}{"config_variable": []interface{}{
					map[string]interface{}{"name": "OTHER_VAR", "type": "text"}, variable,
				}}
				data := schema.TestResourceDataRaw(t, resource.Schema, config)
				data.SetId("synthetics-test")
				state := data.State()
				if configured == nil {
					delete(variable, "secure")
				} else {
					variable["secure"] = configured
				}
				diff, err := resource.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), nil)
				require.NoError(t, err)
				wantEmpty := variableType == "global" || old == (configured == true)
				assert.Equal(t, wantEmpty, diff.Empty(), "type=%s old=%v configured=%v", variableType, old, configured)
			}
		}
	}
}

// TestConvertStepParamsValueForConfig_EmptyVariableOrPattern reproduces the
// panic reported by a customer: when an Optional/MaxItems(1) list-typed step
// param such as "variable" or "pattern" is left unset in the config,
// Terraform passes it through as an empty []interface{} rather than "". The
// function used to blindly index [0] into it, causing an
// "index out of range [0] with length 0" panic.
func TestConvertStepParamsValueForConfig_EmptyVariableOrPattern(t *testing.T) {
	for _, key := range []string{"variable", "pattern"} {
		t.Run(key, func(t *testing.T) {
			assert.NotPanics(t, func() {
				result, diags := convertStepParamsValueForConfig(nil, key, []interface{}{})
				assert.Nil(t, result)
				assert.Empty(t, diags)
			})
		})
	}
}

func TestConvertStepParamsValueForConfig_NonEmptyVariableOrPattern(t *testing.T) {
	value := []interface{}{map[string]interface{}{"name": "foo"}}
	result, diags := convertStepParamsValueForConfig(nil, "variable", value)
	assert.Equal(t, value[0], result)
	assert.Empty(t, diags)
}

func TestBuildDatadogParamsElementForMobileStep_Locators(t *testing.T) {
	multiLocator := map[string]interface{}{
		"ab": `/*[local-name()="XCUIElementTypeStaticText"][1]`,
		"co": `[{"tagName":"XCUIElementTypeStaticText","text":"tap","textType":"directText"}]`,
		"ro": `//*[@name="Tap"]`,
	}
	userLocator := []interface{}{map[string]interface{}{
		"fail_test_on_cannot_locate": true,
		"values": []interface{}{map[string]interface{}{
			"type": "id", "value": "some_id",
		}},
	}}

	for _, tc := range []struct {
		name            string
		multiLocator    map[string]interface{}
		withUserLocator bool
	}{
		{name: "multi locator only", multiLocator: multiLocator},
		{name: "both locators", multiLocator: multiLocator, withUserLocator: true},
		{name: "empty multi locator", multiLocator: map[string]interface{}{}, withUserLocator: true},
		{name: "user locator only", withUserLocator: true},
		{name: "neither locator"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			element := map[string]interface{}{"context": "NATIVE_APP", "context_type": "native"}
			if tc.multiLocator != nil {
				element["multi_locator"] = tc.multiLocator
			}
			if tc.withUserLocator {
				element["user_locator"] = userLocator
			}
			paramsSchema := syntheticsMobileStepParams()
			data := schema.TestResourceDataRaw(t, map[string]*schema.Schema{"params": &paramsSchema}, map[string]interface{}{
				"params": []interface{}{map[string]interface{}{"element": []interface{}{element}}},
			})
			params := data.Get("params").([]interface{})[0].(map[string]interface{})
			var built datadogV1.SyntheticsMobileStepParams
			require.NotPanics(t, func() {
				var err error
				built, err = buildDatadogParamsForMobileStep(datadogV1.SYNTHETICSMOBILESTEPTYPE_TAP, params)
				require.NoError(t, err)
			})
			builtElement := built.GetElement()
			assert.Equal(t, len(tc.multiLocator) > 0, builtElement.HasMultiLocator())
			assert.Equal(t, tc.withUserLocator, builtElement.HasUserLocator())
			if len(tc.multiLocator) > 0 {
				assert.Equal(t, tc.multiLocator, builtElement.GetMultiLocator())
			}
			if tc.withUserLocator {
				locator := builtElement.GetUserLocator()
				assert.True(t, locator.GetFailTestOnCannotLocate())
				require.Len(t, locator.GetValues(), 1)
				assert.Equal(t, "some_id", locator.Values[0].GetValue())
				assert.Equal(t, "id", string(locator.Values[0].GetType()))
			}

			// Exercise the SDK wire representation and the API-to-Terraform mapping.
			step := datadogV1.NewSyntheticsMobileStep("Tap", built, datadogV1.SYNTHETICSMOBILESTEPTYPE_TAP)
			encoded, err := json.Marshal(step)
			require.NoError(t, err)
			var decoded datadogV1.SyntheticsMobileStep
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			flattened := buildTerraformMobileTestSteps([]datadogV1.SyntheticsMobileStep{decoded})
			require.NoError(t, data.Set("params", flattened[0]["params"]))
			assert.Equal(t, params, data.Get("params").([]interface{})[0])
		})
	}
}

func TestBuildDatadogMobileTestOptions_MonitorOptions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		monitor     map[string]interface{}
		interval    int64
		occurrences int64
	}{
		{name: "no monitor options"},
		{name: "notification preset only", monitor: map[string]interface{}{"notification_preset_name": "hide_handles"}},
		{name: "explicitly disabled", monitor: map[string]interface{}{"notification_preset_name": "hide_handles", "renotify_interval": 0, "renotify_occurrences": 0}},
		{name: "escalation message only", monitor: map[string]interface{}{"escalation_message": "Still failing"}},
		{name: "renotification enabled", monitor: map[string]interface{}{"renotify_interval": 30, "renotify_occurrences": 3}, interval: 30, occurrences: 3},
		{name: "interval only", monitor: map[string]interface{}{"renotify_interval": 30}, interval: 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rawOptions := map[string]interface{}{"tick_every": 43200}
			if tc.monitor != nil {
				rawOptions["monitor_options"] = []interface{}{tc.monitor}
			}
			data := schema.TestResourceDataRaw(t, map[string]*schema.Schema{
				"mobile_options_list": syntheticsMobileTestOptionsList(),
			}, map[string]interface{}{"mobile_options_list": []interface{}{rawOptions}})
			original := data.Get("mobile_options_list.0.monitor_options")
			built := buildDatadogMobileTestOptions(data)
			require.Equal(t, tc.monitor != nil, built.HasMonitorOptions())
			if tc.monitor == nil {
				return
			}

			monitor := built.GetMonitorOptions()
			encoded, err := json.Marshal(monitor)
			require.NoError(t, err)
			var wire map[string]interface{}
			require.NoError(t, json.Unmarshal(encoded, &wire))
			assert.Equal(t, float64(tc.interval), wire["renotify_interval"])
			if tc.interval == 0 {
				assert.NotContains(t, wire, "renotify_occurrences")
			} else {
				assert.Equal(t, float64(tc.occurrences), wire["renotify_occurrences"])
			}
			for _, key := range []string{"notification_preset_name", "escalation_message"} {
				if value, ok := tc.monitor[key]; ok {
					assert.Equal(t, value, wire[key])
				}
			}

			var decoded datadogV1.SyntheticsTestOptionsMonitorOptions
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			built.SetMonitorOptions(decoded)
			require.NoError(t, data.Set("mobile_options_list", buildTerraformMobileTestOptions(*built)))
			assert.Equal(t, original, data.Get("mobile_options_list.0.monitor_options"))
		})
	}
}

func TestBuildDatadogParamsForMobileStep_TypeTextDelay(t *testing.T) {
	for _, tc := range []struct {
		name      string
		delay     interface{}
		withEnter bool
	}{
		{name: "omitted"},
		{name: "zero", delay: 0},
		{name: "configured", delay: 125, withEnter: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rawParams := map[string]interface{}{
				"value":      "hello",
				"with_enter": tc.withEnter,
				"element": []interface{}{map[string]interface{}{
					"context": "NATIVE_APP", "context_type": "native", "text_content": "Input",
				}},
			}
			if tc.delay != nil {
				rawParams["delay"] = tc.delay
			}
			paramsSchema := syntheticsMobileStepParams()
			data := schema.TestResourceDataRaw(t, map[string]*schema.Schema{"params": &paramsSchema}, map[string]interface{}{
				"params": []interface{}{rawParams},
			})
			params := data.Get("params").([]interface{})[0].(map[string]interface{})
			delay := params["delay"].(int)
			var built datadogV1.SyntheticsMobileStepParams
			require.NotPanics(t, func() {
				var err error
				built, err = buildDatadogParamsForMobileStep(datadogV1.SYNTHETICSMOBILESTEPTYPE_TYPETEXT, params)
				require.NoError(t, err)
			})
			assert.Equal(t, delay != 0, built.HasDelay())
			assert.Equal(t, int64(delay), built.GetDelay())

			encoded, err := json.Marshal(built)
			require.NoError(t, err)
			var wire map[string]interface{}
			require.NoError(t, json.Unmarshal(encoded, &wire))
			assert.Equal(t, "hello", wire["value"])
			assert.Equal(t, tc.withEnter, wire["withEnter"])
			if delay == 0 {
				assert.NotContains(t, wire, "delay")
			} else {
				assert.Equal(t, float64(delay), wire["delay"])
			}

			var decoded datadogV1.SyntheticsMobileStepParams
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			step := datadogV1.NewSyntheticsMobileStep("Type text", decoded, datadogV1.SYNTHETICSMOBILESTEPTYPE_TYPETEXT)
			flattened := buildTerraformMobileTestSteps([]datadogV1.SyntheticsMobileStep{*step})
			require.NoError(t, data.Set("params", flattened[0]["params"]))
			assert.Equal(t, params, data.Get("params").([]interface{})[0])
		})
	}
}

func TestSyntheticsMobileSecureVariables(t *testing.T) {
	variable := func(name, pattern, example string) map[string]interface{} {
		return map[string]interface{}{"name": name, "type": "text", "secure": true, "pattern": pattern, "example": example}
	}
	for _, tc := range []struct {
		name     string
		prior    []interface{}
		response string
		want     []map[string]string
	}{
		{
			name:     "masked values survive repeated refreshes",
			prior:    []interface{}{variable("TOKEN", "synthetic-secret", "synthetic-example")},
			response: `[{"name":"TOKEN","type":"text","secure":true}]`,
			want:     []map[string]string{{"pattern": "synthetic-secret", "example": "synthetic-example"}},
		},
		{
			name:     "reordered variables retain their own values",
			prior:    []interface{}{variable("FIRST", "first-secret", "first-example"), variable("SECOND", "second-secret", "second-example")},
			response: `[{"name":"SECOND","type":"text","secure":true},{"name":"FIRST","type":"text","secure":true}]`,
			want:     []map[string]string{{"pattern": "second-secret", "example": "second-example"}, {"pattern": "first-secret", "example": "first-example"}},
		},
		{
			name:     "updated planned values survive masked response",
			prior:    []interface{}{variable("TOKEN", "updated-secret", "updated-example")},
			response: `[{"name":"TOKEN","type":"text","secure":true}]`,
			want:     []map[string]string{{"pattern": "updated-secret", "example": "updated-example"}},
		},
		{
			name:     "explicit API values override local values including empty strings",
			prior:    []interface{}{variable("TOKEN", "old-secret", "old-example")},
			response: `[{"name":"TOKEN","type":"text","secure":true,"pattern":"remote-value","example":""}]`,
			want:     []map[string]string{{"pattern": "remote-value", "example": ""}},
		},
		{
			name:     "import cannot recover unknown secrets",
			response: `[{"name":"TOKEN","type":"text","secure":true}]`,
			want:     []map[string]string{{"pattern": "", "example": ""}},
		},
		{
			name:     "renamed variable does not inherit another secret",
			prior:    []interface{}{variable("TOKEN", "old-secret", "old-example")},
			response: `[{"name":"OTHER","type":"text","secure":true}]`,
			want:     []map[string]string{{"pattern": "", "example": ""}},
		},
		{
			name:     "unsecured variable does not retain omitted values",
			prior:    []interface{}{variable("TOKEN", "old-secret", "old-example")},
			response: `[{"name":"TOKEN","type":"text","secure":false}]`,
			want:     []map[string]string{{"pattern": "", "example": ""}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := schema.TestResourceDataRaw(t, resourceDatadogSyntheticsTest().SchemaMap(), map[string]interface{}{
				"name": "Secure variables", "type": "mobile", "status": "paused", "locations": []interface{}{}, "config_variable": tc.prior,
			})
			response, buildDiags := buildDatadogSyntheticsMobileTest(data)
			require.False(t, buildDiags.HasError(), "build diagnostics: %v", buildDiags)
			var variables []datadogV1.SyntheticsConfigVariable
			require.NoError(t, json.Unmarshal([]byte(tc.response), &variables))
			config := response.GetConfig()
			config.SetVariables(variables)
			response.SetConfig(config)
			for refresh := 0; refresh < 2; refresh++ {
				require.Empty(t, updateSyntheticsMobileTestLocalState(data, response))
				actual := data.Get("config_variable").([]interface{})
				require.Len(t, actual, len(tc.want))
				for i, expected := range tc.want {
					for key, value := range expected {
						assert.Equal(t, value, actual[i].(map[string]interface{})[key], "refresh %d variable %d %s", refresh, i, key)
					}
				}
			}
		})
	}
}

func mobileStepTestData(t *testing.T, raw map[string]interface{}) *schema.ResourceData {
	t.Helper()
	params := syntheticsMobileStepParams()
	return schema.TestResourceDataRaw(t, map[string]*schema.Schema{"params": &params}, map[string]interface{}{"params": []interface{}{raw}})
}

func buildMobileTestForStep(t *testing.T, kind string, params map[string]interface{}) (*schema.ResourceData, *datadogV1.SyntheticsMobileTest) {
	t.Helper()
	resource := resourceDatadogSyntheticsTest()
	raw := map[string]interface{}{
		"name": "Audit", "type": "mobile", "status": "paused", "locations": []interface{}{},
		"mobile_options_list": []interface{}{map[string]interface{}{
			"tick_every": 43200, "device_ids": []interface{}{"synthetics:mobile:device:apple_iphone_14_plus_ios_16"},
			"mobile_application": []interface{}{map[string]interface{}{"application_id": "app", "reference_id": "version", "reference_type": "version"}},
		}},
		"mobile_step": []interface{}{map[string]interface{}{"name": "Audit", "type": kind, "params": []interface{}{params}}},
	}
	config := terraform.NewResourceConfigRaw(raw)
	provider := &schema.Provider{ResourcesMap: map[string]*schema.Resource{"datadog_synthetics_test": resource}}
	if diags := provider.ValidateResource("datadog_synthetics_test", config); diags.HasError() {
		t.Fatalf("invalid input: %v", diags)
	}
	if _, err := resource.Diff(context.Background(), nil, config, nil); err != nil {
		t.Fatalf("plan error: %v", err)
	}
	data := schema.TestResourceDataRaw(t, resource.SchemaMap(), raw)
	built, diags := buildDatadogSyntheticsMobileTest(data)
	if diags.HasError() {
		t.Fatal(diags)
	}
	return data, built
}

func TestSyntheticsMobileSteps_Build(t *testing.T) {
	element := []interface{}{map[string]interface{}{"context": "NATIVE_APP", "context_type": "native", "text_content": "Input"}}
	cases := []struct {
		kind string
		raw  map[string]interface{}
	}{
		{"assertElementContent", map[string]interface{}{"element": element, "value": "hello", "check": "contains"}},
		{"assertScreenContains", map[string]interface{}{"value": "hello"}},
		{"assertScreenLacks", map[string]interface{}{"value": "hello"}},
		{"doubleTap", map[string]interface{}{"element": element}},
		{"extractVariable", map[string]interface{}{"element": element, "variable": []interface{}{map[string]interface{}{"name": "VALUE", "example": "example"}}}},
		{"flick", map[string]interface{}{"positions": []interface{}{map[string]interface{}{"x": 0.1, "y": 0.2}, map[string]interface{}{"x": 0.3, "y": 0.4}}}},
		{"openDeeplink", map[string]interface{}{"value": "example://hello"}},
		{"pressBack", map[string]interface{}{}},
		{"restartApplication", map[string]interface{}{}},
		{"rotate", map[string]interface{}{"value": "landscape"}},
		{"scroll", map[string]interface{}{"element": element, "x": 0.1, "y": 0.2}},
		{"scrollToElement", map[string]interface{}{"element": element, "direction": "down", "max_scrolls": 3}},
		{"tap", map[string]interface{}{"element": element}},
		{"toggleWiFi", map[string]interface{}{"enable": true}},
		{"toggleWiFi", map[string]interface{}{"enable": false}},
		{"typeText", map[string]interface{}{"element": element, "value": "hello", "delay": 125}},
		{"wait", map[string]interface{}{"value": "5"}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("builder panic: %v", p)
				}
			}()
			data, built := buildMobileTestForStep(t, tc.kind, tc.raw)
			original := data.Get("mobile_step")
			params := built.GetSteps()[0].GetParams()
			if tc.kind == "toggleWiFi" {
				require.True(t, params.HasEnabled())
				require.Equal(t, tc.raw["enable"], params.GetEnabled())
			}
			if tc.kind == "wait" {
				require.NotNil(t, params.Value.SyntheticsMobileStepParamsValueNumber)
			}
			encoded, err := json.Marshal(built)
			require.NoError(t, err)
			var decoded datadogV1.SyntheticsMobileTest
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			require.NoError(t, data.Set("mobile_step", buildTerraformMobileTestSteps(decoded.GetSteps())))
			if len(tc.raw) > 0 {
				require.Equal(t, original, data.Get("mobile_step"))
			}
			rebuilt, diags := buildDatadogSyntheticsMobileTest(data)
			require.False(t, diags.HasError())
			rebuiltJSON, err := json.Marshal(rebuilt)
			require.NoError(t, err)
			require.JSONEq(t, string(encoded), string(rebuiltJSON))
		})
	}
}

func TestSyntheticsMobileSteps_MissingElement(t *testing.T) {
	for _, kind := range []string{"assertElementContent", "doubleTap", "scroll", "scrollToElement", "tap", "typeText"} {
		t.Run(kind, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("omitted optional element panic: %v", p)
				}
			}()
			buildMobileTestForStep(t, kind, map[string]interface{}{"value": "hello"})
		})
	}
}

func TestSyntheticsMobileSteps_Read(t *testing.T) {
	cases := []struct {
		kind, wire, path string
		want             interface{}
	}{
		{"flick", `{"positions":[{"x":0.1,"y":0.2}]}`, "positions.0.x", 0.1},
		{"extractVariable", `{"variable":{"name":"VALUE","example":"example"}}`, "variable.0.name", "VALUE"},
		{"toggleWiFi", `{"enabled":true}`, "enable", true},
		{"toggleWiFi", `{"enabled":false}`, "enable", false},
		{"scrollToElement", `{"maxScrolls":3}`, "max_scrolls", 3},
		{"wait", `{"value":5}`, "value", "5"},
		{"typeText", `{"value":"hello","withEnter":true,"delay":125}`, "with_enter", true},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("read panic: %v", p)
				}
			}()
			var params datadogV1.SyntheticsMobileStepParams
			if err := json.Unmarshal([]byte(tc.wire), &params); err != nil {
				t.Fatal(err)
			}
			step := datadogV1.NewSyntheticsMobileStep("Audit", params, datadogV1.SyntheticsMobileStepType(tc.kind))
			flattened := buildTerraformMobileTestSteps([]datadogV1.SyntheticsMobileStep{*step})
			data := mobileStepTestData(t, map[string]interface{}{})
			if err := data.Set("params", flattened[0]["params"]); err != nil {
				t.Fatalf("state write error: %v", err)
			}
			actual := data.Get("params.0." + tc.path)
			if !reflect.DeepEqual(actual, tc.want) {
				t.Errorf("state %s = %#v; want %#v", tc.path, actual, tc.want)
			}
		})
	}
}

func TestSyntheticsMobileSteps_EmptyParams(t *testing.T) {
	for _, kind := range []string{"assertElementContent", "assertScreenContains", "assertScreenLacks", "doubleTap", "extractVariable", "flick", "openDeeplink", "playSubTest", "pressBack", "restartApplication", "rotate", "scroll", "scrollToElement", "tap", "toggleWiFi", "typeText", "wait"} {
		t.Run(kind, func(t *testing.T) {
			require.NotPanics(t, func() {
				_, built := buildMobileTestForStep(t, kind, map[string]interface{}{})
				encoded, err := json.Marshal(built.GetSteps()[0].GetParams())
				require.NoError(t, err)
				require.JSONEq(t, `{}`, string(encoded))
			})
		})
	}
}

func TestSyntheticsMobileSteps_OptionalBlocks(t *testing.T) {
	for _, tc := range []struct {
		name, kind string
		params     map[string]interface{}
	}{
		{"empty element", "tap", map[string]interface{}{"element": []interface{}{map[string]interface{}{}}}},
		{"empty user locator", "tap", map[string]interface{}{"element": []interface{}{map[string]interface{}{"user_locator": []interface{}{map[string]interface{}{}}}}}},
		{"empty locator value", "tap", map[string]interface{}{"element": []interface{}{map[string]interface{}{"user_locator": []interface{}{map[string]interface{}{"values": []interface{}{map[string]interface{}{}}}}}}}},
		{"empty relative position", "tap", map[string]interface{}{"element": []interface{}{map[string]interface{}{"relative_position": []interface{}{map[string]interface{}{}}}}}},
		{"empty position", "flick", map[string]interface{}{"positions": []interface{}{map[string]interface{}{}}}},
		{"zero position", "flick", map[string]interface{}{"positions": []interface{}{map[string]interface{}{"x": 0.0, "y": 0.0}}}},
		{"omitted variable", "extractVariable", map[string]interface{}{"element": []interface{}{map[string]interface{}{"text_content": "Input"}}}},
		{"omitted max scrolls", "scrollToElement", map[string]interface{}{"direction": "down"}},
		{"zero max scrolls", "scrollToElement", map[string]interface{}{"max_scrolls": 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NotPanics(t, func() { buildMobileTestForStep(t, tc.kind, tc.params) })
		})
	}
}

func TestSyntheticsMobileSteps_InvalidWait(t *testing.T) {
	for _, value := range []string{"not-a-number", "1.5", "9223372036854775808"} {
		t.Run(value, func(t *testing.T) {
			data := schema.TestResourceDataRaw(t, resourceDatadogSyntheticsTest().SchemaMap(), map[string]interface{}{
				"mobile_step": []interface{}{map[string]interface{}{"name": "Wait", "type": "wait", "params": []interface{}{map[string]interface{}{"value": value}}}},
			})
			var built *datadogV1.SyntheticsMobileTest
			require.NotPanics(t, func() {
				var diags diag.Diagnostics
				built, diags = buildDatadogSyntheticsMobileTest(data)
				require.True(t, diags.HasError())
				require.Contains(t, diags[0].Summary, "mobile_step.0.params: value must be an integer")
				require.NotContains(t, diags[0].Summary, value)
			})
			require.Nil(t, built)
		})
	}
}

func TestSyntheticsMobileSteps_EmptyOptionBlocks(t *testing.T) {
	for _, field := range []string{"retry", "monitor_options", "bindings"} {
		t.Run(field, func(t *testing.T) {
			data := schema.TestResourceDataRaw(t, map[string]*schema.Schema{"mobile_options_list": syntheticsMobileTestOptionsList()}, map[string]interface{}{
				"mobile_options_list": []interface{}{map[string]interface{}{
					"tick_every": 43200,
					field:        []interface{}{map[string]interface{}{}},
				}},
			})
			require.NotPanics(t, func() { buildDatadogMobileTestOptions(data) })
		})
	}
}

func TestBuildTerraformMobileTestSteps_PlaySubTest(t *testing.T) {
	data := schema.TestResourceDataRaw(t, map[string]*schema.Schema{"mobile_step": syntheticsTestMobileStep()}, nil)
	for _, subtestID := range []string{"abc-def-ghi", "jkl-mno-pqr"} {
		params := datadogV1.SyntheticsMobileStepParams{}
		params.SetSubtestPublicId(subtestID)
		step := datadogV1.NewSyntheticsMobileStep("Run subtest", params, datadogV1.SYNTHETICSMOBILESTEPTYPE_PLAYSUBTEST)
		flattened := buildTerraformMobileTestSteps([]datadogV1.SyntheticsMobileStep{*step})
		require.NoError(t, data.Set("mobile_step", flattened))
		assert.Equal(t, subtestID, data.Get("mobile_step.0.params.0.subtest_public_id"))

		storedParams := data.Get("mobile_step.0.params").([]interface{})[0].(map[string]interface{})
		built, err := buildDatadogParamsForMobileStep(datadogV1.SYNTHETICSMOBILESTEPTYPE_PLAYSUBTEST, storedParams)
		require.NoError(t, err)
		assert.Equal(t, subtestID, built.GetSubtestPublicId())
	}
}

func TestSyntheticsUndefinedTargetValue(t *testing.T) {
	resource := &schema.Resource{Schema: map[string]*schema.Schema{"assertion": syntheticsAPIAssertion()}}
	for _, assertionType := range []string{"body", "grpcProto"} {
		for _, operator := range []string{"isUndefined", "is"} {
			target := map[string]interface{}{"jsonpath": "$.value", "operator": operator}
			config := map[string]interface{}{"assertion": []interface{}{map[string]interface{}{
				"type": assertionType, "operator": "validatesJSONPath",
				"targetjsonpath": []interface{}{target},
			}}}
			data := schema.TestResourceDataRaw(t, resource.Schema, config)
			data.SetId("synthetics-test")
			state := data.State()
			target["targetvalue"] = false
			diff, err := resource.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), nil)
			require.NoError(t, err)
			assert.Equal(t, operator == "isUndefined", diff.Empty(), "%s/%s", assertionType, operator)
		}
	}
}

func videoPlaybackStep(name string, params map[string]interface{}) map[string]interface{} {
	params["element_user_locator"] = []interface{}{map[string]interface{}{
		"value": []interface{}{map[string]interface{}{"type": "css", "value": "video"}},
	}}
	return map[string]interface{}{"name": name, "type": "assertVideoPlaying", "params": []interface{}{params}}
}

func browserTestConfig(steps ...interface{}) map[string]interface{} {
	return map[string]interface{}{
		"name": "Video", "type": "browser", "status": "paused", "message": "",
		"locations": []interface{}{"aws:eu-central-1"}, "device_ids": []interface{}{"laptop_large"},
		"request_definition": []interface{}{map[string]interface{}{"method": "GET", "url": "https://www.example.com"}},
		"options_list":       []interface{}{map[string]interface{}{"tick_every": 3600}},
		"browser_step":       steps,
	}
}

func browserStepDiff(t *testing.T, state *terraform.InstanceState, raw map[string]interface{}) []string {
	t.Helper()
	diff, err := resourceDatadogSyntheticsTest().Diff(context.Background(), state, terraform.NewResourceConfigRaw(raw), nil)
	require.NoError(t, err)
	var changed []string
	if diff != nil {
		for key := range diff.Attributes {
			if strings.HasPrefix(key, "browser_step.") {
				changed = append(changed, key)
			}
		}
	}
	return changed
}

func TestSyntheticsVideoPlaybackStep_RoundTrip(t *testing.T) {
	element := `"element":{"userLocator":{"failTestOnCannotLocate":false,"values":[{"type":"css","value":"video"}]}}`
	cases := []struct {
		name     string
		params   map[string]interface{}
		wantWire string
	}{
		{"plain", map[string]interface{}{}, `{` + element + `}`},
		{"both settings", map[string]interface{}{"keep_playing_for": 10, "freeze_threshold": 1.5}, `{` + element + `,"keepPlayingFor":10,"freezeThreshold":1.5}`},
		{"keep playing only", map[string]interface{}{"keep_playing_for": 60}, `{` + element + `,"keepPlayingFor":60}`},
		{"zero keep playing", map[string]interface{}{"keep_playing_for": 0, "freeze_threshold": 60.0}, `{` + element + `,"freezeThreshold":60}`},
		{"request errors", map[string]interface{}{"keep_playing_for": 10, "fail_on_request_errors": true, "allowed_request_errors": 3, "request_url_pattern": `\.m3u8`}, `{` + element + `,"keepPlayingFor":10,"failOnRequestErrors":true,"allowedRequestErrors":3,"requestUrlPattern":"\\.m3u8"}`},
		{"zero request errors", map[string]interface{}{"keep_playing_for": 5, "fail_on_request_errors": false, "allowed_request_errors": 0, "request_url_pattern": ""}, `{` + element + `,"keepPlayingFor":5}`},
		{"request error options without the check", map[string]interface{}{"allowed_request_errors": 100, "request_url_pattern": `(?<=/cdn/)[^]+`}, `{` + element + `,"allowedRequestErrors":100,"requestUrlPattern":"(?<=/cdn/)[^]+"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := browserTestConfig(videoPlaybackStep("Video", tc.params))
			resource := resourceDatadogSyntheticsTest()
			provider := &schema.Provider{ResourcesMap: map[string]*schema.Resource{"datadog_synthetics_test": resource}}
			require.False(t, provider.ValidateResource("datadog_synthetics_test", terraform.NewResourceConfigRaw(raw)).HasError())
			data := schema.TestResourceDataRaw(t, resource.SchemaMap(), raw)
			built, diags := buildDatadogSyntheticsBrowserTest(data)
			require.False(t, diags.HasError(), diags)
			wireParams, err := json.Marshal(built.GetSteps()[0].GetParams())
			require.NoError(t, err)
			require.JSONEq(t, tc.wantWire, string(wireParams))

			encoded, err := json.Marshal(built)
			require.NoError(t, err)
			var decoded datadogV1.SyntheticsBrowserTest
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			require.False(t, updateSyntheticsBrowserTestLocalState(data, &decoded).HasError())
			for key, want := range tc.params {
				if key != "element_user_locator" {
					assert.Equal(t, want, data.Get("browser_step.0.params.0."+key), key)
				}
			}

			data.SetId("synthetics-test")
			assert.Empty(t, browserStepDiff(t, data.State(), raw))

			rebuilt, diags := buildDatadogSyntheticsBrowserTest(data)
			require.False(t, diags.HasError(), diags)
			rebuiltJSON, err := json.Marshal(rebuilt)
			require.NoError(t, err)
			require.JSONEq(t, string(encoded), string(rebuiltJSON))
		})
	}
}

func TestSyntheticsVideoPlaybackStep_ReadZeroKeepPlayingFor(t *testing.T) {
	wire := `{"type":"browser","name":"Video","message":"","status":"paused","locations":["aws:eu-central-1"],
		"config":{"request":{"method":"GET","url":"https://www.example.com"},"assertions":[]},
		"options":{"tick_every":3600,"device_ids":["laptop_large"]},
		"steps":[{"name":"Video","type":"assertVideoPlaying","params":{"element":{"userLocator":{"failTestOnCannotLocate":false,"values":[{"type":"css","value":"video"}]}},"keepPlayingFor":0}}]}`
	var test datadogV1.SyntheticsBrowserTest
	require.NoError(t, json.Unmarshal([]byte(wire), &test))
	raw := browserTestConfig(videoPlaybackStep("Video", map[string]interface{}{}))
	data := schema.TestResourceDataRaw(t, resourceDatadogSyntheticsTest().SchemaMap(), raw)
	require.False(t, updateSyntheticsBrowserTestLocalState(data, &test).HasError())
	assert.Equal(t, 0, data.Get("browser_step.0.params.0.keep_playing_for"))
	data.SetId("synthetics-test")
	assert.Empty(t, browserStepDiff(t, data.State(), raw))
}

func TestSyntheticsVideoPlaybackStep_ReadRequestErrors(t *testing.T) {
	wire := `{"type":"browser","name":"Video","message":"","status":"paused","locations":["aws:eu-central-1"],
		"config":{"request":{"method":"GET","url":"https://www.example.com"},"assertions":[]},
		"options":{"tick_every":3600,"device_ids":["laptop_large"]},
		"steps":[{"name":"Video","type":"assertVideoPlaying","params":{"element":{"userLocator":{"failTestOnCannotLocate":false,"values":[{"type":"css","value":"video"}]}},"keepPlayingFor":10,"failOnRequestErrors":true,"allowedRequestErrors":0,"requestUrlPattern":"\\.m3u8"}}]}`
	for _, params := range []map[string]interface{}{
		{"keep_playing_for": 10, "fail_on_request_errors": true, "request_url_pattern": `\.m3u8`},
		{"keep_playing_for": 10, "fail_on_request_errors": true, "allowed_request_errors": 0, "request_url_pattern": `\.m3u8`},
	} {
		var test datadogV1.SyntheticsBrowserTest
		require.NoError(t, json.Unmarshal([]byte(wire), &test))
		raw := browserTestConfig(videoPlaybackStep("Video", params))
		data := schema.TestResourceDataRaw(t, resourceDatadogSyntheticsTest().SchemaMap(), raw)
		require.False(t, updateSyntheticsBrowserTestLocalState(data, &test).HasError())
		assert.Equal(t, true, data.Get("browser_step.0.params.0.fail_on_request_errors"))
		assert.Equal(t, 0, data.Get("browser_step.0.params.0.allowed_request_errors"))
		assert.Equal(t, `\.m3u8`, data.Get("browser_step.0.params.0.request_url_pattern"))
		data.SetId("synthetics-test")
		assert.Empty(t, browserStepDiff(t, data.State(), raw), params)
	}
}

func TestSyntheticsVideoPlaybackStep_RequestErrorsNeedKeepPlayingFor(t *testing.T) {
	const unknown = "74D93920-ED26-11E3-AC10-0800200C9A66"
	wait := map[string]interface{}{"name": "Wait", "type": "wait", "params": []interface{}{map[string]interface{}{"value": "1", "fail_on_request_errors": true}}}
	cases := []struct {
		name    string
		steps   []interface{}
		wantErr string
	}{
		{"check without keep playing", []interface{}{videoPlaybackStep("Video", map[string]interface{}{"fail_on_request_errors": true})}, "browser_step[0]: fail_on_request_errors requires keep_playing_for of at least 1"},
		{"check with zero keep playing", []interface{}{videoPlaybackStep("Video", map[string]interface{}{"fail_on_request_errors": true, "keep_playing_for": 0, "allowed_request_errors": 3})}, "browser_step[0]: fail_on_request_errors requires keep_playing_for of at least 1"},
		{"second step", []interface{}{videoPlaybackStep("Plain", map[string]interface{}{}), videoPlaybackStep("Video", map[string]interface{}{"fail_on_request_errors": true})}, "browser_step[1]: fail_on_request_errors requires keep_playing_for of at least 1"},
		{"check with keep playing", []interface{}{videoPlaybackStep("Video", map[string]interface{}{"fail_on_request_errors": true, "keep_playing_for": 1})}, ""},
		{"check off", []interface{}{videoPlaybackStep("Video", map[string]interface{}{"fail_on_request_errors": false, "allowed_request_errors": 3, "request_url_pattern": "cdn"})}, ""},
		{"keep playing known at apply", []interface{}{videoPlaybackStep("Video", map[string]interface{}{"fail_on_request_errors": true, "keep_playing_for": unknown})}, ""},
		{"other step type", []interface{}{wait}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resourceDatadogSyntheticsTest().Diff(context.Background(), nil, terraform.NewResourceConfigRaw(browserTestConfig(tc.steps...)), nil)
			if tc.wantErr == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, tc.wantErr)
			}
		})
	}
}

func TestSyntheticsVideoPlaybackStep_Validation(t *testing.T) {
	cases := []struct {
		params  map[string]interface{}
		wantErr bool
	}{
		{map[string]interface{}{"keep_playing_for": 0}, false},
		{map[string]interface{}{"keep_playing_for": 60}, false},
		{map[string]interface{}{"keep_playing_for": -1}, true},
		{map[string]interface{}{"keep_playing_for": 61}, true},
		{map[string]interface{}{"freeze_threshold": 0.5}, false},
		{map[string]interface{}{"freeze_threshold": 60.0}, false},
		{map[string]interface{}{"freeze_threshold": 0.0}, true},
		{map[string]interface{}{"freeze_threshold": 0.4}, true},
		{map[string]interface{}{"freeze_threshold": 60.1}, true},
		{map[string]interface{}{"allowed_request_errors": 0}, false},
		{map[string]interface{}{"allowed_request_errors": 100}, false},
		{map[string]interface{}{"allowed_request_errors": -1}, true},
		{map[string]interface{}{"allowed_request_errors": 101}, true},
		{map[string]interface{}{"request_url_pattern": strings.Repeat("a", 1500)}, false},
		{map[string]interface{}{"request_url_pattern": strings.Repeat("a", 1501)}, true},
	}
	provider := &schema.Provider{ResourcesMap: map[string]*schema.Resource{"datadog_synthetics_test": resourceDatadogSyntheticsTest()}}
	for _, tc := range cases {
		raw := browserTestConfig(videoPlaybackStep("Video", tc.params))
		diags := provider.ValidateResource("datadog_synthetics_test", terraform.NewResourceConfigRaw(raw))
		assert.Equal(t, tc.wantErr, diags.HasError(), "%v: %v", tc.params, diags)
	}
}
