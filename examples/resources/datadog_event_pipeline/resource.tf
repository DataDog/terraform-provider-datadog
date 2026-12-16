resource "datadog_event_pipeline" "nagios_alerts" {
  name        = "Nagios alerts"
  description = "Normalize and enrich Nagios alert events."
  is_enabled  = true
  tags        = ["team:sre", "source:nagios"]

  filter = {
    query = "source:nagios"
  }

  processors = [
    {
      event_pipeline_status_remapper = {
        is_enabled = true
        name       = "Remap status"
        sources    = ["status", "host_status"]
      }
    },
    {
      event_pipeline_category_processor = {
        is_enabled = true
        name       = "Categorize host alerts"
        target     = "event.category"
        categories = [
          {
            name = "host_availability"
            filter = {
              query = "status:(critical OR warning)"
            }
          }
        ]
      }
    }
  ]
}
