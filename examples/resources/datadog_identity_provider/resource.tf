# Let users log in with SAML
resource "datadog_identity_provider" "saml" {
  authentication_method = "SAML"
  enabled               = true
}

# Turn off login with Google, but only after SAML is on
resource "datadog_identity_provider" "google" {
  authentication_method = "google_oidc"
  enabled               = false

  depends_on = [datadog_identity_provider.saml]
}
