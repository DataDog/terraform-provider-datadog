package test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

// TestAccDatadogFleetAccessScope_LiveOrg2Lifecycle is intentionally live-only.
// Run it with the org2 staging credentials exported through the standard
// DD_TEST_CLIENT_* variables and RECORD=none. The scope targets a deliberately
// nonexistent host, so it never covers real Agents.
func TestAccDatadogFleetAccessScope_LiveOrg2Lifecycle(t *testing.T) {
	if os.Getenv("RECORD") != "none" {
		t.Skip("live Fleet Automation access scope lifecycle requires RECORD=none and org2 staging credentials")
	}
	testAccDatadogFleetAccessScopeLifecycle(t)
}

func TestAccDatadogFleetAccessScope_Lifecycle(t *testing.T) {
	if os.Getenv("RECORD") == "none" {
		t.Skip("cassette-backed Fleet Automation access scope lifecycle is not run in live-only mode")
	}
	testAccDatadogFleetAccessScopeLifecycle(t)
}

func testAccDatadogFleetAccessScopeLifecycle(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	description := uniqueEntityName(ctx, t)
	updatedDescription := description + "-updated"
	query := fmt.Sprintf("env:terraform-fleet-test host:nonexistent-%d", clockFromContext(ctx).Now().Unix())
	var capturedID string
	cleanupNeeded := true

	// Keep an API-level cleanup in addition to Terraform's normal destroy so a
	// failed intermediate assertion cannot leak a scope in org2 staging.
	t.Cleanup(func() {
		if !cleanupNeeded || capturedID == "" || providers.frameworkProvider.DatadogApiInstances == nil {
			return
		}
		id, err := uuid.Parse(capturedID)
		if err != nil {
			return
		}
		api := providers.frameworkProvider.DatadogApiInstances.GetFleetAutomationApiV2()
		httpResponse, err := api.DeleteFleetAccessScopeV2(providers.frameworkProvider.Auth, id)
		if err != nil && (httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound) {
			t.Errorf("cleaning up Fleet Automation access scope %s: %v", capturedID, err)
		}
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckFleetAccessScopeDestroyed(providers.frameworkProvider, &capturedID),
		Steps: []resource.TestStep{
			{
				Config: testAccFleetAccessScopeConfig(description, query, false, true),
				Check: resource.ComposeTestCheckFunc(
					captureFleetAccessScopeID(&capturedID),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "description", description),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "query", query),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "features.upgrade", "false"),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "features.configure", "true"),
					checkFleetAccessScopeRestrictionPolicy(&capturedID),
					resource.TestCheckResourceAttr("data.datadog_fleet_access_scope.test", "description", description),
					resource.TestCheckResourceAttr("data.datadog_fleet_access_scope.test", "features.configure", "true"),
					checkFleetAccessScopeInPluralDataSource(&capturedID),
				),
			},
			{
				// Changing every attribute updates the scope in place, and removing the query clears it.
				Config: testAccFleetAccessScopeConfig(updatedDescription, "", true, false),
				Check: resource.ComposeTestCheckFunc(
					checkFleetAccessScopeIDUnchanged(&capturedID),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "description", updatedDescription),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "query", ""),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "features.upgrade", "true"),
					resource.TestCheckResourceAttr("datadog_fleet_access_scope.test", "features.configure", "false"),
					resource.TestCheckResourceAttr("data.datadog_fleet_access_scope.test", "description", updatedDescription),
					checkFleetAccessScopeInPluralDataSource(&capturedID),
				),
			},
			{
				ResourceName:      "datadog_fleet_access_scope.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
	if !t.Failed() {
		cleanupNeeded = false
	}
}

func testAccFleetAccessScopeConfig(description, query string, upgrade, configure bool) string {
	queryLine := ""
	if query != "" {
		queryLine = fmt.Sprintf("query       = %q", query)
	}
	return fmt.Sprintf(`
data "datadog_current_user" "me" {}

resource "datadog_fleet_access_scope" "test" {
  description = %q
  %s
  features = {
    upgrade   = %t
    configure = %t
  }
}

resource "datadog_restriction_policy" "test" {
  resource_id = "fleet-scope:${datadog_fleet_access_scope.test.id}"
  bindings {
    relation   = "viewer"
    principals = ["org:${data.datadog_current_user.me.org_id}"]
  }
  bindings {
    relation   = "editor"
    principals = ["user:${data.datadog_current_user.me.id}"]
  }
}

data "datadog_fleet_access_scope" "test" {
  id = datadog_fleet_access_scope.test.id
}

data "datadog_fleet_access_scopes" "all" {
  depends_on = [datadog_fleet_access_scope.test]
}
`, description, queryLine, upgrade, configure)
}

func captureFleetAccessScopeID(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources["datadog_fleet_access_scope.test"]
		if !ok || resourceState.Primary.ID == "" {
			return fmt.Errorf("Fleet Automation access scope ID was not set")
		}
		*capturedID = resourceState.Primary.ID
		return nil
	}
}

func checkFleetAccessScopeIDUnchanged(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources["datadog_fleet_access_scope.test"]
		if !ok {
			return fmt.Errorf("Fleet Automation access scope resource not found in state")
		}
		if resourceState.Primary.ID != *capturedID {
			return fmt.Errorf("Fleet Automation access scope ID changed from %s to %s", *capturedID, resourceState.Primary.ID)
		}
		return nil
	}
}

func checkFleetAccessScopeRestrictionPolicy(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		policyState, ok := state.RootModule().Resources["datadog_restriction_policy.test"]
		if !ok {
			return fmt.Errorf("restriction policy resource not found in state")
		}
		if want := "fleet-scope:" + *capturedID; policyState.Primary.Attributes["resource_id"] != want {
			return fmt.Errorf("restriction policy resource_id is %q, want %q", policyState.Primary.Attributes["resource_id"], want)
		}
		return nil
	}
}

func checkFleetAccessScopeInPluralDataSource(capturedID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		dataState, ok := state.RootModule().Resources["data.datadog_fleet_access_scopes.all"]
		if !ok {
			return fmt.Errorf("plural Fleet Automation access scopes data source not found in state")
		}
		count, err := strconv.Atoi(dataState.Primary.Attributes["scopes.#"])
		if err != nil {
			return fmt.Errorf("invalid plural access scope count: %w", err)
		}
		for i := 0; i < count; i++ {
			if dataState.Primary.Attributes[fmt.Sprintf("scopes.%d.id", i)] == *capturedID {
				return nil
			}
		}
		return fmt.Errorf("access scope %s was not returned by the plural data source", *capturedID)
	}
}

func testAccCheckFleetAccessScopeDestroyed(provider *fwprovider.FrameworkProvider, capturedID *string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if *capturedID == "" {
			return nil
		}
		id, err := uuid.Parse(*capturedID)
		if err != nil {
			return fmt.Errorf("invalid access scope ID %q: %w", *capturedID, err)
		}
		api := provider.DatadogApiInstances.GetFleetAutomationApiV2()
		// Terraform versions issue different numbers of GETs, which shifts replayed
		// responses; DELETE has a fixed call count, so a second DELETE must 404.
		deleteResponse, deleteErr := api.DeleteFleetAccessScopeV2(provider.Auth, id)
		if deleteErr == nil || deleteResponse == nil || deleteResponse.StatusCode != http.StatusNotFound {
			return fmt.Errorf("access scope %s still existed after Terraform destroy", *capturedID)
		}
		if isRecording() || isReplaying() {
			return nil
		}

		_, httpResponse, err := api.GetFleetAccessScopeV2(provider.Auth, id)
		if err == nil || httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound {
			return fmt.Errorf("access scope %s still exists after Terraform destroy", *capturedID)
		}
		return nil
	}
}
