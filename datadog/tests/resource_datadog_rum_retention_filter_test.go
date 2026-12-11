package test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestAccRumRetentionFilterImport(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_rum_retention_filter.testing_rum_retention_filter_for_import"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckDatadogRumRetentionFilterDestroy(providers.frameworkProvider),
			testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				Config: minimalDatadogRumRetentionFilterForImport(uniqueEntityName(ctx, t)),
			},
			{
				ResourceName: resourceName,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					resources := state.RootModule().Resources
					resourceState := resources[resourceName]
					return resourceState.Primary.Attributes["application_id"] + ":" + resourceState.Primary.Attributes["id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccRumRetentionFilterDecimalSampleRate(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckDatadogRumRetentionFilterDestroy(providers.frameworkProvider),
			testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				Config: withDecimalSampleRateDatadogRumRetentionFilter(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRumRetentionFilterExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrPair(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "application_id", rumTestApplicationResourceName, "id"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "name", name),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "event_type", "session"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "sample_rate", "50.5"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "query", "custom_query"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "enabled", "true"),
				),
			},
		},
	})
}

func TestAccRumRetentionFilterAttributes(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name1 := uniqueEntityName(ctx, t)
	name2 := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckDatadogRumRetentionFilterDestroy(providers.frameworkProvider),
			testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				Config: minimalDatadogRumRetentionFilter(name1),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRumRetentionFilterExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrPair(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "application_id", rumTestApplicationResourceName, "id"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "name", name1),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "event_type", "session"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "sample_rate", "25"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "query", ""),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "enabled", "true"),
				),
			},
			{
				Config: fullDatadogRumRetentionFilter(name1),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRumRetentionFilterExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrPair(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "application_id", rumTestApplicationResourceName, "id"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "name", name1),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "event_type", "action"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "sample_rate", "50"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "query", "custom_query_1"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "enabled", "false"),
				),
			},
			{
				Config: withQueryDatadogRumRetentionFilter(name2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRumRetentionFilterExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrPair(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "application_id", rumTestApplicationResourceName, "id"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "name", name2),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "event_type", "view"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "sample_rate", "75"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "query", "custom_query_2"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "enabled", "true"),
				),
			},

			{
				Config: withEnabledDatadogRumRetentionFilter(name2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRumRetentionFilterExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrPair(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "application_id", rumTestApplicationResourceName, "id"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "name", name2),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "event_type", "session"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "sample_rate", "100"),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "query", ""),
					resource.TestCheckResourceAttr(
						"datadog_rum_retention_filter.testing_rum_retention_filter", "enabled", "false"),
				),
			},
		},
	})
}

func TestAccRumRetentionFilterCrossProductSampling(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)
	resourceName := "datadog_rum_retention_filter.testing_rum_retention_filter"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckDatadogRumRetentionFilterDestroy(providers.frameworkProvider),
			testAccCheckDatadogRUMApplicationDestroy(providers.frameworkProvider),
		),
		Steps: []resource.TestStep{
			{
				// Only trace_enabled: trace_sample_rate keeps the API default, and the replay settings keep theirs.
				Config: crossProductSamplingDatadogRumRetentionFilter(name, 25, `cross_product_sampling = {
					trace_enabled = true
				}`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogRumRetentionFilterExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.trace_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.trace_sample_rate", "100"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.session_replay_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.session_replay_sample_rate", "100"),
				),
			},
			{
				Config: crossProductSamplingDatadogRumRetentionFilter(name, 25, `cross_product_sampling = {
					trace_enabled     = false
					trace_sample_rate = 33.33
				}`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.trace_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.trace_sample_rate", "33.33"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.session_replay_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.session_replay_sample_rate", "100"),
				),
			},
			{
				// Omitting the block leaves the live settings untouched, so the plan must be empty.
				Config:   crossProductSamplingDatadogRumRetentionFilter(name, 25, ""),
				PlanOnly: true,
			},
			{
				// An update with the block omitted must not send cross_product_sampling.
				Config: crossProductSamplingDatadogRumRetentionFilter(name, 30, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "sample_rate", "30"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.trace_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "cross_product_sampling.trace_sample_rate", "33.33"),
				),
			},
			{
				ResourceName: resourceName,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					resources := state.RootModule().Resources
					return resources[resourceName].Primary.Attributes["application_id"] + ":" + resources[resourceName].Primary.Attributes["id"], nil
				},
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func crossProductSamplingDatadogRumRetentionFilter(name string, sampleRate int, crossProductSampling string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "session"
		sample_rate = %d
		%s
	}
	`, name, sampleRate, crossProductSampling)
}

func minimalDatadogRumRetentionFilterForImport(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter_for_import" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "session"
		sample_rate = 25
	}
	`, name)
}

func minimalDatadogRumRetentionFilter(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "session"
		sample_rate = 25
	}
	`, name)
}

func fullDatadogRumRetentionFilter(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "action"
		sample_rate = 50
		query = "custom_query_1"
		enabled = false
	}
	`, name)
}

func withQueryDatadogRumRetentionFilter(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "view"
		sample_rate = 75
		query = "custom_query_2"
	}
	`, name)
}

func withEnabledDatadogRumRetentionFilter(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "session"
		sample_rate = 100
		enabled = false
	}

	`, name)
}

func withDecimalSampleRateDatadogRumRetentionFilter(name string) string {
	return rumTestApplicationConfig(name, false) + fmt.Sprintf(`
	resource "datadog_rum_retention_filter" "testing_rum_retention_filter" {
		application_id = datadog_rum_application.testing_rum_application.id
		name = %q
	    event_type = "session"
		sample_rate = 50.5
		query = "custom_query"
		enabled = true
	}
	`, name)
}

func testAccCheckDatadogRumRetentionFilterDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := RumRetentionFilterDestroyHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func RumRetentionFilterDestroyHelper(auth context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	err := utils.Retry(2, 5, func() error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_rum_retention_filter" {
				continue
			}

			_, httpResp, err := apiInstances.GetRumRetentionFiltersApiV2().GetRetentionFilter(auth, uuid.MustParse(r.Primary.Attributes["application_id"]), r.Primary.ID)
			if err != nil {
				if httpResp != nil && httpResp.StatusCode == 404 {
					return nil
				}

				return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving RumRetentionFilter %s", err)}
			}
			return &utils.RetryableError{Prob: "RumRetentionFilter still exists"}
		}
		return nil
	})
	return err
}

func testAccCheckDatadogRumRetentionFilterExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		if err := rumRetentionFilterExistsHelper(auth, s, apiInstances); err != nil {
			return err
		}
		return nil
	}
}

func rumRetentionFilterExistsHelper(auth context.Context, s *terraform.State, apiInstances *utils.ApiInstances) error {
	for _, r := range s.RootModule().Resources {
		if r.Type != "datadog_rum_retention_filter" {
			continue
		}

		res, httpResp, err := apiInstances.GetRumRetentionFiltersApiV2().GetRetentionFilter(auth, uuid.MustParse(r.Primary.Attributes["application_id"]), r.Primary.ID)
		if err != nil {
			return utils.TranslateClientError(err, httpResp, "error retrieving RumRetentionFilter")
		}

		// Check source is terraform for retention filter created through terraform
		meta, ok := res.Data.GetMetaOk()
		if !ok {
			return errors.New("'meta' must exist in `data`")
		}

		source, ok := meta.GetSourceOk()
		if !ok {
			return errors.New("'source' must exist in 'meta'")
		}

		if *source != datadogV2.RUMRETENTIONFILTERMETASOURCE_TERRAFORM {
			return errors.New("'source' must be 'terraform'")
		}
	}
	return nil
}
