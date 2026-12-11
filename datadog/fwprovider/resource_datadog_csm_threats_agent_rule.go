package fwprovider

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"net/http"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/customtypes"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// The API locks a policy (423) while a managed deployment of it is in progress.
const csmThreatsLockedRetryTimeout = 1 * time.Minute

var (
	csmThreatsMutex sync.Mutex
	_               resource.ResourceWithConfigure   = &csmThreatsAgentRuleResource{}
	_               resource.ResourceWithImportState = &csmThreatsAgentRuleResource{}
)

func retryOnCSMThreatsLocked(ctx context.Context, timeout time.Duration, call func() (*http.Response, error)) error {
	return retry.RetryContext(ctx, timeout, func() *retry.RetryError {
		httpResp, err := call()
		if err == nil {
			return nil
		}
		if httpResp != nil && httpResp.StatusCode == http.StatusLocked {
			return retry.RetryableError(err)
		}
		return retry.NonRetryableError(err)
	})
}

type csmThreatsAgentRuleResource struct {
	api  *datadogV2.CSMThreatsApi
	auth context.Context
}

type csmThreatsAgentRuleModel struct {
	Id          types.String                     `tfsdk:"id"`
	PolicyId    types.String                     `tfsdk:"policy_id"`
	Name        types.String                     `tfsdk:"name"`
	Description types.String                     `tfsdk:"description"`
	Enabled     types.Bool                       `tfsdk:"enabled"`
	Expression  customtypes.TrimSpaceStringValue `tfsdk:"expression"`
	ProductTags types.Set                        `tfsdk:"product_tags"`
	Actions     []ActionModel                    `tfsdk:"actions"`
	Silent      types.Bool                       `tfsdk:"silent"`
}

type ActionModel struct {
	Set           *SetActionModel           `tfsdk:"set"`
	Hash          *HashActionModel          `tfsdk:"hash"`
	Kill          *KillActionModel          `tfsdk:"kill"`
	NetworkFilter *NetworkFilterActionModel `tfsdk:"network_filter"`
}

type SetActionModel struct {
	Name         types.String `tfsdk:"name"`
	Value        types.String `tfsdk:"value"`
	Field        types.String `tfsdk:"field"`
	Append       types.Bool   `tfsdk:"append"`
	Size         types.Int64  `tfsdk:"size"`
	Ttl          types.Int64  `tfsdk:"ttl"`
	Scope        types.String `tfsdk:"scope"`
	Expression   types.String `tfsdk:"expression"`
	Inherited    types.Bool   `tfsdk:"inherited"`
	DefaultValue types.String `tfsdk:"default_value"`
}

type HashActionModel struct {
	Field types.String `tfsdk:"field"`
}

type KillActionModel struct {
	Signal                    types.String `tfsdk:"signal"`
	Scope                     types.String `tfsdk:"scope"`
	DisableContainerDisarmer  types.Bool   `tfsdk:"disable_container_disarmer"`
	DisableExecutableDisarmer types.Bool   `tfsdk:"disable_executable_disarmer"`
}

type NetworkFilterActionModel struct {
	Filter types.String `tfsdk:"filter"`
	Policy types.String `tfsdk:"policy"`
	Scope  types.String `tfsdk:"scope"`
}

func NewCSMThreatsAgentRuleResource() resource.Resource {
	return &csmThreatsAgentRuleResource{}
}

func (r *csmThreatsAgentRuleResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "csm_threats_agent_rule"
}

func (r *csmThreatsAgentRuleResource) Configure(ctx context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.api = providerData.DatadogApiInstances.GetCSMThreatsApiV2()
	r.auth = providerData.Auth
}

func (r *csmThreatsAgentRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Workload Protection (CSM Threats) Agent Rule API resource.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"policy_id": schema.StringAttribute{
				Optional:    true,
				Description: "The ID of the agent policy in which the rule is saved",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the Agent rule.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "A description for the Agent rule.",
				Computed:    true,
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Description: "Indicates whether the Agent rule is enabled. Must not be used without policy_id.",
				Computed:    true,
			},
			"expression": schema.StringAttribute{
				Required:    true,
				Description: "The SECL expression of the Agent rule",
				CustomType:  customtypes.TrimSpaceStringType{},
			},
			"product_tags": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "The list of product tags associated with the rule",
				Computed:    true,
			},
			"silent": schema.BoolAttribute{
				Optional:    true,
				Description: "Indicates whether the Agent rule is silent.",
				Computed:    true,
			},
		},
		Blocks: map[string]schema.Block{
			"actions": schema.ListNestedBlock{
				Description: "The list of actions the rule can perform. Each block holds one action type: set, hash, kill or network_filter.",
				NestedObject: schema.NestedBlockObject{
					Blocks: map[string]schema.Block{
						"set": schema.SingleNestedBlock{
							Description: "Set action configuration",
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									Optional:    true,
									Description: "The name of the set action",
								},
								"value": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The value to set",
								},
								"field": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The field to get the value from",
								},
								"append": schema.BoolAttribute{
									Optional:    true,
									Computed:    true,
									Description: "Whether to append to the set",
								},
								"size": schema.Int64Attribute{
									Optional:    true,
									Computed:    true,
									Description: "The maximum size of the set",
								},
								"ttl": schema.Int64Attribute{
									Optional:    true,
									Computed:    true,
									Description: "The time to live for the set in nanoseconds",
								},
								"scope": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The scope of the set action (process, container, cgroup, or empty)",
								},
								"expression": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The expression to use for the set action",
								},
								"inherited": schema.BoolAttribute{
									Optional:    true,
									Computed:    true,
									Description: "Whether the set action is inherited",
								},
								"default_value": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The default value to set",
								},
							},
						},
						"hash": schema.SingleNestedBlock{
							Description: "Hash action configuration",
							Attributes: map[string]schema.Attribute{
								"field": schema.StringAttribute{
									Optional:    true,
									Description: "The field to hash",
								},
							},
						},
						"kill": schema.SingleNestedBlock{
							Description: "Kill action configuration. Kills the process that triggered the rule.",
							Attributes: map[string]schema.Attribute{
								"signal": schema.StringAttribute{
									Optional:    true,
									Description: "The signal to send to the process, for example SIGKILL or SIGTERM. Required in a kill action.",
								},
								"scope": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The scope of the kill action.",
									Validators: []validator.String{
										stringvalidator.OneOf("process", "cgroup"),
									},
								},
								"disable_container_disarmer": schema.BoolAttribute{
									Optional:    true,
									Computed:    true,
									Description: "Whether to disable the container disarmer, which stops the kill action when too many distinct containers trigger it.",
								},
								"disable_executable_disarmer": schema.BoolAttribute{
									Optional:    true,
									Computed:    true,
									Description: "Whether to disable the executable disarmer, which stops the kill action when too many distinct executables trigger it.",
								},
							},
						},
						"network_filter": schema.SingleNestedBlock{
							Description: "Network filter (network isolation) action configuration. Drops or allows the network traffic that matches a BPF filter.",
							Attributes: map[string]schema.Attribute{
								"filter": schema.StringAttribute{
									Optional:    true,
									Description: "The BPF filter expression that selects the network traffic, for example `tcp port 4444`. Required in a network_filter action.",
								},
								"policy": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The policy to apply to the matching network traffic.",
									Validators: []validator.String{
										stringvalidator.OneOf("drop", "allow"),
									},
								},
								"scope": schema.StringAttribute{
									Optional:    true,
									Computed:    true,
									Description: "The scope of the network filter action.",
									Validators: []validator.String{
										stringvalidator.OneOf("process", "cgroup"),
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (r *csmThreatsAgentRuleResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	result := strings.SplitN(request.ID, ":", 2)

	if len(result) == 2 {
		response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("policy_id"), result[0])...)
		response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), result[1])...)
	} else if len(result) == 1 {
		response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), result[0])...)
	} else {
		response.Diagnostics.AddError("unexpected import format", "expected '<policy_id>:<rule_id>' or '<rule_id>'")
	}
}

// validateActions validates the actions list
func (r *csmThreatsAgentRuleResource) validateActions(_ context.Context, actions []ActionModel) diag.Diagnostics {
	var diags diag.Diagnostics

	networkFilterCount := 0
	for _, action := range actions {
		if action.NetworkFilter != nil {
			networkFilterCount++
		}
	}
	// The API keeps only the last network_filter action, which breaks state consistency
	if networkFilterCount > 1 {
		diags.AddError(
			"Invalid Configuration",
			fmt.Sprintf("Only one network_filter action is allowed per rule, got %d.", networkFilterCount),
		)
	}

	for i, action := range actions {
		// Check that exactly one action type is set
		hasSet := action.Set != nil
		hasHash := action.Hash != nil
		hasKill := action.Kill != nil
		hasNetworkFilter := action.NetworkFilter != nil

		if !hasSet && !hasHash && !hasKill && !hasNetworkFilter {
			diags.AddError(
				"Missing Action Type",
				fmt.Sprintf("Action %d: At least one action type (set, hash, kill or network_filter) must be specified.", i),
			)
			continue
		}

		// Validate set action if present
		if hasSet {
			// Check that set name is provided and not empty
			if action.Set.Name.IsNull() || action.Set.Name.IsUnknown() || action.Set.Name.ValueString() == "" {
				diags.AddError(
					"Missing Required Field",
					fmt.Sprintf("Action %d: 'name' is required in the set action configuration.", i),
				)
				continue
			}

			// Check that exactly one of value, field is set
			hasValue := !action.Set.Value.IsNull() && !action.Set.Value.IsUnknown() && action.Set.Value.ValueString() != ""
			hasField := !action.Set.Field.IsNull() && !action.Set.Field.IsUnknown() && action.Set.Field.ValueString() != ""
			hasExpression := !action.Set.Expression.IsNull() && !action.Set.Expression.IsUnknown() && action.Set.Expression.ValueString() != ""
			hasDefaultValue := !action.Set.DefaultValue.IsNull() && !action.Set.DefaultValue.IsUnknown() && action.Set.DefaultValue.ValueString() != ""

			var count int
			if hasValue {
				count++
			}
			if hasField {
				count++
			}
			if hasExpression {
				count++
			}

			if count == 0 {
				diags.AddError(
					"Missing Required Field",
					fmt.Sprintf("Action %d: One of 'value', 'field' or 'expression' must be set in the set action configuration.", i),
				)
				continue
			}

			if count > 1 {
				diags.AddError(
					"Invalid Configuration",
					fmt.Sprintf("Action %d: Only one of 'value', 'field' or 'expression' can be set in the set action configuration.", i),
				)
				continue
			}

			if hasDefaultValue && hasValue {
				diags.AddError(
					"Invalid Configuration",
					fmt.Sprintf("Action %d: 'default_value' and 'value' cannot be set at the same time.", i),
				)
				continue
			}

			// Validate scope if set
			if !action.Set.Scope.IsNull() && !action.Set.Scope.IsUnknown() {
				scope := action.Set.Scope.ValueString()
				if scope != "" && scope != "process" && scope != "container" && scope != "cgroup" {
					diags.AddError(
						"Invalid Configuration",
						fmt.Sprintf("Action %d: 'scope' must be one of: 'process', 'container', 'cgroup', or empty.", i),
					)
					continue
				}
			}
		}

		// Hash action validation (currently no specific validation needed)
		if hasHash {
			if action.Hash.Field.IsNull() || action.Hash.Field.IsUnknown() || action.Hash.Field.ValueString() == "" {
				diags.AddError(
					"Missing Required Field",
					fmt.Sprintf("Action %d: 'field' is required in the hash action configuration.", i),
				)
				continue
			}
		}

		if hasKill && !isNonEmptyKnownString(action.Kill.Signal) {
			diags.AddError(
				"Missing Required Field",
				fmt.Sprintf("Action %d: 'signal' is required in the kill action configuration.", i),
			)
			continue
		}

		if hasNetworkFilter && !isNonEmptyKnownString(action.NetworkFilter.Filter) {
			diags.AddError(
				"Missing Required Field",
				fmt.Sprintf("Action %d: 'filter' is required in the network_filter action configuration.", i),
			)
			continue
		}
	}

	return diags
}

func (r *csmThreatsAgentRuleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state csmThreatsAgentRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Validate actions
	response.Diagnostics.Append(r.validateActions(ctx, state.Actions)...)
	if response.Diagnostics.HasError() {
		return
	}

	csmThreatsMutex.Lock()
	defer csmThreatsMutex.Unlock()

	agentRulePayload, err := r.buildCreateCSMThreatsAgentRulePayload(&state)
	if err != nil {
		response.Diagnostics.AddError("error while parsing resource", err.Error())
		return
	}

	var res datadogV2.CloudWorkloadSecurityAgentRuleResponse
	err = retryOnCSMThreatsLocked(ctx, csmThreatsLockedRetryTimeout, func() (*http.Response, error) {
		var httpResp *http.Response
		var callErr error
		res, httpResp, callErr = r.api.CreateCSMThreatsAgentRule(r.auth, *agentRulePayload)
		return httpResp, callErr
	})
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating agent rule"))
		return
	}
	if err := utils.CheckForUnparsed(response); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}

	r.updateStateFromResponse(ctx, &state, &res)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *csmThreatsAgentRuleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state csmThreatsAgentRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	csmThreatsMutex.Lock()
	defer csmThreatsMutex.Unlock()

	agentRuleId := state.Id.ValueString()

	var res datadogV2.CloudWorkloadSecurityAgentRuleResponse
	var httpResp *http.Response
	var err error
	if !state.PolicyId.IsNull() && !state.PolicyId.IsUnknown() {
		policyId := state.PolicyId.ValueString()
		res, httpResp, err = r.api.GetCSMThreatsAgentRule(r.auth, agentRuleId, *datadogV2.NewGetCSMThreatsAgentRuleOptionalParameters().WithPolicyId(policyId))
	} else {
		res, httpResp, err = r.api.GetCSMThreatsAgentRule(r.auth, agentRuleId)
	}

	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error fetching agent rule"))
		return
	}
	if err := utils.CheckForUnparsed(response); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}

	r.updateStateFromResponse(ctx, &state, &res)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *csmThreatsAgentRuleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state csmThreatsAgentRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Validate actions
	response.Diagnostics.Append(r.validateActions(ctx, state.Actions)...)
	if response.Diagnostics.HasError() {
		return
	}

	csmThreatsMutex.Lock()
	defer csmThreatsMutex.Unlock()

	agentRulePayload, err := r.buildUpdateCSMThreatsAgentRulePayload(&state)
	if err != nil {
		response.Diagnostics.AddError("error while parsing resource", err.Error())
		return
	}

	var res datadogV2.CloudWorkloadSecurityAgentRuleResponse
	err = retryOnCSMThreatsLocked(ctx, csmThreatsLockedRetryTimeout, func() (*http.Response, error) {
		var httpResp *http.Response
		var callErr error
		res, httpResp, callErr = r.api.UpdateCSMThreatsAgentRule(r.auth, state.Id.ValueString(), *agentRulePayload)
		return httpResp, callErr
	})
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating agent rule"))
		return
	}
	if err := utils.CheckForUnparsed(response); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "response contains unparsed object"))
		return
	}

	r.updateStateFromResponse(ctx, &state, &res)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *csmThreatsAgentRuleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state csmThreatsAgentRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	csmThreatsMutex.Lock()
	defer csmThreatsMutex.Unlock()

	id := state.Id.ValueString()

	var httpResp *http.Response
	err := retryOnCSMThreatsLocked(ctx, csmThreatsLockedRetryTimeout, func() (*http.Response, error) {
		var callErr error
		if !state.PolicyId.IsNull() && !state.PolicyId.IsUnknown() {
			policyId := state.PolicyId.ValueString()
			httpResp, callErr = r.api.DeleteCSMThreatsAgentRule(r.auth, id, *datadogV2.NewDeleteCSMThreatsAgentRuleOptionalParameters().WithPolicyId(policyId))
		} else {
			httpResp, callErr = r.api.DeleteCSMThreatsAgentRule(r.auth, id)
		}
		return httpResp, callErr
	})

	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting agent rule"))
		return
	}
}

func (r *csmThreatsAgentRuleResource) buildCreateCSMThreatsAgentRulePayload(state *csmThreatsAgentRuleModel) (*datadogV2.CloudWorkloadSecurityAgentRuleCreateRequest, error) {
	_, policyId, name, description, enabled, expression, productTags, silent := r.extractAgentRuleAttributesFromResource(state)

	attributes := datadogV2.CloudWorkloadSecurityAgentRuleCreateAttributes{}
	attributes.Expression = expression
	attributes.Name = name
	attributes.Description = description
	attributes.Enabled = &enabled
	attributes.PolicyId = policyId
	attributes.ProductTags = productTags
	attributes.Silent = &silent

	// Initialize empty actions array - this ensures we always send the actions field
	outActions := make([]datadogV2.CloudWorkloadSecurityAgentRuleAction, 0)

	// Only populate actions if there are any configured
	if state.Actions != nil {
		for _, a := range state.Actions {
			if a.Set != nil {
				action := datadogV2.CloudWorkloadSecurityAgentRuleAction{}

				sa := datadogV2.CloudWorkloadSecurityAgentRuleActionSet{}
				if !a.Set.Name.IsNull() && !a.Set.Name.IsUnknown() {
					name := a.Set.Name.ValueString()
					sa.Name = &name
				}
				if !a.Set.Field.IsNull() && !a.Set.Field.IsUnknown() {
					field := a.Set.Field.ValueString()
					sa.Field = &field
				}
				if !a.Set.Value.IsNull() && !a.Set.Value.IsUnknown() {
					value := a.Set.Value.ValueString()
					valueObj := datadogV2.StringAsCloudWorkloadSecurityAgentRuleActionSetValue(&value)
					sa.Value = &valueObj
				}
				if !a.Set.Append.IsNull() && !a.Set.Append.IsUnknown() {
					append := a.Set.Append.ValueBool()
					sa.Append = &append
				}
				if !a.Set.Size.IsNull() && !a.Set.Size.IsUnknown() {
					size := a.Set.Size.ValueInt64()
					sa.Size = &size
				}
				if !a.Set.Ttl.IsNull() && !a.Set.Ttl.IsUnknown() {
					ttl := a.Set.Ttl.ValueInt64()
					sa.Ttl = &ttl
				}
				if !a.Set.Scope.IsNull() && !a.Set.Scope.IsUnknown() {
					scope := a.Set.Scope.ValueString()
					sa.Scope = &scope
				}
				if !a.Set.Expression.IsNull() && !a.Set.Expression.IsUnknown() {
					expression := a.Set.Expression.ValueString()
					sa.Expression = &expression
				}
				if !a.Set.Inherited.IsNull() && !a.Set.Inherited.IsUnknown() {
					inherited := a.Set.Inherited.ValueBool()
					sa.Inherited = &inherited
				}
				if !a.Set.DefaultValue.IsNull() && !a.Set.DefaultValue.IsUnknown() {
					defaultValue := a.Set.DefaultValue.ValueString()
					sa.DefaultValue = &defaultValue
				}
				action.Set = &sa

				outActions = append(outActions, action)
			}

			if a.Hash != nil {
				action := datadogV2.CloudWorkloadSecurityAgentRuleAction{}

				ha := datadogV2.NewCloudWorkloadSecurityAgentRuleActionHash()
				if !a.Hash.Field.IsNull() && !a.Hash.Field.IsUnknown() {
					field := a.Hash.Field.ValueString()
					ha.Field = &field
				}
				action.Hash = ha

				outActions = append(outActions, action)
			}

			if a.Kill != nil {
				outActions = append(outActions, datadogV2.CloudWorkloadSecurityAgentRuleAction{Kill: buildKillAction(a.Kill)})
			}

			if a.NetworkFilter != nil {
				outActions = append(outActions, datadogV2.CloudWorkloadSecurityAgentRuleAction{NetworkFilter: buildNetworkFilterAction(a.NetworkFilter)})
			}
		}
	}

	// Always set actions field - empty slice will remove all actions from API
	attributes.Actions = outActions

	data := datadogV2.NewCloudWorkloadSecurityAgentRuleCreateData(attributes, datadogV2.CLOUDWORKLOADSECURITYAGENTRULETYPE_AGENT_RULE)
	return datadogV2.NewCloudWorkloadSecurityAgentRuleCreateRequest(*data), nil
}

func (r *csmThreatsAgentRuleResource) buildUpdateCSMThreatsAgentRulePayload(state *csmThreatsAgentRuleModel) (*datadogV2.CloudWorkloadSecurityAgentRuleUpdateRequest, error) {
	agentRuleId, policyId, _, description, enabled, expression, productTags, silent := r.extractAgentRuleAttributesFromResource(state)

	attributes := datadogV2.CloudWorkloadSecurityAgentRuleUpdateAttributes{}
	attributes.Expression = &expression
	attributes.Description = description
	attributes.Enabled = &enabled
	attributes.PolicyId = policyId
	attributes.ProductTags = productTags
	attributes.Silent = &silent
	// Initialize empty actions array - this ensures we always send the actions field
	outActions := make([]datadogV2.CloudWorkloadSecurityAgentRuleAction, 0)

	// Only populate actions if there are any configured
	if state.Actions != nil {
		for _, a := range state.Actions {
			if a.Set != nil {
				action := datadogV2.CloudWorkloadSecurityAgentRuleAction{}

				sa := datadogV2.CloudWorkloadSecurityAgentRuleActionSet{}
				if !a.Set.Name.IsNull() && !a.Set.Name.IsUnknown() {
					name := a.Set.Name.ValueString()
					sa.Name = &name
				}
				if !a.Set.Field.IsNull() && !a.Set.Field.IsUnknown() {
					field := a.Set.Field.ValueString()
					sa.Field = &field
				}
				if !a.Set.Value.IsNull() && !a.Set.Value.IsUnknown() {
					value := a.Set.Value.ValueString()
					valueObj := datadogV2.StringAsCloudWorkloadSecurityAgentRuleActionSetValue(&value)
					sa.Value = &valueObj
				}
				if !a.Set.Append.IsNull() && !a.Set.Append.IsUnknown() {
					append := a.Set.Append.ValueBool()
					sa.Append = &append
				}
				if !a.Set.Size.IsNull() && !a.Set.Size.IsUnknown() {
					size := a.Set.Size.ValueInt64()
					sa.Size = &size
				}
				if !a.Set.Ttl.IsNull() && !a.Set.Ttl.IsUnknown() {
					ttl := a.Set.Ttl.ValueInt64()
					sa.Ttl = &ttl
				}
				if !a.Set.Scope.IsNull() && !a.Set.Scope.IsUnknown() {
					scope := a.Set.Scope.ValueString()
					sa.Scope = &scope
				}
				if !a.Set.Expression.IsNull() && !a.Set.Expression.IsUnknown() {
					expression := a.Set.Expression.ValueString()
					sa.Expression = &expression
				}
				if !a.Set.Inherited.IsNull() && !a.Set.Inherited.IsUnknown() {
					inherited := a.Set.Inherited.ValueBool()
					sa.Inherited = &inherited
				}
				if !a.Set.DefaultValue.IsNull() && !a.Set.DefaultValue.IsUnknown() {
					defaultValue := a.Set.DefaultValue.ValueString()
					sa.DefaultValue = &defaultValue
				}
				action.Set = &sa

				outActions = append(outActions, action)
			}

			if a.Hash != nil {
				action := datadogV2.CloudWorkloadSecurityAgentRuleAction{}

				ha := datadogV2.NewCloudWorkloadSecurityAgentRuleActionHash()
				if !a.Hash.Field.IsNull() && !a.Hash.Field.IsUnknown() {
					field := a.Hash.Field.ValueString()
					ha.Field = &field
				}
				action.Hash = ha

				outActions = append(outActions, action)
			}

			if a.Kill != nil {
				outActions = append(outActions, datadogV2.CloudWorkloadSecurityAgentRuleAction{Kill: buildKillAction(a.Kill)})
			}

			if a.NetworkFilter != nil {
				outActions = append(outActions, datadogV2.CloudWorkloadSecurityAgentRuleAction{NetworkFilter: buildNetworkFilterAction(a.NetworkFilter)})
			}
		}
	}

	// Always set actions field - empty slice will remove all actions from API
	attributes.Actions = outActions

	data := datadogV2.NewCloudWorkloadSecurityAgentRuleUpdateData(attributes, datadogV2.CLOUDWORKLOADSECURITYAGENTRULETYPE_AGENT_RULE)
	data.Id = &agentRuleId
	return datadogV2.NewCloudWorkloadSecurityAgentRuleUpdateRequest(*data), nil
}

func (r *csmThreatsAgentRuleResource) extractAgentRuleAttributesFromResource(state *csmThreatsAgentRuleModel) (string, *string, string, *string, bool, string, []string, bool) {
	// Mandatory fields
	id := state.Id.ValueString()
	name := state.Name.ValueString()

	// Optional fields
	var policyId *string
	if !state.PolicyId.IsNull() && !state.PolicyId.IsUnknown() {
		val := state.PolicyId.ValueString()
		policyId = &val
	}

	enabled := state.Enabled.ValueBool()
	expression := state.Expression.ValueString()
	description := state.Description.ValueStringPointer()
	silent := state.Silent.ValueBool()
	var productTags []string
	if !state.ProductTags.IsNull() && !state.ProductTags.IsUnknown() {
		for _, tag := range state.ProductTags.Elements() {
			tagStr, ok := tag.(types.String)
			if !ok {
				return "", nil, "", nil, false, "", nil, false
			}
			productTags = append(productTags, tagStr.ValueString())
		}
	}

	return id, policyId, name, description, enabled, expression, productTags, silent
}

func (r *csmThreatsAgentRuleResource) updateStateFromResponse(ctx context.Context, state *csmThreatsAgentRuleModel, res *datadogV2.CloudWorkloadSecurityAgentRuleResponse) {
	state.Id = types.StringValue(res.Data.GetId())

	attributes := res.Data.Attributes

	state.Name = types.StringValue(attributes.GetName())
	if attributes.Description != nil {
		state.Description = types.StringValue(*attributes.Description)
	} else {
		state.Description = types.StringNull()
	}
	if attributes.Enabled != nil {
		state.Enabled = types.BoolValue(*attributes.Enabled)
	} else {
		state.Enabled = types.BoolNull()
	}
	state.Expression = customtypes.TrimSpaceStringValue{
		StringValue: types.StringValue(attributes.GetExpression()),
	}
	if attributes.Silent != nil {
		state.Silent = types.BoolValue(*attributes.Silent)
	} else {
		state.Silent = types.BoolNull()
	}

	tags := attributes.GetProductTags()
	if len(tags) > 0 {
		state.ProductTags, _ = types.SetValueFrom(ctx, types.StringType, tags)
	} else {
		state.ProductTags = types.SetNull(types.StringType)
	}

	var actions []ActionModel
	for _, act := range res.Data.Attributes.GetActions() {
		action := ActionModel{}

		if act.Set != nil {
			setAction := &SetActionModel{}
			s := act.Set

			if s.Name != nil {
				setAction.Name = types.StringValue(*s.Name)
			} else {
				setAction.Name = types.StringNull()
			}
			if s.Field != nil {
				setAction.Field = types.StringValue(*s.Field)
			} else {
				setAction.Field = types.StringNull()
			}
			if s.Value != nil {
				// Handle different value types from API
				if s.Value.Bool != nil {
					setAction.Value = types.StringValue(fmt.Sprintf("%t", *s.Value.Bool))
				} else if s.Value.String != nil {
					setAction.Value = types.StringValue(*s.Value.String)
				} else if s.Value.Int32 != nil {
					setAction.Value = types.StringValue(fmt.Sprintf("%d", *s.Value.Int32))
				} else {
					setAction.Value = types.StringNull()
				}
			} else {
				setAction.Value = types.StringNull()
			}
			// Handle append with proper default when not returned by API
			if s.Append != nil {
				setAction.Append = types.BoolValue(*s.Append)
			} else {
				// Use false as default when API doesn't return append value
				setAction.Append = types.BoolValue(false)
			}
			if s.Size != nil {
				setAction.Size = types.Int64Value(*s.Size)
			} else {
				// Use 0 as default when API doesn't return size value
				setAction.Size = types.Int64Value(0)
			}
			if s.Ttl != nil {
				setAction.Ttl = types.Int64Value(*s.Ttl)
			} else {
				// Use 0 as default when API doesn't return ttl value
				setAction.Ttl = types.Int64Value(0)
			}
			if s.Scope != nil {
				setAction.Scope = types.StringValue(*s.Scope)
			} else {
				// Use empty string as default when API returns null for scope
				setAction.Scope = types.StringValue("")
			}
			if s.Expression != nil {
				setAction.Expression = types.StringValue(*s.Expression)
			} else {
				setAction.Expression = types.StringNull()
			}
			if s.Inherited != nil {
				setAction.Inherited = types.BoolValue(*s.Inherited)
			} else {
				setAction.Inherited = types.BoolValue(false)
			}
			if s.DefaultValue != nil {
				setAction.DefaultValue = types.StringValue(*s.DefaultValue)
			} else {
				setAction.DefaultValue = types.StringNull()
			}
			action.Set = setAction
		}

		if act.Hash != nil {
			hashAction := &HashActionModel{}
			h := act.Hash

			if h.Field != nil {
				hashAction.Field = types.StringValue(*h.Field)
			} else {
				hashAction.Field = types.StringNull()
			}
			action.Hash = hashAction
		}

		if act.Kill != nil {
			action.Kill = flattenKillAction(act.Kill)
		}

		if act.NetworkFilter != nil {
			action.NetworkFilter = flattenNetworkFilterAction(act.NetworkFilter)
		}

		actions = append(actions, action)
	}

	state.Actions = actions
}

func isNonEmptyKnownString(v types.String) bool {
	return !v.IsNull() && !v.IsUnknown() && v.ValueString() != ""
}

func knownStringPointer(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func knownBoolPointer(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	b := v.ValueBool()
	return &b
}

func boolValueOrFalse(v *bool) types.Bool {
	if v == nil {
		return types.BoolValue(false)
	}
	return types.BoolValue(*v)
}

func buildKillAction(k *KillActionModel) *datadogV2.CloudWorkloadSecurityAgentRuleKill {
	ka := datadogV2.NewCloudWorkloadSecurityAgentRuleKill()
	ka.Signal = knownStringPointer(k.Signal)
	ka.Scope = knownStringPointer(k.Scope)
	ka.DisableContainerDisarmer = knownBoolPointer(k.DisableContainerDisarmer)
	ka.DisableExecutableDisarmer = knownBoolPointer(k.DisableExecutableDisarmer)
	return ka
}

func buildNetworkFilterAction(n *NetworkFilterActionModel) *datadogV2.CloudWorkloadSecurityAgentRuleActionNetworkFilter {
	nf := datadogV2.NewCloudWorkloadSecurityAgentRuleActionNetworkFilter()
	nf.Filter = knownStringPointer(n.Filter)
	nf.Policy = knownStringPointer(n.Policy)
	nf.Scope = knownStringPointer(n.Scope)
	return nf
}

func flattenKillAction(k *datadogV2.CloudWorkloadSecurityAgentRuleKill) *KillActionModel {
	return &KillActionModel{
		Signal:                    types.StringPointerValue(k.Signal),
		Scope:                     types.StringPointerValue(k.Scope),
		DisableContainerDisarmer:  boolValueOrFalse(k.DisableContainerDisarmer),
		DisableExecutableDisarmer: boolValueOrFalse(k.DisableExecutableDisarmer),
	}
}

func flattenNetworkFilterAction(n *datadogV2.CloudWorkloadSecurityAgentRuleActionNetworkFilter) *NetworkFilterActionModel {
	return &NetworkFilterActionModel{
		Filter: types.StringPointerValue(n.Filter),
		Policy: types.StringPointerValue(n.Policy),
		Scope:  types.StringPointerValue(n.Scope),
	}
}
