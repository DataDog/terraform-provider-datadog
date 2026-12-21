resource "datadog_on_call_schedule" "max_responders" {
  name      = "MAX_RESPONDERS_SCHEDULE_NAME"
  time_zone = "UTC"
  # MAX_RESPONDERS_ATTRIBUTE
  layer {
    effective_date = "2025-01-01T00:00:00Z"
    interval {
      days = 1
    }
    rotation_start = "2025-01-01T00:00:00Z"
    users          = [null]
    name           = "Layer A"
  }
  layer {
    effective_date = "2025-01-01T00:00:00Z"
    interval {
      days = 2
    }
    rotation_start = "2025-01-01T00:00:00Z"
    users          = [null]
    name           = "Layer B"
  }
}
