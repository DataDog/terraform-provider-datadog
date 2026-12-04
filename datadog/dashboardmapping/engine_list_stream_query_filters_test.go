package dashboardmapping

import (
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
)

func TestListStreamQueryFiltersRoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		query map[string]interface{}
	}{
		{
			name: "issue_stream filters",
			query: map[string]interface{}{
				"data_source":      "issue_stream",
				"query_string":     "env:prod",
				"persona":          "backend",
				"assignee_uuids":   []interface{}{"00000000-0000-0000-0000-000000000001"},
				"states":           []interface{}{"OPEN", "ACKNOWLEDGED"},
				"suspected_causes": []interface{}{"code_exception"},
				"team_handles":     []interface{}{"team-a", "team-b"},
			},
		},
		{
			name: "logs_transaction_stream version",
			query: map[string]interface{}{
				"data_source":  "logs_transaction_stream",
				"query_string": "service:web",
				"version":      "sequential_query",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			widget := map[string]interface{}{
				"list_stream_definition": []interface{}{map[string]interface{}{
					"request": []interface{}{map[string]interface{}{
						"response_format": "event_list",
						"query":           []interface{}{tc.query},
					}},
				}},
			}

			built := BuildWidgetEngineJSONFromMap(widget)
			definition := built["definition"].(map[string]interface{})
			request := definition["requests"].([]interface{})[0].(map[string]interface{})
			query := request["query"].(map[string]interface{})

			// Flatten what the API sends back: decoded JSON, not the Go values Build made.
			flattened, _ := FlattenWidgetEngineJSON(apiRoundTrip(t, built))
			flatDefinition := flattened["list_stream_definition"].([]interface{})[0].(map[string]interface{})
			flatRequest := flatDefinition["request"].([]interface{})[0].(map[string]interface{})
			flatQuery := flatRequest["query"].([]interface{})[0].(map[string]interface{})

			for key, want := range tc.query {
				got, ok := query[key]
				if !ok {
					t.Fatalf("%s was not serialized: %#v", key, query)
				}
				if list, isList := want.([]interface{}); isList {
					if !reflect.DeepEqual(toStrings(got), toStrings(list)) {
						t.Fatalf("%s serialized as %#v, want %#v", key, got, want)
					}
					if !reflect.DeepEqual(toStrings(flatQuery[key]), toStrings(list)) {
						t.Fatalf("%s flattened as %#v, want %#v", key, flatQuery[key], want)
					}
					continue
				}
				if got != want {
					t.Fatalf("%s serialized as %#v, want %#v", key, got, want)
				}
				if flatQuery[key] != want {
					t.Fatalf("%s flattened as %#v, want %#v", key, flatQuery[key], want)
				}
			}

			for _, key := range []string{"persona", "version", "assignee_uuids", "states", "suspected_causes", "team_handles"} {
				if _, set := tc.query[key]; set {
					continue
				}
				if _, present := query[key]; present {
					t.Fatalf("unset %s should be omitted from JSON: %#v", key, query)
				}
			}
		})
	}
}

func TestListStreamQueryFiltersValidate(t *testing.T) {
	schemas := FieldSpecsToSDKv2Schema(listStreamQueryFields)
	for key, valid := range map[string]string{"persona": "browser", "version": "sequential_query"} {
		schema := schemas[key]
		if schema == nil || schema.ValidateDiagFunc == nil {
			t.Fatalf("%s enum validation was not registered", key)
		}
		if diags := schema.ValidateDiagFunc(valid, cty.Path{}); diags.HasError() {
			t.Fatalf("%s value %q was rejected: %#v", key, valid, diags)
		}
		if diags := schema.ValidateDiagFunc("not_a_value", cty.Path{}); !diags.HasError() {
			t.Fatalf("%s accepted an unknown value", key)
		}
	}
}

func toStrings(v interface{}) []string {
	var out []string
	switch list := v.(type) {
	case []interface{}:
		for _, item := range list {
			out = append(out, item.(string))
		}
	case []string:
		out = append(out, list...)
	}
	return out
}
