# Prerequisites:
# - Custom OIDC Workload Identity Federation must be enabled for your Datadog organization.
# - The Terraform caller needs Workload Identity Federation write permissions (using
#   bootstrap credentials such as API/application keys, pup, or another WIF mapping).
# - Delete dependent identity and intake mappings before deleting the provider. Referencing
#   datadog_oidc_provider.<name>.id from mappings lets Terraform order destroy automatically.

resource "datadog_oidc_provider" "kubernetes" {
  provider_name   = "staging-kubernetes"
  discovery_type  = "oidc_discovery"
  issuer_url      = "https://oidc.eks.us-east-1.amazonaws.com/id/EXAMPLED539D4633E53DE1B71EXAMPLE"
  audiences       = ["datadog/00000000-0000-0000-0000-000000000000"]
  org_uuid_source = "aud"

  required_claims = [
    {
      claim  = "namespace"
      mode   = "exact"
      values = ["payments"]
    }
  ]
}
