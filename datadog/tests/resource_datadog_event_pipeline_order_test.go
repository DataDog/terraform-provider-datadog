package test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccDatadogEventPipelineOrder_Basic creates two test pipelines, puts them at the end of
// the org's pipeline order, swaps them and imports the order.
//
// WARNING: this test rewrites the org-wide event pipeline order. Only run it against a
// dedicated test org. It reads the order before the test and restores it afterwards, but
// any pipeline created or deleted by someone else while it runs makes the order update
// fail, and an interrupted run can leave the order changed.
//
// The test isn't parallel: Go runs non-parallel top-level tests before the parallel ones,
// so pipelines created by the other event pipeline tests can't change the order mid-test.
// It's skipped in live runs (RECORD=none), where CI runs tests in separate processes and
// several PRs share the test org, so other runs create pipelines mid-test. It runs when
// recording and in replay.
func TestAccDatadogEventPipelineOrder_Basic(t *testing.T) {
	if !isRecording() && !isReplaying() {
		t.Skip("rewrites the org-wide pipeline order, which concurrent live runs change mid-test; runs only when recording and in replay")
	}
	testAccPreCheck(t)
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_event_pipeline_order.order"

	api := providers.frameworkProvider.DatadogApiInstances.GetEventPipelinesApiV2()
	auth := providers.frameworkProvider.Auth

	// The order must list every pipeline in the org, so the config starts from the current one.
	current, _, err := api.GetEventPipelineOrder(auth)
	if err != nil {
		t.Fatalf("error reading the event pipeline order: %v", err)
	}
	originalIDs := current.Data.Attributes.GetPipelineIds()

	// Restore the original order once the test pipelines are deleted. Cleanups run in reverse
	// order of registration, so this runs before the cassette recorder stops.
	var testIDsMu sync.Mutex
	testIDs := map[string]bool{}
	t.Cleanup(func() {
		testIDsMu.Lock()
		defer testIDsMu.Unlock()
		restoreIDs := make([]string, 0, len(originalIDs))
		for _, id := range originalIDs {
			if !testIDs[id] {
				restoreIDs = append(restoreIDs, id)
			}
		}
		if len(restoreIDs) == 0 {
			return
		}
		body := datadogV2.NewEventPipelineOrderUpdateRequest(*datadogV2.NewEventPipelineOrderUpdateData(
			*datadogV2.NewEventPipelineOrderAttributes(restoreIDs),
			datadogV2.EVENTPIPELINEORDERTYPE_EVENT_PIPELINE_ORDER,
		))
		if _, _, err := api.UpdateEventPipelineOrder(auth, *body); err != nil {
			t.Errorf("error restoring the event pipeline order to %v: %v", restoreIDs, err)
		}
	})
	recordTestPipelineIDs := func(s *terraform.State) error {
		testIDsMu.Lock()
		defer testIDsMu.Unlock()
		for _, r := range s.RootModule().Resources {
			if r.Type == "datadog_event_pipeline" {
				testIDs[r.Primary.ID] = true
			}
		}
		return nil
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		// Deleting the order resource leaves the order unchanged; the original order is
		// restored by the cleanup above.
		CheckDestroy: testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config:           testAccCheckDatadogEventPipelineOrderConfig(uniq, originalIDs, "first", "second"),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					recordTestPipelineIDs,
					resource.TestCheckResourceAttr(resourceName, "name", uniq),
					resource.TestCheckResourceAttr(resourceName, "id", uniq),
					resource.TestCheckResourceAttr(resourceName, "pipelines.#", fmt.Sprint(len(originalIDs)+2)),
					resource.TestCheckResourceAttrPair(resourceName, fmt.Sprintf("pipelines.%d", len(originalIDs)), "datadog_event_pipeline.first", "id"),
					resource.TestCheckResourceAttrPair(resourceName, fmt.Sprintf("pipelines.%d", len(originalIDs)+1), "datadog_event_pipeline.second", "id"),
				),
			},
			{
				Config: testAccCheckDatadogEventPipelineOrderConfig(uniq, originalIDs, "second", "first"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: eventPipelineEmptyPlanChecks.PostApplyPostRefresh,
				},
				Check: resource.ComposeTestCheckFunc(
					recordTestPipelineIDs,
					resource.TestCheckResourceAttr(resourceName, "pipelines.#", fmt.Sprint(len(originalIDs)+2)),
					resource.TestCheckResourceAttrPair(resourceName, fmt.Sprintf("pipelines.%d", len(originalIDs)), "datadog_event_pipeline.second", "id"),
					resource.TestCheckResourceAttrPair(resourceName, fmt.Sprintf("pipelines.%d", len(originalIDs)+1), "datadog_event_pipeline.first", "id"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     uniq,
				ImportStateVerify: true,
			},
		},
	})
}

// testAccCheckDatadogEventPipelineOrderConfig returns two test pipelines and an order that
// lists existingIDs followed by the pipelines named in tail.
func testAccCheckDatadogEventPipelineOrderConfig(uniq string, existingIDs []string, tail ...string) string {
	quoted := make([]string, 0, len(existingIDs))
	for _, id := range existingIDs {
		quoted = append(quoted, fmt.Sprintf("%q", id))
	}
	refs := make([]string, 0, len(tail))
	for _, name := range tail {
		refs = append(refs, fmt.Sprintf("datadog_event_pipeline.%s.id", name))
	}

	return fmt.Sprintf(`
locals {
	existing_pipeline_ids = [%s]
}

resource "datadog_event_pipeline" "first" {
	name       = "%s-first"
	is_enabled = false
	filter = {
		query = "%s"
	}
}

resource "datadog_event_pipeline" "second" {
	name       = "%s-second"
	is_enabled = false
	filter = {
		query = "%s"
	}
}

resource "datadog_event_pipeline_order" "order" {
	name      = "%s"
	pipelines = concat(local.existing_pipeline_ids, [%s])
}`,
		strings.Join(quoted, ", "),
		uniq, eventPipelineTestNoMatchQuery,
		uniq, eventPipelineTestNoMatchQuery,
		uniq, strings.Join(refs, ", "))
}
