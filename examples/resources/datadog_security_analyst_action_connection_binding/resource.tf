resource "datadog_security_analyst_action_connection_binding" "urlscan" {
  source_id     = "urlscan"
  connection_id = "11111111-1111-4111-8111-111111111111"
}
