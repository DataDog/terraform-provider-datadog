# Enable historical metrics ingestion for an existing custom gauge with no tag configuration.
resource "datadog_historical_metrics_configuration" "queue_depth" {
  name = "custom.orders.queue_depth"
}
