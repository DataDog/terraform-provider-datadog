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

func TestAccSecurityAnalystSettings(t *testing.T) {
	skipUnlessReplaying(t, "changes which signals the recording org investigates")
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_analyst_settings.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystSettingsKept(providers.frameworkProvider, "low"),
		Steps: []resource.TestStep{
			{
				Config:      testAccSecurityAnalystSettingsConfig("High"),
				ExpectError: regexp.MustCompile("minimum_severity"),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig("info"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "minimum_severity", "info"),
				),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig("low"),
				Check:  resource.TestCheckResourceAttr(resourceName, "minimum_severity", "low"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystSettingsConfig(minimumSeverity string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_settings" "foo" {
  minimum_severity = %q
}`, minimumSeverity)
}

func testAccCheckSecurityAnalystSettingsKept(accProvider *fwprovider.FrameworkProvider, want string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentSettings(accProvider.Auth)
		if err != nil {
			return fmt.Errorf("error reading settings after destroy: %w", err)
		}
		if got := string(resp.Data.Attributes.GetMinimumSeverity()); got != want {
			return fmt.Errorf("destroy changed the minimum severity to %q, want %q", got, want)
		}
		return nil
	}
}
