package dashboardmapping

// AllWidgetSpecs returns the registered widget specs. scripts/dashboard-terraform-sync
// reads them to find fields and enum values that the OpenAPI spec has but the
// engine doesn't map yet.
func AllWidgetSpecs() []WidgetSpec {
	return allWidgetSpecs
}
