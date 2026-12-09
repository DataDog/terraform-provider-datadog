# Adopt the existing organization outreach policy (Terraform 1.5+).
import {
  to = datadog_security_analyst_outreach_policy.this
  id = "outreach_policy"
}

resource "datadog_security_analyst_outreach_policy" "this" {
  mode            = "manual"
  allowed_domains = ["example.com"]
  enabled_rules   = ["def-000-o5b"]
}
