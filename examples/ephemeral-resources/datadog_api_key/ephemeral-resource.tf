# Ephemeral resources require Terraform 1.10 or later. Write-only arguments require Terraform 1.11 or later.
ephemeral "datadog_api_key" "example" {
  name = "my-api-key"
}

resource "aws_secretsmanager_secret" "datadog_api_key" {
  name = "datadog-api-key"
}

# Terraform sends the key to AWS, but does not store it in the state or plan.
# Change secret_string_wo_version to send the key again.
resource "aws_secretsmanager_secret_version" "datadog_api_key" {
  secret_id                = aws_secretsmanager_secret.datadog_api_key.id
  secret_string_wo         = ephemeral.datadog_api_key.example.key
  secret_string_wo_version = 1
}
