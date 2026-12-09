package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccSecurityAnalystSettings(t *testing.T) {
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_analyst_settings.foo"
	dataSourceName := "data.datadog_security_analyst_settings.foo"

	api := datadogV2.NewBitsSecurityAnalystApi(providers.frameworkProvider.DatadogApiInstances.HttpClient)
	origResp, _, err := api.GetSecurityAgentSettings(providers.frameworkProvider.Auth)
	if err != nil {
		t.Fatalf("failed to read original settings: %v", err)
	}
	origAttrs := origResp.Data.GetAttributes()
	origActivated := origAttrs.GetActivated()
	origMinSeverity := origAttrs.GetMinSeverity()
	origFilterQuery := origAttrs.GetFilterQuery()
	origBenignThreshold := origAttrs.GetBenignNoiseThreshold()
	origMinFilteredPct := origAttrs.GetMinFilteredPct()

	t.Cleanup(func() {
		restoreAttrs := datadogV2.NewSecurityAgentSettingsUpdateAttributes()
		restoreAttrs.SetMinSeverity(origMinSeverity)
		restoreAttrs.SetFilterQuery(origFilterQuery)
		restoreAttrs.SetBenignNoiseThreshold(origBenignThreshold)
		restoreAttrs.SetMinFilteredPct(origMinFilteredPct)
		data := datadogV2.NewSecurityAgentSettingsUpdateData(*restoreAttrs, datadogV2.SECURITYAGENTSETTINGSTYPE_SECURITY_AGENT_SETTINGS)
		if _, _, restoreErr := api.UpdateSecurityAgentSettings(providers.frameworkProvider.Auth, *datadogV2.NewSecurityAgentSettingsUpdateRequest(*data)); restoreErr != nil {
			t.Errorf("failed to restore original settings: %v", restoreErr)
		}
	})

	altMinSeverity := int32(3)
	if origMinSeverity == 3 {
		altMinSeverity = 2
	}
	altBenignThreshold := origBenignThreshold + 1
	altFilterQuery := "env:tf-acc-test"
	if origFilterQuery == altFilterQuery {
		altFilterQuery = "env:tf-acc-test-2"
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystSettingsUnchanged(providers.frameworkProvider, origMinSeverity, origFilterQuery),
		Steps: []resource.TestStep{
			{
				// Intentionally omit `activated` so shared org activation state is preserved untouched.
				Config: testAccSecurityAnalystSettingsConfig(int64(altMinSeverity), altFilterQuery, altBenignThreshold),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", "settings"),
					resource.TestCheckResourceAttr(resourceName, "activated", fmt.Sprintf("%t", origActivated)),
					resource.TestCheckResourceAttr(resourceName, "min_severity", fmt.Sprintf("%d", altMinSeverity)),
					resource.TestCheckResourceAttr(resourceName, "filter_query", altFilterQuery),
					resource.TestCheckResourceAttr(resourceName, "benign_noise_threshold", fmt.Sprintf("%d", altBenignThreshold)),
					resource.TestCheckResourceAttr(dataSourceName, "min_severity", fmt.Sprintf("%d", altMinSeverity)),
					resource.TestCheckResourceAttr(dataSourceName, "filter_query", altFilterQuery),
					resource.TestCheckResourceAttr(dataSourceName, "benign_noise_threshold", fmt.Sprintf("%d", altBenignThreshold)),
				),
			},
			{
				Config: testAccSecurityAnalystSettingsConfig(int64(origMinSeverity), origFilterQuery, origBenignThreshold),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "min_severity", fmt.Sprintf("%d", origMinSeverity)),
					resource.TestCheckResourceAttr(resourceName, "filter_query", origFilterQuery),
					resource.TestCheckResourceAttr(resourceName, "benign_noise_threshold", fmt.Sprintf("%d", origBenignThreshold)),
					resource.TestCheckResourceAttr(dataSourceName, "min_severity", fmt.Sprintf("%d", origMinSeverity)),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     "settings",
				ImportStateVerify: true,
			},
			{
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: "not-settings",
				ExpectError:   regexp.MustCompile(`must be "settings"`),
			},
		},
	})
}

func testAccSecurityAnalystSettingsConfig(minSeverity int64, filterQuery string, benignThreshold int64) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_settings" "foo" {
  min_severity           = %d
  filter_query           = %q
  benign_noise_threshold = %d
}

data "datadog_security_analyst_settings" "foo" {
  depends_on = [datadog_security_analyst_settings.foo]
}
`, minSeverity, filterQuery, benignThreshold)
}

func testAccCheckSecurityAnalystSettingsUnchanged(accProvider *fwprovider.FrameworkProvider, expectedMinSeverity int32, expectedFilterQuery string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentSettings(accProvider.Auth)
		if err != nil {
			return fmt.Errorf("error reading settings after destroy: %w", err)
		}
		attrs := resp.Data.GetAttributes()
		if attrs.GetMinSeverity() != expectedMinSeverity || attrs.GetFilterQuery() != expectedFilterQuery {
			return fmt.Errorf("settings changed on destroy: got min_severity=%d filter_query=%q, want %d %q",
				attrs.GetMinSeverity(), attrs.GetFilterQuery(), expectedMinSeverity, expectedFilterQuery)
		}
		return nil
	}
}
