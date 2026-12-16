package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var _ datasource.DataSourceWithConfigure = &fleetConfigPolicyDataSource{}

type fleetConfigPolicyDataSource struct {
	Api  fleetConfigPoliciesAPI
	Auth context.Context
}

func NewFleetConfigPolicyDataSource() datasource.DataSource {
	return &fleetConfigPolicyDataSource{}
}

func (d *fleetConfigPolicyDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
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

func (d *fleetConfigPolicyDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = "fleet_config_policy"
}

func (d *fleetConfigPolicyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Retrieves a Fleet Automation configuration policy by ID, including audit metadata, resolved target packages, and its latest reconciliation summary. Configuration policy endpoints are in Preview and require an application key with the `hosts_read` permission.",
		Attributes:  fleetConfigPolicyDataSourceAttributes(true),
	}
}

func (d *fleetConfigPolicyDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var config fleetConfigPolicyDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := d.Api.GetFleetConfigPolicyV2(d.Auth, config.ID.ValueString())
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			response.Diagnostics.AddError(
				"Fleet Automation configuration policy not found",
				fmt.Sprintf("No configuration policy exists with ID %q.", config.ID.ValueString()),
			)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error retrieving Fleet Automation configuration policy"), ""))
		return
	}

	state, diags := fleetConfigPolicyDataSourceModelFromAPI(ctx, apiResponse.GetData())
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func fleetConfigPolicyDataSourceAttributes(idRequired bool) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Description: "Unique identifier of the Fleet Automation configuration policy.",
			Computed:    !idRequired,
			Required:    idRequired,
		},
		"name": schema.StringAttribute{
			Description: "Human-readable name of the configuration policy.",
			Computed:    true,
		},
		"description": schema.StringAttribute{
			Description: "Description of the configuration policy.",
			Computed:    true,
		},
		"status": schema.StringAttribute{
			Description: "Lifecycle status of the configuration policy (`active` or `inactive`).",
			Computed:    true,
		},
		"query": schema.StringAttribute{
			Description: "Fleet host filter query. An empty string matches all hosts.",
			Computed:    true,
		},
		"tags": schema.SetAttribute{
			Description: "Policy metadata tags, separate from Agent configuration tags.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"config_operations": schema.StringAttribute{
			Description: "JSON-encoded array of installer file operations.",
			Computed:    true,
			CustomType:  jsontypes.NormalizedType{},
		},
		"target_packages": schema.ListNestedAttribute{
			Description: "Prepared APM packages managed by the configuration policy, including any server-selected `datadog-apm-inject` package.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Description: "Prepared APM package name.",
						Computed:    true,
					},
					"version": schema.StringAttribute{
						Description: "Prepared APM package version or major/minor version alias.",
						Computed:    true,
					},
				},
			},
		},
		"version": schema.Int64Attribute{
			Description: "Server-owned policy version, starting at 1 and incremented on each update.",
			Computed:    true,
		},
		"created_by": schema.StringAttribute{
			Description: "Handle of the user or service account that created the configuration policy.",
			Computed:    true,
		},
		"updated_by": schema.StringAttribute{
			Description: "Handle of the user or service account that last updated the configuration policy.",
			Computed:    true,
		},
		"created_at_unix": schema.Int64Attribute{
			Description: "Unix timestamp in seconds when the configuration policy was created.",
			Computed:    true,
		},
		"updated_at_unix": schema.Int64Attribute{
			Description: "Unix timestamp in seconds when the configuration policy was last updated.",
			Computed:    true,
		},
		"latest_reconciliation": schema.SingleNestedAttribute{
			Description: "Summary of the latest reconciliation job for the configuration policy, or null if none has run.",
			Computed:    true,
			Attributes: map[string]schema.Attribute{
				"job_id": schema.StringAttribute{
					Description: "Unique identifier of the latest reconciliation job.",
					Computed:    true,
				},
				"high_level_status": schema.StringAttribute{
					Description: "High-level execution status of the reconciliation job.",
					Computed:    true,
				},
				"start_time_unix": schema.Int64Attribute{
					Description: "Unix timestamp in seconds when the reconciliation job started.",
					Computed:    true,
				},
				"end_time_unix": schema.Int64Attribute{
					Description: "Unix timestamp in seconds when the reconciliation job finished, or null if still running.",
					Computed:    true,
				},
				"counts_per_status": schema.MapAttribute{
					Description: "Number of hosts in each reconciliation status.",
					Computed:    true,
					ElementType: types.Int64Type,
				},
			},
		},
	}
}
