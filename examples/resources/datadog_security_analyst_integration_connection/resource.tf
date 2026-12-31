variable "cloudflare_api_token" {
  type      = string
  sensitive = true
}

resource "datadog_action_connection" "cloudflare" {
  name = "Cloudflare for Bits Security Analyst"

  cloudflare {
    api_token {
      api_token = var.cloudflare_api_token
    }
  }
}

resource "datadog_security_analyst_integration_connection" "cloudflare" {
  source        = "cloudflare"
  connection_id = datadog_action_connection.cloudflare.id
}
