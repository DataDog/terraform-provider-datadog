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

func TestAccSecurityAnalystGlobalKnowledge(t *testing.T) {
	skipUnlessReplaying(t, "the global knowledge API is not served in production yet; cassettes were recorded on a staging environment")
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_analyst_global_knowledge.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystGlobalKnowledgeCleared(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystGlobalKnowledgeConfig(uniq + " initial"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "content", uniq+" initial"),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
					resource.TestCheckResourceAttrSet(resourceName, "author_uuid"),
				),
			},
			{
				Config: testAccSecurityAnalystGlobalKnowledgeConfig(uniq + " updated"),
				Check:  resource.TestCheckResourceAttr(resourceName, "content", uniq+" updated"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystGlobalKnowledgeConfig(content string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_global_knowledge" "foo" {
  content = %q
}`, content)
}

func testAccCheckSecurityAnalystGlobalKnowledgeCleared(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentGlobalKnowledge(accProvider.Auth)
		if err != nil {
			return fmt.Errorf("error reading global knowledge after destroy: %w", err)
		}
		if content := resp.Data.Attributes.GetContent(); content != "" {
			return fmt.Errorf("global knowledge not cleared on destroy: %q", content)
		}
		return nil
	}
}
