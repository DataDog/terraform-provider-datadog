resource "datadog_software_catalog_kind" "library" {
  kind         = "library"
  display_name = "Library"
  description  = "Shared software libraries and embeddable SDKs"
}

# An entity of the custom kind
resource "datadog_software_catalog" "my_library" {
  depends_on = [datadog_software_catalog_kind.library]

  entity = <<-YAML
    apiVersion: v3
    kind: library
    metadata:
      name: my-library
      owner: my-team
  YAML
}
