# Prerequisites:
# - Custom OIDC Workload Identity Federation must be enabled for your Datadog organization.
# - The Terraform caller needs Workload Identity Federation write permissions and must hold
#   a superset of the target account's permissions.

data "datadog_role" "read_only" {
  filter = "Datadog Read Only Role"
}

resource "datadog_service_account" "workload" {
  email = "oidc-workload-service-account@example.com"
  name  = "OIDC workload service account"
  roles = [data.datadog_role.read_only.id]
}

resource "datadog_oidc_provider" "kubernetes" {
  provider_name   = "staging-kubernetes"
  discovery_type  = "oidc_discovery"
  issuer_url      = "https://oidc.eks.us-east-1.amazonaws.com/id/EXAMPLED539D4633E53DE1B71EXAMPLE"
  audiences       = ["datadog/00000000-0000-0000-0000-000000000000"]
  org_uuid_source = "aud"
}

# Referencing datadog_oidc_provider.kubernetes.id ensures Terraform creates the
# provider first and destroys this mapping before destroying the provider.
resource "datadog_oidc_identity_mapping" "workload" {
  provider_id  = datadog_oidc_provider.kubernetes.id
  account_uuid = datadog_service_account.workload.id

  claim_matchers = [
    {
      claim  = "sub"
      mode   = "exact"
      values = ["system:serviceaccount:payments:billing-worker"]
    }
  ]
}
