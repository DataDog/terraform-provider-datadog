package fwprovider

import (
	"context"
	"encoding/json"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure      = &securityFindingsTicketCreationRuleResource{}
	_ resource.ResourceWithImportState    = &securityFindingsTicketCreationRuleResource{}
	_ resource.ResourceWithValidateConfig = &securityFindingsTicketCreationRuleResource{}
)

type securityFindingsTicketCreationRuleResource struct {
	Api  *datadogV2.SecurityMonitoringApi
	Auth context.Context
}

type securityFindingsTicketCreationRuleModel struct {
	ID      types.String                   `tfsdk:"id"`
	Name    types.String                   `tfsdk:"name"`
	Enabled types.Bool                     `tfsdk:"enabled"`
	Rule    *automationRuleScopeModel      `tfsdk:"rule"`
	Action  *ticketCreationRuleActionModel `tfsdk:"action"`
}

type ticketCreationRuleActionModel struct {
	ProjectID             types.String         `tfsdk:"project_id"`
	IntegrationTemplateID types.String         `tfsdk:"integration_template_id"`
	Target                types.String         `tfsdk:"target"`
	AssigneeID            types.String         `tfsdk:"assignee_id"`
	Fields                jsontypes.Normalized `tfsdk:"fields"`
	MaxTicketsPerDay      types.Int64          `tfsdk:"max_tickets_per_day"`
	AutoDisabledReason    types.String         `tfsdk:"auto_disabled_reason"`
}

func NewSecurityFindingsTicketCreationRuleResource() resource.Resource {
	return &securityFindingsTicketCreationRuleResource{}
}

func (r *securityFindingsTicketCreationRuleResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetSecurityMonitoringApiV2()
	r.Auth = providerData.Auth
}

func (r *securityFindingsTicketCreationRuleResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_findings_ticket_creation_rule"
}

func (r *securityFindingsTicketCreationRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog security findings automation ticket creation rule resource. This can be used to create and manage rules that automatically open tickets for matching security findings. Use the `datadog_security_findings_ticket_creation_rules_order` resource to manage the evaluation order of ticket creation rules. The rule creates tickets only for findings detected after its creation; it doesn't create tickets for findings that existed before it. Tickets the rule already created stay attached to their findings when the resource is deleted. To stop a rule without deleting it, set `enabled` to `false`. An organization can have at most 1,000 ticket creation rules; creating more fails with a `422` error.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Description: "The name of the ticket creation rule.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(255),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the ticket creation rule is enabled. Defaults to `true`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"rule": securityFindingsAutomationRuleScopeAttribute(),
			"action": schema.SingleNestedAttribute{
				Description: "The action to take when the ticket creation rule matches a finding.",
				Required:    true,
				Attributes: map[string]schema.Attribute{
					"project_id": schema.StringAttribute{
						Description: "The UUID of the Datadog Work Management (formerly Case Management) project in which the cases are created. Optional for `target: case_management`: without it, the cases are created in the organization's Security Findings project. For Jira, Linear, and ServiceNow, required when `integration_template_id` is not set; without `integration_template_id`, the tickets are created from the project's default integration template for `target`, so the project must have one.",
						Optional:    true,
						Validators:  []validator.String{uuidValidator},
					},
					"integration_template_id": schema.StringAttribute{
						Description: "The UUID of the integration template used to create the tickets: a Jira template for `target: jira`, a Linear template for `target: linear`, or a ServiceNow template for `target: servicenow`. Not supported for `target: case_management`. For Jira, Linear, and ServiceNow, required when `project_id` is not set. Datadog checks the template when the rule creates tickets, not when the rule is saved: if the template is missing or doesn't match `target`, Datadog disables the rule and sets `auto_disabled_reason`.",
						Optional:    true,
						Validators:  []validator.String{uuidValidator},
					},
					"target": schema.StringAttribute{
						Description: "The ticketing system to create tickets in. `case_management` is Datadog Work Management, formerly called Case Management.",
						Required:    true,
						Validators:  []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewTicketCreationTargetFromValue)},
					},
					"assignee_id": schema.StringAttribute{
						Description: "The UUID of the default assignee for created tickets.",
						Optional:    true,
						Validators:  []validator.String{uuidValidator},
					},
					"fields": schema.StringAttribute{
						Description: "A JSON-encoded object of target-specific fields for the ticket to create. For `target: jira`, the custom fields of the Jira issue. For the list of available fields, see the [Jira documentation](https://developer.atlassian.com/cloud/jira/platform/rest/v2/api-group-issues/#api-rest-api-2-issue-createmeta-projectidorkey-issuetypes-issuetypeid-get). For `target: linear`, the optional keys `linear_project_id` (string, the identifier of the Linear project the issue is created in) and `linear_label_ids` (array of strings, the identifiers of the Linear labels applied to the issue). For `target: servicenow`, must be empty.",
						Optional:    true,
						CustomType:  jsontypes.NormalizedType{},
					},
					"max_tickets_per_day": schema.Int64Attribute{
						Description: "The maximum number of tickets the rule may create per day. If exceeded, one final ticket will be created, explaining the limit was hit and link back to the responsible rule.",
						Required:    true,
						Validators: []validator.Int64{
							int64validator.Between(1, 500),
						},
					},
					"auto_disabled_reason": schema.StringAttribute{
						Description: "The reason the rule was automatically disabled by the system due to a ticketing integration error.",
						Computed:    true,
					},
				},
			},
		},
	}
}

func (r *securityFindingsTicketCreationRuleResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var target types.String
	response.Diagnostics.Append(request.Config.GetAttribute(ctx, frameworkPath.Root("action").AtName("target"), &target)...)
	if response.Diagnostics.HasError() || target.IsUnknown() || target.ValueString() == string(datadogV2.TICKETCREATIONTARGET_CASE_MANAGEMENT) {
		return
	}
	resourcevalidator.AtLeastOneOf(
		frameworkPath.MatchRoot("action").AtName("project_id"),
		frameworkPath.MatchRoot("action").AtName("integration_template_id"),
	).ValidateResource(ctx, request, response)
}

func (r *securityFindingsTicketCreationRuleResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

func (r *securityFindingsTicketCreationRuleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state securityFindingsTicketCreationRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("invalid ticket creation rule ID", err.Error())
		return
	}

	resp, httpResp, err := r.Api.GetSecurityFindingsAutomationTicketCreationRule(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving ticket creation rule"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityFindingsTicketCreationRuleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state securityFindingsTicketCreationRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	data, diags := r.buildRuleData(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	body := datadogV2.NewTicketCreationRuleCreateRequestWithDefaults()
	body.SetData(*data)

	resp, _, err := r.Api.CreateSecurityFindingsAutomationTicketCreationRule(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating ticket creation rule"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityFindingsTicketCreationRuleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state securityFindingsTicketCreationRuleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("invalid ticket creation rule ID", err.Error())
		return
	}

	data, diags := r.buildRuleUpdateData(ctx, &state, id)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	body := datadogV2.NewTicketCreationRuleUpdateRequestWithDefaults()
	body.SetData(*data)

	resp, _, err := r.Api.UpdateSecurityFindingsAutomationTicketCreationRule(r.Auth, id, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating ticket creation rule"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityFindingsTicketCreationRuleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state securityFindingsTicketCreationRuleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("invalid ticket creation rule ID", err.Error())
		return
	}

	httpResp, err := r.Api.DeleteSecurityFindingsAutomationTicketCreationRule(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting ticket creation rule"))
		return
	}
}

func (r *securityFindingsTicketCreationRuleResource) updateState(ctx context.Context, state *securityFindingsTicketCreationRuleModel, resp *datadogV2.TicketCreationRuleResponse) diag.Diagnostics {
	var diags diag.Diagnostics

	data := resp.GetData()
	attributes := data.GetAttributes()

	state.ID = types.StringValue(data.GetId().String())
	state.Name = types.StringValue(attributes.GetName())
	state.Enabled = types.BoolValue(attributes.GetEnabled())

	scope, d := flattenAutomationRuleScope(ctx, attributes.GetRule())
	diags.Append(d...)
	state.Rule = scope

	action := attributes.GetAction()
	actionModel := &ticketCreationRuleActionModel{
		Target:           types.StringValue(string(action.GetTarget())),
		MaxTicketsPerDay: types.Int64Value(action.GetMaxTicketsPerDay()),
	}
	if action.HasProjectId() {
		actionModel.ProjectID = types.StringValue(action.GetProjectId().String())
	} else {
		actionModel.ProjectID = types.StringNull()
	}
	if action.HasIntegrationTemplateId() {
		actionModel.IntegrationTemplateID = types.StringValue(action.GetIntegrationTemplateId().String())
	} else {
		actionModel.IntegrationTemplateID = types.StringNull()
	}
	if action.HasAssigneeId() {
		actionModel.AssigneeID = types.StringValue(action.GetAssigneeId().String())
	} else {
		actionModel.AssigneeID = types.StringNull()
	}
	if action.HasFields() {
		encoded, err := json.Marshal(action.GetFields())
		if err != nil {
			diags.AddError("error encoding ticket creation rule fields", err.Error())
		} else {
			actionModel.Fields = jsontypes.NewNormalizedValue(string(encoded))
		}
	} else {
		actionModel.Fields = jsontypes.NewNormalizedNull()
	}
	if action.HasAutoDisabledReason() {
		actionModel.AutoDisabledReason = types.StringValue(action.GetAutoDisabledReason())
	} else {
		actionModel.AutoDisabledReason = types.StringNull()
	}
	state.Action = actionModel

	return diags
}

// buildRuleAttributes builds the attributes object shared by the create and update payloads.
func (r *securityFindingsTicketCreationRuleResource) buildRuleAttributes(ctx context.Context, state *securityFindingsTicketCreationRuleModel) (*datadogV2.TicketCreationRuleAttributesCreate, diag.Diagnostics) {
	var diags diag.Diagnostics

	scope, d := buildAutomationRuleScope(ctx, state.Rule)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}

	action := datadogV2.NewTicketCreationRuleActionWithDefaults()
	if !state.Action.ProjectID.IsNull() && !state.Action.ProjectID.IsUnknown() {
		projectID, err := uuid.Parse(state.Action.ProjectID.ValueString())
		if err != nil {
			diags.AddError("invalid project_id", err.Error())
			return nil, diags
		}
		action.SetProjectId(projectID)
	}
	if !state.Action.IntegrationTemplateID.IsNull() && !state.Action.IntegrationTemplateID.IsUnknown() {
		templateID, err := uuid.Parse(state.Action.IntegrationTemplateID.ValueString())
		if err != nil {
			diags.AddError("invalid integration_template_id", err.Error())
			return nil, diags
		}
		action.SetIntegrationTemplateId(templateID)
	}
	action.SetTarget(datadogV2.TicketCreationTarget(state.Action.Target.ValueString()))
	action.SetMaxTicketsPerDay(state.Action.MaxTicketsPerDay.ValueInt64())

	if !state.Action.AssigneeID.IsNull() && !state.Action.AssigneeID.IsUnknown() {
		assigneeID, err := uuid.Parse(state.Action.AssigneeID.ValueString())
		if err != nil {
			diags.AddError("invalid assignee_id", err.Error())
			return nil, diags
		}
		action.SetAssigneeId(assigneeID)
	}

	if !state.Action.Fields.IsNull() && !state.Action.Fields.IsUnknown() {
		var fields interface{}
		if err := json.Unmarshal([]byte(state.Action.Fields.ValueString()), &fields); err != nil {
			diags.AddError("invalid fields", "the fields attribute must be a valid JSON object: "+err.Error())
			return nil, diags
		}
		action.SetFields(fields)
	}

	attributes := datadogV2.NewTicketCreationRuleAttributesCreateWithDefaults()
	attributes.SetName(state.Name.ValueString())
	attributes.SetEnabled(state.Enabled.ValueBool())
	attributes.SetRule(*scope)
	attributes.SetAction(*action)

	return attributes, diags
}

// buildRuleData builds the JSON:API data object for a create request.
func (r *securityFindingsTicketCreationRuleResource) buildRuleData(ctx context.Context, state *securityFindingsTicketCreationRuleModel) (*datadogV2.TicketCreationRuleDataCreate, diag.Diagnostics) {
	attributes, diags := r.buildRuleAttributes(ctx, state)
	if diags.HasError() {
		return nil, diags
	}

	return datadogV2.NewTicketCreationRuleDataCreate(*attributes, datadogV2.TICKETCREATIONRULETYPE_TICKET_CREATION_RULES), diags
}

// buildRuleUpdateData builds the JSON:API data object for an update request.
// The API requires the resource id in the update body, matching the rule_id
// path parameter.
func (r *securityFindingsTicketCreationRuleResource) buildRuleUpdateData(ctx context.Context, state *securityFindingsTicketCreationRuleModel, id uuid.UUID) (*datadogV2.TicketCreationRuleDataUpdate, diag.Diagnostics) {
	attributes, diags := r.buildRuleAttributes(ctx, state)
	if diags.HasError() {
		return nil, diags
	}

	return datadogV2.NewTicketCreationRuleDataUpdate(*attributes, id, datadogV2.TICKETCREATIONRULETYPE_TICKET_CREATION_RULES), diags
}
