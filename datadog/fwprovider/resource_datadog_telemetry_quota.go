package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure      = &telemetryQuotaResource{}
	_ resource.ResourceWithImportState    = &telemetryQuotaResource{}
	_ resource.ResourceWithValidateConfig = &telemetryQuotaResource{}
)

type telemetryQuotaResource struct {
	api       *datadogV2.GovernanceConsoleApi
	createAPI *datadogV2.GovernanceConsoleApi
	auth      context.Context
}

func NewTelemetryQuotaResource() resource.Resource { return &telemetryQuotaResource{} }

func (r *telemetryQuotaResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "telemetry_quota"
}

func (r *telemetryQuotaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = telemetryQuotaSchema()
}

func (r *telemetryQuotaResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	p, ok := req.ProviderData.(*FrameworkProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider configuration", "Expected FrameworkProvider.")
		return
	}
	r.api = p.DatadogApiInstances.GetGovernanceConsoleApiV2()
	// A create can commit before returning a 5xx. Retrying it would then fail with a 409
	// for the quota just created, so create without retries and ask for an import instead.
	// Copy the configuration by value so the shared client keeps its retry settings.
	cfg := *p.DatadogApiInstances.HttpClient.GetConfig()
	cfg.RetryConfiguration.EnableRetry = false
	r.createAPI = datadogV2.NewGovernanceConsoleApi(datadog.NewAPIClient(&cfg))
	r.auth = p.Auth
}

func (r *telemetryQuotaResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config telemetryQuotaModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateTelemetryQuotaConfig(ctx, config)...)
}

func (r *telemetryQuotaResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, err := uuid.Parse(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid telemetry quota import ID", fmt.Sprintf("Expected the quota UUID, got %q: %s", req.ID, err))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *telemetryQuotaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var state telemetryQuotaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, diags := buildTelemetryQuotaCreate(ctx, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, httpResp, err := r.createAPI.CreateTelemetryQuota(r.auth, body)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusConflict {
			resp.Diagnostics.AddError("Telemetry quota already exists", "A quota with the same origin, granularity, and scope already exists. Import it with `terraform import` before managing it. Terraform hasn't changed the existing quota.")
		} else {
			resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating telemetry quota. If the request may have succeeded, list the quotas and import the created quota before retrying"))
		}
		return
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		resp.Diagnostics.AddError("datadog_telemetry_quota: response contains unparsedObject", err.Error())
		return
	}
	resp.Diagnostics.Append(flattenTelemetryQuota(ctx, &state, result.Data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Save the quota before reading its status, so a failed read doesn't orphan it.
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.refreshStatus(ctx, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *telemetryQuotaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state telemetryQuotaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid telemetry quota ID", fmt.Sprintf("%q is not a valid UUID: %s", state.ID.ValueString(), err))
		return
	}

	result, httpResp, err := r.api.GetTelemetryQuota(r.auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading telemetry quota"))
		return
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		resp.Diagnostics.AddError("datadog_telemetry_quota: response contains unparsedObject", err.Error())
		return
	}
	resp.Diagnostics.Append(flattenTelemetryQuota(ctx, &state, result.Data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *telemetryQuotaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state telemetryQuotaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, changed, diags := buildTelemetryQuotaUpdate(ctx, plan, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if changed {
		result, _, err := r.api.UpdateTelemetryQuota(r.auth, body.Data.Id, body)
		if err != nil {
			resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating telemetry quota"))
			return
		}
		if err := utils.CheckForUnparsed(result); err != nil {
			resp.Diagnostics.AddError("datadog_telemetry_quota: response contains unparsedObject", err.Error())
			return
		}
		resp.Diagnostics.Append(flattenTelemetryQuota(ctx, &plan, result.Data)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		plan.UpdatedAt = state.UpdatedAt
	}
	// The update response doesn't include status, and status can change with the update.
	plan.Status = state.Status
	resp.Diagnostics.Append(r.refreshStatus(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *telemetryQuotaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state telemetryQuotaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid telemetry quota ID", fmt.Sprintf("%q is not a valid UUID: %s", state.ID.ValueString(), err))
		return
	}
	httpResp, err := r.api.DeleteTelemetryQuota(r.auth, id)
	if err != nil && (httpResp == nil || httpResp.StatusCode != http.StatusNotFound) {
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting telemetry quota"))
	}
}

// refreshStatus reads the quota's status, which only GET returns. A failure is reported as a
// warning: the quota itself was applied, and the next refresh reads the status again.
func (r *telemetryQuotaResource) refreshStatus(ctx context.Context, state *telemetryQuotaModel) diag.Diagnostics {
	var diags diag.Diagnostics
	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		diags.AddError("Invalid telemetry quota ID", fmt.Sprintf("%q is not a valid UUID: %s", state.ID.ValueString(), err))
		return diags
	}
	result, _, err := r.api.GetTelemetryQuota(r.auth, id)
	if err == nil {
		err = utils.CheckForUnparsed(result)
	}
	if err != nil {
		diags.AddWarning("Unable to read telemetry quota status", fmt.Sprintf("The quota was saved, but its status couldn't be read: %s. Run `terraform refresh` to read it.", err))
		return diags
	}
	if result.Data.Attributes.Status != nil {
		state.Status = types.StringValue(string(*result.Data.Attributes.Status))
	}
	return diags
}
