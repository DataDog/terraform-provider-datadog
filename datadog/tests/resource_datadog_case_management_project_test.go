package test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccDatadogCaseManagementProject_Basic(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name, key := uniqueEntityName(ctx, t), uniqueCaseManagementProjectKey(ctx, t)
	const address = "datadog_case_management_project.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogCaseManagementProjectDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccDatadogCaseManagementProjectConfig(name, key, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(address, "id"),
					resource.TestCheckResourceAttr(address, "name", name),
					resource.TestCheckResourceAttr(address, "key", key),
					resource.TestCheckResourceAttr(address, "default_work_type_id", "00000000-0000-0000-0000-000000000001"),
					resource.TestCheckResourceAttr(address, "enabled_custom_case_types.#", "0"),
					resource.TestCheckResourceAttr(address, "settings.notification.notify_on_case_comment", "true"),
				),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDatadogCaseManagementProjectConfig(name+"-updated", key, `
  settings = {
    auto_close_inactive_cases = {
      enabled                   = true
      max_inactive_time_in_secs = 604800
    }
    auto_transition_assigned_cases = {
      auto_transition_assigned_cases_on_self_assigned = true
    }
    notification = {
      notify_on_case_comment = false
    }
    integration_monitor = {
      enabled              = true
      handle               = "`+key+`"
      case_type_id         = "00000000-0000-0000-0000-000000000001"
      auto_resolve_enabled = true
    }
  }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "name", name+"-updated"),
					resource.TestCheckResourceAttr(address, "settings.auto_close_inactive_cases.max_inactive_time_in_secs", "604800"),
					resource.TestCheckResourceAttr(address, "settings.auto_transition_assigned_cases.auto_transition_assigned_cases_on_self_assigned", "true"),
					resource.TestCheckResourceAttr(address, "settings.notification.notify_on_case_comment", "false"),
					resource.TestCheckResourceAttr(address, "settings.notification.notify_on_case_closed", "true"),
					resource.TestCheckResourceAttr(address, "settings.integration_monitor.handle", key),
				),
			},
			{
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Omitted settings keep their values.
				Config:   testAccDatadogCaseManagementProjectConfig(name+"-updated", key, ""),
				PlanOnly: true,
			},
		},
	})
}

// uniqueCaseManagementProjectKey returns eight letters, because a project key has at most 10 characters.
func uniqueCaseManagementProjectKey(ctx context.Context, t *testing.T) string {
	hash := sha256.Sum256([]byte(uniqueEntityName(ctx, t)))
	key := hash[:8]
	for i := range key {
		key[i] = 'A' + key[i]%26
	}
	return string(key)
}

func testAccDatadogCaseManagementProjectConfig(name, key, settings string) string {
	return fmt.Sprintf(`
resource "datadog_case_management_project" "foo" {
  name = %q
  key  = %q
%s
}`, name, key, settings)
}

func testAccCheckDatadogCaseManagementProjectDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_case_management_project" {
				continue
			}
			_, httpResponse, err := accProvider.DatadogApiInstances.GetCaseManagementApiV2().GetProject(accProvider.Auth, r.Primary.ID)
			if httpResponse != nil && httpResponse.StatusCode == 404 {
				continue
			}
			if err != nil {
				return fmt.Errorf("error retrieving Case Management project %s: %w", r.Primary.ID, err)
			}
			return fmt.Errorf("Case Management project %s still exists", r.Primary.ID)
		}
		return nil
	}
}
