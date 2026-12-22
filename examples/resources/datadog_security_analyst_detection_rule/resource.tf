resource "datadog_security_analyst_detection_rule" "tor_activity" {
  rule_id = "xti-s5p-jrs"
  enabled = true
}
