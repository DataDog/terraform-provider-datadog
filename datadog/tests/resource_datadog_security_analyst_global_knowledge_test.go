package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccSecurityAnalystGlobalKnowledge(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_security_analyst_global_knowledge.foo"
	dataSourceName := "data.datadog_security_analyst_global_knowledge.foo"

	api := datadogV2.NewBitsSecurityAnalystApi(providers.frameworkProvider.DatadogApiInstances.HttpClient)
	origResp, _, err := api.GetSecurityAgentGlobalKnowledge(providers.frameworkProvider.Auth)
	if err != nil {
		t.Fatalf("failed to read original global knowledge: %v", err)
	}
	origContent := origResp.Data.Attributes.GetContent()
	t.Cleanup(func() {
		attrs := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateAttributes(origContent)
		data := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateData(*attrs, datadogV2.SECURITYAGENTGLOBALKNOWLEDGETYPE_GLOBAL_KNOWLEDGE)
		body := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateRequest(*data)
		if _, _, restoreErr := api.UpdateSecurityAgentGlobalKnowledge(providers.frameworkProvider.Auth, *body); restoreErr != nil {
			t.Errorf("failed to restore original global knowledge: %v", restoreErr)
		}
	})

	initialContent := fmt.Sprintf("# %s\nInitial global knowledge content.", uniq)
	updatedContent := fmt.Sprintf("# %s\nUpdated global knowledge content.", uniq)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystGlobalKnowledgeUnchanged(providers.frameworkProvider, updatedContent),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystGlobalKnowledgeConfig(initialContent),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", "global"),
					resource.TestCheckResourceAttr(resourceName, "content", initialContent),
					resource.TestCheckResourceAttrSet(resourceName, "version"),
					resource.TestCheckResourceAttrSet(resourceName, "updated_at"),
					resource.TestCheckResourceAttr(dataSourceName, "content", initialContent),
					resource.TestCheckResourceAttrPair(dataSourceName, "version", resourceName, "version"),
				),
			},
			{
				// Simulate remote whitespace drift (for example trailing newlines added via UI) and
				// verify TrimSpaceStringType suppresses unnecessary diffs on refresh/plan.
				PreConfig: func() {
					attrs := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateAttributes("\n" + initialContent + "\n\n")
					data := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateData(*attrs, datadogV2.SECURITYAGENTGLOBALKNOWLEDGETYPE_GLOBAL_KNOWLEDGE)
					body := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateRequest(*data)
					if _, _, err := api.UpdateSecurityAgentGlobalKnowledge(providers.frameworkProvider.Auth, *body); err != nil {
						t.Fatalf("failed to write whitespace-padded global knowledge: %v", err)
					}
				},
				Config:   testAccSecurityAnalystGlobalKnowledgeConfig(initialContent),
				PlanOnly: true,
			},
			{
				Config: testAccSecurityAnalystGlobalKnowledgeConfig(updatedContent),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", "global"),
					resource.TestCheckResourceAttr(resourceName, "content", updatedContent),
					resource.TestCheckResourceAttr(dataSourceName, "content", updatedContent),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     "global",
				ImportStateVerify: true,
			},
			{
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: "not-global",
				ExpectError:   regexp.MustCompile(`must be "global"`),
			},
		},
	})
}

func testAccSecurityAnalystGlobalKnowledgeConfig(content string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_global_knowledge" "foo" {
  content = %q
}

data "datadog_security_analyst_global_knowledge" "foo" {
  depends_on = [datadog_security_analyst_global_knowledge.foo]
}
`, content)
}

func testAccCheckSecurityAnalystGlobalKnowledgeUnchanged(accProvider *fwprovider.FrameworkProvider, expectedContent string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentGlobalKnowledge(accProvider.Auth)
		if err != nil {
			return fmt.Errorf("error reading global knowledge after destroy: %w", err)
		}
		if got := resp.Data.Attributes.GetContent(); got != expectedContent {
			return fmt.Errorf("global knowledge content changed on destroy: got %q, want %q", got, expectedContent)
		}
		return nil
	}
}
