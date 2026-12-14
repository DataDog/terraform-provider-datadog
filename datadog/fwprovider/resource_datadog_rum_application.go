package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &rumApplicationResource{}
	_ resource.ResourceWithImportState = &rumApplicationResource{}
)

type rumApplicationResource struct {
	Api  *datadogV2.RUMApi
	Auth context.Context
}

type rumApplicationModel struct {
	ID                             types.String `tfsdk:"id"`
	Name                           types.String `tfsdk:"name"`
	Type                           types.String `tfsdk:"type"`
	ClientToken                    types.String `tfsdk:"client_token"`
	RumEventProcessingState        types.String `tfsdk:"rum_event_processing_state"`
	ProductAnalyticsRetentionState types.String `tfsdk:"product_analytics_retention_state"`
	ApiKeyID                       types.Int32  `tfsdk:"api_key_id"`
	CreateDefaultRetentionFilters  types.Bool   `tfsdk:"create_default_retention_filters"`
}

func NewRumApplicationResource() resource.Resource {
	return &rumApplicationResource{}
}

func (r *rumApplicationResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetRumApiV2()
	r.Auth = providerData.Auth
}

func (r *rumApplicationResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "rum_application"
}

func (r *rumApplicationResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog RUM application resource. This can be used to create and manage Datadog RUM applications.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the RUM application.",
			},
			"type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("browser"),
				Description: "Type of the RUM application. Supported values are `browser`, `ios`, `android`, `react-native`, `flutter`, `roku`, `electron`, `unity`, `kotlin-multiplatform`, `react`, `nextjs`, `angular`, `vuejs`, `nuxt`, `tanstack`, `maui`, `salesforce-lwc`, `shopify`, `cpp`, `unreal`.",
			},
			"client_token": schema.StringAttribute{
				Computed:    true,
				Description: "The client token.",
			},
			"rum_event_processing_state": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Configures which RUM events are processed and stored for the application. `ALL` enables RUM, `ERROR_FOCUSED_MODE` uses the application for Error Tracking only, without RUM, and `NONE` disables RUM event processing. If not set, Datadog uses `ALL` when the application is created.",
				Validators: []validator.String{
					stringvalidator.OneOf("ALL", "ERROR_FOCUSED_MODE", "NONE"),
				},
			},
			"product_analytics_retention_state": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Controls the retention policy for Product Analytics data derived from RUM events. `MAX` enables Product Analytics for the application, and `NONE` disables it. If not set, Datadog picks the value when the application is created.",
				Validators: []validator.String{
					stringvalidator.OneOf("MAX", "NONE"),
				},
			},
			"create_default_retention_filters": schema.BoolAttribute{
				Optional:    true,
				Description: "Whether to create the default retention filters (`Sessions with errors` and `Sessions`, both at 100%) when the application is created. Defaults to `true` on the API side. Set to `false` to create the application without them, such as when you manage its retention filters in the same configuration. Permanent retention filters are always created. This setting only applies during application creation. Changing it afterward doesn't add or remove filters.",
			},
			"id": utils.ResourceIDAttribute(),
			"api_key_id": schema.Int32Attribute{
				Computed:    true,
				Description: "ID of the API key associated with the application.",
				PlanModifiers: []planmodifier.Int32{
					int32planmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *rumApplicationResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

func (r *rumApplicationResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state rumApplicationModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, ok := parseRUMApplicationID(state.ID, &response.Diagnostics)
	if !ok {
		return
	}
	resp, httpResp, err := r.Api.GetRUMApplication(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving RumApplication"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	r.updateState(ctx, &state, &resp)

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *rumApplicationResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state rumApplicationModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	body, diags := r.buildRumApplicationRequestBody(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.CreateRUMApplication(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving RumApplication"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}
	r.updateState(ctx, &state, &resp)

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *rumApplicationResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state rumApplicationModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, ok := parseRUMApplicationID(state.ID, &response.Diagnostics)
	if !ok {
		return
	}

	body, diags := r.buildRumApplicationUpdateRequestBody(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.UpdateRUMApplication(r.Auth, id, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving Rum Application"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}
	r.updateState(ctx, &state, &resp)

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *rumApplicationResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state rumApplicationModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, ok := parseRUMApplicationID(state.ID, &response.Diagnostics)
	if !ok {
		return
	}

	httpResp, err := r.Api.DeleteRUMApplication(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting rum_application"))
		return
	}
}

func (r *rumApplicationResource) updateState(ctx context.Context, state *rumApplicationModel, resp *datadogV2.RUMApplicationResponse) {
	state.ID = types.StringValue(resp.Data.GetId().String())

	data := resp.GetData()
	attributes := data.GetAttributes()

	if clientToken, ok := attributes.GetClientTokenOk(); ok {
		state.ClientToken = types.StringValue(*clientToken)
	}

	if apiKeyID, ok := attributes.GetApiKeyIdOk(); ok {
		state.ApiKeyID = types.Int32Value(*apiKeyID)
	}

	if name, ok := attributes.GetNameOk(); ok {
		state.Name = types.StringValue(*name)
	}

	if typeVar, ok := attributes.GetTypeOk(); ok {
		state.Type = types.StringValue(*typeVar)
	}

	// Extract Product Scales fields from nested structure
	if productScales, ok := attributes.GetProductScalesOk(); ok {
		if rumEventProcessingScale, ok := productScales.GetRumEventProcessingScaleOk(); ok {
			if scaleState, ok := rumEventProcessingScale.GetStateOk(); ok {
				state.RumEventProcessingState = types.StringValue(string(*scaleState))
			}
		}
		if productAnalyticsRetentionScale, ok := productScales.GetProductAnalyticsRetentionScaleOk(); ok {
			if scaleState, ok := productAnalyticsRetentionScale.GetStateOk(); ok {
				state.ProductAnalyticsRetentionState = types.StringValue(string(*scaleState))
			}
		}
	}
}

func (r *rumApplicationResource) buildRumApplicationRequestBody(ctx context.Context, state *rumApplicationModel) (*datadogV2.RUMApplicationCreateRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	attributes := datadogV2.NewRUMApplicationCreateAttributesWithDefaults()
	// The generated client defaults this optional field to true. Clear it so the
	// request matches what this resource sent before it existed.
	attributes.CreateDefaultRetentionFilters = nil

	attributes.SetName(state.Name.ValueString())
	if !state.Type.IsNull() {
		attributes.SetType(datadogV2.RUMApplicationPlatformType(state.Type.ValueString()))
	}

	// Add Product Scales fields if they are set
	if !state.RumEventProcessingState.IsNull() && !state.RumEventProcessingState.IsUnknown() {
		attributes.SetRumEventProcessingState(datadogV2.RUMEventProcessingState(state.RumEventProcessingState.ValueString()))
	}

	if !state.ProductAnalyticsRetentionState.IsNull() && !state.ProductAnalyticsRetentionState.IsUnknown() {
		attributes.SetProductAnalyticsRetentionState(datadogV2.RUMProductAnalyticsRetentionStateRequest(state.ProductAnalyticsRetentionState.ValueString()))
	}

	if !state.CreateDefaultRetentionFilters.IsNull() && !state.CreateDefaultRetentionFilters.IsUnknown() {
		attributes.SetCreateDefaultRetentionFilters(state.CreateDefaultRetentionFilters.ValueBool())
	}

	req := datadogV2.NewRUMApplicationCreateRequestWithDefaults()
	req.Data = *datadogV2.NewRUMApplicationCreateWithDefaults()
	req.Data.SetAttributes(*attributes)

	return req, diags
}

func (r *rumApplicationResource) buildRumApplicationUpdateRequestBody(ctx context.Context, state *rumApplicationModel) (*datadogV2.RUMApplicationUpdateRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	attributes := datadogV2.NewRUMApplicationUpdateAttributesWithDefaults()

	attributes.SetName(state.Name.ValueString())
	if !state.Type.IsNull() {
		attributes.SetType(datadogV2.RUMApplicationPlatformType(state.Type.ValueString()))
	}

	// Add Product Scales fields if they are set
	if !state.RumEventProcessingState.IsNull() && !state.RumEventProcessingState.IsUnknown() {
		attributes.SetRumEventProcessingState(datadogV2.RUMEventProcessingState(state.RumEventProcessingState.ValueString()))
	}

	if !state.ProductAnalyticsRetentionState.IsNull() && !state.ProductAnalyticsRetentionState.IsUnknown() {
		attributes.SetProductAnalyticsRetentionState(datadogV2.RUMProductAnalyticsRetentionStateRequest(state.ProductAnalyticsRetentionState.ValueString()))
	}

	req := datadogV2.NewRUMApplicationUpdateRequestWithDefaults()
	req.Data = *datadogV2.NewRUMApplicationUpdateWithDefaults()
	id, ok := parseRUMApplicationID(state.ID, &diags)
	if !ok {
		return nil, diags
	}
	req.Data.SetId(id)
	req.Data.SetAttributes(*attributes)
	return req, diags
}

func parseRUMApplicationID(id types.String, diags *diag.Diagnostics) (uuid.UUID, bool) {
	appID, err := uuid.Parse(id.ValueString())
	if err != nil {
		diags.AddError("error parsing RUM application ID as UUID", err.Error())
		return uuid.Nil, false
	}
	return appID, true
}
