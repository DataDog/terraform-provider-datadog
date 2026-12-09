package test

import (
	"testing"
)

// datadogDashboardV2GeomapColumnsConfig sets `column` on a geomap request.
// The legacy datadog_dashboard resource doesn't have this field.
const datadogDashboardV2GeomapColumnsConfig = `
resource "datadog_dashboard_v2" "geomap_columns_dashboard" {
	title       = "{{uniq}}"
	description = "Created using the Datadog provider in Terraform"
	layout_type = "ordered"

	widget {
		geomap_definition {
			request {
				q = "avg:system.load.1{*}"
				column {
					field = "timestamp"
					width = "compact"
				}
				column {
					field = "content"
					width = "full"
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

var datadogDashboardV2GeomapColumnsAsserts = []string{
	"title = {{uniq}}",
	"description = Created using the Datadog provider in Terraform",
	"layout_type = ordered",
	"widget.0.geomap_definition.0.request.0.q = avg:system.load.1{*}",
	"widget.0.geomap_definition.0.request.0.column.# = 2",
	"widget.0.geomap_definition.0.request.0.column.0.field = timestamp",
	"widget.0.geomap_definition.0.request.0.column.0.width = compact",
	"widget.0.geomap_definition.0.request.0.column.1.field = content",
	"widget.0.geomap_definition.0.request.0.column.1.width = full",
	"widget.0.geomap_definition.0.style.0.palette = hostmap_blues",
	"widget.0.geomap_definition.0.style.0.palette_flip = false",
	"widget.0.geomap_definition.0.view.0.focus = WORLD",
}

func TestAccDatadogDashboardV2GeomapColumns(t *testing.T) {
	config, name := datadogDashboardV2GeomapColumnsConfig, "datadog_dashboard_v2.geomap_columns_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2GeomapColumns", config, name, datadogDashboardV2GeomapColumnsAsserts)
}

func TestAccDatadogDashboardV2GeomapColumns_import(t *testing.T) {
	config, name := datadogDashboardV2GeomapColumnsConfig, "datadog_dashboard_v2.geomap_columns_dashboard"
	testAccDatadogDashboardV2WidgetUtilImport(t, "TestAccDatadogDashboardV2GeomapColumns_import", config, name)
}
