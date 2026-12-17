data "datadog_feature_flag" "existing" {
  key = "checkout-redesign"
}

output "existing_flag_id" {
  value = data.datadog_feature_flag.existing.id
}

# To recover an existing resource into state, declare its intended configuration
# in resource "datadog_feature_flag" "checkout", then add:
# import {
#   to = datadog_feature_flag.checkout
#   id = data.datadog_feature_flag.existing.id
# }
# Review terraform plan before applying: configuration differences can update
# the imported flag. Remove the recovery lookup/import block after adoption if
# you want to allow Terraform to recreate the flag when it no longer exists.
