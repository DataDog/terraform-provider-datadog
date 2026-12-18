package test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

const rumRetentionFiltersOrderResourceName = "datadog_rum_retention_filters_order.testing_rum_retention_filters_order"

// orderedDatadogRumRetentionFilters creates three filters and puts them first, in the order
// listed in order. The test applies two different permutations, so it shows the order
// resource sets the API's order whatever order the API lists new filters in.
func orderedDatadogRumRetentionFilters(name string, order ...string) string {
	ids := make([]string, len(order))
	for i, f := range order {
		ids[i] = fmt.Sprintf("datadog_rum_retention_filter.%s.id", f)
	}
	return fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "first" {
		application_id = %[1]q
		name           = "%[2]s-first"
		event_type     = "session"
		sample_rate    = 10
	}

	resource "datadog_rum_retention_filter" "second" {
		application_id = %[1]q
		name           = "%[2]s-second"
		event_type     = "view"
		sample_rate    = 20
		depends_on     = [datadog_rum_retention_filter.first]
	}

	resource "datadog_rum_retention_filter" "third" {
		application_id = %[1]q
		name           = "%[2]s-third"
		event_type     = "action"
		sample_rate    = 30
		depends_on     = [datadog_rum_retention_filter.second]
	}

	data "datadog_rum_retention_filters" "all" {
		application_id = %[1]q
		depends_on     = [datadog_rum_retention_filter.third]
	}

	locals {
		ordered_filter_ids = [%[3]s]
	}

	resource "datadog_rum_retention_filters_order" "testing_rum_retention_filters_order" {
		application_id = %[1]q
		# The API needs every filter of the application. Filters that earlier runs failed to
		# delete go last.
		retention_filter_ids = concat(local.ordered_filter_ids, [
			for rf in data.datadog_rum_retention_filters.all.retention_filters : rf.id if !contains(local.ordered_filter_ids, rf.id)
		])
	}
	`, rumRetentionFiltersOrderTestApplication.id, name, strings.Join(ids, ", "))
}

func unmatchedErrorDatadogRumRetentionFiltersOrder() string {
	return fmt.Sprintf(`
	resource "datadog_rum_retention_filters_order" "testing_rum_retention_filters_order" {
		application_id       = %q
		retention_filter_ids = ["not_found_uuid"]
	}
	`, rumRetentionFiltersOrderTestApplication.id)
}

func TestAccRumRetentionFilterOrder(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckRumTestApplication(t, rumRetentionFiltersOrderTestApplication) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogRumRetentionFilterDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: orderedDatadogRumRetentionFilters(name, "third", "second", "first"),
				Check:  testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI(providers.frameworkProvider, "third", "second", "first"),
			},
			{
				Config: orderedDatadogRumRetentionFilters(name, "second", "first", "third"),
				Check:  testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI(providers.frameworkProvider, "second", "first", "third"),
			},
		},
	})
}

func TestAccRumRetentionFilterOrderError(t *testing.T) {
	t.Parallel()
	_, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckRumTestApplication(t, rumRetentionFiltersOrderTestApplication) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      unmatchedErrorDatadogRumRetentionFiltersOrder(),
				ExpectError: regexp.MustCompile("error re-ordering retention filters"),
			},
		},
	})
}

// testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI checks that the API lists the
// application's filters in exactly the order the resource holds, starting with the
// retention filter resources named in first.
func testAccCheckDatadogRumRetentionFiltersOrderMatchesAPI(accProvider *fwprovider.FrameworkProvider, first ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		appID := uuid.MustParse(rumRetentionFiltersOrderTestApplication.id)
		resp, _, err := accProvider.DatadogApiInstances.GetRumRetentionFiltersApiV2().ListRetentionFilters(accProvider.Auth, appID)
		if err != nil {
			return fmt.Errorf("received an error when retrieving RUM retention filters, (%s)", err)
		}

		name := rumRetentionFiltersOrderResourceName
		if err := resource.TestCheckResourceAttr(name, "retention_filter_ids.#", strconv.Itoa(len(resp.Data)))(s); err != nil {
			return err
		}
		for i, rf := range resp.Data {
			if err := resource.TestCheckResourceAttr(name, fmt.Sprintf("retention_filter_ids.%d", i), rf.GetId())(s); err != nil {
				return err
			}
		}

		for i, f := range first {
			r, ok := s.RootModule().Resources["datadog_rum_retention_filter."+f]
			if !ok {
				return fmt.Errorf("retention filter %s not found in state", f)
			}
			if i >= len(resp.Data) || resp.Data[i].GetId() != r.Primary.ID {
				return fmt.Errorf("expected retention filter %s (%s) at position %d", f, r.Primary.ID, i)
			}
		}
		return nil
	}
}
