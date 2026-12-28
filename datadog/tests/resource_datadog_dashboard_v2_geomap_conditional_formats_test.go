package test

import (
	"testing"
)

// datadogDashboardV2GeomapConditionalFormatsConfig sets `conditional_formats`
// on a geomap request. The legacy datadog_dashboard resource doesn't have this field.
const datadogDashboardV2GeomapConditionalFormatsConfig = `
resource "datadog_dashboard_v2" "geomap_conditional_formats_dashboard" {
	title       = "{{uniq}}"
	description = "Created using the Datadog provider in Terraform"
	layout_type = "ordered"

	widget {
		geomap_definition {
			request {
				q = "avg:system.load.1{*} by {country}"
				conditional_formats {
					comparator = "<"
					value      = 2
					palette    = "white_on_green"
				}
				conditional_formats {
					comparator = ">="
					value      = 2
					palette    = "white_on_red"
					hide_value = true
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

var datadogDashboardV2GeomapConditionalFormatsAsserts = []string{
	"title = {{uniq}}",
	"description = Created using the Datadog provider in Terraform",
	"layout_type = ordered",
	"widget.0.geomap_definition.0.request.0.q = avg:system.load.1{*} by {country}",
	"widget.0.geomap_definition.0.request.0.conditional_formats.# = 2",
	"widget.0.geomap_definition.0.request.0.conditional_formats.0.comparator = <",
	"widget.0.geomap_definition.0.request.0.conditional_formats.0.value = 2",
	"widget.0.geomap_definition.0.request.0.conditional_formats.0.palette = white_on_green",
	"widget.0.geomap_definition.0.request.0.conditional_formats.0.hide_value = false",
	"widget.0.geomap_definition.0.request.0.conditional_formats.1.comparator = >=",
	"widget.0.geomap_definition.0.request.0.conditional_formats.1.value = 2",
	"widget.0.geomap_definition.0.request.0.conditional_formats.1.palette = white_on_red",
	"widget.0.geomap_definition.0.request.0.conditional_formats.1.hide_value = true",
	"widget.0.geomap_definition.0.style.0.palette = hostmap_blues",
	"widget.0.geomap_definition.0.style.0.palette_flip = false",
	"widget.0.geomap_definition.0.view.0.focus = WORLD",
}

func TestAccDatadogDashboardV2GeomapConditionalFormats(t *testing.T) {
	config, name := datadogDashboardV2GeomapConditionalFormatsConfig, "datadog_dashboard_v2.geomap_conditional_formats_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2GeomapConditionalFormats", config, name, datadogDashboardV2GeomapConditionalFormatsAsserts)
}

func TestAccDatadogDashboardV2GeomapConditionalFormats_import(t *testing.T) {
	config, name := datadogDashboardV2GeomapConditionalFormatsConfig, "datadog_dashboard_v2.geomap_conditional_formats_dashboard"
	testAccDatadogDashboardV2WidgetUtilImport(t, "TestAccDatadogDashboardV2GeomapConditionalFormats_import", config, name)
}
