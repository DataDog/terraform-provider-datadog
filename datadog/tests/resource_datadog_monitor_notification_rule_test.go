package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestAccMonitorNotificationRule_Import(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule(uniq),
			},
			{
				ResourceName:      "datadog_monitor_notification_rule.r",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccMonitorNotificationRule_Create(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "A notification rule name"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "slack-foo"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "jira-bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", fmt.Sprintf("env:%s", uniq)),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "host:abc"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithScope_Create(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule_scope(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "A notification rule name"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "slack-foo"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "jira-bar"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "filter.scope", fmt.Sprintf("env:%s AND team:foo AND service:monitor", uniq)),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithConditionalRecipients_Create(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule_conditionalRecipients(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "A notification rule name"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.conditions.#", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.conditions.0.scope", "transition_type:is_alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.conditions.0.recipients.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.conditions.0.recipients.*", "slack-foo"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.conditions.0.recipients.*", "jira-bar"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.fallback_recipients.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.fallback_recipients.*", "slack-fall"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "conditional_recipients.fallback_recipients.*", "jira-back"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", fmt.Sprintf("env:%s", uniq)),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "host:abc"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithBundleConfig_Create(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule_bundleConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "A notification rule name"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", fmt.Sprintf("env:%s", uniq)),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "host:abc"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.duration", "3600"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.enabled", "true"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithBundleConfigEnabled_Update(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule_bundleConfigBlock(uniq, "duration = 3600\n\t  enabled = true"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.duration", "3600"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.enabled", "true"),
				),
			},
			{
				// The API rejects duration with enabled = false, so duration is removed here.
				Config: testAccCheckDatadogMonitorNotificationRule_bundleConfigBlock(uniq, "enabled = false"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.duration"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.enabled", "false"),
				),
			},
			{
				// Re-enable bundling with a duration after it was disabled.
				Config: testAccCheckDatadogMonitorNotificationRule_bundleConfigBlock(uniq, "duration = 3600\n\t  enabled = true"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.duration", "3600"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.enabled", "true"),
				),
			},
			{
				// Remove duration and the true value together. An empty block is invalid, so the
				// smallest valid config is enabled = false. The update replaces bundle_config, so the
				// stored duration is cleared and the post-apply plan check confirms no diff.
				Config: testAccCheckDatadogMonitorNotificationRule_bundleConfigBlock(uniq, "enabled = false"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.duration"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.enabled", "false"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithBundleConfigEnabledOnly_Create(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				// bundle_config without duration: duration is optional in the API.
				Config: testAccCheckDatadogMonitorNotificationRule_bundleConfigBlock(uniq, "enabled = true"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.enabled", "true"),
					resource.TestCheckNoResourceAttr(
						"datadog_monitor_notification_rule.r", "bundle_config.duration"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithRuleOptions_Create(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule_ruleOptions(uniq, "rule_options = { is_threaded = true }"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "A notification rule name"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", fmt.Sprintf("env:%s", uniq)),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "host:abc"),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "rule_options.is_threaded", "true"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRuleWithRuleOptions_Update(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				// Omitted on create: the API leaves rule_options unset.
				Config: testAccCheckDatadogMonitorNotificationRule_ruleOptions(uniq, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr(
						"datadog_monitor_notification_rule.r", "rule_options.is_threaded"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorNotificationRule_ruleOptions(uniq, "rule_options = { is_threaded = true }"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "rule_options.is_threaded", "true"),
				),
			},
			{
				// Removed from config: the value stored in Datadog is kept.
				Config: testAccCheckDatadogMonitorNotificationRule_ruleOptions(uniq, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "rule_options.is_threaded", "true"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorNotificationRule_ruleOptions(uniq, "rule_options = { is_threaded = false }"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "rule_options.is_threaded", "false"),
				),
			},
		},
	})
}

func TestAccMonitorNotificationRule_Update(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	uniq_updated := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogMonitorNotificationRuleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorNotificationRule(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "A notification rule name"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "slack-foo"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "jira-bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", fmt.Sprintf("env:%s", uniq)),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "host:abc"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorNotificationRule_update(uniq_updated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorNotificationRuleExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor_notification_rule.r", "name", "Updated rule name"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "jira-foo"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "recipients.*", "jira-bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", fmt.Sprintf("env:%s", uniq_updated)),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "host:abc"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor_notification_rule.r", "filter.tags.*", "poke:mon"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorNotificationRule(uniq string) string {
	// Update me to make use of the unique value
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "A notification rule name"
    recipients = ["slack-foo", "jira-bar"]
	filter {
	  tags = ["env:%s", "host:abc"]
	}
}`, uniq)
}

func testAccCheckDatadogMonitorNotificationRule_scope(uniq string) string {
	// Update me to make use of the unique value
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "A notification rule name"
    recipients = ["slack-foo", "jira-bar"]
	filter {
	  scope = "env:%s AND team:foo AND service:monitor"
	}
}`, uniq)
}

func testAccCheckDatadogMonitorNotificationRule_conditionalRecipients(uniq string) string {
	// Update me to make use of the unique value
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "A notification rule name"
    conditional_recipients {
		conditions {
			scope = "transition_type:is_alert"
			recipients = ["slack-foo", "jira-bar"]
		}
		conditions {
			scope = "transition_type:is_recovery"
			recipients = ["slack-foo", "jira-bar"]
		}
		fallback_recipients = ["slack-fall", "jira-back"]
	}
	filter {
	  tags = ["env:%s", "host:abc"]
	}
}`, uniq)
}

func testAccCheckDatadogMonitorNotificationRule_update(uniq string) string {
	// Update me to make use of the unique value
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "Updated rule name"
    recipients = ["jira-foo", "jira-bar"]
	filter {
	  tags = ["env:%s", "host:abc", "poke:mon"]
	}
}`, uniq)
}

func testAccCheckDatadogMonitorNotificationRule_bundleConfig(uniq string) string {
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "A notification rule name"
    recipients = ["slack-foo"]
	filter {
	  tags = ["env:%s", "host:abc"]
	}
	bundle_config {
	  duration = 3600
	  enabled  = true
	}
}`, uniq)
}

func testAccCheckDatadogMonitorNotificationRule_bundleConfigBlock(uniq string, bundleConfig string) string {
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "A notification rule name"
    recipients = ["slack-foo"]
	filter {
	  tags = ["env:%s", "host:abc"]
	}
	bundle_config {
	  %s
	}
}`, uniq, bundleConfig)
}

func testAccCheckDatadogMonitorNotificationRule_ruleOptions(uniq string, ruleOptions string) string {
	return fmt.Sprintf(`resource "datadog_monitor_notification_rule" "r" {
    name = "A notification rule name"
    recipients = ["slack-foo"]
	filter {
	  tags = ["env:%s", "host:abc"]
	}
	%s
}`, uniq, ruleOptions)
}

func testAccCheckDatadogMonitorNotificationRuleDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := MonitorNotificationRuleDestroyHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func MonitorNotificationRuleDestroyHelper(auth context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	err := utils.Retry(2, 10, func() error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "resource_datadog_monitor_notification_rule" {
				continue
			}
			id := r.Primary.ID

			_, httpResp, err := apiInstances.GetMonitorsApiV2().GetMonitorNotificationRule(auth, id)
			if err != nil {
				if httpResp != nil && httpResp.StatusCode == 404 {
					return nil
				}
				return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving MonitorNotificationRule %s", err)}
			}
			return &utils.RetryableError{Prob: "MonitorNotificationRule still exists"}
		}
		return nil
	})
	return err
}

func testAccCheckDatadogMonitorNotificationRuleExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := monitorNotificationRuleExistsHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func monitorNotificationRuleExistsHelper(auth context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type != "resource_datadog_monitor_notification_rule" {
			continue
		}
		id := r.Primary.ID

		_, httpResp, err := apiInstances.GetMonitorsApiV2().GetMonitorNotificationRule(auth, id)
		if err != nil {
			return utils.TranslateClientError(err, httpResp, "error retrieving MonitorNotificationRule")
		}
	}
	return nil
}
