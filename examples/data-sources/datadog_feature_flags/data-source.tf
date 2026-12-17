data "datadog_feature_flags" "all" {}

output "flag_ids_by_key" {
  value = { for flag in data.datadog_feature_flags.all.flags : flag.key => flag.id }
}

# Optional exact-key filtering; an empty result is allowed.
data "datadog_feature_flags" "checkout" {
  key = "checkout-redesign"
}
