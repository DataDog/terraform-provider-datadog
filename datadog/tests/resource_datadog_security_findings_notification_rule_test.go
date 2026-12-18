package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

// TestAccDatadogSecurityFindingsNotificationRule covers the create -> update -> import lifecycle,
// exercising manual and dynamic routing, the rule scope, and the time aggregation.
func TestAccDatadogSecurityFindingsNotificationRule(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_findings_notification_rule.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogSecurityFindingsNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				// enabled is omitted on purpose: the resource defaults it to true, like the
				// automation rules resources
				Config: findingsNotificationRuleConfigWithoutEnabled(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogSecurityFindingsNotificationRuleExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
				),
			},
			{
				Config: findingsNotificationRuleConfig(uniq, "manual", `targets = ["@slack-test"]`, `finding_types = ["misconfiguration"]`, `query = "@severity:critical env:prod"`, 86400000),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogSecurityFindingsNotificationRuleExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "rule.query", "@severity:critical env:prod"),
					resource.TestCheckResourceAttr(resourceName, "aggregation.window", "86400000"),
				),
			},
			{
				// disabled rules round trip through update and refresh
				Config: findingsNotificationRuleDisabledConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogSecurityFindingsNotificationRuleExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
				),
			},
			{
				// dynamic routing requires a zero window, checked at plan time
				Config:      findingsNotificationRuleConfig(uniq, "dynamic", `fallback = "@slack-fallback"`, `finding_types = ["misconfiguration"]`, `query = "@severity:critical"`, 86400000),
				ExpectError: regexp.MustCompile("aggregation window must be `0`"),
			},
			{
				// manual routing requires a non-empty target list, checked at plan time
				Config:      findingsNotificationRuleConfig(uniq, "manual", `targets = []`, `finding_types = ["misconfiguration"]`, `query = "@severity:critical"`, 0),
				ExpectError: regexp.MustCompile("targets is required and must not be empty"),
			},
			{
				// the API caps the target list at 20, checked at plan time
				Config:      findingsNotificationRuleConfig(uniq, "manual", `targets = ["@t1", "@t2", "@t3", "@t4", "@t5", "@t6", "@t7", "@t8", "@t9", "@t10", "@t11", "@t12", "@t13", "@t14", "@t15", "@t16", "@t17", "@t18", "@t19", "@t20", "@t21"]`, `finding_types = ["misconfiguration"]`, `query = "@severity:critical"`, 0),
				ExpectError: regexp.MustCompile("at most 20 elements"),
			},
			{
				// The update replaces all the attributes: switch to dynamic routing, a new
				// scope, and no aggregation.
				Config: findingsNotificationRuleConfig(uniq, "dynamic", `fallback = "@slack-fallback"`, `finding_types = ["misconfiguration", "static_code_vulnerability"]`, `query = "@risk.has_exploit_available:true @severity:high"`, 0),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogSecurityFindingsNotificationRuleExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttr(resourceName, "routing.mode", "dynamic"),
					resource.TestCheckResourceAttr(resourceName, "routing.fallback", "@slack-fallback"),
					resource.TestCheckResourceAttr(resourceName, "rule.finding_types.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "rule.query", "@risk.has_exploit_available:true @severity:high"),
					resource.TestCheckResourceAttr(resourceName, "aggregation.window", "0"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func findingsNotificationRuleDisabledConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_security_findings_notification_rule" "test" {
  name    = "%s"
  enabled = false

  routing = {
    mode    = "manual"
    targets = ["@slack-test"]
  }

  rule = {
    finding_types = ["misconfiguration"]
    query         = "@severity:critical"
  }

  aggregation = {
    window = 0
  }
}
`, name)
}

func findingsNotificationRuleConfigWithoutEnabled(name string) string {
	return fmt.Sprintf(`
resource "datadog_security_findings_notification_rule" "test" {
  name = "%s"

  routing = {
    mode    = "manual"
    targets = ["@slack-test"]
  }

  rule = {
    finding_types = ["misconfiguration"]
  }

  aggregation = {
    window = 0
  }
}
`, name)
}

func findingsNotificationRuleConfig(name, mode, route, findingTypes, query string, windowMs int64) string {
	return fmt.Sprintf(`
resource "datadog_security_findings_notification_rule" "test" {
  name    = "%s"
  enabled = true

  routing = {
    mode = "%s"
    %s
  }

  rule = {
    %s
    %s
  }

  aggregation = {
    window = %d
  }
}
`, name, mode, route, findingTypes, query, windowMs)
}

func testAccCheckDatadogSecurityFindingsNotificationRuleExists(accProvider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		r, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource '%s' not found in the state %s", resourceName, s.RootModule().Resources)
		}
		if r.Type != "datadog_security_findings_notification_rule" {
			return fmt.Errorf("resource %s is not of type datadog_security_findings_notification_rule, found %s instead", resourceName, r.Type)
		}

		_, _, err := accProvider.DatadogApiInstances.GetSecurityMonitoringApiV2().GetSecurityFindingsNotificationRule(accProvider.Auth, r.Primary.ID)
		if err != nil {
			return fmt.Errorf("received an error while getting the notification rule: %w", err)
		}
		return nil
	}
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_security_findings_notification_rule" {
				continue
			}

			_, httpResponse, err := accProvider.DatadogApiInstances.GetSecurityMonitoringApiV2().GetSecurityFindingsNotificationRule(accProvider.Auth, r.Primary.ID)
			if err == nil {
				return fmt.Errorf("notification rule %s still exists", r.Primary.ID)
			}
			if httpResponse == nil || httpResponse.StatusCode != 404 {
				return fmt.Errorf("received an error while getting the notification rule: %w", err)
			}
		}
		return nil
	}
}
