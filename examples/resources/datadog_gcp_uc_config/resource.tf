# Create new GCP Usage Cost configuration resource

resource "datadog_gcp_uc_config" "example" {
  billing_account_id  = "123456_ABCDEF_123456"
  bucket_name         = "my-gcp-cost-bucket"
  export_dataset_name = "billing_export"
  export_prefix       = "datadog_cloud_cost_detailed_usage_export"
  export_project_name = "my-gcp-project"
  service_account     = "datadog-cost-management@my-gcp-project.iam.gserviceaccount.com"

  # Optional: read the committed use discount (CUD) metadata export.
  # The service account needs roles/bigquery.dataViewer on the CUD dataset
  # and roles/bigquery.readSessionUser on the CUD project.
  # If you grant these roles in the same configuration, add the bindings to
  # depends_on so the account is created after them:
  # depends_on = [
  #   google_bigquery_dataset_iam_member.cud_reader,
  #   google_project_iam_member.cud_read_session,
  # ]
  cud_metadata_config = {
    project_id = "my-gcp-project"
    dataset_id = "cud_export"
    table_id   = "cud_subscriptions_export"
  }
}
