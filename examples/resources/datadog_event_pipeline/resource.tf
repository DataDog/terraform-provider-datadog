resource "datadog_event_pipeline" "nagios" {
  name        = "Nagios alerts"
  is_enabled  = true
  description = "Normalize Nagios alerts and group them by host and service"
  tags        = ["team:sre", "source:nagios"]
  filter = {
    query = "source:nagios"
  }

  # Ordered list. Each entry sets exactly one processor type.
  processors = [
    {
      grok_parser = {
        name       = "Parse check output"
        is_enabled = true
        source     = "message"
        samples    = ["CRITICAL - load average: 12.31, 10.02, 8.55"]
        grok = {
          support_rules = ""
          # Write grok's %{...} as %%{...}: %{ starts a Terraform template directive.
          match_rules = "nagios_check %%{word:check.state} - %%{data:check.output}"
        }
      }
    },
    {
      attribute_remapper = {
        name        = "check.state -> state"
        is_enabled  = true
        sources     = ["check.state"]
        source_type = "attribute"
        target      = "state"
        target_type = "attribute"
      }
    },
    {
      category_processor = {
        name       = "Severity"
        is_enabled = true
        target     = "severity"
        categories = [
          { name = "high", filter = { query = "@state:CRITICAL" } },
          { name = "low", filter = { query = "@state:(WARNING OR UNKNOWN)" } },
        ]
      }
    },
    {
      # Sources are hashed into the aggregation key used to group events.
      aggregation_key_processor = {
        name               = "Group by host and service"
        is_enabled         = true
        sources            = ["host", "service", "@check.name"] # 1 to 5; "@" means an attribute, otherwise a tag key
        overwrite_existing = false
      }
    },
    {
      status_remapper = {
        name       = "Status from state"
        is_enabled = true
        sources    = ["state"]
      }
    },
  ]
}
