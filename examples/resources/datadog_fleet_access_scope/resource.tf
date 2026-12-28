# Fleet access scope endpoints are in Preview. The application key must have
# both the hosts_read and user_access_manage permissions.
#
# The access scope defines which Agents and deployment types are covered. It
# does not grant access to anyone: who can use the scope is defined by its
# restriction policy on "fleet-scope:<id>".
resource "datadog_fleet_access_scope" "staging" {
  description = "Staging Access scope"
  query       = "env:staging"
  features = {
    upgrade   = false
    configure = true
  }
}

data "datadog_role" "staging_maintainer" {
  filter = "staging_maintainer"
}

data "datadog_team" "dev_ops" {
  filter_keyword = "dev_ops"
}

data "datadog_user" "maintainer" {
  filter = "maintainer@example.com"
}

data "datadog_current_user" "me" {}

# "editor" allows deploying to the scope's Agents. Access scopes can't be hidden:
# the whole organization must keep the "viewer" relation.
resource "datadog_restriction_policy" "staging" {
  resource_id = "fleet-scope:${datadog_fleet_access_scope.staging.id}"
  bindings {
    relation   = "viewer"
    principals = ["org:${data.datadog_current_user.me.org_id}"]
  }
  bindings {
    relation = "editor"
    principals = [
      "role:${data.datadog_role.staging_maintainer.id}",
      "team:${data.datadog_team.dev_ops.id}",
      "user:${data.datadog_user.maintainer.id}",
    ]
  }
}
