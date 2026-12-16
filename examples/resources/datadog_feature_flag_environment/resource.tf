resource "datadog_feature_flag_environment" "example" {
  name                          = "Staging"
  queries                       = ["staging"]
  is_production                 = false
  require_feature_flag_approval = false
  observe_full_evaluation_data  = false
}
