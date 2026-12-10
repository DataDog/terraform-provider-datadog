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

func TestAccSecurityAnalystSituationalKnowledge(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_analyst_situational_knowledge.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystSituationalKnowledgeDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(uniq, uniq+" backup reads are expected.", "enabled", "service:backup"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "title", uniq),
					resource.TestCheckResourceAttr(resourceName, "content", uniq+" backup reads are expected."),
					resource.TestCheckResourceAttr(resourceName, "status", "enabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "service:backup"),
					resource.TestCheckResourceAttr(resourceName, "applicable_datasource", "cloudtrail"),
					resource.TestCheckResourceAttr(resourceName, "expiration_time", "2027-06-30T00:00:00Z"),
					resource.TestCheckNoResourceAttr(resourceName, "knowledge_source_id"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
					resource.TestCheckResourceAttrSet(resourceName, "author_uuid"),
				),
			},
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(uniq, uniq+" backup reads and writes are expected.", "disabled", "service:archive"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "content", uniq+" backup reads and writes are expected."),
					resource.TestCheckResourceAttr(resourceName, "status", "disabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "service:archive"),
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

func testAccSecurityAnalystSituationalKnowledgeConfig(title, content, status, tag string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_situational_knowledge" "foo" {
  title                 = %q
  content               = %q
  status                = %q
  tags                  = [%q]
  applicable_datasource = "cloudtrail"
  expiration_time       = "2027-06-30T00:00:00Z"
}`, title, content, status, tag)
}

func testAccCheckSecurityAnalystSituationalKnowledgeDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_security_analyst_situational_knowledge" {
				continue
			}
			_, httpResp, err := api.GetSecurityAgentSituationalKnowledge(accProvider.Auth, r.Primary.ID)
			if httpResp != nil && httpResp.StatusCode == 404 {
				continue
			}
			if err != nil {
				return fmt.Errorf("error reading situational knowledge %s after destroy: %w", r.Primary.ID, err)
			}
			return fmt.Errorf("situational knowledge %s still exists", r.Primary.ID)
		}
		return nil
	}
}
