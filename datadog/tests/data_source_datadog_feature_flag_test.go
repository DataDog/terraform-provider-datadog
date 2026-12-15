package test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDatadogFeatureFlag_DataSources(t *testing.T) {
	ctx, providers, factories := testAccFrameworkMuxProviders(context.Background(), t)
	key := strings.ToLower(uniqueEntityName(ctx, t))
	flag := testAccFeatureFlagConfig(key, "BOOLEAN", `
  variants = {
    on  = { name = "On", value = jsonencode(true) }
    off = { name = "Off", value = jsonencode(false) }
  }`)
	const single = "data.datadog_feature_flag.exact"
	const plural = "data.datadog_feature_flags.exact"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             testAccCheckFeatureFlagArchived(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: flag + `
data "datadog_feature_flag" "exact" {
  key = datadog_feature_flag.test.key
}

data "datadog_feature_flags" "exact" {
  key = datadog_feature_flag.test.key
}

data "datadog_feature_flags" "missing" {
  key = "${datadog_feature_flag.test.key}-missing"
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(single, "id", featureFlagResource, "id"),
					resource.TestCheckResourceAttr(single, "value_type", "BOOLEAN"),
					resource.TestCheckResourceAttr(single, "terraform_managed", "true"),
					resource.TestCheckResourceAttr(plural, "flags.#", "1"),
					resource.TestCheckResourceAttrPair(plural, "flags.0.id", featureFlagResource, "id"),
					resource.TestCheckResourceAttr(plural, "flags.0.key", key),
					resource.TestCheckResourceAttr("data.datadog_feature_flags.missing", "flags.#", "0"),
				),
			},
			{
				Config: flag + `
data "datadog_feature_flag" "missing" {
  key = "${datadog_feature_flag.test.key}-missing"
}`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("Feature flag lookup requires exactly one match"),
			},
		},
	})
}
