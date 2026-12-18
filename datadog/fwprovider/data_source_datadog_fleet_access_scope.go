package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var _ datasource.DataSourceWithConfigure = &fleetAccessScopeDataSource{}

type fleetAccessScopeDataSource struct {
	Api  fleetAccessScopesAPI
	Auth context.Context
}

func NewFleetAccessScopeDataSource() datasource.DataSource {
	return &fleetAccessScopeDataSource{}
}

func (d *fleetAccessScopeDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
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

func (d *fleetAccessScopeDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = "fleet_access_scope"
}

func (d *fleetAccessScopeDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Retrieves a Fleet Automation access scope by ID. The users, roles, and teams that have access to the scope are defined in its restriction policy on `fleet-scope:<id>`. " +
			"Access scope endpoints are in Preview and require an application key with the `hosts_read` permission.",
		Attributes: fleetAccessScopeDataSourceAttributes(true),
	}
}

func (d *fleetAccessScopeDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var config fleetAccessScopeDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, diags := parseFleetAccessScopeID(config.ID.ValueString())
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := d.Api.GetFleetAccessScopeV2(d.Auth, id)
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			response.Diagnostics.AddError(
				"Fleet Automation access scope not found",
				fmt.Sprintf("No access scope exists with ID %q.", config.ID.ValueString()),
			)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error retrieving Fleet Automation access scope"), ""))
		return
	}

	state := fleetAccessScopeDataSourceModelFromAPI(apiResponse.GetData())
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func fleetAccessScopeDataSourceAttributes(idRequired bool) map[string]schema.Attribute {
	idAttribute := schema.StringAttribute{
		Description: "Unique identifier (UUID) of the access scope.",
		Computed:    !idRequired,
		Required:    idRequired,
	}
	if idRequired {
		// The API returns lowercase UUIDs; any other form would not match the configured ID.
		idAttribute.Validators = []validator.String{validators.CanonicalUUIDValidator()}
	}
	return map[string]schema.Attribute{
		"id": idAttribute,
		"description": schema.StringAttribute{
			Description: "Human-readable name of the access scope.",
			Computed:    true,
		},
		"query": schema.StringAttribute{
			Description: "Fleet query defining which Agents belong to the scope. An empty string matches every Agent.",
			Computed:    true,
		},
		"features": schema.SingleNestedAttribute{
			Description: "Deployment types governed by the access scope.",
			Computed:    true,
			Attributes: map[string]schema.Attribute{
				"upgrade": schema.BoolAttribute{
					Description: "Whether the scope governs Agent upgrade deployments.",
					Computed:    true,
				},
				"configure": schema.BoolAttribute{
					Description: "Whether the scope governs configuration deployments.",
					Computed:    true,
				},
			},
		},
		"created_at": schema.StringAttribute{
			Description: "Time the access scope was created, in RFC 3339 format.",
			Computed:    true,
		},
		"created_by": schema.StringAttribute{
			Description: "Handle of the user who created the access scope.",
			Computed:    true,
		},
		"updated_at": schema.StringAttribute{
			Description: "Time the access scope was last updated, in RFC 3339 format.",
			Computed:    true,
		},
		"updated_by": schema.StringAttribute{
			Description: "Handle of the user who last updated the access scope.",
			Computed:    true,
		},
	}
}
