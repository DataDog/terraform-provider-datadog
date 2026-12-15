package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var _ datasource.DataSourceWithConfigure = &securityFindingsNotificationRuleDataSource{}

type securityFindingsNotificationRuleDataSource struct {
	Api  *datadogV2.SecurityMonitoringApi
	Auth context.Context
}

// The data source reads the same attributes as the resource, so it reuses the resource model.
type securityFindingsNotificationRuleDataSourceModel = securityFindingsNotificationRuleModel

func NewSecurityFindingsNotificationRuleDataSource() datasource.DataSource {
	return &securityFindingsNotificationRuleDataSource{}
}

func (d *securityFindingsNotificationRuleDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "security_findings_notification_rule"
}

func (d *securityFindingsNotificationRuleDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Use this data source to retrieve information about an existing security findings notification rule.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the security findings notification rule.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The name of the notification rule.",
				Computed:    true,
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the notification rule is enabled.",
				Computed:    true,
			},
			"routing": schema.SingleNestedAttribute{
				Description: "The routing configuration for the notification rule.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						Description: "The routing mode for the notification rule.",
						Computed:    true,
					},
					"targets": schema.ListAttribute{
						Description: "The targets to notify when the routing mode is `manual`.",
						Computed:    true,
						ElementType: types.StringType,
					},
					"fallback": schema.StringAttribute{
						Description: "The target notified when the finding cannot be routed to a team.",
						Computed:    true,
					},
				},
			},
			"rule": schema.SingleNestedAttribute{
				Description: "The findings the rule sends notifications for.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"finding_types": schema.SetAttribute{
						Description: "The finding types that the notification rule applies to.",
						Computed:    true,
						ElementType: types.StringType,
					},
					"query": schema.StringAttribute{
						Description: "The search query following the findings search syntax.",
						Computed:    true,
					},
				},
			},
			"aggregation": schema.SingleNestedAttribute{
				Description: "How the rule groups notifications.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"window": schema.Int64Attribute{
						Description: "The time window in milliseconds during which new findings are grouped into one notification.",
						Computed:    true,
					},
				},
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
		},
	}
}

func (d *securityFindingsNotificationRuleDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	d.Api = providerData.DatadogApiInstances.GetSecurityMonitoringApiV2()
	d.Auth = providerData.Auth
}

func (d *securityFindingsNotificationRuleDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state securityFindingsNotificationRuleDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	resp, _, err := d.Api.GetSecurityFindingsNotificationRule(d.Auth, id)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving notification rule"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	// The read shares the response mapping with the resource: same rule, same state shape.
	resource := &securityFindingsNotificationRuleResource{}
	response.Diagnostics.Append(resource.updateState(ctx, &state, &resp)...)

	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}
