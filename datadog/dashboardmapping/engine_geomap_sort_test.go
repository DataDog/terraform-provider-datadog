package dashboardmapping

import (
	"reflect"
	"testing"
)

// Geomap formula requests declare a `sort` block (OpenAPI GeomapWidgetRequest.sort,
// WidgetSortBy). Geomap falls through to scalarFormulaRequestConfig, whose
// IncludeSort makes the formula request helpers build and flatten it.
func TestGeomapRequestSortRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name     string
		sort     map[string]interface{}
		wantJSON map[string]interface{}
	}{
		{
			name: "formula sort with count",
			sort: map[string]interface{}{
				"count": 10,
				"order_by": []interface{}{map[string]interface{}{
					"formula_sort": []interface{}{map[string]interface{}{"index": 0, "order": "asc"}},
				}},
			},
			wantJSON: map[string]interface{}{
				"count": float64(10),
				"order_by": []interface{}{
					map[string]interface{}{"type": "formula", "index": float64(0), "order": "asc"},
				},
			},
		},
		{
			name: "group sort",
			sort: map[string]interface{}{
				"order_by": []interface{}{map[string]interface{}{
					"group_sort": []interface{}{map[string]interface{}{"name": "country_iso_code", "order": "desc"}},
				}},
			},
			wantJSON: map[string]interface{}{
				"order_by": []interface{}{
					map[string]interface{}{"type": "group", "name": "country_iso_code", "order": "desc"},
				},
			},
		},
		{
			name: "formula then group sort keeps order",
			sort: map[string]interface{}{
				"count": 5,
				"order_by": []interface{}{
					map[string]interface{}{
						"formula_sort": []interface{}{map[string]interface{}{"index": 1, "order": "desc"}},
					},
					map[string]interface{}{
						"group_sort": []interface{}{map[string]interface{}{"name": "country_iso_code", "order": "asc"}},
					},
				},
			},
			wantJSON: map[string]interface{}{
				"count": float64(5),
				"order_by": []interface{}{
					map[string]interface{}{"type": "formula", "index": float64(1), "order": "desc"},
					map[string]interface{}{"type": "group", "name": "country_iso_code", "order": "asc"},
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			widget := map[string]interface{}{
				"geomap_definition": []interface{}{map[string]interface{}{
					"request": []interface{}{map[string]interface{}{
						"formula": []interface{}{map[string]interface{}{"formula_expression": "query1"}},
						"query": []interface{}{map[string]interface{}{
							"metric_query": []interface{}{map[string]interface{}{
								"data_source": "metrics",
								"name":        "query1",
								"query":       "avg:system.cpu.user{*} by {country_iso_code}",
								"aggregator":  "avg",
							}},
						}},
						"sort": []interface{}{tc.sort},
					}},
					"style": []interface{}{map[string]interface{}{"palette": "hostmap_blues", "palette_flip": false}},
					"view":  []interface{}{map[string]interface{}{"focus": "WORLD"}},
				}},
			}

			// Build, then round-trip through JSON so numbers come back as the API returns them.
			built := apiRoundTrip(t, BuildWidgetEngineJSONFromMap(widget))
			definition := built["definition"].(map[string]interface{})
			request := definition["requests"].([]interface{})[0].(map[string]interface{})
			if got := request["sort"]; !reflect.DeepEqual(got, tc.wantJSON) {
				t.Fatalf("built sort = %#v, want %#v", got, tc.wantJSON)
			}

			flattened, droppedPaths := FlattenWidgetEngineJSON(built)
			if len(droppedPaths) != 0 {
				t.Fatalf("geomap sort fields were dropped during flatten: %#v", droppedPaths)
			}
			flatDefinition := flattened["geomap_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			flatSort, ok := flatRequest["sort"].([]interface{})
			if !ok || len(flatSort) != 1 {
				t.Fatalf("sort missing after flatten: %#v", flatRequest)
			}
			if got := flatSort[0]; !reflect.DeepEqual(got, tc.sort) {
				t.Fatalf("flattened sort = %#v, want %#v", got, tc.sort)
			}
		})
	}
}

// The geomap request schema must expose `sort` so Terraform accepts the block
// and the pruner keeps it in state.
func TestGeomapRequestSortInSchema(t *testing.T) {
	paths := map[string]bool{}
	for _, r := range SpecTree() {
		paths[r.Path] = true
	}
	for _, path := range []string{
		"widget.geomap_definition.request.sort.count",
		"widget.geomap_definition.request.sort.order_by.formula_sort.index",
		"widget.geomap_definition.request.sort.order_by.formula_sort.order",
		"widget.geomap_definition.request.sort.order_by.group_sort.name",
		"widget.geomap_definition.request.sort.order_by.group_sort.order",
	} {
		if !paths[path] {
			t.Errorf("schema path %s is missing", path)
		}
	}
}
