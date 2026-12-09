package fwprovider

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure   = &datadogSecurityAnalystOutreachPolicyResource{}
	_ resource.ResourceWithImportState = &datadogSecurityAnalystOutreachPolicyResource{}
)

// securityAnalystOutreachPolicyID is the fixed singleton identifier for the organization's user outreach policy.
const securityAnalystOutreachPolicyID = "outreach_policy"

type datadogSecurityAnalystOutreachPolicyResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type datadogSecurityAnalystOutreachPolicyModel struct {
	ID             types.String `tfsdk:"id"`
	Mode           types.String `tfsdk:"mode"`
	AllowedDomains types.Set    `tfsdk:"allowed_domains"`
	EnabledRules   types.Set    `tfsdk:"enabled_rules"`
}

func NewDatadogSecurityAnalystOutreachPolicyResource() resource.Resource {
	return &datadogSecurityAnalystOutreachPolicyResource{}
}

func (r *datadogSecurityAnalystOutreachPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *datadogSecurityAnalystOutreachPolicyResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_outreach_policy"
}

func (r *datadogSecurityAnalystOutreachPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages the organization's Bits Security Analyst user outreach policy, including outreach mode, allowed email domains, and per-rule automated outreach enablement. " +
			"This API is in preview. An organization has a single outreach policy, so declare this resource at most once per organization. " +
			"Deleting the resource removes it from Terraform state and leaves the policy unchanged.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Always `outreach_policy`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"mode": schema.StringAttribute{
				Description: "The organization's outreach mode. `off` disables user outreach. `manual` only sends outreach an analyst triggers. `automated` auto-sends automated interviews for enabled rules to users whose email domain is allowed.",
				Required:    true,
				Validators: []validator.String{
					validators.NewEnumValidator[validator.String](datadogV2.NewSecurityAgentOutreachModeFromValue),
				},
			},
			"allowed_domains": schema.SetAttribute{
				Description: "Lowercase email domains user outreach can be sent to (at most 20). When unset, Terraform leaves the current allowed domains unchanged. Set to `[]` to remove all allowed domains.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(`^[^A-Z\s]+$`), "must be a lowercase email domain")),
				},
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"enabled_rules": schema.SetAttribute{
				Description: "Detection rule IDs for which automated user outreach is enabled when `mode` is `automated`. When unset, Terraform leaves per-rule settings unchanged. Set to `[]` to disable automated outreach for all rules.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *datadogSecurityAnalystOutreachPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	if request.ID != securityAnalystOutreachPolicyID {
		response.Diagnostics.AddError("invalid import ID", `the Bits Security Analyst outreach policy import ID must be "outreach_policy"`)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *datadogSecurityAnalystOutreachPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state datadogSecurityAnalystOutreachPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.GetSecurityAgentOutreachPolicy(r.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security_analyst_outreach_policy"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	response.Diagnostics.Append(updateSecurityAnalystOutreachPolicyState(ctx, &state, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystOutreachPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	r.reconcile(ctx, request.Config, request.Plan, &response.State, &response.Diagnostics)
}

func (r *datadogSecurityAnalystOutreachPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	r.reconcile(ctx, request.Config, request.Plan, &response.State, &response.Diagnostics)
}

// Delete removes the resource from Terraform state without modifying the organization's outreach policy.
func (r *datadogSecurityAnalystOutreachPolicyResource) Delete(_ context.Context, _ resource.DeleteRequest, response *resource.DeleteResponse) {
	response.Diagnostics.AddWarning(
		"Bits Security Analyst outreach policy left unchanged",
		"The resource was removed from Terraform state. The organization's user outreach policy keeps its current values.",
	)
}

type securityAnalystOutreachPolicyGetter interface {
	Get(ctx context.Context, target interface{}) diag.Diagnostics
}

type securityAnalystOutreachPolicySetter interface {
	Set(ctx context.Context, value interface{}) diag.Diagnostics
}

func (r *datadogSecurityAnalystOutreachPolicyResource) reconcile(
	ctx context.Context,
	config, plan securityAnalystOutreachPolicyGetter,
	target securityAnalystOutreachPolicySetter,
	diags *diag.Diagnostics,
) {
	var configured, state datadogSecurityAnalystOutreachPolicyModel
	diags.Append(config.Get(ctx, &configured)...)
	diags.Append(plan.Get(ctx, &state)...)
	if diags.HasError() {
		return
	}

	currentResp, _, err := r.Api.GetSecurityAgentOutreachPolicy(r.Auth)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error reading current security_analyst_outreach_policy"))
		return
	}
	if err := utils.CheckForUnparsed(currentResp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return
	}
	currentAttrs := currentResp.Data.GetAttributes()

	desiredMode := datadogV2.SecurityAgentOutreachMode(configured.Mode.ValueString())
	updateMode := func() bool {
		if currentAttrs.GetMode() == desiredMode {
			return true
		}
		modeAttrs := datadogV2.NewSecurityAgentOutreachModeAttributes(desiredMode)
		modeData := datadogV2.NewSecurityAgentOutreachModeUpdateData(*modeAttrs, datadogV2.SECURITYAGENTOUTREACHPOLICYTYPE_OUTREACH_POLICY)
		modeReq := datadogV2.NewSecurityAgentOutreachModeUpdateRequest(*modeData)
		if _, _, err := r.Api.UpdateSecurityAgentOutreachMode(r.Auth, *modeReq); err != nil {
			diags.Append(utils.FrameworkErrorDiag(err, "error updating security_analyst_outreach_policy mode"))
			return false
		}
		return true
	}

	// Switching to automated starts sending outreach, so do it only after domains and rules match the config.
	modeLast := desiredMode == datadogV2.SECURITYAGENTOUTREACHMODE_AUTOMATED
	if !modeLast && !updateMode() {
		return
	}

	// Reconcile allowed_domains only when explicitly configured.
	if !configured.AllowedDomains.IsNull() && !configured.AllowedDomains.IsUnknown() {
		var desiredList []string
		diags.Append(configured.AllowedDomains.ElementsAs(ctx, &desiredList, false)...)
		if diags.HasError() {
			return
		}

		desiredSet := make(map[string]struct{}, len(desiredList))
		for _, d := range desiredList {
			desiredSet[strings.ToLower(strings.TrimSpace(d))] = struct{}{}
		}
		currentSet := make(map[string]struct{}, len(currentAttrs.GetAllowedDomains()))
		for _, d := range currentAttrs.GetAllowedDomains() {
			currentSet[strings.ToLower(strings.TrimSpace(d))] = struct{}{}
		}

		var toRemove []string
		for d := range currentSet {
			if _, ok := desiredSet[d]; !ok {
				toRemove = append(toRemove, d)
			}
		}
		slices.Sort(toRemove)

		var toAdd []string
		for d := range desiredSet {
			if _, ok := currentSet[d]; !ok {
				toAdd = append(toAdd, d)
			}
		}
		slices.Sort(toAdd)

		// Remove stale domains before adding new ones to stay within the 20-domain cap during swaps.
		for _, domain := range toRemove {
			if _, _, err := r.Api.RemoveSecurityAgentOutreachPolicyDomain(r.Auth, domain); err != nil {
				diags.Append(utils.FrameworkErrorDiag(err, "error removing allowed domain from security_analyst_outreach_policy"))
				return
			}
		}
		for _, domain := range toAdd {
			addAttrs := datadogV2.NewSecurityAgentOutreachDomainAddRequestDataAttributes(domain)
			addData := datadogV2.NewSecurityAgentOutreachDomainAddRequestData(*addAttrs, datadogV2.SECURITYAGENTOUTREACHDOMAINADDTYPE_OUTREACH_POLICY_DOMAIN_ADD)
			addReq := datadogV2.NewSecurityAgentOutreachDomainAddRequest(*addData)
			if _, _, err := r.Api.AddSecurityAgentOutreachPolicyDomain(r.Auth, *addReq); err != nil {
				diags.Append(utils.FrameworkErrorDiag(err, "error adding allowed domain to security_analyst_outreach_policy"))
				return
			}
		}
	}

	// Reconcile enabled_rules only when explicitly configured.
	if !configured.EnabledRules.IsNull() && !configured.EnabledRules.IsUnknown() {
		var desiredRules []string
		diags.Append(configured.EnabledRules.ElementsAs(ctx, &desiredRules, false)...)
		if diags.HasError() {
			return
		}

		desiredSet := make(map[string]struct{}, len(desiredRules))
		for _, id := range desiredRules {
			desiredSet[id] = struct{}{}
		}
		currentEnabled := make(map[string]struct{})
		for _, rule := range currentAttrs.GetRules() {
			if rule.GetIsEnabled() {
				currentEnabled[rule.GetRuleId()] = struct{}{}
			}
		}

		var updates []datadogV2.SecurityAgentOutreachRuleUpdate
		var toEnable []string
		for id := range desiredSet {
			if _, ok := currentEnabled[id]; !ok {
				toEnable = append(toEnable, id)
			}
		}
		slices.Sort(toEnable)
		for _, id := range toEnable {
			updates = append(updates, *datadogV2.NewSecurityAgentOutreachRuleUpdate(true, id))
		}

		var toDisable []string
		for id := range currentEnabled {
			if _, ok := desiredSet[id]; !ok {
				toDisable = append(toDisable, id)
			}
		}
		slices.Sort(toDisable)
		for _, id := range toDisable {
			updates = append(updates, *datadogV2.NewSecurityAgentOutreachRuleUpdate(false, id))
		}

		if len(updates) > 0 {
			rulesAttrs := datadogV2.NewSecurityAgentOutreachRulesUpdateAttributes(updates)
			rulesData := datadogV2.NewSecurityAgentOutreachRulesUpdateRequestData(*rulesAttrs, datadogV2.SECURITYAGENTOUTREACHRULESUPDATETYPE_OUTREACH_POLICY_RULES_UPDATE)
			rulesReq := datadogV2.NewSecurityAgentOutreachRulesUpdateRequest(*rulesData)
			if _, _, err := r.Api.UpdateSecurityAgentOutreachPolicyRules(r.Auth, *rulesReq); err != nil {
				diags.Append(utils.FrameworkErrorDiag(err, "error updating rules on security_analyst_outreach_policy"))
				return
			}
		}
	}

	if modeLast && !updateMode() {
		return
	}

	// Re-read authoritative state from the server.
	finalResp, _, err := r.Api.GetSecurityAgentOutreachPolicy(r.Auth)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error reading security_analyst_outreach_policy after update"))
		return
	}
	if err := utils.CheckForUnparsed(finalResp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return
	}

	diags.Append(updateSecurityAnalystOutreachPolicyState(ctx, &state, &finalResp)...)
	diags.Append(target.Set(ctx, &state)...)
}

func updateSecurityAnalystOutreachPolicyState(ctx context.Context, state *datadogSecurityAnalystOutreachPolicyModel, resp *datadogV2.SecurityAgentOutreachPolicyResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	attrs := resp.Data.GetAttributes()

	state.ID = types.StringValue(securityAnalystOutreachPolicyID)
	state.Mode = types.StringValue(string(attrs.GetMode()))

	domains := attrs.GetAllowedDomains()
	if domains == nil {
		domains = []string{}
	}
	domainsSet, d := types.SetValueFrom(ctx, types.StringType, domains)
	diags.Append(d...)
	state.AllowedDomains = domainsSet

	enabledRules := make([]string, 0)
	for _, rule := range attrs.GetRules() {
		if rule.GetIsEnabled() {
			enabledRules = append(enabledRules, rule.GetRuleId())
		}
	}
	rulesSet, d := types.SetValueFrom(ctx, types.StringType, enabledRules)
	diags.Append(d...)
	state.EnabledRules = rulesSet

	return diags
}
