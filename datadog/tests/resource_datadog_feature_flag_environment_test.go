package test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	common "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"gopkg.in/dnaeon/go-vcr.v3/cassette"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const featureFlagEnvironmentResourceName = "datadog_feature_flag_environment.test"

type featureFlagEnvironmentTestConfig struct {
	name            string
	queries         []string
	isProduction    bool
	requireApproval bool
	observeFullData bool
	explicitOptions bool
}

func TestAccDatadogFeatureFlagEnvironment(t *testing.T) {
	ctx, accProvider, factories := testAccFeatureFlagEnvironmentProviders(t)
	name := uniqueEntityName(ctx, t)

	initial := featureFlagEnvironmentTestConfig{
		name:    name,
		queries: []string{name},
	}
	renamed := initial
	renamed.name = name + "-renamed"

	updated := featureFlagEnvironmentTestConfig{
		name:            name + "-updated",
		queries:         []string{name, name + "-next"},
		isProduction:    true,
		requireApproval: true,
		observeFullData: true,
		explicitOptions: true,
	}
	reset := updated
	reset.queries = []string{name + "-next"}
	reset.isProduction = false
	reset.requireApproval = false
	reset.observeFullData = false

	var environmentID string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             testAccFeatureFlagEnvironmentDestroyed(accProvider),
		Steps: []resource.TestStep{
			testAccFeatureFlagEnvironmentStep(accProvider, initial, &environmentID),
			testAccFeatureFlagEnvironmentStep(accProvider, renamed, &environmentID),
			testAccFeatureFlagEnvironmentStep(accProvider, updated, &environmentID),
			testAccFeatureFlagEnvironmentStep(accProvider, reset, &environmentID),
			{
				ResourceName:      featureFlagEnvironmentResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:   testAccFeatureFlagEnvironmentConfig(reset),
				PlanOnly: true,
			},
		},
	})
}

func testAccFeatureFlagEnvironmentConfig(config featureFlagEnvironmentTestConfig) string {
	queries := make([]string, len(config.queries))
	for i, query := range config.queries {
		queries[i] = strconv.Quote(query)
	}
	options := ""
	if config.explicitOptions {
		options = fmt.Sprintf(`
  is_production                 = %t
  require_feature_flag_approval = %t
  observe_full_evaluation_data  = %t
`, config.isProduction, config.requireApproval, config.observeFullData)
	}
	return fmt.Sprintf(`
resource "datadog_feature_flag_environment" "test" {
  name    = %q
  queries = [%s]
%s}
`, config.name, strings.Join(queries, ", "), options)
}

func testAccFeatureFlagEnvironmentStep(accProvider *fwprovider.FrameworkProvider, config featureFlagEnvironmentTestConfig, environmentID *string) resource.TestStep {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, "name", config.name),
		resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, "terraform_managed", "true"),
		resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, "queries.#", strconv.Itoa(len(config.queries))),
		resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, "is_production", strconv.FormatBool(config.isProduction)),
		resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, "require_feature_flag_approval", strconv.FormatBool(config.requireApproval)),
		resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, "observe_full_evaluation_data", strconv.FormatBool(config.observeFullData)),
	}
	for i, query := range config.queries {
		checks = append(checks, resource.TestCheckResourceAttr(featureFlagEnvironmentResourceName, fmt.Sprintf("queries.%d", i), query))
	}
	checks = append(checks, func(state *terraform.State) error {
		rs, ok := state.RootModule().Resources[featureFlagEnvironmentResourceName]
		if !ok || rs.Primary == nil {
			return fmt.Errorf("environment is missing from Terraform state")
		}
		id, err := uuid.Parse(rs.Primary.ID)
		if err != nil || id == uuid.Nil {
			return fmt.Errorf("environment has an invalid ID: %q", rs.Primary.ID)
		}
		if *environmentID == "" {
			*environmentID = id.String()
		} else if *environmentID != id.String() {
			return fmt.Errorf("environment ID changed during an in-place update: %s -> %s", *environmentID, id)
		}

		api := datadogV2.NewFeatureFlagsApi(accProvider.DatadogApiInstances.HttpClient)
		response, httpResponse, err := api.GetFeatureFlagsEnvironment(accProvider.Auth, id)
		if err != nil {
			return utils.TranslateClientError(err, httpResponse, "error reading test environment")
		}
		if response.Data.GetId() != id {
			return fmt.Errorf("API returned a different environment ID")
		}
		attributes := response.Data.GetAttributes()
		managed, managedOK := attributes.GetTerraformManagedOk()
		if !managedOK || managed == nil || !*managed {
			return fmt.Errorf("API response did not preserve the Terraform ownership marker")
		}
		if attributes.GetName() != config.name || !reflect.DeepEqual(attributes.GetQueries(), config.queries) {
			return fmt.Errorf("API environment name/queries do not match the expected configuration")
		}
		production, productionOK := attributes.GetIsProductionOk()
		approval, approvalOK := attributes.GetRequireFeatureFlagApprovalOk()
		fullData, fullDataOK := attributes.GetObserveFullEvaluationDataOk()
		if !productionOK || !approvalOK || !fullDataOK {
			return fmt.Errorf("API response omitted a tested environment setting")
		}
		if *production != config.isProduction || *approval != config.requireApproval || *fullData != config.observeFullData {
			return fmt.Errorf("API environment settings do not match the expected configuration")
		}
		return nil
	})
	return resource.TestStep{
		Config: testAccFeatureFlagEnvironmentConfig(config),
		Check:  resource.ComposeTestCheckFunc(checks...),
	}
}

func testAccFeatureFlagEnvironmentDestroyed(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(state *terraform.State) error {
		api := datadogV2.NewFeatureFlagsApi(accProvider.DatadogApiInstances.HttpClient)
		return utils.Retry(2, 5, func() error {
			for _, rs := range state.RootModule().Resources {
				if rs.Type != "datadog_feature_flag_environment" {
					continue
				}
				id, err := uuid.Parse(rs.Primary.ID)
				if err != nil {
					return err
				}
				_, response, err := api.GetFeatureFlagsEnvironment(accProvider.Auth, id)
				if err != nil {
					if response != nil && response.StatusCode == http.StatusNotFound {
						continue
					}
					return utils.TranslateClientError(err, response, "error checking environment deletion")
				}
				return &utils.RetryableError{Prob: "test environment still exists after destroy"}
			}
			return nil
		})
	}
}

// Standard API/app-key runs retain the shared test-org precheck. A PAT run must
// explicitly name its test organization and verify that identity before writes.
// The identity response is deliberately excluded from the API cassette.
func testAccFeatureFlagEnvironmentProviders(t *testing.T) (context.Context, *fwprovider.FrameworkProvider, map[string]func() (tfprotov6.ProviderServer, error)) {
	t.Helper()
	token := os.Getenv("DD_TEST_CLIENT_BEARER_TOKEN")
	if !isReplaying() && token == "" {
		ctx, providers, factories := testAccFrameworkMuxProviders(context.Background(), t)
		return ctx, providers.frameworkProvider, factories
	}

	apiURL := os.Getenv(testAPIUrlEnvName)
	if isReplaying() {
		// Match the recorded host without inheriting a developer's live site.
		recorded, err := cassette.Load(filepath.Join("cassettes", t.Name()))
		if err != nil || len(recorded.Interactions) == 0 {
			t.Fatalf("cannot load environment cassette: %v", err)
		}
		firstURL, err := url.Parse(recorded.Interactions[0].Request.URL)
		if err != nil || firstURL.Scheme == "" || firstURL.Host == "" {
			t.Fatal("environment cassette has an invalid API URL")
		}
		apiURL = firstURL.Scheme + "://" + firstURL.Host
	}
	if apiURL == "" {
		t.Fatal("DD_TEST_SITE_URL must explicitly select the API site for a PAT run")
	}
	ctx, err := buildContext(context.Background(), "", "", apiURL)
	if err != nil {
		t.Fatal(err)
	}
	if !isReplaying() {
		expectedOrg, err := uuid.Parse(os.Getenv("DD_TEST_FEATURE_FLAG_ENVIRONMENT_ORG_UUID"))
		if err != nil || expectedOrg == uuid.Nil {
			t.Fatal("DD_TEST_FEATURE_FLAG_ENVIRONMENT_ORG_UUID must identify the sandbox organization for a PAT run")
		}
		ctx = context.WithValue(ctx, common.ContextAccessToken, token)
		identityConfig := common.NewConfiguration()
		identityConfig.HTTPClient = &http.Client{Timeout: 30 * time.Second}
		identityClient := common.NewAPIClient(identityConfig)
		currentUser, _, err := datadogV2.NewUsersApi(identityClient).GetCurrentUser(ctx)
		if err != nil {
			t.Fatalf("cannot verify test organization: %v", err)
		}
		user := currentUser.GetData()
		relationships := user.GetRelationships()
		organization := relationships.GetOrg()
		organizationData := organization.GetData()
		actualOrg, err := uuid.Parse(organizationData.GetId())
		if err != nil || actualOrg != expectedOrg {
			t.Fatal("PAT organization does not match the explicitly selected sandbox organization")
		}
	}

	ctx, httpClient := initHttpClient(ctx, t)
	accProvider := &fwprovider.FrameworkProvider{
		Auth:                ctx,
		DatadogApiInstances: &utils.ApiInstances{HttpClient: buildFrameworkDatadogClient(ctx, httpClient)},
		Now:                 clockFromContext(ctx).Now,
		ConfigureCallbackFunc: func(_ *fwprovider.FrameworkProvider, _ *provider.ConfigureRequest, _ *fwprovider.ProviderSchema) diag.Diagnostics {
			return nil
		},
	}
	// Match the normal provider so the backend identifies Terraform creations.
	accProvider.DatadogApiInstances.HttpClient.Cfg.UserAgent = utils.GetUserAgentFramework(accProvider.DatadogApiInstances.HttpClient.Cfg.UserAgent, "acceptance-test")
	return ctx, accProvider, map[string]func() (tfprotov6.ProviderServer, error){
		"datadog": providerserver.NewProtocol6WithError(accProvider),
	}
}
