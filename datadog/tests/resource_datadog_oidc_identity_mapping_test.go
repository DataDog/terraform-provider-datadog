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

// oidcIdentityReplayAccountUUID is the synthetic target account UUID used during
// cassette replay. Live and record runs resolve the caller via datadog_current_user
// so the caller's permissions are guaranteed to be a superset of the mapped account's.
const oidcIdentityReplayAccountUUID = "00000000-0000-0000-0000-000000000001"

func TestAccOidcIdentityMapping(t *testing.T) {
	t.Parallel()
	skipIfNoCassette(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := strings.ToLower(uniqueEntityName(ctx, t))
	providerName := "datadog_oidc_provider.test"
	resourceName := "datadog_oidc_identity_mapping.test"
	issuerURL := fmt.Sprintf("https://%s.datadoghq.com", name)
	var originalID string
	var updatedID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckOidcIdentityMappingDestroy(providers.frameworkProvider),
			testAccCheckOidcProviderDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				// Create the provider first so OUI's ~2s org_config cache sees it before
				// creating dependent mappings in the next step.
				Config: testAccOidcProviderConfig(name, issuerURL, "tenant-id"),
				Check:  testAccCheckOidcProviderExists(providers.frameworkProvider, providerName),
			},
			{
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcIdentityMappingConfig(name, issuerURL, "system:serviceaccount:tf-test:worker-v1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcIdentityMappingExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						originalID = state.RootModule().Resources[resourceName].Primary.ID
						return nil
					},
					resource.TestCheckResourceAttrPair(resourceName, "provider_id", providerName, "id"),
					resource.TestCheckResourceAttrSet(resourceName, "account_uuid"),
					resource.TestCheckResourceAttrSet(resourceName, "account_identifier"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.claim", "sub"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.mode", "exact"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.values.0", "system:serviceaccount:tf-test:worker-v1"),
				),
			},
			{
				PreConfig:         waitForOidcOrgConfigPropagation,
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcIdentityMappingConfig(name, issuerURL, "system:serviceaccount:tf-test:worker-v2"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcIdentityMappingExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						updatedID = state.RootModule().Resources[resourceName].Primary.ID
						if updatedID == originalID {
							return fmt.Errorf("changing claim_matchers did not replace the identity mapping")
						}
						return nil
					},
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.values.0", "system:serviceaccount:tf-test:worker-v2"),
				),
			},
			{
				// Remove the mapping before TestCase teardown deletes the provider so
				// OUI's org_config cache clears the reference and avoids a transient 409.
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcProviderConfig(name, issuerURL, "tenant-id"),
				Check: func(*terraform.State) error {
					if err := testAccWaitForOidcIdentityMappingGone(providers.frameworkProvider, updatedID); err != nil {
						return err
					}
					waitForOidcOrgConfigPropagation()
					return nil
				},
			},
		},
	})
}

func TestAccOidcIdentityMappingServiceAccount(t *testing.T) {
	skipIfNoCassette(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := strings.ToLower(uniqueEntityName(ctx, t))
	providerName := "datadog_oidc_provider.test"
	serviceAccountName := "datadog_service_account.test"
	resourceName := "datadog_oidc_identity_mapping.test"
	issuerURL := fmt.Sprintf("https://%s.datadoghq.com", name)
	saEmail := fmt.Sprintf("tf-oidc-wif-sa-%d@datadoghq.com", clockFromContext(ctx).Now().Unix())
	var mappingID string

	serviceAccountConfig := fmt.Sprintf(`
data "datadog_role" "read_only" {
  filter = "Datadog Read Only Role"
}

resource "datadog_service_account" "test" {
  email = %q
  name  = "Custom OIDC WIF acceptance test"
  # The API requires a nonempty permission set contained in the caller's.
  roles = [data.datadog_role.read_only.id]
}
`, saEmail)

	baseConfig := serviceAccountConfig + "\n" + testAccOidcProviderConfig(name, issuerURL, "tenant-sa")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckOidcIdentityMappingDestroy(providers.frameworkProvider),
			testAccCheckOidcProviderDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				Config: baseConfig,
				Check:  testAccCheckOidcProviderExists(providers.frameworkProvider, providerName),
			},
			{
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcIdentityMappingConfigWithAccount(baseConfig, serviceAccountName+".id", "system:serviceaccount:tf-test:sa-worker"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcIdentityMappingExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						mappingID = state.RootModule().Resources[resourceName].Primary.ID
						return nil
					},
					resource.TestCheckResourceAttrPair(resourceName, "provider_id", providerName, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "account_uuid", serviceAccountName, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "account_identifier", serviceAccountName, "id"),
				),
			},
			{
				PreConfig:         waitForOidcOrgConfigPropagation,
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    baseConfig,
				Check: func(*terraform.State) error {
					if err := testAccWaitForOidcIdentityMappingGone(providers.frameworkProvider, mappingID); err != nil {
						return err
					}
					waitForOidcOrgConfigPropagation()
					return nil
				},
			},
		},
	})
}

func testAccOidcIdentityMappingConfig(providerName, issuerURL, subValue string) string {
	currentUserConfig := `data "datadog_current_user" "test" {}`
	accountUUID := "data.datadog_current_user.test.id"
	if isReplaying() {
		currentUserConfig = ""
		accountUUID = fmt.Sprintf("%q", oidcIdentityReplayAccountUUID)
	}
	baseConfig := currentUserConfig + "\n" + testAccOidcProviderConfig(providerName, issuerURL, "tenant-id")
	return testAccOidcIdentityMappingConfigWithAccount(baseConfig, accountUUID, subValue)
}

func testAccOidcIdentityMappingConfigWithAccount(baseConfig, accountUUIDExpr, subValue string) string {
	return fmt.Sprintf(`
%[1]s

resource "datadog_oidc_identity_mapping" "test" {
  provider_id  = datadog_oidc_provider.test.id
  account_uuid = %[2]s

  claim_matchers = [
    {
      claim  = "sub"
      mode   = "exact"
      values = [%[3]q]
    }
  ]
}
`, baseConfig, accountUUIDExpr, subValue)
}

func testAccCheckOidcIdentityMappingExists(provider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		stateResource, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %s not found in state", resourceName)
		}
		parsedID, err := uuid.Parse(stateResource.Primary.ID)
		if err != nil {
			return fmt.Errorf("invalid OIDC identity mapping UUID %q: %w", stateResource.Primary.ID, err)
		}

		return retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
			_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetOIDCCloudAuthPersonaMapping(provider.Auth, parsedID)
			if err == nil {
				return nil
			}
			translatedError := utils.TranslateClientError(err, httpResponse, "error checking OIDC identity mapping existence")
			if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
				return retry.RetryableError(translatedError)
			}
			return retry.NonRetryableError(translatedError)
		})
	}
}

func testAccWaitForOidcIdentityMappingGone(provider *fwprovider.FrameworkProvider, id string) error {
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fmt.Errorf("invalid OIDC identity mapping UUID %q: %w", id, err)
	}
	return retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
		_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetOIDCCloudAuthPersonaMapping(provider.Auth, parsedID)
		if err != nil {
			if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
				return nil
			}
			return retry.NonRetryableError(utils.TranslateClientError(err, httpResponse, "error checking OIDC identity mapping destruction"))
		}
		return retry.RetryableError(fmt.Errorf("OIDC identity mapping %s still exists", id))
	})
}

func testAccCheckOidcIdentityMappingDestroy(provider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		for _, stateResource := range state.RootModule().Resources {
			if stateResource.Type != "datadog_oidc_identity_mapping" {
				continue
			}
			if err := testAccWaitForOidcIdentityMappingGone(provider, stateResource.Primary.ID); err != nil {
				return err
			}
		}
		return nil
	}
}
