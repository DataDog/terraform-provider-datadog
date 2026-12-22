resource "datadog_ci_visibility_github_status" "account" {
  host    = "github.com"
  account = "example"
  enabled = true
}

resource "datadog_ci_visibility_github_status" "repository" {
  host       = "github.com"
  account    = "example"
  repository = "app"
  enabled    = true
}
