package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &fleetAccessScopeResource{}
	_ resource.ResourceWithImportState = &fleetAccessScopeResource{}
)

type fleetAccessScopeResource struct {
	Api  fleetAccessScopesAPI
	Auth context.Context
}

func NewFleetAccessScopeResource() resource.Resource {
	return &fleetAccessScopeResource{}
}

func (r *fleetAccessScopeResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}
	providerData, ok := request.ProviderData.(*FrameworkProvider)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *FrameworkProvider, got %T. Please report this issue to the provider developers.", request.ProviderData),
		)
		return
	}
	r.Api = providerData.DatadogApiInstances.GetFleetAutomationApiV2()
	r.Auth = providerData.Auth
}

func (r *fleetAccessScopeResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "fleet_access_scope"
}

func (r *fleetAccessScopeResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Fleet Automation access scope. An access scope defines a group of Agents, matched by a fleet query, and the deployment types it governs. " +
			"This resource does not grant access to anyone: manage the users, roles, and teams that can use the scope with `datadog_restriction_policy` on the resource `fleet-scope:<id>` " +
			"(the `editor` relation allows deploying to the scope's Agents, `viewer` only allows viewing it). Deleting the scope also deletes its restriction policy. " +
			"Access scope endpoints are in Preview and require an application key with the `hosts_read` and `user_access_manage` permissions.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"description": schema.StringAttribute{
				Description: "Human-readable name of the access scope.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.UTF8LengthBetween(1, fleetAccessScopeDescriptionMaxLength),
					fleetAccessScopeDescriptionValidator{},
				},
			},
			"query": schema.StringAttribute{
				Description: "Fleet query defining which Agents belong to the scope. An empty string matches every Agent.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Validators: []validator.String{
					stringvalidator.UTF8LengthAtMost(fleetAccessScopeQueryMaxLength),
					fleetAccessScopeQueryValidator{},
				},
			},
			"features": schema.SingleNestedAttribute{
				Description: "Deployment types governed by the access scope. At least one of `upgrade` or `configure` must be `true`.",
				Required:    true,
				Validators:  []validator.Object{fleetAccessScopeFeaturesValidator{}},
				Attributes: map[string]schema.Attribute{
					"upgrade": schema.BoolAttribute{
						Description: "Whether the scope governs Agent upgrade deployments.",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
					"configure": schema.BoolAttribute{
						Description: "Whether the scope governs configuration deployments.",
						Optional:    true,
						Computed:    true,
						Default:     booldefault.StaticBool(false),
					},
				},
			},
		},
	}
}

func (r *fleetAccessScopeResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *fleetAccessScopeResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan fleetAccessScopeResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.Api.CreateFleetAccessScopeV2(r.Auth, buildFleetAccessScopeCreateRequest(&plan))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error creating Fleet Automation access scope"), ""))
		return
	}

	updateFleetAccessScopeResourceModel(&plan, apiResponse.GetData())
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *fleetAccessScopeResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state fleetAccessScopeResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, diags := parseFleetAccessScopeID(state.ID.ValueString())
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.Api.GetFleetAccessScopeV2(r.Auth, id)
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error retrieving Fleet Automation access scope"), ""))
		return
	}

	updateFleetAccessScopeResourceModel(&state, apiResponse.GetData())
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *fleetAccessScopeResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state fleetAccessScopeResourceModel
	var plan fleetAccessScopeResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, diags := parseFleetAccessScopeID(state.ID.ValueString())
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	apiResponse, httpResponse, err := r.Api.UpdateFleetAccessScopeV2(r.Auth, id, buildFleetAccessScopeUpdateRequest(id, &plan))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error updating Fleet Automation access scope"), ""))
		return
	}

	updateFleetAccessScopeResourceModel(&plan, apiResponse.GetData())
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *fleetAccessScopeResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state fleetAccessScopeResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, diags := parseFleetAccessScopeID(state.ID.ValueString())
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResponse, err := r.Api.DeleteFleetAccessScopeV2(r.Auth, id)
	if err != nil && (httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound) {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResponse, "error deleting Fleet Automation access scope"), ""))
	}
}
