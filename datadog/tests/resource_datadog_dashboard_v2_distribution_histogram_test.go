package test

import (
	"testing"
)

const datadogDashboardDistributionHistogramConfig = `
resource "datadog_dashboard_v2" "distribution_histogram_dashboard" {
    title       = "{{uniq}}"
    layout_type = "ordered"
    widget {
        distribution_definition {
            title = "CPU Usage Distribution"
            request {
                request_type = "histogram"
                histogram_query {
                    metric_query {
                        data_source = "metrics"
                        name        = "query1"
                        query       = "avg:container.cpu.usage.dist{*}"
                    }
                }
                style {
                    palette = "cool"
                }
            }
        }
    }
}
`

var datadogDashboardDistributionHistogramAsserts = []string{
	"title = {{uniq}}",
	"widget.0.distribution_definition.0.title = CPU Usage Distribution",
	"widget.0.distribution_definition.0.request.0.request_type = histogram",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.metric_query.0.data_source = metrics",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.metric_query.0.name = query1",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.metric_query.0.query = avg:container.cpu.usage.dist{*}",
	"widget.0.distribution_definition.0.request.0.style.0.palette = cool",
}

func TestAccDatadogDashboardV2DistributionHistogram(t *testing.T) {
	config, name := datadogDashboardDistributionHistogramConfig, "datadog_dashboard_v2.distribution_histogram_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2DistributionHistogram", config, name, datadogDashboardDistributionHistogramAsserts)
}

func TestAccDatadogDashboardV2DistributionHistogram_import(t *testing.T) {
	config, name := datadogDashboardDistributionHistogramConfig, "datadog_dashboard_v2.distribution_histogram_dashboard"
	testAccDatadogDashboardV2WidgetUtilImport(t, "TestAccDatadogDashboardV2DistributionHistogram_import", config, name)
}

// Histogram-mode distribution request using the event and APM resource stats
// variants of DistributionWidgetHistogramRequestQuery.
const datadogDashboardDistributionHistogramQueryVariantsConfig = `
resource "datadog_dashboard_v2" "distribution_histogram_query_variants_dashboard" {
    title       = "{{uniq}}"
    layout_type = "ordered"
    widget {
        distribution_definition {
            title = "Span Duration Distribution"
            request {
                request_type = "histogram"
                histogram_query {
                    event_query {
                        data_source = "spans"
                        name        = "query1"
                        compute {
                            aggregation = "count"
                        }
                        search {
                            query = "service:web-store"
                        }
                    }
                }
            }
        }
    }
    widget {
        distribution_definition {
            title = "Resource Latency Distribution"
            request {
                request_type = "histogram"
                histogram_query {
                    apm_resource_stats_query {
                        data_source = "apm_resource_stats"
                        name        = "query1"
                        env         = "prod"
                        service     = "web-store"
                        stat        = "latency_distribution"
                    }
                }
            }
        }
    }
}
`

var datadogDashboardDistributionHistogramQueryVariantsAsserts = []string{
	"title = {{uniq}}",
	"widget.0.distribution_definition.0.request.0.request_type = histogram",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.event_query.0.data_source = spans",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.event_query.0.name = query1",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.event_query.0.compute.0.aggregation = count",
	"widget.0.distribution_definition.0.request.0.histogram_query.0.event_query.0.search.0.query = service:web-store",
	"widget.1.distribution_definition.0.request.0.request_type = histogram",
	"widget.1.distribution_definition.0.request.0.histogram_query.0.apm_resource_stats_query.0.data_source = apm_resource_stats",
	"widget.1.distribution_definition.0.request.0.histogram_query.0.apm_resource_stats_query.0.env = prod",
	"widget.1.distribution_definition.0.request.0.histogram_query.0.apm_resource_stats_query.0.service = web-store",
	"widget.1.distribution_definition.0.request.0.histogram_query.0.apm_resource_stats_query.0.stat = latency_distribution",
}

func TestAccDatadogDashboardV2DistributionHistogramQueryVariants(t *testing.T) {
	config, name := datadogDashboardDistributionHistogramQueryVariantsConfig, "datadog_dashboard_v2.distribution_histogram_query_variants_dashboard"
	testAccDatadogDashboardV2WidgetUtil(t, "TestAccDatadogDashboardV2DistributionHistogramQueryVariants", config, name, datadogDashboardDistributionHistogramQueryVariantsAsserts)
}
