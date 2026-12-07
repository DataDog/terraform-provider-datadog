package test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const aiGatewayModelGroupResourceName = "datadog_ai_gateway_model_group.foo"

// TestAccAiGatewayModelGroup uses only name, allow_fast_mode, max_reasoning_level and an empty routing_rule_slugs, so
// it does not depend on model, provider or routing rule IDs that exist only in a given organization.
func TestAccAiGatewayModelGroup(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogAiGatewayModelGroupDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccAiGatewayModelGroupConfig(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogAiGatewayModelGroupExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(aiGatewayModelGroupResourceName, "name", name),
					resource.TestCheckResourceAttr(aiGatewayModelGroupResourceName, "allow_fast_mode", "false"),
					resource.TestCheckResourceAttr(aiGatewayModelGroupResourceName, "max_reasoning_level", "high"),
					resource.TestCheckResourceAttr(aiGatewayModelGroupResourceName, "routing_rule_slugs.#", "0"),
					resource.TestCheckNoResourceAttr(aiGatewayModelGroupResourceName, "model_ids"),
					resource.TestCheckNoResourceAttr(aiGatewayModelGroupResourceName, "provider_ids"),
				),
			},
			{
				Config: testAccAiGatewayModelGroupConfigUpdated(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogAiGatewayModelGroupExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(aiGatewayModelGroupResourceName, "name", name+"-updated"),
					resource.TestCheckResourceAttr(aiGatewayModelGroupResourceName, "allow_fast_mode", "true"),
					resource.TestCheckNoResourceAttr(aiGatewayModelGroupResourceName, "max_reasoning_level"),
					resource.TestCheckNoResourceAttr(aiGatewayModelGroupResourceName, "routing_rule_slugs"),
					testAccCheckDatadogAiGatewayModelGroupCleared(providers.frameworkProvider),
				),
			},
			{
				ResourceName:      aiGatewayModelGroupResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccAiGatewayModelGroupDefault changes the test organization's default model group. Outside replay, cleanup
// restores the group's original settings.
func TestAccAiGatewayModelGroupDefault(t *testing.T) {
	_, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	if !isReplaying() {
		t.Cleanup(restoreAiGatewayDefaultModelGroup(t, providers.frameworkProvider))
	}
	config := func(options string) string {
		return fmt.Sprintf(`
resource "datadog_ai_gateway_model_group" "default" {
  name = "Org-wide access"
  %s
}`, options)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:             config(""),
				ResourceName:       "datadog_ai_gateway_model_group.default",
				ImportState:        true,
				ImportStateId:      "default",
				ImportStatePersist: true,
			},
			{
				Config: config(`allow_fast_mode = false
  max_reasoning_level = "high"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("datadog_ai_gateway_model_group.default", "id", "default"),
					resource.TestCheckResourceAttr("datadog_ai_gateway_model_group.default", "allow_fast_mode", "false"),
					resource.TestCheckResourceAttr("datadog_ai_gateway_model_group.default", "max_reasoning_level", "high"),
				),
			},
			{
				Config: config(""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("datadog_ai_gateway_model_group.default", "allow_fast_mode", "true"),
					resource.TestCheckNoResourceAttr("datadog_ai_gateway_model_group.default", "max_reasoning_level"),
				),
			},
		},
	})
}

type aiGatewayModelGroupSettings struct {
	AllowFastMode     bool
	MaxReasoningLevel *datadogV2.AiGatewayNullableMaxReasoningLevel
	ModelIDs          []int64
	ProviderIDs       []int64
	RoutingRuleSlugs  []string
}

func aiGatewayModelGroupSettingsOf(attributes datadogV2.AiGatewayModelGroupAttributes) aiGatewayModelGroupSettings {
	slugs := []string{}
	for _, rule := range attributes.GetRoutingRules() {
		slugs = append(slugs, rule.GetSlug())
	}
	return aiGatewayModelGroupSettings{
		AllowFastMode:     attributes.GetAllowFastMode(),
		MaxReasoningLevel: attributes.MaxReasoningLevel.Get(),
		ModelIDs:          append([]int64{}, attributes.GetModelIds()...),
		ProviderIDs:       append([]int64{}, attributes.GetProviderIds()...),
		RoutingRuleSlugs:  slugs,
	}
}

// restoreAiGatewayDefaultModelGroup snapshots the default model group now and returns a cleanup that puts those
// settings back.
func restoreAiGatewayDefaultModelGroup(t *testing.T, accProvider *fwprovider.FrameworkProvider) func() {
	resp, _, err := getAiGatewayModelGroup(accProvider, "default")
	if err != nil {
		t.Fatalf("error retrieving the default AI Gateway model group: %s", err)
	}
	data := resp.GetData()
	original := aiGatewayModelGroupSettingsOf(data.GetAttributes())

	return func() {
		resp, _, err := getAiGatewayModelGroup(accProvider, "default")
		if err != nil {
			t.Errorf("cleanup: error retrieving the default AI Gateway model group: %s", err)
			return
		}
		data := resp.GetData()
		current := data.GetAttributes()
		if reflect.DeepEqual(aiGatewayModelGroupSettingsOf(current), original) {
			return
		}

		attributes := datadogV2.NewAiGatewayModelGroupUpdateAttributes()
		attributes.SetAllowFastMode(original.AllowFastMode)
		if original.MaxReasoningLevel == nil {
			attributes.SetMaxReasoningLevelNil()
		} else {
			attributes.SetMaxReasoningLevel(*original.MaxReasoningLevel)
		}
		attributes.SetModelIds(original.ModelIDs)
		attributes.SetProviderIds(original.ProviderIDs)
		attributes.SetRoutingRuleSlugs(original.RoutingRuleSlugs)
		attributes.SetExpectedRevision(current.GetRevision())
		body := datadogV2.NewAiGatewayModelGroupUpdateRequest(*datadogV2.NewAiGatewayModelGroupUpdateData(*attributes, "default", datadogV2.AIGATEWAYMODELGROUPTYPE_MODEL_GROUPS))

		api := datadogV2.NewAIGatewayApi(accProvider.DatadogApiInstances.HttpClient)
		if _, _, err := api.UpdateAiGatewayModelGroup(accProvider.Auth, "default", *body); err != nil {
			t.Errorf("cleanup: error restoring the default AI Gateway model group: %s", err)
		}
	}
}

func testAccAiGatewayModelGroupConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_ai_gateway_model_group" "foo" {
  name                = "%s"
  allow_fast_mode     = false
  max_reasoning_level = "high"
  routing_rule_slugs  = []
}`, name)
}

func testAccAiGatewayModelGroupConfigUpdated(name string) string {
	return fmt.Sprintf(`
resource "datadog_ai_gateway_model_group" "foo" {
  name = "%s-updated"
}`, name)
}

func getAiGatewayModelGroup(accProvider *fwprovider.FrameworkProvider, id string) (datadogV2.AiGatewayModelGroupResponse, int, error) {
	api := datadogV2.NewAIGatewayApi(accProvider.DatadogApiInstances.HttpClient)
	resp, httpResp, err := api.GetAiGatewayModelGroup(accProvider.Auth, id)
	status := 0
	if httpResp != nil {
		status = httpResp.StatusCode
	}
	return resp, status, err
}

func testAccCheckDatadogAiGatewayModelGroupDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		return utils.Retry(2, 5, func() error {
			for _, r := range s.RootModule().Resources {
				if r.Type != "datadog_ai_gateway_model_group" {
					continue
				}
				_, status, err := getAiGatewayModelGroup(accProvider, r.Primary.ID)
				if err != nil {
					if status == 404 {
						continue
					}
					return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving AI Gateway model group: %s", err)}
				}
				return &utils.RetryableError{Prob: "AI Gateway model group still exists"}
			}
			return nil
		})
	}
}

func testAccCheckDatadogAiGatewayModelGroupExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_ai_gateway_model_group" {
				continue
			}
			api := datadogV2.NewAIGatewayApi(accProvider.DatadogApiInstances.HttpClient)
			_, httpResp, err := api.GetAiGatewayModelGroup(accProvider.Auth, r.Primary.ID)
			if err != nil {
				return utils.TranslateClientError(err, httpResp, "error retrieving AI Gateway model group")
			}
		}
		return nil
	}
}

// testAccCheckDatadogAiGatewayModelGroupCleared checks the API, not only state, that removing max_reasoning_level
// cleared it.
func testAccCheckDatadogAiGatewayModelGroupCleared(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_ai_gateway_model_group" {
				continue
			}
			resp, _, err := getAiGatewayModelGroup(accProvider, r.Primary.ID)
			if err != nil {
				return fmt.Errorf("error retrieving AI Gateway model group: %w", err)
			}
			attributes := resp.GetData().Attributes
			if level := attributes.MaxReasoningLevel.Get(); level != nil {
				return fmt.Errorf("max_reasoning_level is %q, want null", *level)
			}
			if slugs := attributes.GetRoutingRules(); len(slugs) > 0 {
				return fmt.Errorf("routing_rules has %d entries, want none", len(slugs))
			}
		}
		return nil
	}
}
