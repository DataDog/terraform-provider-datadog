package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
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
	IsReadOnly  types.Bool                    `tfsdk:"is_read_only"`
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
			"Creating or updating a pipeline requires an application key with the `events_write_pipelines` and `events_write_processors` scopes; deleting one requires `events_write_pipelines`. " +
			"Supported processor types: grok parser, attribute remapper, category processor, aggregation key processor, arithmetic processor, date remapper, " +
			"lookup processor (manual table or reference table), service remapper, status remapper and string builder processor. " +
			"VRL processors and nested pipelines are not supported in this version. " +
			"Datadog-managed integration pipelines are read-only and can't be managed with this resource. " +
			"All of an organization's event pipelines are stored together, so the provider sends event pipeline and pipeline order writes one at a time; " +
			"applies with many pipelines take longer than with other resources, but don't conflict with each other. " +
			"In grok rules and string builder templates, write `%{` as `%%{` in HCL, since `%{` starts a Terraform template directive.",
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
				Description: "A description of the event pipeline. Omit it for no description; an empty string isn't accepted.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 35000),
				},
			},
			"tags": schema.SetAttribute{
				Description: "A list of tags associated with the event pipeline. Omit it for no tags; an empty list isn't accepted.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
			"filter": schema.SingleNestedAttribute{
				Description: "The filter that selects which events the pipeline processes.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"query": schema.StringAttribute{
						Description: "The event search query that selects which events the pipeline processes. Omit `filter` instead of setting an empty query.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthBetween(1, 5000),
						},
					},
				},
			},
			"processors": eventPipelineProcessorsAttribute(),
			"is_read_only": schema.BoolAttribute{
				Description: "Whether the event pipeline is read-only. This is true for Datadog-managed integration pipelines, which can't be modified.",
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *eventPipelineResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

func (r *eventPipelineResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan eventPipelineModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	body, diags := buildEventPipelineCreateRequest(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	eventPipelineMutex.Lock()
	defer eventPipelineMutex.Unlock()

	resp, httpResp, err := r.Api.CreateEventPipeline(r.Auth, body)
	if err != nil {
		response.Diagnostics.Append(eventPipelineAPIErrorDiag(err, httpResp, "error creating event pipeline"))
		return
	}

	response.Diagnostics.Append(setEventPipelineState(ctx, &plan, resp)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *eventPipelineResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state eventPipelineModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, httpResp, err := r.Api.GetEventPipeline(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(eventPipelineAPIErrorDiag(err, httpResp, "error retrieving event pipeline"))
		return
	}

	response.Diagnostics.Append(setEventPipelineState(ctx, &state, resp)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *eventPipelineResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan eventPipelineModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	// The API replaces the whole pipeline, so the request always carries every attribute.
	body, diags := buildEventPipelineUpdateRequest(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	eventPipelineMutex.Lock()
	defer eventPipelineMutex.Unlock()

	resp, httpResp, err := r.Api.UpdateEventPipeline(r.Auth, plan.ID.ValueString(), body)
	if err != nil {
		response.Diagnostics.Append(eventPipelineAPIErrorDiag(err, httpResp, "error updating event pipeline"))
		return
	}

	response.Diagnostics.Append(setEventPipelineState(ctx, &plan, resp)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (r *eventPipelineResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state eventPipelineModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	eventPipelineMutex.Lock()
	defer eventPipelineMutex.Unlock()

	httpResp, err := r.Api.DeleteEventPipeline(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			return
		}
		response.Diagnostics.Append(eventPipelineAPIErrorDiag(err, httpResp, "error deleting event pipeline"))
	}
}

// eventPipelineConflictHint is appended to the error detail when the API answers 409 Conflict.
const eventPipelineConflictHint = "The event pipeline was modified concurrently, in the Datadog UI or by another Terraform apply. " +
	"Run the apply again to retry."

func eventPipelineAPIErrorDiag(err error, httpResp *http.Response, msg string) diag.Diagnostic {
	d := utils.FrameworkErrorDiag(err, msg)
	if httpResp != nil && httpResp.StatusCode == http.StatusConflict {
		return diag.NewErrorDiagnostic(d.Summary(), d.Detail()+"\n\n"+eventPipelineConflictHint)
	}
	return d
}

// eventPipelineRequestAttributes holds the attributes shared by the create and update requests.
type eventPipelineRequestAttributes struct {
	Name        string
	IsEnabled   *bool
	Description *string
	Filter      *datadogV2.EventPipelineFilter
	Tags        []string
	Processors  []datadogV2.EventPipelineProcessor
}

// expandEventPipelineAttributes converts the plan to request attributes. Null optional
// attributes are omitted, which resets them server-side; empty values set by the user
// (`description = ""`, `tags = []`, `processors = []`) are sent as such.
func expandEventPipelineAttributes(ctx context.Context, m *eventPipelineModel) (eventPipelineRequestAttributes, diag.Diagnostics) {
	var diags diag.Diagnostics
	out := eventPipelineRequestAttributes{
		Name:        m.Name.ValueString(),
		IsEnabled:   m.IsEnabled.ValueBoolPointer(),
		Description: m.Description.ValueStringPointer(),
	}
	if m.Filter != nil {
		out.Filter = &datadogV2.EventPipelineFilter{Query: m.Filter.Query.ValueStringPointer()}
	}
	if !m.Tags.IsNull() && !m.Tags.IsUnknown() {
		tags := []string{}
		diags.Append(m.Tags.ElementsAs(ctx, &tags, false)...)
		out.Tags = tags
	}
	if m.Processors != nil {
		processors, d := expandEventPipelineProcessors(ctx, m.Processors)
		diags.Append(d...)
		out.Processors = processors
	}
	return out, diags
}

func buildEventPipelineCreateRequest(ctx context.Context, m *eventPipelineModel) (datadogV2.EventPipelineCreateRequest, diag.Diagnostics) {
	a, diags := expandEventPipelineAttributes(ctx, m)
	attributes := datadogV2.NewEventPipelineCreateAttributes(a.Name)
	attributes.IsEnabled = a.IsEnabled
	attributes.Description = a.Description
	attributes.Filter = a.Filter
	attributes.Tags = a.Tags
	attributes.Processors = a.Processors
	data := datadogV2.NewEventPipelineCreateData(*attributes, datadogV2.EVENTPIPELINETYPE_EVENT_PIPELINE)
	return *datadogV2.NewEventPipelineCreateRequest(*data), diags
}

func buildEventPipelineUpdateRequest(ctx context.Context, m *eventPipelineModel) (datadogV2.EventPipelineUpdateRequest, diag.Diagnostics) {
	a, diags := expandEventPipelineAttributes(ctx, m)
	attributes := datadogV2.NewEventPipelineUpdateAttributes(a.Name)
	attributes.IsEnabled = a.IsEnabled
	attributes.Description = a.Description
	attributes.Filter = a.Filter
	attributes.Tags = a.Tags
	attributes.Processors = a.Processors
	data := datadogV2.NewEventPipelineUpdateData(*attributes, m.ID.ValueString(), datadogV2.EVENTPIPELINETYPE_EVENT_PIPELINE)
	return *datadogV2.NewEventPipelineUpdateRequest(*data), diags
}

// setEventPipelineState overwrites m with the pipeline returned by the API. m holds the
// prior plan or state on entry: it decides whether an empty API value is stored as null
// (the attribute was omitted) or as an empty value (the user set it to empty).
func setEventPipelineState(ctx context.Context, m *eventPipelineModel, resp datadogV2.EventPipelineResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	data := resp.Data
	attributes := data.Attributes

	if d := eventPipelineUnsupportedProcessorsDiag(data.Id, attributes.Processors); d != nil {
		diags.Append(d)
		return diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return diags
	}

	processors, d := flattenEventPipelineProcessors(ctx, attributes.Processors)
	diags.Append(d...)
	tags, d := eventPipelineOptionalStringSet(ctx, attributes.Tags, m.Tags)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	m.ID = types.StringValue(data.Id)
	m.Name = types.StringValue(attributes.Name)
	m.IsEnabled = types.BoolValue(attributes.IsEnabled)
	m.IsReadOnly = types.BoolValue(attributes.IsReadOnly)
	m.Description = eventPipelineOptionalString(attributes.Description, m.Description)
	m.Tags = tags
	m.Filter = eventPipelineOptionalFilter(attributes.Filter, m.Filter)
	m.Processors = eventPipelineOptionalProcessors(processors, m.Processors)
	return diags
}

// The helpers below map empty API values to null unless the prior value was set, so that
// omitted optional attributes don't produce a perpetual diff.

func eventPipelineOptionalString(v string, prior types.String) types.String {
	if v == "" && prior.IsNull() {
		return types.StringNull()
	}
	return types.StringValue(v)
}

func eventPipelineOptionalStringSet(ctx context.Context, v []string, prior types.Set) (types.Set, diag.Diagnostics) {
	if len(v) == 0 && prior.IsNull() {
		return types.SetNull(types.StringType), nil
	}
	elements := make([]attr.Value, 0, len(v))
	for _, s := range v {
		elements = append(elements, types.StringValue(s))
	}
	return types.SetValue(types.StringType, elements)
}

func eventPipelineOptionalFilter(v datadogV2.EventPipelineFilter, prior *eventPipelineFilterModel) *eventPipelineFilterModel {
	query := v.GetQuery()
	if query == "" && prior == nil {
		return nil
	}
	return &eventPipelineFilterModel{Query: types.StringValue(query)}
}

func eventPipelineOptionalProcessors(v []eventPipelineProcessorModel, prior []eventPipelineProcessorModel) []eventPipelineProcessorModel {
	if len(v) == 0 {
		if prior == nil {
			return nil
		}
		return []eventPipelineProcessorModel{}
	}
	return v
}

// eventPipelineUnsupportedProcessorsDiag returns an error naming the pipeline when it holds
// processors this resource can't represent, such as VRL processors added in the UI.
func eventPipelineUnsupportedProcessorsDiag(pipelineID string, processors []datadogV2.EventPipelineProcessor) diag.Diagnostic {
	var unsupported []string
	for i, p := range processors {
		if p.GetActualInstance() != nil {
			continue
		}
		processorType := "unknown"
		if raw, ok := p.UnparsedObject.(map[string]interface{}); ok {
			if t, ok := raw["type"].(string); ok && t != "" {
				processorType = t
			}
		}
		unsupported = append(unsupported, fmt.Sprintf("index %d (type %q)", i, processorType))
	}
	if len(unsupported) == 0 {
		return nil
	}
	return diag.NewErrorDiagnostic("Unsupported event pipeline processor",
		fmt.Sprintf("Event pipeline %q contains processors whose type isn't supported by the datadog_event_pipeline resource: %s. "+
			"VRL processors and nested pipelines can't be managed with Terraform. "+
			"Remove these processors from the pipeline in Datadog, or stop managing this pipeline with Terraform.",
			pipelineID, strings.Join(unsupported, ", ")))
}
