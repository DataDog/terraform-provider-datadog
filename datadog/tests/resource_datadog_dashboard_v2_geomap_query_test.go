package test

import "testing"

const datadogDashboardV2GeomapQueryConfig = `
resource "datadog_dashboard_v2" "geomap_query_dashboard" {
    title       = "{{uniq}}"
    description = "Created using the Datadog provider in Terraform"
    layout_type = "ordered"
    widget {
        geomap_definition {
            title = "User sessions by location"
            request {
                response_format = "event_list"
                list_stream_query {
                    data_source  = "rum_stream"
                    query_string = "@type:session @session.type:user"
                    sort {
                        column = "timestamp"
                        order  = "asc"
                    }
                }
            }
            style {
                palette      = "hostmap_blues"
                palette_flip = false
            }
            view {
                focus = "WORLD"
            }
        }
    }
}
`

var datadogDashboardV2GeomapQueryAsserts = []string{
	"title = {{uniq}}",
	"layout_type = ordered",
	"widget.0.geomap_definition.0.title = User sessions by location",
	"widget.0.geomap_definition.0.request.0.response_format = event_list",
	"widget.0.geomap_definition.0.request.0.list_stream_query.0.data_source = rum_stream",
	"widget.0.geomap_definition.0.request.0.list_stream_query.0.query_string = @type:session @session.type:user",
	"widget.0.geomap_definition.0.request.0.list_stream_query.0.sort.0.column = timestamp",
	"widget.0.geomap_definition.0.request.0.list_stream_query.0.sort.0.order = asc",
	"widget.0.geomap_definition.0.request.0.query.# = 0",
	"widget.0.geomap_definition.0.style.0.palette = hostmap_blues",
	"widget.0.geomap_definition.0.style.0.palette_flip = false",
	"widget.0.geomap_definition.0.view.0.focus = WORLD",
}

func TestAccDatadogDashboardV2GeomapQuery(t *testing.T) {
	testAccDatadogDashboardV2WidgetUtil(t, t.Name(), datadogDashboardV2GeomapQueryConfig, "datadog_dashboard_v2.geomap_query_dashboard", datadogDashboardV2GeomapQueryAsserts)
}

func TestAccDatadogDashboardV2GeomapQuery_import(t *testing.T) {
	testAccDatadogDashboardV2WidgetUtilImport(t, t.Name(), datadogDashboardV2GeomapQueryConfig, "datadog_dashboard_v2.geomap_query_dashboard")
}
