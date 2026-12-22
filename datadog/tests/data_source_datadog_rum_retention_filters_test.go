package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccRumRetentionFiltersDatasource(t *testing.T) {
	t.Parallel()

	_, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckRumTestApplication(t, rumSharedTestApplication) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: dataDatadogRumRetentionFilters(),
				// Tests running in parallel add filters to the shared application, so only
				// check that its default filters are listed.
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("data.datadog_rum_retention_filters.testing_rum_retention_filters", "retention_filters.#", regexp.MustCompile(`^[1-9][0-9]*$`)),
					resource.TestCheckTypeSetElemNestedAttrs("data.datadog_rum_retention_filters.testing_rum_retention_filters", "retention_filters.*", map[string]string{
						"id":   "default_errors",
						"name": "Sessions with errors",
					}),
					resource.TestCheckTypeSetElemNestedAttrs("data.datadog_rum_retention_filters.testing_rum_retention_filters", "retention_filters.*", map[string]string{
						"id":   "default_sessions",
						"name": "Sessions",
					}),
				),
			},
		},
	})
}

func dataDatadogRumRetentionFilters() string {
	return fmt.Sprintf(`data "datadog_rum_retention_filters" "testing_rum_retention_filters" {
		application_id = %q
	}
	`, rumSharedTestApplication.id)
}
