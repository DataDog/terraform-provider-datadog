package dashboardmapping

import (
	"reflect"
	"testing"
)

func TestDistributionCustomLinksRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name  string
		links []interface{}
	}{
		{name: "omitted"},
		{
			name: "custom and overridden links",
			links: []interface{}{
				map[string]interface{}{
					"label": "Runbook",
					"link":  "https://example.com/runbook",
				},
				map[string]interface{}{
					"link":           "https://app.datadoghq.com/logs",
					"is_hidden":      true,
					"override_label": "logs",
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			definition := map[string]interface{}{
				"request": []interface{}{map[string]interface{}{
					"q": "avg:system.cpu.user{*}",
				}},
			}
			if tc.links != nil {
				definition["custom_link"] = tc.links
			}
			widget := map[string]interface{}{
				"distribution_definition": []interface{}{definition},
			}

			built := BuildWidgetEngineJSONFromMap(widget)
			builtDefinition := built["definition"].(map[string]interface{})
			if tc.links == nil {
				if _, ok := builtDefinition["custom_links"]; ok {
					t.Fatalf("unset custom_links should be omitted: %#v", builtDefinition)
				}
			} else if got := builtDefinition["custom_links"]; !reflect.DeepEqual(got, tc.links) {
				t.Fatalf("built custom_links = %#v, want %#v", got, tc.links)
			}

			flattened, warnings := FlattenWidgetEngineJSON(apiRoundTrip(t, built))
			if len(warnings) != 0 {
				t.Fatalf("unexpected flatten warnings: %v", warnings)
			}
			flatDefinition := flattened["distribution_definition"].([]interface{})[0].(map[string]interface{})
			if tc.links != nil {
				flatLinks := flatDefinition["custom_link"].([]interface{})
				if len(flatLinks) != len(tc.links) {
					t.Fatalf("flattened %d custom links, want %d", len(flatLinks), len(tc.links))
				}
				for i, link := range tc.links {
					for key, want := range link.(map[string]interface{}) {
						if got := flatLinks[i].(map[string]interface{})[key]; got != want {
							t.Fatalf("flattened custom_link[%d].%s = %#v, want %#v", i, key, got, want)
						}
					}
				}
			} else if links, ok := flatDefinition["custom_link"].([]interface{}); ok && len(links) != 0 {
				t.Fatalf("unexpected flattened custom links: %#v", links)
			}
		})
	}
}
