resource "datadog_ai_gateway_model_group" "coding" {
  name                = "Coding models"
  model_ids           = [101, 102]
  provider_ids        = [3]
  routing_rule_slugs  = ["coding-route"]
  allow_fast_mode     = false
  max_reasoning_level = "high"
}

# A time-limited trial: the model group stops granting access at expires_at.
# Remove expires_at to make it permanent, or move it to extend the trial.
resource "datadog_ai_gateway_model_group" "trial" {
  name         = "Opus trial"
  provider_ids = [3]
  expires_at   = "2027-01-31T17:00:00Z"
}
