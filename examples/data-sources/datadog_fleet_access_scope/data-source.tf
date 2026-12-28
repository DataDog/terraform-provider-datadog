# Reading Fleet Automation access scopes requires the hosts_read permission.
data "datadog_fleet_access_scope" "staging" {
  id = "<access_scope_id>"
}
