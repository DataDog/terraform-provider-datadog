package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/fwutils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &caseManagementProjectResource{}
	_ resource.ResourceWithImportState = &caseManagementProjectResource{}
)

type caseManagementProjectResource struct {
	API  *datadogV2.CaseManagementApi
	Auth context.Context
}

// caseManagementProjectModel holds what the API returns. The data source uses it as it is.
type caseManagementProjectModel struct {
	ID                     types.String                        `tfsdk:"id"`
	Key                    types.String                        `tfsdk:"key"`
	Name                   types.String                        `tfsdk:"name"`
	DefaultWorkTypeID      types.String                        `tfsdk:"default_work_type_id"`
	EnabledCustomCaseTypes types.Set                           `tfsdk:"enabled_custom_case_types"`
	Settings               *caseManagementProjectSettingsModel `tfsdk:"settings"`
}

type caseManagementProjectResourceModel struct {
	caseManagementProjectModel
	TeamUUID types.String `tfsdk:"team_uuid"`
}

type caseManagementProjectSettingsModel struct {
	AutoCloseInactiveCases      *caseManagementProjectAutoCloseModel      `tfsdk:"auto_close_inactive_cases"`
	AutoTransitionAssignedCases *caseManagementProjectAutoTransitionModel `tfsdk:"auto_transition_assigned_cases"`
	Notification                *caseManagementProjectNotificationModel   `tfsdk:"notification"`
	IntegrationMonitor          *caseManagementProjectMonitorModel        `tfsdk:"integration_monitor"`
}

type caseManagementProjectAutoCloseModel struct {
	Enabled               types.Bool  `tfsdk:"enabled"`
	MaxInactiveTimeInSecs types.Int64 `tfsdk:"max_inactive_time_in_secs"`
}

type caseManagementProjectAutoTransitionModel struct {
	OnSelfAssigned types.Bool `tfsdk:"auto_transition_assigned_cases_on_self_assigned"`
}

type caseManagementProjectNotificationModel struct {
	Enabled                    types.Bool `tfsdk:"enabled"`
	Destinations               types.Set  `tfsdk:"destinations"`
	NotifyOnCaseAssignment     types.Bool `tfsdk:"notify_on_case_assignment"`
	NotifyOnCaseClosed         types.Bool `tfsdk:"notify_on_case_closed"`
	NotifyOnCaseComment        types.Bool `tfsdk:"notify_on_case_comment"`
	NotifyOnCaseCommentMention types.Bool `tfsdk:"notify_on_case_comment_mention"`
	NotifyOnCasePriorityChange types.Bool `tfsdk:"notify_on_case_priority_change"`
	NotifyOnCaseStatusChange   types.Bool `tfsdk:"notify_on_case_status_change"`
	NotifyOnCaseUnassignment   types.Bool `tfsdk:"notify_on_case_unassignment"`
}

type caseManagementProjectMonitorModel struct {
	Enabled            types.Bool   `tfsdk:"enabled"`
	Handle             types.String `tfsdk:"handle"`
	CaseTypeID         types.String `tfsdk:"case_type_id"`
	AutoResolveEnabled types.Bool   `tfsdk:"auto_resolve_enabled"`
}

func NewCaseManagementProjectResource() resource.Resource {
	return &caseManagementProjectResource{}
}

func (r *caseManagementProjectResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	providerData := request.ProviderData.(*FrameworkProvider)
	r.API = providerData.DatadogApiInstances.GetCaseManagementApiV2()
	r.Auth = providerData.Auth
}

func (r *caseManagementProjectResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "case_management_project"
}

func (r *caseManagementProjectResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	const replaceDescription = "Changing the key requires replacing the project."
	// Optional attributes are also computed: omitting one keeps its current value, and the plan shows no change.
	keepObject := []planmodifier.Object{objectplanmodifier.UseStateForUnknown()}
	keepSet := []planmodifier.Set{setplanmodifier.UseStateForUnknown()}
	keepString := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	flag := func(description string) schema.BoolAttribute {
		return schema.BoolAttribute{
			Description:   description,
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		}
	}
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Case Management project resource. This can be used to create and manage Case Management (Work Management) projects and their settings. " +
			"Omitting an optional attribute, or removing it from the configuration, keeps its current value in Datadog. Project settings that this resource does not support, such as the Jira integration, also stay unchanged. " +
			"**Deleting a project also deletes all the cases in it, and deleted cases cannot be recovered.** " +
			"The application key needs the `cases_read` and `cases_write` permissions.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"key": schema.StringAttribute{
				Description:   "Key of the project, for example `SEC`. It must have 1 to 10 characters and cannot be `CASE`. Changing the key replaces the project, which deletes all the cases in it. A change of only the letter case is ignored.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(replaceCaseManagementProjectIfKeyChanged, replaceDescription, replaceDescription)},
				Validators:    []validator.String{stringvalidator.LengthBetween(1, 10), stringvalidator.NoneOf("CASE")},
			},
			"name": schema.StringAttribute{
				Description: "Name of the project.",
				Required:    true,
			},
			"team_uuid": schema.StringAttribute{
				Description:   "UUID of the team to associate with the project. Terraform does not read this value from Datadog, so it does not detect changes made outside of Terraform.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepString,
			},
			"default_work_type_id": schema.StringAttribute{
				Description:   "ID of the default case type of the project. It must be the ID of the Standard type (`00000000-0000-0000-0000-000000000001`) or one of `enabled_custom_case_types`. A new project uses the Standard type if this is omitted. To go back to the Standard type, set its ID.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepString,
			},
			"enabled_custom_case_types": schema.SetAttribute{
				Description:   "IDs of the custom case types that are enabled in the project. An empty list `[]` disables all of them.",
				Optional:      true,
				Computed:      true,
				ElementType:   types.StringType,
				PlanModifiers: keepSet,
			},
			"settings": schema.SingleNestedAttribute{
				Description:   "Settings of the project.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepObject,
				Attributes: map[string]schema.Attribute{
					"auto_close_inactive_cases": schema.SingleNestedAttribute{
						Description:   "Settings to close inactive cases automatically.",
						Optional:      true,
						Computed:      true,
						PlanModifiers: keepObject,
						Attributes: map[string]schema.Attribute{
							"enabled": flag("Whether inactive cases are closed automatically."),
							"max_inactive_time_in_secs": schema.Int64Attribute{
								Description:   "Time in seconds that a case can be inactive before it is closed.",
								Optional:      true,
								Computed:      true,
								PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
							},
						},
					},
					"auto_transition_assigned_cases": schema.SingleNestedAttribute{
						Description:   "Settings to change the status of assigned cases automatically.",
						Optional:      true,
						Computed:      true,
						PlanModifiers: keepObject,
						Attributes: map[string]schema.Attribute{
							"auto_transition_assigned_cases_on_self_assigned": flag("Whether the status of a case changes automatically when users assign the case to themselves."),
						},
					},
					"notification": schema.SingleNestedAttribute{
						Description:   "Notification settings of the project.",
						Optional:      true,
						Computed:      true,
						PlanModifiers: keepObject,
						Attributes: map[string]schema.Attribute{
							"enabled": flag("Whether notifications are enabled."),
							"destinations": schema.SetAttribute{
								Description:   "Where notifications are sent: `1` for email, `2` for Slack, `3` for in-app. An empty list `[]` removes all destinations.",
								Optional:      true,
								Computed:      true,
								ElementType:   types.Int64Type,
								PlanModifiers: keepSet,
							},
							"notify_on_case_assignment":      flag("Whether to send a notification when a case is assigned."),
							"notify_on_case_closed":          flag("Whether to send a notification when a case is closed."),
							"notify_on_case_comment":         flag("Whether to send a notification when a comment is added to a case."),
							"notify_on_case_comment_mention": flag("Whether to send a notification when a user is mentioned in a case comment."),
							"notify_on_case_priority_change": flag("Whether to send a notification when the priority of a case changes."),
							"notify_on_case_status_change":   flag("Whether to send a notification when the status of a case changes."),
							"notify_on_case_unassignment":    flag("Whether to send a notification when a case is unassigned."),
						},
					},
					"integration_monitor": schema.SingleNestedAttribute{
						Description:   "Settings of the Datadog monitor integration, which creates cases from monitors that mention the handle of the project.",
						Optional:      true,
						Computed:      true,
						PlanModifiers: keepObject,
						Attributes: map[string]schema.Attribute{
							"enabled": flag("Whether the monitor integration is enabled."),
							"handle": schema.StringAttribute{
								Description:   "Handle to mention the project in monitors.",
								Optional:      true,
								Computed:      true,
								PlanModifiers: keepString,
							},
							"case_type_id": schema.StringAttribute{
								Description:   "ID of the case type for the monitor integration.",
								Optional:      true,
								Computed:      true,
								PlanModifiers: keepString,
							},
							"auto_resolve_enabled": flag("Whether auto-resolve is enabled."),
						},
					},
				},
			},
		},
	}
}

// A replacement deletes all the cases of the project, so a key that differs only in case must not cause one.
func replaceCaseManagementProjectIfKeyChanged(_ context.Context, request planmodifier.StringRequest, response *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	response.RequiresReplace = !strings.EqualFold(request.StateValue.ValueString(), request.PlanValue.ValueString())
}

func (r *caseManagementProjectResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *caseManagementProjectResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	// The configuration shows which values to send: omitted values are null in it, and unknown in the plan.
	var state caseManagementProjectResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	create := datadogV2.NewProjectCreateAttributes(state.Key.ValueString(), state.Name.ValueString())
	fwutils.SetOptString(state.TeamUUID, create.SetTeamUuid)
	fwutils.SetOptString(state.DefaultWorkTypeID, create.SetDefaultWorkTypeId)
	fwutils.SetOptStringList(state.EnabledCustomCaseTypes, create.SetEnabledCustomCaseTypes, ctx)
	created, _, err := r.API.CreateProject(r.Auth, *datadogV2.NewProjectCreateRequest(*datadogV2.NewProjectCreate(*create, datadogV2.PROJECTRESOURCETYPE_PROJECT)))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating Case Management project"))
		return
	}

	project := created.GetData()
	settings := project.Attributes.GetSettings()
	err = utils.CheckForUnparsed(created)
	if configured := state.Settings; err == nil && configured != nil {
		// The create endpoint does not accept settings.
		update := datadogV2.NewProjectUpdateAttributes()
		update.SetSettings(configured.overlay(ctx, settings))
		var updated datadogV2.Project
		if updated, err = r.update(project.Id, *update); err == nil {
			// Terraform rejects a result that differs from the plan, so configured values win over the response.
			settings = configured.overlay(ctx, updated.Attributes.GetSettings())
		}
	}
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, fmt.Sprintf("Case Management project %s was created, but its settings were not applied. "+
			"It stays in the Terraform state, marked as tainted: run `terraform untaint` to keep it, otherwise the next apply replaces it", project.Id)))
	}

	state.ID = types.StringValue(project.Id)
	if state.DefaultWorkTypeID.IsNull() {
		state.DefaultWorkTypeID = types.StringPointerValue(project.Attributes.DefaultWorkTypeId)
	}
	if state.EnabledCustomCaseTypes.IsNull() {
		state.EnabledCustomCaseTypes = caseManagementSet(ctx, types.StringType, project.Attributes.EnabledCustomCaseTypes)
	}
	state.Settings = newCaseManagementProjectSettingsModel(ctx, settings, nil)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *caseManagementProjectResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state caseManagementProjectResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	project, httpResponse, err := getCaseManagementProject(r.Auth, r.API, state.ID.ValueString())
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading Case Management project"))
		return
	}
	state.refresh(ctx, project)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *caseManagementProjectResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	// The configuration shows which values to send: omitted values are null in it, and copied from the state in the plan.
	var config, plan caseManagementProjectResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	update := datadogV2.NewProjectUpdateAttributes()
	update.SetName(config.Name.ValueString())
	fwutils.SetOptString(config.TeamUUID, update.SetTeamUuid)
	fwutils.SetOptString(config.DefaultWorkTypeID, update.SetDefaultWorkTypeId)
	fwutils.SetOptStringList(config.EnabledCustomCaseTypes, update.SetEnabledCustomCaseTypes, ctx)
	if config.Settings != nil {
		current, _, err := getCaseManagementProject(r.Auth, r.API, plan.ID.ValueString())
		if err != nil {
			response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading the current settings of the Case Management project"))
			return
		}
		update.SetSettings(config.Settings.overlay(ctx, current.Attributes.GetSettings()))
	}
	if _, err := r.update(plan.ID.ValueString(), *update); err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating Case Management project"))
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *caseManagementProjectResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var id types.String
	response.Diagnostics.Append(request.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if response.Diagnostics.HasError() {
		return
	}
	httpResponse, err := r.API.DeleteProject(r.Auth, id.ValueString())
	if err != nil && (httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound) {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting Case Management project"))
	}
}

func (r *caseManagementProjectResource) update(id string, attributes datadogV2.ProjectUpdateAttributes) (datadogV2.Project, error) {
	data := datadogV2.NewProjectUpdate(datadogV2.PROJECTRESOURCETYPE_PROJECT)
	data.SetAttributes(attributes)
	response, _, err := r.API.UpdateProject(r.Auth, id, *datadogV2.NewProjectUpdateRequest(*data))
	return response.GetData(), err
}

// getCaseManagementProject fails if the client cannot parse the project, because it would drop changes to such settings.
func getCaseManagementProject(auth context.Context, api *datadogV2.CaseManagementApi, id string) (datadogV2.Project, *http.Response, error) {
	response, httpResponse, err := api.GetProject(auth, id)
	if err == nil {
		err = utils.CheckForUnparsed(response)
	}
	return response.GetData(), httpResponse, err
}

func (m *caseManagementProjectModel) refresh(ctx context.Context, project datadogV2.Project) {
	m.ID = types.StringValue(project.Id)
	// The API may return the key in a different case. Keep the configured one.
	if !strings.EqualFold(m.Key.ValueString(), project.Attributes.GetKey()) {
		m.Key = types.StringPointerValue(project.Attributes.Key)
	}
	m.Name = types.StringPointerValue(project.Attributes.Name)
	m.DefaultWorkTypeID = types.StringPointerValue(project.Attributes.DefaultWorkTypeId)
	m.EnabledCustomCaseTypes = caseManagementSet(ctx, types.StringType, project.Attributes.EnabledCustomCaseTypes)
	m.Settings = newCaseManagementProjectSettingsModel(ctx, project.Attributes.GetSettings(), m.Settings)
}

// overlay returns the given settings with the configured values on top. The API reference does not say whether an update
// merges or replaces the settings, so an update has to send everything else back as it is.
func (m *caseManagementProjectSettingsModel) overlay(ctx context.Context, settings datadogV2.ProjectSettings) datadogV2.ProjectSettings {
	if configured := m.AutoCloseInactiveCases; configured != nil {
		autoClose := settings.GetAutoCloseInactiveCases()
		fwutils.SetOptBool(configured.Enabled, autoClose.SetEnabled)
		fwutils.SetOptInt64(configured.MaxInactiveTimeInSecs, autoClose.SetMaxInactiveTimeInSecs)
		settings.SetAutoCloseInactiveCases(autoClose)
	}
	if configured := m.AutoTransitionAssignedCases; configured != nil {
		autoTransition := settings.GetAutoTransitionAssignedCases()
		fwutils.SetOptBool(configured.OnSelfAssigned, autoTransition.SetAutoTransitionAssignedCasesOnSelfAssigned)
		settings.SetAutoTransitionAssignedCases(autoTransition)
	}
	if configured := m.Notification; configured != nil {
		notification := settings.GetNotification()
		fwutils.SetOptBool(configured.Enabled, notification.SetEnabled)
		if !configured.Destinations.IsNull() {
			var destinations []int64
			configured.Destinations.ElementsAs(ctx, &destinations, false)
			notification.SetDestinations(destinations)
		}
		fwutils.SetOptBool(configured.NotifyOnCaseAssignment, notification.SetNotifyOnCaseAssignment)
		fwutils.SetOptBool(configured.NotifyOnCaseClosed, notification.SetNotifyOnCaseClosed)
		fwutils.SetOptBool(configured.NotifyOnCaseComment, notification.SetNotifyOnCaseComment)
		fwutils.SetOptBool(configured.NotifyOnCaseCommentMention, notification.SetNotifyOnCaseCommentMention)
		fwutils.SetOptBool(configured.NotifyOnCasePriorityChange, notification.SetNotifyOnCasePriorityChange)
		fwutils.SetOptBool(configured.NotifyOnCaseStatusChange, notification.SetNotifyOnCaseStatusChange)
		fwutils.SetOptBool(configured.NotifyOnCaseUnassignment, notification.SetNotifyOnCaseUnassignment)
		settings.SetNotification(notification)
	}
	if configured := m.IntegrationMonitor; configured != nil {
		monitor := settings.GetIntegrationMonitor()
		fwutils.SetOptBool(configured.Enabled, monitor.SetEnabled)
		fwutils.SetOptString(configured.Handle, monitor.SetHandle)
		fwutils.SetOptString(configured.CaseTypeID, monitor.SetCaseTypeId)
		fwutils.SetOptBool(configured.AutoResolveEnabled, monitor.SetAutoResolveEnabled)
		settings.SetIntegrationMonitor(monitor)
	}
	return settings
}

func newCaseManagementProjectSettingsModel(ctx context.Context, settings datadogV2.ProjectSettings, priorSettings *caseManagementProjectSettingsModel) *caseManagementProjectSettingsModel {
	prior := caseManagementValueOrZero(priorSettings)
	autoClose, priorAutoClose := settings.GetAutoCloseInactiveCases(), caseManagementValueOrZero(prior.AutoCloseInactiveCases)
	autoTransition, priorAutoTransition := settings.GetAutoTransitionAssignedCases(), caseManagementValueOrZero(prior.AutoTransitionAssignedCases)
	notification, priorNotification := settings.GetNotification(), caseManagementValueOrZero(prior.Notification)
	monitor, priorMonitor := settings.GetIntegrationMonitor(), caseManagementValueOrZero(prior.IntegrationMonitor)
	flag := func(value *bool, prior types.Bool) types.Bool {
		return caseManagementSetting(types.BoolPointerValue(value), prior, types.BoolValue(false))
	}
	text := func(value *string, prior types.String) types.String {
		return caseManagementSetting(types.StringPointerValue(value), prior, types.StringValue(""))
	}
	return &caseManagementProjectSettingsModel{
		AutoCloseInactiveCases: &caseManagementProjectAutoCloseModel{
			Enabled:               flag(autoClose.Enabled, priorAutoClose.Enabled),
			MaxInactiveTimeInSecs: caseManagementSetting(types.Int64PointerValue(autoClose.MaxInactiveTimeInSecs), priorAutoClose.MaxInactiveTimeInSecs, types.Int64Value(0)),
		},
		AutoTransitionAssignedCases: &caseManagementProjectAutoTransitionModel{
			OnSelfAssigned: flag(autoTransition.AutoTransitionAssignedCasesOnSelfAssigned, priorAutoTransition.OnSelfAssigned),
		},
		Notification: &caseManagementProjectNotificationModel{
			Enabled:                    flag(notification.Enabled, priorNotification.Enabled),
			Destinations:               caseManagementSet(ctx, types.Int64Type, notification.Destinations),
			NotifyOnCaseAssignment:     flag(notification.NotifyOnCaseAssignment, priorNotification.NotifyOnCaseAssignment),
			NotifyOnCaseClosed:         flag(notification.NotifyOnCaseClosed, priorNotification.NotifyOnCaseClosed),
			NotifyOnCaseComment:        flag(notification.NotifyOnCaseComment, priorNotification.NotifyOnCaseComment),
			NotifyOnCaseCommentMention: flag(notification.NotifyOnCaseCommentMention, priorNotification.NotifyOnCaseCommentMention),
			NotifyOnCasePriorityChange: flag(notification.NotifyOnCasePriorityChange, priorNotification.NotifyOnCasePriorityChange),
			NotifyOnCaseStatusChange:   flag(notification.NotifyOnCaseStatusChange, priorNotification.NotifyOnCaseStatusChange),
			NotifyOnCaseUnassignment:   flag(notification.NotifyOnCaseUnassignment, priorNotification.NotifyOnCaseUnassignment),
		},
		IntegrationMonitor: &caseManagementProjectMonitorModel{
			Enabled:            flag(monitor.Enabled, priorMonitor.Enabled),
			Handle:             text(monitor.Handle, priorMonitor.Handle),
			CaseTypeID:         text(monitor.CaseTypeId, priorMonitor.CaseTypeID),
			AutoResolveEnabled: flag(monitor.AutoResolveEnabled, priorMonitor.AutoResolveEnabled),
		},
	}
}

// caseManagementSetting returns the value from the API. If the API leaves the setting out, a prior false, 0 or "" stays:
// otherwise a setting that is configured as off could differ from the configuration on every plan.
func caseManagementSetting[T attr.Value](value, prior, zero T) T {
	if value.IsNull() && prior.Equal(zero) {
		return prior
	}
	return value
}

func caseManagementValueOrZero[T any](value *T) T {
	if value == nil {
		return *new(T)
	}
	return *value
}

// caseManagementSet returns an empty set, not null, if the API leaves the list out.
func caseManagementSet[T any](ctx context.Context, elementType attr.Type, values []T) types.Set {
	set, _ := types.SetValueFrom(ctx, elementType, append([]T{}, values...))
	return set
}
