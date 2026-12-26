resource "datadog_dashboard" "infrastructure" {
  title       = "Infrastructure"
  layout_type = "ordered"

  template_variable {
    name     = "env"
    prefix   = "env"
    defaults = ["prod"]
  }

  widget {
    timeseries_definition {
      title = "CPU usage"
      request {
        formula {
          formula_expression = "cpu"
        }
        query {
          metric_query {
            name  = "cpu"
            query = "avg:system.cpu.user{$env} by {host}"
          }
        }
      }
    }
  }
}

# Send the dashboard every Monday at 9:00 in New York
resource "datadog_report_schedule" "weekly" {
  resource_id   = datadog_dashboard.infrastructure.id
  resource_type = "dashboard"

  title       = "Weekly infrastructure report"
  description = "CPU usage of the production hosts"
  recipients = [
    "user@example.com",
    "slack:T01234567.C01234567.alerts",
  ]

  rrule     = "DTSTART;TZID=America/New_York:20260601T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO;BYHOUR=9;BYMINUTE=0"
  timezone  = "America/New_York"
  timeframe = "1w"

  template_variables = [
    {
      name   = "env"
      values = ["prod"]
    },
  ]
}
