package test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

func TestAccSecurityAnalystOutreachPolicy(t *testing.T) {
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	resourceName := "datadog_security_analyst_outreach_policy.foo"

	api := datadogV2.NewBitsSecurityAnalystApi(providers.frameworkProvider.DatadogApiInstances.HttpClient)
	origResp, _, err := api.GetSecurityAgentOutreachPolicy(providers.frameworkProvider.Auth)
	if err != nil {
		t.Fatalf("failed to read original outreach policy: %v", err)
	}
	origAttrs := origResp.Data.GetAttributes()
	origMode := origAttrs.GetMode()
	origDomains := append([]string(nil), origAttrs.GetAllowedDomains()...)
	origRules := append([]datadogV2.SecurityAgentOutreachRule(nil), origAttrs.GetRules()...)

	var origEnabledRules []string
	for _, r := range origRules {
		if r.GetIsEnabled() {
			origEnabledRules = append(origEnabledRules, r.GetRuleId())
		}
	}
	slices.Sort(origEnabledRules)

	t.Cleanup(func() {
		curResp, _, readErr := api.GetSecurityAgentOutreachPolicy(providers.frameworkProvider.Auth)
		if readErr != nil {
			t.Errorf("failed to read outreach policy for restore: %v", readErr)
			return
		}
		curAttrs := curResp.Data.GetAttributes()

		if curAttrs.GetMode() != origMode {
			modeAttrs := datadogV2.NewSecurityAgentOutreachModeAttributes(origMode)
			modeData := datadogV2.NewSecurityAgentOutreachModeUpdateData(*modeAttrs, datadogV2.SECURITYAGENTOUTREACHPOLICYTYPE_OUTREACH_POLICY)
			if _, _, err := api.UpdateSecurityAgentOutreachMode(providers.frameworkProvider.Auth, *datadogV2.NewSecurityAgentOutreachModeUpdateRequest(*modeData)); err != nil {
				t.Errorf("failed to restore outreach mode: %v", err)
			}
		}

		origDomainSet := make(map[string]struct{}, len(origDomains))
		for _, d := range origDomains {
			origDomainSet[d] = struct{}{}
		}
		curDomainSet := make(map[string]struct{}, len(curAttrs.GetAllowedDomains()))
		for _, d := range curAttrs.GetAllowedDomains() {
			curDomainSet[d] = struct{}{}
			if _, ok := origDomainSet[d]; !ok {
				if _, _, err := api.RemoveSecurityAgentOutreachPolicyDomain(providers.frameworkProvider.Auth, d); err != nil {
					t.Errorf("failed to remove test outreach domain %q: %v", d, err)
				}
			}
		}
		for _, d := range origDomains {
			if _, ok := curDomainSet[d]; !ok {
				addAttrs := datadogV2.NewSecurityAgentOutreachDomainAddRequestDataAttributes(d)
				addData := datadogV2.NewSecurityAgentOutreachDomainAddRequestData(*addAttrs, datadogV2.SECURITYAGENTOUTREACHDOMAINADDTYPE_OUTREACH_POLICY_DOMAIN_ADD)
				if _, _, err := api.AddSecurityAgentOutreachPolicyDomain(providers.frameworkProvider.Auth, *datadogV2.NewSecurityAgentOutreachDomainAddRequest(*addData)); err != nil {
					t.Errorf("failed to restore outreach domain %q: %v", d, err)
				}
			}
		}

		if len(origRules) > 0 {
			updates := make([]datadogV2.SecurityAgentOutreachRuleUpdate, 0, len(origRules))
			for _, r := range origRules {
				updates = append(updates, *datadogV2.NewSecurityAgentOutreachRuleUpdate(r.GetIsEnabled(), r.GetRuleId()))
			}
			rulesAttrs := datadogV2.NewSecurityAgentOutreachRulesUpdateAttributes(updates)
			rulesData := datadogV2.NewSecurityAgentOutreachRulesUpdateRequestData(*rulesAttrs, datadogV2.SECURITYAGENTOUTREACHRULESUPDATETYPE_OUTREACH_POLICY_RULES_UPDATE)
			if _, _, err := api.UpdateSecurityAgentOutreachPolicyRules(providers.frameworkProvider.Auth, *datadogV2.NewSecurityAgentOutreachRulesUpdateRequest(*rulesData)); err != nil {
				t.Errorf("failed to restore outreach rules: %v", err)
			}
		}
	})

	testDomain := strings.ToLower(uniqueEntityName(ctx, t)) + ".example.com"
	domainsWithTest := append(append([]string(nil), origDomains...), testDomain)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckSecurityAnalystOutreachPolicyUnchanged(providers.frameworkProvider, origMode),
		Steps: []resource.TestStep{
			{
				// Leave enabled_rules unset to verify omitted optional attributes remain untouched.
				Config: testAccSecurityAnalystOutreachPolicyConfigDomainsOnly("manual", domainsWithTest),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "id", "outreach_policy"),
					resource.TestCheckResourceAttr(resourceName, "mode", "manual"),
					resource.TestCheckResourceAttr(resourceName, "allowed_domains.#", fmt.Sprintf("%d", len(domainsWithTest))),
					resource.TestCheckTypeSetElemAttr(resourceName, "allowed_domains.*", testDomain),
					resource.TestCheckResourceAttr(resourceName, "enabled_rules.#", fmt.Sprintf("%d", len(origEnabledRules))),
				),
			},
			{
				// Disable every rule and remove the temporary domain.
				Config: testAccSecurityAnalystOutreachPolicyConfigFull("off", origDomains, []string{}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "mode", "off"),
					resource.TestCheckResourceAttr(resourceName, "allowed_domains.#", fmt.Sprintf("%d", len(origDomains))),
					resource.TestCheckResourceAttr(resourceName, "enabled_rules.#", "0"),
				),
			},
			{
				// Restore original mode, domains, and enabled_rules cleanly via Terraform.
				Config: testAccSecurityAnalystOutreachPolicyConfigFull(string(origMode), origDomains, origEnabledRules),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "mode", string(origMode)),
					resource.TestCheckResourceAttr(resourceName, "allowed_domains.#", fmt.Sprintf("%d", len(origDomains))),
					resource.TestCheckResourceAttr(resourceName, "enabled_rules.#", fmt.Sprintf("%d", len(origEnabledRules))),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     "outreach_policy",
				ImportStateVerify: true,
			},
			{
				ResourceName:  resourceName,
				ImportState:   true,
				ImportStateId: "not-outreach-policy",
				ExpectError:   regexp.MustCompile(`must be "outreach_policy"`),
			},
		},
	})
}

func formatHCLStringList(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = fmt.Sprintf("%q", s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func testAccSecurityAnalystOutreachPolicyConfigDomainsOnly(mode string, domains []string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_outreach_policy" "foo" {
  mode            = %q
  allowed_domains = %s
}
`, mode, formatHCLStringList(domains))
}

func testAccSecurityAnalystOutreachPolicyConfigFull(mode string, domains, enabledRules []string) string {
	return fmt.Sprintf(`
resource "datadog_security_analyst_outreach_policy" "foo" {
  mode            = %q
  allowed_domains = %s
  enabled_rules   = %s
}
`, mode, formatHCLStringList(domains), formatHCLStringList(enabledRules))
}

func testAccCheckSecurityAnalystOutreachPolicyUnchanged(accProvider *fwprovider.FrameworkProvider, expectedMode datadogV2.SecurityAgentOutreachMode) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		api := datadogV2.NewBitsSecurityAnalystApi(accProvider.DatadogApiInstances.HttpClient)
		resp, _, err := api.GetSecurityAgentOutreachPolicy(accProvider.Auth)
		if err != nil {
			return fmt.Errorf("error reading outreach policy after destroy: %w", err)
		}
		if got := resp.Data.Attributes.GetMode(); got != expectedMode {
			return fmt.Errorf("outreach policy mode changed on destroy: got %q, want %q", got, expectedMode)
		}
		return nil
	}
}
