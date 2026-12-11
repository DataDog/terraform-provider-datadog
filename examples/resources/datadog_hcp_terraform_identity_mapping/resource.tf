data "datadog_role" "read_only" {
  filter = "Datadog Read Only Role"
}

resource "datadog_service_account" "hcp_terraform" {
  email = "hcp-terraform-service-account@example.com"
  name  = "HCP Terraform service account"
  roles = [data.datadog_role.read_only.id]
}

resource "datadog_hcp_terraform_identity_mapping" "workspace" {
  # A service account's handle is its UUID, so `id` is both stable and already the
  # canonical value Datadog stores. Using `email` here also works, but Datadog
  # normalizes it to the handle, leaving this attribute import-unstable.
  account_identifier = datadog_service_account.hcp_terraform.id
  issuer_url         = "https://app.terraform.io"
  sub_pattern        = "organization:my-org:project:Default Project:workspace:my-workspace:run_phase:*"
}

# Set TFC_WORKLOAD_IDENTITY_AUDIENCE_DATADOG in your HCP Terraform workspace
# (or variable set) to this computed audience value.
output "datadog_wif_audience" {
  value = datadog_hcp_terraform_identity_mapping.workspace.audience
}
