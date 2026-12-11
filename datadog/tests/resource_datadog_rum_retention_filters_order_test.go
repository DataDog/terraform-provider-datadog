package test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

const rumRetentionFiltersOrderResourceName = "datadog_rum_retention_filters_order.testing_rum_retention_filters_order"

// reversedDatadogRumRetentionFiltersOrder orders three filters the reverse of their creation
// order, so a passing check shows the order resource changed the API's order.
func reversedDatadogRumRetentionFiltersOrder(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "first" {
		application_id = datadog_rum_application.testing_rum_application.id
		name           = "%[1]s-first"
		event_type     = "session"
		sample_rate    = 10
	}

	resource "datadog_rum_retention_filter" "second" {
		application_id = datadog_rum_application.testing_rum_application.id
		name           = "%[1]s-second"
		event_type     = "view"
		sample_rate    = 20
		depends_on     = [datadog_rum_retention_filter.first]
	}

	resource "datadog_rum_retention_filter" "third" {
		application_id = datadog_rum_application.testing_rum_application.id
		name           = "%[1]s-third"
		event_type     = "action"
		sample_rate    = 30
		depends_on     = [datadog_rum_retention_filter.second]
	}

	resource "datadog_rum_retention_filters_order" "testing_rum_retention_filters_order" {
		application_id       = datadog_rum_application.testing_rum_application.id
		retention_filter_ids = [
			datadog_rum_retention_filter.third.id,
			datadog_rum_retention_filter.second.id,
			datadog_rum_retention_filter.first.id,
		]
	}
	`, name)
}

func unmatchedErrorDatadogRumRetentionFiltersOrder(name string) string {
	return rumTestApplicationConfig(name, false) + `
	resource "datadog_rum_retention_filters_order" "testing_rum_retention_filters_order_" {
		application_id       = datadog_rum_application.testing_rum_application.id
		retention_filter_ids = ["not_found_uuid"]
	}
	`
}

func TestAccRumRetentionFilterOrder(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckDatadogRumRetentionFilterDestroy(providers.frameworkProvider),
			testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				Config: reversedDatadogRumRetentionFiltersOrder(uniqueEntityName(ctx, t)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rumRetentionFiltersOrderResourceName, "retention_filter_ids.#", "3"),
					resource.TestCheckResourceAttrPair(rumRetentionFiltersOrderResourceName, "retention_filter_ids.0", "datadog_rum_retention_filter.third", "id"),
					resource.TestCheckResourceAttrPair(rumRetentionFiltersOrderResourceName, "retention_filter_ids.2", "datadog_rum_retention_filter.first", "id"),
					testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI(providers.frameworkProvider, rumRetentionFiltersOrderResourceName),
				),
			},
		},
	})
}

func TestAccRumRetentionFilterOrderError(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config:      unmatchedErrorDatadogRumRetentionFiltersOrder(uniqueEntityName(ctx, t)),
				ExpectError: regexp.MustCompile("error re-ordering retention filters"),
			},
		},
	})
}

// testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI checks that the API lists the
// application's filters in exactly the order the resource holds.
func testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI(accProvider *fwprovider.FrameworkProvider, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		r, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("resource %s not found in state", name)
		}
		appID, err := uuid.Parse(r.Primary.Attributes["application_id"])
		if err != nil {
			return err
		}

		resp, _, err := accProvider.DatadogApiInstances.GetRumRetentionFiltersApiV2().ListRetentionFilters(accProvider.Auth, appID)
		if err != nil {
			return fmt.Errorf("received an error when retrieving RUM retention filters, (%s)", err)
		}

		want, _ := strconv.Atoi(r.Primary.Attributes["retention_filter_ids.#"])
		if len(resp.Data) != want {
			return fmt.Errorf("the API lists %d retention filters, the resource holds %d", len(resp.Data), want)
		}
		for i, rf := range resp.Data {
			if err := resource.TestCheckResourceAttr(name, fmt.Sprintf("retention_filter_ids.%d", i), rf.GetId())(s); err != nil {
				return err
			}
		}
		return nil
	}
}
