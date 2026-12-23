package test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/datadog"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV1"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestAccDatadogMonitor_Basic(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfig(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_group_delay", "500"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "evaluation_delay", "700"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "1.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "priority", "3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "draft_status", "published"),
				),
			},
		},
	})
}

func TestAccDatadogMonitorServiceCheck_Basic(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorServiceCheckConfig(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "service check"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", `"custom.check".by("environment:foo").last(2).count_by_status()`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_host_delay", "600"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "evaluation_delay", "700"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.unknown", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.ok", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "priority", "3"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_BasicNoTresholdOrPriority(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigNoThresholdsOrPriority(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "bar:baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "priority", ""),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_Updated(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	monitorNameUpdated := monitorName + "-updated"
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfig(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "escalation_message", "the situation has escalated @pagerduty"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_group_delay", "500"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_host_delay", "300"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "evaluation_delay", "700"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "1.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_audit", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "timeout_h", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "include_tags", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "priority", "3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "draft_status", "published"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigUpdated(monitorNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorNameUpdated),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "a different message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:bar,host:bar} by {host} > 3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "escalation_message", "the situation has escalated! @pagerduty"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_host_delay", "900"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "evaluation_delay", "800"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "no_data_timeframe", "20"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notification_preset_name", "show_all"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "40"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "0"),
					resource.TestCheckNoResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "2.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_audit", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "timeout_h", "10"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "include_tags", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz:qux"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "quux"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "priority", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "draft_status", "draft"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigMetricAlertNotUpdated(monitorNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.complex_metric_alert_example_monitor", "type", "metric alert"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigQueryAlertNotUpdated(monitorNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.complex_query_alert_example_monitor", "type", "query alert"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_UpdatedToRemoveTags(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	monitorNameUpdated := monitorName + "-updated"
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfig(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "escalation_message", "the situation has escalated @pagerduty"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notification_preset_name", "hide_query"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_group_delay", "500"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_host_delay", "300"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "evaluation_delay", "700"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "1.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_audit", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "timeout_h", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "include_tags", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigUpdatedWithPriorityRemoved(monitorNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorNameUpdated),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "a different message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:bar,host:bar} by {host} > 3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "escalation_message", "the situation has escalated! @pagerduty"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notification_preset_name", "show_all"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_host_delay", "900"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "evaluation_delay", "800"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "no_data_timeframe", "20"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "40"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "0"),
					resource.TestCheckNoResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "2.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_audit", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "timeout_h", "10"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "include_tags", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "require_full_window", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "priority", ""),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigMetricAlertNotUpdated(monitorNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.complex_metric_alert_example_monitor", "type", "metric alert"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigQueryAlertNotUpdated(monitorNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.complex_query_alert_example_monitor", "type", "query alert"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_TrimWhitespace(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigWhitespace(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "1.5"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_Basic_float_int(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigInts(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "1"),
				),
			},

			{
				Config: testAccCheckDatadogMonitorConfigIntsMixed(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "3"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "2"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_Log(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigLogAlert(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "log alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "logs(\"service:foo AND type:error\").index(\"main\").rollup(\"count\").by(\"source\").last(\"5m\") > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "on_missing_data", ""),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "group_retention_duration", ""),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "enable_logs_sample", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "groupby_simple_monitor", "true"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_LogMultiAlert(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigLogMultiAlert(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "log alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "logs(\"service:foo AND type:error\").index(\"main\").rollup(\"count\").by(\"source,status\").last(\"5m\") > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "on_missing_data", "show_no_data"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "group_retention_duration", "2d"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "enable_logs_sample", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "groupby_simple_monitor", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_by.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_by.0", "status"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_NoThresholdWindows(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigNoThresholdWindows(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "message", "test"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "type", "query alert"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_ThresholdWindows(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigThresholdWindows(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query",
						"avg(last_1h):anomalies(avg:system.cpu.system{name:cassandra}, 'basic', 3, direction='above', alert_window='last_5m', interval=20, count_default_zero='true') >= 1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_no_data", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_interval", "60"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_occurrences", "5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "renotify_statuses.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "alert"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "renotify_statuses.*", "warn"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.warning_recovery", "0.25"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_thresholds.0.critical_recovery", "0.5"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "notify_audit", "false"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "timeout_h", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "include_tags", "true"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_threshold_windows.0.recovery_window", "last_5m"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "monitor_threshold_windows.0.trigger_window", "last_5m"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_ComposeWithSyntheticsTest(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorComposeWithSyntheticsTest(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_synthetics_test.foo", "name", monitorName),
					resource.TestCheckResourceAttrSet(
						"datadog_monitor.bar", "query"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_FormulaFunction(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorFormulaFunction(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.event_query.#", "2"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_FormulaFunction_Cost(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogCostMonitorFormulaFunction(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.cloud_cost_query.#", "1"),
				),
			},
		},
	})
}

// Cost alerts still accept cloud_cost_query with a metrics data source; it must read back as cloud_cost_query.
func TestAccDatadogMonitor_FormulaFunction_CostMetricsSource(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)
	config := testAccCheckDatadogCostMonitorMetricsSource(monitorName)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.cloud_cost_query.#", "2"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.cloud_cost_query.1.data_source", "metrics"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.cloud_cost_query.1.aggregator", "sum"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.metric_query.#", "0"),
				),
			},
			{Config: config, PlanOnly: true},
		},
	})
}

// TestAccDatadogMonitor_DynamicEmptyVariables exercises the wrapper-module pattern
// from https://github.com/DataDog/terraform-provider-datadog/issues/3149 where a
// `dynamic "variables"` block produces a single empty `variables {}` block (no
// inner cloud_cost_query / event_query). Before the fix, this caused
// `terraform plan` to crash inside buildMonitorStruct with
// `interface conversion: interface {} is nil, not map[string]interface {}`.
// The empty block must result in no `variables` field on the API request,
// which is the same behavior as omitting the block entirely.
func TestAccDatadogMonitor_DynamicEmptyVariables(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorDynamicEmptyVariables(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "metric alert"),
					// The empty `variables {}` block produces zero entries on
					// the API side, so state should reflect zero
					// cloud_cost_query entries inside the (single) variables
					// block.
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.cloud_cost_query.#", "0"),
				),
			},
		},
	})
}

// testAccCheckDatadogMonitorDynamicEmptyVariables mirrors the wrapper-module
// pattern that triggered issue #3149: an outer `dynamic "variables"` that
// always produces one block, with an inner `dynamic "cloud_cost_query"` that
// resolves to an empty list. The result is a single `variables {}` block with
// no inner content — exactly the input shape that crashes buildMonitorStruct
// without the nil-guard fix.
func testAccCheckDatadogMonitorDynamicEmptyVariables(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%[1]s"
  type    = "metric alert"
  message = "%[1]s"

  query = "avg(last_1h):avg:system.load.5{*} > 4"

  monitor_thresholds {
    critical = "4"
  }

  dynamic "variables" {
    # Always create exactly one variables block, like the wrapper module
    # in issue #3149 does when monitoring_variables is non-null.
    for_each = [{ cloud_cost_queries = [] }]
    content {
      dynamic "cloud_cost_query" {
        # cloud_cost_queries is empty, so this produces zero inner blocks.
        for_each = variables.value.cloud_cost_queries
        content {
          data_source = cloud_cost_query.value.data_source
          name        = cloud_cost_query.value.name
          query       = cloud_cost_query.value.query
          aggregator  = cloud_cost_query.value.aggregator
        }
      }
    }
  }
}`, uniq)
}

func TestAccDatadogMonitor_FormulaFunction_ApmMetrics(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogApmMetricsMonitorFormulaFunction(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "apm-metric alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.data_source", "apm_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.stat", "error_rate"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.service", "my-service"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.operation_name", "my-operation"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.query_filter", "env:prod"),
				),
			},
			{
				Config: testAccCheckDatadogApmMetricsMonitorFormulaFunctionUpdated(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "apm-metric alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.data_source", "apm_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.stat", "latency_p95"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.service", "updated-service"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.resource_name", "my-resource"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.span_kind", "server"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.operation_mode", "union"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.group_by.#", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.group_by.0", "operation_name"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.group_by.1", "env"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.operation_name", ""),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "variables.0.apm_metrics_query.0.query_filter", ""),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorDestroy(accProvider func() (*schema.Provider, error)) func(*terraform.State) error {
	return func(s *terraform.State) error {
		provider, _ := accProvider()
		providerConf := provider.Meta().(*datadog.ProviderConfiguration)
		apiInstances := providerConf.DatadogApiInstances
		auth := providerConf.Auth

		if err := destroyMonitorHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func testAccCheckDatadogMonitorWithRestrictionRoleDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := destroyMonitorHelper(auth, s, apiInstances); err != nil {
			return err
		}
		if err := destroyRoleHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func testAccCheckDatadogMonitorExists(accProvider func() (*schema.Provider, error)) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		provider, _ := accProvider()
		providerConf := provider.Meta().(*datadog.ProviderConfiguration)
		apiInstances := providerConf.DatadogApiInstances
		auth := providerConf.Auth

		if err := existsHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func TestAccDatadogMonitor_ZeroDelay(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigZeroDelay(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "query", "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "new_host_delay", "0"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_RestrictedRoles(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorConfigRestrictedRoles(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "restricted_roles.#", "1"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorConfigRestrictedRolesRemoved(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "restricted_roles.#", "0"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_SchedulingOptions(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithSchedulingOptions(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.evaluation_window.0.day_starts", "04:00"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.evaluation_window.0.month_starts", "1"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorWithSchedulingOptions(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "metric alert"
  message = "a message"
  priority = 3

  query = "avg(current_1mo):avg:system.load.5{*} > 0.5"

  monitor_thresholds {
	critical = "0.5"
  }

  scheduling_options {
	evaluation_window {
	  day_starts   = "04:00"
	  month_starts = 1
	}
  }
}`, uniq)
}

func testAccCheckDatadogMonitorWithEmptySchedulingOptions(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%[1]s"
  type = "metric alert"
  message = "%[1]s"
  priority = 3

  query = "avg(last_1h):avg:system.load.5{*} > 4"

  monitor_thresholds {
	critical = "4"
  }

  scheduling_options {}
}`, uniq)
}

func TestAccDatadogMonitor_EmptySchedulingOptions(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithEmptySchedulingOptions(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_SchedulingOptionsHourStart(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithSchedulingOptionsHourStart(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.evaluation_window.0.hour_starts", "0"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.evaluation_window.0.timezone", "Europe/Amsterdam"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorWithSchedulingOptionsHourStart(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "metric alert"
  message = "a message"
  priority = 3

  query = "avg(current_1h):avg:system.load.5{*} > 0.5"

  monitor_thresholds {
	critical = "0.5"
  }

  scheduling_options {
	evaluation_window {
	  hour_starts = "0"
	  timezone = "Europe/Amsterdam"
	}
  }
}`, uniq)
}

func TestAccDatadogMonitor_SchedulingOptionsCustomSchedule(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithSchedulingOptionsCustomSchedule(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.custom_schedule.0.recurrence.0.rrule", "FREQ=DAILY;INTERVAL=1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.custom_schedule.0.recurrence.0.timezone", "America/New_York"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.custom_schedule.0.recurrence.0.start", "2023-11-10T12:31:00"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorWithSchedulingOptionsCustomSchedule(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "metric alert"
  message = "a message"
  priority = 3

  query = "avg(last_1h):avg:system.load.5{*} > 0.5"

  monitor_thresholds {
	critical = "0.5"
  }

  on_missing_data = "show_no_data"

  scheduling_options {
	custom_schedule {
		recurrence {
			rrule = "FREQ=DAILY;INTERVAL=1"
			timezone = "America/New_York"
			start = "2023-11-10T12:31:00"
		}
	}
  }
}`, uniq)
}

func TestAccDatadogMonitor_SchedulingOptionsCustomScheduleNoStart(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithSchedulingOptionsCustomSchedule(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.custom_schedule.0.recurrence.0.rrule", "FREQ=DAILY;INTERVAL=1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "scheduling_options.0.custom_schedule.0.recurrence.0.timezone", "America/New_York"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"
  priority = 3

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning = "1.0"
	critical = "2.0"
	warning_recovery = "0.5"
	critical_recovery = "1.5"
  }

  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  new_group_delay = 500
  evaluation_delay = 700
  include_tags = true
  require_full_window = true
  tags = ["foo:bar", "baz"]
  notification_preset_name = "hide_query"
  draft_status = "published"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigDuplicateTags(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"
  priority = 3

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning = "1.0"
	critical = "2.0"
	warning_recovery = "0.5"
	critical_recovery = "1.5"
  }

  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  new_group_delay = 500
  evaluation_delay = 700
  include_tags = true
  require_full_window = true
  tags = ["foo:bar", "baz", "foo:thebar"]
  notification_preset_name = "hide_query"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigNoTag(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"
  priority = 3

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning = "1.0"
	critical = "2.0"
	warning_recovery = "0.5"
	critical_recovery = "1.5"
  }

  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  new_group_delay = 500
  evaluation_delay = 700
  include_tags = true
  require_full_window = true
  notification_preset_name = "hide_query"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigNoThresholdsOrPriority(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  notify_no_data = false
  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  include_tags = true
  require_full_window = true
  tags = ["foo:bar", "bar:baz"]
}`, uniq)
}

func testAccCheckDatadogMonitorServiceCheckConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "service check"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"
  priority = 3

  query = "\"custom.check\".by(\"environment:foo\").last(2).count_by_status()"

  monitor_thresholds {
	warning = 1
	critical = 1
	unknown = 1
	ok = 1
  }

  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  new_host_delay = 600
  evaluation_delay = 700
  include_tags = true
  require_full_window = true
  tags = ["foo:bar", "baz"]
}`, uniq)
}

func testAccCheckDatadogMonitorConfigInts(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name               = "%s"
  type               = "query alert"
  message            = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning           = 1
	warning_recovery  = 0
	critical          = 2
	critical_recovery = 1
  }

  notify_no_data    = false
  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit        = false
  timeout_h           = 1
  include_tags        = true
  require_full_window = true

  tags = ["foo:bar", "baz"]
}`, uniq)
}

func testAccCheckDatadogMonitorConfigIntsMixed(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name               = "%s"
  type               = "query alert"
  message            = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 3"

  monitor_thresholds {
	warning           = 1
	warning_recovery  = 0.5
	critical          = 3.0
	critical_recovery = 2
  }

  notify_no_data    = false
  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit        = false
  timeout_h           = 1
  include_tags        = true
  require_full_window = true

  tags = ["foo:bar", "baz"]
}`, uniq)
}

func testAccCheckDatadogMonitorConfigUpdated(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "a different message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated! @pagerduty"
  priority = 1

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:bar,host:bar} by {host} > 3"

  monitor_thresholds {
	ok                = "0.0"
	warning           = "1.0"
	warning_recovery  = "0.5"
	critical          = "3.0"
	critical_recovery = "2.5"
  }

  notify_no_data = true
  new_host_delay = 900
  evaluation_delay = 800
  no_data_timeframe = 20
  renotify_interval = 40
  notify_audit = true
  timeout_h = 10
  include_tags = false
  require_full_window = false
  tags = ["baz:qux", "quux"]
  notification_preset_name = "show_all"
  draft_status = "draft"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigUpdatedWithPriorityRemoved(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "a different message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated! @pagerduty"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:bar,host:bar} by {host} > 3"

  monitor_thresholds {
	ok                = "0.0"
	warning           = "1.0"
	warning_recovery  = "0.5"
	critical          = "3.0"
	critical_recovery = "2.5"
  }

  notify_no_data = true
  new_host_delay = 900
  evaluation_delay = 800
  no_data_timeframe = 20
  renotify_interval = 40
  notify_audit = true
  timeout_h = 10
  include_tags = false
  require_full_window = false
  notification_preset_name = "show_all"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigMetricAlertNotUpdated(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "complex_metric_alert_example_monitor" {
  name = "%s"
  type = "metric alert"
  message = "a message"
  priority = 3

  query = "change(min(last_1m),last_5m):sum:org.eclipse.jetty.servlet.ServletContextHandler.5xx_responses{example,framework:chronos} + sum:org.eclipse.jetty.servlet.ServletContextHandler.4xx_responses{example,framework:chronos} + sum:org.eclipse.jetty.servlet.ServletContextHandler.3xx_responses{example,framework:chronos} > 5"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigQueryAlertNotUpdated(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "complex_query_alert_example_monitor" {
  name = "%s"
  type = "query alert"
  message = "a message"
  priority = 3

  query = "change(min(last_1m),last_5m):sum:org.eclipse.jetty.servlet.ServletContextHandler.5xx_responses{example,framework:chronos} + sum:org.eclipse.jetty.servlet.ServletContextHandler.4xx_responses{example,framework:chronos} + sum:org.eclipse.jetty.servlet.ServletContextHandler.3xx_responses{example,framework:chronos} > 5"
}`, uniq)
}

func testAccCheckDatadogMonitorConfigWhitespace(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = <<EOF
some message Notify: @hipchat-channel
EOF
  escalation_message = <<EOF
the situation has escalated @pagerduty
EOF
  query = <<EOF
avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2
EOF
  monitor_thresholds {
	ok = "0.0"
	warning = "1.0"
	warning_recovery = "0.5"
	critical = "2.0"
	critical_recovery = "1.5"
  }

  notify_no_data = false
  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  include_tags = true
}`, uniq)
}

func testAccCheckDatadogMonitorConfigLogAlert(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "log alert"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"

  query = "logs(\"service:foo AND type:error\").index(\"main\").rollup(\"count\").by(\"source\").last(\"5m\") > 2"

  monitor_thresholds {
	warning = "1.0"
	critical = "2.0"
  }

  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  new_host_delay = 600
  evaluation_delay = 700
  include_tags = true
  require_full_window = true
  tags = ["foo:bar", "baz"]
  enable_logs_sample = true
  groupby_simple_monitor = true
}`, uniq)
}

func testAccCheckDatadogMonitorConfigLogMultiAlert(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "log alert"
  message = "some message Notify: @hipchat-channel"
  escalation_message = "the situation has escalated @pagerduty"

  query = "logs(\"service:foo AND type:error\").index(\"main\").rollup(\"count\").by(\"source,status\").last(\"5m\") > 2"

  monitor_thresholds {
	warning = "1.0"
	critical = "2.0"
  }

  renotify_interval = 60
  renotify_occurrences = 5
  renotify_statuses = ["alert", "warn"]

  notify_audit = false
  timeout_h = 1
  group_retention_duration = "2d"
  on_missing_data = "show_no_data"
  new_host_delay = 600
  evaluation_delay = 700
  include_tags = true
  require_full_window = true
  tags = ["foo:bar", "baz"]
  enable_logs_sample = true
  notify_by = ["status"]
}`, uniq)
}

func testAccCheckDatadogMonitorConfigNoThresholdWindows(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
	name = "%s"
	type = "query alert"
	message = "test"
	query = "avg(last_1h):anomalies(avg:system.cpu.system{name:cassandra}, 'basic', 2, direction='above') >= 1"
	monitor_thresholds {
	  ok = "0.0"
	  warning = "0.5"
	  warning_recovery = "0.25"
	  critical = "1.0"
	  critical_recovery = "0.5"
	}

	notify_no_data = false
	renotify_interval = 60
	renotify_occurrences = 5
	renotify_statuses = ["alert", "warn"]

	notify_audit = false
	timeout_h = 1
	include_tags = true
}`, uniq)
}

func testAccCheckDatadogMonitorConfigThresholdWindows(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
	name = "%s"
	type = "query alert"
	message = "some message Notify: @hipchat-channel"
	escalation_message = "the situation has escalated @pagerduty"
	query = "avg(last_1h):anomalies(avg:system.cpu.system{name:cassandra}, 'basic', 3, direction='above', alert_window='last_5m', interval=20, count_default_zero='true') >= 1"
	monitor_thresholds {
		ok = 0
		warning = 0.5
		warning_recovery = 0.25
		critical = 1
		critical_recovery = 0.5
	}

	notify_no_data = false
	renotify_interval = 60
	renotify_occurrences = 5
	renotify_statuses = ["alert", "warn"]

	notify_audit = false
	timeout_h = 1
	include_tags = true

	monitor_threshold_windows {
		recovery_window = "last_5m"
		trigger_window = "last_5m"
	}
}`, uniq)
}

func testAccCheckDatadogMonitorComposeWithSyntheticsTest(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "metric alert"
  message = "test"

  query = "avg(last_5m):max:system.load.1{*} by {host} > 100"

  monitor_thresholds {
      critical = 100
  }
}

resource "datadog_synthetics_test" "foo" {
	type = "api"

	request_definition {
		method = "GET"
		url = "https://docs.datadoghq.com"
		timeout = 60
	}

	assertion {
		type = "statusCode"
		operator = "isNot"
		target = "500"
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		tick_every = 900
		min_failure_duration = 10
		min_location_failed = 1
	}

	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "foo", "env:test"]

	status = "live"
}

resource "datadog_monitor" "bar" {
  	name = "%s-composite"
  	type = "composite"
  	message = "test"
	query = "${datadog_monitor.foo.id} || ${datadog_synthetics_test.foo.monitor_id}"
	validate = false
}`, uniq, uniq, uniq)
}

func testAccCheckDatadogCostMonitorFormulaFunction(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "cost alert"
  message = "test"

  query = "formula(\"query1\").last(\"30d\").anomaly(direction=\"both\") > 6"

  variables {
  	cloud_cost_query {
		data_source = "cloud_cost"
		name        = "query1"
		query 	    = "sum:aws.cost.amortized{servicename: ec2} by {account}"
		aggregator  = "sum"
	}
  }

  monitor_thresholds {
      critical = 6
  }
}
`, uniq)
}

func testAccCheckDatadogCostMonitorMetricsSource(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%s"
  type    = "cost alert"
  message = "test"
  query   = "formula(\"query1 + query2\").last(\"30d\").anomaly(direction=\"both\") > 6"

  variables {
    cloud_cost_query {
      data_source = "cloud_cost"
      name        = "query1"
      query       = "sum:aws.cost.amortized{servicename: ec2} by {account}"
      aggregator  = "sum"
    }
    cloud_cost_query {
      data_source = "metrics"
      name        = "query2"
      query       = "sum:system.cpu.user{*} by {account}"
      aggregator  = "sum"
    }
  }

  monitor_thresholds {
    critical = 6
  }
}
`, uniq)
}

func testAccCheckDatadogApmMetricsMonitorFormulaFunction(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "apm-metric alert"
  message = "test"

  query = "formula(\"query1\").rollup(\"avg\").last(\"5m\") > 0.1"

  variables {
  	apm_metrics_query {
		data_source    = "apm_metrics"
		stat           = "error_rate"
		name           = "query1"
		service        = "my-service"
		operation_name = "my-operation"
		query_filter   = "env:prod"
	}
  }

  monitor_thresholds {
      critical = 0.1
  }
}
`, uniq)
}

func testAccCheckDatadogApmMetricsMonitorFormulaFunctionUpdated(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "apm-metric alert"
  message = "test"

  query = "formula(\"query1\").rollup(\"avg\").last(\"5m\") > 500"

  variables {
  	apm_metrics_query {
		data_source    = "apm_metrics"
		stat           = "latency_p95"
		name           = "query1"
		service        = "updated-service"
		resource_name  = "my-resource"
		span_kind      = "server"
		operation_mode = "union"
		group_by       = ["operation_name", "env"]
	}
  }

  monitor_thresholds {
      critical = 500
  }
}
`, uniq)
}

func testAccCheckDatadogMonitorFormulaFunction(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "rum alert"
  message = "test"

  query = "formula(\"var1 + var2\").last(\"5m\") > 100"

  variables {
  	event_query {
		data_source = "rum"
		name        = "var1"
		indexes     = ["*"]
		compute {
			aggregation = "count"
		}
		search {
			query = "@browser.name:Firefox"
		}
	}
	event_query {
		data_source = "rum"
		name        = "var2"
		indexes     = ["*"]
		compute {
			aggregation = "count"
		}
		search {
			query = "@browser.name:Chrome"
		}
	}
  }

  monitor_thresholds {
      critical = 100
  }
}
`, uniq)
}

func testAccCheckDatadogMonitorConfigZeroDelay(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning = "1.0"
	critical = "2.0"
	warning_recovery = "0.5"
	critical_recovery = "1.5"
  }

  new_host_delay = 0
}`, uniq)
}

func testAccCheckDatadogMonitorConfigRestrictedRoles(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_role" "foo" {
  name      = "%s"
}

resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"
  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	critical = "2.0"
  }

  restricted_roles = ["${datadog_role.foo.id}"]
}`, uniq, uniq)
}

func testAccCheckDatadogMonitorConfigRestrictedRolesRemoved(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name = "%s"
  type = "query alert"
  message = "some message Notify: @hipchat-channel"
  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	critical = "2.0"
  }
  restricted_roles = []
}`, uniq)
}

func destroyMonitorHelper(ctx context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type != "datadog_monitor" {
			continue
		}

		err := utils.Retry(2, 10, func() error {
			i, _ := strconv.ParseInt(r.Primary.ID, 10, 64)
			_, httpresp, err := apiInstances.GetMonitorsApiV1().GetMonitor(ctx, i)
			if err != nil {
				if httpresp != nil && httpresp.StatusCode == 404 {
					return nil
				}
				return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving Monitor %s", err)}
			}
			return &utils.RetryableError{Prob: "Monitor still exists"}
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func destroyRoleHelper(ctx context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type != "datadog_role" {
			continue
		}

		err := utils.Retry(2, 10, func() error {
			_, httpresp, err := apiInstances.GetRolesApiV2().GetRole(ctx, r.Primary.ID)
			if err != nil {
				if httpresp != nil && httpresp.StatusCode == 404 {
					return nil
				}
				return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving role %s", err)}
			}
			return &utils.RetryableError{Prob: "Role still exists"}
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func existsHelper(ctx context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type != "datadog_monitor" {
			continue
		}
		i, _ := strconv.ParseInt(r.Primary.ID, 10, 64)
		_, httpresp, err := apiInstances.GetMonitorsApiV1().GetMonitor(ctx, i)
		if err != nil {
			return utils.TranslateClientError(err, httpresp, "error retrieving monitor")
		}
	}
	return nil
}

func TestAccDatadogMonitor_DefaultTags(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	accProvider := testAccProvider(t, accProviders)
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ // New tags are correctly added and duplicates are kept
				Config: testAccCheckDatadogMonitorConfigDuplicateTags(uniqueEntityName(ctx, t)),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"default_key": "default_value",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "4"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:thebar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "default_key:default_value"),
				),
			},
			{ // Resource tags take precedence over default tags and duplicates stay
				Config: testAccCheckDatadogMonitorConfigDuplicateTags(uniqueEntityName(ctx, t)),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"foo": "not_bar",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:thebar"),
				),
			},
			{ // Resource tags take precedence over default tags, but new tags are added
				Config: testAccCheckDatadogMonitorConfig(uniqueEntityName(ctx, t)),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"foo":     "not_bar",
						"new_tag": "new_value",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "new_tag:new_value"),
				),
			},
			{ // Tags without any value work correctly
				Config: testAccCheckDatadogMonitorConfig(uniqueEntityName(ctx, t)),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"no_value": "",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "no_value"),
				),
			},
			{ // Tags with colons in the value work correctly
				Config: testAccCheckDatadogMonitorConfig(uniqueEntityName(ctx, t)),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"repo_url": "https://github.com/repo/path",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "3"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "baz"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "foo:bar"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "repo_url:https://github.com/repo/path"),
				),
			},
			{ // Works with monitors without a tag attribute
				Config: testAccCheckDatadogMonitorConfigNoTag(uniqueEntityName(ctx, t)),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"default_key": "default_value",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "default_key:default_value"),
				),
			},
		},
	})
}

// testAccCheckDatadogMonitorConfigIgnoreTagKeys builds a monitor whose "team" tag key is
// listed in ignore_tag_keys. envTag/teamTag let each test step change either the ignored
// ("team") or the normally-managed ("env") tag so we can prove the helper only pins the
// ignored one.
func testAccCheckDatadogMonitorConfigIgnoreTagKeys(uniq, envTag, teamTag string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%s"
  type    = "query alert"
  message = "some message Notify: @hipchat-channel"
  query   = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
    critical = "2.0"
  }

  tags            = ["env:%s", "team:%s"]
  ignore_tag_keys = ["team"]
}`, uniq, envTag, teamTag)
}

// testAccCheckDatadogMonitorConfigTagsOnlyNoValidate is testAccCheckDatadogMonitorConfigTagsOnly with
// validate = false. The provider-level ignore tests set validate=false so plan does not call
// /monitor/validate: that call is idempotent and fires once per plan cycle, and the cassette replay
// matcher consumes each recorded interaction exactly once, so a run that does one extra plan cycle
// desyncs the cassette ("requested interaction not found"). Dropping the call removes that flakiness
// without affecting the ignore_tag_keys behavior under test.
func testAccCheckDatadogMonitorConfigTagsOnlyNoValidate(uniq, envTag, teamTag string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name     = "%s"
  type     = "query alert"
  message  = "some message Notify: @hipchat-channel"
  query    = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"
  validate = false

  monitor_thresholds {
    critical = "2.0"
  }

  tags = ["env:%s", "team:%s"]
}`, uniq, envTag, teamTag)
}

// testAccCheckDatadogMonitorConfigIgnoreEnvTagKeysNoValidate is testAccCheckDatadogMonitorConfigIgnoreEnvTagKeys
// with validate = false, for the same cassette-stability reason as testAccCheckDatadogMonitorConfigTagsOnlyNoValidate.
func testAccCheckDatadogMonitorConfigIgnoreEnvTagKeysNoValidate(uniq, envTag, teamTag string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name     = "%s"
  type     = "query alert"
  message  = "some message Notify: @hipchat-channel"
  query    = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"
  validate = false

  monitor_thresholds {
    critical = "2.0"
  }

  tags            = ["env:%s", "team:%s"]
  ignore_tag_keys = ["env"]
}`, uniq, envTag, teamTag)
}

// TestAccDatadogMonitor_IgnoreTagKeys is the integration test for the ignore_tag_keys feature.
// It drives a real plan/apply cycle (replayed from a cassette) so the resource schema input,
// the tagDiff CustomizeDiff, and the utils.StripIgnoredTags helper are all exercised together
// the same way they run for a user. The unit tests in utils/tags_test.go cover StripIgnoredTags
// in isolation; this proves the wiring end to end.
func TestAccDatadogMonitor_IgnoreTagKeys(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{ // Create: no prior state, so StripIgnoredTags returns the plan tags unchanged and both are written.
				Config: testAccCheckDatadogMonitorConfigIgnoreTagKeys(monitorName, "prod", "original"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "env:prod"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "team:original"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "ignore_tag_keys.#", "1"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "ignore_tag_keys.*", "team"),
				),
			},
			{ // Change ONLY the ignored "team" tag. tagDiff -> StripIgnoredTags pins it back to the
				// state value, so the plan is empty (no API write) and the tag stays "original".
				Config: testAccCheckDatadogMonitorConfigIgnoreTagKeys(monitorName, "prod", "changed"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "env:prod"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "team:original"),
				),
			},
			{ // Control: change a NON-ignored tag ("env") alongside the ignored one. env:dev flows
				// through normally; team stays pinned to "original", proving only ignored keys are held.
				Config: testAccCheckDatadogMonitorConfigIgnoreTagKeys(monitorName, "dev", "changed"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "env:dev"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.foo", "tags.*", "team:original"),
				),
			},
		},
	})
}

// testAccCheckDatadogMonitorConfigTagsOnly is the provider-level counterpart to
// testAccCheckDatadogMonitorConfigIgnoreTagKeys: the resource sets tags but declares NO
// ignore_tag_keys of its own, so the ignored keys come entirely from the provider block.
func testAccCheckDatadogMonitorConfigTagsOnly(uniq, envTag, teamTag string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%s"
  type    = "query alert"
  message = "some message Notify: @hipchat-channel"
  query   = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
    critical = "2.0"
  }

  tags = ["env:%s", "team:%s"]
}`, uniq, envTag, teamTag)
}

// testAccCheckDatadogMonitorConfigIgnoreEnvTagKeys sets a resource-level ignore_tag_keys of ["env"],
// used to prove a resource list is unioned with the provider-level ignore_tag_keys.
func testAccCheckDatadogMonitorConfigIgnoreEnvTagKeys(uniq, envTag, teamTag string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%s"
  type    = "query alert"
  message = "some message Notify: @hipchat-channel"
  query   = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
    critical = "2.0"
  }

  tags            = ["env:%s", "team:%s"]
  ignore_tag_keys = ["env"]
}`, uniq, envTag, teamTag)
}

// TestAccDatadogMonitor_ProviderIgnoreTagKeys proves the provider-level ignore_tag_keys is inherited
// by a resource that declares no ignore_tag_keys of its own (SDKv2 path, ignoreTagKeysDiff reading
// providerConf.IgnoreTagKeys). Same three-step shape as TestAccDatadogMonitor_IgnoreTagKeys, but the
// ignored key "team" is configured on the provider block instead of the resource.
func TestAccDatadogMonitor_ProviderIgnoreTagKeys(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	// The harness configures the provider it gets from ProviderFactories, so Exists/CheckDestroy
	// must read Meta() off that SAME (provider-ignore-configured) instance, not the base provider.
	ignoreProvider := withIgnoreTagKeys(testAccProvider(t, accProviders), []string{"team"})

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		ProviderFactories: map[string]func() (*schema.Provider, error){
			"datadog": ignoreProvider,
		},
		CheckDestroy: testAccCheckDatadogMonitorDestroy(ignoreProvider),
		Steps: []resource.TestStep{
			{ // create: no prior state, both tags written; resource declares no ignore_tag_keys
				Config: testAccCheckDatadogMonitorConfigTagsOnlyNoValidate(monitorName, "prod", "original"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(ignoreProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "env:prod"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "team:original"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "ignore_tag_keys.#", "0"),
				),
			},
			{ // change the provider-ignored "team" tag: pinned back to state, plan is empty
				Config: testAccCheckDatadogMonitorConfigTagsOnlyNoValidate(monitorName, "prod", "changed"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(ignoreProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "env:prod"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "team:original"),
				),
			},
			{ // control: a NON-ignored tag ("env") flows through while "team" stays pinned
				Config: testAccCheckDatadogMonitorConfigTagsOnlyNoValidate(monitorName, "dev", "changed"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(ignoreProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "env:dev"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "team:original"),
				),
			},
		},
	})
}

// TestAccDatadogMonitor_ProviderIgnoreTagKeysOverride proves a resource-level ignore_tag_keys
// (["env"]) is UNIONED with the provider-level list (["team"]) for that resource: after the
// change, both "env" (resource list) and "team" (provider list) are pinned.
func TestAccDatadogMonitor_ProviderIgnoreTagKeysOverride(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	ignoreProvider := withIgnoreTagKeys(testAccProvider(t, accProviders), []string{"team"})

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		ProviderFactories: map[string]func() (*schema.Provider, error){
			"datadog": ignoreProvider,
		},
		CheckDestroy: testAccCheckDatadogMonitorDestroy(ignoreProvider),
		Steps: []resource.TestStep{
			{ // create: both tags written; resource overrides provider with ignore_tag_keys = ["env"]
				Config: testAccCheckDatadogMonitorConfigIgnoreEnvTagKeysNoValidate(monitorName, "prod", "original"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(ignoreProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "env:prod"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "team:original"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "ignore_tag_keys.*", "env"),
				),
			},
			{ // change BOTH keys: both are pinned — "env" (resource list) and "team" (provider list, unioned)
				Config: testAccCheckDatadogMonitorConfigIgnoreEnvTagKeysNoValidate(monitorName, "staging", "changed"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(ignoreProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "env:prod"),
					resource.TestCheckTypeSetElemAttr("datadog_monitor.foo", "tags.*", "team:original"),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_WithRestrictionPolicy(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniqueName := uniqueEntityName(ctx, t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		PreCheck:                 func() { testAccPreCheck(t) },
		CheckDestroy:             testAccCheckDatadogMonitorWithRestrictionRoleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithRestrictionPolicy(uniqueEntityName(ctx, t)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "name", uniqueName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "message", "some message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_restriction_policy.baz", "bindings.0.principals.#", "2"),
				),
			},
			// Refresh state to capture restricted_roles created by restriction policy
			{
				RefreshState: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "restricted_roles.#", "1"),
				),
			},
			// A monitor resource update should not clear restricted_roles when the field is not defined
			{
				Config: testAccCheckDatadogMonitorWithRestrictionPolicyUpdated(uniqueEntityName(ctx, t)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "name", uniqueName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "message", "updated message Notify: @hipchat-channel"),
					resource.TestCheckResourceAttr(
						"datadog_restriction_policy.baz", "bindings.0.principals.#", "2"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "restricted_roles.#", "1"),
				),
			},
			// Removing restriction policy resource should wipe out restricted_roles
			{
				Config: testAccCheckDatadogMonitorWithRestrictionPolicyDestroyed(uniqueEntityName(ctx, t)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "name", uniqueName),
				),
			},
			// Refresh state to capture restricted_roles deleted by restriction policy
			{
				RefreshState: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "restricted_roles.#", "0"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorWithRestrictionPolicy(uniqueName string) string {
	return fmt.Sprintf(`
		resource "datadog_role" "foo" {
			name      = "%s"
		}
		resource "datadog_monitor" "bar" {
			name = "%s"
			type = "query alert"
			message = "some message Notify: @hipchat-channel"
			query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

			monitor_thresholds {
				critical = "2.0"
			}
		}
        resource "datadog_restriction_policy" "baz" {
            resource_id = "monitor:${datadog_monitor.bar.id}"
            bindings {
              principals = ["org:4dee724d-00cc-11ea-a77b-570c9d03c6c5","role:${datadog_role.foo.id}"]
              relation = "editor"
            }
        }`, uniqueName, uniqueName)
}

func testAccCheckDatadogMonitorWithRestrictionPolicyUpdated(uniqueName string) string {
	return fmt.Sprintf(`
		resource "datadog_role" "foo" {
			name      = "%s"
		}
		resource "datadog_monitor" "bar" {
			name = "%s"
			type = "query alert"
			message = "updated message Notify: @hipchat-channel"
			query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

			monitor_thresholds {
				critical = "2.0"
			}
		}
        resource "datadog_restriction_policy" "baz" {
            resource_id = "monitor:${datadog_monitor.bar.id}"
            bindings {
              principals = ["org:4dee724d-00cc-11ea-a77b-570c9d03c6c5","role:${datadog_role.foo.id}"]
              relation = "editor"
            }
        }`, uniqueName, uniqueName)
}

func testAccCheckDatadogMonitorWithRestrictionPolicyDestroyed(uniqueName string) string {
	return fmt.Sprintf(`
		resource "datadog_role" "foo" {
			name      = "%s"
		}
		resource "datadog_monitor" "bar" {
			name = "%s"
			type = "query alert"
			message = "updated message Notify: @hipchat-channel"
			query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

			monitor_thresholds {
				critical = "2.0"
			}
		}`, uniqueName, uniqueName)
}

func testAccCheckDatadogMonitorWithTagConfig(uniqueName string, tagKey string) string {
	return fmt.Sprintf(`
		resource "datadog_monitor_config_policy" "foo" {
			policy_type = "tag"
			tag_policy {
				tag_key          = "%s"
				tag_key_required = true
				valid_tag_values = ["bar"]
			}
		}
		resource "datadog_monitor" "bar" {
			name = "%s"
			type = "query alert"
			message = "updated message Notify: @hipchat-channel"
			query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

			monitor_thresholds {
				critical = "2.0"
			}
		}`, tagKey, uniqueName)
}

func TestAccDatadogMonitor_WithTagConfig(t *testing.T) {
	ctx, accProviders := testAccProviders(context.Background(), t)
	accProvider := testAccProvider(t, accProviders)
	uniqueName := uniqueEntityName(ctx, t)
	uniqueTagKey := fmt.Sprintf(`tag_key_%s`, uniqueName)
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		ProviderFactories: map[string]func() (*schema.Provider, error){
			"datadog": withDefaultTags(accProvider, map[string]interface{}{
				uniqueTagKey: "bar",
			}),
		},
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorWithTagConfig(uniqueName, uniqueTagKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.bar", "tags.#", "1"),
					resource.TestCheckTypeSetElemAttr(
						"datadog_monitor.bar", "tags.*", fmt.Sprintf(`%s:bar`, uniqueTagKey)),
				),
			},
		},
	})
}

func TestAccDatadogMonitor_Assets(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorAssetsConfigClassic(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.#", "2"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.name", "Datadog Runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.url", "/notebook/1234"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.category", "runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.resource_key", "1234"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.resource_type", "notebook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.1.name", "Confluence Runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.1.url", "https://datadoghq.atlassian.net/wiki/spaces/ENG/pages/12345/Runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.1.category", "runbook"),
				),
			},
			{
				Config: testAccCheckDatadogMonitorAssetsConfigUpdated(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "name", monitorName),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "type", "query alert"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.#", "3"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.name", "Datadog Runbook 2"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.url", "/notebook/5678"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.category", "runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.resource_key", "5678"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.0.resource_type", "notebook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.1.name", "Confluence Runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.1.url", "https://datadoghq.atlassian.net/wiki/spaces/ENG/pages/12345/Runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.1.category", "runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.2.name", "Google Doc Runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.2.url", "https://docs.google.com/runbook"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "assets.2.category", "runbook"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorAssetsConfigClassic(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%s"
  type    = "query alert"
  message = "some message Notify: @hipchat-channel"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning  = "1.0"
	critical = "2.0"
  }

  assets {
	name               = "Datadog Runbook"
	url                = "/notebook/1234"
	category           = "runbook"
	resource_key       = "1234"
	resource_type      = "notebook"
  }

  assets {
	name               = "Confluence Runbook"
	url                = "https://datadoghq.atlassian.net/wiki/spaces/ENG/pages/12345/Runbook"
	category           = "runbook"
  }
}`, uniq)
}

func testAccCheckDatadogMonitorAssetsConfigUpdated(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%s"
  type    = "query alert"
  message = "some message Notify: @hipchat-channel"

  query = "avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2"

  monitor_thresholds {
	warning  = "1.0"
	critical = "2.0"
  }

  assets {
	name               = "Datadog Runbook 2"
	url                = "/notebook/5678"
	category           = "runbook"
	resource_key       = "5678"
	resource_type      = "notebook"
  }

  assets {
	name               = "Confluence Runbook"
	url                = "https://datadoghq.atlassian.net/wiki/spaces/ENG/pages/12345/Runbook"
	category           = "runbook"
  }

  assets {
	name               = "Google Doc Runbook"
	url                = "https://docs.google.com/runbook"
	category           = "runbook"
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataQuality_Basic tests basic data quality monitor functionality
func TestAccDatadogMonitor_DataQuality_Basic(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataQualityMonitorBasic(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "type", "data-quality alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "query", `formula("query1").last("30m") > 1000`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "variables.0.data_quality_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "variables.0.data_quality_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "variables.0.data_quality_query.0.data_source", "data_quality_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_basic", "variables.0.data_quality_query.0.measure", "row_count"),
				),
			},
		},
	})
}

func testAccCheckDatadogDataQualityMonitorBasic(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_quality_basic" {
  name    = "%s"
  type    = "data-quality alert"
  message = "Data quality threshold exceeded"
  query   = "formula(\"query1\").last(\"30m\") > 1000"

  monitor_thresholds {
    critical = 1000
  }

  variables {
    data_quality_query {
      name        = "query1"
      data_source = "data_quality_metrics"
      measure     = "row_count"
      filter      = "search for column where `+"`"+`database:production AND table:users`+"`"+`"
      group_by    = ["entity_id"]
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataQuality_WithoutMonitorOptions tests that monitors work without monitor_options block
// This verifies that optional monitor_options can be omitted entirely
func TestAccDatadogMonitor_DataQuality_WithoutMonitorOptions(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataQualityMonitorWithoutOptions(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "type", "data-quality alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "query", `formula("query1").last("30m") > 129600`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.0.data_quality_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.0.data_quality_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.0.data_quality_query.0.data_source", "data_quality_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.0.data_quality_query.0.measure", "freshness"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.0.data_quality_query.0.schema_version", "0.0.1"),
					// Verify monitor_options is not present (optional block omitted)
					resource.TestCheckNoResourceAttr(
						"datadog_monitor.data_quality_no_options", "variables.0.data_quality_query.0.monitor_options.#"),
				),
			},
		},
	})
}

func testAccCheckDatadogDataQualityMonitorWithoutOptions(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_quality_no_options" {
  name                     = "%s"
  type                     = "data-quality alert"
  message                  = <<-EOT
    {{#is_alert}}
    To debug this alert, 
    1. Follow the error logs and see what errors the stream is encountering. 
    2. If you do not find any errors, check that the table is being referenced by DBT entities because Pyairbyte is only triggered in those cases.
    
    {{/is_alert}}
    
    {{#is_renotify}}
    {{table.name}} is still stale and has not been refreshed since {{eval "round(value/86400, 2)"}} days.
    {{/is_renotify}}
    
    {{#is_alert_recovery}}
    {{table.name}} had a successful sync and is fresh!
    {{/is_alert_recovery}}
    
    
    [View stream error logs](https://app.datadoghq.com/logs?query=service:%%28mortar-luigi-runner%%20OR%%20mortar-kubernetes-job%%29%%20-status:debug%%20stream_name:{{eval "strip(table.name, '_airbyte_raw_')"}}&agg_m=count&agg_m_source=base&agg_t=count&cols=host%%2Cservice&fromUser=true&index=mortar%%2Cdata-eng&messageDisplay=inline&refresh_mode=sliding&storage=hot&stream_sort=desc&viz=stream&from_ts=1770298423747&to_ts=1770903223747&live=true)
    [View lineage](https://app.datadoghq.com/data-obs/lineage?anchors=search%%20for%%20%%2A%%20where%%20%%60name%%3A{{table.name}}%%60&fromUser=false&group_id=&mode=map&scope_types=&start=1769778454487&end=1770383254487&paused=false)
    
    @slack-dna-integrations-ops-low-prio
  EOT
  query                    = "formula(\"query1\").last(\"30m\") > 129600"
  new_host_delay           = 300
  notification_preset_name = "hide_all"
  notify_no_data           = false
  priority                 = "3"
  renotify_interval        = 1440
  renotify_statuses        = ["alert"]
  require_full_window      = false
  tags                     = [
    "team:analytics-data-platform-integrations",
    "terraform:true",
    "terraform_path:prod/data-and-analytics-integrations",
    "terraform_repo:DataDog/terraform-config",
  ]

  monitor_thresholds {
    critical = "129600"
  }

  variables {
    data_quality_query {
      data_source    = "data_quality_metrics"
      filter         = "search for database_table where `+"`"+`name:_airbyte_raw_* -schema:(staging_* OR test_*)`+"`"+`"
      group_by       = [
        "entity_id",
        "table",
        "schema",
        "database",
      ]
      measure        = "freshness"
      name           = "query1"
      schema_version = "0.0.1"

      # monitor_options block is optional and can be omitted
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataQuality_EmptyMonitorOptions tests that monitors work with empty monitor_options blocks
// This verifies the fix for the bug where empty monitor_options blocks cause panics
func TestAccDatadogMonitor_DataQuality_EmptyMonitorOptions(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataQualityMonitorEmptyOptions(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "type", "data-quality alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "query", `formula("query1").last("30m") > 1000`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "variables.0.data_quality_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "variables.0.data_quality_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "variables.0.data_quality_query.0.data_source", "data_quality_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_options", "variables.0.data_quality_query.0.measure", "row_count"),
					// Verify monitor_options is not present (empty blocks are not returned by API and not preserved in state)
					resource.TestCheckNoResourceAttr(
						"datadog_monitor.data_quality_empty_options", "variables.0.data_quality_query.0.monitor_options.#"),
				),
				// Empty optional blocks cause a harmless drift - config has it but state doesn't
				// This is expected behavior: empty blocks are skipped when sending to API
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccCheckDatadogDataQualityMonitorEmptyOptions(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_quality_empty_options" {
  name    = "%s"
  type    = "data-quality alert"
  message = "Data quality threshold exceeded"
  query   = "formula(\"query1\").last(\"30m\") > 1000"

  monitor_thresholds {
    critical = 1000
  }

  variables {
    data_quality_query {
      name        = "query1"
      data_source = "data_quality_metrics"
      measure     = "row_count"
      filter      = "search for column where `+"`"+`database:production AND table:users`+"`"+`"
      group_by    = ["entity_id"]
      
      # Empty monitor_options block - should work with the fix
      monitor_options {
        group_by_columns = []
      }
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataQuality_WithMonitorOptions tests that monitors work with fully populated monitor_options
// This verifies all monitor_options fields are properly handled
func TestAccDatadogMonitor_DataQuality_WithMonitorOptions(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataQualityMonitorWithOptions(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "type", "data-quality alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "query", `formula("query1").last("30m") > 1000`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.0.data_source", "data_quality_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.0.measure", "row_count"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.0.schema_version", "0.0.1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.0.monitor_options.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_with_options", "variables.0.data_quality_query.0.monitor_options.0.sensitivity", "2.5"),
				),
			},
		},
	})
}

func testAccCheckDatadogDataQualityMonitorWithOptions(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_quality_with_options" {
  name    = "%s"
  type    = "data-quality alert"
  message = "Data quality threshold exceeded"
  query   = "formula(\"query1\").last(\"30m\") > 1000"

  monitor_thresholds {
    critical = 1000
  }

  variables {
    data_quality_query {
      name           = "query1"
      data_source    = "data_quality_metrics"
      measure        = "row_count"
      filter         = "search for column where `+"`"+`database:production AND table:users`+"`"+`"
      schema_version = "0.0.1"
      scope          = "database:production"
      group_by       = ["entity_id"]

      monitor_options {
        custom_sql          = "SELECT * FROM table"
        custom_where        = "database = 'production'"
        group_by_columns   = ["column1", "column2"]
        crontab_override   = "0 0 * * *"
        model_type_override = "freshness"
        sensitivity         = 2.5
      }
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataQuality_EmptyGroupBy tests that monitors work with empty group_by arrays
// This verifies empty arrays are handled safely
func TestAccDatadogMonitor_DataQuality_EmptyGroupBy(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataQualityMonitorEmptyGroupBy(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "type", "data-quality alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "query", `formula("query1").last("30m") > 1000`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "variables.0.data_quality_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "variables.0.data_quality_query.0.name", "query1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "variables.0.data_quality_query.0.data_source", "data_quality_metrics"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "variables.0.data_quality_query.0.measure", "row_count"),
					// Verify group_by is not set when empty
					resource.TestCheckNoResourceAttr(
						"datadog_monitor.data_quality_empty_group_by", "variables.0.data_quality_query.0.group_by.#"),
				),
			},
		},
	})
}

func testAccCheckDatadogDataQualityMonitorEmptyGroupBy(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_quality_empty_group_by" {
  name    = "%s"
  type    = "data-quality alert"
  message = "Data quality threshold exceeded"
  query   = "formula(\"query1\").last(\"30m\") > 1000"

  monitor_thresholds {
    critical = 1000
  }

  variables {
    data_quality_query {
      name        = "query1"
      data_source = "data_quality_metrics"
      measure     = "row_count"
      filter      = "search for column where `+"`"+`database:production AND table:users`+"`"+`"
      group_by    = []
    }
  }
}`, uniq)
}

func TestAccDatadogMonitor_AggregateAugmentedQuery(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorAggregateAugmentedConfig(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "name", monitorName),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "type", "metric alert"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.0.data_source", "aggregate_augmented_query"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.0.name", "query1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.0.augment_reference_table.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.0.base_metrics_query.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.0.join_condition.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_augmented", "variables.0.aggregate_augmented_query.0.join_condition.0.join_type", "inner"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorAggregateAugmentedConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "aggregate_augmented" {
  name    = "%s"
  type    = "query alert"
  message = "aggregate augmented test"
  query   = "formula(\"query1\").rollup(\"sum\").last(\"5m\") > 124"

  monitor_thresholds {
    critical = "124"
  }

  variables {
    aggregate_augmented_query {
      name        = "query1"
      data_source = "aggregate_augmented_query"

      augment_reference_table {
        name         = "filter_query"
        data_source  = "reference_table"
        table_name   = "test_table"
        columns {
          name = "org_id"
        }
        columns {
          name = "name"
        }
      }

      base_metrics_query {
        data_source = "metrics"
        name        = "query1"
        query       = "avg:dd{*} by {org_id}.as_count()"
      }

      join_condition {
        augment_attribute = "org_id"
        base_attribute    = "org_id"
        join_type         = "inner"
      }

      compute {
        name        = "compute_result"
        aggregation = "max"
      }

      group_by {
        facet  = "org_id"
        source = "filter_query"
      }
      group_by {
        facet  = "name"
        source = "filter_query"
      }
    }
  }
}`, uniq)
}

func TestAccDatadogMonitor_AggregateFilteredQuery(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogMonitorAggregateFilteredConfig(monitorName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "name", monitorName),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "type", "metric alert"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.0.aggregate_filtered_query.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.0.aggregate_filtered_query.0.data_source", "aggregate_filtered_query"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.0.aggregate_filtered_query.0.name", "query1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.0.aggregate_filtered_query.0.filter_reference_table.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.0.aggregate_filtered_query.0.base_metrics_query.#", "1"),
					resource.TestCheckResourceAttr("datadog_monitor.aggregate_filtered", "variables.0.aggregate_filtered_query.0.filters.#", "1"),
				),
			},
		},
	})
}

func testAccCheckDatadogMonitorAggregateFilteredConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "aggregate_filtered" {
  name    = "%s"
  type    = "query alert"
  message = "aggregate filtered test"
  query   = "formula(\"query1\").rollup(\"sum\").last(\"5m\") > 124"

  monitor_thresholds {
    critical = "124"
  }

  variables {
    aggregate_filtered_query {
      name        = "query1"
      data_source = "aggregate_filtered_query"

      filter_reference_table {
        name         = "filter_query"
        data_source  = "reference_table"
        table_name   = "test_table"
        columns {
          name = "org_id"
        }
        columns {
          name = "name"
        }
      }

      base_metrics_query {
        data_source = "metrics"
        name        = "query1"
        query       = "avg:dd{*} by {org_id}.as_count()"
      }

      filters {
        base_attribute   = "org_id"
        filter_attribute = "org_id"
      }
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataJobs_Basic tests basic data-jobs monitor functionality
func TestAccDatadogMonitor_DataJobs_Basic(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataJobsMonitorBasic(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "type", "data-jobs alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "query", `formula("failed_runs(run_query)").by(job_name,workspace_name).last(10d) > 0`),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "variables.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "variables.0.data_jobs_query.#", "1"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "variables.0.data_jobs_query.0.name", "run_query"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "variables.0.data_jobs_query.0.jobs_query", "job_name:*"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "variables.0.data_jobs_query.0.job_type", "databricks.job"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_basic", "variables.0.data_jobs_query.0.query_dialect", "metric"),
				),
			},
		},
	})
}

func testAccCheckDatadogDataJobsMonitorBasic(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_jobs_basic" {
  name    = "%s"
  type    = "data-jobs alert"
  message = "Data jobs alert triggered"
  query   = "formula(\"failed_runs(run_query)\").by(job_name,workspace_name).last(10d) > 0"

  monitor_thresholds {
    critical = 0
  }

  variables {
    data_jobs_query {
      name          = "run_query"
      jobs_query    = "job_name:*"
      job_type      = "databricks.job"
      query_dialect = "metric"
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataJobs_CustomJobType tests that custom.ol.* job types are accepted
func TestAccDatadogMonitor_DataJobs_CustomJobType(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataJobsMonitorCustomJobType(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_custom_type", "name", monitorName),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_custom_type", "type", "data-jobs alert"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_custom_type", "variables.0.data_jobs_query.0.job_type", "custom.ol.my_pipeline"),
					resource.TestCheckResourceAttr(
						"datadog_monitor.data_jobs_custom_type", "variables.0.data_jobs_query.0.query_dialect", "metric"),
				),
			},
		},
	})
}

func testAccCheckDatadogDataJobsMonitorCustomJobType(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_jobs_custom_type" {
  name    = "%s"
  type    = "data-jobs alert"
  message = "Custom data-jobs alert"
  query   = "formula(\"failed_runs(run_query)\").by(job_name).last(1h) > 0"

  monitor_thresholds {
    critical = 0
  }

  variables {
    data_jobs_query {
      name          = "run_query"
      jobs_query    = "service:my-service"
      job_type      = "custom.ol.my_pipeline"
      query_dialect = "metric"
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataJobs_Aastra verifies that existing Aastra monitor configurations
// retain their deprecated alert_on_every_failure setting across refresh and apply.
func TestAccDatadogMonitor_DataJobs_Aastra(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)
	resourceName := "datadog_monitor.data_jobs_aastra"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataJobsMonitorAastra(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "data-jobs alert"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_jobs_query.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_jobs_query.0.jobs_query", "search for databricks_job"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_jobs_query.0.query_dialect", "aastra"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_jobs_query.0.run_filter", "env:prod"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_jobs_query.0.monitor_options.0.alert_on_every_failure", "true"),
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

func testAccCheckDatadogDataJobsMonitorAastra(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_jobs_aastra" {
  name    = "%s"
  type    = "data-jobs alert"
  message = "Data jobs alert triggered"
  query   = "formula(\"failed_runs(run_query)\").by(name,workspace_name,entity_id).last(1d) > 0"

  monitor_thresholds {
    critical = 0
  }

  variables {
    data_jobs_query {
      name          = "run_query"
      jobs_query    = "search for databricks_job"
      job_type      = "databricks.job"
      query_dialect = "aastra"
      run_filter    = "env:prod"

      monitor_options {
        alert_on_every_failure = true
      }
    }
  }
}`, uniq)
}

// TestAccDatadogMonitor_DataJobs_Duration tests a job duration monitor, whose
// variable is a data quality query with the duration measure
func TestAccDatadogMonitor_DataJobs_Duration(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)
	resourceName := "datadog_monitor.data_jobs_duration"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogDataJobsMonitorDuration(monitorName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "data-jobs alert"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_jobs_query.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.0.measure", "duration"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.0.filter", "search for databricks_job"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.0.run_filter", "env:prod"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.0.group_by.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.0.monitor_options.0.detection_type", "anomaly"),
					resource.TestCheckResourceAttr(resourceName, "variables.0.data_quality_query.0.monitor_options.0.consecutive_runs", "2"),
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

func testAccCheckDatadogDataJobsMonitorDuration(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "data_jobs_duration" {
  name    = "%s"
  type    = "data-jobs alert"
  message = "Data jobs duration alert triggered"
  query   = "formula(\"job_duration(run_query)\").detection(anomaly).by(name,workspace_name,entity_id) > 0"

  variables {
    data_quality_query {
      name           = "run_query"
      data_source    = "data_quality_metrics"
      schema_version = "0.0.1"
      measure        = "duration"
      filter         = "search for databricks_job"
      run_filter     = "env:prod"
      group_by       = ["name", "workspace_name", "entity_id"]

      monitor_options {
        detection_type   = "anomaly"
        consecutive_runs = 2
      }
    }
  }
}`, uniq)
}

func TestAccDatadogMonitor_Import_OnMissingData_Conflict(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)

	var monitorID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_5_0),
		},
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					id, err := createOnMissingDataMonitor(ctx, providers.frameworkProvider, monitorName)
					if err != nil {
						t.Fatalf("failed to create on-missing-data monitor: %s", err)
					}
					monitorID = id
				},
				Config:          `provider "datadog" {}`,
				ResourceName:    "datadog_monitor.foo",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
				ImportStateIdFunc: func(_ *terraform.State) (string, error) {
					return monitorID, nil
				},
				GenerateConfig: true,
			},
		},
	})
}

func createOnMissingDataMonitor(ctx context.Context, p *fwprovider.FrameworkProvider, monitorName string) (string, error) {
	thresholds := datadogV1.NewMonitorThresholds()
	thresholds.SetCritical(2.0)

	options := datadogV1.NewMonitorOptions()
	options.SetThresholds(*thresholds)
	options.SetOnMissingData(datadogV1.ONMISSINGDATAOPTION_SHOW_AND_NOTIFY_NO_DATA)

	monitor := datadogV1.NewMonitor(
		"avg(last_1h):avg:aws.ec2.cpu{environment:foo,host:foo} by {host} > 2",
		datadogV1.MONITORTYPE_QUERY_ALERT,
	)
	monitor.SetName(monitorName)
	monitor.SetMessage("some message Notify: @hipchat-channel")
	monitor.SetOptions(*options)

	created, _, err := p.DatadogApiInstances.GetMonitorsApiV1().CreateMonitor(p.Auth, *monitor)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(created.GetId(), 10), nil
}

// Requires an org with the `monitors-dynamic-thresholds` feature flag to record/run.
func TestAccDatadogMonitor_MetricQueryVariable(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	monitorName := uniqueEntityName(ctx, t)
	accProvider := testAccProvider(t, accProviders)
	config := testAccCheckDatadogMonitorMetricQueryVariable(monitorName)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      testAccCheckDatadogMonitorDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogMonitorExists(accProvider),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.metric_query.#", "2"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.metric_query.1.data_source", "metrics"),
					resource.TestCheckResourceAttr("datadog_monitor.foo", "variables.0.cloud_cost_query.#", "0"),
				),
			},
			{Config: config, PlanOnly: true},
			{ResourceName: "datadog_monitor.foo", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"validate"}},
		},
	})
}

// Mirrors a dynamic-threshold monitor created in the UI (no aggregator sent).
func testAccCheckDatadogMonitorMetricQueryVariable(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_monitor" "foo" {
  name    = "%[1]s"
  type    = "query alert"
  message = "hello alerting talks"
  query   = "formula(\"query1 + query2\").rollup(\"avg\").last(\"10m\") > threshold"

  monitor_thresholds {
    critical_query = "formula(\"2 * query1 + query2\").rollup(\"avg\").last(\"1w\").multiplier(1.25)"
  }

  variables {
    metric_query {
      data_source = "metrics"
      name        = "query1"
      query       = "avg:container.cpu.usage.dist{service:alerting-scheduler} by {kube_cluster_name}"
    }
    metric_query {
      data_source = "metrics"
      name        = "query2"
      query       = "avg:container.cpu.usage.dist{service:alerting-scheduler} by {kube_cluster_name}"
    }
  }
}`, uniq)
}
