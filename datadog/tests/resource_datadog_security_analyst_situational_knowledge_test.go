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
	skipUnlessReplaying(t, "the situational knowledge API is not served in production yet; cassettes were recorded on a staging environment")
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_analyst_situational_knowledge.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystSituationalKnowledgeDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(fmt.Sprintf(`
  content = %q
  status  = "enabled"`, uniq+" backup reads are expected.")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "content", uniq+" backup reads are expected."),
					resource.TestCheckResourceAttr(resourceName, "status", "enabled"),
					resource.TestCheckNoResourceAttr(resourceName, "title"),
					resource.TestCheckNoResourceAttr(resourceName, "expiration_time"),
					resource.TestCheckNoResourceAttr(resourceName, "applicable_datasource"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "0"),
					resource.TestCheckNoResourceAttr(resourceName, "knowledge_source_id"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
					resource.TestCheckResourceAttrSet(resourceName, "author_uuid"),
				),
			},
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(fmt.Sprintf(`
  title                 = %q
  content               = %q
  status                = "enabled"
  tags                  = ["service:backup"]
  applicable_datasource = "cloudtrail"
  expiration_time       = "2099-01-01T00:00:00Z"`, uniq, uniq+" backup reads are expected.")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "title", uniq),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "service:backup"),
					resource.TestCheckResourceAttr(resourceName, "applicable_datasource", "cloudtrail"),
					resource.TestCheckResourceAttr(resourceName, "expiration_time", "2099-01-01T00:00:00Z"),
				),
			},
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(fmt.Sprintf(`
  title                 = %q
  content               = %q
  status                = "disabled"
  tags                  = ["service:archive"]
  applicable_datasource = "cloudtrail"
  expiration_time       = "2099-01-01T00:00:00Z"`, uniq, uniq+" backup reads and writes are expected.")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "content", uniq+" backup reads and writes are expected."),
					resource.TestCheckResourceAttr(resourceName, "status", "disabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "service:archive"),
				),
			},
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(fmt.Sprintf(`
  content               = %q
  status                = "disabled"
  applicable_datasource = "cloudtrail"`, uniq+" backup reads and writes are expected.")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(resourceName, "title"),
					resource.TestCheckNoResourceAttr(resourceName, "expiration_time"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "applicable_datasource", "cloudtrail"),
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

func testAccSecurityAnalystSituationalKnowledgeConfig(attributes string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_situational_knowledge" "foo" {%s
}`, attributes)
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
