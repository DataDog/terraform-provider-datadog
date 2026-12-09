package dashboardmapping

import (
	"reflect"
	"strings"
	"testing"
)

func TestGeomapRequestColumnsRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		request map[string]interface{}
		columns []interface{}
	}{
		{
			name:    "metric query",
			request: map[string]interface{}{"q": "avg:system.load.1{*} by {country}"},
			columns: []interface{}{
				map[string]interface{}{"field": "timestamp", "width": "auto"},
				map[string]interface{}{"field": "content", "width": "full"},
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
			columns: []interface{}{
				map[string]interface{}{"field": "@network.client.geoip.country.iso_code", "width": "compact"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := map[string]interface{}{"column": tc.columns}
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
			if !reflect.DeepEqual(builtRequest["columns"], tc.columns) {
				t.Fatalf("columns were not serialized: got %#v, want %#v", builtRequest["columns"], tc.columns)
			}
			if _, ok := builtRequest["column"]; ok {
				t.Fatalf("HCL key column leaked into the JSON request: %#v", builtRequest)
			}

			flattened, drops := FlattenWidgetEngineJSON(built)
			if len(drops) > 0 {
				t.Fatalf("flatten dropped fields: %v", drops)
			}
			flatDefinition := flattened["geomap_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			if !reflect.DeepEqual(flatRequest["column"], tc.columns) {
				t.Fatalf("column blocks were not restored: got %#v, want %#v", flatRequest["column"], tc.columns)
			}
		})
	}
}

func TestGeomapRequestColumnsConflictWithFormulaQueries(t *testing.T) {
	data := map[string]interface{}{
		"widget": []interface{}{map[string]interface{}{
			"geomap_definition": []interface{}{map[string]interface{}{
				"request": []interface{}{
					map[string]interface{}{
						"q": "avg:system.load.1{*} by {country}",
						"column": []interface{}{
							map[string]interface{}{"field": "content", "width": "full"},
						},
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
						"column": []interface{}{
							map[string]interface{}{"field": "content", "width": "full"},
						},
					},
				},
			}},
		}},
	}

	errs := ValidateWidgetConflicts(data)
	combined := strings.Join(errs, "\n")
	if strings.Contains(combined, "request[0]") {
		t.Errorf("column with q should be valid, got: %s", combined)
	}
	for _, want := range []string{
		`geomap_definition.request[1]: "column" conflicts with "query"`,
		`geomap_definition.request[1]: "column" conflicts with "formula"`,
	} {
		if !strings.Contains(combined, want) {
			t.Errorf("expected %q, got: %s", want, combined)
		}
	}
}
