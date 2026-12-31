package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

const securityAnalystDetectionRuleID = "042-e2a-f47"

func TestAccSecurityAnalystDetectionRule(t *testing.T) {
	skipUnlessReplaying(t, "needs an eligible detection rule of the recording org")
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_analyst_detection_rule.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystDetectionRuleTurnedOff(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystDetectionRuleConfig(true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", securityAnalystDetectionRuleID),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "eligible", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "name"),
				),
			},
			{
				Config: testAccSecurityAnalystDetectionRuleConfig(false),
				Check:  resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystDetectionRuleConfig(enabled bool) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_detection_rule" "foo" {
  rule_id = %q
  enabled = %t
}`, securityAnalystDetectionRuleID, enabled)
}

func testAccCheckSecurityAnalystDetectionRuleTurnedOff(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentDetectionRule(accProvider.Auth, securityAnalystDetectionRuleID)
		if err != nil {
			return fmt.Errorf("error reading detection rule after destroy: %w", err)
		}
		if resp.Data.Attributes.GetEnabled() {
			return fmt.Errorf("detection rule %s still turned on after destroy", securityAnalystDetectionRuleID)
		}
		return nil
	}
}
