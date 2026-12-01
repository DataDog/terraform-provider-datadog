# There must be at most one datadog_event_pipeline_order resource. Importing it, or creating it,
# reads or replaces the organization's existing event pipeline order.
terraform import datadog_event_pipeline_order.this "event_pipeline_order"
