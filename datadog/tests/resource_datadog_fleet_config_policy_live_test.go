package test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

// TestAccDatadogFleetConfigPolicy_LiveOrg2Lifecycle is intentionally live-only.
// Run it with the org2 staging credentials exported through the standard
// DD_TEST_CLIENT_* variables and RECORD=none. The policy is inactive for its
// entire lifetime and targets a deliberately nonexistent non-production host.
func TestAccDatadogFleetConfigPolicy_LiveOrg2Lifecycle(t *testing.T) {
	if os.Getenv("RECORD") != "none" {
		t.Skip("live Fleet Automation config policy lifecycle requires RECORD=none and org2 staging credentials")
	}
	testAccDatadogFleetConfigPolicyLifecycle(t)
}

func TestAccDatadogFleetConfigPolicy_Lifecycle(t *testing.T) {
	if os.Getenv("RECORD") == "none" {
		t.Skip("cassette-backed Fleet Automation config policy lifecycle is not run in live-only mode")
	}
	testAccDatadogFleetConfigPolicyLifecycle(t)
}

func testAccDatadogFleetConfigPolicyLifecycle(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)
	updatedName := name + "-updated"
	query := fmt.Sprintf("env:terraform-fleet-test host:nonexistent-%d", clockFromContext(ctx).Now().Unix())
	updatedQuery := query + " service:provider-test"
	var capturedID string
	cleanupNeeded := true

	// Keep an API-level cleanup in addition to Terraform's normal destroy so a
	// failed intermediate assertion cannot leak a policy in org2 staging.
	t.Cleanup(func() {
		if !cleanupNeeded || capturedID == "" || providers.frameworkProvider.DatadogApiInstances == nil {
			return
		}
		api := providers.frameworkProvider.DatadogApiInstances.GetFleetAutomationApiV2()
		httpResponse, err := api.DeleteFleetConfigPolicyV2(providers.frameworkProvider.Auth, capturedID)
		if err != nil && (httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound) {
			t.Errorf("cleaning up Fleet Automation config policy %s: %v", capturedID, err)
		}
	})

	testCase := resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckFleetConfigPolicyDestroyed(providers.frameworkProvider, &capturedID),
		Steps: []resource.TestStep{
			{
				Config: testAccFleetConfigPolicyConfig(name, "Initial Terraform policy", query, `["team:fleet", "env:test"]`, "info"),
				Check: resource.ComposeTestCheckFunc(
					captureFleetConfigPolicyID(&capturedID),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "name", name),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "description", "Initial Terraform policy"),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "status", "inactive"),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "query", query),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "version", "1"),
					resource.TestCheckResourceAttr("data.datadog_fleet_config_policy.test", "name", name),
					resource.TestCheckResourceAttr("data.datadog_fleet_config_policy.test", "version", "1"),
					checkFleetConfigPolicyInPluralDataSource(&capturedID),
				),
			},
			{
				Config: testAccFleetConfigPolicyConfig(updatedName, "", updatedQuery, `[]`, "warn"),
				Check: resource.ComposeTestCheckFunc(
					checkFleetConfigPolicyIDUnchanged(&capturedID),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "name", updatedName),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "description", ""),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "status", "inactive"),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "query", updatedQuery),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "tags.#", "0"),
					resource.TestCheckResourceAttr("datadog_fleet_config_policy.test", "version", "2"),
					resource.TestCheckResourceAttr("data.datadog_fleet_config_policy.test", "name", updatedName),
					resource.TestCheckResourceAttr("data.datadog_fleet_config_policy.test", "version", "2"),
					checkFleetConfigPolicyInPluralDataSource(&capturedID),
				),
			},
			{
				ResourceName:      "datadog_fleet_config_policy.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	}
	resource.Test(t, testCase)
	if !t.Failed() {
		cleanupNeeded = false
	}
}

func testAccFleetConfigPolicyConfig(name, description, query, tagsHCL, logLevel string) string {
	return fmt.Sprintf(`
resource "datadog_fleet_config_policy" "test" {
  name        = %q
  description = %q
  status      = "inactive"
  query       = %q
  tags        = %s

  config_operations = jsonencode([
    {
      file_op   = "merge-patch"
      file_path = "/datadog.yaml"
      patch = {
        log_level = %q
      }
    }
  ])
}

data "datadog_fleet_config_policy" "test" {
  id = datadog_fleet_config_policy.test.id
}

data "datadog_fleet_config_policies" "all" {
  depends_on = [datadog_fleet_config_policy.test]
}
`, name, description, query, tagsHCL, logLevel)
}

func captureFleetConfigPolicyID(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources["datadog_fleet_config_policy.test"]
		if !ok || resourceState.Primary.ID == "" {
			return fmt.Errorf("Fleet Automation config policy ID was not set")
		}
		*capturedID = resourceState.Primary.ID
		return nil
	}
}

func checkFleetConfigPolicyIDUnchanged(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources["datadog_fleet_config_policy.test"]
		if !ok {
			return fmt.Errorf("Fleet Automation config policy resource not found in state")
		}
		if resourceState.Primary.ID != *capturedID {
			return fmt.Errorf("Fleet Automation config policy ID changed from %s to %s", *capturedID, resourceState.Primary.ID)
		}
		return nil
	}
}

func checkFleetConfigPolicyInPluralDataSource(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		dataState, ok := state.RootModule().Resources["data.datadog_fleet_config_policies.all"]
		if !ok {
			return fmt.Errorf("plural Fleet Automation config policies data source not found in state")
		}
		count, err := strconv.Atoi(dataState.Primary.Attributes["policies.#"])
		if err != nil {
			return fmt.Errorf("invalid plural config policy count: %w", err)
		}
		for i := 0; i < count; i++ {
			if dataState.Primary.Attributes[fmt.Sprintf("policies.%d.id", i)] == *capturedID {
				return nil
			}
		}
		return fmt.Errorf("config policy %s was not returned by the plural data source", *capturedID)
	}
}

func testAccCheckFleetConfigPolicyDestroyed(provider *fwprovider.FrameworkProvider, capturedID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *capturedID == "" {
			return nil
		}
		api := provider.DatadogApiInstances.GetFleetAutomationApiV2()
		// A second DELETE is a deterministic cassette assertion: it must return
		// 404 if Terraform's destroy already deleted the policy.
		deleteResponse, deleteErr := api.DeleteFleetConfigPolicyV2(provider.Auth, *capturedID)
		if deleteErr == nil || deleteResponse == nil || deleteResponse.StatusCode != http.StatusNotFound {
			return fmt.Errorf("config policy %s still existed after Terraform destroy", *capturedID)
		}
		if isRecording() || isReplaying() {
			return nil
		}

		_, httpResponse, err := api.GetFleetConfigPolicyV2(provider.Auth, *capturedID)
		if err == nil || httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound {
			return fmt.Errorf("config policy %s still exists after deletion", *capturedID)
		}
		list, _, err := api.ListFleetConfigPoliciesV2(provider.Auth)
		if err != nil {
			return fmt.Errorf("listing config policies after deletion: %w", err)
		}
		for _, policy := range list.GetData() {
			if policy.GetId() == *capturedID {
				return fmt.Errorf("config policy %s still appears in list results", *capturedID)
			}
		}
		return nil
	}
}
