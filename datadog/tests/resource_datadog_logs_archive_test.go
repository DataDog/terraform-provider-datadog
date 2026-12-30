package test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Test
// create: OK azure
func archiveAzureConfigForCreation(uniq, name string) string {
	return fmt.Sprintf(`
resource "datadog_integration_azure" "an_azure_integration" {
  tenant_name   = "%s"
  client_id     = "a75fbdd2-ade6-43d0-a810-4d886c53871e"
  client_secret = "TestingRh2nx664kUy5dIApvM54T4AtO"
}

resource "datadog_logs_archive" "my_azure_archive" {
  depends_on = ["datadog_integration_azure.an_azure_integration"]
  name       = "%s"
  query      = "service:toto"
  azure_archive {
    container 		= "my-container"
    tenant_id 		= "%s"
    client_id       = "a75fbdd2-ade6-43d0-a810-4d886c53871e"
    storage_account = "storageaccount"
    path            = "/path/blou"
  }
  compression_method = "GZIP"
}`, uniq, name, uniq)
}

func TestAccDatadogLogsArchiveAzure_basic(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	cleanupLogsArchives(t)
	archiveName := uniqueEntityName(ctx, t)
	unique_hash := fmt.Sprintf("%x", sha256.Sum256([]byte(archiveName)))
	tenantName := fmt.Sprintf("%s-%s-%s-%s-%s", unique_hash[:8], unique_hash[8:12], unique_hash[12:16], unique_hash[16:20], unique_hash[20:32])

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckArchiveAndIntegrationAzureDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: archiveAzureConfigForCreation(tenantName, archiveName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "name", archiveName),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "query", "service:toto"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "azure_archive.0.container", "my-container"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "azure_archive.0.client_id", "a75fbdd2-ade6-43d0-a810-4d886c53871e"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "azure_archive.0.tenant_id", tenantName),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "azure_archive.0.storage_account", "storageaccount"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "azure_archive.0.path", "/path/blou"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "include_tags", "false"),
					resource.TestCheckNoResourceAttr(
						"datadog_logs_archive.my_azure_archive", "rehydration_max_scan_size_in_gb"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_azure_archive", "compression_method", "GZIP"),
				),
			},
		},
	})
}

// create, change and remove restricted roles
func archiveRestrictedRolesConfig(uniq, tenantName, restrictedRoles string) string {
	return fmt.Sprintf(`
resource "datadog_integration_azure" "an_azure_integration" {
  tenant_name   = "%[2]s"
  client_id     = "a75fbdd2-ade6-43d0-a810-4d886c53871e"
  client_secret = "TestingRh2nx664kUy5dIApvM54T4AtO"
}

resource "datadog_role" "first" {
  name = "%[1]s-first"
}

resource "datadog_role" "second" {
  name = "%[1]s-second"
}

resource "datadog_logs_archive" "my_azure_archive" {
  depends_on = [datadog_integration_azure.an_azure_integration]
  name       = "%[1]s"
  query      = "service:toto"
  azure_archive {
    container       = "my-container"
    tenant_id       = "%[2]s"
    client_id       = "a75fbdd2-ade6-43d0-a810-4d886c53871e"
    storage_account = "storageaccount"
    path            = "/path/blou"
  }
  %[3]s
}`, uniq, tenantName, restrictedRoles)
}

func TestAccDatadogLogsArchive_RestrictedRoles(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	cleanupLogsArchives(t)
	uniq := uniqueEntityName(ctx, t)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(uniq)))
	tenantName := fmt.Sprintf("%s-%s-%s-%s-%s", hash[:8], hash[8:12], hash[12:16], hash[16:20], hash[20:32])
	archive := "datadog_logs_archive.my_azure_archive"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckArchiveAndIntegrationAzureDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: archiveRestrictedRolesConfig(uniq, tenantName, `restricted_roles = [datadog_role.first.id]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(archive, "restricted_roles.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(archive, "restricted_roles.*", "datadog_role.first", "id"),
				),
			},
			{
				Config: archiveRestrictedRolesConfig(uniq, tenantName, `restricted_roles = [datadog_role.second.id]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(archive, "restricted_roles.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(archive, "restricted_roles.*", "datadog_role.second", "id"),
				),
			},
			{
				ResourceName:      archive,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: archiveRestrictedRolesConfig(uniq, tenantName, ""),
				Check:  resource.TestCheckResourceAttr(archive, "restricted_roles.#", "0"),
			},
		},
	})
}

// create: Ok gcs
func archiveGCSConfigForCreation(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_integration_gcp" "awesome_gcp_project_integration" {
  project_id     = "%s"
  private_key_id = "1234567890123456789012345678901234567890"
  private_key    = "-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----\n"
  client_email   = "%s@awesome-project-id.iam.gserviceaccount.com"
  client_id      = "123456789012345678901"
  host_filters   = "foo:bar,buzz:lightyear"
}

resource "datadog_logs_archive" "my_gcs_archive" {
  depends_on = ["datadog_integration_gcp.awesome_gcp_project_integration"]
  name       = "my first gcs archive"
  query      = "service:tata"
  gcs_archive {
    bucket 		 = "dd-logs-test-datadog-api-client-go"
	path 	     = "/path/blah"
	client_email = "%s@awesome-project-id.iam.gserviceaccount.com"
	project_id   = "%s"
  }
  compression_method = "GZIP"
}`, uniq, uniq, uniq, uniq)
}

func TestAccDatadogLogsArchiveGCS_basic(t *testing.T) {
	t.Parallel()
	if !isReplaying() {
		t.Skip("This test only supports replaying")
	}
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	client := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckArchiveAndIntegrationGCSDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: archiveGCSConfigForCreation(client),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr("datadog_logs_archive.my_gcs_archive", "gcs"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "name", "my first gcs archive"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "query", "service:tata"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "gcs_archive.0.bucket", "dd-logs-test-datadog-api-client-go"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "gcs_archive.0.client_email", fmt.Sprintf("%s@awesome-project-id.iam.gserviceaccount.com", client)),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "gcs_archive.0.project_id", client),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "gcs_archive.0.path", "/path/blah"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "include_tags", "false"),
					resource.TestCheckNoResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "rehydration_max_scan_size_in_gb"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_gcs_archive", "compression_method", "GZIP"),
				),
			},
		},
	})
}

// create: Ok s3
func archiveS3ConfigForCreation(uniq string, encryption string) string {
	return fmt.Sprintf(`
resource "datadog_integration_aws_account" "account" {
  aws_account_id = "%s"
  aws_partition  = "aws"
  aws_regions {}
  auth_config {
    aws_auth_config_role {
      role_name = "testacc-datadog-integration-role"
    }
  }
  logs_config {
    lambda_forwarder {}
  }
  metrics_config {
    namespace_filters {}
  }
  resources_config {}
  traces_config {
    xray_services {}
  }
}

resource "datadog_logs_archive" "my_s3_archive" {
  depends_on = ["datadog_integration_aws_account.account"]
  name = "my first s3 archive"
  query = "service:tutu"
  s3_archive {
    bucket 		 = "my-bucket"
    path 		 = "/path/foo"
    account_id   = "%s"
    role_name    = "testacc-datadog-integration-role"
	%s
	storage_class = "STANDARD_IA"
  }
  rehydration_tags = ["team:intake", "team:app"]
  include_tags = true
	rehydration_max_scan_size_in_gb = 123
  compression_method = "ZSTD"
  partitioning_attributes = ["host", "service"]
  lookup_attributes = ["trace_id"]
}`, uniq, uniq, encryption)
}

func TestAccDatadogLogsArchiveS3_basic(t *testing.T) {
	t.Skip("This test doesn't support recording or replaying")
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accountID := uniqueAWSAccountID(ctx, t)
	encryptionNoOverride := `encryption_type = "NO_OVERRIDE"`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckArchiveAndIntegrationAWSDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: archiveS3ConfigForCreation(accountID, encryptionNoOverride),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr("datadog_logs_archive.my_s3_archive", "s3"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "name", "my first s3 archive"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "query", "service:tutu"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.bucket", "my-bucket"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.account_id", accountID),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.role_name", "testacc-datadog-integration-role"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.path", "/path/foo"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.encryption_type", "NO_OVERRIDE"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.storage_class", "STANDARD_IA"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "rehydration_tags.0", "team:intake"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "rehydration_tags.1", "team:app"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "include_tags", "true"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "rehydration_max_scan_size_in_gb", "123"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "compression_method", "ZSTD"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "partitioning_attributes.0", "host"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "partitioning_attributes.1", "service"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "lookup_attributes.0", "trace_id"),
				),
			},
		},
	})
}

// update: Ok s3
func archiveS3ConfigForUpdate(uniq string, encryption string) string {
	return fmt.Sprintf(`
resource "datadog_integration_aws_account" "account" {
  aws_account_id = "%s"
  aws_partition  = "aws"
  aws_regions {}
  auth_config {
    aws_auth_config_role {
      role_name = "testacc-datadog-integration-role"
    }
  }
  logs_config {
    lambda_forwarder {}
  }
  metrics_config {
    namespace_filters {}
  }
  resources_config {}
  traces_config {
    xray_services {}
  }
}

resource "datadog_logs_archive" "my_s3_archive" {
  depends_on = ["datadog_integration_aws_account.account"]
  name       = "my first s3 archive after update"
  query      = "service:tutu"
  s3_archive {
  	bucket 		 = "my-bucket"
	path 		 = "/path/foo"
	account_id   = "%s"
	role_name    = "testacc-datadog-integration-role"
	%s
	storage_class = "GLACIER_IR"
  }
  include_tags = false
	rehydration_max_scan_size_in_gb = 345
  compression_method = "GZIP"
}`, uniq, uniq, encryption)
}

func TestAccDatadogLogsArchiveS3Update_basic(t *testing.T) {
	t.Skip("This test doesn't support recording or replaying")
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accountID := uniqueAWSAccountID(ctx, t)
	encryptionSseS3 := `encryption_type = "SSE_S3"`
	encryptionSseKms := `
		encryption_type = "SSE_KMS"
		encryption_key = "arn:aws:kms:us-east-1:012345678901:key/DatadogIntegrationRoleKms"
	`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckArchiveAndIntegrationAWSDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: archiveS3ConfigForCreation(accountID, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "name", "my first s3 archive"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.bucket", "my-bucket"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.account_id", accountID),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.role_name", "testacc-datadog-integration-role"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.path", "/path/foo"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.encryption_type", "NO_OVERRIDE"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.storage_class", "STANDARD_IA"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "rehydration_max_scan_size_in_gb", "123"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "compression_method", "ZSTD"),
				),
			},
			{
				Config: archiveS3ConfigForUpdate(accountID, encryptionSseKms),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "name", "my first s3 archive after update"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "rehydration_tags.#", "0"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "include_tags", "false"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.bucket", "my-bucket"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.account_id", accountID),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.role_name", "testacc-datadog-integration-role"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.path", "/path/foo"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.encryption_type", "SSE_KMS"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.storage_class", "GLACIER_IR"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.encryption_key", "arn:aws:kms:us-east-1:012345678901:key/DatadogIntegrationRoleKms"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "rehydration_max_scan_size_in_gb", "345"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "compression_method", "GZIP"),
				),
			},
			{
				Config: archiveS3ConfigForUpdate(accountID, encryptionSseS3),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "name", "my first s3 archive after update"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.bucket", "my-bucket"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.account_id", accountID),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.role_name", "testacc-datadog-integration-role"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.path", "/path/foo"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.encryption_type", "SSE_S3"),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.storage_class", "GLACIER_IR"),
				),
			},
		},
	})
}

// create then update: Ok s3 with access_key_id (mutually exclusive with account_id/role_name)
func archiveS3ConfigWithAccessKey() string {
	return `
resource "datadog_logs_archive" "my_s3_archive" {
  name  = "my first s3 archive"
  query = "service:tutu"
  s3_archive {
    bucket        = "my-bucket"
    path          = "/path/foo"
    access_key_id = "AKIAIOSFODNN7EXAMPLE"
    storage_class = "STANDARD_IA"
  }
  rehydration_tags = ["team:intake", "team:app"]
  include_tags      = true
}`
}

func TestAccDatadogLogsArchiveS3AccessKey_basic(t *testing.T) {
	t.Skip("This test doesn't support recording or replaying")
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accountID := uniqueAWSAccountID(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckArchiveAndIntegrationAWSDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				// role-based (existing behavior), proving no forced diff on upgrade
				Config: archiveS3ConfigForCreation(accountID, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.account_id", accountID),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.role_name", "testacc-datadog-integration-role"),
					resource.TestCheckNoResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.access_key_id"),
				),
			},
			{
				// switch to access_key_id, dropping account_id/role_name
				Config: archiveS3ConfigWithAccessKey(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckArchiveExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.access_key_id", "AKIAIOSFODNN7EXAMPLE"),
					resource.TestCheckNoResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.account_id"),
					resource.TestCheckNoResourceAttr(
						"datadog_logs_archive.my_s3_archive", "s3_archive.0.role_name"),
				),
			},
		},
	})
}

// invalid: access_key_id and role_name are mutually exclusive
func archiveS3ConfigAccessKeyAndRoleConflict() string {
	return `
resource "datadog_logs_archive" "my_s3_archive" {
  name  = "my first s3 archive"
  query = "service:tutu"
  s3_archive {
    bucket        = "my-bucket"
    path          = "/path/foo"
    access_key_id = "AKIAIOSFODNN7EXAMPLE"
    role_name     = "testacc-datadog-integration-role"
  }
}`
}

func TestUnitDatadogLogsArchiveS3AccessKeyAndRoleConflict(t *testing.T) {
	t.Parallel()
	_, accProviders := testAccProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		IsUnitTest:        true,
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      archiveS3ConfigAccessKeyAndRoleConflict(),
				ExpectError: regexp.MustCompile(`"s3_archive.0.access_key_id": conflicts with s3_archive.0.role_name`),
			},
		},
	})
}

// invalid: neither account_id nor access_key_id specified
func archiveS3ConfigNoAuth() string {
	return `
resource "datadog_logs_archive" "my_s3_archive" {
  name  = "my first s3 archive"
  query = "service:tutu"
  s3_archive {
    bucket = "my-bucket"
    path   = "/path/foo"
  }
}`
}

func TestUnitDatadogLogsArchiveS3NoAuth(t *testing.T) {
	t.Parallel()
	_, accProviders := testAccProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		IsUnitTest:        true,
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      archiveS3ConfigNoAuth(),
				ExpectError: regexp.MustCompile(`"s3_archive.0.account_id": one of`),
			},
		},
	})
}

func testAccCheckArchiveExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := archiveExistsChecker(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func archiveExistsChecker(ctx context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type == "datadog_logs_archive" {
			id := r.Primary.ID
			if _, _, err := apiInstances.GetLogsArchivesApiV2().GetLogsArchive(ctx, id); err != nil {
				return fmt.Errorf("received an error when retrieving archive, (%s)", err)
			}
		}
	}
	return nil
}

func testAccCheckArchiveAndIntegrationAzureDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		err := testAccCheckArchiveDestroy(accProvider)(s)
		if err != nil {
			return err
		}
		err = checkIntegrationAzureDestroy(accProvider)(s)
		return err
	}
}

func testAccCheckArchiveAndIntegrationGCSDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		err := testAccCheckArchiveDestroy(accProvider)(s)
		if err != nil {
			return err
		}
		err = checkIntegrationGCPDestroy(accProvider)(s)
		return err
	}
}

func testAccCheckArchiveAndIntegrationAWSDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		err := testAccCheckArchiveDestroy(accProvider)(s)
		if err != nil {
			return err
		}
		err = IntegrationAwsAccountDestroyHelper(accProvider.Auth, s, accProvider.DatadogApiInstances)
		return err
	}
}

func testAccCheckArchiveDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth
		if err := archiveDestroyHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func archiveDestroyHelper(ctx context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type == "datadog_logs_archive" {
			id := r.Primary.ID
			err := utils.Retry(2, 5, func() error {
				if r.Primary.ID != "" {
					_, httpresp, err := apiInstances.GetLogsArchivesApiV2().GetLogsArchive(ctx, id)
					if err != nil {
						if httpresp != nil && httpresp.StatusCode == 404 {
							return nil
						}
						return &utils.FatalError{Prob: fmt.Sprintf("received an error retrieving logs archives %s", err)}
					}
					return &utils.RetryableError{Prob: "logs archive still exists"}
				}
				return nil
			})
			return err
		}
	}
	return nil
}
