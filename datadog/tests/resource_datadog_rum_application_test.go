package test

import (
	"context"
	"fmt"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDatadogRUMApplication_Basic(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	appName := uniqueEntityName(ctx, t)
	appNameUpdated := fmt.Sprintf("%s-updated", appName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogRUMApplicationConfig(appName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRUMApplicationExists(providers.frameworkProvider, "datadog_rum_application.some_app"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.some_app", "name", appName),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.some_app", "type", "browser"),
					resource.TestCheckResourceAttrSet(
						"datadog_rum_application.some_app", "api_key_id"),
				),
			},
			{
				Config: testAccCheckDatadogRUMApplicationConfig(appNameUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRUMApplicationExists(providers.frameworkProvider, "datadog_rum_application.some_app"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.some_app", "name", appNameUpdated),
					resource.TestCheckResourceAttrSet(
						"datadog_rum_application.some_app", "api_key_id"),
				),
			},
		},
	})
}

func TestAccDatadogRUMApplication_ProductScales(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	appName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogRUMApplicationProductScalesConfig(appName, "ERROR_FOCUSED_MODE", "MAX"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRUMApplicationExists(providers.frameworkProvider, "datadog_rum_application.product_scales_app"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.product_scales_app", "name", appName),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.product_scales_app", "rum_event_processing_state", "ERROR_FOCUSED_MODE"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.product_scales_app", "product_analytics_retention_state", "MAX"),
				),
			},
			{
				Config: testAccCheckDatadogRUMApplicationProductScalesConfig(appName, "ALL", "NONE"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRUMApplicationExists(providers.frameworkProvider, "datadog_rum_application.product_scales_app"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.product_scales_app", "rum_event_processing_state", "ALL"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.product_scales_app", "product_analytics_retention_state", "NONE"),
				),
			},
		},
	})
}

func TestAccDatadogRUMApplication_NoDefaultRetentionFilters(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	appName := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
  resource "datadog_rum_application" "no_default_filters_app" {
    name                             = "%s"
    type                             = "browser"
    create_default_retention_filters = false
  }
    `, appName),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRUMApplicationExists(providers.frameworkProvider, "datadog_rum_application.no_default_filters_app"),
					resource.TestCheckResourceAttr(
						"datadog_rum_application.no_default_filters_app", "create_default_retention_filters", "false"),
					testAccCheckDatadogRUMApplicationHasNoRetentionFilters(providers.frameworkProvider, "datadog_rum_application.no_default_filters_app"),
				),
			},
		},
	})
}

func testAccCheckDatadogRUMApplicationHasNoRetentionFilters(accProvider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		id, err := uuid.Parse(s.RootModule().Resources[resourceName].Primary.ID)
		if err != nil {
			return err
		}
		resp, httpresp, err := accProvider.DatadogApiInstances.GetRumRetentionFiltersApiV2().ListRetentionFilters(accProvider.Auth, id)
		if err != nil {
			return utils.TranslateClientError(err, httpresp, "error listing rum retention filters")
		}
		if n := len(resp.GetData()); n != 0 {
			return fmt.Errorf("expected no retention filters on application %s, got %d", id, n)
		}
		return nil
	}
}

func testAccCheckDatadogRUMApplicationConfig(uniq string) string {
	return fmt.Sprintf(`
  resource "datadog_rum_application" "some_app" {
    name = "%s"
    type = "browser"
  }
    `, uniq)
}

// rumTestApplicationResourceName is the application rumTestApplicationConfig declares.
const rumTestApplicationResourceName = "datadog_rum_application.testing_rum_application"

// rumTestApplicationConfig declares a RUM application for tests of resources scoped to one.
// Each test creates its own rather than pointing at a fixed application ID, so a test neither
// depends on that application still existing nor sees what other tests and runs left on it.
func rumTestApplicationConfig(name string, createDefaultRetentionFilters bool) string {
	return fmt.Sprintf(`
  resource "datadog_rum_application" "testing_rum_application" {
    name                             = %q
    type                             = "browser"
    create_default_retention_filters = %t
  }
    `, name, createDefaultRetentionFilters)
}

func testAccCheckDatadogRUMApplicationProductScalesConfig(uniq string, rumEventState string, analyticsRetentionState string) string {
	return fmt.Sprintf(`
  resource "datadog_rum_application" "product_scales_app" {
    name                              = "%s"
    type                              = "browser"
    rum_event_processing_state        = "%s"
    product_analytics_retention_state = "%s"
  }
    `, uniq, rumEventState, analyticsRetentionState)
}

func testAccCheckDatadogRUMApplicationExists(accProvider *fwprovider.FrameworkProvider, resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		for _, r := range s.RootModule().Resources {
			id, err := uuid.Parse(r.Primary.ID)
			if err != nil {
				return err
			}
			if _, httpresp, err := apiInstances.GetRumApiV2().GetRUMApplication(auth, id); err != nil {
				return utils.TranslateClientError(err, httpresp, "error checking rum application existence")
			}
		}
		return nil
	}
}

func testAccCheckDatadogRUMApplicationDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		apps, _, err := apiInstances.GetRumApiV2().GetRUMApplications(auth)
		if err != nil {
			return fmt.Errorf("failed to get rum applications")
		}

		for _, r := range s.RootModule().Resources {
			id := r.Primary.ID

			// It is still possible to retrieve a rum application using the application id after it is "deleted",
			// so we just check that it is removed from the list of all rum applications
			for _, app := range apps.Data {
				if app.Attributes.ApplicationId.String() == id {
					return fmt.Errorf("rum application with id %s still exists", id)
				}
			}
		}

		return nil
	}
}
