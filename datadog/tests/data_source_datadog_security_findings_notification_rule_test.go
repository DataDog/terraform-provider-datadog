package test

import (
	"context"
	"fmt"
	"regexp"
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

func TestAccDatadogSecurityFindingsNotificationRuleDataSource_ByNameNoMatch(t *testing.T) {
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	ruleName := fmt.Sprintf("test-ds-nomatch-%s", uniqueEntityName(ctx, t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByNameNoMatchConfig(ruleName),
				ExpectError: regexp.MustCompile("no notification rule named"),
			},
		},
	})
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByNameNoMatchConfig(ruleName string) string {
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
  name       = "%s-nomatch"
  depends_on = [datadog_security_findings_notification_rule.test]
}
`, ruleName, ruleName)
}

func TestAccDatadogSecurityFindingsNotificationRuleDataSource_ByNameAmbiguous(t *testing.T) {
	t.Parallel()
	skipUnlessReplaying(t, "the org cannot hold two rules with the same name, so the cassette is hand-made")
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	ruleName := fmt.Sprintf("test-ds-ambiguous-%s", uniqueEntityName(ctx, t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByNameAmbiguousConfig(ruleName),
				ExpectError: regexp.MustCompile("several notification rules named"),
			},
		},
	})
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceByNameAmbiguousConfig(ruleName string) string {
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
  name       = "%s"
  depends_on = [datadog_security_findings_notification_rule.test]
}
`, ruleName, ruleName)
}

func TestAccDatadogSecurityFindingsNotificationRuleDataSource_BothSet(t *testing.T) {
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	ruleName := fmt.Sprintf("test-ds-both-%s", uniqueEntityName(ctx, t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceBothSetConfig(ruleName),
				ExpectError: regexp.MustCompile("exactly one of .id. and .name. must be set, not both"),
			},
		},
	})
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceBothSetConfig(ruleName string) string {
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
  id         = datadog_security_findings_notification_rule.test.id
  name       = datadog_security_findings_notification_rule.test.name
  depends_on = [datadog_security_findings_notification_rule.test]
}
`, ruleName)
}

func TestAccDatadogSecurityFindingsNotificationRuleDataSource_NeitherSet(t *testing.T) {
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	ruleName := fmt.Sprintf("test-ds-neither-%s", uniqueEntityName(ctx, t))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceNeitherSetConfig(ruleName),
				ExpectError: regexp.MustCompile("exactly one of .id. and .name. must be set"),
			},
		},
	})
}

func testAccCheckDatadogSecurityFindingsNotificationRuleDataSourceNeitherSetConfig(ruleName string) string {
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
  depends_on = [datadog_security_findings_notification_rule.test]
}
`, ruleName)
}
