package test

import (
	"testing"
)

// Geomap requests in datadog_dashboard_v2 declare a `sort` block (OpenAPI
// GeomapWidgetRequest.sort). The field is built and flattened by the formula
// request helpers (geomap falls through to scalarFormulaRequestConfig); this test
// exercises the round-trip against a recorded cassette. The legacy geomap test
// (TestAccDatadogDashboardGeomapFormula) uses datadog_dashboard, which has no
// `sort` on geomap requests.

const datadogDashboardV2GeomapSortConfig = `
resource "datadog_dashboard_v2" "geomap_sort_dashboard" {
    title       = "{{uniq}}"
    description = "Created using the Datadog provider in Terraform"
    layout_type = "ordered"
    widget {
        geomap_definition {
            title = "CPU by datacenter"
            request {
                formula {
                    formula_expression = "query1"
                }
                query {
                    metric_query {
                        data_source = "metrics"
                        name        = "query1"
                        query       = "avg:system.cpu.user{*} by {datacenter}"
                        aggregator  = "avg"
                    }
                }
                sort {
                    count = 15
                    order_by {
                        formula_sort {
                            index = 0
                            order = "asc"
                        }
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

var datadogDashboardV2GeomapSortAsserts = []string{
	"title = {{uniq}}",
	"layout_type = ordered",
	"widget.0.geomap_definition.0.title = CPU by datacenter",
	"widget.0.geomap_definition.0.request.0.formula.0.formula_expression = query1",
	"widget.0.geomap_definition.0.request.0.query.0.metric_query.0.data_source = metrics",
	"widget.0.geomap_definition.0.request.0.query.0.metric_query.0.name = query1",
	"widget.0.geomap_definition.0.request.0.query.0.metric_query.0.query = avg:system.cpu.user{*} by {datacenter}",
	"widget.0.geomap_definition.0.request.0.query.0.metric_query.0.aggregator = avg",
	"widget.0.geomap_definition.0.request.0.sort.# = 1",
	"widget.0.geomap_definition.0.request.0.sort.0.count = 15",
	"widget.0.geomap_definition.0.request.0.sort.0.order_by.# = 1",
	"widget.0.geomap_definition.0.request.0.sort.0.order_by.0.formula_sort.0.index = 0",
	"widget.0.geomap_definition.0.request.0.sort.0.order_by.0.formula_sort.0.order = asc",
	"widget.0.geomap_definition.0.style.0.palette = hostmap_blues",
	"widget.0.geomap_definition.0.style.0.palette_flip = false",
	"widget.0.geomap_definition.0.view.0.focus = WORLD",
}

func TestAccDatadogDashboardV2GeomapSort(t *testing.T) {
	config, name := datadogDashboardV2GeomapSortConfig, "datadog_dashboard_v2.geomap_sort_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2GeomapSort", config, name, datadogDashboardV2GeomapSortAsserts)
}

func TestAccDatadogDashboardV2GeomapSort_import(t *testing.T) {
	config, name := datadogDashboardV2GeomapSortConfig, "datadog_dashboard_v2.geomap_sort_dashboard"
	testAccDatadogDashboardV2WidgetUtilImport(t, "TestAccDatadogDashboardV2GeomapSort_import", config, name)
}
