resource "datadog_security_analyst_guidance" "iam_escalation" {
  name    = "IAM privilege escalation playbook"
  content = "Check CloudTrail for recent AssumeRole chains and verify whether a break-glass ticket exists."
  status  = "enabled"
  tags    = ["source:cloudtrail", "env:prod"]
}
