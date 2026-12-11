# Create new integration_aws_account_ccm_config resource

resource "datadog_integration_aws_account_ccm_config" "foo" {
  aws_account_config_id = "00000000-0000-0000-0000-000000000000"

  ccm_config {
    data_export_configs {
      report_name   = "cost-and-usage-report"
      report_prefix = "reports"
      report_type   = "CUR2.0"
      bucket_name   = "billing"
      bucket_region = "us-east-1"
    }
  }
}

# Migrate a Legacy CUR config to CUR 2.0 in one apply. Datadog archives the
# Legacy CUR account when the migration completes, so remove it from state
# without deleting it.
removed {
  from = datadog_aws_cur_config.legacy
  lifecycle {
    destroy = false
  }
}

resource "datadog_integration_aws_account_ccm_config" "migrated" {
  aws_account_config_id         = "00000000-0000-0000-0000-000000000000"
  migrate_from_cloud_account_id = 123456

  ccm_config {
    data_export_configs {
      report_name   = "cost-and-usage-report-cur2"
      report_prefix = "reports"
      report_type   = "CUR2.0"
      bucket_name   = "billing"
      bucket_region = "us-east-1"
    }
  }
}
