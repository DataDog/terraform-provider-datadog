package test

import "testing"

const datadogDashboardV2JourneyMapConfig = `
resource "datadog_dashboard_v2" "journey_map_dashboard" {
  title       = "{{uniq}}"
  layout_type = "ordered"

  widget {
    journey_map_definition {
      title       = "Cart to checkout paths"
      title_size  = "16"
      title_align = "left"
      description = "Paths users take between the cart and the checkout."
      live_span   = "1w"

      request {
        request_type = "journey_map"

        query {
          data_source = "product_analytics_journey"

          search {
            node_objects = jsonencode({
              node_0 = {
                data_source = "product_analytics"
                search      = { query = "@type:view @view.name:/cart" }
              }
              node_1 = {
                data_source = "product_analytics"
                search      = { query = "@type:view @view.name:/checkout" }
              }
            })
            expression = "node_0 -> node_1"
          }

          target {
            start = "node_0"
            end   = "node_1"
          }

          conversion_type  = "conversion"
          counting_method  = "uniques"
          entries_per_step = 5
          event_filter     = "@type:view"

          expanded_prefix {
            events     = ["@view.name:/cart"]
            path_limit = 5
          }

          group_by {
            facet         = "@geo.country"
            value_filters = ["France"]
            source        = "product_analytics_audience_filters.users"
          }
        }
      }
    }
  }
}
`

var datadogDashboardV2JourneyMapAsserts = []string{
	"title = {{uniq}}",
	"layout_type = ordered",
	"widget.0.journey_map_definition.0.title = Cart to checkout paths",
	"widget.0.journey_map_definition.0.title_size = 16",
	"widget.0.journey_map_definition.0.title_align = left",
	"widget.0.journey_map_definition.0.description = Paths users take between the cart and the checkout.",
	"widget.0.journey_map_definition.0.live_span = 1w",
	"widget.0.journey_map_definition.0.request.0.request_type = journey_map",
	"widget.0.journey_map_definition.0.request.0.query.0.data_source = product_analytics_journey",
	"widget.0.journey_map_definition.0.request.0.query.0.search.0.expression = node_0 -> node_1",
	"widget.0.journey_map_definition.0.request.0.query.0.target.0.start = node_0",
	"widget.0.journey_map_definition.0.request.0.query.0.target.0.end = node_1",
	"widget.0.journey_map_definition.0.request.0.query.0.conversion_type = conversion",
	"widget.0.journey_map_definition.0.request.0.query.0.counting_method = uniques",
	"widget.0.journey_map_definition.0.request.0.query.0.entries_per_step = 5",
	"widget.0.journey_map_definition.0.request.0.query.0.event_filter = @type:view",
	"widget.0.journey_map_definition.0.request.0.query.0.expanded_prefix.0.events.0 = @view.name:/cart",
	"widget.0.journey_map_definition.0.request.0.query.0.expanded_prefix.0.path_limit = 5",
	"widget.0.journey_map_definition.0.request.0.query.0.group_by.0.facet = @geo.country",
	"widget.0.journey_map_definition.0.request.0.query.0.group_by.0.value_filters.0 = France",
	"widget.0.journey_map_definition.0.request.0.query.0.group_by.0.source = product_analytics_audience_filters.users",
}

func TestAccDatadogDashboardV2JourneyMap(t *testing.T) {
	config, name := datadogDashboardV2JourneyMapConfig, "datadog_dashboard_v2.journey_map_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2JourneyMap", config, name, datadogDashboardV2JourneyMapAsserts)
}

func TestAccDatadogDashboardV2JourneyMap_import(t *testing.T) {
	config, name := datadogDashboardV2JourneyMapConfig, "datadog_dashboard_v2.journey_map_dashboard"
	testAccDatadogDashboardV2WidgetUtilImport(t, "TestAccDatadogDashboardV2JourneyMap_import", config, name)
}
