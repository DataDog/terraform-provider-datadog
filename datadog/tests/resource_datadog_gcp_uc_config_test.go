package test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestAccGcpUcConfigBasic(t *testing.T) {
	skipUnlessReplaying(t, "needs a GCP integration that the test org does not have")
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogGcpUcConfigDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogGcpUcConfigBasic(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogGcpUcConfigExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "billing_account_id", "123456_ABCDEF_123456"),
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "bucket_name", "test-gcp-bucket"),
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "export_dataset_name", "billing"),
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "export_prefix", "datadog_cloud_cost_detailed_usage_export"),
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "export_project_name", "test-gcp-project"),
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "service_account", "test-service-account@test-project.iam.gserviceaccount.com"),
				),
			},
			{
				Config: testAccCheckDatadogGcpUcConfigDataSource(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogGcpUcConfigExists(providers.frameworkProvider),
					// Check resource attributes
					resource.TestCheckResourceAttr(
						"datadog_gcp_uc_config.foo", "billing_account_id", "123456_ABCDEF_123456"),
					// Check data source attributes
					resource.TestCheckResourceAttrPair(
						"datadog_gcp_uc_config.foo", "bucket_name",
						"data.datadog_gcp_uc_config.bar", "bucket_name"),
					resource.TestCheckResourceAttrPair(
						"datadog_gcp_uc_config.foo", "export_project_name",
						"data.datadog_gcp_uc_config.bar", "export_project_name"),
					resource.TestCheckResourceAttr(
						"data.datadog_gcp_uc_config.bar", "status", "active"),
				),
			},
		},
	})
}

func TestAccGcpUcConfigImport(t *testing.T) {
	skipUnlessReplaying(t, "needs a GCP integration that the test org does not have")
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogGcpUcConfigDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogGcpUcConfigBasic(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogGcpUcConfigExists(providers.frameworkProvider),
				),
			},
			{
				ResourceName:      "datadog_gcp_uc_config.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// gcpCudReplayOnlyReason is why the CUD metadata tests below only run from cassettes.
const gcpCudReplayOnlyReason = "needs a GCP integration with a CUD metadata export that the test org does not have"

const gcpUcConfigResourceName = "datadog_gcp_uc_config.foo"

func TestAccGcpUcConfigCudMetadata(t *testing.T) {
	skipUnlessReplaying(t, gcpCudReplayOnlyReason)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogGcpUcConfigDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogGcpUcConfigExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "billing_account_id", "123456_ABCDEF_123456"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.project_id", "test-gcp-project"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.dataset_id", "cud_export"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.table_id", "cud_subscriptions_export"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_state", "pending"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_error_codes.#", "0"),
					resource.TestCheckResourceAttrSet(gcpUcConfigResourceName, "cud_metadata_status_updated_at"),
				),
			},
			{
				// Changing the CUD export updates the account in place.
				Config: testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export_v2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.dataset_id", "cud_export_v2"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_state", "pending"),
				),
			},
			{
				// Removing the attribute updates in place and turns the CUD export off.
				Config: testAccCheckDatadogGcpUcConfigBasic(uniq),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.project_id"),
					resource.TestCheckNoResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.dataset_id"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_state", "opted_out"),
				),
			},
		},
	})
}

func TestAccGcpUcConfigCudMetadataOutOfBand(t *testing.T) {
	skipUnlessReplaying(t, gcpCudReplayOnlyReason)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	var accountID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogGcpUcConfigDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogGcpUcConfigBasic(uniq),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogGcpUcConfigExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.project_id"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_state", "opted_out"),
					testAccStoreGcpUcConfigID(&accountID),
				),
			},
			{
				// A CUD config set outside Terraform on an account that never tracked one is ignored.
				PreConfig: func() {
					testAccPatchGcpUcConfigCud(t, providers.frameworkProvider, accountID, "cud_export")
				},
				Config:   testAccCheckDatadogGcpUcConfigBasic(uniq),
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				// Declaring the same values adopts the config with one in-place update.
				Config: testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.dataset_id", "cud_export"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_state", "pending"),
				),
			},
			{
				// Once tracked, a change made outside Terraform plans an in-place update back to the HCL value.
				PreConfig: func() {
					testAccPatchGcpUcConfigCud(t, providers.frameworkProvider, accountID, "cud_export_ui")
				},
				Config:             testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config: testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.dataset_id", "cud_export"),
				),
			},
		},
	})
}

func TestAccGcpUcConfigCudMetadataImport(t *testing.T) {
	skipUnlessReplaying(t, gcpCudReplayOnlyReason)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	var accountID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogGcpUcConfigDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				// Import adopts the CUD config of an account created outside Terraform.
				// The account is created through the API because Terraform cannot import
				// an address it already manages, and the import must persist for the steps below.
				PreConfig: func() {
					accountID = testAccCreateGcpUcConfigCud(t, providers.frameworkProvider, "cud_export")
				},
				Config:             testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export"),
				ResourceName:       gcpUcConfigResourceName,
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return accountID, nil
				},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected 1 imported state, got %d", len(states))
					}
					if got := states[0].Attributes["cud_metadata_config.table_id"]; got != "cud_subscriptions_export" {
						return fmt.Errorf("imported cud_metadata_config.table_id = %q, want cud_subscriptions_export", got)
					}
					return nil
				},
			},
			{
				// The imported state matches the declared config.
				Config: testAccCheckDatadogGcpUcConfigCud(uniq, "cud_export"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogGcpUcConfigExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.dataset_id", "cud_export"),
				),
			},
			{
				// Removing the attribute after import turns the CUD export off.
				Config: testAccCheckDatadogGcpUcConfigBasic(uniq),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(gcpUcConfigResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.project_id"),
					resource.TestCheckResourceAttr(gcpUcConfigResourceName, "cud_metadata_state", "opted_out"),
				),
			},
			{
				// Import adopts only once: a CUD config set later outside Terraform is ignored.
				PreConfig: func() {
					testAccPatchGcpUcConfigCud(t, providers.frameworkProvider, accountID, "cud_export_ui")
				},
				Config:   testAccCheckDatadogGcpUcConfigBasic(uniq),
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				Config: testAccCheckDatadogGcpUcConfigBasic(uniq),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(gcpUcConfigResourceName, "cud_metadata_config.project_id"),
				),
			},
		},
	})
}

func testAccCheckDatadogGcpUcConfigBasic(uniq string) string {
	return `resource "datadog_gcp_uc_config" "foo" {
    billing_account_id = "123456_ABCDEF_123456"
    bucket_name = "test-gcp-bucket"
    export_dataset_name = "billing"
    export_prefix = "datadog_cloud_cost_detailed_usage_export"
    export_project_name = "test-gcp-project"
    service_account = "test-service-account@test-project.iam.gserviceaccount.com"
}`
}

func testAccCheckDatadogGcpUcConfigDataSource(uniq string) string {
	return `resource "datadog_gcp_uc_config" "foo" {
    billing_account_id = "123456_ABCDEF_123456"
    bucket_name = "test-gcp-bucket"
    export_dataset_name = "billing"
    export_prefix = "datadog_cloud_cost_detailed_usage_export"
    export_project_name = "test-gcp-project"
    service_account = "test-service-account@test-project.iam.gserviceaccount.com"
}

data "datadog_gcp_uc_config" "bar" {
    cloud_account_id = datadog_gcp_uc_config.foo.id
}`
}

func testAccCheckDatadogGcpUcConfigCud(uniq, datasetID string) string {
	return fmt.Sprintf(`resource "datadog_gcp_uc_config" "foo" {
    billing_account_id = "123456_ABCDEF_123456"
    bucket_name = "test-gcp-bucket"
    export_dataset_name = "billing"
    export_prefix = "datadog_cloud_cost_detailed_usage_export"
    export_project_name = "test-gcp-project"
    service_account = "test-service-account@test-project.iam.gserviceaccount.com"
    cud_metadata_config = {
        project_id = "test-gcp-project"
        dataset_id = "%s"
        table_id = "cud_subscriptions_export"
    }
}`, datasetID)
}

// testAccStoreGcpUcConfigID saves the account ID so a later PreConfig can call the API directly.
func testAccStoreGcpUcConfigID(id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[gcpUcConfigResourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", gcpUcConfigResourceName)
		}
		*id = rs.Primary.ID
		return nil
	}
}

// testAccCreateGcpUcConfigCud creates an account with a CUD config outside Terraform and returns its ID.
func testAccCreateGcpUcConfigCud(t *testing.T, accProvider *fwprovider.FrameworkProvider, datasetID string) string {
	t.Helper()
	attributes := datadogV2.NewGCPUsageCostConfigPostRequestAttributes(
		"123456_ABCDEF_123456", "test-gcp-bucket", "billing", "test-gcp-project",
		"test-service-account@test-project.iam.gserviceaccount.com")
	attributes.SetExportPrefix("datadog_cloud_cost_detailed_usage_export")
	attributes.SetCudMetadataConfig(*datadogV2.NewGCPCudMetadataConfig(datasetID, "test-gcp-project", "cud_subscriptions_export"))
	data := datadogV2.NewGCPUsageCostConfigPostData(datadogV2.GCPUSAGECOSTCONFIGPOSTREQUESTTYPE_GCP_USAGE_COST_CONFIG_POST_REQUEST)
	data.SetAttributes(*attributes)
	resp, httpResp, err := accProvider.DatadogApiInstances.GetCloudCostManagementApiV2().CreateCostGCPUsageCostConfig(
		accProvider.Auth, *datadogV2.NewGCPUsageCostConfigPostRequest(*data))
	if err != nil {
		t.Fatalf("%v", utils.TranslateClientError(err, httpResp, "error creating the account outside Terraform"))
	}
	id := resp.Data.GetId()
	if !isReplaying() {
		// Live runs only: delete the account if the import step fails before Terraform owns it.
		// When Terraform already destroyed it, this gets a 404, which is fine.
		t.Cleanup(func() {
			if cloudAccountID, err := strconv.ParseInt(id, 10, 64); err == nil {
				_, _ = accProvider.DatadogApiInstances.GetCloudCostManagementApiV2().DeleteCostGCPUsageCostConfig(accProvider.Auth, cloudAccountID)
			}
		})
	}
	return id
}

// testAccPatchGcpUcConfigCud sets the account's CUD config outside Terraform, as the Datadog UI does.
func testAccPatchGcpUcConfigCud(t *testing.T, accProvider *fwprovider.FrameworkProvider, id, datasetID string) {
	t.Helper()
	cloudAccountID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		t.Fatalf("invalid gcp_uc_config ID %q: %v", id, err)
	}
	cud := datadogV2.NewGCPCudMetadataConfigPatch()
	cud.SetProjectId("test-gcp-project")
	cud.SetDatasetId(datasetID)
	cud.SetTableId("cud_subscriptions_export")
	attributes := datadogV2.NewGCPUsageCostConfigPatchRequestAttributes(true)
	attributes.SetCudMetadataConfig(*cud)
	data := datadogV2.NewGCPUsageCostConfigPatchDataWithDefaults()
	data.SetAttributes(*attributes)
	_, httpResp, err := accProvider.DatadogApiInstances.GetCloudCostManagementApiV2().UpdateCostGCPUsageCostConfig(
		accProvider.Auth, cloudAccountID, *datadogV2.NewGCPUsageCostConfigPatchRequest(*data))
	if err != nil {
		t.Fatalf("%v", utils.TranslateClientError(err, httpResp, "error setting the CUD metadata config outside Terraform"))
	}
}

func testAccCheckDatadogGcpUcConfig(uniq string) string {
	// Deprecated - kept for backwards compatibility
	return testAccCheckDatadogGcpUcConfigBasic(uniq)
}

func testAccCheckDatadogGcpUcConfigDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := GcpUcConfigDestroyHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func GcpUcConfigDestroyHelper(auth context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	err := utils.Retry(2, 10, func() error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_gcp_uc_config" {
				continue
			}

			cloudAccountId, _ := strconv.ParseInt(r.Primary.ID, 10, 64)
			resp, httpResp, err := apiInstances.GetCloudCostManagementApiV2().GetCostGCPUsageCostConfig(auth, cloudAccountId)
			if err != nil {
				if httpResp != nil && httpResp.StatusCode == 404 {
					return nil
				}
				return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving GcpUcConfig %s", err)}
			}
			// Check if resource is archived (deleted)
			responseData := resp.GetData()
			if attributes, ok := responseData.GetAttributesOk(); ok {
				if attributes.GetStatus() == "archived" {
					return nil // Resource is properly deleted (archived)
				}
			}
			return &utils.RetryableError{Prob: fmt.Sprintf("GcpUcConfig still exists with status other than archived")}
		}
		return nil
	})
	return err
}

func testAccCheckDatadogGcpUcConfigExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := gcpUcConfigExistsHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func gcpUcConfigExistsHelper(auth context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type != "datadog_gcp_uc_config" {
			continue
		}

		cloudAccountId, _ := strconv.ParseInt(r.Primary.ID, 10, 64)
		_, httpResp, err := apiInstances.GetCloudCostManagementApiV2().GetCostGCPUsageCostConfig(auth, cloudAccountId)
		if err != nil {
			return utils.TranslateClientError(err, httpResp, "error retrieving GcpUcConfig")
		}
	}
	return nil
}
