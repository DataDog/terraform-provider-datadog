package test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

//go:embed resource_datadog_on_call_escalation_policy_test.tf
var OnCallEscalationPolicyTest string

func TestAccOnCallEscalationPolicyCreateAndUpdate(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := strings.ToLower(uniqueEntityName(ctx, t))
	userEmail := strings.ToLower(uniqueEntityName(ctx, t)) + "@example.com"
	namePrefix := "team-" + uniq
	handlePrefix := "team-" + uniq

	createConfig := func() string {
		return strings.NewReplacer(
			"USER_EMAIL", userEmail,
			"POLICY_NAME", uniq,
			"UNIQ", uniq,
			"TEAM_HANDLE", handlePrefix,
			"TEAM_NAME", namePrefix,
		).Replace(OnCallEscalationPolicyTest)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogOnCallEscalationPolicyDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: createConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogOnCallEscalationPolicyExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(
						"datadog_on_call_escalation_policy.policy_test", "step.1.target.0.position", "next"),
				),
			},
		},
	})
}

func testAccCheckDatadogOnCallEscalationPolicyExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		for _, r := range s.RootModule().Resources {
			if r.Type != "resource_datadog_on_call_escalation_policy" {
				continue
			}
			id := r.Primary.ID

			_, httpResp, err := apiInstances.GetOnCallApiV2().GetOnCallEscalationPolicy(auth, id)
			if err != nil {
				return utils.TranslateClientError(err, httpResp, "error retrieving OnCallEscalationPolicy")
			}

			if httpResp.StatusCode == 404 {
				return errors.New("OnCallEscalationPolicy does not exist")
			}
		}
		return nil
	}
}

func testAccCheckDatadogOnCallEscalationPolicyDestroy(accProvider *fwprovider.FrameworkProvider) func(*terraform.State) error {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		return utils.Retry(2, 10, func() error {
			for _, r := range s.RootModule().Resources {
				if r.Type != "resource_datadog_on_call_escalation_policy" {
					continue
				}
				id := r.Primary.ID

				_, httpResp, err := apiInstances.GetOnCallApiV2().GetOnCallEscalationPolicy(auth, id)
				if err != nil {
					if httpResp != nil && httpResp.StatusCode == 404 {
						return nil
					}
					return &utils.RetryableError{Prob: fmt.Sprintf("error retrieving OnCallEscalationPolicy %s", err)}
				}
				return &utils.RetryableError{Prob: "OnCallEscalationPolicy still exists"}
			}
			return nil
		})
	}
}

// Agent targets require a preview-enabled sandbox. Opt in explicitly so ordinary
// cassette playback is unchanged.
func TestAccOnCallEscalationPolicyAgent(t *testing.T) {
	if os.Getenv("DD_TEST_ON_CALL_AGENT_TARGET") != "true" {
		t.Skip("set DD_TEST_ON_CALL_AGENT_TARGET=true for a preview-enabled sandbox")
	}
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	name := strings.ToLower(uniqueEntityName(ctx, t))
	config := func(retries int) string {
		return fmt.Sprintf(`resource "datadog_user" "agent_policy" {
 email = %q
}
resource "datadog_on_call_escalation_policy" "agent" {
 name = %q
 retries = %d
 step {
  escalate_after_seconds = 60
  target {
   agent = {}
  }
 }
 step {
  escalate_after_seconds = 60
  target {
   user = datadog_user.agent_policy.id
  }
 }
}`, name+"@example.com", name, retries)
	}
	const resourceName = "datadog_on_call_escalation_policy.agent"
	var agentID string
	check := func(retries string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttrWith(resourceName, "step.0.target.0.agent.id", func(value string) error {
				if value == "" {
					return errors.New("agent target ID is empty")
				}
				if agentID != "" && agentID != value {
					return errors.New("agent target ID changed after update")
				}
				agentID = value
				return nil
			}),
			resource.TestCheckResourceAttr(resourceName, "step.0.target.0.agent.display_name", "Bits Investigation"),
			resource.TestCheckResourceAttr(resourceName, "retries", retries),
		)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy: func(s *terraform.State) error {
			policy, ok := s.RootModule().Resources[resourceName]
			if !ok {
				return nil
			}
			_, response, err := providers.frameworkProvider.DatadogApiInstances.GetOnCallApiV2().GetOnCallEscalationPolicy(providers.frameworkProvider.Auth, policy.Primary.ID)
			if response != nil && response.StatusCode == 404 {
				return nil
			}
			if err != nil {
				return err
			}
			return errors.New("agent escalation policy still exists")
		},
		Steps: []resource.TestStep{
			{Config: config(0), Check: check("0")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
			{Config: config(1), Check: check("1")},
			{ResourceName: resourceName, ImportState: true, ImportStateVerify: true},
		},
	})
}
