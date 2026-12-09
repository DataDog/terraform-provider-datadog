package fwprovider

import (
	"context"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/customtypes"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &datadogSecurityAnalystGlobalKnowledgeResource{}
	_ resource.ResourceWithImportState = &datadogSecurityAnalystGlobalKnowledgeResource{}
)

// securityAnalystGlobalKnowledgeID is the fixed singleton identifier for the organization's global knowledge document.
const securityAnalystGlobalKnowledgeID = "global"

type datadogSecurityAnalystGlobalKnowledgeResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type datadogSecurityAnalystGlobalKnowledgeResourceModel struct {
	ID        types.String                     `tfsdk:"id"`
	Content   customtypes.TrimSpaceStringValue `tfsdk:"content"`
	Version   types.Int64                      `tfsdk:"version"`
	UpdatedAt types.String                     `tfsdk:"updated_at"`
	UpdatedBy types.String                     `tfsdk:"updated_by"`
}

func NewDatadogSecurityAnalystGlobalKnowledgeResource() resource.Resource {
	return &datadogSecurityAnalystGlobalKnowledgeResource{}
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_global_knowledge"
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages the organization's Bits Security Analyst global knowledge document. " +
			"This API is in preview. An organization has a single global knowledge document, so declare this resource at most once per organization. " +
			"Deleting the resource removes it from Terraform state and leaves the document unchanged.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Always `global`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"content": schema.StringAttribute{
				Description: "Markdown or plain-text global knowledge document (maximum 10,000 bytes). Leading and trailing whitespace is ignored during diff comparison.",
				Required:    true,
				CustomType:  customtypes.TrimSpaceStringType{},
			},
			"version": schema.Int64Attribute{
				Description: "Monotonically increasing version number, or `0` when the document has never been saved.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "RFC3339 timestamp of the latest version, or `null` when never saved.",
				Computed:    true,
			},
			"updated_by": schema.StringAttribute{
				Description: "UUID of the author of the latest version, or `null` when never saved.",
				Computed:    true,
			},
		},
	}
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	if request.ID != securityAnalystGlobalKnowledgeID {
		response.Diagnostics.AddError("invalid import ID", `the Bits Security Analyst global knowledge import ID must be "global"`)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state datadogSecurityAnalystGlobalKnowledgeResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.GetSecurityAgentGlobalKnowledge(r.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security_analyst_global_knowledge"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	updateSecurityAnalystGlobalKnowledgeState(&state, &resp)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state datadogSecurityAnalystGlobalKnowledgeResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.upsert(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state datadogSecurityAnalystGlobalKnowledgeResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(r.upsert(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

// Delete removes the resource from Terraform state without modifying the organization's global knowledge document.
func (r *datadogSecurityAnalystGlobalKnowledgeResource) Delete(_ context.Context, _ resource.DeleteRequest, response *resource.DeleteResponse) {
	response.Diagnostics.AddWarning(
		"Bits Security Analyst global knowledge left unchanged",
		"The resource was removed from Terraform state. The organization's global knowledge document keeps its current content.",
	)
}

func (r *datadogSecurityAnalystGlobalKnowledgeResource) upsert(_ context.Context, state *datadogSecurityAnalystGlobalKnowledgeResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	attrs := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateAttributes(state.Content.ValueString())
	data := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateData(*attrs, datadogV2.SECURITYAGENTGLOBALKNOWLEDGETYPE_GLOBAL_KNOWLEDGE)
	body := datadogV2.NewSecurityAgentGlobalKnowledgeUpdateRequest(*data)

	resp, _, err := r.Api.UpdateSecurityAgentGlobalKnowledge(r.Auth, *body)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error updating security_analyst_global_knowledge"))
		return diags
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return diags
	}

	updateSecurityAnalystGlobalKnowledgeState(state, &resp)
	return diags
}

func updateSecurityAnalystGlobalKnowledgeState(state *datadogSecurityAnalystGlobalKnowledgeResourceModel, resp *datadogV2.SecurityAgentGlobalKnowledgeResponse) {
	state.ID = types.StringValue(securityAnalystGlobalKnowledgeID)

	attrs := resp.Data.GetAttributes()
	state.Content = customtypes.TrimSpaceStringValue{
		StringValue: types.StringValue(attrs.GetContent()),
	}
	state.Version = types.Int64Value(attrs.GetVersion())

	if updatedAt, ok := attrs.GetUpdatedAtOk(); ok && updatedAt != nil {
		state.UpdatedAt = types.StringValue(updatedAt.UTC().Format(time.RFC3339))
	} else {
		state.UpdatedAt = types.StringNull()
	}

	if updatedBy, ok := attrs.GetUpdatedByOk(); ok && updatedBy != nil {
		state.UpdatedBy = types.StringValue(*updatedBy)
	} else {
		state.UpdatedBy = types.StringNull()
	}
}
