package test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccSecurityAnalystSituationalKnowledge(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := strings.ToLower(uniqueEntityName(ctx, t))
	resourceName := "datadog_security_analyst_situational_knowledge.foo"
	dataSourceName := "data.datadog_security_analyst_situational_knowledge.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystSituationalKnowledgeDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(uniq, "Initial situational fact for TF acc test.", "enabled", `"env:staging"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "title", uniq),
					resource.TestCheckResourceAttr(resourceName, "content", "Initial situational fact for TF acc test."),
					resource.TestCheckResourceAttr(resourceName, "applicable_datasource", "cloudtrail"),
					resource.TestCheckResourceAttr(resourceName, "status", "enabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "env:staging"),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
					resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "title", uniq),
					resource.TestCheckResourceAttr(dataSourceName, "content", "Initial situational fact for TF acc test."),
				),
			},
			{
				Config: testAccSecurityAnalystSituationalKnowledgeConfig(uniq+"-updated", "Updated situational fact for TF acc test.", "disabled", `"env:staging", "team:secops"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "title", uniq+"-updated"),
					resource.TestCheckResourceAttr(resourceName, "content", "Updated situational fact for TF acc test."),
					resource.TestCheckResourceAttr(resourceName, "status", "disabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "version", "2"),
					resource.TestCheckResourceAttr(dataSourceName, "status", "disabled"),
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

func testAccSecurityAnalystSituationalKnowledgeConfig(title, content, status, tags string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_situational_knowledge" "foo" {
  title                 = %q
  content               = %q
  applicable_datasource = "cloudtrail"
  status                = %q
  tags                  = [%s]
}

data "datadog_security_analyst_situational_knowledge" "foo" {
  id = datadog_security_analyst_situational_knowledge.foo.id
}
`, title, content, status, tags)
}

func testAccCheckSecurityAnalystSituationalKnowledgeDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_security_analyst_situational_knowledge" {
				continue
			}
			_, httpResp, err := api.GetSecurityAgentSituationalKnowledge(accProvider.Auth, r.Primary.ID)
			if err != nil {
				if httpResp != nil && httpResp.StatusCode == 404 {
					continue
				}
				return err
			}
			return fmt.Errorf("situational knowledge entry %q still exists after destroy", r.Primary.ID)
		}
		return nil
	}
}
