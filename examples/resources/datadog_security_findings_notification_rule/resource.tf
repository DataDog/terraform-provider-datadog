resource "datadog_security_findings_notification_rule" "manual_rule" {
  name    = "My findings notification rule"
  enabled = true

  routing = {
    mode    = "manual"
    targets = ["@slack-test", "@john@example.com"]
  }

  rule = {
    finding_types = ["misconfiguration", "static_code_vulnerability"]
    query         = "@severity:critical env:prod"
  }

  aggregation = {
    window = 86400000
  }
}

# Dynamic routing: notifications go to the Slack or Teams channel of the team
# attached to the finding, with a fallback when no team matches. The
# aggregation window must be 0 with dynamic routing.
resource "datadog_security_findings_notification_rule" "dynamic_rule" {
  name = "My findings notification rule with dynamic routing"

  routing = {
    mode     = "dynamic"
    fallback = "@slack-fallback"
  }

  rule = {
    finding_types = ["host_and_container_vulnerability"]
    query         = "@risk.has_exploit_available:true @severity:critical"
  }

  aggregation = {
    window = 0
  }
}
