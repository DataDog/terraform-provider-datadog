resource "datadog_security_analyst_situational_knowledge" "backup_reads" {
  title                 = "Nightly backup job"
  content               = "Large S3 reads from role backup-runner between 01:00 and 03:00 UTC are expected."
  status                = "enabled"
  applicable_datasource = "cloudtrail"
  tags                  = ["service:backup"]
  expiration_time       = "2099-01-01T00:00:00Z"
}
