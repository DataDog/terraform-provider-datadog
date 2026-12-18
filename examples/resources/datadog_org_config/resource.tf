# Keep self-service log data deletion switched off
resource "datadog_org_config" "data_deletion_enabled" {
  name  = "data_deletion_enabled"
  value = "false"
}
