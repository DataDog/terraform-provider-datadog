package fwprovider

import (
	"context"
	"sort"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/fwutils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

const resourceType = "monitor-notification-rule"

var (
	_ resource.ResourceWithConfigure   = &MonitorNotificationRuleResource{}
	_ resource.ResourceWithImportState = &MonitorNotificationRuleResource{}
)

type MonitorNotificationRuleResource struct {
	Api  *datadogV2.MonitorsApi
	Auth context.Context
}

type MonitorNotificationRuleModel struct {
	ID                                           types.String                                  `tfsdk:"id"`
	Name                                         types.String                                  `tfsdk:"name"`
	Recipients                                   types.Set                                     `tfsdk:"recipients"`
	MonitorNotificationRuleFilter                *MonitorNotificationRuleFilter                `tfsdk:"filter"`
	MonitorNotificationRuleConditionalRecipients *MonitorNotificationRuleConditionalRecipients `tfsdk:"conditional_recipients"`
	MonitorNotificationRuleBundleConfig          *MonitorNotificationRuleBundleConfig          `tfsdk:"bundle_config"`
	RuleOptions                                  types.Object                                  `tfsdk:"rule_options"`
	DynamicRecipients                            *MonitorNotificationRuleDynamicRecipients     `tfsdk:"dynamic_recipients"`
}

type MonitorNotificationRuleDynamicRecipients struct {
	Type               types.String `tfsdk:"type"`
	FallbackRecipients types.Set    `tfsdk:"fallback_recipients"`
	ChannelTypes       types.Set    `tfsdk:"channel_types"`
}

type MonitorNotificationRuleFilter struct {
	Scope types.String `tfsdk:"scope"`
	Tags  types.Set    `tfsdk:"tags"`
}

type MonitorNotificationRuleConditionalRecipientsCondition struct {
	Scope      types.String `tfsdk:"scope"`
	Recipients types.Set    `tfsdk:"recipients"`
}

type MonitorNotificationRuleConditionalRecipients struct {
	MonitorNotificationRuleConditionalRecipientsConditions []MonitorNotificationRuleConditionalRecipientsCondition `tfsdk:"conditions"`
	FallbackRecipients                                     types.Set                                               `tfsdk:"fallback_recipients"`
}

type MonitorNotificationRuleBundleConfig struct {
	Duration types.Int32 `tfsdk:"duration"`
	Enabled  types.Bool  `tfsdk:"enabled"`
}

type MonitorNotificationRuleOptions struct {
	IsThreaded types.Bool `tfsdk:"is_threaded"`
}

// rule_options is Optional + Computed, so its planned value can be unknown on create. A struct
// pointer can't hold unknown, so the model uses types.Object with these attribute types.
var monitorNotificationRuleOptionsAttrTypes = map[string]attr.Type{
	"is_threaded": types.BoolType,
}

func NewMonitorNotificationRuleResource() resource.Resource {
	return &MonitorNotificationRuleResource{}
}

func (r *MonitorNotificationRuleResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			frameworkPath.MatchRoot("filter").AtName("tags"),
			frameworkPath.MatchRoot("filter").AtName("scope"),
		),
		resourcevalidator.ExactlyOneOf(
			frameworkPath.MatchRoot("recipients"),
			frameworkPath.MatchRoot("conditional_recipients"),
			frameworkPath.MatchRoot("dynamic_recipients"),
		),
		resourcevalidator.Any(
			resourcevalidator.RequiredTogether(
				frameworkPath.MatchRoot("bundle_config"),
				frameworkPath.MatchRoot("bundle_config").AtName("duration"),
			),
			resourcevalidator.RequiredTogether(
				frameworkPath.MatchRoot("bundle_config"),
				frameworkPath.MatchRoot("bundle_config").AtName("enabled"),
			),
		),
	}
}

func (r *MonitorNotificationRuleResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetMonitorsApiV2()
	r.Auth = providerData.Auth
}

func (r *MonitorNotificationRuleResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "monitor_notification_rule"
}

func (r *MonitorNotificationRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog MonitorNotificationRule resource.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the monitor notification rule.",
			},
			"recipients": schema.SetAttribute{
				ElementType: types.StringType,
				Description: "List of recipients to notify. Cannot be used with `conditional_recipients` or `dynamic_recipients`.",
				Optional:    true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
			"rule_options": schema.SingleNestedAttribute{
				Description: "Additional options for the monitor notification rule. If omitted, the value stored in Datadog is kept.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"is_threaded": schema.BoolAttribute{
						Description: "Whether notifications from this rule are threaded. When `true`, follow-up notifications for the same monitor alert are posted in Slack as replies to the first notification. Cannot be `true` when `bundle_config` is set.",
						Required:    true,
					},
				},
			},
			"dynamic_recipients": schema.SingleNestedAttribute{
				Description: "Use dynamic recipients to route notifications to the owners of the team or service tagged on the monitor alert, instead of a fixed list of recipients. Cannot be used with `recipients` or `conditional_recipients`, or with an enabled `bundle_config`.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Description: "How owners are resolved: `team` routes to the teams in the alert's `team` tag, and `service` routes to the owners of the service in the alert's `service` tag.",
						Required:    true,
						Validators: []validator.String{
							validators.NewEnumValidator[validator.String](datadogV2.NewMonitorNotificationRuleDynamicRecipientsTypeFromValue),
						},
					},
					"fallback_recipients": schema.SetAttribute{
						ElementType: types.StringType,
						Description: "Recipients to notify when no owner can be resolved from the alert. Uses the same format as the monitor `message` field. Must not start with an '@'.",
						Required:    true,
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
						},
					},
					"channel_types": schema.SetAttribute{
						ElementType: types.StringType,
						Description: "The notification channel types to route to. Each channel type must already be set up for the organization. When omitted on creation, notifications are routed to all channel types, including channel types set up later, and Datadog returns every channel type. If removed after being set, the value stored in Datadog is kept.",
						Optional:    true,
						Computed:    true,
						PlanModifiers: []planmodifier.Set{
							channelTypesUseStateForUnknown{},
						},
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
							setvalidator.ValueStringsAre(validators.NewEnumValidator[validator.String](datadogV2.NewMonitorNotificationRuleDynamicRecipientsChannelTypeFromValue)),
						},
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"filter": schema.SingleNestedBlock{
				Description: "Specifies the matching criteria for monitor notifications.",
				Attributes: map[string]schema.Attribute{
					"tags": schema.SetAttribute{
						ElementType: types.StringType,
						Optional:    true,
						Description: "A list of tag key:value pairs (e.g. team:product). All tags must match (AND semantics).",
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
						},
					},
					"scope": schema.StringAttribute{
						Description: "A scope expression composed of `key:value` pairs (such as `env:prod`) with boolean operators (AND, OR, NOT) and parentheses for grouping.",
						Optional:    true,
					},
				},
				Validators: []validator.Object{
					objectvalidator.IsRequired(),
				},
			},
			"conditional_recipients": schema.SingleNestedBlock{
				Description: "Use conditional recipients to define different recipients for different situations. Cannot be used with `recipients` or `dynamic_recipients`.",
				Attributes: map[string]schema.Attribute{
					"fallback_recipients": schema.SetAttribute{
						ElementType: types.StringType,
						Optional:    true,
						Description: "If none of the `conditions` applied, `fallback_recipients` will get notified.",
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
						},
					},
				},
				Blocks: map[string]schema.Block{
					"conditions": schema.ListNestedBlock{
						Description: "Conditions of the notification rule.",
						Validators: []validator.List{
							listvalidator.SizeAtLeast(1),
						},
						NestedObject: schema.NestedBlockObject{
							Attributes: map[string]schema.Attribute{
								"scope": schema.StringAttribute{
									Required:    true,
									Description: "Defines the condition under which the recipients are notified. Supported formats: Monitor status condition using `transition_type:<status>` (for example `transition_type:is_alert`) or a single tag `key:value pair` (for example `env:prod`).",
								},
								"recipients": schema.SetAttribute{
									ElementType: types.StringType,
									Description: "A list of recipients to notify. Uses the same format as the monitor message field. Must not start with an '@'.",
									Required:    true,
									Validators: []validator.Set{
										setvalidator.SizeAtLeast(1),
									},
								},
							},
						},
					},
				},
			},
			"bundle_config": schema.SingleNestedBlock{
				Description: "Use bundle config to enable alert bundling to reduce monitor signal noises. **Note**: This feature is in preview and is subject to change. If you have any feedback, contact [Datadog support](https://docs.datadoghq.com/help/).",
				Attributes: map[string]schema.Attribute{
					"duration": schema.Int32Attribute{
						Description: "Duration of the bundling period",
						Optional:    true,
					},
					"enabled": schema.BoolAttribute{
						Description: "Whether alert bundling is enabled for this rule. **Note**: This field is in preview and is subject to change. If you have any feedback, contact [Datadog support](https://docs.datadoghq.com/help/).",
						Optional:    true,
					},
				},
			},
		},
	}
}

func (r *MonitorNotificationRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), req, resp)
}

func (r *MonitorNotificationRuleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state MonitorNotificationRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()

	resp, httpResp, err := r.Api.GetMonitorNotificationRule(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving MonitorNotificationRule"))
		return
	}

	r.updateState(ctx, &state, &resp)

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *MonitorNotificationRuleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state MonitorNotificationRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	createRequest, diags := r.buildMonitorNotificationRuleCreateRequest(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.CreateMonitorNotificationRule(r.Auth, *createRequest)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating MonitorNotificationRule"))
		return
	}
	r.updateState(ctx, &state, &resp)

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *MonitorNotificationRuleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state MonitorNotificationRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	updateRequest, diags := r.buildMonitorNotificationRuleUpdateRequest(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.UpdateMonitorNotificationRule(r.Auth, id, *updateRequest)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating MonitorNotificationRule"))
		return
	}
	r.updateState(ctx, &state, &resp)

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *MonitorNotificationRuleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state MonitorNotificationRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	httpResp, err := r.Api.DeleteMonitorNotificationRule(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting MonitorNotificationRule"))
		return
	}
}

func (r *MonitorNotificationRuleResource) updateState(ctx context.Context, state *MonitorNotificationRuleModel, resp *datadogV2.MonitorNotificationRuleResponse) {
	state.ID = types.StringValue(resp.Data.GetId())

	data := resp.GetData()
	attributes := data.GetAttributes()

	state.Name = types.StringValue(attributes.GetName())
	state.Recipients = fwutils.ToTerraformSetString(ctx, attributes.GetRecipientsOk)

	if filter, ok := attributes.GetFilterOk(); ok && filter != nil {
		state.MonitorNotificationRuleFilter = &MonitorNotificationRuleFilter{
			Scope: fwutils.ToTerraformStr(filter.MonitorNotificationRuleFilterScope.GetScopeOk()),
			Tags:  fwutils.ToTerraformSetString(ctx, filter.MonitorNotificationRuleFilterTags.GetTagsOk),
		}
	}
	r.updateConditionalRecipientsState(ctx, state, attributes)
	r.updateBundleConfigState(state, attributes)
	r.updateRuleOptionsState(ctx, state, attributes)
	r.updateDynamicRecipientsState(ctx, state, attributes)
}

func (r *MonitorNotificationRuleResource) updateDynamicRecipientsState(ctx context.Context, state *MonitorNotificationRuleModel, attributes datadogV2.MonitorNotificationRuleResponseAttributes) {
	dynamicRecipients, ok := attributes.GetDynamicRecipientsOk()
	if !ok || dynamicRecipients == nil {
		state.DynamicRecipients = nil
		return
	}

	// channel_types is Computed, so it must be known after apply even if the API omits it.
	channelTypes := types.SetNull(types.StringType)
	if channelTypesResp, ok := dynamicRecipients.GetChannelTypesOk(); ok && channelTypesResp != nil {
		values := make([]string, 0, len(*channelTypesResp))
		for _, channelType := range *channelTypesResp {
			values = append(values, string(channelType))
		}
		channelTypes, _ = types.SetValueFrom(ctx, types.StringType, values)
	}

	state.DynamicRecipients = &MonitorNotificationRuleDynamicRecipients{
		Type:               types.StringValue(string(dynamicRecipients.GetType())),
		FallbackRecipients: fwutils.ToTerraformSetString(ctx, dynamicRecipients.GetFallbackRecipientsOk),
		ChannelTypes:       channelTypes,
	}
}

func (r *MonitorNotificationRuleResource) updateConditionalRecipientsState(ctx context.Context, state *MonitorNotificationRuleModel, attributes datadogV2.MonitorNotificationRuleResponseAttributes) {
	conditionalRecipients, ok := attributes.GetConditionalRecipientsOk()
	if !ok || conditionalRecipients == nil {
		return
	}

	conditionsPtr, ok := conditionalRecipients.GetConditionsOk()
	if !ok || conditionsPtr == nil {
		// In practice, will never hit this scenario
		return
	}

	conditions := *conditionsPtr
	conditionsState := make([]MonitorNotificationRuleConditionalRecipientsCondition, 0, len(conditions))
	for _, condition := range conditions {
		conditionState := MonitorNotificationRuleConditionalRecipientsCondition{
			Scope:      fwutils.ToTerraformStr(condition.GetScopeOk()),
			Recipients: fwutils.ToTerraformSetString(ctx, condition.GetRecipientsOk),
		}
		conditionsState = append(conditionsState, conditionState)
	}

	state.MonitorNotificationRuleConditionalRecipients = &MonitorNotificationRuleConditionalRecipients{
		MonitorNotificationRuleConditionalRecipientsConditions: conditionsState,
		FallbackRecipients: fwutils.ToTerraformSetString(ctx, conditionalRecipients.GetFallbackRecipientsOk),
	}
}

func (r *MonitorNotificationRuleResource) updateBundleConfigState(state *MonitorNotificationRuleModel, attributes datadogV2.MonitorNotificationRuleResponseAttributes) {
	bundleConfig, ok := attributes.GetBundleConfigOk()
	if !ok || bundleConfig == nil {
		return
	}

	state.MonitorNotificationRuleBundleConfig = &MonitorNotificationRuleBundleConfig{
		Duration: fwutils.ToTerraformInt32(bundleConfig.GetDurationOk()),
		Enabled:  fwutils.ToTerraformBool(bundleConfig.GetEnabledOk()),
	}
}

func (r *MonitorNotificationRuleResource) updateRuleOptionsState(ctx context.Context, state *MonitorNotificationRuleModel, attributes datadogV2.MonitorNotificationRuleResponseAttributes) {
	ruleOptions, ok := attributes.GetRuleOptionsOk()
	if !ok || ruleOptions == nil {
		// Always set a known value: on create without rule_options the planned value is unknown.
		state.RuleOptions = types.ObjectNull(monitorNotificationRuleOptionsAttrTypes)
		return
	}
	state.RuleOptions, _ = types.ObjectValueFrom(ctx, monitorNotificationRuleOptionsAttrTypes, MonitorNotificationRuleOptions{
		IsThreaded: types.BoolValue(ruleOptions.GetIsThreaded()),
	})
}

func (r *MonitorNotificationRuleResource) buildRequestAttributes(ctx context.Context, state *MonitorNotificationRuleModel) (*datadogV2.MonitorNotificationRuleAttributes, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	attributes := datadogV2.NewMonitorNotificationRuleAttributesWithDefaults()

	attributes.SetName(state.Name.ValueString())

	notificationRuleFilter := datadogV2.MonitorNotificationRuleFilter{}
	if !state.MonitorNotificationRuleFilter.Scope.IsNull() {
		scopeFilter := datadogV2.MonitorNotificationRuleFilterScope{}
		fwutils.SetOptString(state.MonitorNotificationRuleFilter.Scope, scopeFilter.SetScope)
		notificationRuleFilter.MonitorNotificationRuleFilterScope = &scopeFilter
	} else if !state.MonitorNotificationRuleFilter.Tags.IsNull() {
		tagsFilter := datadogV2.MonitorNotificationRuleFilterTags{}
		fwutils.SetOptStringList(state.MonitorNotificationRuleFilter.Tags, tagsFilter.SetTags, ctx)
		notificationRuleFilter.MonitorNotificationRuleFilterTags = &tagsFilter
	}
	attributes.SetFilter(notificationRuleFilter)

	fwutils.SetOptStringList(state.Recipients, attributes.SetRecipients, ctx)

	if conditionalRecipientsStruct := r.buildConditionalRecipientsRequest(ctx, state.MonitorNotificationRuleConditionalRecipients); conditionalRecipientsStruct != nil {
		attributes.SetConditionalRecipients(*conditionalRecipientsStruct)
	}

	if bundleConfig := r.buildBundleConfigRequest(state.MonitorNotificationRuleBundleConfig); bundleConfig != nil {
		attributes.SetBundleConfig(*bundleConfig)
	}

	if ruleOptions := r.buildRuleOptionsRequest(ctx, state.RuleOptions); ruleOptions != nil {
		attributes.SetRuleOptions(*ruleOptions)
	}

	if dynamicRecipients := r.buildDynamicRecipientsRequest(ctx, state.DynamicRecipients); dynamicRecipients != nil {
		attributes.SetDynamicRecipients(*dynamicRecipients)
	}

	return attributes, diags
}

func (r *MonitorNotificationRuleResource) buildMonitorNotificationRuleCreateRequest(ctx context.Context, state *MonitorNotificationRuleModel) (*datadogV2.MonitorNotificationRuleCreateRequest, diag.Diagnostics) {
	attributes, diags := r.buildRequestAttributes(ctx, state)

	data := datadogV2.NewMonitorNotificationRuleCreateRequestDataWithDefaults()
	data.SetType(resourceType)
	data.SetAttributes(*attributes)

	req := datadogV2.NewMonitorNotificationRuleCreateRequestWithDefaults()
	req.SetData(*data)
	return req, diags
}

func (r *MonitorNotificationRuleResource) buildMonitorNotificationRuleUpdateRequest(ctx context.Context, state *MonitorNotificationRuleModel) (*datadogV2.MonitorNotificationRuleUpdateRequest, diag.Diagnostics) {
	attributes, diags := r.buildRequestAttributes(ctx, state)

	data := datadogV2.NewMonitorNotificationRuleUpdateRequestDataWithDefaults()
	data.SetId(state.ID.ValueString())
	data.SetType(resourceType)
	data.SetAttributes(*attributes)

	req := datadogV2.NewMonitorNotificationRuleUpdateRequestWithDefaults()
	req.SetData(*data)
	return req, diags
}

func (r *MonitorNotificationRuleResource) buildConditionalRecipientsRequest(ctx context.Context, conditionalRecipients *MonitorNotificationRuleConditionalRecipients) *datadogV2.MonitorNotificationRuleConditionalRecipients {
	if conditionalRecipients == nil {
		return nil
	}
	conditionalRecipientsReq := datadogV2.MonitorNotificationRuleConditionalRecipients{}
	conditionsReq := []datadogV2.MonitorNotificationRuleCondition{}
	for _, condition := range conditionalRecipients.MonitorNotificationRuleConditionalRecipientsConditions {
		conditionReq := datadogV2.MonitorNotificationRuleCondition{}
		fwutils.SetOptStringList(condition.Recipients, conditionReq.SetRecipients, ctx)
		fwutils.SetOptString(condition.Scope, conditionReq.SetScope)
		conditionsReq = append(conditionsReq, conditionReq)
	}
	conditionalRecipientsReq.SetConditions(conditionsReq)
	fwutils.SetOptStringList(conditionalRecipients.FallbackRecipients, conditionalRecipientsReq.SetFallbackRecipients, ctx)
	return &conditionalRecipientsReq
}

func (r *MonitorNotificationRuleResource) buildBundleConfigRequest(bundleConfig *MonitorNotificationRuleBundleConfig) *datadogV2.MonitorNotificationRuleBundleConfig {
	if bundleConfig == nil {
		return nil
	}
	bundleConfigReq := datadogV2.MonitorNotificationRuleBundleConfig{}
	fwutils.SetOptInt32(bundleConfig.Duration, bundleConfigReq.SetDuration)
	fwutils.SetOptBool(bundleConfig.Enabled, bundleConfigReq.SetEnabled)
	return &bundleConfigReq
}

// buildRuleOptionsRequest returns nil when rule_options is null or unknown, so the API leaves it unset.
func (r *MonitorNotificationRuleResource) buildRuleOptionsRequest(ctx context.Context, obj types.Object) *datadogV2.MonitorNotificationRuleOptions {
	if obj.IsNull() || obj.IsUnknown() {
		return nil
	}
	var ruleOptions MonitorNotificationRuleOptions
	// The object's shape is fixed by monitorNotificationRuleOptionsAttrTypes, so As can't fail here.
	obj.As(ctx, &ruleOptions, basetypes.ObjectAsOptions{})
	if ruleOptions.IsThreaded.IsNull() || ruleOptions.IsThreaded.IsUnknown() {
		return nil
	}
	return datadogV2.NewMonitorNotificationRuleOptions(ruleOptions.IsThreaded.ValueBool())
}

// buildDynamicRecipientsRequest leaves channel_types unset when it is null or unknown. That only
// happens when dynamic_recipients is first set without channel_types (UseStateForUnknown keeps the
// stored value otherwise), and Datadog then routes to all channel types.
func (r *MonitorNotificationRuleResource) buildDynamicRecipientsRequest(ctx context.Context, dynamicRecipients *MonitorNotificationRuleDynamicRecipients) *datadogV2.MonitorNotificationRuleDynamicRecipients {
	if dynamicRecipients == nil {
		return nil
	}
	dynamicRecipientsReq := datadogV2.NewMonitorNotificationRuleDynamicRecipientsWithDefaults()
	dynamicRecipientsReq.SetType(datadogV2.MonitorNotificationRuleDynamicRecipientsType(dynamicRecipients.Type.ValueString()))
	fwutils.SetOptStringList(dynamicRecipients.FallbackRecipients, dynamicRecipientsReq.SetFallbackRecipients, ctx)
	if !dynamicRecipients.ChannelTypes.IsNull() && !dynamicRecipients.ChannelTypes.IsUnknown() {
		var channelTypes []string
		dynamicRecipients.ChannelTypes.ElementsAs(ctx, &channelTypes, false)
		sort.Strings(channelTypes)
		channelTypesReq := make([]datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType, 0, len(channelTypes))
		for _, channelType := range channelTypes {
			channelTypesReq = append(channelTypesReq, datadogV2.MonitorNotificationRuleDynamicRecipientsChannelType(channelType))
		}
		dynamicRecipientsReq.SetChannelTypes(channelTypesReq)
	}
	return dynamicRecipientsReq
}

// channelTypesUseStateForUnknown keeps the stored channel_types when they are removed from config.
// Unlike setplanmodifier.UseStateForUnknown, it leaves the plan unknown when state holds no value,
// which happens when dynamic_recipients is added to an existing rule: Datadog then fills in every
// channel type.
type channelTypesUseStateForUnknown struct{}

func (m channelTypesUseStateForUnknown) Description(_ context.Context) string {
	return "Keeps the stored channel_types when they are removed from config."
}

func (m channelTypesUseStateForUnknown) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m channelTypesUseStateForUnknown) PlanModifySet(_ context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if !resp.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	resp.PlanValue = req.StateValue
}
