resource "datadog_security_analyst_global_knowledge" "this" {
  content = <<-EOT
    Production AWS accounts are tagged env:prod. Treat activity in them as high impact.
    The security team triages alerts in the #security-alerts Slack channel.
  EOT
}
