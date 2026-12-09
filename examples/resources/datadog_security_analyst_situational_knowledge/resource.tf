resource "datadog_security_analyst_situational_knowledge" "ci_scanner" {
  title                 = "Expected CI scanner traffic"
  content               = "Nightly vulnerability scans originate from 198.51.100.10/32 and are expected."
  applicable_datasource = "cloudtrail"
  status                = "enabled"
  tags                  = ["env:prod", "service:ci"]
}
