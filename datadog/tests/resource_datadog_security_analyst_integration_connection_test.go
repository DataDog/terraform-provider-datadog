package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccSecurityAnalystIntegrationConnection(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_analyst_integration_connection.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystIntegrationConnectionDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: `
resource "datadog_security_analyst_integration_connection" "foo" {
  source        = "cloudflare"
  connection_id = "7B0C5D1E-2F3A-4B5C-8D9E-0F1A2B3C4D5E"
}`,
				ExpectError: regexp.MustCompile("must be a lowercase UUID"),
			},
			{
				Config: testAccSecurityAnalystIntegrationConnectionConfig(name, "first"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", "cloudflare"),
					resource.TestCheckResourceAttr(resourceName, "source", "cloudflare"),
					resource.TestCheckResourceAttrPair(resourceName, "connection_id", "datadog_action_connection.first", "id"),
				),
			},
			{
				Config: testAccSecurityAnalystIntegrationConnectionConfig(name, "second"),
				Check:  resource.TestCheckResourceAttrPair(resourceName, "connection_id", "datadog_action_connection.second", "id"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystIntegrationConnectionConfig(name, connection string) string {
	return fmt.Sprintf(`
resource "datadog_action_connection" "first" {
  name = "%[1]s-first"
  cloudflare {
    api_token {
      api_token = "dummy-not-a-real-token"
    }
  }
}

resource "datadog_action_connection" "second" {
  name = "%[1]s-second"
  cloudflare {
    api_token {
      api_token = "dummy-not-a-real-token"
    }
  }
}

resource "datadog_security_analyst_integration_connection" "foo" {
  source        = "cloudflare"
  connection_id = datadog_action_connection.%[2]s.id
}`, name, connection)
}

func testAccCheckSecurityAnalystIntegrationConnectionDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		_, httpResp, err := api.GetSecurityAgentIntegrationConnection(accProvider.Auth, "cloudflare")
		if err == nil {
			return fmt.Errorf("cloudflare still has a connection after destroy")
		}
		if httpResp == nil || httpResp.StatusCode != 404 {
			return fmt.Errorf("error reading the integration connection after destroy: %w", err)
		}
		return nil
	}
}
