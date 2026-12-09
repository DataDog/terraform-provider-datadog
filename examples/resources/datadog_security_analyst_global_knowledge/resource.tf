# Adopt an existing organization global knowledge document (Terraform 1.5+).
import {
  to = datadog_security_analyst_global_knowledge.this
  id = "global"
}

resource "datadog_security_analyst_global_knowledge" "this" {
  content = <<-EOT
    # Security Investigation Context
    - Production AWS accounts are tagged with `env:prod`.
    - Break-glass role `arn:aws:iam::123456789012:role/BreakGlassAdmin` requires an active incident ticket.
  EOT
}
