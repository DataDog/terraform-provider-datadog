package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure      = &featureFlagResource{}
	_ resource.ResourceWithImportState    = &featureFlagResource{}
	_ resource.ResourceWithValidateConfig = &featureFlagResource{}
	_ resource.ResourceWithModifyPlan     = &featureFlagResource{}
)

// An archive that returns 409 while the flag is still active is retried for this long.
const (
	defaultFeatureFlagArchiveConflictTimeout  = 30 * time.Second
	defaultFeatureFlagArchiveConflictInterval = 2 * time.Second
)

type featureFlagResource struct {
	Api                     featureFlagsAPI
	Auth                    context.Context
	archiveConflictTimeout  time.Duration
	archiveConflictInterval time.Duration
}

func NewFeatureFlagResource() resource.Resource { return &featureFlagResource{} }
func (r *featureFlagResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "feature_flag"
}
func (r *featureFlagResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	p, ok := req.ProviderData.(*FrameworkProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *FrameworkProvider, got %T.", req.ProviderData))
		return
	}
	r.Api = p.DatadogApiInstances.GetFeatureFlagsApiV2()
	r.Auth = p.Auth
}
func (r *featureFlagResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manages a Datadog feature flag definition and its variants. Environment targeting, including each environment's default variant, is managed separately; default_variant_key only sets the initial default at creation. Each update sends the complete definition in one request, which Datadog applies atomically. Destroy archives the flag and can cancel linked experiments. To protect a flag from an accidental archive, use `lifecycle { prevent_destroy = true }`. To stop managing a flag without archiving it, use a `removed` block with `lifecycle { destroy = false }`. Terraform writes require approval override when in-app approval is enabled. SDK availability and the approval requirement for UI changes are configurable. To adopt an existing flag or recover lost state without manually finding its UUID, look it up by key with the datadog_feature_flag data source and use its id in a Terraform import block targeting this resource. Import does not generate configuration: declare the intended resource configuration and review the plan before applying, because differences can update the flag. Back up state and use a shared remote backend with locking for CI.", Attributes: map[string]schema.Attribute{
		"id":          utils.ResourceIDAttribute(),
		"key":         schema.StringAttribute{Required: true, Description: "Stable flag key used by applications. Cannot be changed after creation. Declare a separate resource to create a new flag while keeping this flag.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"name":        schema.StringAttribute{Required: true, Description: "Display name of the flag.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"description": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(""), Description: "Description of the flag. Removing this attribute clears it."},
		"value_type":  schema.StringAttribute{Required: true, Description: "Variant value type. Cannot be changed after creation. Declare a separate resource to create a new flag while keeping this flag.", Validators: []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewValueTypeFromValue)}},
		"variants": schema.MapNestedAttribute{Required: true, Description: "Complete set of variants keyed by stable variant key (1–200 UTF-8 bytes). Boolean flags require one true and one false variant. Use the optional default_variant_key to choose the initial default variant of the environments that exist at creation. A name cannot move from one existing variant to another in the same apply (for example, swapping two names); rename through an unused name in separate applies.", Validators: []validator.Map{mapvalidator.SizeAtLeast(1)}, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Server UUID of the variant. Preserved during in-place edits.",
				// A new map key has no prior ID; leave it unknown until the API assigns one.
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"name":  schema.StringAttribute{Required: true, Description: "Unique, nonempty display name within the flag, at most 200 UTF-8 bytes."},
			"value": schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{}, Description: "JSON-encoded variant value, typically jsonencode(...). JSON flags require an object. STRING values may be empty. Boolean values cannot change in place."},
		}}},
		// Computed, so removing the attribute from config keeps the creation-time value: no diff,
		// no update, no API call. UseStateForUnknown keeps it known when other attributes change.
		"default_variant_key": schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "Key of the initial default variant for every Datadog environment that exists when Terraform creates the flag. Must match a key in variants. When omitted, creation uses the API's implicit default: the true variant for BOOLEAN flags (the Datadog UI instead starts new BOOLEAN flags on false), otherwise the alphabetically first variant key. Applies only at creation: environments created later don't use it, and each environment's default is then managed in Datadog. Changing it, or adding it to a flag that already exists, fails at plan time; the flag is never replaced. Removing it from the configuration changes nothing; state keeps the value used at creation. It is not returned by Datadog, so import leaves it unset.",
			Validators:    []validator.String{stringvalidator.LengthBetween(1, 200)},
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"json_schema": schema.StringAttribute{Optional: true, CustomType: jsontypes.NormalizedType{}, Description: "JSON schema for JSON-type variant values. Removing this attribute clears the schema."},
		"tags":        schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Default: setdefault.StaticValue(types.SetValueMust(types.StringType, nil)), Description: "Complete set of tags, including any `team:<team-handle>` tag that sets the owning team. Removing this attribute clears all tags, including the owning team.", Validators: []validator.Set{setvalidator.SizeAtMost(100), setvalidator.ValueStringsAre(stringvalidator.LengthAtMost(200))}},
		"distribution_channel": schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "SDK availability. When omitted, creation uses the server default and updates preserve the current availability.",
			Validators:    []validator.String{validators.NewEnumValidator[validator.String](datadogV2.NewFeatureFlagDistributionChannelFromValue)},
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
		},
		"require_approval": schema.BoolAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "Whether UI changes to this flag require approval. When omitted, creation uses the server default and updates preserve the current setting. Terraform applies synchronously using the caller's approval override permission, even when this setting is true. Disabling approval requires approval override permission.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseNonNullStateForUnknown()},
		},
		"terraform_managed": schema.BoolAttribute{Computed: true, Description: "Whether the API marks this flag as managed by Terraform. Creation and apply set this to true. Import and refresh are read-only; apply after import claims management. Archiving preserves the marker."},
		"archived": schema.BoolAttribute{
			Computed:      true,
			Description:   "Whether the flag is archived. Externally archived flags remain tracked; unarchive externally before updating.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
	}}
}
func (r *featureFlagResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config featureFlagModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !resp.Diagnostics.HasError() {
		// Checks that depend on value_type run in ModifyPlan, which can tell whether the flag exists.
		resp.Diagnostics.Append(validateFeatureFlagShape(ctx, &config)...)
		resp.Diagnostics.Append(validateFeatureFlagDefaultVariantKeyMatch(&config)...)
	}
}
func (r *featureFlagResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("terraform_managed"), true)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if req.State.Raw.IsNull() {
		// Creating without default_variant_key: plan null rather than "known after apply".
		var configured types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("default_variant_key"), &configured)...)
		if !resp.Diagnostics.HasError() && configured.IsNull() {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("default_variant_key"), types.StringNull())...)
		}
		var created featureFlagModel
		resp.Diagnostics.Append(req.Plan.Get(ctx, &created)...)
		if !resp.Diagnostics.HasError() {
			resp.Diagnostics.Append(validateFeatureFlagValueType(ctx, &created)...)
		}
		return
	}
	var prior, plan featureFlagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateFeatureFlagIdentity(&prior, &plan)...)
	resp.Diagnostics.Append(validateFeatureFlagDefaultVariantKey(&prior, &plan)...)
	// A value_type change is reported on its own: the variants checked against the new type would
	// only add errors that hide it.
	if plan.ValueType.IsUnknown() || prior.ValueType.Equal(plan.ValueType) {
		resp.Diagnostics.Append(validateFeatureFlagValueType(ctx, &plan)...)
	}
}

func featureFlagID(value string, diags *diag.Diagnostics) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		diags.AddError("Invalid feature flag ID", "Expected a nonzero feature flag UUID.")
		return uuid.Nil, false
	}
	return id, true
}

func (r *featureFlagResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, ok := featureFlagID(req.ID, &resp.Diagnostics)
	if !ok {
		return
	}
	flag, httpResp, err := r.Api.GetFeatureFlag(r.Auth, id)
	if err != nil {
		featureFlagDiagnostic(&resp.Diagnostics, "importing feature flag", httpResp, err)
		return
	}
	if flag.Data.Attributes.ArchivedAt.Get() != nil {
		resp.Diagnostics.AddError("Cannot import archived flag", "Unarchive the flag externally before importing it.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id.String())...)
}

func featureFlagDiagnostic(diags *diag.Diagnostics, operation string, httpResp *http.Response, err error) {
	if err != nil {
		detail := utils.TranslateClientError(err, httpResp, "error "+operation)
		diags.AddError("Error "+operation, detail.Error())
	}
}

func (r *featureFlagResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan featureFlagModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// ModifyPlan plans null when config omits the key; this covers a plan that still carries an
	// unknown value, which must not reach state.
	if plan.DefaultVariantKey.IsUnknown() {
		plan.DefaultVariantKey = types.StringNull()
	}
	body, ds := featureFlagCreateBody(ctx, &plan)
	resp.Diagnostics.Append(ds...)
	if resp.Diagnostics.HasError() {
		return
	}
	result, httpResp, err := r.Api.CreateFeatureFlag(r.Auth, body, *datadogV2.NewCreateFeatureFlagOptionalParameters().WithCreationSource(datadogV2.FeatureFlagCreationSource("TF")))
	err = featureFlagMutationError(httpResp, err, http.StatusCreated)
	if err != nil {
		featureFlagDiagnostic(&resp.Diagnostics, "creating feature flag", httpResp, err)
		return
	}
	// Resolve computed values before persisting; even malformed readback must not
	// discard an ID already returned by a successful creation.
	if result.Data.Id == uuid.Nil {
		resp.Diagnostics.AddError("Missing feature flag ID", "Datadog accepted the create request but returned no flag ID. Look up the flag by key with the datadog_feature_flag data source and import it instead of retrying.")
		return
	}
	plan.ID = types.StringValue(result.Data.Id.String())
	plan.Archived = types.BoolValue(false)
	plan.DistributionChannel = types.StringNull()
	plan.RequireApproval = types.BoolNull()
	plan.TerraformManaged = types.BoolValue(true)
	variants, ds := featureFlagVariants(ctx, &plan)
	resp.Diagnostics.Append(ds...)
	for k, v := range variants {
		v.ID = types.StringNull()
		variants[k] = v
	}
	plan.Variants, ds = types.MapValueFrom(ctx, featureFlagVariantType, variants)
	resp.Diagnostics.Append(ds...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(flattenFeatureFlag(ctx, &plan, result.Data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The create response already holds the definition. An error here would make Terraform taint
	// the new flag and archive it on the next apply, so a failed confirmation read only warns.
	var refresh diag.Diagnostics
	r.refreshMutation(ctx, &plan, &resp.State, &refresh)
	for _, d := range refresh {
		if d.Severity() == diag.SeverityError {
			resp.Diagnostics.AddWarning(d.Summary(), d.Detail()+" The flag was created and its ID is saved in state; the next refresh reads it again.")
		} else {
			resp.Diagnostics.Append(d)
		}
	}
}
func (r *featureFlagResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state featureFlagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := featureFlagID(state.ID.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	result, httpResp, err := r.Api.GetFeatureFlag(r.Auth, id)
	if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		featureFlagDiagnostic(&resp.Diagnostics, "reading feature flag", httpResp, err)
		return
	}
	resp.Diagnostics.Append(flattenFeatureFlag(ctx, &state, result.Data)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	}
}
func (r *featureFlagResource) refreshMutation(ctx context.Context, state *featureFlagModel, out *tfsdk.State, diags *diag.Diagnostics) {
	id, ok := featureFlagID(state.ID.ValueString(), diags)
	if !ok {
		return
	}
	result, httpResp, err := r.Api.GetFeatureFlag(r.Auth, id)
	if err != nil {
		featureFlagDiagnostic(diags, "reading feature flag after apply", httpResp, err)
		return
	}
	ds := flattenFeatureFlag(ctx, state, result.Data)
	diags.Append(ds...)
	if !ds.HasError() {
		diags.Append(out.Set(ctx, state)...)
	}
}

// Update sends the complete desired definition in one request, which the API applies in a single
// transaction: a failed update leaves the flag unchanged.
func (r *featureFlagResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var prior, plan, config featureFlagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := featureFlagID(prior.ID.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	// A saved plan is applied without ModifyPlan running again, so repeat its checks.
	resp.Diagnostics.Append(validateFeatureFlagIdentity(&prior, &plan)...)
	// Terraform resolves unknown values before apply; if one still arrived, it must not reach state
	// after the API call succeeds.
	if plan.DefaultVariantKey.IsUnknown() {
		plan.DefaultVariantKey = prior.DefaultVariantKey
	}
	resp.Diagnostics.Append(validateFeatureFlagDefaultVariantKey(&prior, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body, ds := featureFlagUpdateBody(ctx, &plan, &config)
	resp.Diagnostics.Append(ds...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Sending require_approval=false can require the approvals override permission even when it
	// is already false (as the approvals endpoint documents), so send it only when it changes.
	if body.Data.Attributes.HasRequireApproval() && config.RequireApproval.Equal(prior.RequireApproval) {
		body.Data.Attributes.RequireApproval = nil
	}
	// Until the API confirms the update, state keeps the last known definition.
	resp.Diagnostics.Append(resp.State.Set(ctx, &prior)...)
	result, httpResp, err := r.Api.UpdateFeatureFlag(r.Auth, id, body, *datadogV2.NewUpdateFeatureFlagOptionalParameters().WithCreationSource(datadogV2.FeatureFlagCreationSource("TF")))
	err = featureFlagMutationError(httpResp, err, http.StatusOK)
	if err != nil {
		featureFlagDiagnostic(&resp.Diagnostics, "updating feature flag", httpResp, err)
		// The flag is unchanged unless the update committed and only its response failed;
		// refresh so state matches the API either way.
		r.refreshMutation(ctx, &prior, &resp.State, &resp.Diagnostics)
		return
	}
	next := plan
	ds = flattenFeatureFlag(ctx, &next, result.Data)
	resp.Diagnostics.Append(ds...)
	if ds.HasError() {
		r.refreshMutation(ctx, &prior, &resp.State, &resp.Diagnostics)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &next)...)
	// An omitted setting is known in the plan but not sent in the update. If it
	// changed externally, keep the observed state and explain the stale plan
	// instead of returning a successful result that contradicts a known value.
	const notConfigured = "The update succeeded, but Datadog returned a different value for this setting than the plan showed. Terraform omitted it from the request because it was not configured. Run terraform plan again to review the current settings."
	if config.DistributionChannel.IsNull() && !plan.DistributionChannel.IsUnknown() && !plan.DistributionChannel.Equal(next.DistributionChannel) {
		resp.Diagnostics.AddAttributeError(path.Root("distribution_channel"), "Feature flag SDK availability changed since planning", notConfigured)
	}
	if !body.Data.Attributes.HasRequireApproval() && !plan.RequireApproval.IsUnknown() && !plan.RequireApproval.Equal(next.RequireApproval) {
		detail := notConfigured
		if !config.RequireApproval.IsNull() {
			detail = "The update succeeded, but Datadog returned a different value for this setting than the plan showed. Terraform omitted it from the request because it matched the last known value. Run terraform plan again to review and apply the configured setting."
		}
		resp.Diagnostics.AddAttributeError(path.Root("require_approval"), "Feature flag approval requirement changed since planning", detail)
	}
}
func (r *featureFlagResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state featureFlagModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := featureFlagID(state.ID.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	current, httpResp, err := r.Api.GetFeatureFlag(r.Auth, id)
	if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
		return
	}
	if err != nil {
		featureFlagDiagnostic(&resp.Diagnostics, "reading feature flag before archive", httpResp, err)
		return
	}
	if current.Data.Attributes.ArchivedAt.Get() != nil {
		return
	}
	// A 409 while the flag is still active means another change to it is in progress or a
	// suggestion is pending; retry briefly, then report it.
	timeout := r.archiveConflictTimeout
	if timeout <= 0 {
		timeout = defaultFeatureFlagArchiveConflictTimeout
	}
	interval := r.archiveConflictInterval
	if interval <= 0 {
		interval = defaultFeatureFlagArchiveConflictInterval
	}
	deadline := time.Now().Add(timeout)
	for {
		_, httpResp, err = r.Api.ArchiveFeatureFlag(r.Auth, id, *datadogV2.NewArchiveFeatureFlagOptionalParameters().WithCreationSource(datadogV2.FeatureFlagCreationSource("TF")))
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			return
		}
		err = featureFlagMutationError(httpResp, err, http.StatusOK)
		if err == nil || httpResp == nil || httpResp.StatusCode != http.StatusConflict || !time.Now().Before(deadline) {
			break
		}
		current, readResp, readErr := r.Api.GetFeatureFlag(r.Auth, id)
		if readResp != nil && readResp.StatusCode == http.StatusNotFound {
			return
		}
		if readErr != nil {
			featureFlagDiagnostic(&resp.Diagnostics, "verifying feature flag archive", readResp, readErr)
			return
		}
		if current.Data.Attributes.ArchivedAt.Get() != nil {
			return
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			resp.Diagnostics.AddError("Error archiving feature flag", ctx.Err().Error())
			return
		case <-timer.C:
		}
	}
	if err != nil && (httpResp == nil || httpResp.StatusCode != http.StatusConflict) {
		featureFlagDiagnostic(&resp.Diagnostics, "archiving feature flag", httpResp, err)
		return
	}
	// A 409 is only idempotent success when a read proves archival.
	verified, readResp, readErr := r.Api.GetFeatureFlag(r.Auth, id)
	if readResp != nil && readResp.StatusCode == http.StatusNotFound {
		return
	}
	if readErr != nil {
		featureFlagDiagnostic(&resp.Diagnostics, "verifying feature flag archive", readResp, readErr)
		return
	}
	if verified.Data.Attributes.ArchivedAt.Get() == nil {
		if err != nil {
			featureFlagDiagnostic(&resp.Diagnostics, "archiving feature flag", httpResp, err)
		} else {
			resp.Diagnostics.AddError("Archive was not confirmed", "Datadog did not report the flag as archived. It remains active and in Terraform state; run terraform destroy again.")
		}
	}
}
