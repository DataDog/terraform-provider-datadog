resource "datadog_security_monitoring_signal_grouping_strategy" "same_user" {
  name        = "Same user on one IP or host"
  description = "Groups security signals about the same user on the same IP address or host."
  spec = {
    triggering_query = "@workflow.rule.type:log_detection"
    related_query    = "*"
    related_lookback = 86400
    condition        = "user AND (ip OR host)"
    key_parts = [
      { name = "user", source_attributes = ["@usr.id"] },
      { name = "ip", source_attributes = ["@network.client.ip"] },
      { name = "host", source_attributes = ["host"] },
    ]
  }
}
