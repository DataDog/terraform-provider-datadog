package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var _ datasource.DataSourceWithConfigure = &tenantBasedHandleDataSource{}

type tenantBasedHandleDataSource struct {
	Api  *datadogV2.MicrosoftTeamsIntegrationApi
	Auth context.Context
}

type tenantBasedHandleDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	TenantID    types.String `tfsdk:"tenant_id"`
	Name        types.String `tfsdk:"name"`
	TenantName  types.String `tfsdk:"tenant_name"`
	TeamID      types.String `tfsdk:"team_id"`
	TeamName    types.String `tfsdk:"team_name"`
	ChannelID   types.String `tfsdk:"channel_id"`
	ChannelName types.String `tfsdk:"channel_name"`
}

func NewTenantBasedHandleDataSource() datasource.DataSource {
	return &tenantBasedHandleDataSource{}
}

func (d *tenantBasedHandleDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	d.Api = providerData.DatadogApiInstances.GetMicrosoftTeamsIntegrationApiV2()
	d.Auth = providerData.Auth
}

func (d *tenantBasedHandleDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = "integration_ms_teams_tenant_based_handle"
}

func (d *tenantBasedHandleDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Use this data source to retrieve information about an existing Datadog Microsoft Teams Integration tenant-based handle.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"tenant_id": schema.StringAttribute{
				Description: "Your tenant id.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "Your tenant-based handle name.",
				Required:    true,
			},
			"tenant_name": schema.StringAttribute{
				Description: "Your tenant name.",
				Computed:    true,
			},
			"team_id": schema.StringAttribute{
				Description: "Your team id.",
				Computed:    true,
			},
			"team_name": schema.StringAttribute{
				Description: "Your team name.",
				Computed:    true,
			},
			"channel_id": schema.StringAttribute{
				Description: "Your channel id.",
				Computed:    true,
			},
			"channel_name": schema.StringAttribute{
				Description: "Your channel name.",
				Computed:    true,
			},
		},
	}
}

func (d *tenantBasedHandleDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state tenantBasedHandleDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	tenantID := state.TenantID.ValueString()
	name := state.Name.ValueString()

	resp, _, err := d.Api.ListTenantBasedHandles(d.Auth, *datadogV2.NewListTenantBasedHandlesOptionalParameters().WithTenantId(tenantID).WithName(name))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error listing tenant-based handles"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	// The API filters may be partial matches, so match exactly on the client side.
	var found *datadogV2.MicrosoftTeamsTenantBasedHandleInfoResponseData
	for i := range resp.Data {
		attrs := resp.Data[i].GetAttributes()
		if attrs.GetName() == name && (attrs.TenantId == nil || attrs.GetTenantId() == tenantID) {
			found = &resp.Data[i]
			break
		}
	}
	if found == nil {
		response.Diagnostics.AddError("tenant-based handle not found", "no handle named \""+name+"\" exists for tenant_id \""+tenantID+"\"")
		return
	}

	attrs := found.GetAttributes()
	state.ID = types.StringValue(found.GetId())
	state.TenantName = types.StringValue(attrs.GetTenantName())
	state.TeamID = types.StringValue(attrs.GetTeamId())
	state.TeamName = types.StringValue(attrs.GetTeamName())
	state.ChannelID = types.StringValue(attrs.GetChannelId())
	state.ChannelName = types.StringValue(attrs.GetChannelName())

	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}
