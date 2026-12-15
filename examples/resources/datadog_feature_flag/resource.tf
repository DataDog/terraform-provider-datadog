resource "datadog_feature_flag" "example" {
  key                  = "checkout-implementation"
  name                 = "Checkout implementation"
  description          = "Definition managed by Terraform; targeting managed separately."
  value_type           = "STRING"
  distribution_channel = "SERVER"
  require_approval     = true
  tags                 = ["team:checkout"]

  # Optional and creation-only: omit it when importing an existing flag.
  # Change environment defaults in Datadog afterwards.
  default_variant_key = "treatment"

  variants = {
    control = {
      name  = "Control"
      value = jsonencode("original")
    }
    treatment = {
      name  = "Treatment"
      value = jsonencode("updated")
    }
  }
}
