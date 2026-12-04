package test

import "testing"

const datadogDashboardV2ListStreamQueryFiltersConfig = `
resource "datadog_dashboard_v2" "list_stream_query_filters_dashboard" {
  title       = "{{uniq}}"
  description = "Created using the Datadog provider in Terraform"
  layout_type = "ordered"

  widget {
    list_stream_definition {
      title = "Backend issues"
      request {
        response_format = "event_list"
        query {
          data_source      = "issue_stream"
          query_string     = "env:prod"
          persona          = "backend"
          states           = ["OPEN", "ACKNOWLEDGED"]
          team_handles     = ["dashboards-team"]
          suspected_causes = ["code_exception"]
          assignee_uuids   = ["00000000-0000-0000-0000-000000000001"]
        }
        columns {
          field = "details"
          width = "auto"
        }
      }
    }
  }

  widget {
    list_stream_definition {
      title = "Transactions"
      request {
        response_format = "event_list"
        query {
          data_source  = "logs_transaction_stream"
          query_string = "service:web"
          version      = "sequential_query"
        }
        columns {
          field = "timestamp"
          width = "auto"
        }
      }
    }
  }
}
`

var datadogDashboardV2ListStreamQueryFiltersAsserts = []string{
	"title = {{uniq}}",
	"widget.0.list_stream_definition.0.request.0.query.0.data_source = issue_stream",
	"widget.0.list_stream_definition.0.request.0.query.0.persona = backend",
	"widget.0.list_stream_definition.0.request.0.query.0.states.# = 2",
	"widget.0.list_stream_definition.0.request.0.query.0.states.0 = OPEN",
	"widget.0.list_stream_definition.0.request.0.query.0.states.1 = ACKNOWLEDGED",
	"widget.0.list_stream_definition.0.request.0.query.0.team_handles.0 = dashboards-team",
	"widget.0.list_stream_definition.0.request.0.query.0.suspected_causes.0 = code_exception",
	"widget.0.list_stream_definition.0.request.0.query.0.assignee_uuids.0 = 00000000-0000-0000-0000-000000000001",
	"widget.1.list_stream_definition.0.request.0.query.0.data_source = logs_transaction_stream",
	"widget.1.list_stream_definition.0.request.0.query.0.version = sequential_query",
}

func TestAccDatadogDashboardV2ListStreamQueryFilters(t *testing.T) {
	config, name := datadogDashboardV2ListStreamQueryFiltersConfig, "datadog_dashboard_v2.list_stream_query_filters_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2ListStreamQueryFilters", config, name, datadogDashboardV2ListStreamQueryFiltersAsserts)
}
