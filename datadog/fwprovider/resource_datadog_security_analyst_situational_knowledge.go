package fwprovider

import (
	"context"
	"regexp"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure   = &datadogSecurityAnalystSituationalKnowledgeResource{}
	_ resource.ResourceWithImportState = &datadogSecurityAnalystSituationalKnowledgeResource{}
)

type resourceDatadogSecurityAnalystSituationalKnowledge_Model struct {
	ID                   types.String `tfsdk:"id"`
	ApplicableDatasource types.String `tfsdk:"applicable_datasource"`
	AuthorUuid           types.String `tfsdk:"author_uuid"`
	Content              types.String `tfsdk:"content"`
	ExpirationTime       types.String `tfsdk:"expiration_time"`
	Status               types.String `tfsdk:"status"`
	Tags                 types.List   `tfsdk:"tags"`
	Title                types.String `tfsdk:"title"`
	Version              types.Int64  `tfsdk:"version"`
}

type datadogSecurityAnalystSituationalKnowledgeResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

func NewDatadogSecurityAnalystSituationalKnowledgeResource() resource.Resource {
	return &datadogSecurityAnalystSituationalKnowledgeResource{}
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_situational_knowledge"
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Bits Security Analyst situational knowledge entry: a short note Bits Security Analyst reads when it applies to an investigation. This API is in preview. To clear an optional attribute, remove it from the configuration.",

		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"applicable_datasource": schema.StringAttribute{
				Description: "The data source the entry is about. `null` when none is set.",
				Optional:    true,
			},
			"author_uuid": schema.StringAttribute{
				Description: "The UUID of the user who saved this version.",
				Computed:    true,
			},
			"content": schema.StringAttribute{
				Description: "The note Bits Security Analyst reads.",
				Required:    true,
			},
			"expiration_time": schema.StringAttribute{
				Description: "When the entry expires. `null` when it never expires.",
				Optional:    true,
				Validators: []validator.String{
					validators.CanonicalRFC3339Validator(),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[^.]*(\.\d{1,3})?Z$`), "must have at most millisecond precision"),
				},
			},
			"status": schema.StringAttribute{
				Description: "The status of an entry. Bits Security Analyst reads `enabled` entries only. These operations only ever\nreturn `enabled` or `disabled`: entries awaiting review in Datadog never appear in them. An entry past its\n`expiration_time` keeps its status, and Bits Security Analyst no longer reads it.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("disabled", "enabled"),
				},
			},
			"tags": schema.ListAttribute{
				Description: "The tags of the entry. Empty when the entry has none.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})),
			},
			"title": schema.StringAttribute{
				Description: "The title of the entry. `null` when the entry has none.",
				Optional:    true,
			},
			"version": schema.Int64Attribute{
				Description: "The version of the entry, incremented by each change.",
				Computed:    true,
			},
		},
	}
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state resourceDatadogSecurityAnalystSituationalKnowledge_Model
	var plan types.Object
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(plan.As(ctx, &state, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)
	if response.Diagnostics.HasError() {
		return
	}

	bodyAttributes := datadogV2.NewSecurityAgentSituationalKnowledgeCreateAttributesWithDefaults()

	if !state.ApplicableDatasource.IsNull() && !state.ApplicableDatasource.IsUnknown() {
		bodyAttributes.SetApplicableDatasource(state.ApplicableDatasource.ValueString())
	}

	bodyAttributes.SetContent(state.Content.ValueString())

	if !state.ExpirationTime.IsNull() && !state.ExpirationTime.IsUnknown() {
		expirationTimeParsed, err := time.Parse(time.RFC3339, state.ExpirationTime.ValueString())
		if err != nil {
			response.Diagnostics.AddError("Invalid expiration_time", err.Error())
			return
		}
		bodyAttributes.SetExpirationTime(expirationTimeParsed)
	}

	bodyAttributes.SetStatus(datadogV2.SecurityAgentSituationalKnowledgeStatus(state.Status.ValueString()))

	if !state.Tags.IsNull() && !state.Tags.IsUnknown() {
		var tagsElements []string
		response.Diagnostics.Append(state.Tags.ElementsAs(ctx, &tagsElements, false)...)
		if response.Diagnostics.HasError() {
			return
		}
		bodyAttributes.SetTags(tagsElements)
	}

	if !state.Title.IsNull() && !state.Title.IsUnknown() {
		bodyAttributes.SetTitle(state.Title.ValueString())
	}
	bodyData := datadogV2.NewSecurityAgentSituationalKnowledgeCreateDataWithDefaults()
	bodyData.SetType(datadogV2.SecurityAgentSituationalKnowledgeType("situational_knowledge"))
	bodyData.SetAttributes(*bodyAttributes)
	body := datadogV2.NewSecurityAgentSituationalKnowledgeCreateRequestWithDefaults()
	body.SetData(*bodyData)
	resp, _, err := r.Api.CreateSecurityAgentSituationalKnowledge(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating security_analyst_situational_knowledge"))
		return
	}
	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}

	if state.AuthorUuid.IsUnknown() {
		state.AuthorUuid = types.StringNull()
	}
	if state.Tags.IsUnknown() {
		state.Tags = types.ListNull(types.StringType)
	}
	if state.Version.IsUnknown() {
		state.Version = types.Int64Null()
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state resourceDatadogSecurityAnalystSituationalKnowledge_Model
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, httpResp, err := r.Api.GetSecurityAgentSituationalKnowledge(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security_analyst_situational_knowledge"))
		return
	}
	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}

	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state resourceDatadogSecurityAnalystSituationalKnowledge_Model
	var plan types.Object
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(plan.As(ctx, &state, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)
	if response.Diagnostics.HasError() {
		return
	}

	bodyAttributes := datadogV2.NewSecurityAgentSituationalKnowledgeUpdateAttributesWithDefaults()

	if !state.ApplicableDatasource.IsNull() && !state.ApplicableDatasource.IsUnknown() {
		bodyAttributes.SetApplicableDatasource(state.ApplicableDatasource.ValueString())
	}

	bodyAttributes.SetContent(state.Content.ValueString())

	if !state.ExpirationTime.IsNull() && !state.ExpirationTime.IsUnknown() {
		expirationTimeParsed, err := time.Parse(time.RFC3339, state.ExpirationTime.ValueString())
		if err != nil {
			response.Diagnostics.AddError("Invalid expiration_time", err.Error())
			return
		}
		bodyAttributes.SetExpirationTime(expirationTimeParsed)
	}

	bodyAttributes.SetStatus(datadogV2.SecurityAgentSituationalKnowledgeStatus(state.Status.ValueString()))

	if !state.Tags.IsNull() && !state.Tags.IsUnknown() {
		var tagsElements []string
		response.Diagnostics.Append(state.Tags.ElementsAs(ctx, &tagsElements, false)...)
		if response.Diagnostics.HasError() {
			return
		}
		bodyAttributes.SetTags(tagsElements)
	}

	if !state.Title.IsNull() && !state.Title.IsUnknown() {
		bodyAttributes.SetTitle(state.Title.ValueString())
	}
	bodyData := datadogV2.NewSecurityAgentSituationalKnowledgeUpdateDataWithDefaults()
	bodyData.SetType(datadogV2.SecurityAgentSituationalKnowledgeType("situational_knowledge"))
	bodyData.SetId(state.ID.ValueString())
	bodyData.SetAttributes(*bodyAttributes)
	body := datadogV2.NewSecurityAgentSituationalKnowledgeUpdateRequestWithDefaults()
	body.SetData(*bodyData)
	resp, _, err := r.Api.UpdateSecurityAgentSituationalKnowledge(r.Auth, state.ID.ValueString(), *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating security_analyst_situational_knowledge"))
		return
	}
	response.Diagnostics.Append(r.updateState(ctx, &state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}

	if state.AuthorUuid.IsUnknown() {
		state.AuthorUuid = types.StringNull()
	}
	if state.Tags.IsUnknown() {
		state.Tags = types.ListNull(types.StringType)
	}
	if state.Version.IsUnknown() {
		state.Version = types.Int64Null()
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystSituationalKnowledgeResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state resourceDatadogSecurityAnalystSituationalKnowledge_Model
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.Api.DeleteSecurityAgentSituationalKnowledge(r.Auth, state.ID.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting security_analyst_situational_knowledge"))
	}
}

// updateState maps *datadogV2.SecurityAgentSituationalKnowledgeResponse into state, returning diagnostics
// rather than writing them so it stays free of the resource request/response
// types and can fail at a specific schema path. Shared by Create, Read and Update.
func (r *datadogSecurityAnalystSituationalKnowledgeResource) updateState(ctx context.Context, state *resourceDatadogSecurityAnalystSituationalKnowledge_Model, resp *datadogV2.SecurityAgentSituationalKnowledgeResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	attributes := resp.Data.GetAttributes()
	if id, ok := resp.Data.GetIdOk(); ok && id != nil {
		state.ID = types.StringValue(*id)
	}
	if applicableDatasource, ok := attributes.GetApplicableDatasourceOk(); ok && applicableDatasource != nil {
		state.ApplicableDatasource = types.StringValue(*applicableDatasource)
	} else if ok {
		state.ApplicableDatasource = types.StringNull()
	}
	if authorUuid, ok := attributes.GetAuthorUuidOk(); ok && authorUuid != nil {
		state.AuthorUuid = types.StringValue(*authorUuid)
	}
	if content, ok := attributes.GetContentOk(); ok && content != nil {
		state.Content = types.StringValue(*content)
	}
	if expirationTime, ok := attributes.GetExpirationTimeOk(); ok && expirationTime != nil {
		state.ExpirationTime = types.StringValue(expirationTime.UTC().Format(time.RFC3339Nano))
	} else if ok {
		state.ExpirationTime = types.StringNull()
	}
	if status, ok := attributes.GetStatusOk(); ok && status != nil {
		state.Status = types.StringValue(string(*status))
	}
	if title, ok := attributes.GetTitleOk(); ok && title != nil {
		state.Title = types.StringValue(*title)
	} else if ok {
		state.Title = types.StringNull()
	}
	if version, ok := attributes.GetVersionOk(); ok && version != nil {
		state.Version = types.Int64Value(int64(*version))
	}
	if tags, ok := attributes.GetTagsOk(); ok && tags != nil {
		var collectionDiags diag.Diagnostics
		state.Tags, collectionDiags = types.ListValueFrom(ctx, types.StringType, *tags)
		diags.Append(collectionDiags...)
	} else {
		state.Tags = types.ListNull(types.StringType)
	}
	return diags
}
