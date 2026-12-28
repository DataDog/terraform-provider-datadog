package dashboardmapping

import (
	"strings"
	"testing"
)

func TestGeomapRequestConditionalFormatsRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		request map[string]interface{}
		formats []interface{}
	}{
		{
			name:    "metric query",
			request: map[string]interface{}{"q": "avg:system.load.1{*} by {country}"},
			formats: []interface{}{
				map[string]interface{}{"comparator": "<", "value": 1.5, "palette": "white_on_green", "hide_value": false},
				map[string]interface{}{"comparator": ">=", "value": 10.0, "palette": "custom_bg", "custom_bg_color": "#ff0000", "hide_value": true},
			},
		},
		{
			name: "log query",
			request: map[string]interface{}{
				"log_query": []interface{}{map[string]interface{}{
					"index": "*",
					"compute_query": []interface{}{map[string]interface{}{
						"aggregation": "count",
					}},
				}},
			},
			formats: []interface{}{
				map[string]interface{}{"comparator": ">", "value": 0.0, "palette": "red", "hide_value": false},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := map[string]interface{}{"conditional_formats": tc.formats}
			for k, v := range tc.request {
				request[k] = v
			}

			widget := map[string]interface{}{
				"geomap_definition": []interface{}{map[string]interface{}{
					"request": []interface{}{request},
					"style": []interface{}{map[string]interface{}{
						"palette":      "hostmap_blues",
						"palette_flip": false,
					}},
					"view": []interface{}{map[string]interface{}{"focus": "WORLD"}},
				}},
			}

			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			builtRequest := definition["requests"].([]interface{})[0].(map[string]interface{})
			builtFormats, ok := builtRequest["conditional_formats"].([]interface{})
			if !ok || len(builtFormats) != len(tc.formats) {
				t.Fatalf("conditional_formats were not serialized: got %#v", builtRequest["conditional_formats"])
			}
			for i, f := range tc.formats {
				want := f.(map[string]interface{})
				got := builtFormats[i].(map[string]interface{})
				for k, v := range want {
					if got[k] != v {
						t.Errorf("conditional_formats[%d].%s: got %#v, want %#v", i, k, got[k], v)
					}
				}
			}

			flattened, drops := FlattenWidgetEngineJSON(built)
			if len(drops) > 0 {
				t.Fatalf("flatten dropped fields: %v", drops)
			}
			flatDefinition := flattened["geomap_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			flatFormats, ok := flatRequest["conditional_formats"].([]interface{})
			if !ok || len(flatFormats) != len(tc.formats) {
				t.Fatalf("conditional_formats blocks were not restored: got %#v", flatRequest["conditional_formats"])
			}
			for i, f := range tc.formats {
				want := f.(map[string]interface{})
				got := flatFormats[i].(map[string]interface{})
				for k, v := range want {
					if got[k] != v {
						t.Errorf("flattened conditional_formats[%d].%s: got %#v, want %#v", i, k, got[k], v)
					}
				}
			}
		})
	}
}

func TestGeomapRequestConditionalFormatsConflictWithFormulaQueries(t *testing.T) {
	formats := []interface{}{
		map[string]interface{}{"comparator": ">", "value": 5.0, "palette": "red"},
	}
	data := map[string]interface{}{
		"widget": []interface{}{map[string]interface{}{
			"geomap_definition": []interface{}{map[string]interface{}{
				"request": []interface{}{
					map[string]interface{}{
						"q":                   "avg:system.load.1{*} by {country}",
						"conditional_formats": formats,
					},
					map[string]interface{}{
						"formula": []interface{}{map[string]interface{}{"formula_expression": "query1"}},
						"query": []interface{}{map[string]interface{}{
							"metric_query": []interface{}{map[string]interface{}{
								"data_source": "metrics",
								"name":        "query1",
								"query":       "avg:system.load.1{*} by {country}",
							}},
						}},
						"conditional_formats": formats,
					},
				},
			}},
		}},
	}

	errs := ValidateWidgetConflicts(data)
	combined := strings.Join(errs, "\n")
	if strings.Contains(combined, "request[0]") {
		t.Errorf("conditional_formats with q should be valid, got: %s", combined)
	}
	for _, want := range []string{
		`geomap_definition.request[1]: "conditional_formats" conflicts with "query"`,
		`geomap_definition.request[1]: "conditional_formats" conflicts with "formula"`,
	} {
		if !strings.Contains(combined, want) {
			t.Errorf("expected %q, got: %s", want, combined)
		}
	}
}
