resource "datadog_security_analyst_skill" "okta_impossible_travel" {
  name    = "Okta impossible travel"
  content = <<-EOT
    1. Check whether the user signed in through the corporate VPN in the last 24 hours.
    2. Compare the sign-in countries with the user's recent travel requests.
    3. If neither explains the sign-in, treat the signal as a likely account takeover.
  EOT
  status  = "enabled"
  tags    = ["source:okta"]
}
