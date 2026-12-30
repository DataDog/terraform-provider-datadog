package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDatadogOrgConfig_Basic(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: `
resource "datadog_org_config" "foo" {
  name  = "data_deletion_enabled"
  value = "false"
}`,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogOrgConfigValue(providers.frameworkProvider, "data_deletion_enabled", false),
					resource.TestCheckResourceAttr("datadog_org_config.foo", "id", "data_deletion_enabled"),
					resource.TestCheckResourceAttr("datadog_org_config.foo", "value", "false"),
					resource.TestCheckResourceAttr("datadog_org_config.foo", "value_type", "bool"),
					resource.TestCheckResourceAttrSet("datadog_org_config.foo", "description"),
				),
			},
			{
				ResourceName:      "datadog_org_config.foo",
				ImportState:       true,
				ImportStateId:     "data_deletion_enabled",
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckDatadogOrgConfigValue(accProvider *fwprovider.FrameworkProvider, name string, expected interface{}) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		resp, _, err := accProvider.DatadogApiInstances.GetOrganizationsApiV2().GetOrgConfig(accProvider.Auth, name)
		if err != nil {
			return fmt.Errorf("error retrieving org config %s: %w", name, err)
		}
		if value := resp.Data.Attributes.GetValue(); value != expected {
			return fmt.Errorf("org config %s: expected %v, got %v", name, expected, value)
		}
		return nil
	}
}
