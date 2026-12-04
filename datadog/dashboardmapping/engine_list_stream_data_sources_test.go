package dashboardmapping

import (
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
)

func TestListStreamDataSourcesValidate(t *testing.T) {
	schema := FieldSpecsToSDKv2Schema(listStreamQueryFields)["data_source"]
	if schema.ValidateDiagFunc == nil {
		t.Fatal("list stream data source enum validation was not registered")
	}

	for _, dataSource := range []string{
		"security_runtime_stream",
		"security_signals_stream",
		"incidents_stream",
		"case_stream",
	} {
		if diags := schema.ValidateDiagFunc(dataSource, cty.Path{}); diags.HasError() {
			t.Fatalf("list stream data source %q was rejected: %#v", dataSource, diags)
		}
	}

	if diags := schema.ValidateDiagFunc("unknown_stream", cty.Path{}); !diags.HasError() {
		t.Fatal("unknown list stream data source was accepted")
	}
}

func TestListStreamDataSourcesRoundTrip(t *testing.T) {
	for _, dataSource := range []string{
		"security_runtime_stream",
		"security_signals_stream",
		"incidents_stream",
		"case_stream",
	} {
		t.Run(dataSource, func(t *testing.T) {
			widget := map[string]interface{}{
				"list_stream_definition": []interface{}{map[string]interface{}{
					"request": []interface{}{map[string]interface{}{
						"response_format": "event_list",
						"query": []interface{}{map[string]interface{}{
							"data_source":  dataSource,
							"query_string": "env:prod",
						}},
					}},
				}},
			}

			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			request := definition["requests"].([]interface{})[0].(map[string]interface{})
			query := request["query"].(map[string]interface{})
			if query["data_source"] != dataSource {
				t.Fatalf("list stream data source was not serialized: %#v", query)
			}

			flattened, _ := FlattenWidgetEngineJSON(built)
			flatDefinition := flattened["list_stream_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			flatQuery := flatRequest["query"].([]interface{})[0].(map[string]interface{})
			if flatQuery["data_source"] != dataSource {
				t.Fatalf("list stream data source was not restored during flatten: %#v", flatQuery)
			}
		})
	}
}

func TestListStreamQueryFieldsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		field      string
		dataSource string
		config     interface{}
		want       interface{}
	}{
		{"assignee_uuids", "issue_stream", []interface{}{"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"}, []string{"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"}},
		{"persona", "issue_stream", "backend", "backend"},
		{"states", "issue_stream", []interface{}{"OPEN", "ACKNOWLEDGED"}, []string{"OPEN", "ACKNOWLEDGED"}},
		{"suspected_causes", "issue_stream", []interface{}{"deployment", "code_change"}, []string{"deployment", "code_change"}},
		{"team_handles", "issue_stream", []interface{}{"backend", "platform"}, []string{"backend", "platform"}},
		{"version", "logs_transaction_stream", "sequential_query", "sequential_query"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			for _, configured := range []bool{false, true} {
				query := map[string]interface{}{
					"data_source":  tc.dataSource,
					"query_string": "env:prod",
				}
				if configured {
					query[tc.field] = tc.config
				}
				widget := map[string]interface{}{
					"list_stream_definition": []interface{}{map[string]interface{}{
						"request": []interface{}{map[string]interface{}{
							"response_format": "event_list",
							"query":           []interface{}{query},
							"columns": []interface{}{map[string]interface{}{
								"field": "details",
								"width": "auto",
							}},
						}},
					}},
				}

				built := BuildWidgetEngineJSONFromMap(widget)
				definition := built["definition"].(map[string]interface{})
				request := definition["requests"].([]interface{})[0].(map[string]interface{})
				builtQuery := request["query"].(map[string]interface{})
				var want interface{}
				if configured {
					want = tc.want
				}
				if got, exists := builtQuery[tc.field]; exists != configured || !reflect.DeepEqual(got, want) {
					t.Fatalf("built %s (configured=%t) = %#v, want %#v", tc.field, configured, got, want)
				}

				flattened, dropped := FlattenWidgetEngineJSON(apiRoundTrip(t, built))
				if len(dropped) != 0 {
					t.Fatalf("flatten dropped JSON paths: %v", dropped)
				}
				flatDefinition := flattened["list_stream_definition"].([]interface{})[0].(map[string]interface{})
				flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
				flatQuery := flatRequest["query"].([]interface{})[0].(map[string]interface{})
				if got, exists := flatQuery[tc.field]; exists != configured || !reflect.DeepEqual(got, want) {
					t.Fatalf("flattened %s (configured=%t) = %#v, want %#v", tc.field, configured, got, want)
				}
			}
		})
	}
}
