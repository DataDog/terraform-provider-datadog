resource "datadog_security_monitoring_signal_grouping_strategy_configuration" "repeated_detection" {
  strategy_id = "repeated_detection"
  values      = jsonencode({ lookback = 86400 })
}
