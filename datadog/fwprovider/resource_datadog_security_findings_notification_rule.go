package fwprovider

import (
	"context"
	"fmt"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure      = &securityFindingsNotificationRuleResource{}
	_ resource.ResourceWithImportState    = &securityFindingsNotificationRuleResource{}
	_ resource.ResourceWithValidateConfig = &securityFindingsNotificationRuleResource{}
)

const (
	findingsNotificationRuleRoutingModeManual  = "manual"
	findingsNotificationRuleRoutingModeDynamic = "dynamic"
)

type securityFindingsNotificationRuleResource struct {
	Api  *datadogV2.SecurityMonitoringApi
	Auth context.Context
}

type securityFindingsNotificationRuleModel struct {
	ID          types.String                              `tfsdk:"id"`
	Name        types.String                              `tfsdk:"name"`
	Enabled     types.Bool                                `tfsdk:"enabled"`
	Routing     *findingsNotificationRuleRoutingModel     `tfsdk:"routing"`
	Rule        *findingsNotificationRuleScopeModel       `tfsdk:"rule"`
	Aggregation *findingsNotificationRuleAggregationModel `tfsdk:"aggregation"`
	CreatedAt   types.Int64                               `tfsdk:"created_at"`
	ModifiedAt  types.Int64                               `tfsdk:"modified_at"`
	CreatedBy   types.Object                              `tfsdk:"created_by"`
	ModifiedBy  types.Object                              `tfsdk:"modified_by"`
}

var findingsNotificationRuleUserAttrTypes = map[string]attr.Type{
	"id":   types.StringType,
	"name": types.StringType,
}

type findingsNotificationRuleRoutingModel struct {
	Mode     types.String `tfsdk:"mode"`
	Targets  types.Set    `tfsdk:"targets"`
	Fallback types.String `tfsdk:"fallback"`
}

type findingsNotificationRuleScopeModel struct {
	FindingTypes types.Set    `tfsdk:"finding_types"`
	Query        types.String `tfsdk:"query"`
}

type findingsNotificationRuleAggregationModel struct {
	Window types.Int64 `tfsdk:"window"`
}

func NewSecurityFindingsNotificationRuleResource() resource.Resource {
	return &securityFindingsNotificationRuleResource{}
}

func (r *securityFindingsNotificationRuleResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetSecurityMonitoringApiV2()
	r.Auth = providerData.Auth
}

func (r *securityFindingsNotificationRuleResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_findings_notification_rule"
}

func (r *securityFindingsNotificationRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog security findings notification rule: rules that send notifications when findings match their finding types and query. Signal notification rules stay on datadog_security_notification_rule. This resource is in Preview.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Description: "The name of the notification rule.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 500),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the notification rule is enabled. When `false`, the rule doesn't generate notifications.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"created_at": schema.Int64Attribute{
				Description: "The Unix timestamp in milliseconds (UTC) when the notification rule was created.",
				Computed:    true,
			},
			"modified_at": schema.Int64Attribute{
				Description: "The Unix timestamp in milliseconds (UTC) when the notification rule was last modified.",
				Computed:    true,
			},
			"created_by": schema.SingleNestedAttribute{
				Description: "The user who created the notification rule.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Description: "The user's identifier.",
						Computed:    true,
					},
					"name": schema.StringAttribute{
						Description: "The user's name.",
						Computed:    true,
					},
				},
			},
			"modified_by": schema.SingleNestedAttribute{
				Description: "The user who created or last modified the notification rule.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Description: "The user's identifier.",
						Computed:    true,
					},
					"name": schema.StringAttribute{
						Description: "The user's name.",
						Computed:    true,
					},
				},
			},
			"routing": schema.SingleNestedAttribute{
				Description: "The routing configuration for the notification rule: either manual routing with the targets to notify, or dynamic routing with a fallback target.",
				Required:    true,
				Validators: []validator.Object{
					findingsNotificationRuleRoutingValidator{},
				},
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						Description: "The routing mode for the notification rule: `manual` sends notifications to the configured targets, `dynamic` sends them to the team attached to the finding.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.OneOf(findingsNotificationRuleRoutingModeManual, findingsNotificationRuleRoutingModeDynamic),
						},
					},
					"targets": schema.SetAttribute{
						Description: "The targets to notify when the routing mode is `manual`. Target types include email addresses, Slack channels, and PagerDuty services. Targets that rely on an integration only receive notifications when it is set up. Case, incident, Jira, and Linear targets are not supported; to create tickets automatically, use the `datadog_security_findings_ticket_creation_rule` resource. Workflow targets are not allowed when the aggregation window is not `0`. Webhook targets are not available to organizations with HIPAA security restrictions enabled: the request returns 403. Datadog can lift the restriction on request. Required when the mode is `manual`, not allowed when the mode is `dynamic`.",
						Optional:    true,
						ElementType: types.StringType,
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
							setvalidator.SizeAtMost(20),
						},
					},
					"fallback": schema.StringAttribute{
						Description: "The target notified when the finding cannot be routed to a team. It accepts the same target types as `targets`. Case, incident, Jira, and Linear targets are not supported. Webhook targets are not available to organizations with HIPAA security restrictions enabled: the request returns 403. Datadog can lift the restriction on request. Required when the mode is `dynamic`, not allowed when the mode is `manual`.",
						Optional:    true,
						Validators: []validator.String{
							stringvalidator.LengthBetween(1, 500),
						},
					},
				},
			},
			"rule": schema.SingleNestedAttribute{
				Description: "The findings the rule sends notifications for, by finding types and an optional search query.",
				Required:    true,
				Attributes: map[string]schema.Attribute{
					"finding_types": schema.SetAttribute{
						Description: "The finding types that the notification rule applies to. The rule matches any finding whose type is in the list. At least one is required, and each type may appear only once. Allowed values: `api_security`, `attack_path`, `host_and_container_vulnerability`, `iac_misconfiguration`, `identity_risk`, `library_vulnerability`, `misconfiguration`, `runtime_code_vulnerability`, `secret`, `sensitive_data`, `static_code_vulnerability`, and `workload_activity`.",
						Required:    true,
						ElementType: types.StringType,
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
							setvalidator.ValueStringsAre(validators.NewEnumValidator[validator.String](datadogV2.NewFindingNotificationRuleFindingTypeFromValue)),
						},
					},
					"query": schema.StringAttribute{
						Description: "The search query following the findings search syntax. Severity can be filtered directly in the query, for example `@severity:critical`. When empty, the rule matches all findings of the selected finding types. The `@workflow.*` and `@_dd.*` namespaces and the `@compliance.evaluation` and `@status` fields are not permitted. For a reference of available fields, see the [Security Findings schema documentation](https://docs.datadoghq.com/security/guide/findings-schema/).",
						Optional:    true,
						Computed:    true,
						Default:     stringdefault.StaticString(""),
						Validators: []validator.String{
							stringvalidator.LengthAtMost(6000),
						},
					},
				},
			},
			"aggregation": schema.SingleNestedAttribute{
				Description: "How the rule groups notifications. When the window is not `0`, all new findings within the window are sent as one notification.",
				Required:    true,
				Attributes: map[string]schema.Attribute{
					"window": schema.Int64Attribute{
						Description: "The time window in milliseconds during which new findings are grouped into one notification. `0` sends one notification per new finding. Any other value must be between `1800000` (30 minutes) and `1209600000` (14 days), both bounds included; values between `1` and `1799999` are not supported. Must be `0` when the routing mode is `dynamic`.",
						Required:    true,
						Validators: []validator.Int64{
							findingsNotificationRuleWindowValidator{},
						},
					},
				},
			},
		},
	}
}

func (r *securityFindingsNotificationRuleResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

// ValidateConfig enforces the cross-attribute rules the attribute validators cannot see:
// dynamic routing requires a zero aggregation window.
func (r *securityFindingsNotificationRuleResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	// Read the attributes individually: decoding the full model into pointer structs
	// fails when a whole nested object is unknown (routing = var.routing during
	// terraform validate).
	var mode types.String
	diags := request.Config.GetAttribute(ctx, frameworkPath.Root("routing").AtName("mode"), &mode)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	var window types.Int64
	diags = request.Config.GetAttribute(ctx, frameworkPath.Root("aggregation").AtName("window"), &window)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	if mode.IsNull() || mode.IsUnknown() || window.IsNull() || window.IsUnknown() {
		return
	}
	if mode.ValueString() == findingsNotificationRuleRoutingModeDynamic && window.ValueInt64() != 0 {
		response.Diagnostics.AddAttributeError(
			frameworkPath.Root("aggregation"),
			"Invalid aggregation window",
			"The aggregation window must be `0` when the routing mode is `dynamic`.",
		)
	}
}

func (r *securityFindingsNotificationRuleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state securityFindingsNotificationRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	resp, httpResp, err := r.Api.GetSecurityFindingsNotificationRule(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, fmt.Sprintf("error retrieving notification rule %s", id)))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(updateFindingsNotificationRuleState(ctx, &state, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityFindingsNotificationRuleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan securityFindingsNotificationRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	attributes, diags := r.buildCreateAttributes(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	data := datadogV2.NewCreateFindingNotificationRuleDataWithDefaults()
	data.SetType(datadogV2.FINDINGNOTIFICATIONRULETYPE_NOTIFICATION_RULES)
	data.SetAttributes(*attributes)

	body := datadogV2.NewCreateFindingNotificationRuleRequestWithDefaults()
	body.SetData(*data)

	resp, _, err := r.Api.CreateSecurityFindingsNotificationRule(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating notification rule"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(updateFindingsNotificationRuleState(ctx, &plan, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *securityFindingsNotificationRuleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan securityFindingsNotificationRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := plan.ID.ValueString()
	attributes, diags := r.buildUpdateAttributes(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	// The update replaces all the attributes of the rule, and the API requires the resource id
	// in the update body, matching the notification_rule_id path parameter.
	data := datadogV2.NewUpdateFindingNotificationRuleDataWithDefaults()
	data.SetId(id)
	data.SetType(datadogV2.FINDINGNOTIFICATIONRULETYPE_NOTIFICATION_RULES)
	data.SetAttributes(*attributes)

	body := datadogV2.NewUpdateFindingNotificationRuleRequestWithDefaults()
	body.SetData(*data)

	resp, _, err := r.Api.UpdateSecurityFindingsNotificationRule(r.Auth, id, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, fmt.Sprintf("error updating notification rule %s", id)))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(updateFindingsNotificationRuleState(ctx, &plan, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *securityFindingsNotificationRuleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state securityFindingsNotificationRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.Api.DeleteSecurityFindingsNotificationRule(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, fmt.Sprintf("error deleting notification rule %s", state.ID.ValueString())))
		return
	}
}

func updateFindingsNotificationRuleState(ctx context.Context, state *securityFindingsNotificationRuleModel, resp *datadogV2.FindingNotificationRuleResponse) diag.Diagnostics {
	var diags diag.Diagnostics

	data := resp.GetData()
	attributes := data.GetAttributes()

	state.ID = types.StringValue(data.GetId())
	state.Name = types.StringValue(attributes.GetName())
	state.Enabled = types.BoolValue(attributes.GetEnabled())

	routing, d := flattenFindingsNotificationRuleRouting(ctx, attributes.GetRouting())
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	state.Routing = routing

	scope, d := flattenFindingsNotificationRuleScope(ctx, attributes.GetRule())
	diags.Append(d...)
	state.Rule = scope

	aggregation := attributes.GetAggregation()
	state.Aggregation = &findingsNotificationRuleAggregationModel{
		Window: types.Int64Value(aggregation.GetWindow()),
	}

	state.CreatedAt = types.Int64Value(attributes.GetCreatedAt())
	createdBy := attributes.GetCreatedBy()
	state.CreatedBy = types.ObjectValueMust(findingsNotificationRuleUserAttrTypes, map[string]attr.Value{
		"id":   types.StringValue(createdBy.GetId().String()),
		"name": types.StringValue(createdBy.GetName()),
	})
	state.ModifiedAt = types.Int64Value(attributes.GetModifiedAt())
	modifiedBy := attributes.GetModifiedBy()
	state.ModifiedBy = types.ObjectValueMust(findingsNotificationRuleUserAttrTypes, map[string]attr.Value{
		"id":   types.StringValue(modifiedBy.GetId().String()),
		"name": types.StringValue(modifiedBy.GetName()),
	})

	return diags
}

// buildScope, buildRouting, and buildAggregation are shared by the create and update payloads.
func buildFindingsNotificationRuleScope(ctx context.Context, plan *securityFindingsNotificationRuleModel) (*datadogV2.FindingNotificationRuleScope, diag.Diagnostics) {
	var diags diag.Diagnostics

	scope := datadogV2.NewFindingNotificationRuleScopeWithDefaults()
	var findingTypes []string
	diags.Append(plan.Rule.FindingTypes.ElementsAs(ctx, &findingTypes, false)...)
	if diags.HasError() {
		return nil, diags
	}
	apiFindingTypes := make([]datadogV2.FindingNotificationRuleFindingType, len(findingTypes))
	for i, ft := range findingTypes {
		apiFindingTypes[i] = datadogV2.FindingNotificationRuleFindingType(ft)
	}
	scope.SetFindingTypes(apiFindingTypes)
	if !plan.Rule.Query.IsNull() && !plan.Rule.Query.IsUnknown() {
		scope.SetQuery(plan.Rule.Query.ValueString())
	}

	return scope, diags
}

func buildFindingsNotificationRuleRouting(ctx context.Context, plan *securityFindingsNotificationRuleModel) (datadogV2.FindingNotificationRuleRouting, diag.Diagnostics) {
	var diags diag.Diagnostics

	if plan.Routing.Mode.ValueString() == findingsNotificationRuleRoutingModeDynamic {
		dynamicRouting := datadogV2.NewFindingNotificationRuleDynamicRoutingWithDefaults()
		dynamicRouting.SetMode(datadogV2.FINDINGNOTIFICATIONRULEROUTINGMODE_DYNAMIC)
		if !plan.Routing.Fallback.IsNull() && !plan.Routing.Fallback.IsUnknown() {
			dynamicRouting.SetFallback(plan.Routing.Fallback.ValueString())
		}
		return datadogV2.FindingNotificationRuleDynamicRoutingAsFindingNotificationRuleRouting(dynamicRouting), diags
	}

	manualRouting := datadogV2.NewFindingNotificationRuleManualRoutingWithDefaults()
	manualRouting.SetMode(datadogV2.FINDINGNOTIFICATIONRULEROUTINGMODE_MANUAL)
	var targets []string
	diags.Append(plan.Routing.Targets.ElementsAs(ctx, &targets, false)...)
	if diags.HasError() {
		return datadogV2.FindingNotificationRuleRouting{}, diags
	}
	manualRouting.SetTargets(targets)
	return datadogV2.FindingNotificationRuleManualRoutingAsFindingNotificationRuleRouting(manualRouting), diags
}

func buildFindingsNotificationRuleAggregation(plan *securityFindingsNotificationRuleModel) datadogV2.FindingNotificationRuleAggregation {
	aggregation := datadogV2.NewFindingNotificationRuleAggregationWithDefaults()
	aggregation.SetWindow(plan.Aggregation.Window.ValueInt64())
	return *aggregation
}

func (r *securityFindingsNotificationRuleResource) buildCreateAttributes(ctx context.Context, plan *securityFindingsNotificationRuleModel) (*datadogV2.CreateFindingNotificationRuleAttributes, diag.Diagnostics) {
	attributes := datadogV2.NewCreateFindingNotificationRuleAttributesWithDefaults()
	diags := setFindingsNotificationRuleAttributes(ctx, attributes, plan)
	if diags.HasError() {
		return nil, diags
	}
	return attributes, diags
}

func (r *securityFindingsNotificationRuleResource) buildUpdateAttributes(ctx context.Context, plan *securityFindingsNotificationRuleModel) (*datadogV2.UpdateFindingNotificationRuleAttributes, diag.Diagnostics) {
	attributes := datadogV2.NewUpdateFindingNotificationRuleAttributesWithDefaults()
	diags := setFindingsNotificationRuleAttributes(ctx, attributes, plan)
	if diags.HasError() {
		return nil, diags
	}
	return attributes, diags
}

// findingsNotificationRuleAttributeSetter is the shared write surface of the create and
// update request attributes, which share every field but not a type.
type findingsNotificationRuleAttributeSetter interface {
	SetName(string)
	SetEnabled(bool)
	SetRouting(datadogV2.FindingNotificationRuleRouting)
	SetRule(datadogV2.FindingNotificationRuleScope)
	SetAggregation(datadogV2.FindingNotificationRuleAggregation)
}

func setFindingsNotificationRuleAttributes(ctx context.Context, attributes findingsNotificationRuleAttributeSetter, plan *securityFindingsNotificationRuleModel) diag.Diagnostics {
	var diags diag.Diagnostics

	scope, d := buildFindingsNotificationRuleScope(ctx, plan)
	diags.Append(d...)
	routing, d := buildFindingsNotificationRuleRouting(ctx, plan)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	attributes.SetName(plan.Name.ValueString())
	attributes.SetEnabled(plan.Enabled.ValueBool())
	attributes.SetRouting(routing)
	attributes.SetRule(*scope)
	attributes.SetAggregation(buildFindingsNotificationRuleAggregation(plan))

	return diags
}

// flattenFindingsNotificationRuleRouting converts the API routing union back into the routing
// model.
func flattenFindingsNotificationRuleRouting(ctx context.Context, routing datadogV2.FindingNotificationRuleRouting) (*findingsNotificationRuleRoutingModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	m := &findingsNotificationRuleRoutingModel{}

	switch {
	case routing.FindingNotificationRuleManualRouting != nil:
		manual := routing.FindingNotificationRuleManualRouting
		m.Mode = types.StringValue(findingsNotificationRuleRoutingModeManual)
		targets, d := types.SetValueFrom(ctx, types.StringType, manual.GetTargets())
		diags.Append(d...)
		m.Targets = targets
		m.Fallback = types.StringNull()
	case routing.FindingNotificationRuleDynamicRouting != nil:
		dynamic := routing.FindingNotificationRuleDynamicRouting
		m.Mode = types.StringValue(findingsNotificationRuleRoutingModeDynamic)
		m.Targets = types.SetNull(types.StringType)
		m.Fallback = types.StringValue(dynamic.GetFallback())
	default:
		diags.AddError("unexpected routing", "the notification rule routing matches neither the manual nor the dynamic variant")
		return nil, diags
	}

	return m, diags
}

func flattenFindingsNotificationRuleScope(ctx context.Context, scope datadogV2.FindingNotificationRuleScope) (*findingsNotificationRuleScopeModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	m := &findingsNotificationRuleScopeModel{}

	findingTypes := scope.GetFindingTypes()
	ftStrings := make([]string, len(findingTypes))
	for i, ft := range findingTypes {
		ftStrings[i] = string(ft)
	}
	set, d := types.SetValueFrom(ctx, types.StringType, ftStrings)
	diags.Append(d...)
	m.FindingTypes = set

	if scope.HasQuery() {
		m.Query = types.StringValue(scope.GetQuery())
	} else {
		m.Query = types.StringValue("")
	}

	return m, diags
}

// windowValidator matches the API contract: the window is either 0, or between 30 minutes
// and 14 days. The range in between 0 and 30 minutes is not supported.
type findingsNotificationRuleWindowValidator struct{}

func (findingsNotificationRuleWindowValidator) Description(_ context.Context) string {
	return "the window is 0, or between 1800000 (30 minutes) and 1209600000 (14 days)"
}

func (findingsNotificationRuleWindowValidator) MarkdownDescription(_ context.Context) string {
	return "the window is 0, or between 1800000 (30 minutes) and 1209600000 (14 days)"
}

func (findingsNotificationRuleWindowValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	window := req.ConfigValue.ValueInt64()
	if window == 0 || (window >= 1800000 && window <= 1209600000) {
		return
	}
	resp.Diagnostics.AddError(
		"Invalid aggregation window",
		"The window must be 0, or between 1800000 (30 minutes) and 1209600000 (14 days).",
	)
}

// findingsNotificationRuleRoutingValidator enforces the API's routing contract at plan time:
// manual routing requires targets and forbids a fallback, dynamic routing requires a fallback
// and forbids targets.
type findingsNotificationRuleRoutingValidator struct{}

func (findingsNotificationRuleRoutingValidator) Description(_ context.Context) string {
	return "manual routing requires targets and forbids fallback, dynamic routing requires fallback and forbids targets"
}

func (findingsNotificationRuleRoutingValidator) MarkdownDescription(_ context.Context) string {
	return "manual routing requires targets and forbids fallback, dynamic routing requires fallback and forbids targets"
}

func (findingsNotificationRuleRoutingValidator) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	attributes := req.ConfigValue.Attributes()
	mode, hasMode := attributes["mode"]
	if !hasMode || mode.IsNull() || mode.IsUnknown() {
		return
	}
	modeValue := mode.(basetypes.StringValue).ValueString()
	targets := attributes["targets"]
	fallback := attributes["fallback"]

	if modeValue == findingsNotificationRuleRoutingModeManual {
		if targets == nil || targets.IsNull() || (!targets.IsUnknown() && len(targets.(basetypes.SetValue).Elements()) == 0) {
			resp.Diagnostics.AddError("Invalid routing", "targets is required and must not be empty when the routing mode is manual.")
		}
		if fallback != nil && !fallback.IsNull() && !fallback.IsUnknown() {
			resp.Diagnostics.AddError("Invalid routing", "fallback is not allowed when the routing mode is manual.")
		}
		return
	}
	if modeValue == findingsNotificationRuleRoutingModeDynamic {
		if fallback == nil || fallback.IsNull() {
			resp.Diagnostics.AddError("Invalid routing", "fallback is required when the routing mode is dynamic.")
		}
		if targets != nil && !targets.IsNull() && !targets.IsUnknown() {
			resp.Diagnostics.AddError("Invalid routing", "targets is not allowed when the routing mode is dynamic.")
		}
	}
}
