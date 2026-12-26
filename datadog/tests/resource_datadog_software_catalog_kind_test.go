package test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestAccDatadogSoftwareCatalogKind_Basic(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	kind := strings.ToLower(strings.ReplaceAll(uniqueEntityName(ctx, t), "_", "-"))
	const name = "datadog_software_catalog_kind.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogSoftwareCatalogKindDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogSoftwareCatalogKind(kind, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", kind),
					resource.TestCheckResourceAttrSet(name, "display_name"),
					resource.TestCheckNoResourceAttr(name, "description"),
				),
			},
			{
				Config: testAccCheckDatadogSoftwareCatalogKind(kind, `
  display_name = "Test Library"
  description  = "A test kind"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "display_name", "Test Library"),
					resource.TestCheckResourceAttr(name, "description", "A test kind"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccCheckDatadogSoftwareCatalogKind(kind, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "display_name", "Test Library"),
					resource.TestCheckNoResourceAttr(name, "description"),
				),
			},
		},
	})
}

func testAccCheckDatadogSoftwareCatalogKind(kind, attributes string) string {
	return fmt.Sprintf(`
resource "datadog_software_catalog_kind" "foo" {
  kind = "%s"%s
}`, kind, attributes)
}

func testAccCheckDatadogSoftwareCatalogKindDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			err := utils.Retry(200*time.Millisecond, 4, func() error {
				kinds, cancel := accProvider.DatadogApiInstances.GetSoftwareCatalogApiV2().ListCatalogKindWithPagination(accProvider.Auth)
				defer cancel()
				for kind := range kinds {
					if kind.Error != nil {
						return &utils.RetryableError{Prob: fmt.Sprintf("error listing kinds: %s", kind.Error)}
					}
					if attributes := kind.Item.GetAttributes(); attributes.GetName() == r.Primary.ID {
						return &utils.RetryableError{Prob: "kind still exists"}
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	}
}
