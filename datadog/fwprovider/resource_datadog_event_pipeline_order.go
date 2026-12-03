package fwprovider

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// eventPipelineMutex serialises every write to event pipelines and to the pipeline order.
// The API keeps the pipelines and their order in one per-org document, so concurrent
// writes conflict when resources are applied in parallel.
var eventPipelineMutex = sync.Mutex{}

var (
	_ resource.ResourceWithConfigure   = &eventPipelineOrderResource{}
	_ resource.ResourceWithImportState = &eventPipelineOrderResource{}
)

type eventPipelineOrderResource struct {
	Api  *datadogV2.EventPipelinesApi
	Auth context.Context
}

type eventPipelineOrderModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Pipelines types.List   `tfsdk:"pipelines"`
}

func NewEventPipelineOrderResource() resource.Resource {
	return &eventPipelineOrderResource{}
}

func (r *eventPipelineOrderResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetEventPipelinesApiV2()
	r.Auth = providerData.Auth
}

func (r *eventPipelineOrderResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "event_pipeline_order"
}

func (r *eventPipelineOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog event pipeline order resource, which sets the order in which event pipelines process events. " +
			"There is a single order per organization, so define at most one `datadog_event_pipeline_order` resource. " +
			"The order must list every event pipeline in the organization exactly once, including read-only integration pipelines. " +
			"Deleting this resource only removes it from the Terraform state; the order in Datadog is left unchanged. " +
			"Requires an application key with the `events_write_pipelines` scope. " +
			"Order writes are serialised with `datadog_event_pipeline` writes in the provider, so they don't conflict when resources are applied in parallel. " +
			"VRL processors and nested pipelines are not supported by `datadog_event_pipeline` in this version.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the pipeline order. Set to `name`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the pipeline order. It is only used to identify the resource in Terraform.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"pipelines": schema.ListAttribute{
				Description: "The IDs of every event pipeline in the organization, in processing order.",
				ElementType: types.StringType,
				Required:    true,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					listvalidator.UniqueValues(),
				},
			},
		},
	}
}

func (r *eventPipelineOrderResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("name"), request, response)
}

func (r *eventPipelineOrderResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state eventPipelineOrderModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.GetEventPipelineOrder(r.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving event pipeline order"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	setEventPipelineOrderState(&state, resp, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *eventPipelineOrderResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan eventPipelineOrderModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.applyOrder(ctx, &plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *eventPipelineOrderResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan eventPipelineOrderModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.applyOrder(ctx, &plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

// Delete is a no-op: the pipeline order can't be deleted. Removing this resource from the
// configuration only stops Terraform from managing the order.
func (r *eventPipelineOrderResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *eventPipelineOrderResource) applyOrder(ctx context.Context, plan *eventPipelineOrderModel, diags *diag.Diagnostics) {
	var pipelineIDs []string
	diags.Append(plan.Pipelines.ElementsAs(ctx, &pipelineIDs, false)...)
	if diags.HasError() {
		return
	}

	eventPipelineMutex.Lock()
	defer eventPipelineMutex.Unlock()

	resp, httpResp, err := r.Api.UpdateEventPipelineOrder(r.Auth, buildEventPipelineOrderRequest(pipelineIDs))
	if err != nil {
		summary := utils.FrameworkErrorDiag(err, "error updating event pipeline order")
		// A 4xx usually means the requested order doesn't list every pipeline exactly once.
		// Show the current order next to the requested one so the difference is easy to spot.
		if httpResp != nil && httpResp.StatusCode >= 400 && httpResp.StatusCode < 500 {
			if current, _, getErr := r.Api.GetEventPipelineOrder(r.Auth); getErr == nil {
				diags.AddError(summary.Summary(), fmt.Sprintf("%s\n\nRequested pipeline IDs: %s\nCurrent pipeline IDs:   %s",
					summary.Detail(), strings.Join(pipelineIDs, ", "), strings.Join(current.Data.Attributes.GetPipelineIds(), ", ")))
				return
			}
		}
		diags.Append(summary)
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return
	}
	setEventPipelineOrderState(plan, resp, diags)
}

func buildEventPipelineOrderRequest(pipelineIDs []string) datadogV2.EventPipelineOrderUpdateRequest {
	attributes := datadogV2.NewEventPipelineOrderAttributes(pipelineIDs)
	data := datadogV2.NewEventPipelineOrderUpdateData(*attributes, datadogV2.EVENTPIPELINEORDERTYPE_EVENT_PIPELINE_ORDER)
	return *datadogV2.NewEventPipelineOrderUpdateRequest(*data)
}

func setEventPipelineOrderState(state *eventPipelineOrderModel, resp datadogV2.EventPipelineOrderResponse, diags *diag.Diagnostics) {
	ids := resp.Data.Attributes.GetPipelineIds()
	elements := make([]attr.Value, 0, len(ids))
	for _, id := range ids {
		elements = append(elements, types.StringValue(id))
	}
	pipelines, d := types.ListValue(types.StringType, elements)
	diags.Append(d...)
	state.Pipelines = pipelines
	state.ID = state.Name
}
