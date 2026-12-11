package test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccRumRetentionFiltersDatasource(t *testing.T) {
	t.Parallel()

	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: dataDatadogRumRetentionFilters(uniqueEntityName(ctx, t)),
				// A new application starts with exactly these two default filters.
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.datadog_rum_retention_filters.testing_rum_retention_filters", "retention_filters.#", "2"),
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

func dataDatadogRumRetentionFilters(appName string) string {
	return rumTestApplicationConfig(appName, true) + `
	data "datadog_rum_retention_filters" "testing_rum_retention_filters" {
		application_id = datadog_rum_application.testing_rum_application.id
	}
	`
}
