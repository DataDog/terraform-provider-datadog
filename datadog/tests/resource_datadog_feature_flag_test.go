package test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

const featureFlagResource = "datadog_feature_flag.test"

func TestAccDatadogFeatureFlag_Lifecycle(t *testing.T) {
	ctx, providers, factories := testAccFrameworkMuxProviders(context.Background(), t)
	key := strings.ToLower(uniqueEntityName(ctx, t))
	create := testAccFeatureFlagConfig(key, "STRING", `
  default_variant_key = "treatment"
  description         = "Initial description"
  tags                = ["env:test"]
  variants = {
    control   = { name = "Control", value = jsonencode("classic") }
    treatment = { name = "Treatment", value = jsonencode("new") }
  }`)
	update := testAccFeatureFlagConfig(key, "STRING", `
  variants = {
    treatment = { name = "Renamed", value = jsonencode("updated") }
    holdout   = { name = "Holdout", value = jsonencode("other") }
  }`)

	var flagID, treatmentID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             testAccCheckFeatureFlagArchived(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: create,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(featureFlagResource, "terraform_managed", "true"),
					resource.TestCheckResourceAttr(featureFlagResource, "archived", "false"),
					resource.TestCheckResourceAttr(featureFlagResource, "default_variant_key", "treatment"),
					resource.TestCheckResourceAttrWith(featureFlagResource, "id", func(id string) error {
						flagID = id
						return nil
					}),
					resource.TestCheckResourceAttrWith(featureFlagResource, "variants.treatment.id", func(id string) error {
						treatmentID = id
						return nil
					}),
					testAccCheckFeatureFlagDefault(providers.frameworkProvider, "treatment"),
				),
			},
			{
				Config:      strings.Replace(create, `value_type = "STRING"`, `value_type = "JSON"`, 1),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("Feature flag value type cannot be changed"),
			},
			{
				Config:      strings.Replace(create, `default_variant_key = "treatment"`, `default_variant_key = "control"`, 1),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("Default variant key cannot be changed"),
			},
			{
				// Omit the creation-only key, rename the default, and replace the other variant.
				Config: update,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPtr(featureFlagResource, "id", &flagID),
					resource.TestCheckResourceAttrPtr(featureFlagResource, "variants.treatment.id", &treatmentID),
					resource.TestCheckResourceAttr(featureFlagResource, "variants.treatment.name", "Renamed"),
					resource.TestCheckResourceAttr(featureFlagResource, "variants.treatment.value", `"updated"`),
					resource.TestCheckResourceAttrSet(featureFlagResource, "variants.holdout.id"),
					resource.TestCheckNoResourceAttr(featureFlagResource, "variants.control.id"),
					resource.TestCheckResourceAttr(featureFlagResource, "description", ""),
					resource.TestCheckResourceAttr(featureFlagResource, "tags.#", "0"),
					resource.TestCheckResourceAttr(featureFlagResource, "default_variant_key", "treatment"),
					testAccCheckFeatureFlagDefault(providers.frameworkProvider, "treatment"),
				),
			},
			{
				ResourceName:      featureFlagResource,
				ImportState:       true,
				ImportStateVerify: true,
				// The API exposes current environment defaults, not the creation-time input.
				ImportStateVerifyIgnore: []string{"default_variant_key"},
			},
		},
	})
}

func TestAccDatadogFeatureFlag_Integer(t *testing.T) {
	testAccFeatureFlagNegativeZero(t, "INTEGER", "9223372036854775807")
}

func TestAccDatadogFeatureFlag_Numeric(t *testing.T) {
	testAccFeatureFlagNegativeZero(t, "NUMERIC", "0.25")
}

func testAccFeatureFlagNegativeZero(t *testing.T, valueType, other string) {
	t.Helper()
	ctx, providers, factories := testAccFrameworkMuxProviders(context.Background(), t)
	key := strings.ToLower(uniqueEntityName(ctx, t))
	step := func(first, second string) resource.TestStep {
		// jsonencode would erase the negative sign before Terraform reaches the provider.
		return resource.TestStep{
			Config: testAccFeatureFlagConfig(key, valueType, fmt.Sprintf(`
  variants = {
    first  = { name = "First", value = %q }
    second = { name = "Second", value = %q }
  }`, first, second)),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(featureFlagResource, "variants.first.value", first),
				resource.TestCheckResourceAttr(featureFlagResource, "variants.second.value", second),
			),
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             testAccCheckFeatureFlagArchived(providers.frameworkProvider),
		Steps: []resource.TestStep{
			step("-0", other),
			step(other, "-0"),
		},
	})
}

func TestAccDatadogFeatureFlag_JSONSchema(t *testing.T) {
	ctx, providers, factories := testAccFrameworkMuxProviders(context.Background(), t)
	key := strings.ToLower(uniqueEntityName(ctx, t))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             testAccCheckFeatureFlagArchived(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagConfig(key, "JSON", `
  json_schema = jsonencode({ type = "object", required = ["enabled"] })
  variants = {
    control = { name = "Control", value = jsonencode({ enabled = true }) }
  }`),
				Check: resource.TestCheckResourceAttr(featureFlagResource, "variants.control.value", `{"enabled":true}`),
			},
			{
				Config: testAccFeatureFlagConfig(key, "JSON", `
  json_schema = jsonencode({ type = "object", required = ["version"] })
  variants = {
    control = { name = "Control", value = jsonencode({ version = 2 }) }
  }`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(featureFlagResource, "json_schema", `{"required":["version"],"type":"object"}`),
					resource.TestCheckResourceAttr(featureFlagResource, "variants.control.value", `{"version":2}`),
				),
			},
			{
				Config: testAccFeatureFlagConfig(key, "JSON", `
  variants = {
    control = { name = "Control", value = jsonencode({ version = 2 }) }
  }`),
				Check: resource.TestCheckNoResourceAttr(featureFlagResource, "json_schema"),
			},
		},
	})
}

func TestAccDatadogFeatureFlag_Settings(t *testing.T) {
	ctx, providers, factories := testAccFrameworkMuxProviders(context.Background(), t)
	key := strings.ToLower(uniqueEntityName(ctx, t))
	const variants = `
  variants = {
    control = { name = "Control", value = jsonencode("classic") }
  }`
	settings := func(channel, approval string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(featureFlagResource, "distribution_channel", channel),
			resource.TestCheckResourceAttr(featureFlagResource, "require_approval", approval),
		)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             testAccCheckFeatureFlagArchived(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccFeatureFlagConfig(key, "STRING", `
  distribution_channel = "SERVER"
  require_approval     = true`+variants),
				Check: settings("SERVER", "true"),
			},
			{
				// Omitted settings are not sent and keep their current values.
				Config: testAccFeatureFlagConfig(key, "STRING", `
  description = "Omitted settings"`+variants),
				Check: settings("SERVER", "true"),
			},
			{
				Config: testAccFeatureFlagConfig(key, "STRING", `
  distribution_channel = "CLIENT"
  require_approval     = false`+variants),
				Check: settings("CLIENT", "false"),
			},
			{
				// Metadata edit with unchanged require_approval=false omits require_approval.
				Config: testAccFeatureFlagConfig(key, "STRING", `
  description          = "Metadata edit with unchanged approval"
  distribution_channel = "CLIENT"
  require_approval     = false`+variants),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(featureFlagResource, "description", "Metadata edit with unchanged approval"),
					settings("CLIENT", "false"),
				),
			},
		},
	})
}

func testAccFeatureFlagConfig(key, valueType, attributes string) string {
	return fmt.Sprintf(`
resource "datadog_feature_flag" "test" {
  key        = %[1]q
  name       = %[1]q
  value_type = %[2]q
%[3]s
}`, key, valueType, attributes)
}

func testAccCheckFeatureFlagDefault(provider *fwprovider.FrameworkProvider, key string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		state := s.RootModule().Resources[featureFlagResource].Primary
		id, err := uuid.Parse(state.ID)
		if err != nil {
			return err
		}
		flag, _, err := provider.DatadogApiInstances.GetFeatureFlagsApiV2().GetFeatureFlag(provider.Auth, id)
		if err != nil {
			return err
		}
		want := state.Attributes["variants."+key+".id"]
		envs := flag.Data.Attributes.FeatureFlagEnvironments
		if want == "" || len(envs) == 0 {
			return fmt.Errorf("cannot check default %q: missing variant ID or environments", key)
		}
		for _, env := range envs {
			if got := env.GetDefaultVariantId(); got != want {
				return fmt.Errorf("environment %s: default variant %q, want %q", env.EnvironmentId, got, want)
			}
		}
		return nil
	}
}

func testAccCheckFeatureFlagArchived(provider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_feature_flag" || r.Primary == nil {
				continue
			}
			id, err := uuid.Parse(r.Primary.ID)
			if err != nil {
				return err
			}
			flag, _, err := provider.DatadogApiInstances.GetFeatureFlagsApiV2().GetFeatureFlag(provider.Auth, id)
			if err != nil {
				return err
			}
			if flag.Data.Attributes.ArchivedAt.Get() == nil {
				return fmt.Errorf("feature flag %s was not archived on destroy", id)
			}
		}
		return nil
	}
}
