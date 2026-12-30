package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure   = &reportScheduleResource{}
	_ resource.ResourceWithImportState = &reportScheduleResource{}
)

type reportScheduleResource struct {
	api  *datadogV2.ReportSchedulesApi
	auth context.Context
}

type reportScheduleTemplateVariableModel struct {
	Name   types.String `tfsdk:"name"`
	Values []string     `tfsdk:"values"`
}

type reportScheduleModel struct {
	ID                types.String                          `tfsdk:"id"`
	ResourceID        types.String                          `tfsdk:"resource_id"`
	ResourceType      types.String                          `tfsdk:"resource_type"`
	Title             types.String                          `tfsdk:"title"`
	Description       types.String                          `tfsdk:"description"`
	Recipients        []string                              `tfsdk:"recipients"`
	Rrule             types.String                          `tfsdk:"rrule"`
	Timezone          types.String                          `tfsdk:"timezone"`
	Timeframe         types.String                          `tfsdk:"timeframe"`
	TemplateVariables []reportScheduleTemplateVariableModel `tfsdk:"template_variables"`
	TabID             types.String                          `tfsdk:"tab_id"`
	DeliveryFormat    types.String                          `tfsdk:"delivery_format"`
	Status            types.String                          `tfsdk:"status"`
}

func NewReportScheduleResource() resource.Resource {
	return &reportScheduleResource{}
}

func (r *reportScheduleResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	providerData, ok := request.ProviderData.(*FrameworkProvider)
	if !ok {
		response.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *FrameworkProvider, got: %T.", request.ProviderData))
		return
	}
	r.api = providerData.DatadogApiInstances.GetReportSchedulesApiV2()
	r.auth = providerData.Auth
}

func (r *reportScheduleResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "report_schedule"
}

func (r *reportScheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog report schedule resource. A report schedule renders a dashboard or integration dashboard on a recurring cadence and delivers it to its recipients over email, Slack, or Microsoft Teams. " +
			"The endpoints that create and update a schedule are in preview and are subject to change. They require the `generate_dashboard_reports` permission. Only the owner of a schedule can update or delete it.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"resource_id": schema.StringAttribute{
				Description:   "The identifier of the dashboard or integration dashboard to render in the report. Changing this value replaces the schedule.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"resource_type": schema.StringAttribute{
				Description:   "The type of dashboard resource the report schedule targets. Changing this value replaces the schedule.",
				Required:      true,
				Validators:    []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewReportScheduleResourceTypeFromValue)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"title": schema.StringAttribute{
				Description: "The title of the report, between 1 and 78 characters.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.UTF8LengthBetween(1, 78)},
			},
			"description": schema.StringAttribute{
				Description: "A description of the report, up to 4096 characters.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators:  []validator.String{stringvalidator.UTF8LengthAtMost(4096)},
			},
			"recipients": schema.SetAttribute{
				Description: "The recipients of the report. Each entry is an email address, a Slack channel reference in the form `slack:{team_id}.{channel_id}.{channel_name}`, or a Microsoft Teams channel reference in the form `teams:{tenant_id}|{team_id}|{channel_id}`.",
				Required:    true,
				ElementType: types.StringType,
			},
			"rrule": schema.StringAttribute{
				Description: "The recurrence rule for the schedule, expressed as an iCalendar `RRULE` string. For example, `DTSTART;TZID=America/New_York:20260601T090000\\nRRULE:FREQ=WEEKLY;BYDAY=MO;BYHOUR=9;BYMINUTE=0`.",
				Required:    true,
			},
			"timezone": schema.StringAttribute{
				Description: "The IANA time zone identifier the recurrence rule is evaluated in. For example, `America/New_York`.",
				Required:    true,
			},
			"timeframe": schema.StringAttribute{
				Description: "The relative timeframe of data to include in the report. For example, `1w`.",
				Required:    true,
			},
			"template_variables": schema.SetNestedAttribute{
				Description: "The dashboard template variables applied when rendering the report. Removing this attribute clears them.",
				Optional:    true,
				Computed:    true,
				Default: setdefault.StaticValue(types.SetValueMust(types.ObjectType{AttrTypes: map[string]attr.Type{
					"name":   types.StringType,
					"values": types.SetType{ElemType: types.StringType},
				}}, []attr.Value{})),
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the template variable.",
							Required:    true,
						},
						"values": schema.SetAttribute{
							Description: "The selected values for the template variable.",
							Required:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
			"tab_id": schema.StringAttribute{
				Description:   "The identifier of the dashboard tab to render, when the dashboard has tabs. Removing this attribute keeps the current tab. To clear the tab, replace the schedule.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{validators.CanonicalUUIDValidator()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"delivery_format": schema.StringAttribute{
				Description:   "How a PDF-export report is delivered. `pdf` attaches a PDF file, `png` embeds an inline PNG image, and `pdf_and_png` delivers both. Removing this attribute keeps the current format. To clear the format, replace the schedule.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewReportScheduleDeliveryFormatFromValue)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Description:   "Whether the schedule is currently delivering reports (`active`) or paused (`inactive`). If omitted, the current status is kept. The API cannot create a paused schedule, so with `inactive` the provider creates the schedule and then pauses it.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewReportScheduleStatusFromValue)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *reportScheduleResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *reportScheduleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan reportScheduleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	attributes := reportScheduleAttributes(&plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	schedule, _, err := r.api.CreateReportSchedule(r.auth, *datadogV2.NewReportScheduleCreateRequest(
		*datadogV2.NewReportScheduleCreateRequestData(datadogV2.ReportScheduleCreateRequestAttributes{
			ResourceId:        plan.ResourceID.ValueString(),
			ResourceType:      datadogV2.ReportScheduleResourceType(plan.ResourceType.ValueString()),
			Title:             attributes.Title,
			Description:       attributes.Description,
			Recipients:        attributes.Recipients,
			Rrule:             attributes.Rrule,
			Timezone:          attributes.Timezone,
			Timeframe:         attributes.Timeframe,
			TemplateVariables: attributes.TemplateVariables,
			TabId:             attributes.TabId,
			DeliveryFormat:    attributes.DeliveryFormat,
		}, datadogV2.REPORTSCHEDULETYPE_SCHEDULE)))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating report schedule"))
		return
	}
	response.Diagnostics.Append(r.store(ctx, &plan, schedule, &response.State)...)
}

func (r *reportScheduleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state reportScheduleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id := parseReportScheduleID(state.ID, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	schedule, httpResponse, err := r.api.GetReportSchedule(r.auth, id)
	if err != nil && httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
		response.State.RemoveResource(ctx)
		return
	}
	if err == nil {
		err = utils.CheckForUnparsed(schedule)
	}
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading report schedule"))
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, newReportScheduleModel(schedule.Data))...)
}

func (r *reportScheduleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan reportScheduleModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	id := parseReportScheduleID(plan.ID, &response.Diagnostics)
	attributes := reportScheduleAttributes(&plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	schedule, _, err := r.api.PatchReportSchedule(r.auth, id, *datadogV2.NewReportSchedulePatchRequest(
		*datadogV2.NewReportSchedulePatchRequestData(attributes, datadogV2.REPORTSCHEDULETYPE_SCHEDULE)))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating report schedule"))
		return
	}
	response.Diagnostics.Append(r.store(ctx, &plan, schedule, &response.State)...)
}

func (r *reportScheduleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state reportScheduleModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id := parseReportScheduleID(state.ID, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	_, httpResponse, err := r.api.DeleteReportSchedule(r.auth, id)
	if err != nil && (httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound) {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting report schedule"))
	}
}

// store saves a created or updated schedule, then sets the planned status, which only the toggle endpoint can change.
func (r *reportScheduleResource) store(ctx context.Context, plan *reportScheduleModel, schedule datadogV2.ReportScheduleResponse, state *tfsdk.State) (diags diag.Diagnostics) {
	if err := utils.CheckForUnparsed(schedule); err != nil {
		diags.AddError("the report schedule was saved, but the API response could not be read", err.Error())
		id := plan.ID.ValueString() // empty for a create
		if id == "" {
			id = schedule.Data.GetId()
		}
		if data, ok := schedule.UnparsedObject["data"].(map[string]interface{}); ok && id == "" {
			id, _ = data["id"].(string) // the client drops the ID when a required field is missing
		}
		if id == "" {
			return diags
		}
		// The schedule exists and can send reports, so keep it tracked, and pause it if it should be inactive.
		diags.Append(state.SetAttribute(ctx, path.Root("id"), id)...)
		if plan.Status.ValueString() == string(datadogV2.REPORTSCHEDULESTATUS_INACTIVE) {
			diags.Append(r.setStatus(types.StringValue(id), plan.Status)...)
		}
		return diags
	}

	saved, status := newReportScheduleModel(schedule.Data), plan.Status
	plan.ID = saved.ID
	if plan.TabID.IsUnknown() {
		plan.TabID = saved.TabID
	}
	if plan.DeliveryFormat.IsUnknown() {
		plan.DeliveryFormat = saved.DeliveryFormat
	}
	// Saved before the toggle, so that a failed toggle keeps the schedule tracked with its real status.
	plan.Status = saved.Status
	diags.Append(state.Set(ctx, plan)...)
	if status.IsUnknown() || status.Equal(plan.Status) {
		return diags
	}

	diags.Append(r.setStatus(plan.ID, status)...)
	if diags.HasError() {
		return diags
	}
	plan.Status = status
	diags.Append(state.Set(ctx, plan)...)
	return diags
}

func (r *reportScheduleResource) setStatus(scheduleID, status types.String) (diags diag.Diagnostics) {
	id := parseReportScheduleID(scheduleID, &diags)
	if diags.HasError() {
		return diags
	}
	_, _, err := r.api.ToggleReportSchedule(r.auth, id, *datadogV2.NewReportScheduleToggleRequest(*datadogV2.NewReportScheduleToggleRequestData(
		*datadogV2.NewReportScheduleToggleRequestAttributes(datadogV2.ReportScheduleStatus(status.ValueString())), datadogV2.REPORTSCHEDULETYPE_SCHEDULE)))
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, fmt.Sprintf("report schedule %s exists, but setting its status to `%s` failed. A schedule sends reports while it is `active`",
			scheduleID.ValueString(), status.ValueString())))
	}
	return diags
}

func parseReportScheduleID(value types.String, diags *diag.Diagnostics) uuid.UUID {
	id, err := uuid.Parse(value.ValueString())
	if err != nil {
		diags.AddError("invalid report schedule ID", fmt.Sprintf("%q is not a valid UUID: %v", value.ValueString(), err))
	}
	return id
}

// reportScheduleAttributes builds the attributes that both create and update send.
func reportScheduleAttributes(model *reportScheduleModel, diags *diag.Diagnostics) datadogV2.ReportSchedulePatchRequestAttributes {
	variables := make([]datadogV2.ReportScheduleTemplateVariable, 0, len(model.TemplateVariables))
	for _, variable := range model.TemplateVariables {
		variables = append(variables, *datadogV2.NewReportScheduleTemplateVariable(variable.Name.ValueString(), variable.Values))
	}
	attributes := *datadogV2.NewReportSchedulePatchRequestAttributes(model.Description.ValueString(), model.Recipients, model.Rrule.ValueString(),
		variables, model.Timeframe.ValueString(), model.Timezone.ValueString(), model.Title.ValueString())
	if value := model.TabID.ValueString(); value != "" {
		tab, err := uuid.Parse(value)
		if err != nil {
			diags.AddAttributeError(path.Root("tab_id"), "invalid tab_id", fmt.Sprintf("%q is not a valid UUID: %v", value, err))
		}
		attributes.SetTabId(tab)
	}
	if value := model.DeliveryFormat.ValueString(); value != "" {
		attributes.SetDeliveryFormat(datadogV2.ReportScheduleDeliveryFormat(value))
	}
	return attributes
}

func newReportScheduleModel(data datadogV2.ReportScheduleResponseData) *reportScheduleModel {
	attributes := data.GetAttributes()
	model := &reportScheduleModel{
		ID:                types.StringValue(data.GetId()),
		ResourceID:        types.StringValue(attributes.GetResourceId()),
		ResourceType:      types.StringValue(string(attributes.GetResourceType())),
		Title:             types.StringValue(attributes.GetTitle()),
		Description:       types.StringValue(attributes.GetDescription()),
		Recipients:        attributes.GetRecipients(),
		Rrule:             types.StringValue(attributes.GetRrule()),
		Timezone:          types.StringValue(attributes.GetTimezone()),
		Timeframe:         types.StringPointerValue(attributes.Timeframe.Get()),
		TemplateVariables: []reportScheduleTemplateVariableModel{},
		TabID:             types.StringPointerValue(attributes.TabId.Get()),
		DeliveryFormat:    types.StringPointerValue((*string)(attributes.DeliveryFormat.Get())),
		Status:            types.StringValue(string(attributes.GetStatus())),
	}
	for _, variable := range attributes.GetTemplateVariables() {
		model.TemplateVariables = append(model.TemplateVariables, reportScheduleTemplateVariableModel{Name: types.StringValue(variable.GetName()), Values: variable.GetValues()})
	}
	return model
}
