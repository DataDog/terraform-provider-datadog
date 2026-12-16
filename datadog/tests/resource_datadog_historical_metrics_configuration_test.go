package test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDatadogHistoricalMetricsConfiguration_Basic(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	metricName := "custom." + strings.ToLower(strings.ReplaceAll(uniqueEntityName(ctx, t), "-", "_"))
	const resourceName = "datadog_historical_metrics_configuration.test"
	checkState := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(resourceName, "id", metricName),
		resource.TestCheckResourceAttr(resourceName, "name", metricName),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: func(_ *terraform.State) error {
			provider := providers.frameworkProvider
			_, resp, err := provider.DatadogApiInstances.GetMetricsApiV2().GetHistoricalMetricsConfiguration(provider.Auth, metricName)
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				return nil
			}
			if err != nil {
				return fmt.Errorf("checking historical metrics configuration deletion: %w", err)
			}
			return fmt.Errorf("historical metrics configuration for %q still exists", metricName)
		},
		Steps: []resource.TestStep{
			{
				PreConfig: submitTestMetricPreConfig(t, metricName, "gauge"),
				Config: fmt.Sprintf(`
resource "datadog_historical_metrics_configuration" "test" {
  name = %q
}
`, metricName),
				Check: checkState,
			},
			{
				RefreshState: true,
				Check:        checkState,
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     metricName,
				ImportStateVerify: true,
			},
		},
	})
}
