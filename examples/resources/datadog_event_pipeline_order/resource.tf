# The order must list every event pipeline in the organization exactly once,
# including read-only integration pipelines. Reference pipelines managed in
# Terraform by ID and list the others by their IDs.
resource "datadog_event_pipeline_order" "this" {
  name = "event_pipeline_order"
  pipelines = [
    datadog_event_pipeline.nagios.id,
    "integration-pipeline-id",
  ]
}
