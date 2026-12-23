package test

import (
	"context"
	b64 "encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/datadog"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV1"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDatadogSyntheticsAPITest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	variableName := getUniqueVariableName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsAPITestConfig(testName, variableName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"datadog_synthetics_test.foo", "assertion.4.operator", "md5"),
				),
			},
			{
				ResourceName:      "datadog_synthetics_test.foo",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDatadogSyntheticsSSLTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsSSLTestConfig(testName),
			},
			{
				ResourceName:      "datadog_synthetics_test.ssl",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDatadogSyntheticsTCPTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsTCPTestConfig(testName),
			},
			{
				ResourceName:      "datadog_synthetics_test.tcp",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDatadogSyntheticsDNSTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsDNSTestConfig(testName),
			},
			{
				ResourceName:      "datadog_synthetics_test.dns",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
func TestAccDatadogSyntheticsGRPCTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsGRPCTestConfig(testName),
			},
			{
				ResourceName:      "datadog_synthetics_test.grpc",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsBrowserTestConfig(testName),
			},
			{
				ResourceName:            "datadog_synthetics_test.bar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"options_list", "browser_variable", "browser_step", "request_client_certificate"},
			},
		},
	})
}
func TestAccDatadogSyntheticsMobileTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsMobileTestConfig(testName),
			},
			{
				ResourceName:            "datadog_synthetics_test.bar",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"mobile_options_list", "config_variable", "mobile_step"},
			},
		},
	})
}

func TestAccDatadogSyntheticsAPITest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsAPITest_DeprecatedHttpVersion(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsAPITestConfigDeprecatedHttpVersion(testName),
				Check: resource.ComposeTestCheckFunc(
					testSyntheticsTestExists(accProvider),
				),
			},
		},
	})
}

func createSyntheticsAPITestConfigDeprecatedHttpVersion(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "foo" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		http_version = "http2"
	}

	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		tick_every = 60
		min_location_failed = 1
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar"]

	status = "paused"
}`, uniq)
}

func TestAccDatadogSyntheticsAPITest_EmptyLocations(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config:      createSyntheticsAPITestConfigEmptyLocations(testName),
				ExpectError: regexp.MustCompile(`locations must not be empty for synthetics API and browser tests`),
			},
		},
	})
}

func TestAccDatadogSyntheticsAPITest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStep(ctx, accProvider, t),
			updateSyntheticsAPITestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsAPITest_BasicNewAssertionsOptions(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStepNewAssertionsOptions(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsAPITest_BasicTargetAndTargetValueCanBeNumberOrString(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStepTargetAndTargetValueCanBeNumberOrString(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsAPITest_AdvancedScheduling(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStepAdvancedScheduling(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsAPITest_UpdatedNewAssertionsOptions(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStepNewAssertionsOptions(ctx, accProvider, t),
			updateSyntheticsAPITestStepNewAssertionsOptions(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsAPITest_UpdatedTargetAndTargetValueCanBeNumberOrString(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestStepTargetAndTargetValueCanBeNumberOrString(ctx, accProvider, t),
			updateSyntheticsAPITestStepTargetAndTargetValueCanBeNumberOrString(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsApiTest_FileUpload(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	filesCreation := []datadogV1.SyntheticsTestRequestBodyFile{createSyntheticsAPIRequestFileStruct(
		"file1", "file.txt", "this is the original file content", "text/plain")}
	filesUpdate := []datadogV1.SyntheticsTestRequestBodyFile{createSyntheticsAPIRequestFileStruct(
		"file1", "file.txt", "this is the new file content", "text/plain")}

	// This variable is used to share the previous bucket key between the different test steps, and make sure it's updated.
	var previousBucketKey string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsAPITestFileUpload(ctx, accProvider, t, testName, filesCreation, &previousBucketKey, true),
			createSyntheticsAPITestFileUpload(ctx, accProvider, t, testName, filesUpdate, &previousBucketKey, true),
			createSyntheticsAPITestFileUpload(ctx, accProvider, t, testName, filesUpdate, &previousBucketKey, false),
		},
	})
}

func TestAccDatadogSyntheticsSSLTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsSSLTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsSSLTest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsSSLTestStep(ctx, accProvider, t),
			updateSyntheticsSSLTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsSSLMissingTagsAttributeTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsSSLMissingTagsAttributeTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsTCPTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsTCPTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsTCPTest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsTCPTestStep(ctx, accProvider, t),
			updateSyntheticsTCPTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsDNSTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsDNSTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsDNSTest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsDNSTestStep(ctx, accProvider, t),
			updateSyntheticsDNSTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsICMPTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsICMPTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsUDPTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsUDPTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsWebsocketTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsWebsocketTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsWebsocketTest_Base64Message(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsWebsocketBase64TestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsGRPCTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsGRPCTestStep(ctx, accProvider, t),
			updateSyntheticsGRPCTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_NoSteps(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestWithoutStepsStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_EmptyLocations(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config:      createSyntheticsBrowserTestConfigEmptyLocations(testName),
				ExpectError: regexp.MustCompile(`locations must not be empty for synthetics API and browser tests`),
			},
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStep(ctx, accProvider, t),
			updateSyntheticsBrowserTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_UpdatedWithoutSteps(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStep(ctx, accProvider, t),
			updateSyntheticsBrowserTestWithoutStepsStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsMobileTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMobileTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsMobileTest_NoSteps(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMobileTestWithoutStepsStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsMobileTest_MultiLocator(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	const resourceName = "datadog_synthetics_test.bar"
	const elementPath = "mobile_step.0.params.0.element.0."
	const absoluteLocator = `/*[local-name()="XCUIElementTypeStaticText"][1]`
	const contentLocator = `[{"tagName":"XCUIElementTypeStaticText","text":"tap","textType":"directText"}]`
	multiLocatorConfig := func(relativeLocator string) string {
		return createSyntheticsMobileTestMultiLocatorConfig(testName, fmt.Sprintf(`
        multi_locator = {
          ab = %q
          co = %q
          ro = %q
        }`, absoluteLocator, contentLocator, relativeLocator))
	}
	checkMultiLocator := func(relativeLocator string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(providers.sdkV2Provider),
			resource.TestCheckResourceAttr(resourceName, elementPath+"multi_locator.%", "3"),
			resource.TestCheckResourceAttr(resourceName, elementPath+"multi_locator.ab", absoluteLocator),
			resource.TestCheckResourceAttr(resourceName, elementPath+"multi_locator.co", contentLocator),
			resource.TestCheckResourceAttr(resourceName, elementPath+"multi_locator.ro", relativeLocator),
			resource.TestCheckResourceAttr(resourceName, elementPath+"user_locator.#", "0"),
		)
	}
	initialConfig := multiLocatorConfig(`//*[@name="Tap"]`)
	updatedConfig := multiLocatorConfig(`//*[@name="Tap again"]`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{Config: initialConfig, Check: checkMultiLocator(`//*[@name="Tap"]`)},
			{Config: updatedConfig, Check: checkMultiLocator(`//*[@name="Tap again"]`)},
			{
				Config: createSyntheticsMobileTestMultiLocatorConfig(testName, `
        user_locator {
          fail_test_on_cannot_locate = true
          values {
            type  = "id"
            value = "some_id"
          }
        }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, elementPath+"multi_locator.%", "0"),
					resource.TestCheckResourceAttr(resourceName, elementPath+"user_locator.0.values.0.value", "some_id"),
				),
			},
			{Config: initialConfig, Check: checkMultiLocator(`//*[@name="Tap"]`)},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{Config: initialConfig, PlanOnly: true},
		},
	})
}

func createSyntheticsMobileTestMultiLocatorConfig(uniq, locator string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
  name      = %q
  type      = "mobile"
  status    = "paused"
  message   = ""
  locations = []

  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id   = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
  }

  mobile_step {
    name = "Tap"
    type = "tap"
    params {
      element {
        context      = "NATIVE_APP"
        context_type = "native"
        view_name    = "StaticText"
        text_content = "Tap"
        %s
      }
    }
  }
}`, uniq, locator)
}

func TestAccDatadogSyntheticsMobileTest_MonitorOptions(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	const resourceName = "datadog_synthetics_test.bar"
	const monitorPath = "mobile_options_list.0.monitor_options.0."
	checkMonitorOptions := func(preset, interval, occurrences string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(providers.sdkV2Provider),
			resource.TestCheckResourceAttr(resourceName, monitorPath+"notification_preset_name", preset),
			resource.TestCheckResourceAttr(resourceName, monitorPath+"renotify_interval", interval),
			resource.TestCheckResourceAttr(resourceName, monitorPath+"renotify_occurrences", occurrences),
		)
	}
	presetOnly := createSyntheticsMobileTestMonitorOptionsConfig(testName, `notification_preset_name = "hide_handles"`)
	enabled := createSyntheticsMobileTestMonitorOptionsConfig(testName, `
      notification_preset_name = "hide_query"
      renotify_interval        = 30
      renotify_occurrences     = 3`)
	disabled := createSyntheticsMobileTestMonitorOptionsConfig(testName, `
      notification_preset_name = "hide_handles"
      renotify_interval        = 0
      renotify_occurrences     = 0`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{Config: presetOnly, Check: checkMonitorOptions("hide_handles", "0", "0")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: enabled, Check: checkMonitorOptions("hide_query", "30", "3")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: presetOnly, Check: checkMonitorOptions("hide_handles", "0", "0")},
			{Config: enabled, Check: checkMonitorOptions("hide_query", "30", "3")},
			{Config: disabled, Check: checkMonitorOptions("hide_handles", "0", "0")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: disabled, PlanOnly: true},
		},
	})
}

func createSyntheticsMobileTestMonitorOptionsConfig(uniq, monitorOptions string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
  name      = %q
  type      = "mobile"
  status    = "paused"
  message   = ""
  locations = []

  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id   = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
    monitor_options {
      %s
    }
  }
}`, uniq, monitorOptions)
}

func TestAccDatadogSyntheticsMobileTest_TypeTextDelay(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	const resourceName = "datadog_synthetics_test.bar"
	checkDelay := func(delay string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(providers.sdkV2Provider),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.type", "typeText"),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.params.0.value", "hello"),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.params.0.delay", delay),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.params.0.with_enter", "true"),
		)
	}
	withoutDelay := createSyntheticsMobileTestTypeTextDelayConfig(testName, "")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{Config: withoutDelay, Check: checkDelay("0")},
			{Config: createSyntheticsMobileTestTypeTextDelayConfig(testName, "delay = 125"), Check: checkDelay("125")},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{Config: createSyntheticsMobileTestTypeTextDelayConfig(testName, "delay = 0"), Check: checkDelay("0")},
			{Config: createSyntheticsMobileTestTypeTextDelayConfig(testName, "delay = 250"), Check: checkDelay("250")},
			{Config: withoutDelay, Check: checkDelay("0")},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{Config: withoutDelay, PlanOnly: true},
		},
	})
}

func createSyntheticsMobileTestTypeTextDelayConfig(uniq, delay string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
  name      = %q
  type      = "mobile"
  status    = "paused"
  message   = ""
  locations = []

  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id   = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
  }

  mobile_step {
    name    = "Type text"
    type    = "typeText"
    timeout = 30
    params {
      value      = "hello"
      with_enter = true
      %s
      element {
        context      = "NATIVE_APP"
        context_type = "native"
        user_locator {
          fail_test_on_cannot_locate = true
          values {
            type  = "id"
            value = "some-input"
          }
        }
      }
    }
  }
}`, uniq, delay)
}

func TestAccDatadogSyntheticsMobileTest_StepParams(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	const resourceName = "datadog_synthetics_test.bar"
	check := func(wait, maxScrolls, enabled, example, endY string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(providers.sdkV2Provider),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.#", "7"),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.params.0.variable.0.name", "EXTRACTED_VALUE"),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.params.0.variable.0.example", example),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.1.params.0.x", "0.2"),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.1.params.0.y", endY),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.2.params.0.enable", enabled),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.3.params.0.value", wait),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.4.params.0.max_scrolls", maxScrolls),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.5.type", "pressBack"),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.6.type", "restartApplication"),
		)
	}
	initial := createSyntheticsMobileStepParamsConfig(testName, 1, 3, true, "first", 0.2)
	updated := createSyntheticsMobileStepParamsConfig(testName, 2, 5, false, "second", 0.3)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{Config: initial, Check: check("1", "3", "true", "first", "0.2")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: initial, PlanOnly: true},
			{Config: updated, Check: check("2", "5", "false", "second", "0.3")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: updated, PlanOnly: true},
		},
	})
}

func createSyntheticsMobileStepParamsConfig(name string, wait, maxScrolls int, enabled bool, example string, endY float64) string {
	element := `element {
      context = "NATIVE_APP"
      context_type = "native"
      user_locator {
        fail_test_on_cannot_locate = true
        values {
          type = "id"
          value = "some-input"
        }
      }
    }`
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
  name = %q
  type = "mobile"
  status = "paused"
  message = ""
  locations = []
  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
  }
  mobile_step {
    name = "Extract variable"
    type = "extractVariable"
    params {
      variable {
        name = "EXTRACTED_VALUE"
        example = %q
      }
      %s
    }
  }
  mobile_step {
    name = "Scroll"
    type = "scroll"
    params {
      x = 0.2
      y = %g
    }
  }
  mobile_step {
    name = "Toggle WiFi"
    type = "toggleWiFi"
    params {
      enable = %t
    }
  }
  mobile_step {
    name = "Wait"
    type = "wait"
    params {
      value = %q
    }
  }
  mobile_step {
    name = "Scroll to element"
    type = "scrollToElement"
    params {
      direction = "down"
      max_scrolls = %d
      %s
    }
  }
  mobile_step {
    name = "Press back"
    type = "pressBack"
    params {}
  }
  mobile_step {
    name = "Restart application"
    type = "restartApplication"
    params {}
  }
}`, name, example, element, endY, enabled, fmt.Sprint(wait), maxScrolls, element)
}

func TestAccDatadogSyntheticsMobileTest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMobileTestStep(ctx, accProvider, t),
			updateSyntheticsMobileTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsMobileTest_UpdatedWithoutSteps(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMobileTestStep(ctx, accProvider, t),
			updateSyntheticsMobileTestWithoutStepsStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_Updated_RumSettings(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStep(ctx, accProvider, t),
			updateSyntheticsBrowserTestStepRumSettings(ctx, accProvider, t),
			updateSyntheticsBrowserTestStepRumSettingsEnabled(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTestBrowserVariables_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestBrowserVariablesStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTestBrowserNewBrowserStep_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStepNewBrowserStep(ctx, accProvider, t, testName),
		},
	})
}

func TestAccDatadogSyntheticsTestBrowserMML_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStepMML(ctx, accProvider, t, testName),
			updateBrowserTestMML(ctx, accProvider, t, testName),
			updateSyntheticsBrowserTestMmlStep(ctx, accProvider, t),
			updateSyntheticsBrowserTestForceMmlStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsTestBrowserUserLocator_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStepUserLocator(ctx, accProvider, t, testName),
		},
	})
}

func TestAccDatadogSyntheticsTestBrowserUserLocator_NoElement(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestStepUserLocatorNoElement(ctx, accProvider, t, testName),
		},
	})
}

func TestAccDatadogSyntheticsTestMultistepApi_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	fwProvider := providers.frameworkProvider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMultistepAPITest(ctx, accProvider, fwProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsTestMultistepApi_FileUpload(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	filesCreation := []datadogV1.SyntheticsTestRequestBodyFile{createSyntheticsAPIRequestFileStruct(
		"file1", "file.txt", "this is the original file content", "text/plain")}
	filesUpdate := []datadogV1.SyntheticsTestRequestBodyFile{createSyntheticsAPIRequestFileStruct(
		"file1", "file.txt", "this is the new file content", "text/plain")}

	// This variable is used to share the previous bucket key between the different test steps, and make sure it's updated.
	var previousBucketKey string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMultistepAPITestFileUpload(ctx, accProvider, t, testName, filesCreation, &previousBucketKey, true),
			createSyntheticsMultistepAPITestFileUpload(ctx, accProvider, t, testName, filesUpdate, &previousBucketKey, true),
			createSyntheticsMultistepAPITestFileUpload(ctx, accProvider, t, testName, filesUpdate, &previousBucketKey, false),
		},
	})
}

func TestAccDatadogSyntheticsTestMultistepApi_AllSubtypes(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMultistepAPITestAllStepSubtypes(ctx, accProvider, t),
			updateSyntheticsMultistepAPITestAllStepSubtypes(ctx, accProvider, t),
		},
	})
}

// Requires the synthetics-mcp-api-testing experiment enabled on the test org.
func TestAccDatadogSyntheticsTestMultistepApi_MCP(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsMultistepAPITestMCP(ctx, accProvider, t),
		},
	})
}

// When conciliating the config and the state, the provider is not updating the ML in the state as
// a side effect of the diffSuppressFunc, but it nonetheless updates the other fields.
// So after reordering the steps in the config, the state contains steps with mixed up MLs.
// This propagates to the crafted request to update the test on the backend, and eventually mess up
// the remote test.
//
// To fix this issue, the user can provide a local key for each step to track steps when reordering.
// The provider can use the local key to reconcile the right ML into the right step.
// The following two tests are validating this is working properly, by first creating a test, and
// then reordering its steps.
func TestAccDatadogSyntheticsBrowser_UpdateStepsWithLocalML(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	stepsCreatedStr := ""
	for _, step := range [4]string{
		createSyntheticsBrowserStepsConfigWithLocalML(string("first")),
		createSyntheticsBrowserStepsConfigWithLocalML(string("second")),
		createSyntheticsBrowserStepsConfigWithLocalML(string("third")),
		createSyntheticsBrowserStepsConfigWithLocalML(string("fourth")),
	} {
		stepsCreatedStr += step + "\n\n"
	}

	stepsUpdatedStr := ""
	for _, step := range [4]string{
		createSyntheticsBrowserStepsConfigWithLocalML(string("first")),
		createSyntheticsBrowserStepsConfigWithLocalML(string("third")),
		createSyntheticsBrowserStepsConfigWithLocalML(string("second")),
		createSyntheticsBrowserStepsConfigWithLocalML(string("fourth")),
	} {
		stepsUpdatedStr += step + "\n\n"
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestWithMultipleStepsWithLocalMLStep(ctx, accProvider, t, testName, stepsCreatedStr),
			updateSyntheticsBrowserTestWithMultipleStepsWithLocalMLStep(ctx, accProvider, t, testName, stepsUpdatedStr),
		},
	})
}

func createSyntheticsBrowserTestWithMultipleStepsConfigWithLocalML(uniq string, steps string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "test" {
	locations  = ["aws:eu-central-1"]
	device_ids = ["chrome.laptop_large"]
	name = "%[1]s"
	status     = "paused"
	type       = "browser"

	%[2]s

	options_list {
		initial_navigation_timeout = 15
		blocked_request_patterns   = ["https://example.com/*"]
		tick_every                 = 3600
		retry {
			count    = 0
		}
	}
	request_definition {
		method  = "GET"
		timeout = 60
		url     = "https://developer.mozilla.org/en-US/docs/Web/HTML/Attributes/disabled"
	}
}`, uniq, steps)
}

func createSyntheticsBrowserStepsConfigWithLocalML(uniq string) string {
	return fmt.Sprintf(`
	browser_step {
		local_key    = "%[1]s"
		is_critical = true
		name        = "step name %[1]s"
		timeout     = 5
		type        = "assertElementContent"
		params {
			check     = "contains"
			element   = jsonencode(%[2]s)
			modifiers = []
			value     = "step %[1]s value"
		}
	}`, uniq, createSyntheticsBrowserStepMLElement(uniq))
}

func createSyntheticsBrowserStepMLElement(uniq string) string {
	return fmt.Sprintf(`{"multiLocator":{"ab":"ab %[1]s","at":"at %[1]s","cl":"cl %[1]s","clt":"clt %[1]s","co":"co %[1]s"},"targetOuterHTML":"targetOuterHTML %[1]s","url":"https://developer.mozilla.org/en-US/docs/Web/HTML/Attributes/disabled"}`, uniq)
}

func createSyntheticsBrowserStepULElement(uniq string) string {
	return fmt.Sprintf(`{"userLocator":{"failTestOnCannotLocate":false,"values":[{"type":"css","value":".%[1]s"}]}}`, uniq)
}

func mergeSyntheticsBrowserStepElements(elementA string, elementB string) string {
	element := make(map[string]interface{})
	for _, elementStr := range [2]string{elementA, elementB} {
		elementMap := make(map[string]interface{})
		utils.GetMetadataFromJSON([]byte(elementStr), &elementMap)
		for key, value := range elementMap {
			element[key] = value
		}
	}

	jsonElement, _ := json.Marshal(element)
	return string(jsonElement)
}

func createSyntheticsBrowserTestWithMultipleStepsWithLocalMLStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, steps string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestWithMultipleStepsConfigWithLocalML(testName, steps),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.name", "step name first"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.params.0.element", createSyntheticsBrowserStepMLElement("first")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.name", "step name second"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.params.0.element", createSyntheticsBrowserStepMLElement("second")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.name", "step name third"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.params.0.element", createSyntheticsBrowserStepMLElement("third")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.name", "step name fourth"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.params.0.element", createSyntheticsBrowserStepMLElement("fourth")),
		),
	}
}

func updateSyntheticsBrowserTestWithMultipleStepsWithLocalMLStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, steps string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestWithMultipleStepsConfigWithLocalML(testName, steps),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.name", "step name first"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.params.0.element", createSyntheticsBrowserStepMLElement("first")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.name", "step name third"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.params.0.element", createSyntheticsBrowserStepMLElement("third")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.name", "step name second"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.params.0.element", createSyntheticsBrowserStepMLElement("second")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.name", "step name fourth"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.params.0.element", createSyntheticsBrowserStepMLElement("fourth")),
		),
	}
}

func TestAccDatadogSyntheticsBrowser_UpdateStepsWithRemoteML(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	stepsCreatedStr := ""
	for _, step := range [4]string{
		createSyntheticsBrowserStepsConfigWithLocalMLandNoLocalKey(),
		createSyntheticsBrowserStepsConfigWithRemoteML(string("second")),
		createSyntheticsBrowserStepsConfigWithRemoteML(string("third")),
		createSyntheticsBrowserStepsConfigWithRemoteML(string("fourth")),
	} {
		stepsCreatedStr += step + "\n\n"
	}

	stepsUpdatedStr := ""
	for _, step := range [4]string{
		createSyntheticsBrowserStepsConfigWithLocalMLandNoLocalKey(),
		createSyntheticsBrowserStepsConfigWithRemoteML(string("third")),
		createSyntheticsBrowserStepsConfigWithRemoteML(string("second")),
		createSyntheticsBrowserStepsConfigWithRemoteML(string("fourth")),
	} {
		stepsUpdatedStr += step + "\n\n"
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestWithMultipleStepsWithRemoteMLStep(ctx, accProvider, t, testName, stepsCreatedStr),
			updateMLinSyntheticsBrowserTestWithMultipleStepsWithRemoteMLStep(ctx, accProvider, t, testName, stepsCreatedStr),
			updateSyntheticsBrowserTestWithMultipleStepsWithRemoteMLStep(ctx, accProvider, t, testName, stepsUpdatedStr),
		},
	})
}

func createSyntheticsBrowserTestWithMultipleStepsConfig(uniq string, steps string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "test" {
	locations  = ["aws:eu-central-1"]
	device_ids = ["chrome.laptop_large"]
	name = "%[1]s"
	status     = "paused"
	type       = "browser"

	%[2]s

	options_list {
		initial_navigation_timeout = 15
		blocked_request_patterns   = ["https://example.com/*"]
		tick_every                 = 3600
		retry {
			count    = 0
		}
	}
	request_definition {
		method  = "GET"
		timeout = 60
		url     = "https://developer.mozilla.org/en-US/docs/Web/HTML/Attributes/disabled"
	}
}`, uniq, steps)
}

/**	Step that doesn't have a `local_key` attribute. */
func createSyntheticsBrowserStepsConfigWithLocalMLandNoLocalKey() string {
	return fmt.Sprintf(`
	browser_step {
		name        = "step name without local key"
		type        = "assertElementContent"
		params {
			check     = "contains"
			element   = jsonencode(%[1]s)
			modifiers = []
			value     = "step value"
		}
	}`, createSyntheticsBrowserStepMLElement("no local key"))
}

func createSyntheticsBrowserStepsConfigWithRemoteML(uniq string) string {
	return fmt.Sprintf(`
	browser_step {
		local_key    = "%[1]s"
		name        = "step name %[1]s"
		type        = "assertElementContent"
		params {
			check     = "contains"
			modifiers = []
			element_user_locator {
				value {
				type  = "css"
				value = ".%[1]s"
				}
			}
			value     = "step %[1]s value"
		}
	}`, uniq)
}

func createSyntheticsBrowserTestWithMultipleStepsWithRemoteMLStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, steps string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestWithMultipleStepsConfig(testName, steps),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.name", "step name without local key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.params.0.element", createSyntheticsBrowserStepMLElement("no local key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.name", "step name second"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.params.0.element", createSyntheticsBrowserStepULElement("second")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.name", "step name third"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.params.0.element", createSyntheticsBrowserStepULElement("third")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.name", "step name fourth"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.params.0.element", createSyntheticsBrowserStepULElement("fourth")),
			// Fill in the missing ML in the steps, to simulate the backend computing the ML.
			editSyntheticsTestMML(accProvider, []string{
				createSyntheticsBrowserStepMLElement("no local key"),
				createSyntheticsBrowserStepMLElement("second"),
				createSyntheticsBrowserStepMLElement("third"),
				createSyntheticsBrowserStepMLElement("fourth"),
			}),
		),
	}
}

func updateMLinSyntheticsBrowserTestWithMultipleStepsWithRemoteMLStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, steps string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestWithMultipleStepsConfig(testName, steps),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.name", "step name without local key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.params.0.element", createSyntheticsBrowserStepMLElement("no local key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.name", "step name second"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.params.0.element", mergeSyntheticsBrowserStepElements(createSyntheticsBrowserStepULElement("second"), createSyntheticsBrowserStepMLElement("second"))),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.name", "step name third"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.params.0.element", mergeSyntheticsBrowserStepElements(createSyntheticsBrowserStepULElement("third"), createSyntheticsBrowserStepMLElement("third"))),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.name", "step name fourth"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.params.0.element", mergeSyntheticsBrowserStepElements(createSyntheticsBrowserStepULElement("fourth"), createSyntheticsBrowserStepMLElement("fourth"))),
		),
	}
}

func updateSyntheticsBrowserTestWithMultipleStepsWithRemoteMLStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, steps string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestWithMultipleStepsConfig(testName, steps),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.name", "step name without local key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.0.params.0.element", createSyntheticsBrowserStepMLElement("no local key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.name", "step name third"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.1.params.0.element", mergeSyntheticsBrowserStepElements(createSyntheticsBrowserStepULElement("third"), createSyntheticsBrowserStepMLElement("third"))),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.name", "step name second"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.2.params.0.element", mergeSyntheticsBrowserStepElements(createSyntheticsBrowserStepULElement("second"), createSyntheticsBrowserStepMLElement("second"))),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.name", "step name fourth"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test", "browser_step.3.params.0.element", mergeSyntheticsBrowserStepElements(createSyntheticsBrowserStepULElement("fourth"), createSyntheticsBrowserStepMLElement("fourth"))),
		),
	}
}

func createSyntheticsAPITestConfigFileUpload(uniq string, requestFiles []datadogV1.SyntheticsTestRequestBodyFile) string {
	fileBlocks := ""
	for _, file := range requestFiles {
		fileBlocks += createSyntheticsAPIRequestFileBlock(file) + "\n\n"
	}

	return fmt.Sprintf(`
resource "datadog_synthetics_test" "foo" {
	type = "api"
	subtype = "http"

	request_headers = {
		"Content-Type" = "multipart/form-data; boundary=\"DatadogSyntheticsFiles\""
	}

	request_definition {
		method = "POST"
		url = "https://www.datadoghq.com"
		body_type = "multipart/form-data"
		timeout = 30
		no_saving_response_body = true
		form = {
			"foo" = "bar"
		}
	}

	%[2]s

	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		allow_insecure = true
		tick_every = 60
		follow_redirects = true
		min_failure_duration = 0
		min_location_failed = 1
		http_version = "http2"
		retry {
			count = 1
		}
		monitor_name = "%[1]s-monitor"
		monitor_priority = 5
		ci {
			execution_rule = "blocking"
		}
		ignore_server_certificate_error = true
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq, fileBlocks)
}

func createSyntheticsAPIRequestFileStruct(fileName string, originalFileName string, fileContent string, fileType string) datadogV1.SyntheticsTestRequestBodyFile {
	encodedContent := b64.StdEncoding.EncodeToString([]byte(fileContent))
	fileSize := int64(len(fileContent))
	encoding := "base64"

	return datadogV1.SyntheticsTestRequestBodyFile{
		Name:             &fileName,
		OriginalFileName: &originalFileName,
		Content:          &encodedContent,
		Type:             &fileType,
		Size:             &fileSize,
		Encoding:         &encoding,
	}
}

func createSyntheticsAPIRequestFileBlock(file datadogV1.SyntheticsTestRequestBodyFile) string {
	block := fmt.Sprintf(`
	request_file {
		content = "%s"
		name = "%s"
		original_file_name = "%s"
		size = "%d"
		type = "%s"`, *file.Content, *file.Name, *file.OriginalFileName, *file.Size, *file.Type)

	if file.Encoding != nil {
		block += fmt.Sprintf(`
		encoding = "%s"`, *file.Encoding)
	}

	block += `
	}
`
	return block
}

var bucketKeyRegex, _ = regexp.Compile("^api-upload-file/[a-z0-9]{3}-[a-z0-9]{3}-[a-z0-9]{3}/[-:._0-9Ta-z]*\\.json$")

func createSyntheticsAPITestFileUpload(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, files []datadogV1.SyntheticsTestRequestBodyFile, previousBucketKey *string, bucketKeyShouldUpdate bool) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsAPITestConfigFileUpload(testName, files),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_headers.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_headers.Content-Type", "multipart/form-data; boundary=\"DatadogSyntheticsFiles\""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.method", "POST"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.body_type", "multipart/form-data"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.form.%", "1"), // this is failing
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.form.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.name", *files[0].Name),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.original_file_name", *files[0].OriginalFileName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.size", fmt.Sprintf("%d", *files[0].Size)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.type", *files[0].Type),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.content", *files[0].Content),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.encoding", "base64"),
			resource.TestMatchResourceAttr(
				"datadog_synthetics_test.foo", "request_file.0.bucket_key", bucketKeyRegex),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.foo", "monitor_id"),
			func(s *terraform.State) error {
				for _, r := range s.RootModule().Resources {
					if r.Type == "datadog_synthetics_test" {
						// We aren't sure yet how to let the provider check if the content was updated to upload it again.
						// Hence, the provider is uploading the file every time the resource is modified.
						// Checking if the bucket key is different from the previous one allows to make sure the file is uploaded every time.
						if previousBucketKey != nil && r.Primary.Attributes["request_file.0.bucket_key"] == *previousBucketKey && bucketKeyShouldUpdate {
							return fmt.Errorf("Terraform plan is not uploading and updating the bucket key: %s", *previousBucketKey)
						}
						*previousBucketKey = r.Primary.Attributes["request_file.0.bucket_key"]
					}
				}
				return nil
			},
		),
	}
}

func createSyntheticsAPITestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	variableName := getUniqueVariableName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsAPITestConfig(testName, variableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.timeout", "0"), // not saved in the backend
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.body_type", "text/plain"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.no_saving_response_body", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_basicauth.0.type", "ntlm"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_basicauth.0.username", "ntlm-username"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_basicauth.0.password", "ntlm-password"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_basicauth.0.domain", "ntlm-domain"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_basicauth.0.workstation", "ntlm-workstation"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_proxy.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_proxy.0.url", "https://proxy.url"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_proxy.0.headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_proxy.0.headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_proxy.0.headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "variables_from_script", "dd.variable.set('FOO', 'hello');"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.#", "6"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.type", "header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.property", "content-type"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.target", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.1.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.1.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.2.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.2.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.2.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.2.timings_scope", "withoutDNS"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.3.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.3.operator", "doesNotContain"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.3.target", "terraform"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.5.type", "javascript"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.5.code", "const hello = 'world';"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.foo", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.allow_insecure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.follow_redirects", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.bits_ai_auto_investigate", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.retry.0.count", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.monitor_priority", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0_list.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.ci.0.execution_rule", "blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.ignore_server_certificate_error", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.http_version", "http2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "status", "paused"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.0.name", "VARIABLE_NAME"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.0.example", "123"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.0.secure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.1.type", "global"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "config_variable.1.name", "GLOBAL_VAR"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.foo", "monitor_id"),
		),
	}
}

func createSyntheticsAPITestConfig(uniq string, variableName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "global_variable" {
  name        = "%[2]s"
  description = "a global variable"
  tags        = ["foo:bar", "baz"]
  value       = "variable-value"
}

resource "datadog_synthetics_test" "foo" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		body_type = "text/plain"
		no_saving_response_body = true
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}
	variables_from_script = "dd.variable.set('FOO', 'hello');"

	request_basicauth {
		type = "ntlm"
		username = "ntlm-username"
		password = "ntlm-password"
		domain = "ntlm-domain"
		workstation = "ntlm-workstation"
	}

	request_proxy {
		url = "https://proxy.url"
		headers = {
			Accept = "application/json"
			X-Datadog-Trace-ID = "123456789"
		}
	}

	assertion {
		type = "header"
		property = "content-type"
		operator = "contains"
		target = "application/json"
	}
	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}
	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
		timings_scope = "withoutDNS"
	}
	assertion {
		type = "body"
		operator = "doesNotContain"
		target = "terraform"
	}
	assertion {
		type = "bodyHash"
		operator = "md5"
		target = "a"
	}
	assertion {
		type = "javascript"
		code = "const hello = 'world';"
	}
	locations = [ "aws:eu-central-1" ]

	options_list {
		allow_insecure = true
		tick_every = 60
		follow_redirects = true
		min_failure_duration = 0
		min_location_failed = 1
		http_version = "http2"
		bits_ai_auto_investigate = true
		retry {
			count = 1
		}
		monitor_name = "%[1]s-monitor"
		monitor_priority = 5
		ci {
			execution_rule = "blocking"
		}
		ignore_server_certificate_error = true
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	config_variable {
		type = "text"
		name = "VARIABLE_NAME"
		secure = false
		pattern = "{{numeric(3)}}"
		example = "123"
	}

	config_variable {
		type = "global"
		name = "GLOBAL_VAR"
		id   = datadog_synthetics_global_variable.global_variable.id
		secure = false
	}
}`, uniq, variableName)
}

func createSyntheticsAPITestConfigAdvancedScheduling(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "advanced_scheduling" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		body_type = "text/plain"
		timeout = 30
		no_saving_response_body = true
		persist_cookies = true
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}

	assertion {
		type = "header"
		property = "content-type"
		operator = "contains"
		target = "application/json"
	}
	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}
	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		allow_insecure = true
		tick_every = 60
		follow_redirects = true
		min_failure_duration = 0
		min_location_failed = 1
		http_version = "http2"
		retry {
			count = 1
		}
		monitor_name = "%[1]s-monitor"
		monitor_priority = 5
		ci {
			execution_rule = "blocking"
		}
		ignore_server_certificate_error = true
		scheduling {
			timeframes {
				day=1
				from="07:00"
				to="18:00"
			}
			timezone = "America/New_York"
		}
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func createSyntheticsAPITestStepAdvancedScheduling(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsAPITestConfigAdvancedScheduling(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "request_definition.0.body_type", "text/plain"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "request_definition.0.no_saving_response_body", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "request_definition.0.persist_cookies", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.0.type", "header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.0.property", "content-type"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.0.target", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.1.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.1.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.2.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.2.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "assertion.2.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.advanced_scheduling", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.allow_insecure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.follow_redirects", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.retry.0.count", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.monitor_priority", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0_list.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.ci.0.execution_rule", "blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.ignore_server_certificate_error", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.scheduling.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.scheduling.0.timeframes.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.scheduling.0.timeframes.0.from", "07:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.scheduling.0.timeframes.0.to", "18:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.scheduling.0.timeframes.0.day", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "options_list.0.scheduling.0.timezone", "America/New_York"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.advanced_scheduling", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.advanced_scheduling", "monitor_id"),
		),
	}
}

func createSyntheticsAPITestStepNewAssertionsOptions(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	globalVariableName := getUniqueVariableName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsAPITestConfigNewAssertionsOptions(testName, globalVariableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_query.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_query.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.type", "web"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.username", "admin"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.password", "secret"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.content", utils.ConvertToSha256("content-certificate")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.filename", "Provided in Terraform config"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.content", utils.ConvertToSha256("content-key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.filename", "key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.#", "12"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.type", "header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.property", "content-type"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.target", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.1.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.1.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.operator", "validatesJSONSchema"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.targetjsonschema.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.targetjsonschema.0.jsonschema", "{\"type\": \"object\", \"properties\":{\"slideshow\":{\"type\":\"object\"}}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.targetjsonschema.0.metaschema", "draft-07"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetjsonpath.0.jsonpath", "topKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetjsonpath.0.operator", "isNot"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetjsonpath.0.targetvalue", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.targetjsonpath.0.jsonpath", "something"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.targetjsonpath.0.operator", "moreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.targetjsonpath.0.targetvalue", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.operator", "isNot"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.operator", "matches"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.target", "20[04]"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.7.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.7.operator", "doesNotMatch"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.7.target", "20[04]"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.0.jsonpath", "$.mykey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.0.operator", "moreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.0.targetvalue", fmt.Sprintf("{{ %s }}", globalVariableName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.operator", "validatesXPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetxpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetxpath.0.xpath", "something"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetxpath.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetxpath.0.targetvalue", "12"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.targetjsonpath.0.jsonpath", "$.myKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.targetjsonpath.0.operator", "isUndefined"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.type", "javascript"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.code", "const hello = 'world';"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.follow_redirects", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_occurrences", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.escalation_message", "test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.notification_preset_name", "show_all"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
		),
	}
}

func createSyntheticsAPITestConfigNewAssertionsOptions(uniq, globalVariableName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "test_variable" {
	name        = "%s"
	description = "Description of the variable"
	tags        = ["foo:bar", "env:test"]
	value       = "variable-value"
}

resource "datadog_synthetics_test" "bar" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
	}
	request_query = {
		foo = "bar"
	}
	request_basicauth {
		username = "admin"
		password = "secret"
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}
	request_client_certificate {
		cert {
			content = "content-certificate"
		}
		key {
			content = "content-key"
			filename = "key"
		}
	}

	config_variable {
		type = "text"
		name = "TEST"
		example = "1234"
		pattern = "{{ numeric(4) }}"
	}

	config_variable {
		id = datadog_synthetics_global_variable.test_variable.id
		name = datadog_synthetics_global_variable.test_variable.name
		secure = "false"
		type = "global"
	}

	assertion {
		type = "header"
		property = "content-type"
		operator = "contains"
		target = "application/json"
	}
	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}
	assertion {
		type = "body"
		operator = "validatesJSONSchema"
		targetjsonschema {
			jsonschema = "{\"type\": \"object\", \"properties\":{\"slideshow\":{\"type\":\"object\"}}}"
		}
	}
	assertion {
		type = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			operator = "isNot"
			targetvalue = "0"
			jsonpath = "topKey"
		}
	}
	assertion {
		type = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			operator = "moreThan"
			targetvalue = "5"
			jsonpath = "something"
		}
	}
	assertion {
		type = "statusCode"
		operator = "isNot"
		target = "200"
	}
	assertion {
		type = "statusCode"
		operator = "matches"
		target = "20[04]"
	}
	assertion {
		type = "statusCode"
		operator = "doesNotMatch"
		target = "20[04]"
	}

	assertion {
		type     = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			jsonpath    = "$.mykey"
			operator    = "moreThan"
			targetvalue = "{{ ${datadog_synthetics_global_variable.test_variable.name} }}"
		}
	}
	assertion {
		type = "body"
		operator = "validatesXPath"
		targetxpath {
			operator = "contains"
			targetvalue = "12"
			xpath = "something"
        }
    }
    assertion {
		type     = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			jsonpath    = "$.myKey"
			operator    = "isUndefined"
		}
    }
	assertion {
		type = "javascript"
		code = "const hello = 'world';"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
		follow_redirects = true
		min_failure_duration = 0
		min_location_failed = 1

		monitor_options {
			renotify_interval = 120
			renotify_occurrences = 5
			escalation_message = "test escalation message"
			notification_preset_name = "show_all"
		}
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, globalVariableName, uniq)
}

func createSyntheticsAPITestStepTargetAndTargetValueCanBeNumberOrString(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	globalVariableName := getUniqueVariableName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsAPITestConfigTargetAndTargetValueCanBeNumberOrString(testName, globalVariableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.#", "14"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.1.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.1.operator", "validatesJSONSchema"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.1.targetjsonschema.0.jsonschema", "{\"type\": \"object\", \"properties\":{\"slideshow\":{\"type\":\"object\"}}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.targetjsonpath.0.operator", "isNot"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.targetjsonpath.0.targetvalue", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.2.targetjsonpath.0.jsonpath", "topKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.operator", "validatesXPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetxpath.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetxpath.0.targetvalue", "12"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.3.targetxpath.0.xpath", "something"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.targetjsonpath.0.jsonpath", "$.myKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.4.targetjsonpath.0.operator", "isUndefined"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.type", "header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.operator", "moreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.property", "content-length"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.5.target", "74000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.type", "header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.operator", "moreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.property", "content-length"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.6.target", "74001"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.7.type", "bodyHash"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.7.operator", "md5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.7.target", "ab1f88dc59fc43e4bc07ca52f7bf4d12"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.0.jsonpath", "$.discountPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.8.targetjsonpath.0.targetvalue", "18.48"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetjsonpath.0.jsonpath", "$.discountPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetjsonpath.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.9.targetjsonpath.0.targetvalue", "18.49"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.targetjsonpath.0.jsonpath", "$.discountPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.targetjsonpath.0.operator", "moreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.10.targetjsonpath.0.targetvalue", "8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.targetjsonpath.0.jsonpath", "$.discountPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.targetjsonpath.0.operator", "moreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.11.targetjsonpath.0.targetvalue", "7"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.12.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.12.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.12.targetjsonpath.0.jsonpath", "$.discountPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.12.targetjsonpath.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.12.targetjsonpath.0.targetvalue", "10.48"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.13.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.13.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.13.targetjsonpath.0.jsonpath", "$.discountPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.13.targetjsonpath.0.operator", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.13.targetjsonpath.0.targetvalue", "10.48"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.follow_redirects", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_occurrences", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.escalation_message", "test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.notification_preset_name", "show_all"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
		),
	}
}

func createSyntheticsAPITestConfigTargetAndTargetValueCanBeNumberOrString(uniq, globalVariableName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "test_variable" {
	name        = "%s"
	description = "Description of the variable"
	tags        = ["foo:bar", "env:test"]
	value       = "variable-value"
}

resource "datadog_synthetics_test" "bar" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
	}

	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}

	assertion {
		type = "body"
		operator = "validatesJSONSchema"
		targetjsonschema {
			jsonschema = "{\"type\": \"object\", \"properties\":{\"slideshow\":{\"type\":\"object\"}}}"
		}
	}

	assertion {
		type = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			operator = "isNot"
			targetvalue = "0"
			jsonpath = "topKey"
		}
	}

	assertion {
		type = "body"
		operator = "validatesXPath"
		targetxpath {
			operator = "contains"
			targetvalue = "12"
			xpath = "something"
        }
    }

    assertion {
		type     = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			jsonpath    = "$.myKey"
			operator    = "isUndefined"
		}
    }

	assertion {
		type     = "header"
		operator = "moreThan"
		property = "content-length"
		target   = 74000
	}

	assertion {
		type     = "header"
		operator = "moreThan"
		property = "content-length"
		target   = "74001"
	}

	assertion {
		type     = "bodyHash"
		operator = "md5"
		target   = "ab1f88dc59fc43e4bc07ca52f7bf4d12"
	}

	assertion {
    operator = "validatesJSONPath"
    type     = "body"
		targetjsonpath {
			jsonpath    = "$.discountPercentage"
			operator    = "lessThan"
			targetvalue = "18.48"
		}
	}

	assertion {
		operator = "validatesJSONPath"
		type     = "body"
		targetjsonpath {
			jsonpath    = "$.discountPercentage"
			operator    = "lessThan"
			targetvalue = 18.49
		}
	}

	assertion {
		operator = "validatesJSONPath"
		type     = "body"
		targetjsonpath {
			jsonpath    = "$.discountPercentage"
			operator    = "moreThan"
			targetvalue = "8"
		}
	}

	assertion {
		operator = "validatesJSONPath"
		type     = "body"
		targetjsonpath {
			jsonpath    = "$.discountPercentage"
			operator    = "moreThan"
			targetvalue = 7
		}
	}

	assertion {
		operator = "validatesJSONPath"
		type     = "body"
		targetjsonpath {
			jsonpath    = "$.discountPercentage"
			operator    = "contains"
			targetvalue = "10.48"
		}
	}

	assertion {
		operator = "validatesJSONPath"
		type     = "body"
		targetjsonpath {
			jsonpath    = "$.discountPercentage"
			operator    = "contains"
			targetvalue = 10.48
		}
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
		follow_redirects = true
		min_failure_duration = 0
		min_location_failed = 1

		monitor_options {
			renotify_interval = 120
			renotify_occurrences = 5
			escalation_message = "test escalation message"
			notification_preset_name = "show_all"
		}
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, globalVariableName, uniq)
}

func updateSyntheticsAPITestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	variableName := getUniqueVariableName(ctx, t)
	return resource.TestStep{
		Config: updateSyntheticsAPITestConfig(testName, variableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.url", "https://docs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "request_definition.0.timeout", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.operator", "isNot"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "assertion.0.target", "500"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.follow_redirects", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.min_failure_duration", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.bits_ai_auto_investigate", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.retry.0.count", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.retry.0.interval", "500"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "options_list.0.ci.0.execution_rule", "non_blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.1", "foo"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "tags.2", "env:test"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.foo", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.foo", "monitor_id"),
		),
	}
}

func updateSyntheticsAPITestConfig(uniq string, varName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "global_variable" {
	name        = "%[2]s"
	description = "a global variable"
	tags        = ["foo:bar", "baz"]
	value       = "variable-value"
}

resource "datadog_synthetics_test" "foo" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://docs.datadoghq.com"
		timeout = 60
	}

	assertion {
		type = "statusCode"
		operator = "isNot"
		target = "500"
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		tick_every = 900
		follow_redirects = false
		min_failure_duration = 10
		min_location_failed = 1
		bits_ai_auto_investigate = false

		retry {
			count = 3
			interval = 500
		}

		monitor_options {
			renotify_interval = 120
		}
		ci {
			execution_rule = "non_blocking"
		}
	}

	name = "%[1]s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "foo", "env:test"]

	status = "live"

	config_variable {
		type = "global"
		name = "GLOBAL_VAR"
		id   = datadog_synthetics_global_variable.global_variable.id
		secure = false
	}
}`, uniq, varName)
}

func updateSyntheticsAPITestStepNewAssertionsOptions(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "updated"
	globalVariableName := getUniqueVariableName(ctx, t)

	return resource.TestStep{
		Config: updateSyntheticsAPITestConfigNewAssertionsOptions(testName, globalVariableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://docs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.timeout", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.content", utils.ConvertToSha256("content-certificate-updated")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.filename", "Provided in Terraform config"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.content", utils.ConvertToSha256("content-key-updated")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.filename", "key-updated"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.jsonpath", "topKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.operator", "isNot"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.targetvalue", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.elementsoperator", "everyElementMatches"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.follow_redirects", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "foo"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.2", "env:test"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
		),
	}
}

func updateSyntheticsAPITestConfigNewAssertionsOptions(uniq, globalVariableName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "test_variable" {
	name        = "%s"
	description = "Description of the variable"
	tags        = ["foo:bar", "env:test"]
	value       = "variable-value"
}

resource "datadog_synthetics_test" "bar" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://docs.datadoghq.com"
		timeout = 60
	}

	request_client_certificate {
		cert {
			content = "content-certificate-updated"
		}
		key {
			content = "content-key-updated"
			filename = "key-updated"
		}
	}

	config_variable {
		id = datadog_synthetics_global_variable.test_variable.id
		name = datadog_synthetics_global_variable.test_variable.name
		secure = "false"
		type = "global"
	}

	assertion {
		type = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			elementsoperator = "everyElementMatches"
			operator = "isNot"
			targetvalue = "0"
			jsonpath = "topKey"
		}
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		tick_every = 900
		follow_redirects = false
		min_failure_duration = 10
		min_location_failed = 1

		monitor_options {
			renotify_interval = 120
		}
	}

	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "foo", "env:test"]

	status = "live"
}`, globalVariableName, uniq)
}

func updateSyntheticsAPITestStepTargetAndTargetValueCanBeNumberOrString(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "updated"
	globalVariableName := getUniqueVariableName(ctx, t)

	return resource.TestStep{
		Config: updateSyntheticsAPITestConfigTargetAndTargetValueCanBeNumberOrString(testName, globalVariableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.jsonpath", "topKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.operator", "isNot"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.targetvalue", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertion.0.targetjsonpath.0.elementsoperator", "everyElementMatches"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.follow_redirects", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "foo"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.2", "env:test"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
		),
	}
}

func updateSyntheticsAPITestConfigTargetAndTargetValueCanBeNumberOrString(uniq, globalVariableName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "test_variable" {
	name        = "%s"
	description = "Description of the variable"
	tags        = ["foo:bar", "env:test"]
	value       = "variable-value"
}

resource "datadog_synthetics_test" "bar" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://docs.datadoghq.com"
		timeout = 60
	}

	assertion {
		type = "body"
		operator = "validatesJSONPath"
		targetjsonpath {
			elementsoperator = "everyElementMatches"
			operator = "isNot"
			targetvalue = "0"
			jsonpath = "topKey"
		}
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		tick_every = 900
		follow_redirects = false
		min_failure_duration = 10
		min_location_failed = 1

		monitor_options {
			renotify_interval = 120
		}
	}

	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "foo", "env:test"]

	status = "live"
}`, globalVariableName, uniq)
}

func createSyntheticsSSLTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsSSLTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "subtype", "ssl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.host", "datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.servername", "datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.type", "certificate"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.operator", "isInMoreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.target", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.accept_self_signed", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.check_certificate_revocation", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.disable_aia_intermediate_fetching", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.ignore_certificate_validation", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "tags.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.ssl", "monitor_id"),
		),
	}
}

func createSyntheticsSSLTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "ssl" {
	type = "api"
	subtype = "ssl"

	request_definition {
		host = "datadoghq.com"
		port = 443
		servername = "datadoghq.com"
	}

	assertion {
		type = "certificate"
		operator = "isInMoreThan"
		target = 30
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
		accept_self_signed = true
		check_certificate_revocation = true
		disable_aia_intermediate_fetching = true
		ignore_certificate_validation = true
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = []

	status = "paused"
}`, uniq)
}

func createSyntheticsSSLMissingTagsAttributeTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsSSLMissingTagsAttributeTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "subtype", "ssl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.host", "datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.type", "certificate"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.operator", "isInMoreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.target", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.accept_self_signed", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "tags.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.ssl", "monitor_id"),
		),
	}
}

func createSyntheticsSSLMissingTagsAttributeTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "ssl" {
	type = "api"
	subtype = "ssl"

	request_definition {
		host = "datadoghq.com"
		port = 443
	}

	assertion {
		type = "certificate"
		operator = "isInMoreThan"
		target = 30
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
		accept_self_signed = true
	}

	name = "%s"
	message = "Notify @datadog.user"

	status = "paused"
}`, uniq)
}

func updateSyntheticsSSLTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsSSLTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "subtype", "ssl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.host", "datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.type", "certificate"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.operator", "isInMoreThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "assertion.0.target", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.accept_self_signed", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.check_certificate_revocation", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "options_list.0.disable_aia_intermediate_fetching", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "tags.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "tags.1", "foo"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "tags.2", "env:test"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.ssl", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.ssl", "monitor_id"),
		),
	}
}

func updateSyntheticsSSLTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "ssl" {
	type = "api"
	subtype = "ssl"

	request_definition {
		host = "datadoghq.com"
		port = 443
	}

	assertion {
		type = "certificate"
		operator = "isInMoreThan"
		target = 60
	}

	locations = [ "aws:eu-central-1" ]

	options_list {
		tick_every = 60
		accept_self_signed = false
		check_certificate_revocation = false
		disable_aia_intermediate_fetching = false
	}

	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "foo", "env:test"]

	status = "live"
}`, uniq)
}

func createSyntheticsTCPTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsTCPTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "subtype", "tcp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "request_definition.0.host", "agent-intake.logs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.0.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.1.type", "connection"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.1.target", "established"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.tcp", "monitor_id"),
		),
	}
}

func createSyntheticsTCPTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "tcp" {
	type = "api"
	subtype = "tcp"

	request_definition {
		host = "agent-intake.logs.datadoghq.com"
		port = 443
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = 2000
	}

	assertion {
		type = "connection"
		operator = "is"
		target = "established"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func updateSyntheticsTCPTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsTCPTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "subtype", "tcp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "request_definition.0.host", "agent-intake.logs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "assertion.0.target", "3000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "options_list.0.tick_every", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "tags.2", "env:test"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.tcp", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.tcp", "monitor_id"),
		),
	}
}

func updateSyntheticsTCPTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "tcp" {
	type = "api"
	subtype = "tcp"

	request_definition {
		host = "agent-intake.logs.datadoghq.com"
		port = 443
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = 3000
	  }

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 300
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz", "env:test"]

	status = "live"
}`, uniq)
}

func createSyntheticsDNSTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsDNSTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "subtype", "dns"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "request_definition.0.host", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "request_definition.0.dns_server", "8.8.8.8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "request_definition.0.dns_server_port", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.type", "recordSome"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.property", "A"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.target", "0.0.0.0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.dns", "monitor_id"),
		),
	}
}

func createSyntheticsDNSTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "dns" {
	type = "api"
	subtype = "dns"

	request_definition {
		host = "https://www.datadoghq.com"
		dns_server = "8.8.8.8"
		dns_server_port = 120
	}

	assertion {
		type = "recordSome"
		operator = "is"
		property = "A"
		target = "0.0.0.0"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func updateSyntheticsDNSTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsDNSTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "subtype", "dns"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "request_definition.0.host", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "request_definition.0.dns_server", "8.8.8.8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.type", "recordEvery"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.property", "A"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "assertion.0.target", "1.1.1.1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "options_list.0.tick_every", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "tags.2", "env:test"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.dns", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.dns", "monitor_id"),
		),
	}
}

func updateSyntheticsDNSTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "dns" {
	type = "api"
	subtype = "dns"

	request_definition {
		host = "https://www.datadoghq.com"
		dns_server = "8.8.8.8"
	}

	assertion {
		type = "recordEvery"
		operator = "is"
		property = "A"
		target = "1.1.1.1"
	  }

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 300
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz", "env:test"]

	status = "live"
}`, uniq)
}

func createSyntheticsICMPTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsICMPTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "subtype", "icmp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "request_definition.0.host", "www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "request_definition.0.number_of_packets", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "request_definition.0.should_track_hops", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.type", "latency"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.property", "avg"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.1.type", "packetLossPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.1.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.1.target", "0.06"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.icmp", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.icmp", "monitor_id"),
		),
	}
}

func createSyntheticsICMPTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "icmp" {
	type = "api"
	subtype = "icmp"

	request_definition {
		host = "www.datadoghq.com"
		number_of_packets = 2
		should_track_hops = true
	}

	assertion {
		type = "latency"
		operator = "lessThan"
		property = "avg"
		target = 200
	}

	assertion {
		type = "packetLossPercentage"
		operator = "lessThan"
		target = "0.06"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func createSyntheticsUDPTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsUDPTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "subtype", "udp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "request_definition.0.host", "www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "request_definition.0.message", "message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.0.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.1.type", "receivedMessage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "assertion.1.target", "message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.icmp", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.icmp", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.icmp", "monitor_id"),
		),
	}
}

func createSyntheticsUDPTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "icmp" {
	type = "api"
	subtype = "udp"

	request_definition {
		host = "www.datadoghq.com"
		port = 443
		message = "message"
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
	}
	assertion {
		type = "receivedMessage"
		operator = "is"
		target = "message"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func createSyntheticsWebsocketTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsWebsocketTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "subtype", "websocket"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "request_definition.0.url", "wss://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "request_definition.0.message", "message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.0.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.1.type", "receivedMessage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.1.target", "message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.websocket", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.websocket", "monitor_id"),
		),
	}
}

func createSyntheticsWebsocketTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "websocket" {
	type = "api"
	subtype = "websocket"

	request_definition {
		url = "wss://www.datadoghq.com"
		message = "message"
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
	}
	assertion {
		type = "receivedMessage"
		operator = "is"
		target = "message"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func createSyntheticsWebsocketBase64TestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsWebsocketBase64TestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "subtype", "websocket"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "request_definition.0.url", "wss://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "request_definition.0.message", "message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "request_definition.0.is_message_base64_encoded", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.0.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.1.type", "receivedMessage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "assertion.1.target", "message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.websocket", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.websocket", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.websocket", "monitor_id"),
		),
	}
}

func createSyntheticsWebsocketBase64TestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "websocket" {
	type = "api"
	subtype = "websocket"

	request_definition {
		url = "wss://www.datadoghq.com"
		message = "message"
		is_message_base64_encoded = true
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
	}
	assertion {
		type = "receivedMessage"
		operator = "is"
		target = "message"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

var compressedProtoFile = `syntax = "proto3";

option java_multiple_files = true;
option java_package = "io.grpc.examples.helloworld";
option java_outer_classname = "HelloWorldProto";
option objc_class_prefix = "HLW";

package helloworld;

// The greeting service definition.
service Greeter {
  // Sends a greeting
  rpc SayHello (HelloRequest) returns (HelloReply) {}
}

// The request message containing the user's name.
message HelloRequest {
  string name = 1;
}

// The response message containing the greetings
message HelloReply {
  string message = 1;
}
`

func createSyntheticsGRPCTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsGRPCTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "subtype", "grpc"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.host", "google.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.port", "50050"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.service", "Hello"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.plain_proto_file", compressedProtoFile),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_metadata.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_metadata.header", "value"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.#", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.0.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.1.type", "grpcHealthcheckStatus"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.1.target", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.2.type", "grpcProto"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.2.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.2.target", "proto target"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.3.type", "grpcMetadata"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.3.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.3.target", "123"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.3.property", "property"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.grpc", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.grpc", "monitor_id"),
		),
	}
}

func createSyntheticsGRPCTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "grpc" {
	type = "api"
	subtype = "grpc"

	request_definition {
		method = "GET"
		host   = "google.com"
		port   = 50050
		service = "Hello"
		plain_proto_file = <<EOT
%[2]sEOT
	}

	request_metadata = {
		header = "value"
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
	}

	assertion {
		operator = "is"
		type     = "grpcHealthcheckStatus"
		target   = 1
	}

	assertion {
		operator = "is"
		target   = "proto target"
		type     = "grpcProto"
	}

	assertion {
		operator = "is"
		target   = "123"
		property = "property"
		type     = "grpcMetadata"
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq, compressedProtoFile)
}

func updateSyntheticsGRPCTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: updateSyntheticsGRPCTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "subtype", "grpc"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.host", "google.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.port", "50050"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_definition.0.service", ""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_metadata.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "request_metadata.header", "value-updated"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.0.target", "2000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.1.type", "grpcHealthcheckStatus"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.1.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "assertion.1.target", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.grpc", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "options_list.0.tick_every", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.grpc", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.grpc", "monitor_id"),
		),
	}
}

func updateSyntheticsGRPCTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "grpc" {
	type = "api"
	subtype = "grpc"

	request_definition {
		method = "GET"
		host   = "google.com"
		port   = 50050
		service = ""
	}

	request_metadata = {
		header = "value-updated"
	}

	assertion {
		type = "responseTime"
		operator = "lessThan"
		target = "2000"
	}

	assertion {
		operator = "is"
		type     = "grpcHealthcheckStatus"
		target   = 1
	}

	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 60
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq)
}

func createSyntheticsBrowserTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsBrowserTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.certificate_domains.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.certificate_domains.0", "https://datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.type", "web"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.username", "username"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.password", "password"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.content", utils.ConvertToSha256("content-certificate")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.filename", "Provided in Terraform config"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.content", utils.ConvertToSha256("content-key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.filename", "key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.url", "https://proxy.url"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "set_cookie", "name=value"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.1", "mobile_small"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_occurrences", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.escalation_message", "test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.notification_preset_name", "show_all"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.no_screenshot", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_priority", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.is_enabled", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.application_id", "rum-app-id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.client_token_id", "12345"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.ci.0.execution_rule", "blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.ignore_server_certificate_error", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.disable_csp", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.disable_cors", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.initial_navigation_timeout", "150"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.blocked_request_patterns.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.blocked_request_patterns.0", "https://example.com/*"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.capture_network_payloads", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "first step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "assertCurrentUrl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.allow_failure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.always_execute", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.exit_if_succeed", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.no_screenshot", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.check", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.value", "content"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.name", "MY_PATTERN_VAR"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.example", "597"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.1.type", "email"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.1.name", "EMAIL_VAR"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.2.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.2.name", "MY_SECRET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.2.secure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.name", "VARIABLE_NAME"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.example", "123"),
		),
	}
}

func createSyntheticsBrowserTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
		certificate_domains = ["https://datadoghq.com"]
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}

	request_basicauth {
		username = "username"
		password = "password"
	}
	
	request_client_certificate {
		cert {
			content = "content-certificate"
		}
		key {
			content  = "content-key"
			filename = "key"
		}
    }

	request_proxy {
		url = "https://proxy.url"
		headers = {
			Accept = "application/json"
			X-Datadog-Trace-ID = "123456789"
		}
	}

	set_cookie = "name=value"

	device_ids = [ "laptop_large", "mobile_small" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
			renotify_occurrences = 3
			escalation_message = "test escalation message"
			notification_preset_name = "show_all"
		}
		monitor_name = "%[1]s-monitor"
		monitor_priority = 5

		no_screenshot = true

		rum_settings {
			is_enabled = true
			application_id = "rum-app-id"
			client_token_id = "12345"
		}

		ci {
			execution_rule = "blocking"
		}

		ignore_server_certificate_error = true
		disable_csp = true
		disable_cors = true
		initial_navigation_timeout = 150
		blocked_request_patterns   = ["https://example.com/*"]
		capture_network_payloads   = true
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	browser_step {
	    name = "first step"
	    type = "assertCurrentUrl"
	    allow_failure = true
	    always_execute = true
	    exit_if_succeed = true
	    is_critical = true
	    params {
	        check = "contains"
	        value = "content"
	    }
	    no_screenshot = true
	}

	browser_variable {
		type = "text"
		name = "MY_PATTERN_VAR"
		pattern = "{{numeric(3)}}"
		example = "597"
	}

	browser_variable {
		name = "EMAIL_VAR"
		type = "email"
	}

	browser_variable {
		type = "text"
		name = "MY_SECRET"
		pattern = "secret"
		example = "secret"
		secure = true
	}

	config_variable {
		type = "text"
		name = "VARIABLE_NAME"
		pattern = "{{numeric(3)}}"
		example = "123"
	}
}`, uniq)
}

func createSyntheticsBrowserTestWithoutStepsStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsBrowserTestConfigWithoutSteps(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "request_definition.0.timeout", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "message", ""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "tags.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_without_steps", "browser_step.#", "0"), // Empty list
		),
	}
}

func createSyntheticsBrowserTestConfigWithoutSteps(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "test_without_steps" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
	}

	device_ids = [ "laptop_large" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
		}
	}

	name = "%[1]s"
	message = ""
	tags = []

	status = "paused"
}`, uniq)
}

func updateSyntheticsBrowserTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsBrowserTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "PUT"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://docs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.body", "this is an updated body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.timeout", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.Accept", "application/xml"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.X-Datadog-Trace-ID", "987654321"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.1", "tablet"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "1800"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.count", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.interval", "500"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.no_screenshot", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.is_enabled", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.ci.0.execution_rule", "skipped"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "buz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "first step updated"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "assertCurrentUrl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.check", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.value", "content"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.name", "press key step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.type", "pressKey"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.value", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.modifiers.0", "Meta"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.modifiers.1", "Control"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.2.type", "typeText"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.2.params.0.append_to_content", "false"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.name", "MY_PATTERN_VAR"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.pattern", "{{numeric(4)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.example", "5970"),
		),
	}
}

func updateSyntheticsBrowserTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"
	request_definition {
		method = "PUT"
		url = "https://docs.datadoghq.com"
		body = "this is an updated body"
		timeout = 60
	}
	request_headers = {
		Accept = "application/xml"
		X-Datadog-Trace-ID = "987654321"
	}
	device_ids = [ "laptop_large", "tablet" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 1800
		min_failure_duration = 10
		min_location_failed = 1

		retry {
			count = 3
			interval = 500
		}

		monitor_options {
			renotify_interval = 120
		}

		no_screenshot = false

		rum_settings {
			is_enabled = false
		}

		ci {
			execution_rule = "skipped"
		}
	}
	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "buz"]
	status = "live"

	browser_step {
	    name = "first step updated"
	    type = "assertCurrentUrl"

	    params {
	        check = "contains"
	        value = "content"
	    }
	}

	browser_step {
	    name = "press key step"
	    type = "pressKey"

	    params {
	        value = "1"
	        modifiers = ["Meta", "Control"]
	    }
	}

  	browser_step {
    	name    = "Type text on input"
		type    = "typeText"

		params {
			append_to_content     = false
			element               = jsonencode(
				{"multiLocator": {
						"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][2]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"form\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"input\"][1]",
						"at": "",
						"cl": ""
						"clt": "",
						"co": "",
						"ro": ""
					}
				})
			value                 = "input"
		}
  }

	browser_variable {
		type = "text"
		name = "MY_PATTERN_VAR"
		pattern = "{{numeric(4)}}"
		example = "5970"
	}
}`, uniq)
}

func updateSyntheticsBrowserTestWithoutStepsStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: updateSyntheticsBrowserTestConfigWithoutSteps(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.certificate_domains.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.certificate_domains.0", "https://datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.type", "web"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.username", "username"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.password", "password"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.content", utils.ConvertToSha256("content-certificate")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.cert.0.filename", "Provided in Terraform config"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.content", utils.ConvertToSha256("content-key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_client_certificate.0.key.0.filename", "key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.url", "https://proxy.url"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_proxy.0.headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "set_cookie", "name=value"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.1", "mobile_small"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_occurrences", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.escalation_message", "test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.notification_preset_name", "show_all"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.no_screenshot", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_priority", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.is_enabled", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.application_id", "rum-app-id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.client_token_id", "12345"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.ci.0.execution_rule", "blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.ignore_server_certificate_error", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.disable_csp", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.disable_cors", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.initial_navigation_timeout", "150"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "0"), // Empty list
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.name", "MY_PATTERN_VAR"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.example", "597"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.1.type", "email"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.1.name", "EMAIL_VAR"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.2.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.2.name", "MY_SECRET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.2.secure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.name", "VARIABLE_NAME"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.example", "123"),
		),
	}
}

func updateSyntheticsBrowserTestConfigWithoutSteps(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
		certificate_domains = ["https://datadoghq.com"]
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}

	request_basicauth {
		username = "username"
		password = "password"
	}
	
	request_client_certificate {
		cert {
			content = "content-certificate"
		}
		key {
			content  = "content-key"
			filename = "key"
		}
    }

	request_proxy {
		url = "https://proxy.url"
		headers = {
			Accept = "application/json"
			X-Datadog-Trace-ID = "123456789"
		}
	}

	set_cookie = "name=value"

	device_ids = [ "laptop_large", "mobile_small" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
			renotify_occurrences = 3
			escalation_message = "test escalation message"
			notification_preset_name = "show_all"
		}
		monitor_name = "%[1]s-monitor"
		monitor_priority = 5

		no_screenshot = true

		rum_settings {
			is_enabled = true
			application_id = "rum-app-id"
			client_token_id = "12345"
		}

		ci {
			execution_rule = "blocking"
		}

		ignore_server_certificate_error = true
		disable_csp = true
		disable_cors = true
		initial_navigation_timeout = 150
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	browser_variable {
		type = "text"
		name = "MY_PATTERN_VAR"
		pattern = "{{numeric(3)}}"
		example = "597"
	}

	browser_variable {
		name = "EMAIL_VAR"
		type = "email"
	}

	browser_variable {
		type = "text"
		name = "MY_SECRET"
		pattern = "secret"
		example = "secret"
		secure = true
	}

	config_variable {
		type = "text"
		name = "VARIABLE_NAME"
		pattern = "{{numeric(3)}}"
		example = "123"
	}
}`, uniq)
}

func updateSyntheticsBrowserTestStepRumSettings(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated-rumsettings"
	return resource.TestStep{
		Config: updateSyntheticsBrowserTestRumSetting(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.is_enabled", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.application_id", ""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.client_token_id", "0"),
		),
	}
}

func updateSyntheticsBrowserTestRumSetting(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"
	request_definition {
		method = "PUT"
		url = "https://docs.datadoghq.com"
		body = "this is an updated body"
		timeout = 60
	}
	request_headers = {
		Accept = "application/xml"
		X-Datadog-Trace-ID = "987654321"
	}
	device_ids = [ "laptop_large", "tablet" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 1800
		min_failure_duration = 10
		min_location_failed = 1

		retry {
			count = 3
			interval = 500
		}

		monitor_options {
			renotify_interval = 120
		}

		no_screenshot = false

		rum_settings {
			is_enabled = false
			application_id = "rum-app-id-updated"
			client_token_id = "6789"
		}

		ci {
			execution_rule = "skipped"
		}
	}
	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "buz"]
	status = "live"

	browser_step {
	    name = "first step updated"
	    type = "assertCurrentUrl"

	    params {
	        check = "contains"
	        value = "content"
	    }
	}

	browser_step {
	    name = "press key step"
	    type = "pressKey"

	    params {
	        value = "1"
	    }
	}

	browser_variable {
		type = "text"
		name = "MY_PATTERN_VAR"
		pattern = "{{numeric(4)}}"
		example = "5970"
	}
}`, uniq)
}

func updateSyntheticsBrowserTestStepRumSettingsEnabled(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated-rumsettings"
	return resource.TestStep{
		Config: updateSyntheticsBrowserTestRumSettingEnabled(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.is_enabled", "true"),
			resource.TestCheckResourceAttrWith(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.application_id", func(value string) error {
					if value == "" {
						return fmt.Errorf("expected application_id to not be empty, got empty string")
					}
					return nil
				},
			),
			resource.TestCheckResourceAttrWith(
				"datadog_synthetics_test.bar", "options_list.0.rum_settings.0.client_token_id", func(value string) error {
					if value == "0" {
						return fmt.Errorf("expected client_token_id to not be 0, got 0")
					}
					return nil
				},
			),
		),
	}
}

func updateSyntheticsBrowserTestRumSettingEnabled(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"
	request_definition {
		method = "PUT"
		url = "https://docs.datadoghq.com"
		body = "this is an updated body"
		timeout = 60
	}
	request_headers = {
		Accept = "application/xml"
		X-Datadog-Trace-ID = "987654321"
	}
	device_ids = [ "laptop_large", "tablet" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 1800
		min_failure_duration = 10
		min_location_failed = 1

		retry {
			count = 3
			interval = 500
		}

		monitor_options {
			renotify_interval = 120
		}

		no_screenshot = false

		rum_settings {
			is_enabled = true
		}

		ci {
			execution_rule = "skipped"
		}
	}
	name = "%s"
	message = "Notify @pagerduty"
	tags = ["foo:bar", "buz"]
	status = "live"

	browser_step {
	    name = "first step updated"
	    type = "assertCurrentUrl"

	    params {
	        check = "contains"
	        value = "content"
	    }
	}

	browser_step {
	    name = "press key step"
	    type = "pressKey"

	    params {
	        value = "1"
	    }
	}

	browser_variable {
		type = "text"
		name = "MY_PATTERN_VAR"
		pattern = "{{numeric(4)}}"
		example = "5970"
	}
}`, uniq)
}

func createSyntheticsBrowserTestBrowserVariablesStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsBrowserTestBrowserVariablesConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.type", "web"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.username", "web-username"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_basicauth.0.password", "web-password"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "first step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "assertCurrentUrl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.check", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.value", "content"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.name", "MY_PATTERN_VAR"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_variable.0.example", "597"),
		),
	}
}

func createSyntheticsBrowserTestBrowserVariablesConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
       type = "browser"

       request_definition {
               method = "GET"
               url = "https://www.datadoghq.com"
       }

       request_basicauth {
		       username = "web-username"
		       password = "web-password"
       }

       device_ids = [ "laptop_large" ]
       locations = [ "aws:eu-central-1" ]
       options_list {
               tick_every = 900
               min_failure_duration = 0
               min_location_failed = 1

               retry {
                       count = 2
                       interval = 300
               }
       }

       name = "%s"
       message = "Notify @datadog.user"
       tags = ["foo:bar"]

       status = "paused"

       browser_step {
           name = "first step"
           type = "assertCurrentUrl"
           params {
               check = "contains"
               value = "content"
           }
       }

       browser_variable {
               type = "text"
               name = "MY_PATTERN_VAR"
               pattern = "{{numeric(3)}}"
               example = "597"
       }
}`, uniq)
}

func createSyntheticsBrowserTestStepNewBrowserStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestNewBrowserStepConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.1", "mobile_small"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "first step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "assertCurrentUrl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.check", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.value", "content"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.name", "scroll step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.type", "scroll"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.x", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.y", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.2.name", "api step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.2.type", "runApiTest"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.2.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.2.params.0.request", "{\"config\":{\"assertions\":[],\"request\":{\"method\":\"GET\",\"url\":\"https://example.com\"}},\"options\":{},\"subtype\":\"http\"}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.3.name", "subtest"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.3.type", "playSubTest"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.3.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.3.params.0.playing_tab_id", "0"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "browser_step.3.params.0.subtest_public_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.4.name", "wait step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.4.type", "wait"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.4.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.4.params.0.value", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.name", "extract variable step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.type", "extractFromJavascript"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.params.0.code", "return 123"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.params.0.variable.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.params.0.variable.0.name", "VAR_FROM_JS"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.params.0.variable.0.example", "super_secret"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.5.params.0.variable.0.secure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.6.name", "click step 1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.6.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.6.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.6.params.0.click_with_javascript", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.6.params.0.element", MML),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.7.name", "click step 2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.7.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.7.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.7.params.0.click_with_javascript", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.7.params.0.element", MML_2),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.name", "Upload a file"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.type", "uploadFiles"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.params.0.files", "[{\"content\":\"Hello world\",\"name\":\"hello.txt\",\"size\":11}]"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.params.0.element_user_locator.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.params.0.element_user_locator.0.value.0.type", "css"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.8.params.0.element_user_locator.0.value.0.value", "#simple-file-upload"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.9.name", "Test sending http requests"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.9.type", "assertRequests"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.9.params.0.requests", "{\"count\":{\"type\":\"equals\",\"value\":1},\"url\":\"https://www.example.org\"}"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
		),
	}
}

func createSyntheticsBrowserTestNewBrowserStepConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "subtest" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
	}

	device_ids = [ "laptop_large" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
		}
	}

	name = "%[1]s-subtest"
	message = ""
	tags = []

	status = "paused"
}

resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}

	device_ids = [ "laptop_large", "mobile_small" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
		}
	}

	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	browser_step {
	    name = "first step"
	    type = "assertCurrentUrl"
	    params {
	    	check = "contains"
	    	value = "content"
	    }
	}

	browser_step {
	    name = "scroll step"
	    type = "scroll"
	    params {
	    	x = 100
	    	y = 200
	    }
	}

	browser_step {
		name = "api step"
		type = "runApiTest"
		params {
			request = jsonencode({
				"config": {
					"assertions": [],
					"request": {
						"method": "GET",
						"url": "https://example.com"
					}
				},
				"options": {}
        		"subtype": "http",
      		})
		}
	}

	browser_step {
		name = "subtest"
		type = "playSubTest"
		params {
			playing_tab_id = 0
			subtest_public_id = datadog_synthetics_test.subtest.id
		}
	}

	browser_step {
		name = "wait step"
		type = "wait"
		params {
			value = "100"
		}
	}

	browser_step {
		name = "extract variable step"
		type = "extractFromJavascript"
		params {
			code = "return 123"
			variable {
				name = "VAR_FROM_JS"
				example = "super_secret"
				secure = true
			}
		}
	}

	browser_step {
		name = "click step 1"
		type = "click"
		params {
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"
				},
				"targetOuterHTML": "img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...",
				"url": "https://www.datadoghq.com/"
			})
		}
	}

	browser_step {
		name = "click step 2"
		type = "click"
		params {
			click_with_javascript = true
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]"
				},
				"targetOuterHTML": "img height=\"100\" src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png...",
				"url": "https://www.datadoghq.com/other-page"
			})
		}
	}

	browser_step {
		name = "Upload a file"
		type = "uploadFiles"
		params {
			files = jsonencode([{
				name    = "hello.txt"   // Name of the file
				size    = 11            // Size of the file
				content = "Hello world" // Content of the file
			}])
			element_user_locator {
				value {
					type  = "css"
					value = "#simple-file-upload"
				}
			}
		}
	}

	browser_step {
		name = "Test sending http requests"
		type = "assertRequests"
		params {
			requests = jsonencode({
				count = {
					type = "equals" // "equals", "greater", "greaterEquals", "lower", 
					// "lowerEquals", "notEquals", "between"
					value = 1
					// min   = 1      // only used for "between"
					// max   = 1      // only used for "between"
				}
				url = "https://www.example.org"
			})
		}
	}
}`, uniq)
}

const MML = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"},"targetOuterHTML":"img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...","url":"https://www.datadoghq.com/"}`
const MMLManualUpdate = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"},"targetOuterHTML":"img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...","url":"https://www.datadoghq.com/updated"}`
const MMLConfigUpdate = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"},"targetOuterHTML":"img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...","url":"https://www.datadoghq.com/config-updated"}`

const MML_2 = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]"},"targetOuterHTML":"img height=\"100\" src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png...","url":"https://www.datadoghq.com/other-page"}`
const MMLManualUpdate_2 = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]"},"targetOuterHTML":"img height=\"100\" src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png...","url":"https://www.datadoghq.com/other-page/updated"}`
const MMLConfigUpdate_2 = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]"},"targetOuterHTML":"img height=\"100\" src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png...","url":"https://www.datadoghq.com/other-page/config-updated"}`

func createSyntheticsBrowserTestStepMML(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestMMLConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "assertions.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.monitor_options.0.renotify_interval", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "click step 1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.element", MML),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.name", "click step 2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.element", MML_2),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
		),
	}
}

func createSyntheticsBrowserTestMMLConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
	}
	request_headers = {
		Accept = "application/json"
		X-Datadog-Trace-ID = "123456789"
	}

	device_ids = [ "laptop_large" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
		}
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	browser_step {
		name = "click step 1"
		type = "click"
		params {
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"
				},
				"targetOuterHTML": "img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...",
				"url": "https://www.datadoghq.com/"
			})
		}
	}

	browser_step {
		name = "click step 2"
		type = "click"
		params {
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]"
				},
				"targetOuterHTML": "img height=\"100\" src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png...",
				"url": "https://www.datadoghq.com/other-page"
			})
		}
	}
}`, uniq)
}

func updateBrowserTestMML(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestMMLConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			editSyntheticsTestMML(accProvider, []string{MMLManualUpdate, MMLManualUpdate_2}),
		),
	}
}

func updateSyntheticsBrowserTestMmlStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: createSyntheticsBrowserTestMMLConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "click step 1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.element", MMLManualUpdate),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.name", "click step 2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.element", MMLManualUpdate_2),
		),
	}
}

func updateSyntheticsBrowserTestForceMmlStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: createSyntheticsBrowserForceMmlTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "click step 1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.element", MMLConfigUpdate),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.name", "click step 2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.1.params.0.element", MMLConfigUpdate_2),
		),
	}
}

func createSyntheticsBrowserForceMmlTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
	}

	device_ids = [ "laptop_large" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	browser_step {
		name = "click step 1"
		type = "click"
		force_element_update = true
		params {
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"
				},
				"targetOuterHTML": "img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...",
				"url": "https://www.datadoghq.com/config-updated"
			})
		}
	}

	browser_step {
		name = "click step 2"
		type = "click"
		force_element_update = true
		params {
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png\"]"
				},
				"targetOuterHTML": "img height=\"100\" src=\"https://imgix.datadoghq.com/img/some_other_image_200x100.png...",
				"url": "https://www.datadoghq.com/other-page/config-updated"
			})
		}
	}
}`, uniq)
}

const MMLCustomUserLocator = `{"multiLocator":{"ab":"/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]","at":"/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]","cl":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","clt":"/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]","co":"","ro":"//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"},"targetOuterHTML":"img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...","url":"https://www.datadoghq.com/config-updated","userLocator":{"failTestOnCannotLocate":true,"values":[{"type":"css","value":"user-locator-test"}]}}`

func createSyntheticsBrowserTestStepUserLocator(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestUserLocatorConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "browser"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "device_ids.0", "laptop_large"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "locations.0", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.name", "click step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.type", "click"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.element", MMLCustomUserLocator),
		),
	}
}

const MMLCustomUserLocatorNoElement = `{"userLocator":{"failTestOnCannotLocate":true,"values":[{"type":"css","value":"user-locator-test"}]}}`

func createSyntheticsBrowserTestStepUserLocatorNoElement(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestUserLocatorNoElementConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "browser_step.0.params.0.element", MMLCustomUserLocatorNoElement),
		),
	}
}

func createSyntheticsBrowserTestUserLocatorConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
	}

	device_ids = [ "laptop_large" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar"]

	status = "paused"

	browser_step {
		name = "click step"
		type = "click"
		params {
			element = jsonencode({
				"multiLocator": {
					"ab": "/*[local-name()=\"html\"][1]/*[local-name()=\"body\"][1]/*[local-name()=\"nav\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"a\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"div\"][1]/*[local-name()=\"img\"][1]",
					"at": "/descendant::*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]",
					"cl": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"clt": "/descendant::*[contains(concat('''', normalize-space(@class), '' ''), \" dog \")]/*[local-name()=\"img\"][1]",
					"co": "",
					"ro": "//*[@src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png\"]"
				},
				"targetOuterHTML": "img height=\"75\" src=\"https://imgix.datadoghq.com/img/dd_logo_n_70x75.png...",
				"url": "https://www.datadoghq.com/config-updated",
			})
			element_user_locator {
				fail_test_on_cannot_locate = true
				value {
					type = "css"
					value = "user-locator-test"
				}
			}
		}
	}
}`, uniq)
}

func createSyntheticsBrowserTestUserLocatorNoElementConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
	}

	device_ids = [ "laptop_large" ]
	locations = [ "aws:eu-central-1" ]
	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar"]

	status = "paused"

	browser_step {
		name = "click step"
		type = "click"
		params {
			element_user_locator {
				fail_test_on_cannot_locate = true
				value {
					type = "css"
					value = "user-locator-test"
				}
			}
		}
	}
}`, uniq)
}

func createSyntheticsMultistepAPITest(ctx context.Context, provider *schema.Provider, fwprovider *fwprovider.FrameworkProvider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	variableName := getUniqueVariableName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsMultistepAPITestConfig(testName, variableName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsGlobalVariableResourceExists(fwprovider),
			testSyntheticsTestExists(provider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "subtype", "multi"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "locations.#", "1"),
			resource.TestCheckTypeSetElemAttr(
				"datadog_synthetics_test.multi", "locations.*", "aws:eu-central-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "options_list.0.min_location_failed", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "tags.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "tags.0", "multistep"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "status", "paused"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.#", "7"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.0.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.name", "First api step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.exit_if_succeed", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.method", "POST"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.body", "this is a body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.allow_insecure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.follow_redirects", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.no_saving_response_body", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_definition.0.http_version", "http2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_query.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_query.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.0.type", "sigv4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.0.access_key", "sigv4-access-key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.0.secret_key", "sigv4-secret-key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.0.region", "sigv4-region"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.0.service_name", "sigv4-service-name"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_basicauth.0.session_token", "sigv4-session-token"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_client_certificate.0.cert.0.filename", "Provided in Terraform config"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_client_certificate.0.cert.0.content", utils.ConvertToSha256("content-certificate")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_client_certificate.0.key.0.filename", "key"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_client_certificate.0.key.0.content", utils.ConvertToSha256("content-key")),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_proxy.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_proxy.0.url", "https://proxy.url"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_proxy.0.headers.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_proxy.0.headers.Accept", "application/json"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.request_proxy.0.headers.X-Datadog-Trace-ID", "123456789"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.0.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.0.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.1.type", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.1.operator", "validatesJSONSchema"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.1.targetjsonschema.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.1.targetjsonschema.0.jsonschema", "{\"type\": \"object\", \"properties\":{\"slideshow\":{\"type\":\"object\"}}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.assertion.1.targetjsonschema.0.metaschema", "draft-07"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.0.name", "VAR_EXTRACT_BODY"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.0.type", "http_body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.0.field", ""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.0.parser.0.type", "json_path"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.0.parser.0.value", "$.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.0.secure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.1.name", "VAR_EXTRACT_HEADER"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.1.type", "http_header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.1.field", "content-length"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.1.parser.0.type", "regex"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.1.parser.0.value", ".*"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_value.1.secure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.allow_failure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.is_critical", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.retry.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.retry.0.count", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.retry.0.interval", "1000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.0.extracted_values_from_script", "dd.variable.set('BODY', dd.response.body);"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.1.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.name", "Second api step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.type", "oauth-client"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.audience", "audience"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.client_id", "client-id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.client_secret", "client-secret"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.scope", "scope"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.token_api_authentication", "header"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.1.request_basicauth.0.access_token_url", "https://token.datadoghq.com"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.2.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.name", "Third api step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.type", "oauth-rop"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.audience", "audience"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.client_id", "client-id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.client_secret", "client-secret"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.resource", "resource"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.scope", "scope"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.token_api_authentication", "body"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.access_token_url", "https://token.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.username", "username"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.2.request_basicauth.0.password", "password"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.3.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.3.name", "Fourth api step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.3.request_basicauth.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.3.request_basicauth.0.type", "digest"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.3.request_basicauth.0.username", "username"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.3.request_basicauth.0.password", "password"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.4.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.name", "gRPC health check step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.subtype", "grpc"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.request_definition.0.host", "https://docs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.request_definition.0.call_type", "healthcheck"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.request_definition.0.service", "greeter.Greeter"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.request_metadata.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.request_metadata.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.assertion.0.type", "grpcHealthcheckStatus"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.4.assertion.0.target", "1"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.5.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.name", "gRPC behavior check step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.subtype", "grpc"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.host", "https://docs.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.call_type", "unary"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.service", "greeter.Greeter"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.method", "SayHello"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.message", "{\"name\": \"John\"}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_definition.0.plain_proto_file", "some proto file"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_metadata.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.request_metadata.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.0.type", "grpcProto"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.0.operator", "validatesJSONPath"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.0.targetjsonpath.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.0.targetjsonpath.0.jsonpath", "$.message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.0.targetjsonpath.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.assertion.0.targetjsonpath.0.targetvalue", "Hello, John!"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.0.name", "VAR_EXTRACT_MESSAGE"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.0.type", "grpc_message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.0.parser.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.0.parser.0.type", "json_path"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.0.parser.0.value", "$.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.1.name", "VAR_EXTRACT_MESSAGE_2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.1.type", "grpc_message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.1.parser.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.5.extracted_value.1.parser.0.type", "raw"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.multi", "api_step.6.id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.6.name", "Wait step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.6.subtype", "wait"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "api_step.6.value", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "config_variable.0.type", "global"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.multi", "config_variable.0.name", "VARIABLE_NAME"),
		),
	}
}

func createSyntheticsMultistepAPITestConfig(testName string, variableName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_global_variable" "global_variable" {
  name        = "%[2]s"
  description = "a global variable"
  tags        = ["foo:bar", "baz"]
  value       = "variable-value"
}

resource "datadog_synthetics_test" "multi" {
  type      = "api"
  subtype   = "multi"
  locations = ["aws:eu-central-1"]
  options_list {
    tick_every           = 900
    min_failure_duration = 0
    min_location_failed  = 1
}
  name    = "%[1]s"
  message = "Notify @datadog.user"
  tags    = ["multistep"]
  status  = "paused"

  config_variable {
    id   = datadog_synthetics_global_variable.global_variable.id
    type = "global"
    name = "VARIABLE_NAME"
  }

  api_step {
    name = "First api step"
	exit_if_succeed = true
    request_definition {
      method           = "POST"
      url              = "https://www.datadoghq.com"
      body             = "this is a body"
      timeout          = 30
      allow_insecure   = true
      follow_redirects = true
      no_saving_response_body = true
      http_version = "http2"
    }
    request_headers = {
      Accept             = "application/json"
      X-Datadog-Trace-ID = "123456789"
    }
    request_query = {
      foo = "bar"
    }
    request_basicauth {
		type = "sigv4"
		access_key = "sigv4-access-key"
		secret_key = "sigv4-secret-key"
		region = "sigv4-region"
		service_name = "sigv4-service-name"
		session_token = "sigv4-session-token"
    }
    request_client_certificate {
      cert {
        content = "content-certificate"
      }
      key {
        content  = "content-key"
        filename = "key"
      }
    }
    request_proxy {
		url = "https://proxy.url"
		headers = {
			Accept = "application/json"
			X-Datadog-Trace-ID = "123456789"
		}
	}
    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }
	assertion {
		type = "body"
		operator = "validatesJSONSchema"
		targetjsonschema {
			jsonschema = "{\"type\": \"object\", \"properties\":{\"slideshow\":{\"type\":\"object\"}}}"
			metaschema = "draft-07"
		}
	}
    extracted_value {
      name  = "VAR_EXTRACT_BODY"
      type  = "http_body"
      parser {
        type  = "json_path"
        value = "$.id"
      }
    }
    extracted_value {
      name  = "VAR_EXTRACT_HEADER"
      field = "content-length"
      type  = "http_header"
      parser {
        type  = "regex"
        value = ".*"
      }
      secure = true
    }
    allow_failure = true
    is_critical   = false
    retry {
      count    = 5
      interval = 1000
    }
	extracted_values_from_script = "dd.variable.set('BODY', dd.response.body);"
  }

  api_step {
    name = "Second api step"
    request_definition {
      method           = "GET"
      url              = "https://docs.datadoghq.com"
      timeout          = 30
      allow_insecure   = true
      follow_redirects = true
    }
    request_basicauth {
		type = "oauth-client"
		audience = "audience"
		client_id = "client-id"
		client_secret = "client-secret"
		scope = "scope"
		token_api_authentication = "header"
		access_token_url = "https://token.datadoghq.com"
	}
    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }
  }

  api_step {
    name = "Third api step"
    request_definition {
      method           = "GET"
      url              = "https://docs.datadoghq.com"
      timeout          = 30
      allow_insecure   = true
      follow_redirects = true
    }
    request_basicauth {
		type = "oauth-rop"
		audience = "audience"
		client_id = "client-id"
		client_secret = "client-secret"
		resource = "resource"
		scope = "scope"
		token_api_authentication = "body"
		access_token_url = "https://token.datadoghq.com"
		username = "username"
		password = "password"
	}
    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }
  }

  api_step {
    name = "Fourth api step"
    request_definition {
      method           = "GET"
      url              = "https://docs.datadoghq.com"
      timeout          = 30
      allow_insecure   = true
      follow_redirects = true
    }
    request_basicauth {
		type = "digest"
		username = "username"
		password = "password"
	}
    assertion {
      type     = "statusCode"
      operator = "is"
      target   = "200"
    }
  }

  api_step {
    name    = "gRPC health check step"
    subtype = "grpc"
    request_definition {
      host             = "https://docs.datadoghq.com"
      port             = 443
      call_type        = "healthcheck"
      service          = "greeter.Greeter"
    }
    request_metadata = {
      foo = "bar"
    }
    assertion {
      type     = "grpcHealthcheckStatus"
      operator = "is"
      target = 1
    }
  }

  api_step {
    name    = "gRPC behavior check step"
    subtype = "grpc"
    request_definition {
      host             = "https://docs.datadoghq.com"
      port             = 443
      call_type        = "unary"
      service          = "greeter.Greeter"
      method           = "SayHello"
      message          = "{\"name\": \"John\"}"
      plain_proto_file = "some proto file"
    }
    request_metadata = {
      foo = "bar"
    }
    assertion {
      type     = "grpcProto"
      operator = "validatesJSONPath"
      targetjsonpath {
        jsonpath    = "$.message"
        operator    = "is"
        targetvalue = "Hello, John!"
      }
    }
    extracted_value {
      name  = "VAR_EXTRACT_MESSAGE"
      type  = "grpc_message"
      parser {
        type  = "json_path"
        value = "$.id"
      }
    }
	extracted_value {
      name  = "VAR_EXTRACT_MESSAGE_2"
      type  = "grpc_message"
      parser {
        type  = "raw"
      }
    }
  }
  api_step {
    name = "Wait step"
    subtype = "wait"
    value = 5
  }
}
`, testName, variableName)
}

func createSyntheticsMultistepAPITestFileUpload(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string, files []datadogV1.SyntheticsTestRequestBodyFile, previousBucketKey *string, bucketKeyShouldUpdate bool) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsMultistepAPITestConfigFileUpload(testName, files),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "subtype", "multi"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_headers.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_headers.Content-Type", "multipart/form-data; boundary=\"DatadogSyntheticsFiles\""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.form.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.method", "POST"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.url", "https://www.datadoghq.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.timeout", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.body_type", "multipart/form-data"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.form.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_definition.0.form.foo", "bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.name", *files[0].Name),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.original_file_name", *files[0].OriginalFileName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.size", fmt.Sprintf("%d", *files[0].Size)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.type", *files[0].Type),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.content", *files[0].Content),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.encoding", "base64"),
			resource.TestMatchResourceAttr(
				"datadog_synthetics_test.file_upload", "api_step.0.request_file.0.bucket_key", bucketKeyRegex),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.file_upload", "monitor_id"),
			func(s *terraform.State) error {
				for _, r := range s.RootModule().Resources {
					if r.Type == "datadog_synthetics_test" {
						// We aren't sure yet how to let the provider check if the content was updated to upload it again.
						// Hence, the provider is uploading the file every time the resource is modified.
						// Checking if the bucket key is different from the previous one allows to make sure the file is uploaded every time.
						if previousBucketKey != nil && r.Primary.Attributes["api_step.0.request_file.0.bucket_key"] == *previousBucketKey && bucketKeyShouldUpdate {
							return fmt.Errorf("Terraform plan is not uploading and updating the bucket key: %s", *previousBucketKey)
						}
						*previousBucketKey = r.Primary.Attributes["api_step.0.request_file.0.bucket_key"]
					}
				}
				return nil
			},
		),
	}
}

func createSyntheticsMultistepAPITestConfigFileUpload(testName string, requestFiles []datadogV1.SyntheticsTestRequestBodyFile) string {
	fileBlocks := ""
	for _, file := range requestFiles {
		fileBlocks += createSyntheticsAPIRequestFileBlock(file) + "\n\n"
	}

	return fmt.Sprintf(`
resource "datadog_synthetics_test" "file_upload" {
	type       = "api"
	subtype    = "multi"
	locations  = ["aws:eu-central-1"]
	name       = "%[1]s"
	message    = "Notify @datadog.user"
	status     = "paused"

	options_list {
		tick_every = 60
	}

	api_step {
		name = "Upload file"

		request_headers = {
			"Content-Type" = "multipart/form-data; boundary=\"DatadogSyntheticsFiles\""
		}

		request_definition {
			method = "POST"
			url = "https://www.datadoghq.com"
			body_type = "multipart/form-data"
			timeout = 30
			no_saving_response_body = true
			form = {
				"foo" = "bar"
			}
		}

		%[2]s

		assertion {
			type     = "statusCode"
			operator = "is"
			target   = "200"
		}
	}
}
`, testName, fileBlocks)
}

func createSyntheticsMultistepAPITestAllStepSubtypes(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsMultistepAPITestConfigAllStepSubtypes(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "subtype", "multi"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "status", "paused"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "locations.0", "aws:us-east-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "tags.0", "env:sandbox"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "options_list.0.min_location_failed", "1"),
			// HTTP step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.name", "Request on github.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.subtype", "http"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.assertion.0.type", "statusCode"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.assertion.0.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.url", "https://github.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.method", "GET"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.allow_insecure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.follow_redirects", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.http_version", "any"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.no_saving_response_body", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.number_of_packets", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.persist_cookies", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.should_track_hops", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.request_definition.0.timeout", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.retry.0.interval", "300"),
			// Wait step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.name", "Wait 10 seconds"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.subtype", "wait"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.value", "10"),
			// gRPC step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.name", "Test on grpcb.in"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.subtype", "grpc"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.request_definition.0.host", "grpcb.in"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.request_definition.0.port", "9000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.request_definition.0.service", "addsvc.Add"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.request_definition.0.method", "Concat"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.request_definition.0.message", "{\n    \"a\": \"Lorem Ipsum\",\n    \"b\": \"Lorem Ipsum\"\n}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.request_definition.0.call_type", "unary"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.retry.0.interval", "300"),
			// SSL step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.name", "Test on google.fr"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.subtype", "ssl"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.assertion.0.type", "tlsVersion"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.assertion.0.operator", "moreThanOrEqual"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.assertion.0.target", "1.3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.request_definition.0.host", "example.org"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.request_definition.0.check_certificate_revocation", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.request_definition.0.disable_aia_intermediate_fetching", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.retry.0.interval", "300"),
			// DNS step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.name", "Test on troisdizaines.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.subtype", "dns"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.assertion.0.type", "recordSome"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.assertion.0.operator", "is"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.assertion.0.property", "A"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.assertion.0.target", "213.186.33.19"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.request_definition.0.host", "troisdizaines.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.request_definition.0.dns_server", "8.8.8.8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.request_definition.0.dns_server_port", "53"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.retry.0.interval", "300"),
			// WebSocket step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.name", "Test on ws://34.95.79.70/web-socket"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.subtype", "websocket"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.assertion.0.target", "1000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.request_definition.0.url", "ws://34.95.79.70/web-socket"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.request_definition.0.message", "My message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.request_definition.0.is_message_base64_encoded", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.retry.0.interval", "300"),
			// TCP step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.name", "Test on 34.95.79.70"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.subtype", "tcp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.assertion.0.target", "1000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.request_definition.0.host", "34.95.79.70"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.request_definition.0.port", "80"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.request_definition.0.should_track_hops", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.request_definition.0.timeout", "32"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.retry.0.interval", "300"),
			// UDP step
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.name", "Test on udp.shopist.io"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.subtype", "udp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.assertion.0.type", "responseTime"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.assertion.0.target", "1000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.request_definition.0.host", "8.8.8.8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.request_definition.0.port", "53"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.request_definition.0.message", "A image.google.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.8.name", "Subtest step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.8.subtype", "playSubTest"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.8.subtest_public_id"),
		),
	}
}

func createSyntheticsMultistepAPITestConfigAllStepSubtypes(testName string) string {
	return fmt.Sprintf(`
		resource "datadog_synthetics_test" "single_api" {
			type = "api"
			subtype = "http"

			request_definition {
				method = "GET"
				url = "https://www.datadoghq.com"
			}

			assertion {
				type = "statusCode"
				operator = "is"
				target = "200"
			}
			locations = ["aws:us-east-1"]

			options_list {
				tick_every = 60
			}

			name = "%[1]s"
			message = "Notify @datadog.user"
			tags = ["foo:bar", "baz"]

			status = "paused"
		}

		resource "datadog_synthetics_test" "test_all_api_subtypes" {
			name      = "%[1]s"
			type      = "api"
			subtype   = "multi"
			status    = "paused"
			locations = ["aws:us-east-1"]
			tags      = ["env:sandbox"]

			options_list {
				tick_every = 900
				min_failure_duration = 0
				min_location_failed = 1
			}

			api_step {
				is_critical = true
				name        = "Request on github.com"
				subtype     = "http"
				value       = 0
				
				assertion {
					operator = "is"
					target   = "200"
					type     = "statusCode"
				}
				
				request_definition {
					allow_insecure          = false
					follow_redirects        = false
					http_version            = "any"
					method                  = "GET"
					no_saving_response_body = false
					number_of_packets       = 0
					persist_cookies         = false
					should_track_hops       = false
					timeout                 = 0
					url                     = "https://github.com"
				}

				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				name    = "Wait 10 seconds"
				subtype = "wait"
				value   = 10
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on grpcb.in"
				request_definition {
					host      = "grpcb.in"
					port      = 9000
					service   = "addsvc.Add"
					method    = "Concat"
					message   = "{\n    \"a\": \"Lorem Ipsum\",\n    \"b\": \"Lorem Ipsum\"\n}"
					call_type = "unary"
				}
				retry {
					count    = 0
					interval = 300
				}
				subtype = "grpc"
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on google.fr"
				subtype       = "ssl"

				assertion {
					operator = "moreThanOrEqual"
					type     = "tlsVersion"
					target   = 1.3
				}

				request_definition {
					host                         = "example.org"
					port                         = "443"
					check_certificate_revocation = true
					disable_aia_intermediate_fetching = true
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				subtype = "dns"
				is_critical = true
				name        = "Test on troisdizaines.com"
				
				assertion {
					type     = "recordSome"
					operator = "is"
					property = "A"
					target   = "213.186.33.19"
				}
				request_definition {
					host       = "troisdizaines.com"
					dns_server = "8.8.8.8"
					dns_server_port = "53"
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on ws://34.95.79.70/web-socket"
				subtype       = "websocket"

				assertion {
					operator = "lessThan"
					type     = "responseTime"
					target   = 1000
				}
				request_definition {
					url                       = "ws://34.95.79.70/web-socket"
					message                   = "My message"
					is_message_base64_encoded = true
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on 34.95.79.70"
				subtype       = "tcp"

				assertion {
					operator = "lessThan"
					type     = "responseTime"
					target   = 1000
				}
				request_definition {
					host              = "34.95.79.70"
					port              = 80
					should_track_hops = true
					timeout           = 32
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on udp.shopist.io"
				subtype       = "udp"

				assertion {
					operator = "lessThan"
					type     = "responseTime"
					target   = 1000
				}
				request_definition {
					host    = "8.8.8.8"
					port    = 53
					message = "A image.google.com"
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				name              = "Subtest step"
				subtype           = "playSubTest"
				subtest_public_id = datadog_synthetics_test.single_api.id
			}
		}
	`, testName)
}

func updateSyntheticsMultistepAPITestAllStepSubtypes(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: updateSyntheticsMultistepAPITestConfigAllStepSubtypes(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			// Verify test metadata
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "type", "api"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "subtype", "multi"),
			// HTTP step - updated name
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.name", "Updated Request on github.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.subtype", "http"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.0.id"),
			// Wait step - updated name and value
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.name", "Wait 20 seconds"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.subtype", "wait"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.value", "20"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.1.id"),
			// gRPC step - same
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.subtype", "grpc"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.2.id"),
			// SSL step - same
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.subtype", "ssl"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.3.id"),
			// DNS step - same
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.subtype", "dns"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.4.id"),
			// WebSocket step - same
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.subtype", "websocket"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.5.id"),
			// TCP step - same
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.subtype", "tcp"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.6.id"),
			// UDP step - same
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.subtype", "udp"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.7.id"),
			// Subtest step - updated name
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.8.name", "Updated Subtest step"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.8.subtype", "playSubTest"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.test_all_api_subtypes", "api_step.8.id"),
		),
	}
}

func updateSyntheticsMultistepAPITestConfigAllStepSubtypes(testName string) string {
	return fmt.Sprintf(`
		resource "datadog_synthetics_test" "single_api" {
			type = "api"
			subtype = "http"

			request_definition {
				method = "GET"
				url = "https://www.datadoghq.com"
			}

			assertion {
				type = "statusCode"
				operator = "is"
				target = "200"
			}
			locations = ["aws:us-east-1"]

			options_list {
				tick_every = 60
			}

			name = "%[1]s"
			message = "Notify @datadog.user"
			tags = ["foo:bar", "baz"]

			status = "paused"
		}

		resource "datadog_synthetics_test" "test_all_api_subtypes" {
			name      = "%[1]s"
			type      = "api"
			subtype   = "multi"
			status    = "paused"
			locations = ["aws:us-east-1"]
			tags      = ["env:sandbox"]

			options_list {
				tick_every = 900
				min_failure_duration = 0
				min_location_failed = 1
			}

			api_step {
				is_critical = true
				name        = "Updated Request on github.com"
				subtype     = "http"
				value       = 0

				assertion {
					operator = "is"
					target   = "200"
					type     = "statusCode"
				}

				request_definition {
					allow_insecure          = false
					follow_redirects        = false
					http_version            = "any"
					method                  = "GET"
					no_saving_response_body = false
					number_of_packets       = 0
					persist_cookies         = false
					should_track_hops       = false
					timeout                 = 0
					url                     = "https://github.com"
				}

				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				name    = "Wait 20 seconds"
				subtype = "wait"
				value   = 20
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on grpcb.in"
				request_definition {
					host      = "grpcb.in"
					port      = 9000
					service   = "addsvc.Add"
					method    = "Concat"
					message   = "{\n    \"a\": \"Lorem Ipsum\",\n    \"b\": \"Lorem Ipsum\"\n}"
					call_type = "unary"
				}
				retry {
					count    = 0
					interval = 300
				}
				subtype = "grpc"
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on google.fr"
				subtype       = "ssl"

				assertion {
					operator = "moreThanOrEqual"
					type     = "tlsVersion"
					target   = 1.3
				}

				request_definition {
					host                         = "example.org"
					port                         = "443"
					check_certificate_revocation = true
					disable_aia_intermediate_fetching = true
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				subtype = "dns"
				is_critical = true
				name        = "Test on troisdizaines.com"

				assertion {
					type     = "recordSome"
					operator = "is"
					property = "A"
					target   = "213.186.33.19"
				}
				request_definition {
					host       = "troisdizaines.com"
					dns_server = "8.8.8.8"
					dns_server_port = "53"
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on ws://34.95.79.70/web-socket"
				subtype       = "websocket"

				assertion {
					operator = "lessThan"
					type     = "responseTime"
					target   = 1000
				}
				request_definition {
					url                       = "ws://34.95.79.70/web-socket"
					message                   = "My message"
					is_message_base64_encoded = true
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on 34.95.79.70"
				subtype       = "tcp"

				assertion {
					operator = "lessThan"
					type     = "responseTime"
					target   = 1000
				}
				request_definition {
					host              = "34.95.79.70"
					port              = 80
					should_track_hops = true
					timeout           = 32
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				allow_failure = false
				is_critical   = true
				name          = "Test on udp.shopist.io"
				subtype       = "udp"

				assertion {
					operator = "lessThan"
					type     = "responseTime"
					target   = 1000
				}
				request_definition {
					host    = "8.8.8.8"
					port    = 53
					message = "A image.google.com"
				}
				retry {
					count    = 0
					interval = 300
				}
			}

			api_step {
				name              = "Updated Subtest step"
				subtype           = "playSubTest"
				subtest_public_id = datadog_synthetics_test.single_api.id
			}
		}
	`, testName)
}

func createSyntheticsMobileTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsMobileTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "mobile"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.example", "123"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.name", "VARIABLE_NAME"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.pattern", "{{numeric(3)}}"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.secure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.test_process_argument", "test1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.test_process_argument_too", "test2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.%", "17"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.tick_every", "43200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.day", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.from", "07:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.to", "16:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.day", "7"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.from", "07:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.to", "16:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timezone", "UTC"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.%", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.renotify_interval", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.escalation_message", "test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.renotify_occurrences", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.notification_preset_name", "show_all"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_priority", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.ci.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.ci.0.execution_rule", "blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.default_step_timeout", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.0", "synthetics:mobile:device:apple_iphone_14_plus_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.1", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.no_screenshot", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.allow_application_crash", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.disable_auto_accept_alert", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.application_id", "ab0e0aed-536d-411a-9a99-5428c27d8f8e"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_id", "6115922a-5f5d-455e-bc7e-7955a57f3815"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_type", "version"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.%", "9"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.name", "Tap on StaticText \"Tap\""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.%", "8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.context", "NATIVE_APP"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.view_name", "StaticText"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.context_type", "native"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.text_content", "Tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.fail_test_on_cannot_locate", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.0.type", "id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.0.value", "some_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.element_description", "<XCUIElementTypeStaticText value=\"Tap\" name=\"Tap\" label=\"Tap\">"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.timeout", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.type", "tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.no_screenshot", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.has_new_step_element", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.%", "9"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.name", "Test View \"Tap\" content"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.check", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.value", "Tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.%", "8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.context", "NATIVE_APP"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.view_name", "View"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.context_type", "native"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.text_content", "Tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.relative_position.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.relative_position.0.x", "0.27660448306074764"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.relative_position.0.y", "0.6841517857142857"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.fail_test_on_cannot_locate", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.0.type", "id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.0.value", "some_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.element_description", "<XCUIElementTypeOther name=\"Tap\" label=\"Tap\">"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.timeout", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.type", "assertElementContent"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.allow_failure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.is_critical", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.no_screenshot", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.has_new_step_element", "false"),
		),
	}
}

func createSyntheticsMobileTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "mobile"
	config_variable {
		example = "123"
		name = "VARIABLE_NAME"
		pattern = "{{numeric(3)}}"
		type = "text"
		secure = false
	}
	config_initial_application_arguments = {
		test_process_argument = "test1"
		test_process_argument_too = "test2"
	}
	locations = []
	mobile_options_list {
		min_failure_duration = 0
		retry {
			count = 0
			interval = 300
		}
		tick_every = 43200
		scheduling {
			timeframes {
				day = 5
				from = "07:00"
				to = "16:00"
			}
			timeframes {
				day = 7
				from = "07:00"
				to = "16:00"
			}
			timezone = "UTC"
		}
		monitor_name = "%[1]s-monitor"
		monitor_options {
			renotify_interval = 10
			escalation_message = "test escalation message"
			renotify_occurrences = 3
			notification_preset_name = "show_all"
		}
		monitor_priority = 5
		ci {
			execution_rule = "blocking"
		}
		default_step_timeout = 10
		device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"]
		no_screenshot = true
		allow_application_crash = false
		disable_auto_accept_alert = true
		mobile_application {
			application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
			reference_id = "6115922a-5f5d-455e-bc7e-7955a57f3815"
			reference_type = "version"
		}
	}
	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]
	status = "paused"
	mobile_step {
		name = "Tap on StaticText \"Tap\""
		params {
			element {
				context       = "NATIVE_APP"
				view_name     = "StaticText"
				context_type  = "native"
				text_content  = "Tap"
				multi_locator = {}
				user_locator {
					fail_test_on_cannot_locate = false
					values {
						type  = "id"
						value = "some_id"
					}
				}
				element_description = "<XCUIElementTypeStaticText value=\"Tap\" name=\"Tap\" label=\"Tap\">"
			}
		}
		timeout              = 100
		type                 = "tap"
		allow_failure        = false
		is_critical          = true
		no_screenshot        = false
		has_new_step_element = false
	}

	mobile_step {
		name = "Test View \"Tap\" content"
		params {
			check = "contains"
			value = "Tap"
			element {
				context       = "NATIVE_APP"
				view_name     = "View"
				context_type  = "native"
				text_content  = "Tap"
				multi_locator = {}
				relative_position {
					x = 0.27660448306074764
					y = 0.6841517857142857
				}
				user_locator {
				fail_test_on_cannot_locate = false
					values {
						type  = "id"
						value = "some_id"
					}
				}
				element_description = "<XCUIElementTypeOther name=\"Tap\" label=\"Tap\">"
			}
		}
		timeout              = 100
		type                 = "assertElementContent"
		allow_failure        = false
		is_critical          = true
		no_screenshot        = false
		has_new_step_element = false
	}
}`, uniq)
}

func createSyntheticsMobileTestWithoutStepsStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsMobileTestConfigWithoutSteps(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "mobile"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.%", "17"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.tick_every", "43200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.default_step_timeout", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.0", "synthetics:mobile:device:apple_iphone_14_plus_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.1", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.application_id", "ab0e0aed-536d-411a-9a99-5428c27d8f8e"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_id", "6115922a-5f5d-455e-bc7e-7955a57f3815"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_type", "version"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", ""),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.#", "0"), // Empty list
		),
	}
}

func createSyntheticsMobileTestConfigWithoutSteps(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "mobile"
	locations = []
	mobile_options_list {
		min_failure_duration = 0
		retry {
			count = 0
			interval = 300
		}
		tick_every = 43200
		monitor_name = "%[1]s-monitor"
		default_step_timeout = 10
		device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"]
		mobile_application {
			application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
			reference_id = "6115922a-5f5d-455e-bc7e-7955a57f3815"
			reference_type = "version"
		}
	}
	name = "%[1]s"
	message = ""
	tags = []
	status = "paused"
}`, uniq)
}

func updateSyntheticsMobileTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsMobileTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "mobile"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.name", "NEW_VARIABLE_NAME"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.secure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.%", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.test_process_argument", "test2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.%", "17"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.min_failure_duration", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.count", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.interval", "400"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.tick_every", "45000"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.day", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.from", "08:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.to", "18:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.day", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.from", "08:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.to", "18:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timezone", "Africa/Algiers"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_name", fmt.Sprintf(`%s-monitor-updated`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.%", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.renotify_interval", "20"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.escalation_message", "updated test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.renotify_occurrences", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.notification_preset_name", "hide_query"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_priority", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.ci.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.ci.0.execution_rule", "skipped"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.default_step_timeout", "20"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.0", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.no_screenshot", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.allow_application_crash", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.disable_auto_accept_alert", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.application_id", "ab0e0aed-536d-411a-9a99-5428c27d8f8e"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_id", "6115922a-5f5d-455e-bc7e-7955a57f3815"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_type", "version"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", fmt.Sprintf(`%s-updated`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "bar:foo"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "buz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "live"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.%", "9"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.name", "Tap on StaticText \"Tap\"-Updated"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.%", "8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.context", "NATIVE_APP"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.view_name", "StaticText"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.context_type", "native"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.text_content", "Tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.relative_position.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.relative_position.0.x", "0.5114721433080808"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.relative_position.0.y", "0.35631334459459457"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.fail_test_on_cannot_locate", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.0.type", "id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.user_locator.0.values.0.value", "some_other_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.params.0.element.0.element_description", "<XCUIElementTypeStaticText value=\"Tap\" name=\"Tap\" label=\"Tap\">"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.timeout", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.type", "tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.allow_failure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.is_critical", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.0.no_screenshot", "true"),
			// resource.TestCheckResourceAttr(
			// 	"datadog_synthetics_test.bar", "mobile_step.0.has_new_step_element", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.%", "9"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.name", "Test View \"Tap\" content-Updated"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.check", "contains"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.value", "Tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.%", "8"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.context", "NATIVE_APP"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.view_name", "View"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.context_type", "native"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.text_content", "Tap"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.relative_position.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.relative_position.0.x", "0.8940281723484849"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.relative_position.0.y", "0.46516047297297297"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.fail_test_on_cannot_locate", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.0.type", "id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.user_locator.0.values.0.value", "some_other_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.params.0.element.0.element_description", "<XCUIElementTypeOther name=\"Tap\" label=\"Tap\">"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.timeout", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.type", "assertElementContent"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.allow_failure", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.is_critical", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.1.no_screenshot", "true"),
		),
	}
}

func updateSyntheticsMobileTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "mobile"
	config_variable {
		name = "NEW_VARIABLE_NAME"
		type = "text"
		secure = true
	}
	config_initial_application_arguments = {
		test_process_argument = "test2"
	}
	locations = []
	mobile_options_list {
		min_failure_duration = 1
		retry {
			count = 2
			interval = 400
		}
		tick_every = 45000
		scheduling {
			timeframes {
				day = 3
				from = "08:00"
				to = "18:00"
			}
			timeframes {
				day = 4
				from = "08:00"
				to = "18:00"
			}
			timezone = "Africa/Algiers"
		}
		monitor_name = "%[1]s-monitor-updated"
		monitor_options {
			renotify_interval = 20
			escalation_message = "updated test escalation message"
			renotify_occurrences = 4
			notification_preset_name = "hide_query"
		}
		monitor_priority = 4
		ci {
			execution_rule = "skipped"
		}
		default_step_timeout = 20
		device_ids = ["synthetics:mobile:device:apple_iphone_14_pro_ios_16"]
		no_screenshot = false
		allow_application_crash = true
		disable_auto_accept_alert = false
		mobile_application {
			application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
			reference_id = "6115922a-5f5d-455e-bc7e-7955a57f3815"
			reference_type = "version"
		}
	}
	name = "%[1]s-updated"
	message = "Notify @pagerduty"
	tags = ["bar:foo", "buz"]
	status = "live"
	mobile_step {
		name = "Tap on StaticText \"Tap\"-Updated"
		params {
			element {
				context       = "NATIVE_APP"
				view_name     = "StaticText"
				context_type  = "native"
				text_content  = "Tap"
				multi_locator = {}
				relative_position {
					x = 0.5114721433080808
					y = 0.35631334459459457
				}
				user_locator {
					fail_test_on_cannot_locate = true
					values {
						type  = "id"
						value = "some_other_id"
					}
				}
				element_description = "<XCUIElementTypeStaticText value=\"Tap\" name=\"Tap\" label=\"Tap\">"
			}
		}
		timeout              = 200
		type                 = "tap"
		allow_failure        = true
		is_critical          = false
		no_screenshot        = true
		}

	mobile_step {
		name = "Test View \"Tap\" content-Updated"
		params {
			check = "contains"
			value = "Tap"
			element {
				context       = "NATIVE_APP"
				view_name     = "View"
				context_type  = "native"
				text_content  = "Tap"
				multi_locator = {}
				relative_position {
					x = 0.8940281723484849
					y = 0.46516047297297297
				}
				user_locator {
				fail_test_on_cannot_locate = true
					values {
						type  = "id"
						value = "some_other_id"
					}
				}
				element_description = "<XCUIElementTypeOther name=\"Tap\" label=\"Tap\">"
			}
		}
		timeout              = 200
		type                 = "assertElementContent"
		allow_failure        = true
		is_critical          = false
		no_screenshot        = true
	}
}`, uniq)
}

func updateSyntheticsMobileTestWithoutStepsStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsMobileTestConfigWithoutSteps(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "type", "mobile"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.name", "VARIABLE_NAME"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.type", "text"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_variable.0.secure", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.test_process_argument", "test1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "config_initial_application_arguments.test_process_argument_too", "test2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.%", "17"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.min_failure_duration", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.count", "0"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.retry.0.interval", "300"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.tick_every", "43200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.%", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.day", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.from", "07:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.0.to", "16:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.day", "7"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.from", "07:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timeframes.1.to", "16:00"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.scheduling.0.timezone", "UTC"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_name", fmt.Sprintf(`%s-monitor`, testName)),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.%", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.renotify_interval", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.escalation_message", "test escalation message"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.renotify_occurrences", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_options.0.notification_preset_name", "show_all"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.monitor_priority", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.ci.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.ci.0.execution_rule", "blocking"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.default_step_timeout", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.0", "synthetics:mobile:device:apple_iphone_14_plus_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.device_ids.1", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.no_screenshot", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.allow_application_crash", "false"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.disable_auto_accept_alert", "true"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.%", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.application_id", "ab0e0aed-536d-411a-9a99-5428c27d8f8e"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_id", "6115922a-5f5d-455e-bc7e-7955a57f3815"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_options_list.0.mobile_application.0.reference_type", "version"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "message", "Notify @datadog.user"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.0", "foo:bar"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "tags.1", "baz"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "status", "paused"),
			resource.TestCheckResourceAttrSet(
				"datadog_synthetics_test.bar", "monitor_id"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.bar", "mobile_step.#", "0"), // Empty list
		),
	}
}

func updateSyntheticsMobileTestConfigWithoutSteps(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "mobile"
	config_variable {
		example = "123"
		name = "VARIABLE_NAME"
		pattern = "{{numeric(3)}}"
		type = "text"
		secure = false
	}
	config_initial_application_arguments = {
		test_process_argument = "test1"
		test_process_argument_too = "test2"
	}
	locations = []
	mobile_options_list {
		min_failure_duration = 0
		retry {
			count = 0
			interval = 300
		}
		tick_every = 43200
		scheduling {
			timeframes {
				day = 5
				from = "07:00"
				to = "16:00"
			}
			timeframes {
				day = 7
				from = "07:00"
				to = "16:00"
			}
			timezone = "UTC"
		}
		monitor_name = "%[1]s-monitor"
		monitor_options {
			renotify_interval = 10
			escalation_message = "test escalation message"
			renotify_occurrences = 3
			notification_preset_name = "show_all"
		}
		monitor_priority = 5
		ci {
			execution_rule = "blocking"
		}
		default_step_timeout = 10
		device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16", "synthetics:mobile:device:apple_iphone_14_pro_ios_16"]
		no_screenshot = true
		allow_application_crash = false
		disable_auto_accept_alert = true
		mobile_application {
			application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
			reference_id = "6115922a-5f5d-455e-bc7e-7955a57f3815"
			reference_type = "version"
		}
	}
	name = "%[1]s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]
	status = "paused"
}`, uniq)
}

func testSyntheticsTestExists(provider *schema.Provider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		providerConf := provider.Meta().(*datadog.ProviderConfiguration)
		apiInstances := providerConf.DatadogApiInstances
		auth := providerConf.Auth

		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_synthetics_test" {
				continue
			}
			if _, _, err := apiInstances.GetSyntheticsApiV1().GetTest(auth, r.Primary.ID); err != nil {
				return fmt.Errorf("received an error retrieving synthetics test %s", err)
			}
		}
		return nil
	}
}

func testSyntheticsTestIsDestroyed(provider *schema.Provider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		providerConf := provider.Meta().(*datadog.ProviderConfiguration)
		apiInstances := providerConf.DatadogApiInstances
		auth := providerConf.Auth

		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_synthetics_test" {
				continue
			}

			if _, _, err := apiInstances.GetSyntheticsApiV1().GetTest(auth, r.Primary.ID); err != nil {
				if strings.Contains(err.Error(), "404 Not Found") {
					continue
				}
				return fmt.Errorf("received an error retrieving synthetics test %s", err)
			}
			return fmt.Errorf("synthetics test still exists")
		}
		return nil
	}
}

func editSyntheticsTestMML(provider *schema.Provider, stepElements []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			providerConf := provider.Meta().(*datadog.ProviderConfiguration)
			apiInstances := providerConf.DatadogApiInstances
			auth := providerConf.Auth

			syntheticsTest, _, err := apiInstances.GetSyntheticsApiV1().GetBrowserTest(auth, r.Primary.ID)

			if err != nil {
				return fmt.Errorf("failed to read synthetics test %s", err)
			}

			syntheticsTestUpdate := datadogV1.NewSyntheticsBrowserTestWithDefaults()
			syntheticsTestUpdate.SetMessage(syntheticsTest.GetMessage())
			syntheticsTestUpdate.SetName(syntheticsTest.GetName())
			syntheticsTestUpdate.SetConfig(syntheticsTest.GetConfig())
			syntheticsTestUpdate.SetStatus(syntheticsTest.GetStatus())
			syntheticsTestUpdate.SetLocations(syntheticsTest.GetLocations())
			syntheticsTestUpdate.SetOptions(syntheticsTest.GetOptions())
			syntheticsTestUpdate.SetTags(syntheticsTest.GetTags())

			// manually update the MML so the state is outdated
			steps := []datadogV1.SyntheticsStep{}
			for i, remoteStep := range syntheticsTest.GetSteps() {
				step := datadogV1.SyntheticsStep{}
				step.SetName(remoteStep.GetName())
				step.SetType(remoteStep.GetType())
				remoteParams := remoteStep.GetParams().(map[string]interface{})
				params := make(map[string]interface{})
				if check, ok := remoteParams["check"].(string); ok && check != "" {
					params["check"] = check
				}
				if element, ok := remoteParams["element"].(map[string]interface{}); ok {
					params["element"] = element
				}
				if value, ok := remoteParams["value"].(string); ok && value != "" {
					params["value"] = value
				}

				// update the element with the provided stepElements
				elementMap := make(map[string]interface{})
				utils.GetMetadataFromJSON([]byte(stepElements[i]), &elementMap)
				for key, value := range elementMap {
					params["element"].(map[string]interface{})[key] = value
				}

				step.SetParams(params)
				steps = append(steps, step)
			}

			syntheticsTestUpdate.SetSteps(steps)
			_, _, err = apiInstances.GetSyntheticsApiV1().UpdateBrowserTest(auth, r.Primary.ID, *syntheticsTestUpdate)
			if err != nil {
				return fmt.Errorf("failed to manually update synthetics test %s", err)
			}
		}

		return nil
	}
}

func createSyntheticsBrowserTestConfigEmptyLocations(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
	type = "browser"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		timeout = 30
		certificate_domains = ["https://datadoghq.com"]
	}

	locations = []

	options_list {
		tick_every = 900
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 2
			interval = 300
		}

		monitor_options {
			renotify_interval = 120
		}
		monitor_name = "%s-monitor"
		monitor_priority = 5
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"

	browser_step {
	    name = "first step"
	    type = "assertCurrentUrl"
	    params {
	        check = "contains"
	        value = "content"
	    }
	}
}`, uniq, uniq)
}

func createSyntheticsAPITestConfigEmptyLocations(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "foo" {
	type = "api"
	subtype = "http"

	request_definition {
		method = "GET"
		url = "https://www.datadoghq.com"
		body_type = "text/plain"
	}

	assertion {
		type = "statusCode"
		operator = "is"
		target = "200"
	}

	locations = []

	options_list {
		tick_every = 60
		min_failure_duration = 0
		min_location_failed = 1

		retry {
			count = 1
		}
		monitor_name = "%s-monitor"
		monitor_priority = 5
	}

	name = "%s"
	message = "Notify @datadog.user"
	tags = ["foo:bar", "baz"]

	status = "paused"
}`, uniq, uniq)
}

func TestAccDatadogSyntheticsNetworkTest_importBasic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsNetworkTestConfig(testName),
			},
			{
				ResourceName:            "datadog_synthetics_test.network",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"options_list.0.http_version"},
			},
		},
	})
}

func TestAccDatadogSyntheticsNetworkTest_Basic(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsNetworkTestStep(ctx, accProvider, t),
		},
	})
}

func TestAccDatadogSyntheticsNetworkTest_Updated(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsNetworkTestStep(ctx, accProvider, t),
			updateSyntheticsNetworkTestStep(ctx, accProvider, t),
		},
	})
}

func createSyntheticsNetworkTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)
	return resource.TestStep{
		Config: createSyntheticsNetworkTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "type", "network"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "subtype", "udp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.host", "example.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.port", "53"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.e2e_queries", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.max_ttl", "30"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.traceroute_queries", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.timeout", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.destination_service", "dns-server"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.source_service", "monitoring"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.#", "4"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.type", "latency"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.property", "max"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.target", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.1.type", "jitter"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.1.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.1.target", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.2.type", "packetLossPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.2.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.2.target", "0.05"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.3.type", "multiNetworkHop"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.3.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.3.property", "max"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.3.target", "15"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "locations.0", "aws:us-east-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "options_list.0.tick_every", "900"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "message", "Notify @pagerduty"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "tags.0", "network:udp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "tags.1", "env:prod"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "status", "paused"),
		),
	}
}

func updateSyntheticsNetworkTestStep(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t) + "-updated"
	return resource.TestStep{
		Config: updateSyntheticsNetworkTestConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "type", "network"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "subtype", "udp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.host", "updated-example.com"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.port", "443"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.e2e_queries", "10"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.max_ttl", "60"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.traceroute_queries", "5"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.timeout", "20"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.destination_service", "updated-service"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "request_definition.0.source_service", "updated-monitoring"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.#", "3"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.type", "latency"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.property", "max"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.0.target", "200"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.1.type", "jitter"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.1.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.1.target", "20"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.2.type", "packetLossPercentage"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.2.operator", "lessThan"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "assertion.2.target", "0.1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "locations.#", "1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "locations.0", "aws:eu-west-1"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "options_list.0.tick_every", "1800"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "name", testName),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "message", "Notify @devops"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "tags.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "tags.0", "network:udp"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "tags.1", "env:staging"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.network", "status", "live"),
		),
	}
}

func createSyntheticsNetworkTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "network" {
	name      = "%s"
	type      = "network"
	subtype   = "udp"
	status    = "paused"
	message   = "Notify @pagerduty"
	locations = ["aws:us-east-1"]
	tags      = ["network:udp", "env:prod"]

	request_definition {
		host                = "example.com"
		port                = "53"
		e2e_queries         = 5
		max_ttl             = 30
		traceroute_queries  = 3
		timeout             = 10
		destination_service = "dns-server"
		source_service      = "monitoring"
	}

	assertion {
		type     = "latency"
		operator = "lessThan"
		property = "max"
		target   = 100
	}

	assertion {
		type     = "jitter"
		operator = "lessThan"
		target   = 10
	}

	assertion {
		type     = "packetLossPercentage"
		operator = "lessThan"
		target   = 0.05
	}

	assertion {
		type     = "multiNetworkHop"
		operator = "lessThan"
		property = "max"
		target   = 15
	}

	options_list {
		tick_every = 900
		retry {
			count    = 2
			interval = 300
		}
		monitor_options {
			renotify_interval = 120
		}
	}
}`, uniq)
}

func updateSyntheticsNetworkTestConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "network" {
	name      = "%s"
	type      = "network"
	subtype   = "udp"
	status    = "live"
	message   = "Notify @devops"
	locations = ["aws:eu-west-1"]
	tags      = ["network:udp", "env:staging"]

	request_definition {
		host                = "updated-example.com"
		port                = "443"
		e2e_queries         = 10
		max_ttl             = 60
		traceroute_queries  = 5
		timeout             = 20
		destination_service = "updated-service"
		source_service      = "updated-monitoring"
	}

	assertion {
		type     = "latency"
		operator = "lessThan"
		property = "max"
		target   = 200
	}

	assertion {
		type     = "jitter"
		operator = "lessThan"
		target   = 20
	}

	assertion {
		type     = "packetLossPercentage"
		operator = "lessThan"
		target   = 0.1
	}

	options_list {
		tick_every = 1800
		retry {
			count    = 3
			interval = 600
		}
		monitor_options {
			renotify_interval = 240
		}
	}
}`, uniq)
}

// --- Drag and Drop tests ---

func TestAccDatadogSyntheticsBrowserTest_DragDrop(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			createSyntheticsBrowserTestDragDropStep(ctx, accProvider, t, testName),
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_DragDropOrphanDrag(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      createSyntheticsBrowserTestOrphanDragConfig(testName),
				ExpectError: regexp.MustCompile(`a "drag" step must be immediately followed by a "drop" step`),
			},
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_DragDropOrphanDrop(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      createSyntheticsBrowserTestOrphanDropConfig(testName),
				ExpectError: regexp.MustCompile(`a "drop" step must be immediately preceded by a "drag" step`),
			},
		},
	})
}

func createSyntheticsBrowserTestDragDropStep(ctx context.Context, accProvider *schema.Provider, t *testing.T, testName string) resource.TestStep {
	return resource.TestStep{
		Config: createSyntheticsBrowserTestDragDropConfig(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.#", "2"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.0.name", "Drag element"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.0.type", "drag"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.0.params.0.drag_drop_options.0.delay", "120"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.0.params.0.drag_drop_options.0.offset.0.x", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.0.params.0.drag_drop_options.0.offset.0.y", "100"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.1.name", "Drop on target"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.1.type", "drop"),
			resource.TestCheckResourceAttr(
				"datadog_synthetics_test.drag_drop", "browser_step.1.params.0.drag_drop_options.0.delay", "100"),
		),
	}
}

func createSyntheticsBrowserTestDragDropConfig(testName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "drag_drop" {
	type = "browser"

	request_definition {
		method = "GET"
		url    = "https://www.datadoghq.com"
	}

	device_ids = ["laptop_large"]
	locations  = ["aws:eu-central-1"]

	options_list {
		tick_every = 3600
	}

	name    = "%s"
	message = ""
	tags    = []
	status  = "paused"

	browser_step {
		name = "Drag element"
		type = "drag"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#drag-source"
				}
			}
			drag_drop_options {
				delay = 120
				offset {
					x = 100
					y = 100
				}
			}
		}
	}

	browser_step {
		name = "Drop on target"
		type = "drop"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#drop-target"
				}
			}
			drag_drop_options {
				delay = 100
			}
		}
	}
}
`, testName)
}

func createSyntheticsBrowserTestOrphanDragConfig(testName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "orphan_drag" {
	type = "browser"

	request_definition {
		method = "GET"
		url    = "https://www.datadoghq.com"
	}

	device_ids = ["laptop_large"]
	locations  = ["aws:eu-central-1"]

	options_list {
		tick_every = 3600
	}

	name    = "%s"
	message = ""
	tags    = []
	status  = "paused"

	browser_step {
		name = "Drag element"
		type = "drag"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#drag-source"
				}
			}
		}
	}
}
`, testName)
}

func createSyntheticsBrowserTestOrphanDropConfig(testName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "orphan_drop" {
	type = "browser"

	request_definition {
		method = "GET"
		url    = "https://www.datadoghq.com"
	}

	device_ids = ["laptop_large"]
	locations  = ["aws:eu-central-1"]

	options_list {
		tick_every = 3600
	}

	name    = "%s"
	message = ""
	tags    = []
	status  = "paused"

	browser_step {
		name = "Drop on target"
		type = "drop"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#drop-target"
				}
			}
		}
	}
}
`, testName)
}

func TestAccDatadogSyntheticsBrowserTest_DragDropMultipleErrors(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      createSyntheticsBrowserTestMultipleOrphanDragsConfig(testName),
				ExpectError: regexp.MustCompile(`(?s)browser_step\[0\].*browser_step\[2\]`),
			},
		},
	})
}

func createSyntheticsBrowserTestMultipleOrphanDragsConfig(testName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "multiple_orphan_drags" {
	type = "browser"

	request_definition {
		method = "GET"
		url    = "https://www.datadoghq.com"
	}

	device_ids = ["laptop_large"]
	locations  = ["aws:eu-central-1"]

	options_list {
		tick_every = 3600
	}

	name    = "%s"
	message = ""
	tags    = []
	status  = "paused"

	browser_step {
		name = "First drag"
		type = "drag"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#drag-source-1"
				}
			}
		}
	}

	browser_step {
		name = "Click in between"
		type = "click"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#some-element"
				}
			}
		}
	}

	browser_step {
		name = "Second drag"
		type = "drag"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#drag-source-2"
				}
			}
		}
	}

	browser_step {
		name = "Another click"
		type = "click"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "#another-element"
				}
			}
		}
	}
}
`, testName)
}

func createSyntheticsMultistepAPITestMCP(ctx context.Context, accProvider *schema.Provider, t *testing.T) resource.TestStep {
	testName := uniqueEntityName(ctx, t)

	return resource.TestStep{
		Config: createSyntheticsMultistepAPITestConfigMCP(testName),
		Check: resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(accProvider),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "type", "api"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "subtype", "multi"),
			// Step 0: init
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.subtype", "mcp"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.request_definition.0.call_type", "init"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.request_definition.0.mcp_protocol_version", "2025-06-18"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.request_definition.0.url", "https://example.org/mcp"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.assertion.1.type", "mcpRespectsSpecification"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.assertion.2.type", "mcpServerCapabilities"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.assertion.2.operator", "contains"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.0.assertion.2.target_mcp_capabilities.0.capabilities.0", "tools"),
			// Step 1: tool_list
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.1.subtype", "mcp"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.1.request_definition.0.call_type", "tool_list"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.1.assertion.1.type", "mcpToolCount"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.1.assertion.1.target", "0"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.1.assertion.2.type", "mcpToolNameLength"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.1.assertion.2.target", "64"),
			// Step 2: tool_call
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.2.subtype", "mcp"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.2.request_definition.0.call_type", "tool_call"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.2.request_definition.0.tool_name", "search"),
			resource.TestCheckResourceAttr("datadog_synthetics_test.test_mcp", "api_step.2.request_definition.0.tool_args", `{"limit":5,"query":"datadog synthetics"}`),
		),
	}
}

func createSyntheticsMultistepAPITestConfigMCP(testName string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "test_mcp" {
	type      = "api"
	subtype   = "multi"
	status    = "paused"
	name      = "%[1]s"
	message   = "Notify @datadog.user"
	tags      = ["env:sandbox"]
	locations = ["aws:us-east-1"]

	options_list {
		tick_every           = 900
		min_failure_duration = 0
		min_location_failed  = 1
	}

	api_step {
		name    = "Initialize MCP session"
		subtype = "mcp"

		assertion {
			type     = "statusCode"
			operator = "is"
			target   = "200"
		}
		assertion {
			type = "mcpRespectsSpecification"
		}
		assertion {
			type     = "mcpServerCapabilities"
			operator = "contains"
			target_mcp_capabilities {
				capabilities = ["tools"]
			}
		}

		request_definition {
			url                  = "https://example.org/mcp"
			call_type            = "init"
			mcp_protocol_version = "2025-06-18"
		}
	}

	api_step {
		name    = "List MCP tools"
		subtype = "mcp"

		assertion {
			type     = "statusCode"
			operator = "is"
			target   = "200"
		}
		assertion {
			type     = "mcpToolCount"
			operator = "moreThan"
			target   = "0"
		}
		assertion {
			type     = "mcpToolNameLength"
			operator = "lessThan"
			target   = "64"
		}
		assertion {
			type = "mcpRespectsSpecification"
		}

		request_definition {
			url                  = "https://example.org/mcp"
			call_type            = "tool_list"
			mcp_protocol_version = "2025-06-18"
		}
	}

	api_step {
		name    = "Call MCP search tool"
		subtype = "mcp"

		assertion {
			type     = "statusCode"
			operator = "is"
			target   = "200"
		}
		assertion {
			type     = "responseTime"
			operator = "lessThan"
			target   = "5000"
		}
		assertion {
			type = "mcpRespectsSpecification"
		}

		request_definition {
			url                  = "https://example.org/mcp"
			call_type            = "tool_call"
			mcp_protocol_version = "2025-06-18"
			tool_name            = "search"
			tool_args            = jsonencode({ limit = 5, query = "datadog synthetics" })
		}
	}
}
`, testName)
}

func TestAccDatadogSyntheticsMobileTest_SecureVariables(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	const resourceName = "datadog_synthetics_test.bar"
	variable := func(name, pattern, example string) string {
		return fmt.Sprintf(`
  config_variable {
    name = %q
    type = "text"
    secure = true
    pattern = %q
    example = %q
  }
`, name, pattern, example)
	}
	config := func(message, variables string) string {
		return fmt.Sprintf(`
resource "datadog_synthetics_test" "bar" {
  name = %q
  type = "mobile"
  status = "paused"
  message = %q
  locations = []
  %s
  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
  }
}`, testName, message, variables)
	}
	check := func(index, name, pattern, example string) resource.TestCheckFunc {
		prefix := "config_variable." + index + "."
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(resourceName, prefix+"name", name),
			resource.TestCheckResourceAttr(resourceName, prefix+"secure", "true"),
			resource.TestCheckResourceAttr(resourceName, prefix+"pattern", pattern),
			resource.TestCheckResourceAttr(resourceName, prefix+"example", example),
		)
	}
	first := variable("FIRST", "synthetic-first", "first-example")
	second := variable("SECOND", "synthetic-second", "second-example")
	changed := variable("FIRST", "synthetic-updated", "updated-example")
	initialConfig := config("", first+second)
	changedConfig := config("", changed+second)
	reorderedConfig := config("", second+changed)
	updatedConfig := config("Update without changing the secure values", second+changed)
	checkReordered := resource.ComposeTestCheckFunc(
		check("0", "SECOND", "synthetic-second", "second-example"),
		check("1", "FIRST", "synthetic-updated", "updated-example"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{Config: initialConfig, Check: resource.ComposeTestCheckFunc(
				testSyntheticsTestExists(providers.sdkV2Provider),
				check("0", "FIRST", "synthetic-first", "first-example"),
				check("1", "SECOND", "synthetic-second", "second-example"),
			)},
			{Config: initialConfig, PlanOnly: true},
			{Config: changedConfig, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: changedConfig, Check: check("0", "FIRST", "synthetic-updated", "updated-example")},
			{Config: changedConfig, PlanOnly: true},
			{Config: reorderedConfig, Check: checkReordered},
			{Config: updatedConfig, Check: checkReordered},
			{RefreshState: true, Check: checkReordered},
			{Config: updatedConfig, PlanOnly: true},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"config_variable.0.pattern", "config_variable.0.example", "config_variable.1.pattern", "config_variable.1.example"},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					for _, state := range states {
						for _, index := range []string{"0", "1"} {
							for _, field := range []string{"pattern", "example"} {
								if state.Attributes["config_variable."+index+"."+field] != "" {
									return fmt.Errorf("import unexpectedly recovered masked variable %s %s", index, field)
								}
							}
						}
					}
					return nil
				},
			},
			{Config: updatedConfig, PlanOnly: true},
		},
	})
}

func TestAccDatadogSyntheticsMobileTest_PlaySubTest(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	testName := uniqueEntityName(ctx, t)
	const resourceName = "datadog_synthetics_test.bar"
	checkSubtest := func(index int) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			testSyntheticsTestExists(providers.sdkV2Provider),
			resource.TestCheckResourceAttr(resourceName, "mobile_step.0.type", "playSubTest"),
			resource.TestCheckResourceAttrPair(resourceName, "mobile_step.0.params.0.subtest_public_id", fmt.Sprintf("datadog_synthetics_test.child.%d", index), "id"),
		)
	}
	first := createSyntheticsMobileTestPlaySubTestConfig(testName, 0)
	second := createSyntheticsMobileTestPlaySubTestConfig(testName, 1)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(providers.sdkV2Provider),
		Steps: []resource.TestStep{
			{Config: first, Check: checkSubtest(0)},
			{Config: first, PlanOnly: true},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: second, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: second, Check: checkSubtest(1)},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: second, PlanOnly: true},
		},
	})
}

func createSyntheticsMobileTestPlaySubTestConfig(uniq string, childIndex int) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "child" {
  count     = 2
  name      = "%[1]s-child-${count.index}"
  type      = "mobile"
  status    = "paused"
  message   = ""
  locations = []

  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id   = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
  }
}

resource "datadog_synthetics_test" "bar" {
  name      = "%[1]s"
  type      = "mobile"
  status    = "paused"
  message   = ""
  locations = []

  mobile_options_list {
    device_ids = ["synthetics:mobile:device:apple_iphone_14_plus_ios_16"]
    tick_every = 43200
    mobile_application {
      application_id = "ab0e0aed-536d-411a-9a99-5428c27d8f8e"
      reference_id   = "6115922a-5f5d-455e-bc7e-7955a57f3815"
      reference_type = "version"
    }
  }

  mobile_step {
    name    = "Run subtest"
    type    = "playSubTest"
    timeout = 30
    params {
      subtest_public_id = datadog_synthetics_test.child[%[2]d].id
    }
  }
}`, uniq, childIndex)
}

// --- Video playback tests ---

func TestAccDatadogSyntheticsBrowserTest_VideoPlayback(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)
	resourceName := "datadog_synthetics_test.video_playback"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsBrowserTestVideoPlaybackConfig(testName, `
			keep_playing_for = 10
			freeze_threshold = 1.5`),
				Check: resource.ComposeTestCheckFunc(
					testSyntheticsTestExists(accProvider),
					resource.TestCheckResourceAttr(resourceName, "browser_step.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.0.type", "assertVideoPlaying"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.0.params.0.keep_playing_for", "0"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.0.params.0.freeze_threshold", "0"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.type", "assertVideoPlaying"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.element_user_locator.0.value.0.value", "video"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.keep_playing_for", "10"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.freeze_threshold", "1.5"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"options_list"},
			},
			{
				Config: createSyntheticsBrowserTestVideoPlaybackConfig(testName, `
			keep_playing_for = 20`),
				Check: resource.ComposeTestCheckFunc(
					testSyntheticsTestExists(accProvider),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.keep_playing_for", "20"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.freeze_threshold", "0"),
				),
			},
		},
	})
}

func TestAccDatadogSyntheticsBrowserTest_VideoPlaybackRequestErrors(t *testing.T) {
	cleanupSyntheticsTests(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProvider := providers.sdkV2Provider
	testName := uniqueEntityName(ctx, t)
	resourceName := "datadog_synthetics_test.video_playback"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testSyntheticsTestIsDestroyed(accProvider),
		Steps: []resource.TestStep{
			{
				Config: createSyntheticsBrowserTestVideoPlaybackConfig(testName, `
			fail_on_request_errors = true`),
				ExpectError: regexp.MustCompile(`browser_step\[1\]: fail_on_request_errors requires keep_playing_for of at least 1`),
			},
			{
				Config: createSyntheticsBrowserTestVideoPlaybackConfig(testName, `
			keep_playing_for       = 10
			fail_on_request_errors = true
			allowed_request_errors = 3
			request_url_pattern    = "\\.m3u8"`),
				Check: resource.ComposeTestCheckFunc(
					testSyntheticsTestExists(accProvider),
					resource.TestCheckResourceAttr(resourceName, "browser_step.0.params.0.fail_on_request_errors", "false"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.0.params.0.allowed_request_errors", "0"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.0.params.0.request_url_pattern", ""),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.keep_playing_for", "10"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.fail_on_request_errors", "true"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.allowed_request_errors", "3"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.request_url_pattern", `\.m3u8`),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"options_list"},
			},
			{
				Config: createSyntheticsBrowserTestVideoPlaybackConfig(testName, `
			keep_playing_for = 10`),
				Check: resource.ComposeTestCheckFunc(
					testSyntheticsTestExists(accProvider),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.fail_on_request_errors", "false"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.allowed_request_errors", "0"),
					resource.TestCheckResourceAttr(resourceName, "browser_step.1.params.0.request_url_pattern", ""),
				),
			},
		},
	})
}

func createSyntheticsBrowserTestVideoPlaybackConfig(testName string, settings string) string {
	return fmt.Sprintf(`
resource "datadog_synthetics_test" "video_playback" {
	type = "browser"

	request_definition {
		method = "GET"
		url    = "https://www.datadoghq.com"
	}

	device_ids = ["laptop_large"]
	locations  = ["aws:eu-central-1"]

	options_list {
		tick_every = 3600
	}

	name    = "%s"
	message = ""
	tags    = []
	status  = "paused"

	browser_step {
		name = "Video is playing"
		type = "assertVideoPlaying"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "video"
				}
			}
		}
	}

	browser_step {
		name = "Video keeps playing"
		type = "assertVideoPlaying"
		params {
			element_user_locator {
				value {
					type  = "css"
					value = "video"
				}
			}%s
		}
	}
}
`, testName, settings)
}
