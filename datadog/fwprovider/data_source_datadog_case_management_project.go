package fwprovider

import (
	"context"
	"fmt"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var _ datasource.DataSourceWithConfigure = &caseManagementProjectDataSource{}

type caseManagementProjectDataSource struct {
	API  *datadogV2.CaseManagementApi
	Auth context.Context
}

func NewCaseManagementProjectDataSource() datasource.DataSource {
	return &caseManagementProjectDataSource{}
}

func (d *caseManagementProjectDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	providerData := request.ProviderData.(*FrameworkProvider)
	d.API = providerData.DatadogApiInstances.GetCaseManagementApiV2()
	d.Auth = providerData.Auth
}

func (d *caseManagementProjectDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = "case_management_project"
}

func (d *caseManagementProjectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Use this data source to retrieve information about an existing Datadog Case Management project, by ID or by key. The application key needs the `cases_read` permission.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "ID of the project. Set exactly one of `id` or `key`.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.ExactlyOneOf(path.MatchRoot("key"))},
			},
			"key": schema.StringAttribute{
				Description: "Key of the project, for example `SEC`. The letter case is ignored. Set exactly one of `id` or `key`.",
				Optional:    true,
				Computed:    true,
			},
			"name":                      schema.StringAttribute{Description: "Name of the project.", Computed: true},
			"default_work_type_id":      schema.StringAttribute{Description: "ID of the default case type of the project.", Computed: true},
			"enabled_custom_case_types": schema.SetAttribute{Description: "IDs of the custom case types that are enabled in the project.", Computed: true, ElementType: types.StringType},
			"settings": schema.SingleNestedAttribute{
				Description: "Settings of the project.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"auto_close_inactive_cases": schema.SingleNestedAttribute{
						Description: "Settings to close inactive cases automatically.",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							"enabled":                   schema.BoolAttribute{Description: "Whether inactive cases are closed automatically.", Computed: true},
							"max_inactive_time_in_secs": schema.Int64Attribute{Description: "Time in seconds that a case can be inactive before it is closed.", Computed: true},
						},
					},
					"auto_transition_assigned_cases": schema.SingleNestedAttribute{
						Description: "Settings to change the status of assigned cases automatically.",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							"auto_transition_assigned_cases_on_self_assigned": schema.BoolAttribute{Description: "Whether the status of a case changes automatically when users assign the case to themselves.", Computed: true},
						},
					},
					"notification": schema.SingleNestedAttribute{
						Description: "Notification settings of the project.",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							"enabled":                        schema.BoolAttribute{Description: "Whether notifications are enabled.", Computed: true},
							"destinations":                   schema.SetAttribute{Description: "Where notifications are sent: `1` for email, `2` for Slack, `3` for in-app.", Computed: true, ElementType: types.Int64Type},
							"notify_on_case_assignment":      schema.BoolAttribute{Description: "Whether a notification is sent when a case is assigned.", Computed: true},
							"notify_on_case_closed":          schema.BoolAttribute{Description: "Whether a notification is sent when a case is closed.", Computed: true},
							"notify_on_case_comment":         schema.BoolAttribute{Description: "Whether a notification is sent when a comment is added to a case.", Computed: true},
							"notify_on_case_comment_mention": schema.BoolAttribute{Description: "Whether a notification is sent when a user is mentioned in a case comment.", Computed: true},
							"notify_on_case_priority_change": schema.BoolAttribute{Description: "Whether a notification is sent when the priority of a case changes.", Computed: true},
							"notify_on_case_status_change":   schema.BoolAttribute{Description: "Whether a notification is sent when the status of a case changes.", Computed: true},
							"notify_on_case_unassignment":    schema.BoolAttribute{Description: "Whether a notification is sent when a case is unassigned.", Computed: true},
						},
					},
					"integration_monitor": schema.SingleNestedAttribute{
						Description: "Settings of the Datadog monitor integration.",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							"enabled":              schema.BoolAttribute{Description: "Whether the monitor integration is enabled.", Computed: true},
							"handle":               schema.StringAttribute{Description: "Handle to mention the project in monitors.", Computed: true},
							"case_type_id":         schema.StringAttribute{Description: "ID of the case type for the monitor integration.", Computed: true},
							"auto_resolve_enabled": schema.BoolAttribute{Description: "Whether auto-resolve is enabled.", Computed: true},
						},
					},
				},
			},
		},
	}
}

func (d *caseManagementProjectDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state caseManagementProjectModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	var project datadogV2.Project
	var err error
	if !state.ID.IsNull() {
		project, _, err = getCaseManagementProject(d.Auth, d.API, state.ID.ValueString())
	} else {
		project, err = d.findByKey(state.Key.ValueString())
	}
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading Case Management project"))
		return
	}
	state.refresh(ctx, project)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (d *caseManagementProjectDataSource) findByKey(key string) (datadogV2.Project, error) {
	response, _, err := d.API.GetProjects(d.Auth)
	if err != nil {
		return datadogV2.Project{}, err
	}
	var found []datadogV2.Project
	for _, project := range response.GetData() {
		if strings.EqualFold(project.Attributes.GetKey(), key) {
			found = append(found, project)
		}
	}
	if len(found) != 1 {
		return datadogV2.Project{}, fmt.Errorf("found %d projects with the key %q, expected exactly one", len(found), key)
	}
	return found[0], utils.CheckForUnparsed(found)
}
