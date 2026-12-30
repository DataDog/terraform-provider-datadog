resource "datadog_team" "security" {
  name        = "Security"
  handle      = "security"
  description = "Security team"
}

resource "datadog_case_management_project" "security" {
  name      = "Security Investigations"
  key       = "SEC"
  team_uuid = datadog_team.security.id

  settings = {
    auto_close_inactive_cases = {
      enabled                   = true
      max_inactive_time_in_secs = 604800 # 7 days
    }

    auto_transition_assigned_cases = {
      auto_transition_assigned_cases_on_self_assigned = true
    }

    # Settings that are omitted, such as `notify_on_case_closed`, keep their current value.
    notification = {
      destinations           = [1] # email
      notify_on_case_comment = false
    }

    integration_monitor = {
      enabled              = true
      handle               = "security-investigations"
      auto_resolve_enabled = true
    }
  }
}
