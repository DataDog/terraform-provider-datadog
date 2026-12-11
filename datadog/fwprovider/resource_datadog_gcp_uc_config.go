package fwprovider

import (
	"context"
	"strconv"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &gcpUcConfigResource{}
	_ resource.ResourceWithImportState = &gcpUcConfigResource{}
)

type gcpUcConfigResource struct {
	Api  *datadogV2.CloudCostManagementApi
	Auth context.Context
}

type gcpUcConfigModel struct {
	ID                types.String `tfsdk:"id"`
	BillingAccountId  types.String `tfsdk:"billing_account_id"`
	BucketName        types.String `tfsdk:"bucket_name"`
	ExportDatasetName types.String `tfsdk:"export_dataset_name"`
	ExportPrefix      types.String `tfsdk:"export_prefix"`
	ExportProjectName types.String `tfsdk:"export_project_name"`
	ServiceAccount    types.String `tfsdk:"service_account"`
	// Computed fields
	CreatedAt       types.String `tfsdk:"created_at"`
	Dataset         types.String `tfsdk:"dataset"`
	Months          types.Int64  `tfsdk:"months"`
	Status          types.String `tfsdk:"status"`
	StatusUpdatedAt types.String `tfsdk:"status_updated_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
	ErrorMessages   types.List   `tfsdk:"error_messages"`
	// CUD metadata export
	CudMetadataConfig          types.Object `tfsdk:"cud_metadata_config"`
	CudMetadataState           types.String `tfsdk:"cud_metadata_state"`
	CudMetadataErrorCodes      types.List   `tfsdk:"cud_metadata_error_codes"`
	CudMetadataStatusUpdatedAt types.String `tfsdk:"cud_metadata_status_updated_at"`
}

type gcpCudMetadataConfigModel struct {
	ProjectId types.String `tfsdk:"project_id"`
	DatasetId types.String `tfsdk:"dataset_id"`
	TableId   types.String `tfsdk:"table_id"`
}

var gcpCudMetadataConfigAttrTypes = map[string]attr.Type{
	"project_id": types.StringType,
	"dataset_id": types.StringType,
	"table_id":   types.StringType,
}

// gcpCudMetadataAdoptPrivateKey is set by ImportState so the next Read adopts the account's CUD
// metadata config into state. Read clears it, so adoption happens once.
const gcpCudMetadataAdoptPrivateKey = "cud_metadata_adopt"

const gcpCudMetadataGovNote = "Not available on the Government sites (US1-FED and US2-FED)."

func NewGcpUcConfigResource() resource.Resource {
	return &gcpUcConfigResource{}
}

func (r *gcpUcConfigResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetCloudCostManagementApiV2()
	r.Auth = providerData.Auth
}

func (r *gcpUcConfigResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "gcp_uc_config"
}

func (r *gcpUcConfigResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog GcpUcConfig resource. This can be used to create and manage Datadog gcp_uc_config.",
		Attributes: map[string]schema.Attribute{
			"billing_account_id": schema.StringAttribute{
				Required:      true,
				Description:   "The Google Cloud account ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"bucket_name": schema.StringAttribute{
				Required:      true,
				Description:   "The Google Cloud bucket name used to store the Usage Cost export.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"export_dataset_name": schema.StringAttribute{
				Required:      true,
				Description:   "The export dataset name used for the Google Cloud Usage Cost report.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"export_prefix": schema.StringAttribute{
				Optional:      true,
				Description:   "The export prefix used for the Google Cloud Usage Cost report.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"export_project_name": schema.StringAttribute{
				Required:      true,
				Description:   "The name of the Google Cloud Usage Cost report.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"service_account": schema.StringAttribute{
				Required:      true,
				Description:   "The unique Google Cloud service account email.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"id": utils.ResourceIDAttribute(),
			"created_at": schema.StringAttribute{
				Computed:    true,
				Description: "The timestamp when the GCP UC configuration was created.",
			},
			"dataset": schema.StringAttribute{
				Computed:    true,
				Description: "The dataset name used for the GCP Usage Cost export.",
			},
			"months": schema.Int64Attribute{
				Computed:    true,
				Description: "The number of months of usage data to include in the export.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The current status of the GCP UC configuration.",
			},
			"status_updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "The timestamp when the configuration status was last updated.",
			},
			"updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "The timestamp when the GCP UC configuration was last modified.",
			},
			"error_messages": schema.ListAttribute{
				Computed:    true,
				Description: "List of error messages if the GCP UC configuration encountered any issues during setup or data processing.",
				ElementType: types.StringType,
			},
			"cud_metadata_config": schema.SingleNestedAttribute{
				Optional: true,
				Description: "The BigQuery table Datadog reads the Google Cloud committed use discount (CUD) metadata export from. " +
					"Adding, changing, or removing it updates the account in place. Removing it turns the CUD metadata export off. " +
					"A CUD metadata config set outside Terraform (for example in the Datadog UI) is ignored until it is declared here or the resource is imported. " +
					"When the account is replaced, a CUD metadata config set outside Terraform is dropped unless it is declared here. " +
					gcpCudMetadataGovNote,
				Attributes: map[string]schema.Attribute{
					"project_id": schema.StringAttribute{
						Required:    true,
						Description: "The Google Cloud project ID of the CUD metadata export.",
					},
					"dataset_id": schema.StringAttribute{
						Required:    true,
						Description: "The BigQuery dataset ID of the CUD metadata export.",
					},
					"table_id": schema.StringAttribute{
						Required:    true,
						Description: "The BigQuery table ID of the CUD metadata export. Google Cloud names it `cud_subscriptions_export`.",
						Validators:  []validator.String{stringvalidator.OneOf("cud_subscriptions_export")},
					},
				},
			},
			"cud_metadata_state": schema.StringAttribute{
				Computed:    true,
				Description: "The state of the CUD metadata export, for example `pending`, `ok`, or `error`. " + gcpCudMetadataGovNote,
			},
			"cud_metadata_error_codes": schema.ListAttribute{
				Computed:    true,
				Description: "The error codes reported for the CUD metadata export. " + gcpCudMetadataGovNote,
				ElementType: types.Int64Type,
			},
			"cud_metadata_status_updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "The timestamp when the CUD metadata export state was last updated. " + gcpCudMetadataGovNote,
			},
		},
	}
}

func (r *gcpUcConfigResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
	// Import adopts the account's CUD metadata config, so generated HCL includes it.
	response.Diagnostics.Append(response.Private.SetKey(ctx, gcpCudMetadataAdoptPrivateKey, []byte("true"))...)
}

func (r *gcpUcConfigResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state gcpUcConfigModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	id, _ := strconv.ParseInt(state.ID.ValueString(), 10, 64)

	resp, httpResp, err := r.Api.GetCostGCPUsageCostConfig(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving GcpUcConfig"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	adopt, diags := request.Private.GetKey(ctx, gcpCudMetadataAdoptPrivateKey)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	responseData := resp.GetData()
	r.updateStateFromGcpUcConfigResponseData(ctx, &state, &responseData)
	attributes := responseData.GetAttributes()
	state.CudMetadataConfig = gcpCudMetadataConfigForRead(state.CudMetadataConfig, len(adopt) > 0, attributes.CudMetadataConfig, attributes.CudMetadataState)

	if len(adopt) > 0 {
		// A nil value removes the key.
		response.Diagnostics.Append(response.Private.SetKey(ctx, gcpCudMetadataAdoptPrivateKey, nil)...)
	}

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *gcpUcConfigResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state gcpUcConfigModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	body, diags := r.buildGcpUcConfigRequestBody(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.CreateCostGCPUsageCostConfig(r.Auth, *body)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving GcpUcConfig"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}
	responseData := resp.GetData()
	plannedCudMetadataConfig := state.CudMetadataConfig
	r.updateStateFromResponseData(ctx, &state, &responseData)
	// Keep the planned value so the result matches the plan; Read refreshes it from the server.
	state.CudMetadataConfig = plannedCudMetadataConfig

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

// Update changes only cud_metadata_config in place: every other user-set attribute requires replacement.
func (r *gcpUcConfigResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, prior gcpUcConfigModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	response.Diagnostics.Append(request.State.Get(ctx, &prior)...)
	if response.Diagnostics.HasError() {
		return
	}

	// Start from the prior state so computed fields stay known if the response omits them.
	state := prior
	state.CudMetadataConfig = plan.CudMetadataConfig

	cudPatch, diags := buildGcpCudMetadataPatch(ctx, plan.CudMetadataConfig, prior.CudMetadataConfig)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	if cudPatch != nil {
		id, _ := strconv.ParseInt(prior.ID.ValueString(), 10, 64)
		resp, _, err := r.Api.UpdateCostGCPUsageCostConfig(r.Auth, id, *buildGcpUcConfigPatchRequest(cudPatch))
		if err != nil {
			response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating GcpUcConfig"))
			return
		}
		if err := utils.CheckForUnparsed(resp); err != nil {
			response.Diagnostics.AddError("response contains unparsedObject", err.Error())
			return
		}
		responseData := resp.GetData()
		if attributes, ok := responseData.GetAttributesOk(); ok {
			setGcpUcConfigComputedFields(ctx, &state, attributes)
		}
	}

	// Save data into Terraform state
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *gcpUcConfigResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state gcpUcConfigModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id, _ := strconv.ParseInt(state.ID.ValueString(), 10, 64)

	httpResp, err := r.Api.DeleteCostGCPUsageCostConfig(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting gcp_uc_config"))
		return
	}
}

func billingAccountIDForState(prior types.String, remote string) types.String {
	// The API returns hyphenated billing account IDs with underscores.
	if !prior.IsNull() && !prior.IsUnknown() && strings.ReplaceAll(prior.ValueString(), "-", "_") == remote {
		return prior
	}
	return types.StringValue(remote)
}

func (r *gcpUcConfigResource) updateStateFromResponseData(ctx context.Context, state *gcpUcConfigModel, responseData *datadogV2.GCPUsageCostConfig) {
	state.ID = types.StringValue(responseData.GetId())

	if attributes, ok := responseData.GetAttributesOk(); ok {
		state.BillingAccountId = billingAccountIDForState(state.BillingAccountId, attributes.GetAccountId())
		state.BucketName = types.StringValue(attributes.GetBucketName())
		state.ExportDatasetName = types.StringValue(attributes.GetDataset())
		state.ExportPrefix = types.StringValue(attributes.GetExportPrefix())
		state.ExportProjectName = types.StringValue(attributes.GetExportProjectName())
		state.ServiceAccount = types.StringValue(attributes.GetServiceAccount())

		setGcpUcConfigComputedFields(ctx, state, attributes)
	}
}

// setGcpUcConfigComputedFields writes the computed fields of a POST or PATCH response into state.
func setGcpUcConfigComputedFields(ctx context.Context, state *gcpUcConfigModel, attributes *datadogV2.GCPUsageCostConfigAttributes) {
	state.CreatedAt = types.StringValue(attributes.GetCreatedAt())
	state.Dataset = types.StringValue(attributes.GetDataset())
	state.Months = types.Int64Value(int64(attributes.GetMonths()))
	state.Status = types.StringValue(attributes.GetStatus())
	state.StatusUpdatedAt = types.StringValue(attributes.GetStatusUpdatedAt())
	state.UpdatedAt = types.StringValue(attributes.GetUpdatedAt())
	if errorMessages, ok := attributes.GetErrorMessagesOk(); ok && errorMessages != nil {
		state.ErrorMessages, _ = types.ListValueFrom(ctx, types.StringType, *errorMessages)
	} else {
		state.ErrorMessages = types.ListValueMust(types.StringType, []attr.Value{})
	}
	state.CudMetadataState = types.StringPointerValue(attributes.CudMetadataState)
	state.CudMetadataErrorCodes = gcpCudMetadataErrorCodesList(attributes.CudMetadataErrorCodes)
	state.CudMetadataStatusUpdatedAt = types.StringPointerValue(attributes.CudMetadataStatusUpdatedAt)
}

func (r *gcpUcConfigResource) updateStateFromGcpUcConfigResponseData(ctx context.Context, state *gcpUcConfigModel, responseData *datadogV2.GcpUcConfigResponseData) {
	state.ID = types.StringValue(responseData.GetId())

	if attributes, ok := responseData.GetAttributesOk(); ok {
		state.BillingAccountId = billingAccountIDForState(state.BillingAccountId, attributes.GetAccountId())
		state.BucketName = types.StringValue(attributes.GetBucketName())
		state.ExportDatasetName = types.StringValue(attributes.GetDataset())
		state.ExportPrefix = types.StringValue(attributes.GetExportPrefix())
		state.ExportProjectName = types.StringValue(attributes.GetExportProjectName())
		state.ServiceAccount = types.StringValue(attributes.GetServiceAccount())

		// Set computed fields
		state.CreatedAt = types.StringValue(attributes.GetCreatedAt())
		state.Dataset = types.StringValue(attributes.GetDataset())
		state.Months = types.Int64Value(int64(attributes.GetMonths()))
		state.Status = types.StringValue(attributes.GetStatus())
		state.StatusUpdatedAt = types.StringValue(attributes.GetStatusUpdatedAt())
		state.UpdatedAt = types.StringValue(attributes.GetUpdatedAt())
		if errorMessages, ok := attributes.GetErrorMessagesOk(); ok && errorMessages != nil {
			state.ErrorMessages, _ = types.ListValueFrom(ctx, types.StringType, *errorMessages)
		} else {
			state.ErrorMessages = types.ListValueMust(types.StringType, []attr.Value{})
		}
		state.CudMetadataState = types.StringPointerValue(attributes.CudMetadataState)
		state.CudMetadataErrorCodes = gcpCudMetadataErrorCodesList(attributes.CudMetadataErrorCodes)
		state.CudMetadataStatusUpdatedAt = types.StringPointerValue(attributes.CudMetadataStatusUpdatedAt)
	}
}

func (r *gcpUcConfigResource) buildGcpUcConfigRequestBody(ctx context.Context, state *gcpUcConfigModel) (*datadogV2.GCPUsageCostConfigPostRequest, diag.Diagnostics) {
	diags := diag.Diagnostics{}
	attributes := datadogV2.NewGCPUsageCostConfigPostRequestAttributesWithDefaults()

	if !state.BillingAccountId.IsNull() {
		attributes.SetBillingAccountId(state.BillingAccountId.ValueString())
	}
	if !state.BucketName.IsNull() {
		attributes.SetBucketName(state.BucketName.ValueString())
	}
	if !state.ExportDatasetName.IsNull() {
		attributes.SetExportDatasetName(state.ExportDatasetName.ValueString())
	}
	if !state.ExportPrefix.IsNull() {
		attributes.SetExportPrefix(state.ExportPrefix.ValueString())
	}
	if !state.ExportProjectName.IsNull() {
		attributes.SetExportProjectName(state.ExportProjectName.ValueString())
	}
	if !state.ServiceAccount.IsNull() {
		attributes.SetServiceAccount(state.ServiceAccount.ValueString())
	}
	cudMetadataConfig, cudDiags := gcpCudMetadataConfigFromObject(ctx, state.CudMetadataConfig)
	diags.Append(cudDiags...)
	if cudMetadataConfig != nil {
		attributes.SetCudMetadataConfig(*cudMetadataConfig)
	}

	req := datadogV2.NewGCPUsageCostConfigPostRequestWithDefaults()
	req.Data = *datadogV2.NewGCPUsageCostConfigPostDataWithDefaults()
	req.Data.SetAttributes(*attributes)

	// Set metadata to indicate this request is coming from Terraform
	// Use AdditionalProperties to add meta field to the JSON request
	if req.AdditionalProperties == nil {
		req.AdditionalProperties = make(map[string]interface{})
	}
	req.AdditionalProperties["meta"] = map[string]interface{}{
		"setup_method": "terraform",
	}

	return req, diags
}

// buildGcpUcConfigPatchRequest builds a PATCH that keeps the account enabled and applies only the CUD change.
func buildGcpUcConfigPatchRequest(cudPatch *datadogV2.GCPCudMetadataConfigPatch) *datadogV2.GCPUsageCostConfigPatchRequest {
	attributes := datadogV2.NewGCPUsageCostConfigPatchRequestAttributes(true)
	attributes.SetCudMetadataConfig(*cudPatch)
	data := datadogV2.NewGCPUsageCostConfigPatchDataWithDefaults()
	data.SetAttributes(*attributes)
	return datadogV2.NewGCPUsageCostConfigPatchRequest(*data)
}

// gcpCudMetadataConfigFromObject converts a planned cud_metadata_config into the client type.
// It returns nil when the value is null or unknown.
func gcpCudMetadataConfigFromObject(ctx context.Context, obj types.Object) (*datadogV2.GCPCudMetadataConfig, diag.Diagnostics) {
	if obj.IsNull() || obj.IsUnknown() {
		return nil, nil
	}
	var m gcpCudMetadataConfigModel
	diags := obj.As(ctx, &m, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}
	return datadogV2.NewGCPCudMetadataConfig(m.DatasetId.ValueString(), m.ProjectId.ValueString(), m.TableId.ValueString()), diags
}

// buildGcpCudMetadataPatch returns the cud_metadata_config to send in a PATCH: the planned config when
// declared, an empty object (turns the export off) when the attribute was removed, nil when nothing changes.
func buildGcpCudMetadataPatch(ctx context.Context, plan, prior types.Object) (*datadogV2.GCPCudMetadataConfigPatch, diag.Diagnostics) {
	cfg, diags := gcpCudMetadataConfigFromObject(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}
	if cfg != nil {
		patch := datadogV2.NewGCPCudMetadataConfigPatch()
		patch.SetProjectId(cfg.ProjectId)
		patch.SetDatasetId(cfg.DatasetId)
		patch.SetTableId(cfg.TableId)
		return patch, diags
	}
	if plan.IsNull() && !prior.IsNull() && !prior.IsUnknown() {
		return datadogV2.NewGCPCudMetadataConfigPatch(), diags
	}
	return nil, diags
}

// gcpCudMetadataConfigPresent reports whether the server holds an active CUD metadata config.
func gcpCudMetadataConfigPresent(cfg *datadogV2.GCPCudMetadataConfig, cudState *string) bool {
	if cfg == nil {
		return false
	}
	if cudState == nil {
		return true
	}
	return *cudState != "missing" && *cudState != "opted_out"
}

// gcpCudMetadataConfigObject converts the server's CUD metadata config into the attribute value,
// null when the server has none.
func gcpCudMetadataConfigObject(cfg *datadogV2.GCPCudMetadataConfig, cudState *string) types.Object {
	if !gcpCudMetadataConfigPresent(cfg, cudState) {
		return types.ObjectNull(gcpCudMetadataConfigAttrTypes)
	}
	return types.ObjectValueMust(gcpCudMetadataConfigAttrTypes, map[string]attr.Value{
		"project_id": types.StringValue(cfg.ProjectId),
		"dataset_id": types.StringValue(cfg.DatasetId),
		"table_id":   types.StringValue(cfg.TableId),
	})
}

// gcpCudMetadataConfigForRead applies the tracking rule: Read reflects the server's CUD metadata config
// only when state already tracks one or the resource was just imported; otherwise the value stays null,
// so a config set outside Terraform does not show up in the plan.
func gcpCudMetadataConfigForRead(prior types.Object, adopt bool, cfg *datadogV2.GCPCudMetadataConfig, cudState *string) types.Object {
	if adopt || (!prior.IsNull() && !prior.IsUnknown()) {
		return gcpCudMetadataConfigObject(cfg, cudState)
	}
	return types.ObjectNull(gcpCudMetadataConfigAttrTypes)
}

// gcpCudMetadataErrorCodesList converts the CUD metadata error codes, null when the server returns none.
func gcpCudMetadataErrorCodesList(codes []int32) types.List {
	if codes == nil {
		return types.ListNull(types.Int64Type)
	}
	elems := make([]attr.Value, 0, len(codes))
	for _, code := range codes {
		elems = append(elems, types.Int64Value(int64(code)))
	}
	return types.ListValueMust(types.Int64Type, elems)
}
