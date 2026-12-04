package test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// hcpTerraformReplayAccountIdentifier is the Datadog identity the recorded mapping
// resolves to in the cassette. The live and record paths resolve the caller through
// datadog_current_user so the caller's permissions are guaranteed to be a superset
// of the mapped account's. Keep this in sync with the recorded cassette.
const hcpTerraformReplayAccountIdentifier = "tf-hcp-terraform-replay-user@example.com"

const (
	hcpTerraformUSIssuerURL = "https://app.terraform.io"
	hcpTerraformEUIssuerURL = "https://app.eu.terraform.io"
)

func TestAccHcpTerraformIdentityMapping(t *testing.T) {
	t.Parallel()
	skipIfNoCassette(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_hcp_terraform_identity_mapping.test"
	workspace := strings.ToLower(uniqueEntityName(ctx, t))
	usSubPattern := fmt.Sprintf("organization:datadog-tf-provider-test:project:Default Project:workspace:%s:run_phase:plan", workspace)
	euSubPattern := fmt.Sprintf("organization:datadog-tf-provider-test:project:Default Project:workspace:%s:run_phase:*", workspace)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckHcpTerraformIdentityMappingDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccHcpTerraformIdentityMappingConfig(hcpTerraformUSIssuerURL, usSubPattern),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckHcpTerraformIdentityMappingExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttr(resourceName, "issuer_url", hcpTerraformUSIssuerURL),
					resource.TestCheckResourceAttr(resourceName, "sub_pattern", usSubPattern),
					resource.TestCheckResourceAttrSet(resourceName, "account_identifier"),
					resource.TestCheckResourceAttrSet(resourceName, "account_uuid"),
					resource.TestCheckResourceAttrSet(resourceName, "audience"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Changing issuer_url or sub_pattern replaces the mapping.
				Config: testAccHcpTerraformIdentityMappingConfig(hcpTerraformEUIssuerURL, euSubPattern),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckHcpTerraformIdentityMappingExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttr(resourceName, "issuer_url", hcpTerraformEUIssuerURL),
					resource.TestCheckResourceAttr(resourceName, "sub_pattern", euSubPattern),
					resource.TestCheckResourceAttrSet(resourceName, "account_identifier"),
					resource.TestCheckResourceAttrSet(resourceName, "account_uuid"),
					resource.TestCheckResourceAttrSet(resourceName, "audience"),
				),
			},
		},
	})
}

func TestAccHcpTerraformIdentityMappingServiceAccount(t *testing.T) {
	skipIfNoCassette(t)
	// Run before parallel tests: a mapping for the caller itself can prevent
	// the same caller from creating another mapping, even for a service account.
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_hcp_terraform_identity_mapping.test"
	serviceAccountName := "datadog_service_account.test"
	workspace := strings.ToLower(uniqueEntityName(ctx, t))
	subPattern := fmt.Sprintf("organization:datadog-tf-provider-test:project:Default Project:workspace:%s:run_phase:*", workspace)
	serviceAccountConfig := fmt.Sprintf(`
data "datadog_role" "read_only" {
  filter = "Datadog Read Only Role"
}

resource "datadog_service_account" "test" {
  email = %q
  name  = "HCP Terraform WIF acceptance test"
  # The API requires a nonempty permission set contained in the caller's.
  roles = [data.datadog_role.read_only.id]
}
`, fmt.Sprintf("tf-hcp-wif-sa-%d@datadoghq.com", clockFromContext(ctx).Now().Unix()))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckHcpTerraformIdentityMappingDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccHcpTerraformIdentityMappingConfigWithIdentity(serviceAccountName+".id", serviceAccountConfig, hcpTerraformUSIssuerURL, subPattern),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckHcpTerraformIdentityMappingExists(providers.frameworkProvider, resourceName),
					resource.TestCheckResourceAttrPair(resourceName, "account_identifier", serviceAccountName, "id"),
					resource.TestCheckResourceAttrPair(resourceName, "account_uuid", serviceAccountName, "id"),
					resource.TestCheckResourceAttr(resourceName, "issuer_url", hcpTerraformUSIssuerURL),
					resource.TestCheckResourceAttr(resourceName, "sub_pattern", subPattern),
					resource.TestCheckResourceAttrSet(resourceName, "audience"),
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

func testAccHcpTerraformIdentityMappingConfig(issuerURL, subPattern string) string {
	currentUserConfig := `data "datadog_current_user" "test" {}`
	accountIdentifier := "data.datadog_current_user.test.handle"
	if isReplaying() {
		currentUserConfig = ""
		accountIdentifier = fmt.Sprintf("%q", hcpTerraformReplayAccountIdentifier)
	}

	return testAccHcpTerraformIdentityMappingConfigWithIdentity(accountIdentifier, currentUserConfig, issuerURL, subPattern)
}

func testAccHcpTerraformIdentityMappingConfigWithIdentity(accountIdentifier, identityConfig, issuerURL, subPattern string) string {
	return fmt.Sprintf(`
%[2]s

resource "datadog_hcp_terraform_identity_mapping" "test" {
  account_identifier = %[1]s
  issuer_url         = %[3]q
  sub_pattern        = %[4]q
}
`, accountIdentifier, identityConfig, issuerURL, subPattern)
}

func testAccCheckHcpTerraformIdentityMappingExists(provider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		stateResource, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %s not found in state", resourceName)
		}

		return retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
			_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetTerraformCloudAuthPersonaMapping(provider.Auth, stateResource.Primary.ID)
			if err != nil {
				if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
					return retry.RetryableError(utils.TranslateClientError(err, httpResponse, "error checking HCP Terraform identity mapping existence"))
				}
				return retry.NonRetryableError(utils.TranslateClientError(err, httpResponse, "error checking HCP Terraform identity mapping existence"))
			}
			return nil
		})
	}
}

func testAccCheckHcpTerraformIdentityMappingDestroy(provider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		for _, stateResource := range state.RootModule().Resources {
			if stateResource.Type != "datadog_hcp_terraform_identity_mapping" {
				continue
			}

			err := retry.RetryContext(provider.Auth, 30*time.Second, func() *retry.RetryError {
				_, httpResponse, err := provider.DatadogApiInstances.GetCloudAuthenticationApiV2().GetTerraformCloudAuthPersonaMapping(provider.Auth, stateResource.Primary.ID)
				if err != nil {
					if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
						return nil
					}
					return retry.NonRetryableError(utils.TranslateClientError(err, httpResponse, "error checking HCP Terraform identity mapping destruction"))
				}
				return retry.RetryableError(fmt.Errorf("HCP Terraform identity mapping %s still exists", stateResource.Primary.ID))
			})
			if err != nil {
				return err
			}
		}
		return nil
	}
}
