package dashboardmapping

import (
	"testing"
)

// TestDistributionHistogramQueryRoundTrip covers the singular `requests.query`
// of a histogram-mode DistributionWidgetRequest (OpenAPI
// DistributionWidgetHistogramRequestQuery), surfaced in HCL as the
// `histogram_query` block. One case per oneOf variant.
func TestDistributionHistogramQueryRoundTrip(t *testing.T) {
	cases := []struct {
		name       string
		queryKey   string
		query      map[string]interface{}
		dataSource string
	}{
		{
			name:     "metric_query",
			queryKey: "metric_query",
			query: map[string]interface{}{
				"data_source": "metrics",
				"name":        "query1",
				"query":       "histogram:trace.Load{*}",
			},
			dataSource: "metrics",
		},
		{
			name:     "event_query",
			queryKey: "event_query",
			query: map[string]interface{}{
				"data_source": "spans",
				"name":        "query1",
				"compute": []interface{}{map[string]interface{}{
					"aggregation": "count",
				}},
				"search": []interface{}{map[string]interface{}{
					"query": "service:web",
				}},
			},
			dataSource: "spans",
		},
		{
			name:     "apm_resource_stats_query",
			queryKey: "apm_resource_stats_query",
			query: map[string]interface{}{
				"data_source": "apm_resource_stats",
				"name":        "query1",
				"env":         "prod",
				"service":     "web",
				"stat":        "latency_distribution",
			},
			dataSource: "apm_resource_stats",
		},
		{
			name:     "apm_metrics_query",
			queryKey: "apm_metrics_query",
			query: map[string]interface{}{
				"data_source": "apm_metrics",
				"name":        "query1",
				"service":     "web",
				"stat":        "latency_distribution",
			},
			dataSource: "apm_metrics",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			widget := map[string]interface{}{
				"distribution_definition": []interface{}{map[string]interface{}{
					"request": []interface{}{map[string]interface{}{
						"request_type": "histogram",
						"histogram_query": []interface{}{map[string]interface{}{
							tc.queryKey: []interface{}{tc.query},
						}},
						"style": []interface{}{map[string]interface{}{
							"palette": "cool",
						}},
					}},
				}},
			}

			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			request := definition["requests"].([]interface{})[0].(map[string]interface{})
			if request["request_type"] != "histogram" {
				t.Fatalf("request_type was not serialized: %#v", request)
			}
			if _, ok := request["queries"]; ok {
				t.Fatalf("histogram request should not carry plural queries: %#v", request)
			}
			if _, ok := request["response_format"]; ok {
				t.Fatalf("histogram request should not carry response_format: %#v", request)
			}
			query, ok := request["query"].(map[string]interface{})
			if !ok {
				t.Fatalf("singular query was not serialized: %#v", request)
			}
			if query["data_source"] != tc.dataSource || query["name"] != "query1" {
				t.Fatalf("query was not serialized correctly: %#v", query)
			}
			style := request["style"].(map[string]interface{})
			if style["palette"] != "cool" {
				t.Fatalf("style was not preserved: %#v", request)
			}

			flattened, _ := FlattenWidgetEngineJSON(built)
			flatDefinition := flattened["distribution_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			if flatRequest["request_type"] != "histogram" {
				t.Fatalf("request_type was not restored: %#v", flatRequest)
			}
			histogramQuery, ok := flatRequest["histogram_query"].([]interface{})
			if !ok || len(histogramQuery) != 1 {
				t.Fatalf("histogram_query was not restored: %#v", flatRequest)
			}
			inner, ok := histogramQuery[0].(map[string]interface{})[tc.queryKey].([]interface{})
			if !ok || len(inner) != 1 {
				t.Fatalf("%s was not restored: %#v", tc.queryKey, histogramQuery[0])
			}
			restored := inner[0].(map[string]interface{})
			if restored["data_source"] != tc.dataSource || restored["name"] != "query1" {
				t.Fatalf("%s fields were not restored: %#v", tc.queryKey, restored)
			}
		})
	}
}
