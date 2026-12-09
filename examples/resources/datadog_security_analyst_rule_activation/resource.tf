data "datadog_security_analyst_rule_activations" "available" {
  filter_compatible = true
  page_number       = 0
  page_size         = 50
}

resource "datadog_security_analyst_rule_activation" "example" {
  rule_id = "020-008-4aa"
  enabled = true
}
