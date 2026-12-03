package dashboardmapping

import "testing"

// journeyMapWidgetTestMap builds a minimal journey_map widget. The two integer
// fields covered by the zero-value assertions below, entries_per_step and
// path_limit, are left to the caller to set.
func journeyMapWidgetTestMap(query map[string]interface{}) map[string]interface{} {
	query["data_source"] = "product_analytics_journey"
	query["search"] = []interface{}{map[string]interface{}{
		"node_objects": `{"node_0":{"data_source":"product_analytics","search":{"query":"@type:view @view.name:/cart"}},"node_1":{"data_source":"product_analytics","search":{"query":"@type:view @view.name:/checkout"}}}`,
		"expression":   "node_0 -> node_1",
	}}
	query["target"] = []interface{}{map[string]interface{}{
		"start": "node_0",
		"end":   "node_1",
	}}
	return map[string]interface{}{
		"journey_map_definition": []interface{}{map[string]interface{}{
			"title": "Cart to checkout paths",
			"request": []interface{}{map[string]interface{}{
				"request_type": "journey_map",
				"query":        []interface{}{query},
			}},
		}},
	}
}

func journeyMapBuiltQuery(t *testing.T, widget map[string]interface{}) map[string]interface{} {
	t.Helper()
	built := BuildWidgetEngineJSONFromMap(widget)
	definition := built["definition"].(map[string]interface{})
	if definition["type"] != "journey_map" {
		t.Fatalf("journey_map widget type was not injected: %#v", definition)
	}
	requests, ok := definition["requests"].([]interface{})
	if !ok || len(requests) != 1 {
		t.Fatalf("journey_map requests were not built as a single-element list: %#v", definition)
	}
	request := requests[0].(map[string]interface{})
	if request["request_type"] != "journey_map" {
		t.Fatalf("journey_map request_type was not serialized: %#v", request)
	}
	return request["query"].(map[string]interface{})
}

// TestJourneyMapOmitsZeroIntegers pins the OmitEmpty choice for the widget's two
// optional integers. The cassette body matcher treats an absent key as equal to
// 0, so only an exact-payload assertion can catch a regression here.
func TestJourneyMapOmitsZeroIntegers(t *testing.T) {
	widget := journeyMapWidgetTestMap(map[string]interface{}{
		"entries_per_step": 0,
		"expanded_prefix": []interface{}{map[string]interface{}{
			"events":     []interface{}{"@view.name:/cart"},
			"path_limit": 0,
		}},
	})

	query := journeyMapBuiltQuery(t, widget)
	if _, present := query["entries_per_step"]; present {
		t.Fatalf("entries_per_step = 0 was serialized: %#v", query)
	}
	prefix := query["expanded_prefixes"].([]interface{})[0].(map[string]interface{})
	if _, present := prefix["path_limit"]; present {
		t.Fatalf("path_limit = 0 was serialized: %#v", prefix)
	}
	if _, present := prefix["events"]; !present {
		t.Fatalf("required events was dropped alongside the zero path_limit: %#v", prefix)
	}
}

// TestJourneyMapSerializesNonZeroIntegers is the counterpart: a non-zero value
// must survive the build, so the omission above is about the zero, not the key.
func TestJourneyMapSerializesNonZeroIntegers(t *testing.T) {
	widget := journeyMapWidgetTestMap(map[string]interface{}{
		"entries_per_step": 5,
		"expanded_prefix": []interface{}{map[string]interface{}{
			"events":     []interface{}{"@view.name:/cart"},
			"path_limit": 5,
		}},
	})

	query := journeyMapBuiltQuery(t, widget)
	if query["entries_per_step"] != 5 {
		t.Fatalf("entries_per_step = 5 was not serialized: %#v", query)
	}
	prefix := query["expanded_prefixes"].([]interface{})[0].(map[string]interface{})
	if prefix["path_limit"] != 5 {
		t.Fatalf("path_limit = 5 was not serialized: %#v", prefix)
	}
}

// TestJourneyMapRoundTrips covers the HCL→JSON→HCL path for the widget's
// renamed block (expanded_prefix → expanded_prefixes) and its enum fields.
func TestJourneyMapRoundTrips(t *testing.T) {
	widget := journeyMapWidgetTestMap(map[string]interface{}{
		"conversion_type":  "conversion",
		"counting_method":  "uniques",
		"entries_per_step": 5,
		"event_filter":     "@type:view",
		"expanded_prefix": []interface{}{map[string]interface{}{
			"events":     []interface{}{"@view.name:/cart"},
			"path_limit": 5,
		}},
		"group_by": []interface{}{map[string]interface{}{
			"facet":         "@geo.country",
			"value_filters": []interface{}{"France"},
			"source":        "product_analytics_audience_filters.users",
		}},
	})

	built := BuildWidgetEngineJSONFromMap(widget)
	flattened, unmapped := FlattenWidgetEngineJSON(built)
	if len(unmapped) != 0 {
		t.Fatalf("journey_map round trip left unmapped paths: %#v", unmapped)
	}
	definition, ok := flattened["journey_map_definition"].([]interface{})
	if !ok || len(definition) != 1 {
		t.Fatalf("journey_map was dispatched to the wrong schema: %#v", flattened)
	}
	request := definition[0].(map[string]interface{})["request"].([]interface{})[0].(map[string]interface{})
	query := request["query"].([]interface{})[0].(map[string]interface{})
	if query["conversion_type"] != "conversion" || query["counting_method"] != "uniques" {
		t.Fatalf("journey_map enums did not round trip: %#v", query)
	}
	prefixes, ok := query["expanded_prefix"].([]interface{})
	if !ok || len(prefixes) != 1 {
		t.Fatalf("expanded_prefixes did not flatten back to expanded_prefix: %#v", query)
	}
	groupBy := query["group_by"].([]interface{})[0].(map[string]interface{})
	if groupBy["source"] != "product_analytics_audience_filters.users" {
		t.Fatalf("group_by source did not round trip: %#v", groupBy)
	}
}
