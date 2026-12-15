# Fleet configuration policy endpoints are in Preview. The application key must
# have both the fleet_policies_write and hosts_read permissions.
#
# For secrets inside config_operations, reference external ENC[...] secret
# handles so plaintext secrets never enter Terraform configuration or state.
resource "datadog_fleet_config_policy" "production_tags" {
  name        = "Production Agent tags"
  description = "Keep production Datadog Agents tagged and configured consistently."
  status      = "active"
  query       = "env:prod"
  tags        = ["team:fleet"]

  config_operations = jsonencode([
    {
      file_op   = "merge-patch"
      file_path = "/datadog.yaml"
      patch = {
        log_level = "info"
        tags      = ["env:prod", "team:fleet"]
      }
    }
  ])
}
