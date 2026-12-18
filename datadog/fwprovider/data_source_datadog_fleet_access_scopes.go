package fwprovider

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var _ datasource.DataSourceWithConfigure = &fleetAccessScopesDataSource{}

type fleetAccessScopesDataSourceModel struct {
	Scopes     []fleetAccessScopeDataSourceModel `tfsdk:"scopes"`
	TotalCount types.Int64                       `tfsdk:"total_count"`
}

type fleetAccessScopesDataSource struct {
	Api  fleetAccessScopesAPI
	Auth context.Context
}

func NewFleetAccessScopesDataSource() datasource.DataSource {
	return &fleetAccessScopesDataSource{}
}

func (d *fleetAccessScopesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	providerData, ok := request.ProviderData.(*FrameworkProvider)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *FrameworkProvider, got %T. Please report this issue to the provider developers.", request.ProviderData),
		)
		return
	}
	d.Api = providerData.DatadogApiInstances.GetFleetAutomationApiV2()
	d.Auth = providerData.Auth
}

func (d *fleetAccessScopesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = "fleet_access_scopes"
}

func (d *fleetAccessScopesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Lists all Fleet Automation access scopes of the organization, sorted by ID. When the organization has no access scope, Datadog creates its default scope on first listing. " +
			"Access scope endpoints are in Preview and require an application key with the `hosts_read` permission.",
		Attributes: map[string]schema.Attribute{
			"scopes": schema.ListNestedAttribute{
				Description: "Fleet Automation access scopes, sorted by ID.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: fleetAccessScopeDataSourceAttributes(false),
				},
			},
			"total_count": schema.Int64Attribute{
				Description: "Total number of access scopes in the organization.",
				Computed:    true,
			},
		},
	}
}

func (d *fleetAccessScopesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, response *datasource.ReadResponse) {
	scopes, totalCount, httpResponse, err := listAllFleetAccessScopes(d.Auth, d.Api)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error listing Fleet Automation access scopes"), ""))
		return
	}

	sort.Slice(scopes, func(i, j int) bool { return scopes[i].GetId().String() < scopes[j].GetId().String() })
	state := fleetAccessScopesDataSourceModel{
		Scopes:     make([]fleetAccessScopeDataSourceModel, 0, len(scopes)),
		TotalCount: types.Int64Value(totalCount),
	}
	for _, scope := range scopes {
		state.Scopes = append(state.Scopes, fleetAccessScopeDataSourceModelFromAPI(scope))
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}
