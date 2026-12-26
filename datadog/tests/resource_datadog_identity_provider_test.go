package test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

func TestAccDatadogIdentityProvider_Basic(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)

	// The test org is shared, so configure the value it already has: the test never changes who can log in.
	api := providers.frameworkProvider.DatadogApiInstances.GetIdentityProvidersApiV2()
	resp, _, err := api.ListIdentityProviders(providers.frameworkProvider.Auth)
	require.NoError(t, err)
	require.NotEmpty(t, resp.Data)
	current := resp.Data[0]

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckDatadogIdentityProviderConfig("not-a-login-method", true),
				ExpectError: regexp.MustCompile("identity provider not found"),
			},
			{
				Config: testAccCheckDatadogIdentityProviderConfig(current.Attributes.AuthenticationMethod, current.Attributes.Enabled),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("datadog_identity_provider.foo", "id", current.Id),
					resource.TestCheckResourceAttr("datadog_identity_provider.foo", "authentication_method", current.Attributes.AuthenticationMethod),
					resource.TestCheckResourceAttr("datadog_identity_provider.foo", "enabled", strconv.FormatBool(current.Attributes.Enabled)),
				),
			},
			{
				ResourceName:      "datadog_identity_provider.foo",
				ImportState:       true,
				ImportStateId:     current.Attributes.AuthenticationMethod,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckDatadogIdentityProviderConfig(authenticationMethod string, enabled bool) string {
	return fmt.Sprintf(`
resource "datadog_identity_provider" "foo" {
  authentication_method = %q
  enabled               = %t
}`, authenticationMethod, enabled)
}
