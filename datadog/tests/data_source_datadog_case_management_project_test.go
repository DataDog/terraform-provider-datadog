package test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDatadogCaseManagementProjectDatasource(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name, key := uniqueEntityName(ctx, t), uniqueCaseManagementProjectKey(ctx, t)
	const byID, byKey = "data.datadog_case_management_project.by_id", "data.datadog_case_management_project.by_key"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogCaseManagementProjectDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccDatadogCaseManagementProjectConfig(name, key, "") + `
data "datadog_case_management_project" "by_id" {
  id = datadog_case_management_project.foo.id
}

data "datadog_case_management_project" "by_key" {
  key        = "` + key + `"
  depends_on = [datadog_case_management_project.foo]
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(byID, "name", name),
					resource.TestCheckResourceAttr(byID, "key", key),
					resource.TestCheckResourceAttr(byID, "settings.notification.enabled", "true"),
					resource.TestCheckResourceAttrPair(byKey, "id", "datadog_case_management_project.foo", "id"),
					resource.TestCheckResourceAttr(byKey, "name", name),
					resource.TestCheckResourceAttr(byKey, "settings.notification.enabled", "true"),
				),
			},
		},
	})
}
