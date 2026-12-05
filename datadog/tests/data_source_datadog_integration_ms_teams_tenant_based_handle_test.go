package test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDatadogMSTeamsTenantBasedHandleDatasource(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := strings.ToLower(uniqueEntityName(ctx, t))

	resp, _, err := providers.frameworkProvider.DatadogApiInstances.GetMicrosoftTeamsIntegrationApiV2().ListTenantBasedHandles(providers.frameworkProvider.Auth)
	// Return if there are no available channels to test
	if err != nil || len(resp.Data) == 0 {
		return
	}
	channel := resp.Data[0].Attributes
	tenantName, teamName, channelName := channel.GetTenantName(), channel.GetTeamName(), channel.GetChannelName()
	tenantID := channel.GetTenantId()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "datadog_integration_ms_teams_tenant_based_handle" "foo" {
  name         = "%s"
  tenant_name  = "%s"
  team_name    = "%s"
  channel_name = "%s"
}

data "datadog_integration_ms_teams_tenant_based_handle" "foo" {
  tenant_id = "%s"
  name      = datadog_integration_ms_teams_tenant_based_handle.foo.name
}
`, uniq, tenantName, teamName, channelName, tenantID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.datadog_integration_ms_teams_tenant_based_handle.foo", "id", "datadog_integration_ms_teams_tenant_based_handle.foo", "id"),
					resource.TestCheckResourceAttr("data.datadog_integration_ms_teams_tenant_based_handle.foo", "tenant_name", tenantName),
					resource.TestCheckResourceAttr("data.datadog_integration_ms_teams_tenant_based_handle.foo", "team_name", teamName),
					resource.TestCheckResourceAttr("data.datadog_integration_ms_teams_tenant_based_handle.foo", "channel_name", channelName),
				),
			},
		},
	})
}
