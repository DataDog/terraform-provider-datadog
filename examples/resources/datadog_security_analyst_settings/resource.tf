resource "datadog_security_analyst_settings" "this" {
  minimum_severity = "high"
  query_filter     = "source:cloudtrail -team:sandbox"
}
