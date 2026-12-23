package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure      = &actionExecutionPolicyResource{}
	_ resource.ResourceWithImportState    = &actionExecutionPolicyResource{}
	_ resource.ResourceWithValidateConfig = &actionExecutionPolicyResource{}
)

// executionPolicyScopeIntegrations maps each scope variant to the
// `action_pattern.integration` it is only valid for.
var executionPolicyScopeIntegrations = map[string]string{
	"kubernetes":           string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_KUBERNETES),
	"scripts":              string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_SCRIPT),
	"remote_action_rshell": string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_REMOTE_ACTION),
	"slack":                string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_SLACK),
	"aws":                  string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_AWS),
	"azure":                string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_AZURE),
}

type actionExecutionPolicyResource struct {
	Api  *datadogV2.ExecutionPolicyApi
	Auth context.Context
}

type actionExecutionPolicyModel struct {
	ID            types.String                       `tfsdk:"id"`
	Name          types.String                       `tfsdk:"name"`
	Effect        types.String                       `tfsdk:"effect"`
	Version       types.Int32                        `tfsdk:"version"`
	CreatedAt     types.String                       `tfsdk:"created_at"`
	CreatedBy     types.String                       `tfsdk:"created_by"`
	UpdatedAt     types.String                       `tfsdk:"updated_at"`
	UpdatedBy     types.String                       `tfsdk:"updated_by"`
	ActionPattern *executionPolicyActionPatternModel `tfsdk:"action_pattern"`
	Scope         *executionPolicyScopeModel         `tfsdk:"scope"`
	Target        []*executionPolicyTargetModel      `tfsdk:"target"`
}

type executionPolicyActionPatternModel struct {
	Integration types.String `tfsdk:"integration"`
	ActionFqns  types.List   `tfsdk:"action_fqns"`
}

type executionPolicyScopeModel struct {
	Kubernetes         *executionPolicyKubernetesScopeModel         `tfsdk:"kubernetes"`
	Scripts            *executionPolicyScriptScopeModel             `tfsdk:"scripts"`
	RemoteActionRshell *executionPolicyRemoteActionRshellScopeModel `tfsdk:"remote_action_rshell"`
	Slack              *executionPolicySlackScopeModel              `tfsdk:"slack"`
	AWS                *executionPolicyAWSScopeModel                `tfsdk:"aws"`
	Azure              *executionPolicyAzureScopeModel              `tfsdk:"azure"`
}

type executionPolicyKubernetesScopeModel struct {
	Rule []*executionPolicyKubernetesScopeRuleModel `tfsdk:"rule"`
}

type executionPolicyKubernetesScopeRuleModel struct {
	TargetNamespaces types.List `tfsdk:"target_namespaces"`
}

type executionPolicyScriptScopeModel struct {
	Rule []*executionPolicyScriptScopeRuleModel `tfsdk:"rule"`
}

type executionPolicyScriptScopeRuleModel struct {
	TargetScriptNames types.List `tfsdk:"target_script_names"`
}

type executionPolicyRemoteActionRshellScopeModel struct {
	Rule []*executionPolicyRemoteActionRshellScopeRuleModel `tfsdk:"rule"`
}

type executionPolicyRemoteActionRshellScopeRuleModel struct {
	TargetPaths types.List   `tfsdk:"target_paths"`
	Access      types.String `tfsdk:"access"`
}

type executionPolicySlackScopeModel struct {
	Rule []*executionPolicySlackScopeRuleModel `tfsdk:"rule"`
}

type executionPolicySlackScopeRuleModel struct {
	ChannelNameSelectors types.List `tfsdk:"channel_name_selectors"`
}

type executionPolicyAWSScopeModel struct {
	Rule []*executionPolicyAWSScopeRuleModel `tfsdk:"rule"`
}

type executionPolicyAWSScopeRuleModel struct {
	TargetRegions types.List `tfsdk:"target_regions"`
}

type executionPolicyAzureScopeModel struct {
	Rule []*executionPolicyAzureScopeRuleModel `tfsdk:"rule"`
}

type executionPolicyAzureScopeRuleModel struct {
	TargetSubscriptions types.List `tfsdk:"target_subscriptions"`
}

type executionPolicyTargetModel struct {
	Name      types.String `tfsdk:"name"`
	AgentTags types.Set    `tfsdk:"agent_tags"`
}

func NewActionExecutionPolicyResource() resource.Resource {
	return &actionExecutionPolicyResource{}
}

func (r *actionExecutionPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetExecutionPolicyApiV2()
	r.Auth = providerData.Auth
}

func (r *actionExecutionPolicyResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "action_execution_policy"
}

// ValidateConfig covers the cross-field rules the schema cannot express
func (r *actionExecutionPolicyResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var actionPattern types.Object
	response.Diagnostics.Append(request.Config.GetAttribute(ctx, frameworkPath.Root("action_pattern"), &actionPattern)...)
	if response.Diagnostics.HasError() {
		return
	}

	if actionPattern.IsNull() {
		response.Diagnostics.AddAttributeError(
			frameworkPath.Root("action_pattern"),
			"Missing action_pattern block",
			"You must specify an action_pattern block.",
		)
		return
	}

	var scope types.Object
	response.Diagnostics.Append(request.Config.GetAttribute(ctx, frameworkPath.Root("scope"), &scope)...)
	if response.Diagnostics.HasError() || scope.IsNull() || scope.IsUnknown() {
		return
	}

	var set []string
	hasUnknown := false
	for name, variant := range scope.Attributes() {
		if variant.IsUnknown() {
			hasUnknown = true
		} else if !variant.IsNull() {
			set = append(set, name)
		}
	}

	if len(set) > 1 {
		sort.Strings(set)
		response.Diagnostics.AddAttributeError(
			frameworkPath.Root("scope"),
			"Conflicting scope blocks",
			fmt.Sprintf(
				"At most one of `kubernetes`, `scripts`, `remote_action_rshell`, `slack`, `aws` or `azure` may be set, but %s were.",
				strings.Join(set, ", "),
			),
		)
		return
	}

	if len(set) == 0 {
		if hasUnknown {
			return
		}
		response.Diagnostics.AddAttributeError(
			frameworkPath.Root("scope"),
			"Empty scope block",
			"A configured `scope` block must contain one of `kubernetes`, `scripts`, `remote_action_rshell`, `slack`, `aws` or `azure`. Omit `scope` when the policy has no scope restriction.",
		)
		return
	}

	variant := scope.Attributes()[set[0]].(types.Object)
	rules := variant.Attributes()["rule"].(types.List)
	if !rules.IsUnknown() && len(rules.Elements()) == 0 {
		response.Diagnostics.AddAttributeError(
			frameworkPath.Root("scope").AtName(set[0]).AtName("rule"),
			"Missing scope rule block",
			fmt.Sprintf("A configured `%s` scope must contain at least one `rule` block.", set[0]),
		)
		return
	}

	if actionPattern.IsUnknown() {
		return
	}
	integration := actionPattern.Attributes()["integration"].(types.String)
	if integration.IsNull() || integration.IsUnknown() {
		return
	}

	if want := executionPolicyScopeIntegrations[set[0]]; integration.ValueString() != want {
		response.Diagnostics.AddAttributeError(
			frameworkPath.Root("scope").AtName(set[0]),
			"Scope does not match integration",
			fmt.Sprintf(
				"A `%s` scope requires `action_pattern.integration` to be `%s`, but it is `%s`.",
				set[0], want, integration.ValueString(),
			),
		)
	}
}

func (r *actionExecutionPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Execution Policy resource. Execution policies control which Action Platform actions may run, and where. Each policy pairs an effect (`allow` or `deny`) with a pattern of actions, optionally narrowed to specific Kubernetes namespaces, scripts, remote shell paths, Slack channel names, AWS regions or Azure subscriptions. Targets can further restrict a policy to matching resources, such as agents, Slack workspaces, or cloud accounts.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the execution policy.",
			},
			"effect": schema.StringAttribute{
				Required:    true,
				Description: "Whether the policy allows or denies the matched actions.",
				Validators: []validator.String{
					stringvalidator.OneOf(
						string(datadogV2.EXECUTIONPOLICYEFFECT_ALLOW),
						string(datadogV2.EXECUTIONPOLICYEFFECT_DENY),
					),
				},
			},
			"version": schema.Int32Attribute{
				Computed:    true,
				Description: "The version of the execution policy. Incremented by Datadog on every update.",
			},
			"created_at": schema.StringAttribute{
				Computed:    true,
				Description: "The date and time the execution policy was created, as an RFC3339 timestamp.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_by": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the user who created the execution policy.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "The date and time the execution policy was last updated, as an RFC3339 timestamp.",
			},
			"updated_by": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the user who last updated the execution policy.",
			},
		},
		Blocks: map[string]schema.Block{
			"action_pattern": schema.SingleNestedBlock{
				Description: "The set of actions this policy applies to. Required.",
				Attributes: map[string]schema.Attribute{
					"integration": schema.StringAttribute{
						Required:    true,
						Description: "The integration the actions belong to.",
						Validators: []validator.String{
							stringvalidator.OneOf(
								string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_KUBERNETES),
								string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_SCRIPT),
								string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_REMOTE_ACTION),
								string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_SLACK),
								string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_AWS),
								string(datadogV2.EXECUTIONPOLICYINTEGRATION_INTEGRATION_AZURE),
							),
						},
					},
					"action_fqns": schema.ListAttribute{
						Required:    true,
						ElementType: types.StringType,
						Description: "The fully qualified action names this policy matches. Use `*` to match all actions of the integration, or a fully qualified name prefixed with the integration's action namespace (for example `com.datadoghq.script.*` for the Script integration).",
						Validators: []validator.List{
							listvalidator.SizeAtLeast(1),
						},
					},
				},
			},
			"scope": schema.SingleNestedBlock{
				Description: "Restricts where the policy applies, beyond `action_pattern`. When configured, exactly one of `kubernetes`, `scripts`, `remote_action_rshell`, `slack`, `aws` or `azure` must be set, and it must match `action_pattern.integration`. Omitting this block means the policy has no scope restriction.",
				Attributes: map[string]schema.Attribute{
					"aws": executionPolicyCloudScopeSchema(
						"Restricts the policy to specific AWS regions. Requires `action_pattern.integration` to be `INTEGRATION_AWS`.",
						"The rules restricting the AWS scope to specific regions.",
						"target_regions", "The AWS regions this rule applies to.",
					),
					"azure": executionPolicyCloudScopeSchema(
						"Restricts the policy to specific Azure subscriptions. Requires `action_pattern.integration` to be `INTEGRATION_AZURE`.",
						"The rules restricting the Azure scope to specific subscriptions.",
						"target_subscriptions", "The Azure subscription IDs this rule applies to.",
					),
				},
				Blocks: map[string]schema.Block{
					"kubernetes": schema.SingleNestedBlock{
						Description: "Restricts the policy to specific Kubernetes namespaces. Requires `action_pattern.integration` to be `INTEGRATION_KUBERNETES`.",
						Blocks: map[string]schema.Block{
							"rule": schema.ListNestedBlock{
								Description: "A rule restricting the Kubernetes scope to specific namespaces.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"target_namespaces": schema.ListAttribute{
											Required:    true,
											ElementType: types.StringType,
											Description: "The Kubernetes namespaces this rule applies to.",
											Validators: []validator.List{
												listvalidator.SizeAtLeast(1),
											},
										},
									},
								},
								Validators: []validator.List{
									listvalidator.SizeAtLeast(1),
								},
							},
						},
					},
					"scripts": schema.SingleNestedBlock{
						Description: "Restricts the policy to specific scripts. Requires `action_pattern.integration` to be `INTEGRATION_SCRIPT`.",
						Blocks: map[string]schema.Block{
							"rule": schema.ListNestedBlock{
								Description: "A rule restricting the script scope to specific script names.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"target_script_names": schema.ListAttribute{
											Required:    true,
											ElementType: types.StringType,
											Description: "The script names this rule applies to.",
											Validators: []validator.List{
												listvalidator.SizeAtLeast(1),
											},
										},
									},
								},
								Validators: []validator.List{
									listvalidator.SizeAtLeast(1),
								},
							},
						},
					},
					"remote_action_rshell": schema.SingleNestedBlock{
						Description: "Restricts the policy to specific remote shell paths. Requires `action_pattern.integration` to be `INTEGRATION_REMOTE_ACTION`.",
						Blocks: map[string]schema.Block{
							"rule": schema.ListNestedBlock{
								Description: "A rule restricting remote shell access to specific paths.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"target_paths": schema.ListAttribute{
											Required:    true,
											ElementType: types.StringType,
											Description: "The filesystem paths this rule applies to.",
											Validators: []validator.List{
												listvalidator.SizeAtLeast(1),
											},
										},
										"access": schema.StringAttribute{
											Required:    true,
											Description: "The level of remote shell access granted for the target paths.",
											Validators: []validator.String{
												stringvalidator.OneOf(
													string(datadogV2.EXECUTIONPOLICYREMOTEACTIONRSHELLACCESS_READ_ONLY),
													string(datadogV2.EXECUTIONPOLICYREMOTEACTIONRSHELLACCESS_READ_WRITE),
												),
											},
										},
									},
								},
								Validators: []validator.List{
									listvalidator.SizeAtLeast(1),
								},
							},
						},
					},
					"slack": schema.SingleNestedBlock{
						Description: "Restricts the policy to specific Slack channel names. Requires `action_pattern.integration` to be `INTEGRATION_SLACK`.",
						Blocks: map[string]schema.Block{
							"rule": schema.ListNestedBlock{
								Description: "A rule restricting the Slack scope to specific channel names.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"channel_name_selectors": schema.ListAttribute{
											Required:    true,
											ElementType: types.StringType,
											Description: "The channel name selectors this rule applies to, for example `incident-*`. Use `*` to match any channel name.",
											Validators: []validator.List{
												listvalidator.SizeBetween(1, 100),
												listvalidator.UniqueValues(),
												listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 80)),
											},
										},
									},
								},
								Validators: []validator.List{
									listvalidator.SizeAtLeast(1),
								},
							},
						},
					},
				},
			},
			"target": schema.SetNestedBlock{
				Description: "A target this policy is scoped to, expressed as a set of tags. Each target is matched independently. Omitting all `target` blocks means the policy has no target restriction.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Optional:    true,
							Description: "A human-readable name for the target.",
						},
						"agent_tags": schema.SetAttribute{
							Required:    true,
							ElementType: types.StringType,
							Description: "The tags identifying the target, for example `env:prod` for Agents or `slack_workspace_id:T0123456789` for a Slack workspace. For AWS, use `aws_integration_id:<account-integration-uuid>`. For Azure, use `azure_tenant_id:<tenant-id>` and `azure_client_id:<client-id>`.",
							Validators: []validator.Set{
								setvalidator.SizeAtLeast(1),
							},
						},
					},
				},
			},
		},
	}
}

func executionPolicyCloudScopeSchema(description, ruleDescription, targetName, targetDescription string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: description,
		Attributes: map[string]schema.Attribute{
			"rule": schema.ListNestedAttribute{
				Required:    true,
				Description: ruleDescription,
				Validators:  []validator.List{listvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						targetName: schema.ListAttribute{
							Required:    true,
							ElementType: types.StringType,
							Description: targetDescription,
							Validators:  []validator.List{listvalidator.SizeAtLeast(1)},
						},
					},
				},
			},
		},
	}
}

func (r *actionExecutionPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

func (r *actionExecutionPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan actionExecutionPolicyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	attributes := buildExecutionPolicyWriteAttributes(ctx, &plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	body := datadogV2.NewExecutionPolicyCreateRequest(
		*datadogV2.NewExecutionPolicyCreateRequestData(*attributes, datadogV2.EXECUTIONPOLICYTYPE_EXECUTION_POLICY),
	)

	res, _, err := r.Api.CreateExecutionPolicy(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating execution policy"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating execution policy"))
		return
	}

	updateExecutionPolicyStateFromResponse(ctx, &plan, &res.Data, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *actionExecutionPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state actionExecutionPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	res, httpResp, err := r.Api.GetExecutionPolicy(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading execution policy"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading execution policy"))
		return
	}

	updateExecutionPolicyStateFromResponse(ctx, &state, &res.Data, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *actionExecutionPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state actionExecutionPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	var plan actionExecutionPolicyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	attributes := buildExecutionPolicyWriteAttributes(ctx, &plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	body := datadogV2.NewExecutionPolicyUpdateRequest(
		*datadogV2.NewExecutionPolicyUpdateRequestData(*attributes, id, datadogV2.EXECUTIONPOLICYTYPE_EXECUTION_POLICY),
	)

	res, _, err := r.Api.UpdateExecutionPolicy(r.Auth, id, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating execution policy"))
		return
	}
	if err := utils.CheckForUnparsed(res); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating execution policy"))
		return
	}

	updateExecutionPolicyStateFromResponse(ctx, &plan, &res.Data, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *actionExecutionPolicyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state actionExecutionPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.Api.DeleteExecutionPolicy(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting execution policy"))
	}
}

// setComputedExecutionPolicyState copies the server-owned attributes of a response onto the
// model, leaving every writable attribute untouched.
func setComputedExecutionPolicyState(state *actionExecutionPolicyModel, data *datadogV2.ExecutionPolicyResponseData) {
	state.ID = types.StringValue(data.Id)
	state.Version = types.Int32Value(data.Attributes.Version)
	state.CreatedAt = types.StringValue(data.Attributes.CreatedAt.Format(time.RFC3339))
	state.CreatedBy = types.StringValue(data.Attributes.CreatedBy)
	state.UpdatedAt = types.StringValue(data.Attributes.UpdatedAt.Format(time.RFC3339))
	state.UpdatedBy = types.StringValue(data.Attributes.UpdatedBy)
}

// updateExecutionPolicyStateFromResponse rebuilds the whole model from an API response so that
// state reflects canonical backend values after writes, during refreshes, and for imports.
func updateExecutionPolicyStateFromResponse(ctx context.Context, state *actionExecutionPolicyModel, data *datadogV2.ExecutionPolicyResponseData, diags *diag.Diagnostics) {
	setComputedExecutionPolicyState(state, data)

	attributes := data.Attributes
	state.Name = types.StringValue(attributes.Name)
	state.Effect = types.StringValue(string(attributes.Effect))

	state.ActionPattern = &executionPolicyActionPatternModel{
		Integration: types.StringValue(string(attributes.ActionPattern.Integration)),
		ActionFqns:  executionPolicyStringListValue(ctx, attributes.ActionPattern.ActionFqns, diags),
	}

	state.Scope = flattenExecutionPolicyScope(ctx, attributes.Scope, diags)

	if len(attributes.Targets) == 0 {
		state.Target = nil
	} else {
		targets := make([]*executionPolicyTargetModel, 0, len(attributes.Targets))
		for _, target := range attributes.Targets {
			model := &executionPolicyTargetModel{
				AgentTags: executionPolicyStringSetValue(ctx, target.AgentTags, diags),
			}
			if name, ok := target.GetNameOk(); ok && name != nil {
				model.Name = types.StringValue(*name)
			} else {
				model.Name = types.StringNull()
			}
			targets = append(targets, model)
		}
		state.Target = targets
	}
}

// flattenExecutionPolicyScope maps an API scope onto the model. A nil scope, or one where the
// API echoed an empty object, both mean "no scope restriction" and map to a nil block so that
// Terraform does not see a phantom `scope {}` in state.
func flattenExecutionPolicyScope(ctx context.Context, scope *datadogV2.ExecutionPolicyScope, diags *diag.Diagnostics) *executionPolicyScopeModel {
	if scope == nil {
		return nil
	}

	model := &executionPolicyScopeModel{}

	if scope.Kubernetes != nil {
		rules := make([]*executionPolicyKubernetesScopeRuleModel, 0, len(scope.Kubernetes.Rules))
		for _, rule := range scope.Kubernetes.Rules {
			rules = append(rules, &executionPolicyKubernetesScopeRuleModel{
				TargetNamespaces: executionPolicyStringListValue(ctx, rule.TargetNamespaces, diags),
			})
		}
		model.Kubernetes = &executionPolicyKubernetesScopeModel{Rule: rules}
	}

	if scope.Scripts != nil {
		rules := make([]*executionPolicyScriptScopeRuleModel, 0, len(scope.Scripts.Rules))
		for _, rule := range scope.Scripts.Rules {
			rules = append(rules, &executionPolicyScriptScopeRuleModel{
				TargetScriptNames: executionPolicyStringListValue(ctx, rule.TargetScriptNames, diags),
			})
		}
		model.Scripts = &executionPolicyScriptScopeModel{Rule: rules}
	}

	if scope.RemoteActionRshell != nil {
		rules := make([]*executionPolicyRemoteActionRshellScopeRuleModel, 0, len(scope.RemoteActionRshell.Rules))
		for _, rule := range scope.RemoteActionRshell.Rules {
			rules = append(rules, &executionPolicyRemoteActionRshellScopeRuleModel{
				TargetPaths: executionPolicyStringListValue(ctx, rule.TargetPaths, diags),
				Access:      types.StringValue(string(rule.Access)),
			})
		}
		model.RemoteActionRshell = &executionPolicyRemoteActionRshellScopeModel{Rule: rules}
	}

	if scope.Slack != nil {
		rules := make([]*executionPolicySlackScopeRuleModel, 0, len(scope.Slack.Rules))
		for _, rule := range scope.Slack.Rules {
			rules = append(rules, &executionPolicySlackScopeRuleModel{
				ChannelNameSelectors: executionPolicyStringListValue(ctx, rule.ChannelNameSelectors, diags),
			})
		}
		model.Slack = &executionPolicySlackScopeModel{Rule: rules}
	}

	if scope.Aws != nil {
		rules := make([]*executionPolicyAWSScopeRuleModel, 0, len(scope.Aws.Rules))
		for _, rule := range scope.Aws.Rules {
			rules = append(rules, &executionPolicyAWSScopeRuleModel{
				TargetRegions: executionPolicyStringListValue(ctx, rule.TargetRegions, diags),
			})
		}
		model.AWS = &executionPolicyAWSScopeModel{Rule: rules}
	}

	if scope.Azure != nil {
		rules := make([]*executionPolicyAzureScopeRuleModel, 0, len(scope.Azure.Rules))
		for _, rule := range scope.Azure.Rules {
			rules = append(rules, &executionPolicyAzureScopeRuleModel{
				TargetSubscriptions: executionPolicyStringListValue(ctx, rule.TargetSubscriptions, diags),
			})
		}
		model.Azure = &executionPolicyAzureScopeModel{Rule: rules}
	}

	if model.Kubernetes == nil && model.Scripts == nil && model.RemoteActionRshell == nil && model.Slack == nil && model.AWS == nil && model.Azure == nil {
		return nil
	}
	return model
}

func buildExecutionPolicyWriteAttributes(ctx context.Context, plan *actionExecutionPolicyModel, diags *diag.Diagnostics) *datadogV2.ExecutionPolicyWriteAttributes {
	if plan.ActionPattern == nil {
		diags.AddAttributeError(
			frameworkPath.Root("action_pattern"),
			"Missing action_pattern block",
			"You must specify an action_pattern block.",
		)
		return nil
	}

	actionPattern := datadogV2.NewExecutionPolicyActionPattern(
		executionPolicyStringSlice(ctx, plan.ActionPattern.ActionFqns, diags),
		datadogV2.ExecutionPolicyIntegration(plan.ActionPattern.Integration.ValueString()),
	)

	attributes := datadogV2.NewExecutionPolicyWriteAttributes(
		*actionPattern,
		datadogV2.ExecutionPolicyEffect(plan.Effect.ValueString()),
		plan.Name.ValueString(),
	)

	if scope := expandExecutionPolicyScope(ctx, plan.Scope, diags); scope != nil {
		attributes.SetScope(*scope)
	}

	if len(plan.Target) > 0 {
		targets := make([]datadogV2.ExecutionPolicyTarget, 0, len(plan.Target))
		for _, target := range plan.Target {
			apiTarget := datadogV2.NewExecutionPolicyTarget(
				executionPolicyStringSetSlice(ctx, target.AgentTags, diags),
			)
			if !target.Name.IsNull() && !target.Name.IsUnknown() {
				apiTarget.SetName(target.Name.ValueString())
			}
			targets = append(targets, *apiTarget)
		}
		attributes.SetTargets(targets)
	}

	return attributes
}

func expandExecutionPolicyScope(ctx context.Context, scope *executionPolicyScopeModel, diags *diag.Diagnostics) *datadogV2.ExecutionPolicyScope {
	if scope == nil {
		return nil
	}

	apiScope := datadogV2.NewExecutionPolicyScope()
	set := false

	if scope.Kubernetes != nil {
		rules := make([]datadogV2.ExecutionPolicyKubernetesScopeRule, 0, len(scope.Kubernetes.Rule))
		for _, rule := range scope.Kubernetes.Rule {
			rules = append(rules, *datadogV2.NewExecutionPolicyKubernetesScopeRule(
				executionPolicyStringSlice(ctx, rule.TargetNamespaces, diags),
			))
		}
		apiScope.SetKubernetes(*datadogV2.NewExecutionPolicyKubernetesScope(rules))
		set = true
	}

	if scope.Scripts != nil {
		rules := make([]datadogV2.ExecutionPolicyScriptScopeRule, 0, len(scope.Scripts.Rule))
		for _, rule := range scope.Scripts.Rule {
			rules = append(rules, *datadogV2.NewExecutionPolicyScriptScopeRule(
				executionPolicyStringSlice(ctx, rule.TargetScriptNames, diags),
			))
		}
		apiScope.SetScripts(*datadogV2.NewExecutionPolicyScriptScope(rules))
		set = true
	}

	if scope.RemoteActionRshell != nil {
		rules := make([]datadogV2.ExecutionPolicyRemoteActionRshellScopeRule, 0, len(scope.RemoteActionRshell.Rule))
		for _, rule := range scope.RemoteActionRshell.Rule {
			rules = append(rules, *datadogV2.NewExecutionPolicyRemoteActionRshellScopeRule(
				datadogV2.ExecutionPolicyRemoteActionRshellAccess(rule.Access.ValueString()),
				executionPolicyStringSlice(ctx, rule.TargetPaths, diags),
			))
		}
		apiScope.SetRemoteActionRshell(*datadogV2.NewExecutionPolicyRemoteActionRshellScope(rules))
		set = true
	}

	if scope.Slack != nil {
		rules := make([]datadogV2.ExecutionPolicySlackScopeRule, 0, len(scope.Slack.Rule))
		for _, rule := range scope.Slack.Rule {
			rules = append(rules, *datadogV2.NewExecutionPolicySlackScopeRule(
				executionPolicyStringSlice(ctx, rule.ChannelNameSelectors, diags),
			))
		}
		apiScope.SetSlack(*datadogV2.NewExecutionPolicySlackScope(rules))
		set = true
	}

	if scope.AWS != nil {
		rules := make([]datadogV2.ExecutionPolicyAWSScopeRule, 0, len(scope.AWS.Rule))
		for _, rule := range scope.AWS.Rule {
			rules = append(rules, *datadogV2.NewExecutionPolicyAWSScopeRule(
				executionPolicyStringSlice(ctx, rule.TargetRegions, diags),
			))
		}
		apiScope.SetAws(*datadogV2.NewExecutionPolicyAWSScope(rules))
		set = true
	}

	if scope.Azure != nil {
		rules := make([]datadogV2.ExecutionPolicyAzureScopeRule, 0, len(scope.Azure.Rule))
		for _, rule := range scope.Azure.Rule {
			rules = append(rules, *datadogV2.NewExecutionPolicyAzureScopeRule(
				executionPolicyStringSlice(ctx, rule.TargetSubscriptions, diags),
			))
		}
		apiScope.SetAzure(*datadogV2.NewExecutionPolicyAzureScope(rules))
		set = true
	}

	if !set {
		return nil
	}
	return apiScope
}

func executionPolicyStringSlice(ctx context.Context, list types.List, diags *diag.Diagnostics) []string {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(list.ElementsAs(ctx, &out, false)...)
	return out
}

func executionPolicyStringListValue(ctx context.Context, values []string, diags *diag.Diagnostics) types.List {
	list, d := types.ListValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return list
}

func executionPolicyStringSetSlice(ctx context.Context, set types.Set, diags *diag.Diagnostics) []string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(set.ElementsAs(ctx, &out, false)...)
	return out
}

func executionPolicyStringSetValue(ctx context.Context, values []string, diags *diag.Diagnostics) types.Set {
	set, d := types.SetValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return set
}
