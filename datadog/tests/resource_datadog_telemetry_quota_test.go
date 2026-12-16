package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

// An org can only have one quota per origin, granularity and scope, so this test uses a combination
// (spans, monthly) that the test org doesn't otherwise use. Quotas are created with
// `enabled = false` so they never limit the test org's ingestion.
func TestAccDatadogTelemetryQuota_Basic(t *testing.T) {
	skipIfNoCassette(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)
	const address = "datadog_telemetry_quota.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogTelemetryQuotaDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogTelemetryQuotaConfig(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogTelemetryQuotaExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "origin", "spans"),
					resource.TestCheckResourceAttr(address, "granularity", "monthly"),
					resource.TestCheckResourceAttr(address, "name", name),
					resource.TestCheckResourceAttr(address, "limit", "1000000"),
					resource.TestCheckResourceAttr(address, "enabled", "false"),
					resource.TestCheckResourceAttr(address, "sampling_rate", "50"),
					resource.TestCheckResourceAttr(address, "sampling_threshold", "100"),
					resource.TestCheckResourceAttr(address, "dropping_threshold", "120"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.#", "1"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.0.threshold", "80"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.0.targets.#", "1"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.0.targets.0", "@test@datadoghq.com"),
					resource.TestCheckResourceAttr(address, "status", "disabled"),
					resource.TestCheckResourceAttrSet(address, "created_at"),
					resource.TestCheckResourceAttrSet(address, "updated_at"),
				),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Rename, raise the limit, remove sampling and replace the notification thresholds.
				Config: testAccCheckDatadogTelemetryQuotaConfigUpdated(name + "-updated"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogTelemetryQuotaExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(address, "name", name+"-updated"),
					resource.TestCheckResourceAttr(address, "limit", "2000000"),
					resource.TestCheckResourceAttr(address, "enabled", "false"),
					resource.TestCheckNoResourceAttr(address, "sampling_rate"),
					resource.TestCheckNoResourceAttr(address, "sampling_threshold"),
					resource.TestCheckResourceAttr(address, "dropping_threshold", "120"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.#", "2"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.0.threshold", "90"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.1.threshold", "100"),
					resource.TestCheckResourceAttr(address, "notification_thresholds.1.targets.#", "2"),
				),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckDatadogTelemetryQuotaConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_telemetry_quota" "foo" {
  origin      = "spans"
  granularity = "monthly"
  name        = %q
  limit       = 1000000
  enabled     = false

  sampling_rate      = 50
  sampling_threshold = 100
  dropping_threshold = 120

  notification_thresholds = [
    {
      threshold = 80
      targets   = ["@test@datadoghq.com"]
    },
  ]
}`, name)
}

func testAccCheckDatadogTelemetryQuotaConfigUpdated(name string) string {
	return fmt.Sprintf(`
resource "datadog_telemetry_quota" "foo" {
  origin      = "spans"
  granularity = "monthly"
  name        = %q
  limit       = 2000000
  enabled     = false

  dropping_threshold = 120

  notification_thresholds = [
    {
      threshold = 90
      targets   = ["@test@datadoghq.com"]
    },
    {
      threshold = 100
      targets   = ["@test@datadoghq.com", "@test2@datadoghq.com"]
    },
  ]
}`, name)
}

func testAccCheckDatadogTelemetryQuotaExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := accProvider.DatadogApiInstances.GetGovernanceConsoleApiV2()
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_telemetry_quota" {
				continue
			}
			id, err := uuid.Parse(r.Primary.ID)
			if err != nil {
				return fmt.Errorf("invalid telemetry quota ID %q: %w", r.Primary.ID, err)
			}
			if _, _, err := api.GetTelemetryQuota(accProvider.Auth, id); err != nil {
				return fmt.Errorf("received an error retrieving telemetry quota %s: %w", id, err)
			}
		}
		return nil
	}
}

func testAccCheckDatadogTelemetryQuotaDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := accProvider.DatadogApiInstances.GetGovernanceConsoleApiV2()
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_telemetry_quota" {
				continue
			}
			id, err := uuid.Parse(r.Primary.ID)
			if err != nil {
				return fmt.Errorf("invalid telemetry quota ID %q: %w", r.Primary.ID, err)
			}
			_, httpResp, err := api.GetTelemetryQuota(accProvider.Auth, id)
			if httpResp != nil && httpResp.StatusCode == 404 {
				continue
			}
			if err != nil {
				return fmt.Errorf("received an error retrieving telemetry quota %s: %w", id, err)
			}
			return fmt.Errorf("telemetry quota %s still exists", id)
		}
		return nil
	}
}
