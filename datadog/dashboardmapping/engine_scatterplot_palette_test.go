package dashboardmapping

import "testing"

func TestScatterplotPaletteRoundTrip(t *testing.T) {
	cases := []struct {
		name        string
		palette     interface{}
		wantPalette string
	}{
		{name: "set", palette: "datadog16", wantPalette: "datadog16"},
		{name: "other value", palette: "semantic", wantPalette: "semantic"},
		{name: "empty is omitted", palette: "", wantPalette: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			widget := map[string]interface{}{
				"scatterplot_definition": []interface{}{map[string]interface{}{
					"title":           "CPU vs memory",
					"color_by_groups": []interface{}{"service"},
					"palette":         tc.palette,
					"request": []interface{}{map[string]interface{}{
						"x": []interface{}{map[string]interface{}{
							"q":          "avg:system.cpu.user{*} by {service}",
							"aggregator": "avg",
						}},
						"y": []interface{}{map[string]interface{}{
							"q":          "avg:system.mem.used{*} by {service}",
							"aggregator": "avg",
						}},
					}},
				}},
			}

			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			if definition["type"] != "scatterplot" {
				t.Fatalf("unexpected widget type: %#v", definition)
			}
			got, present := definition["palette"]
			if tc.wantPalette == "" {
				if present {
					t.Fatalf("empty palette should be omitted from JSON, got %#v", got)
				}
			} else if got != tc.wantPalette {
				t.Fatalf("palette was not serialized: want %q, got %#v", tc.wantPalette, got)
			}

			flattened, _ := FlattenWidgetEngineJSON(built)
			flatDefinition := flattened["scatterplot_definition"].([]interface{})[0].(map[string]interface{})
			flatPalette, _ := flatDefinition["palette"].(string)
			if flatPalette != tc.wantPalette {
				t.Fatalf("palette was not restored during flatten: want %q, got %#v", tc.wantPalette, flatDefinition["palette"])
			}
		})
	}
}
