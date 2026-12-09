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

func TestAccSecurityAnalystActionConnectionBinding(t *testing.T) {
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_analyst_action_connection_binding.foo"
	sourceID := "graph"
	connID1 := "11111111-1111-4111-8111-111111111111"
	connID2 := "22222222-2222-4222-8222-222222222222"

	api := datadogV2.NewBitsSecurityAnalystApi(providers.frameworkProvider.DatadogApiInstances.HttpClient)
	auth := providers.frameworkProvider.Auth
	original, httpResp, err := api.GetSecurityAgentActionConnection(auth, sourceID)
	hadOriginal := err == nil
	if !hadOriginal && (httpResp == nil || httpResp.StatusCode != 404) {
		t.Fatalf("failed to read original binding for %q: %v", sourceID, err)
	}
	t.Cleanup(func() {
		if !hadOriginal {
			_, _ = api.DeleteSecurityAgentActionConnection(auth, sourceID)
			return
		}
		attrs := datadogV2.NewSecurityAgentActionConnectionUpdateAttributes(original.Data.Attributes.GetConnectionId())
		data := datadogV2.NewSecurityAgentActionConnectionUpdateData(*attrs, original.Data.GetType())
		if _, _, restoreErr := api.UpdateSecurityAgentActionConnection(auth, sourceID, *datadogV2.NewSecurityAgentActionConnectionUpdateRequest(*data)); restoreErr != nil {
			t.Errorf("failed to restore original binding for %q: %v", sourceID, restoreErr)
		}
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystActionConnectionBindingDestroy(providers.frameworkProvider, sourceID),
		Steps: []resource.TestStep{
			{
				Config: testAccSecurityAnalystActionConnectionBindingConfig(sourceID, connID1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", sourceID),
					resource.TestCheckResourceAttr(resourceName, "source_id", sourceID),
					resource.TestCheckResourceAttr(resourceName, "connection_id", connID1),
				),
			},
			{
				Config: testAccSecurityAnalystActionConnectionBindingConfig(sourceID, connID2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", sourceID),
					resource.TestCheckResourceAttr(resourceName, "source_id", sourceID),
					resource.TestCheckResourceAttr(resourceName, "connection_id", connID2),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     fmt.Sprintf("%s:%s", sourceID, sourceID),
				ImportStateVerify: true,
			},
		},
	})
}

func testAccSecurityAnalystActionConnectionBindingConfig(sourceID, connectionID string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_action_connection_binding" "foo" {
  source_id     = %q
  connection_id = %q
}
`, sourceID, connectionID)
}

func testAccCheckSecurityAnalystActionConnectionBindingDestroy(accProvider *fwprovider.FrameworkProvider, sourceID string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		_, httpResp, err := api.GetSecurityAgentActionConnection(accProvider.Auth, sourceID)
		if err != nil {
			if httpResp != nil && httpResp.StatusCode == 404 {
				return nil
			}
			return err
		}
		return fmt.Errorf("action connection binding %q still exists after destroy", sourceID)
	}
}
