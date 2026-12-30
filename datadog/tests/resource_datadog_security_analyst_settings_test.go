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
		CheckDestroy:             testAccCheckSecurityAnalystSettingsKept(providers.frameworkProvider, "low", "source:cloudtrail"),
		Steps: []resource.TestStep{
			{
				Config:      testAccSecurityAnalystSettingsConfig(`minimum_severity = "High"`),
				ExpectError: regexp.MustCompile("minimum_severity"),
			},
			{
				Config:      testAccSecurityAnalystSettingsConfig(""),
				ExpectError: regexp.MustCompile("At least one of these attributes must be configured"),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig(`
  minimum_severity = "info"
  query_filter     = "source:cloudtrail"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "minimum_severity", "info"),
					resource.TestCheckResourceAttr(resourceName, "query_filter", "source:cloudtrail"),
				),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig(`
  minimum_severity = "medium"
  query_filter     = "source:okta"
  lifecycle {
    ignore_changes = [query_filter]
  }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "minimum_severity", "medium"),
					resource.TestCheckResourceAttr(resourceName, "query_filter", "source:cloudtrail"),
				),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig(`minimum_severity = "low"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "minimum_severity", "low"),
					resource.TestCheckResourceAttr(resourceName, "query_filter", "source:cloudtrail"),
				),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig(`query_filter = ""`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "minimum_severity", "low"),
					resource.TestCheckResourceAttr(resourceName, "query_filter", ""),
				),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig(`query_filter = "source:cloudtrail"`),
				Check:  resource.TestCheckResourceAttr(resourceName, "query_filter", "source:cloudtrail"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystSettingsConfig(settings string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_settings" "foo" {
  %s
}`, settings)
}

func testAccCheckSecurityAnalystSettingsKept(accProvider *fwprovider.FrameworkProvider, minimumSeverity, queryFilter string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentSettings(accProvider.Auth)
		if err != nil {
			return fmt.Errorf("error reading settings after destroy: %w", err)
		}
		attributes := resp.Data.Attributes
		if string(attributes.GetMinimumSeverity()) != minimumSeverity || attributes.GetQueryFilter() != queryFilter {
			return fmt.Errorf("destroy changed the settings to %q and %q", attributes.GetMinimumSeverity(), attributes.GetQueryFilter())
		}
		return nil
	}
}
