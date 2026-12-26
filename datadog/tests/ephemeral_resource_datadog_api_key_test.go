package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/echoprovider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

// Terraform 1.10 introduced ephemeral resources, but OpenTofu supports them only from 1.11.
var ephemeralResourceVersionChecks = []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)}

func TestDatadogApiKeyEphemeral_muxedProvider(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	factories := testAccFrameworkMuxProvidersServer(ctx, datadog.Provider(), fwprovider.New().(*fwprovider.FrameworkProvider))
	server, err := factories["datadog"]()
	require.NoError(t, err)
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	require.Empty(t, schemas.Diagnostics)
	require.Contains(t, schemas.EphemeralResourceSchemas, "datadog_api_key")
}

func TestAccDatadogApiKeyEphemeral_Basic(t *testing.T) {
	cleanupApiKeys(t)
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	accProviders["echo"] = echoprovider.NewProviderServer()
	apiKeyName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		TerraformVersionChecks:   ephemeralResourceVersionChecks,
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogApiKeyDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			// The ID is unknown until the key is created, so this also covers opening during apply.
			{
				Config: testAccEphemeralApiKeyConfig(apiKeyName, "id = datadog_api_key.api_key_1.id", "by_id"),
				Check:  testAccCheckEphemeralApiKey(providers.frameworkProvider, "echo.by_id"),
			},
			// The name of api_key_1 is a substring of the name of api_key_2.
			{
				Config: testAccEphemeralApiKeyConfig(apiKeyName, "name = datadog_api_key.api_key_1.name", "by_name"),
				Check:  testAccCheckEphemeralApiKey(providers.frameworkProvider, "echo.by_name"),
			},
		},
	})
}

func testAccCheckEphemeralApiKey(accProvider *fwprovider.FrameworkProvider, echo string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		testAccCheckDatadogApiKeyExists(accProvider, "datadog_api_key.api_key_1"),
		resource.TestCheckResourceAttrPair(echo, "data.id", "datadog_api_key.api_key_1", "id"),
		resource.TestCheckResourceAttrPair(echo, "data.name", "datadog_api_key.api_key_1", "name"),
		resource.TestCheckResourceAttrPair(echo, "data.key", "datadog_api_key.api_key_1", "key"),
		resource.TestCheckResourceAttrPair(echo, "data.remote_config_read_enabled", "datadog_api_key.api_key_1", "remote_config_read_enabled"),
	)
}

func TestAccDatadogApiKeyEphemeral_matchNameError(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		TerraformVersionChecks:   ephemeralResourceVersionChecks,
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
ephemeral "datadog_api_key" "api_key" {
  name = "%s"
}`, uniqueEntityName(ctx, t)),
				ExpectError: regexp.MustCompile("No API key is named"),
			},
		},
	})
}

// The echo provider never updates an existing resource, so each step needs its own echo resource.
func testAccEphemeralApiKeyConfig(uniq, lookup, echo string) string {
	return fmt.Sprintf(`
resource "datadog_api_key" "api_key_1" {
  name = "%[1]s"
}

resource "datadog_api_key" "api_key_2" {
  name = "%[1]s-2"
}

ephemeral "datadog_api_key" "api_key" {
  %[2]s
}

provider "echo" {
  data = ephemeral.datadog_api_key.api_key
}

resource "echo" "%[3]s" {}
`, uniq, lookup, echo)
}
