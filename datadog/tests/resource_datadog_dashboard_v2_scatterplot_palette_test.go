package test

import "testing"

const datadogDashboardV2ScatterplotPaletteConfig = `
resource "datadog_dashboard_v2" "scatterplot_palette_dashboard" {
  title       = "{{uniq}}"
  description = "Created using the Datadog provider in Terraform"
  layout_type = "ordered"

  widget {
    scatterplot_definition {
      title           = "CPU vs memory by service"
      color_by_groups = ["service"]
      palette         = "datadog16"
      request {
        x {
          q          = "avg:system.cpu.user{*} by {service}"
          aggregator = "avg"
        }
        y {
          q          = "avg:system.mem.used{*} by {service}"
          aggregator = "avg"
        }
      }
    }
  }
}
`

var datadogDashboardV2ScatterplotPaletteAsserts = []string{
	"title = {{uniq}}",
	"widget.0.scatterplot_definition.0.title = CPU vs memory by service",
	"widget.0.scatterplot_definition.0.color_by_groups.0 = service",
	"widget.0.scatterplot_definition.0.palette = datadog16",
}

func TestAccDatadogDashboardV2ScatterplotPalette(t *testing.T) {
	config, name := datadogDashboardV2ScatterplotPaletteConfig, "datadog_dashboard_v2.scatterplot_palette_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2ScatterplotPalette", config, name, datadogDashboardV2ScatterplotPaletteAsserts)
}
