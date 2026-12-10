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

func TestAccOidcIntakeMapping(t *testing.T) {
	t.Parallel()
	skipIfNoCassette(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := strings.ToLower(uniqueEntityName(ctx, t))
	providerName := "datadog_oidc_provider.test"
	resourceName := "datadog_oidc_intake_mapping.test"
	issuerURL := fmt.Sprintf("https://%s.datadoghq.com", name)
	var originalID string
	var updatedID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckOidcIntakeMappingDestroy(providers.frameworkProvider),
			testAccCheckOidcProviderDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				// Create the provider first so OUI's ~2s org_config cache sees it before
				// creating dependent mappings in the next step.
				Config: testAccOidcProviderConfig(name, issuerURL, "tenant-intake"),
				Check:  testAccCheckOidcProviderExists(providers.frameworkProvider, providerName),
			},
			{
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcIntakeMappingConfig(name, issuerURL, "system:serviceaccount:tf-test:agent-v1-*"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcIntakeMappingExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						originalID = state.RootModule().Resources[resourceName].Primary.ID
						return nil
					},
					resource.TestCheckResourceAttrPair(resourceName, "provider_id", providerName, "id"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.claim", "sub"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.mode", "glob"),
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.values.0", "system:serviceaccount:tf-test:agent-v1-*"),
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
				Config:    testAccOidcIntakeMappingConfig(name, issuerURL, "system:serviceaccount:tf-test:agent-v2-*"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckOidcIntakeMappingExists(providers.frameworkProvider, resourceName),
					func(state *terraform.State) error {
						updatedID = state.RootModule().Resources[resourceName].Primary.ID
						if updatedID == originalID {
							return fmt.Errorf("changing claim_matchers did not replace the intake mapping")
						}
						return nil
					},
					resource.TestCheckResourceAttr(resourceName, "claim_matchers.0.values.0", "system:serviceaccount:tf-test:agent-v2-*"),
				),
			},
			{
				// Remove the mapping before TestCase teardown deletes the provider so
				// OUI's org_config cache clears the reference and avoids a transient 409.
				PreConfig: waitForOidcOrgConfigPropagation,
				Config:    testAccOidcProviderConfig(name, issuerURL, "tenant-intake"),
				Check: func(*terraform.State) error {
					if err := testAccWaitForOidcIntakeMappingGone(providers.frameworkProvider, updatedID); err != nil {
						return err
					}
					waitForOidcOrgConfigPropagation()
					return nil
				},
			},
		},
	})
}

func testAccOidcIntakeMappingConfig(providerName, issuerURL, subPattern string) string {
	return fmt.Sprintf(`
%[1]s

resource "datadog_oidc_intake_mapping" "test" {
  provider_id = datadog_oidc_provider.test.id

  claim_matchers = [
    {
      claim  = "sub"
      mode   = "glob"
      values = [%[2]q]
    }
  ]
}
`, testAccOidcProviderConfig(providerName, issuerURL, "tenant-intake"), subPattern)
}

func testAccCheckOidcIntakeMappingExists(provider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		stateResource, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %s not found in state", resourceName)
		}
		parsedID, err := uuid.Parse(stateResource.Primary.ID)
		if err != nil {
			return fmt.Errorf("invalid OIDC intake mapping UUID %q: %w", stateResource.Primary.ID, err)
		}

		return retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
			_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetOIDCCloudAuthIntakeMapping(provider.Auth, parsedID)
			if err == nil {
				return nil
			}
			translatedError := utils.TranslateClientError(err, httpResponse, "error checking OIDC intake mapping existence")
			if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
				return retry.RetryableError(translatedError)
			}
			return retry.NonRetryableError(translatedError)
		})
	}
}

func testAccWaitForOidcIntakeMappingGone(provider *fwprovider.FrameworkProvider, id string) error {
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return fmt.Errorf("invalid OIDC intake mapping UUID %q: %w", id, err)
	}
	return retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
		_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetOIDCCloudAuthIntakeMapping(provider.Auth, parsedID)
		if err != nil {
			if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
				return nil
			}
			return retry.NonRetryableError(utils.TranslateClientError(err, httpResponse, "error checking OIDC intake mapping destruction"))
		}
		return retry.RetryableError(fmt.Errorf("OIDC intake mapping %s still exists", id))
	})
}

func testAccCheckOidcIntakeMappingDestroy(provider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		for _, stateResource := range state.RootModule().Resources {
			if stateResource.Type != "datadog_oidc_intake_mapping" {
				continue
			}
			if err := testAccWaitForOidcIntakeMappingGone(provider, stateResource.Primary.ID); err != nil {
				return err
			}
		}
		return nil
	}
}
