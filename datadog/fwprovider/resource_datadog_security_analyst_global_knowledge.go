package fwprovider

import (
	"context"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &securityAnalystGlobalKnowledgeResource{}
	_ resource.ResourceWithImportState = &securityAnalystGlobalKnowledgeResource{}
)

type securityAnalystGlobalKnowledgeResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type securityAnalystGlobalKnowledgeModel struct {
	ID         types.String `tfsdk:"id"`
	Content    types.String `tfsdk:"content"`
	Version    types.Int64  `tfsdk:"version"`
	AuthorUuid types.String `tfsdk:"author_uuid"`
}

func NewSecurityAnalystGlobalKnowledgeResource() resource.Resource {
	return &securityAnalystGlobalKnowledgeResource{}
}

func (r *securityAnalystGlobalKnowledgeResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *securityAnalystGlobalKnowledgeResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_global_knowledge"
}

func (r *securityAnalystGlobalKnowledgeResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Bits Security Analyst global knowledge resource. " +
			"Global knowledge is one free-text document per organization that Bits Security Analyst reads in every investigation, so declare this resource at most once per organization. " +
			"The document always exists: creating the resource overwrites its content, including text written in the Datadog app, and the plan does not show the text it replaces. " +
			"To see the current text in a plan first, import the resource before the first apply. " +
			"Destroying the resource clears the document (sets the content to an empty string). " +
			"This API is in preview.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the organization that owns the document.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"content": schema.StringAttribute{
				Description: "The content of the global knowledge document, in Markdown or plain text (at most 10,000 characters).",
				Required:    true,
			},
			"version": schema.Int64Attribute{
				Description: "The version of the document. Each change to the content increments it.",
				Computed:    true,
			},
			"author_uuid": schema.StringAttribute{
				Description: "The UUID of the user who saved the current version.",
				Computed:    true,
			},
		},
	}
}

func (r *securityAnalystGlobalKnowledgeResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *securityAnalystGlobalKnowledgeResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state securityAnalystGlobalKnowledgeModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.GetSecurityAgentGlobalKnowledge(r.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security analyst global knowledge"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	updateSecurityAnalystGlobalKnowledgeState(&state, &resp)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystGlobalKnowledgeResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state securityAnalystGlobalKnowledgeModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(&state, state.Content.ValueString())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystGlobalKnowledgeResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state securityAnalystGlobalKnowledgeModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(&state, state.Content.ValueString())...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *securityAnalystGlobalKnowledgeResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state securityAnalystGlobalKnowledgeModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.write(&state, "")...)
}

func (r *securityAnalystGlobalKnowledgeResource) write(state *securityAnalystGlobalKnowledgeModel, content string) diag.Diagnostics {
	var diags diag.Diagnostics

	attributes := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateAttributes(content)
	data := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateData(*attributes, datadogV2.SECURITYAGENTGLOBALKNOWLEDGETYPE_GLOBAL_KNOWLEDGE)
	body := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateRequest(*data)

	resp, _, err := r.Api.UpdateSecurityAgentGlobalKnowledge(r.Auth, *body)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error writing security analyst global knowledge"))
		return diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return diags
	}

	updateSecurityAnalystGlobalKnowledgeState(state, &resp)
	return diags
}

func updateSecurityAnalystGlobalKnowledgeState(state *securityAnalystGlobalKnowledgeModel, resp *datadogV2.SecurityAgentGlobalKnowledgeResponse) {
	data := resp.GetData()
	attributes := data.GetAttributes()
	state.ID = types.StringValue(data.GetId())
	state.Content = types.StringValue(attributes.GetContent())
	state.Version = types.Int64Value(attributes.GetVersion())
	state.AuthorUuid = types.StringPointerValue(attributes.AuthorUuid.Get())
}
