package dashboardmapping

import (
	"reflect"
	"testing"
)

func TestGeomapRequestRoundTrip(t *testing.T) {
	listStreamRequest := map[string]interface{}{
		"response_format": "event_list",
		"list_stream_query": []interface{}{map[string]interface{}{
			"data_source":  "rum_stream",
			"query_string": "@type:session @session.type:user",
			"sort": []interface{}{map[string]interface{}{
				"column": "timestamp",
				"order":  "asc",
			}},
		}},
	}
	listStreamJSON := map[string]interface{}{
		"response_format": "event_list",
		"query": map[string]interface{}{
			"data_source":  "rum_stream",
			"query_string": "@type:session @session.type:user",
			"sort":         map[string]interface{}{"column": "timestamp", "order": "asc"},
		},
	}
	formulaRequest := map[string]interface{}{
		"formula": []interface{}{map[string]interface{}{"formula_expression": "query1"}},
		"query": []interface{}{map[string]interface{}{
			"metric_query": []interface{}{map[string]interface{}{
				"data_source": "metrics",
				"name":        "query1",
				"query":       "avg:system.cpu.user{*} by {country}",
				"aggregator":  "avg",
			}},
		}},
	}
	formulaJSON := map[string]interface{}{
		"response_format": "scalar",
		"formulas":        []interface{}{map[string]interface{}{"formula": "query1"}},
		"queries": []interface{}{map[string]interface{}{
			"data_source": "metrics",
			"name":        "query1",
			"query":       "avg:system.cpu.user{*} by {country}",
			"aggregator":  "avg",
		}},
	}
	legacyRequest := map[string]interface{}{"q": "avg:system.load.1{*} by {country}"}

	for _, tc := range []struct {
		name     string
		requests []interface{}
		want     []interface{}
	}{
		{"list stream", []interface{}{listStreamRequest}, []interface{}{listStreamJSON}},
		{"formula", []interface{}{formulaRequest}, []interface{}{formulaJSON}},
		{"legacy", []interface{}{legacyRequest}, []interface{}{legacyRequest}},
		{"mixed", []interface{}{listStreamRequest, formulaRequest, legacyRequest}, []interface{}{listStreamJSON, formulaJSON, legacyRequest}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			widget := map[string]interface{}{
				"geomap_definition": []interface{}{map[string]interface{}{
					"request": tc.requests,
					"style":   []interface{}{map[string]interface{}{"palette": "hostmap_blues", "palette_flip": false}},
					"view":    []interface{}{map[string]interface{}{"focus": "WORLD"}},
				}},
			}
			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			if !reflect.DeepEqual(tc.want, definition["requests"]) {
				t.Fatalf("requests = %#v, want %#v", definition["requests"], tc.want)
			}

			flattened, dropped := FlattenWidgetEngineJSON(built)
			if len(dropped) != 0 {
				t.Fatalf("unexpected dropped fields: %v", dropped)
			}
			flatDefinition := flattened["geomap_definition"].([]interface{})[0].(map[string]interface{})
			if !reflect.DeepEqual(tc.requests, flatDefinition["request"]) {
				t.Fatalf("flattened requests = %#v, want %#v", flatDefinition["request"], tc.requests)
			}
			if rebuilt := BuildWidgetEngineJSONFromMap(flattened); !reflect.DeepEqual(built, rebuilt) {
				t.Fatalf("round-trip changed widget: got %#v, want %#v", rebuilt, built)
			}
		})
	}
}

func TestGeomapListStreamQueryConflicts(t *testing.T) {
	for _, field := range []string{"q", "log_query", "rum_query", "query", "formula"} {
		t.Run(field, func(t *testing.T) {
			var value interface{} = []interface{}{map[string]interface{}{"query_string": "*"}}
			if field == "q" {
				value = "avg:system.load.1{*}"
			}
			data := map[string]interface{}{
				"widget": []interface{}{map[string]interface{}{
					"geomap_definition": []interface{}{map[string]interface{}{
						"request": []interface{}{map[string]interface{}{
							"list_stream_query": []interface{}{map[string]interface{}{
								"data_source": "rum_stream", "query_string": "*",
							}},
							field: value,
						}},
					}},
				}},
			}
			if errs := ValidateWidgetConflicts(data); len(errs) == 0 {
				t.Fatal("expected incompatible request styles to be rejected")
			}
		})
	}
}
