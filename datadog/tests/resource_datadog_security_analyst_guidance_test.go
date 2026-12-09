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

func TestAccSecurityAnalystGuidance(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := strings.ToLower(uniqueEntityName(ctx, t))
	resourceName := "datadog_security_analyst_guidance.foo"
	dataSourceName := "data.datadog_security_analyst_guidance.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystGuidanceDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystGuidanceConfig(uniq, "Step 1: Verify IAM session tags before escalating.", "enabled", `"service:auth"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", uniq),
					resource.TestCheckResourceAttr(resourceName, "content", "Step 1: Verify IAM session tags before escalating."),
					resource.TestCheckResourceAttr(resourceName, "status", "enabled"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "tags.0", "service:auth"),
					resource.TestCheckResourceAttr(resourceName, "version", "1"),
					resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "name", uniq),
					resource.TestCheckResourceAttr(dataSourceName, "content", "Step 1: Verify IAM session tags before escalating."),
				),
			},
			{
				Config: testAccSecurityAnalystGuidanceConfig(uniq+"-updated", "Step 1: Verify IAM session tags.\nStep 2: Check break-glass approvals.", "disabled", `"service:auth", "env:prod"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", uniq+"-updated"),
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

func testAccSecurityAnalystGuidanceConfig(name, content, status, tags string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_guidance" "foo" {
  name    = %q
  content = %q
  status  = %q
  tags    = [%s]
}

data "datadog_security_analyst_guidance" "foo" {
  id = datadog_security_analyst_guidance.foo.id
}
`, name, content, status, tags)
}

func testAccCheckSecurityAnalystGuidanceDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_security_analyst_guidance" {
				continue
			}
			_, httpResp, err := api.GetSecurityAgentGuidance(accProvider.Auth, r.Primary.ID)
			if err != nil {
				if httpResp != nil && httpResp.StatusCode == 404 {
					continue
				}
				return err
			}
			return fmt.Errorf("guidance entry %q still exists after destroy", r.Primary.ID)
		}
		return nil
	}
}
