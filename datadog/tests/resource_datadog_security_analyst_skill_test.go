package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccSecurityAnalystSkill(t *testing.T) {
	skipUnlessReplaying(t, "the skills API is not served in production yet; cassettes were recorded on a staging environment")
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_analyst_skill.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystSkillDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "datadog_security_analyst_skill" "foo" {
  name    = %q
  content = %q
  status  = "enabled"
}`, uniq, uniq+": check the source IP."),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", uniq),
					resource.TestCheckResourceAttr(resourceName, "content", uniq+": check the source IP."),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "0"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
					resource.TestCheckResourceAttrSet(resourceName, "author_uuid"),
				),
			},
			{
				Config: testAccSecurityAnalystSkillConfig(uniq, uniq+": check the source IP.", "enabled", "source:okta"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", uniq),
					resource.TestCheckResourceAttr(resourceName, "content", uniq+": check the source IP."),
					resource.TestCheckResourceAttr(resourceName, "status", "enabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "source:okta"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
					resource.TestCheckResourceAttrSet(resourceName, "author_uuid"),
				),
			},
			{
				Config: testAccSecurityAnalystSkillConfig(uniq, uniq+": check the source IP and the device.", "disabled", "source:cloudtrail"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "content", uniq+": check the source IP and the device."),
					resource.TestCheckResourceAttr(resourceName, "status", "disabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "source:cloudtrail"),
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

func testAccSecurityAnalystSkillConfig(name, content, status, tag string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_skill" "foo" {
  name    = %q
  content = %q
  status  = %q
  tags    = [%q]
}`, name, content, status, tag)
}

func testAccCheckSecurityAnalystSkillDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_security_analyst_skill" {
				continue
			}
			_, httpResp, err := api.GetSecurityAgentSkill(accProvider.Auth, r.Primary.ID)
			if httpResp != nil && httpResp.StatusCode == 404 {
				continue
			}
			if err != nil {
				return fmt.Errorf("error reading skill %s after destroy: %w", r.Primary.ID, err)
			}
			return fmt.Errorf("skill %s still exists", r.Primary.ID)
		}
		return nil
	}
}
