# Reading Fleet Automation configuration policies requires the hosts_read permission.
data "datadog_fleet_config_policy" "production_tags" {
  id = "<config_policy_id>"
}
