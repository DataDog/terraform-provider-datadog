# The import ID is not checked. The resource always manages the document of the organization
# that owns the provider's API key, and the import sets `id` to that organization's ID.
# Import before the first apply to see the current text, including text written in the Datadog app, in a plan.
# Without an import, the first apply overwrites it.
terraform import datadog_security_analyst_global_knowledge.this "<org_id>"
