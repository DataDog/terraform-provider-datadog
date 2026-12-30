# The import ID is not checked. The resource always manages the settings of the organization
# that owns the provider's API key, and the import sets `id` to that organization's ID.
# Import before the first apply to see the current settings in a plan. Without an import, the first apply overwrites them.
terraform import datadog_security_analyst_settings.this "<org_id>"
