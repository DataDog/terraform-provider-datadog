package test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"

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

// rumTestApplication is a RUM application with a fixed ID in the test org, for tests of
// resources scoped to an application (retention filters, operations). Every application
// creation mints a client token that deleting the application only revokes, and revoked
// tokens are never purged, so these tests share long-lived applications rather than
// creating one per test. testAccPreCheckRumTestApplication creates them on first use.
type rumTestApplication struct {
	id                            string
	name                          string
	createDefaultRetentionFilters bool
}

var (
	// rumSharedTestApplication keeps its default retention filters, which the data source test reads.
	rumSharedTestApplication = rumTestApplication{
		id:                            "ef8d5705-938c-442a-8947-c7f4a625efec",
		name:                          "Terraform provider acceptance tests",
		createDefaultRetentionFilters: true,
	}
	// rumRetentionFiltersOrderTestApplication is only used by the retention filters order
	// tests, which reorder every filter of the application: filters that tests running in
	// parallel add to the shared application would race with that.
	rumRetentionFiltersOrderTestApplication = rumTestApplication{
		id:   "79c5b5e0-f0cd-4e27-ad31-70fb5de3e3db",
		name: "Terraform provider acceptance tests - retention filters order",
	}
)

// testAccPreCheckRumTestApplication runs testAccPreCheck, then creates app if it doesn't exist yet.
// The calls go through a client outside the recorder: replays never make them, and recording a
// creation on one run and a lookup on the next would make cassettes depend on the org's history.
func testAccPreCheckRumTestApplication(t *testing.T, app rumTestApplication) {
	t.Helper()
	testAccPreCheck(t)
	if isReplaying() {
		return
	}

	ctx, client := newSweepAPIClient(t)
	if client == nil {
		t.Fatalf("could not build an API client to create RUM test application %s", app.id)
	}
	api := datadogV2.NewRUMApi(client)

	// Look the application up before creating it, so runs after the first never send a creation
	// request, which mints a client token unless the API rejects the ID first.
	existing, httpResp, err := api.GetRUMApplication(ctx, uuid.MustParse(app.id))
	switch {
	case err == nil:
		existingData := existing.GetData()
		if _, deleted := existingData.Attributes.GetDisabledAtOk(); deleted {
			// Deleting an application only disables it, and its ID stays taken.
			t.Fatalf("RUM test application %s was deleted and its ID can't be reused: replace it with a new UUID", app.id)
		}
	case httpResp != nil && httpResp.StatusCode == http.StatusNotFound:
		createRumTestApplication(ctx, t, api, app)
	default:
		t.Fatalf("failed to get RUM test application %s: %v", app.id, err)
	}
}

func createRumTestApplication(ctx context.Context, t *testing.T, api *datadogV2.RUMApi, app rumTestApplication) {
	t.Helper()
	attributes := datadogV2.NewRUMApplicationCreateAttributes(app.name)
	attributes.SetType(datadogV2.RUMAPPLICATIONPLATFORMTYPE_BROWSER)
	attributes.SetCreateDefaultRetentionFilters(app.createDefaultRetentionFilters)
	data := datadogV2.NewRUMApplicationCreate(*attributes, datadogV2.RUMAPPLICATIONCREATETYPE_RUM_APPLICATION_CREATE)
	// The API only accepts a client-chosen ID in synthetic test orgs, which the test org is.
	data.AdditionalProperties = map[string]interface{}{"id": app.id}

	resp, httpResp, err := api.CreateRUMApplication(ctx, *datadogV2.NewRUMApplicationCreateRequest(*data))
	if httpResp != nil && httpResp.StatusCode == http.StatusConflict {
		// A test running in parallel created it between the lookup and this request.
		return
	}
	if err != nil {
		t.Fatalf("failed to create RUM test application %s: %v", app.id, err)
	}
	createdApp := resp.GetData()
	if created := createdApp.Attributes.GetApplicationId(); created.String() != app.id {
		// Without this check, an org that ignores the requested ID would gain an application on every run.
		if _, err := api.DeleteRUMApplication(ctx, created); err != nil {
			t.Logf("failed to delete RUM application %s: %v", created, err)
		}
		t.Fatalf("created RUM application %s instead of %s: the org must accept client-chosen application IDs", created, app.id)
	}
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
