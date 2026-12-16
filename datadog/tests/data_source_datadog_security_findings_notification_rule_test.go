package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDatadogSecurityFindingsNotificationRuleDataSource_ByID(t *testing.T) {
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	ruleName := fmt.Sprintf("test-ds-id-%s", uniqueEntityName(ctx, t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByIdConfig(ruleName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "name", ruleName),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "enabled", "true"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "routing.mode", "manual"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "routing.targets.#", "1"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "routing.targets.0", "@slack-test"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "rule.finding_types.#", "1"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "rule.finding_types.0", "misconfiguration"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "rule.query", "@severity:critical"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "aggregation.window", "86400000"),
					resource.TestCheckResourceAttrSet("data.datadog_security_findings_notification_rule.test", "created_by.id"),
					resource.TestCheckResourceAttrSet("data.datadog_security_findings_notification_rule.test", "modified_at"),
				),
			},
		},
	})
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByIdConfig(ruleName string) string {
	return fmt.Sprintf(`
resource "datadog_security_findings_notification_rule" "test" {
  name    = "%s"
  enabled = true

  routing = {
    mode    = "manual"
    targets = ["@slack-test"]
  }

  rule = {
    finding_types = ["misconfiguration"]
    query         = "@severity:critical"
  }

  aggregation = {
    window = 86400000
  }
}

data "datadog_security_findings_notification_rule" "test" {
  id = datadog_security_findings_notification_rule.test.id
  depends_on = [datadog_security_findings_notification_rule.test]
}
`, ruleName)
}

func TestAccDatadogSecurityFindingsNotificationRuleDataSource_ByName(t *testing.T) {
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	ruleName := fmt.Sprintf("test-ds-name-%s", uniqueEntityName(ctx, t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByNameConfig(ruleName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "name", ruleName),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "enabled", "true"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "rule.finding_types.0", "misconfiguration"),
					resource.TestCheckResourceAttr("data.datadog_security_findings_notification_rule.test", "aggregation.window", "86400000"),
					resource.TestCheckResourceAttrSet("data.datadog_security_findings_notification_rule.test", "id"),
				),
			},
		},
	})
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByNameConfig(ruleName string) string {
	return fmt.Sprintf(`
resource "datadog_security_findings_notification_rule" "test" {
  name    = "%s"
  enabled = true

  routing = {
    mode    = "manual"
    targets = ["@slack-test"]
  }

  rule = {
    finding_types = ["misconfiguration"]
    query         = "@severity:critical"
  }

  aggregation = {
    window = 86400000
  }
}

data "datadog_security_findings_notification_rule" "test" {
  name       = datadog_security_findings_notification_rule.test.name
  depends_on = [datadog_security_findings_notification_rule.test]
}
`, ruleName)
}
