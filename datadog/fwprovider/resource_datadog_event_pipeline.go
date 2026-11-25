package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.ResourceWithConfigure   = &eventPipelineResource{}
	_ resource.ResourceWithImportState = &eventPipelineResource{}
)

type eventPipelineResource struct {
	Api  *datadogV2.EventPipelinesApi
	Auth context.Context
}

type eventPipelineModel struct {
	ID          types.String                  `tfsdk:"id"`
	Name        types.String                  `tfsdk:"name"`
	IsEnabled   types.Bool                    `tfsdk:"is_enabled"`
	Description types.String                  `tfsdk:"description"`
	Tags        types.Set                     `tfsdk:"tags"`
	Filter      *eventPipelineFilterModel     `tfsdk:"filter"`
	Processors  []eventPipelineProcessorModel `tfsdk:"processors"`
}

type eventPipelineFilterModel struct {
	Query types.String `tfsdk:"query"`
}

func NewEventPipelineResource() resource.Resource {
	return &eventPipelineResource{}
}

func (r *eventPipelineResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetEventPipelinesApiV2()
	r.Auth = providerData.Auth
}

func (r *eventPipelineResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "event_pipeline"
}

func (r *eventPipelineResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog event pipeline resource, which processes events that match its filter with an ordered list of processors. " +
			"Requires an application key with the `events_write_pipelines` and `events_write_processors` scopes. " +
			"VRL processors and nested pipelines are not supported.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the event pipeline.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the event pipeline.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 150),
				},
			},
			"is_enabled": schema.BoolAttribute{
				Description: "Whether the event pipeline is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"description": schema.StringAttribute{
				Description: "A description of the event pipeline.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(35000),
				},
			},
			"tags": schema.SetAttribute{
				Description: "A list of tags associated with the event pipeline.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"filter": schema.SingleNestedAttribute{
				Description: "The filter that selects which events the pipeline processes.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"query": schema.StringAttribute{
						Description: "The event search query that selects which events the pipeline processes.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtMost(5000),
						},
					},
				},
			},
			"processors": eventPipelineProcessorsAttribute(),
		},
	}
}

func (r *eventPipelineResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

// The lifecycle methods are implemented in ECT-6930. Until then, the resource only
// exposes its schema so that configurations can be validated.

func (r *eventPipelineResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan eventPipelineModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.AddError("datadog_event_pipeline is not implemented yet", "Create is not supported yet.")
}

func (r *eventPipelineResource) Read(_ context.Context, _ resource.ReadRequest, response *resource.ReadResponse) {
	response.Diagnostics.AddError("datadog_event_pipeline is not implemented yet", "Read is not supported yet.")
}

func (r *eventPipelineResource) Update(_ context.Context, _ resource.UpdateRequest, response *resource.UpdateResponse) {
	response.Diagnostics.AddError("datadog_event_pipeline is not implemented yet", "Update is not supported yet.")
}

func (r *eventPipelineResource) Delete(_ context.Context, _ resource.DeleteRequest, response *resource.DeleteResponse) {
	response.Diagnostics.AddError("datadog_event_pipeline is not implemented yet", "Delete is not supported yet.")
}
