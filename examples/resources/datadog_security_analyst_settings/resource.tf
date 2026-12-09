# Adopt existing organization settings (Terraform 1.5+).
import {
  to = datadog_security_analyst_settings.this
  id = "settings"
}

resource "datadog_security_analyst_settings" "this" {
  activated              = true
  min_severity           = 2
  filter_query           = "env:prod"
  benign_noise_threshold = 5
  min_filtered_pct       = 50
}
