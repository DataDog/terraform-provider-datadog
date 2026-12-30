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

  # If the connection is replaced, the tool moves to the new one before the old one is deleted.
  lifecycle {
    create_before_destroy = true
  }
}

resource "datadog_security_analyst_integration_connection" "cloudflare" {
  source        = "cloudflare"
  connection_id = datadog_action_connection.cloudflare.id
}
