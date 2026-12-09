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

func TestAccSecurityAnalystRuleActivation(t *testing.T) {
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_analyst_rule_activation.foo"
	dataSourceName := "data.datadog_security_analyst_rule_activations.foo"

	api := datadogV2.NewBitsSecurityAnalystApi(providers.frameworkProvider.DatadogApiInstances.HttpClient)
	listParams := *datadogV2.NewListSecurityAgentRuleActivationsOptionalParameters().
		WithFilterCompatible(true).
		WithFilterEnabled(false).
		WithPageNumber(0).
		WithPageSize(5)
	listResp, _, err := api.ListSecurityAgentRuleActivations(providers.frameworkProvider.Auth, listParams)
	if err != nil {
		t.Fatalf("failed to list compatible disabled rules: %v", err)
	}
	if len(listResp.Data) == 0 {
		t.Skip("no compatible disabled Cloud SIEM rule available in test organization")
	}
	targetRuleID := listResp.Data[0].GetId()
	t.Cleanup(func() {
		_, _ = api.DeleteSecurityAgentRuleActivation(providers.frameworkProvider.Auth, targetRuleID)
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystRuleActivationDestroy(providers.frameworkProvider, targetRuleID),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystRuleActivationConfig(targetRuleID, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", targetRuleID),
					resource.TestCheckResourceAttr(resourceName, "rule_id", targetRuleID),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "compatible", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "rule_type"),
					resource.TestCheckResourceAttr(dataSourceName, "security_analyst_rule_activations.#", "5"),
				),
			},
			{
				Config: testAccSecurityAnalystRuleActivationConfig(targetRuleID, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", targetRuleID),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
				),
			},
			{
				Config: testAccSecurityAnalystRuleActivationConfig(targetRuleID, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     fmt.Sprintf("%s:%s", targetRuleID, targetRuleID),
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystRuleActivationConfig(ruleID string, enabled bool) string {
	return fmt.Sprintf(`
data "datadog_security_analyst_rule_activations" "foo" {
  filter_compatible = true
  page_number       = 0
  page_size         = 5
}

resource "datadog_security_analyst_rule_activation" "foo" {
  rule_id = %q
  enabled = %t
}
`, ruleID, enabled)
}

func testAccCheckSecurityAnalystRuleActivationDestroy(accProvider *fwprovider.FrameworkProvider, ruleID string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, httpResp, err := api.GetSecurityAgentRuleActivation(accProvider.Auth, ruleID)
		if err != nil {
			if httpResp != nil && httpResp.StatusCode == 404 {
				return nil
			}
			return err
		}
		if resp.Data.Attributes.GetEnabled() {
			return fmt.Errorf("rule activation %q is still enabled after destroy", ruleID)
		}
		return nil
	}
}
