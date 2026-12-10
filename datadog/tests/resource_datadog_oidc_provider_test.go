package test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// oidcProviderTestJWKSURL is a stable public JWKS endpoint used for direct_jwks
// provider creation checks. Paired with a synthetic issuer_url and exact
// required_claims, no real workload can ever mint a matching token.
const oidcProviderTestJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"

// oidcOrgConfigPropagationWait clears OUI's ~2s stale-while-revalidate org_config
// read cache between dependent mutations in live/record runs. Replay mode is a no-op.
const oidcOrgConfigPropagationWait = 4 * time.Second

func waitForOidcOrgConfigPropagation() {
	if isReplaying() {
		return
	}
	time.Sleep(oidcOrgConfigPropagationWait)
}

func TestAccOidcProvider(t *testing.T) {
	t.Parallel()
	skipIfNoCassette(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := strings.ToLower(uniqueEntityName(ctx, t))
	resourceName := "datadog_oidc_provider.test"
	var originalID string

	issuerV1 := fmt.Sprintf("https://%s-v1.datadoghq.com", name)
	issuerV2 := fmt.Sprintf("https://%s-v2.datadoghq.com", name)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckOidcProviderDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccOidcProviderConfig(name+"-v1", issuerV1, "tenant-v1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcProviderExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						originalID = state.RootModule().Resources[resourceName].Primary.ID
						return nil
					},
					resource.TestCheckResourceAttr(resourceName, "provider_name", name+"-v1"),
					resource.TestCheckResourceAttr(resourceName, "discovery_type", "direct_jwks"),
					resource.TestCheckResourceAttr(resourceName, "issuer_url", issuerV1),
					resource.TestCheckResourceAttr(resourceName, "jwks_url", oidcProviderTestJWKSURL),
					resource.TestCheckResourceAttr(resourceName, "org_uuid_source", "dd_org_uuid"),
					resource.TestCheckResourceAttr(resourceName, "identity_claim_name", "sub"),
					resource.TestCheckResourceAttr(resourceName, "audiences.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "audiences.0", "https://api.datadoghq.com"),
					resource.TestCheckResourceAttr(resourceName, "required_claims.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "required_claims.0.claim", "tenant_id"),
					resource.TestCheckResourceAttr(resourceName, "required_claims.0.mode", "exact"),
					resource.TestCheckResourceAttr(resourceName, "required_claims.0.values.0", "tenant-v1"),
				),
			},
			{
				PreConfig:         waitForOidcOrgConfigPropagation,
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Changing immutable attributes replaces the provider. Using a distinct
				// issuer_url avoids stale-cache 409 conflicts on immediate delete+create.
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcProviderConfig(name+"-v2", issuerV2, "tenant-v2"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcProviderExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						if state.RootModule().Resources[resourceName].Primary.ID == originalID {
							return fmt.Errorf("changing provider_name/issuer_url did not replace the provider")
						}
						return nil
					},
					resource.TestCheckResourceAttr(resourceName, "provider_name", name+"-v2"),
					resource.TestCheckResourceAttr(resourceName, "issuer_url", issuerV2),
					resource.TestCheckResourceAttr(resourceName, "required_claims.0.values.0", "tenant-v2"),
				),
			},
		},
	})
}

func testAccOidcProviderConfig(providerName, issuerURL, tenantValue string) string {
	return fmt.Sprintf(`
resource "datadog_oidc_provider" "test" {
  provider_name   = %[1]q
  discovery_type  = "direct_jwks"
  issuer_url      = %[2]q
  jwks_url        = %[3]q
  audiences       = ["https://api.datadoghq.com"]
  org_uuid_source = "dd_org_uuid"

  required_claims = [
    {
      claim  = "tenant_id"
      mode   = "exact"
      values = [%[4]q]
    }
  ]
}
`, providerName, issuerURL, oidcProviderTestJWKSURL, tenantValue)
}

func testAccCheckOidcProviderExists(provider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		stateResource, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %s not found in state", resourceName)
		}
		parsedID, err := uuid.Parse(stateResource.Primary.ID)
		if err != nil {
			return fmt.Errorf("invalid OIDC provider UUID %q: %w", stateResource.Primary.ID, err)
		}

		return retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
			_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetOIDCCloudAuthProvider(provider.Auth, parsedID)
			if err == nil {
				return nil
			}
			translatedError := utils.TranslateClientError(err, httpResponse, "error checking OIDC provider existence")
			if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
				return retry.RetryableError(translatedError)
			}
			return retry.NonRetryableError(translatedError)
		})
	}
}

func testAccCheckOidcProviderDestroy(provider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		for _, stateResource := range state.RootModule().Resources {
			if stateResource.Type != "datadog_oidc_provider" {
				continue
			}
			parsedID, err := uuid.Parse(stateResource.Primary.ID)
			if err != nil {
				return fmt.Errorf("invalid OIDC provider UUID %q: %w", stateResource.Primary.ID, err)
			}

			err = retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
				_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetOIDCCloudAuthProvider(provider.Auth, parsedID)
				if err != nil {
					if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
						return nil
					}
					return retry.NonRetryableError(utils.TranslateClientError(err, httpResponse, "error checking OIDC provider destruction"))
				}
				return retry.RetryableError(fmt.Errorf("OIDC provider %s still exists", stateResource.Primary.ID))
			})
			if err != nil {
				return err
			}
		}
		return nil
	}
}
