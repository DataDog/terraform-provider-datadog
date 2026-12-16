package fwprovider

import (
	"context"
	"fmt"
	"sort"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var _ datasource.DataSourceWithConfigure = &fleetConfigPoliciesDataSource{}

type fleetConfigPoliciesDataSourceModel struct {
	Policies   []fleetConfigPolicyDataSourceModel `tfsdk:"policies"`
	TotalCount types.Int64                        `tfsdk:"total_count"`
}

type fleetConfigPoliciesDataSource struct {
	Api  fleetConfigPoliciesAPI
	Auth context.Context
}

func NewFleetConfigPoliciesDataSource() datasource.DataSource {
	return &fleetConfigPoliciesDataSource{}
}

func (d *fleetConfigPoliciesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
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

func (d *fleetConfigPoliciesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = "fleet_config_policies"
}

func (d *fleetConfigPoliciesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Lists Fleet Automation configuration policies in ID order. An empty result is successful. Configuration policy endpoints are in Preview and require an application key with the `hosts_read` permission.",
		Attributes: map[string]schema.Attribute{
			"policies": schema.ListNestedAttribute{
				Description: "Fleet Automation configuration policies, sorted by ID.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: fleetConfigPolicyDataSourceAttributes(false),
				},
			},
			"total_count": schema.Int64Attribute{
				Description: "Total number of configuration policies returned by the API.",
				Computed:    true,
			},
		},
	}
}

func (d *fleetConfigPoliciesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, response *datasource.ReadResponse) {
	apiResponse, httpResponse, err := d.Api.ListFleetConfigPoliciesV2(d.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error listing Fleet Automation configuration policies"), ""))
		return
	}

	state, diags := fleetConfigPoliciesDataSourceModelFromAPI(ctx, apiResponse)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func fleetConfigPoliciesDataSourceModelFromAPI(ctx context.Context, apiResponse datadogV2.FleetConfigPoliciesV2Response) (fleetConfigPoliciesDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	policies := append([]datadogV2.FleetConfigPolicyV2(nil), apiResponse.GetData()...)
	sort.Slice(policies, func(i, j int) bool { return policies[i].GetId() < policies[j].GetId() })

	state := fleetConfigPoliciesDataSourceModel{
		Policies:   make([]fleetConfigPolicyDataSourceModel, 0, len(policies)),
		TotalCount: types.Int64Value(int64(len(policies))),
	}
	if meta, ok := apiResponse.GetMetaOk(); ok && meta != nil {
		if page, ok := meta.GetPageOk(); ok && page != nil {
			if totalCount, ok := page.GetTotalCountOk(); ok && totalCount != nil {
				state.TotalCount = types.Int64Value(*totalCount)
			}
		}
	}
	for _, policy := range policies {
		model, modelDiags := fleetConfigPolicyDataSourceModelFromAPI(ctx, policy)
		diags.Append(modelDiags...)
		state.Policies = append(state.Policies, model)
	}
	return state, diags
}
