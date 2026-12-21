package test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

const signalGroupingSystemStrategyID = "repeated_detection"

func TestAccSecurityMonitoringSignalGroupingStrategy_Basic(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_monitoring_signal_grouping_strategy.test"
	var strategyID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSignalGroupingStrategyDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSignalGroupingStrategyConfig(name, " first "),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", " first "),
					resource.TestCheckResourceAttrSet(resourceName, "spec.related_lookback"),
					resource.TestCheckResourceAttr(resourceName, "spec.key_parts.#", "2"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
				),
			},
			{
				Config: testAccSignalGroupingStrategyConfig(name, "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", "second"),
					func(s *terraform.State) error {
						strategyID = s.RootModule().Resources[resourceName].Primary.ID
						return nil
					},
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: func() {
					api := providers.frameworkProvider.DatadogApiInstances.GetSecurityMonitoringApiV2()
					res, _, err := api.GetSignalGroupingStrategy(providers.frameworkProvider.Auth, strategyID)
					if err == nil {
						_, err = api.DeleteSignalGroupingStrategy(providers.frameworkProvider.Auth, strategyID, res.Data.Attributes.GetVersion())
					}
					if err != nil {
						t.Fatalf("deleting strategy outside Terraform: %v", err)
					}
				},
				Config: testAccSignalGroupingStrategyConfig(name, "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionCreate)},
				},
			},
		},
	})
}

func TestAccSecurityMonitoringSignalGroupingStrategyConfiguration_Basic(t *testing.T) {
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_monitoring_signal_grouping_strategy_configuration.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSignalGroupingStrategyConfigurationIsDefault(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSignalGroupingStrategyConfigurationConfig(3600),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "strategy_id", signalGroupingSystemStrategyID),
					resource.TestCheckResourceAttr(resourceName, "values", `{"lookback":3600}`),
					resource.TestCheckResourceAttr(resourceName, "default", "false"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
				),
			},
			{
				Config: testAccSignalGroupingStrategyConfigurationConfig(21600),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: resource.TestCheckResourceAttr(resourceName, "values", `{"lookback":21600}`),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:      testAccSignalGroupingStrategyConfigurationConfig(1234),
				ExpectError: regexp.MustCompile(`400 Bad Request`),
			},
		},
	})
}

func testAccSignalGroupingStrategyConfig(name, description string) string {
	return fmt.Sprintf(`
resource "datadog_security_monitoring_signal_grouping_strategy" "test" {
  name        = "%s"
  description = "%s"
  spec = {
    triggering_query = "@workflow.rule.type:log_detection"
    related_query    = "*"
    condition        = "user AND ip"
    key_parts = [
      { name = "user", source_attributes = ["@usr.id"] },
      { name = "ip", source_attributes = ["@network.client.ip"] },
    ]
  }
}
`, name, description)
}

func testAccSignalGroupingStrategyConfigurationConfig(lookback int) string {
	return fmt.Sprintf(`
resource "datadog_security_monitoring_signal_grouping_strategy_configuration" "test" {
  strategy_id = "%s"
  values      = jsonencode({ lookback = %d })
}
`, signalGroupingSystemStrategyID, lookback)
}

func testAccCheckSignalGroupingStrategyDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := accProvider.DatadogApiInstances.GetSecurityMonitoringApiV2()
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_security_monitoring_signal_grouping_strategy" {
				continue
			}
			_, httpResp, err := api.GetSignalGroupingStrategy(accProvider.Auth, r.Primary.ID)
			if err == nil {
				return errors.New("signal grouping strategy still exists")
			}
			if httpResp == nil || httpResp.StatusCode != 404 {
				return fmt.Errorf("received an error while getting the strategy: %w", err)
			}
		}
		return nil
	}
}

func testAccCheckSignalGroupingStrategyConfigurationIsDefault(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := accProvider.DatadogApiInstances.GetSecurityMonitoringApiV2()
		res, _, err := api.GetSignalGroupingStrategyConfiguration(accProvider.Auth, signalGroupingSystemStrategyID)
		if err != nil {
			return fmt.Errorf("received an error while getting the configuration: %w", err)
		}
		if !res.Data.Attributes.Default {
			return errors.New("configuration was not reset to the default")
		}
		return nil
	}
}
