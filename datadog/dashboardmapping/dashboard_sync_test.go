package dashboardmapping

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDashboardSyncOptionalFieldsRoundTrip(t *testing.T) {
	tests := []struct {
		name   string
		fields []FieldSpec
		config map[string]interface{}
		json   map[string]interface{}
	}{
		{
			name:   "distribution custom links",
			fields: DistributionWidgetSpec.Fields,
			config: map[string]interface{}{"custom_link": []interface{}{map[string]interface{}{
				"label": "Runbook", "link": "https://example.com/runbook",
			}}},
			json: map[string]interface{}{"custom_links": []interface{}{map[string]interface{}{
				"label": "Runbook", "link": "https://example.com/runbook",
			}}},
		},
		{
			name:   "scatterplot palette",
			fields: ScatterplotWidgetSpec.Fields,
			config: map[string]interface{}{"palette": "datadog16"},
			json:   map[string]interface{}{"palette": "datadog16"},
		},
		{
			name:   "list stream filters",
			fields: listStreamQueryFields,
			config: map[string]interface{}{
				"assignee_uuids":   []interface{}{"00000000-0000-0000-0000-000000000001"},
				"persona":          "backend",
				"states":           []interface{}{"OPEN", "ACKNOWLEDGED"},
				"suspected_causes": []interface{}{"code"},
				"team_handles":     []interface{}{"backend"},
				"version":          "sequential_query",
			},
			json: map[string]interface{}{
				"assignee_uuids":   []interface{}{"00000000-0000-0000-0000-000000000001"},
				"persona":          "backend",
				"states":           []interface{}{"OPEN", "ACKNOWLEDGED"},
				"suspected_causes": []interface{}{"code"},
				"team_handles":     []interface{}{"backend"},
				"version":          "sequential_query",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			built := BuildEngineJSONFromMap(tt.config, tt.fields)
			wire, err := json.Marshal(built)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(wire, &built); err != nil {
				t.Fatal(err)
			}
			for key, want := range tt.json {
				if !reflect.DeepEqual(built[key], want) {
					t.Errorf("JSON %s = %#v, want %#v", key, built[key], want)
				}
			}
			flat := FlattenEngineJSON(tt.fields, built)
			wire, err = json.Marshal(flat)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(wire, &flat); err != nil {
				t.Fatal(err)
			}
			for key, want := range tt.config {
				if !reflect.DeepEqual(flat[key], want) {
					t.Errorf("state %s = %#v, want %#v", key, flat[key], want)
				}
			}
			omitted := BuildEngineJSONFromMap(map[string]interface{}{}, tt.fields)
			for key := range tt.json {
				if _, ok := omitted[key]; ok {
					t.Errorf("unset optional field %s was sent: %#v", key, omitted[key])
				}
			}
		})
	}
}

// The gap finder reports DistributionWidgetHistogramRequestQuery as missing
// because the existing histogram_query block is mapped by post-processing.
func TestDistributionHistogramQueryVariantsRoundTrip(t *testing.T) {
	queries := map[string]map[string]interface{}{
		"metric_query": {"data_source": "metrics", "name": "query1", "query": "histogram:trace.Load{*}"},
		"event_query": {
			"data_source": "logs", "name": "query1",
			"compute": []interface{}{map[string]interface{}{"aggregation": "count"}},
		},
		"apm_resource_stats_query": {"data_source": "apm_resource_stats", "name": "query1", "stat": "hits", "service": "web-store", "env": "prod"},
		"apm_metrics_query":        {"data_source": "apm_metrics", "name": "query1", "stat": "latency_distribution", "service": "web-store"},
	}
	for variant, query := range queries {
		t.Run(variant, func(t *testing.T) {
			widget := map[string]interface{}{
				"distribution_definition": []interface{}{map[string]interface{}{
					"request": []interface{}{map[string]interface{}{
						"request_type": "histogram",
						"histogram_query": []interface{}{map[string]interface{}{
							variant: []interface{}{query},
						}},
					}},
				}},
			}
			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			request := definition["requests"].([]interface{})[0].(map[string]interface{})
			if request["request_type"] != "histogram" {
				t.Fatalf("histogram request type lost: %#v", request)
			}
			if _, ok := request["queries"]; ok {
				t.Fatalf("histogram used plural queries: %#v", request)
			}
			jsonQuery := request["query"].(map[string]interface{})
			for key, want := range query {
				if key == "compute" {
					want = want.([]interface{})[0]
				}
				if !reflect.DeepEqual(jsonQuery[key], want) {
					t.Errorf("query JSON %s = %#v, want %#v", key, jsonQuery[key], want)
				}
			}
			flat, _ := FlattenWidgetEngineJSON(built)
			flatDefinition := flat["distribution_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			histogram := flatRequest["histogram_query"].([]interface{})[0].(map[string]interface{})
			flatQuery := histogram[variant].([]interface{})[0].(map[string]interface{})
			for key, want := range query {
				if !reflect.DeepEqual(flatQuery[key], want) {
					t.Errorf("query state %s = %#v, want %#v", key, flatQuery[key], want)
				}
			}
		})
	}
}
