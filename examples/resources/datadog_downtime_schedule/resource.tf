
# Create new downtime_schedule resource


resource "datadog_downtime_schedule" "downtime_schedule_example" {
  scope = "env:us9-prod7 AND team:test123"
  monitor_identifier {
    monitor_tags = ["test:123", "data:test"]
  }
  recurring_schedule {
    recurrence {
      duration = "1h"
      rrule    = "FREQ=DAILY;INTERVAL=1"
      start    = "2050-01-02T03:04:05"
    }
    timezone = "America/New_York"
  }
  display_timezone                 = "America/New_York"
  message                          = "Message about the downtime"
  mute_first_recovery_notification = true
  notify_end_states                = ["alert", "warn"]
  notify_end_types                 = ["canceled", "expired"]
}

# Run the downtime as a specific user (requires the downtimes-dac-preview preview).
# Only service accounts can set a user other than themselves.
resource "datadog_downtime_schedule" "downtime_schedule_run_as_example" {
  scope = "env:us9-prod7"
  monitor_identifier {
    monitor_tags = ["test:123"]
  }
  one_time_schedule {
    start = "2050-01-02T03:04:05Z"
  }
  run_as = "00000000-0000-0000-0000-000000000000"
}
