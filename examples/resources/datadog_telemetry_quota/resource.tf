# Cap daily log ingestion at 1 billion events. Notify at 80% and 100% of the limit,
# sample 50% of events above 100%, and drop everything above 120%.
resource "datadog_telemetry_quota" "logs_daily" {
  origin      = "logs"
  granularity = "daily"
  name        = "Daily log ingestion quota"
  limit       = 1000000000

  sampling_rate      = 50
  sampling_threshold = 100
  dropping_threshold = 120

  notification_thresholds = [
    {
      threshold = 80
      targets   = ["@user@example.com"]
    },
    {
      threshold = 100
      targets   = ["@user@example.com", "@slack-quota-alerts"]
    },
  ]
}
