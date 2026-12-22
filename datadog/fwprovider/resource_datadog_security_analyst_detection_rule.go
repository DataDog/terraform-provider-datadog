package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &securityAnalystDetectionRuleResource{}
	_ resource.ResourceWithImportState = &securityAnalystDetectionRuleResource{}
)

type securityAnalystDetectionRuleResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type securityAnalystDetectionRuleModel struct {
	ID         types.String `tfsdk:"id"`
	RuleId     types.String `tfsdk:"rule_id"`
	Enabled    types.Bool   `tfsdk:"enabled"`
	Eligible   types.Bool   `tfsdk:"eligible"`
	Name       types.String `tfsdk:"name"`
	Severities types.List   `tfsdk:"severities"`
	Sources    types.List   `tfsdk:"sources"`
}

func NewSecurityAnalystDetectionRuleResource() resource.Resource {
	return &securityAnalystDetectionRuleResource{}
}

func (r *securityAnalystDetectionRuleResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *securityAnalystDetectionRuleResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_detection_rule"
}

func (r *securityAnalystDetectionRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Bits Security Analyst detection rule resource. " +
			"It turns Bits Security Analyst investigations on or off for one detection rule, as the Rules section of the Bits Security Analyst settings does. " +
			"The rule itself is not created or deleted: manage it with `datadog_security_monitoring_rule` or `datadog_security_monitoring_default_rule`. " +
			"Destroying the resource turns Bits Security Analyst off for the rule. " +
			"Not available in the US1-FED and US2-FED sites.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the detection rule.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"rule_id": schema.StringAttribute{
				Description: "The ID of the detection rule, as the Detection Rules API returns it.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether Bits Security Analyst investigates the rule's signals. It can be set to `true` only when `eligible` is `true`. " +
					"When Datadog has turned Bits Security Analyst on for a rule's whole source, a rule with no stored setting can still be investigated: set it to `false` to be sure it is not.",
				Required: true,
			},
			"eligible": schema.BoolAttribute{
				Description: "Whether Bits Security Analyst can investigate the rule's signals.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "The name of the detection rule.",
				Computed:    true,
			},
			"severities": schema.ListAttribute{
				Description: "The distinct severities of the rule's cases, in the order of the cases.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"sources": schema.ListAttribute{
				Description: "The log sources the rule applies to.",
				Computed:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func (r *securityAnalystDetectionRuleResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *securityAnalystDetectionRuleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state securityAnalystDetectionRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, httpResp, err := r.Api.GetSecurityAgentDetectionRule(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security analyst detection rule"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	response.Diagnostics.Append(updateSecurityAnalystDetectionRuleState(ctx, &state, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystDetectionRuleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state securityAnalystDetectionRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(ctx, &state, state.RuleId.ValueString(), state.Enabled.ValueBool())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystDetectionRuleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state securityAnalystDetectionRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(ctx, &state, state.RuleId.ValueString(), state.Enabled.ValueBool())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystDetectionRuleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state securityAnalystDetectionRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	ruleID := state.ID.ValueString()
	_, httpResp, err := r.Api.UpdateSecurityAgentDetectionRule(r.Auth, ruleID, newSecurityAnalystDetectionRuleUpdateRequest(ruleID, false))
	if err != nil && (httpResp == nil || httpResp.StatusCode != 404) {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error turning off security analyst detection rule"))
	}
}

func (r *securityAnalystDetectionRuleResource) write(ctx context.Context, state *securityAnalystDetectionRuleModel, ruleID string, enabled bool) diag.Diagnostics {
	var diags diag.Diagnostics

	resp, _, err := r.Api.UpdateSecurityAgentDetectionRule(r.Auth, ruleID, newSecurityAnalystDetectionRuleUpdateRequest(ruleID, enabled))
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error writing security analyst detection rule"))
		return diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return diags
	}

	diags.Append(updateSecurityAnalystDetectionRuleState(ctx, state, &resp)...)
	return diags
}

func newSecurityAnalystDetectionRuleUpdateRequest(ruleID string, enabled bool) datadogV2.SecurityAgentDetectionRuleUpdateRequest {
	attributes := datadogV2.NewSecurityAgentDetectionRuleUpdateAttributes(enabled)
	data := datadogV2.NewSecurityAgentDetectionRuleUpdateData(*attributes, ruleID, datadogV2.SECURITYAGENTDETECTIONRULETYPE_SECURITY_AGENT_DETECTION_RULE)
	return *datadogV2.NewSecurityAgentDetectionRuleUpdateRequest(*data)
}

func updateSecurityAnalystDetectionRuleState(ctx context.Context, state *securityAnalystDetectionRuleModel, resp *datadogV2.SecurityAgentDetectionRuleResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	data := resp.GetData()
	attributes := data.GetAttributes()
	state.ID = types.StringValue(data.GetId())
	state.RuleId = types.StringValue(data.GetId())
	state.Enabled = types.BoolValue(attributes.GetEnabled())
	state.Eligible = types.BoolValue(attributes.GetEligible())
	state.Name = types.StringValue(attributes.GetName())
	var d diag.Diagnostics
	state.Severities, d = types.ListValueFrom(ctx, types.StringType, attributes.GetSeverities())
	diags.Append(d...)
	state.Sources, d = types.ListValueFrom(ctx, types.StringType, attributes.GetSources())
	diags.Append(d...)
	return diags
}
