package fwprovider

import (
	"context"
	"fmt"
	"math"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"
)

var (
	_ resource.ResourceWithConfigure   = &datadogSecurityAnalystSettingsResource{}
	_ resource.ResourceWithImportState = &datadogSecurityAnalystSettingsResource{}
)

// securityAnalystSettingsID is the fixed singleton identifier for the organization's Bits Security Analyst settings.
const securityAnalystSettingsID = "settings"

type datadogSecurityAnalystSettingsResource struct {
	Api  *datadogV2.BitsSecurityAnalystApi
	Auth context.Context
}

type datadogSecurityAnalystSettingsResourceModel struct {
	ID                   types.String                                            `tfsdk:"id"`
	Activated            types.Bool                                              `tfsdk:"activated"`
	MinSeverity          types.Int64                                             `tfsdk:"min_severity"`
	FilterQuery          types.String                                            `tfsdk:"filter_query"`
	BenignNoiseThreshold types.Int64                                             `tfsdk:"benign_noise_threshold"`
	MinFilteredPct       types.Int64                                             `tfsdk:"min_filtered_pct"`
	IsStandalone         types.Bool                                              `tfsdk:"is_standalone"`
	GroupingSettings     *datadogSecurityAnalystSettingsResourceGroupingSettings `tfsdk:"grouping_settings"`
}

type datadogSecurityAnalystSettingsResourceGroupingSettings struct {
	Version    types.Int64                                               `tfsdk:"version"`
	Strategies []*datadogSecurityAnalystSettingsResourceGroupingStrategy `tfsdk:"strategies"`
}

type datadogSecurityAnalystSettingsResourceGroupingStrategy struct {
	StrategyId types.String                                           `tfsdk:"strategy_id"`
	OnMatch    *datadogSecurityAnalystSettingsResourceGroupingOnMatch `tfsdk:"on_match"`
}

type datadogSecurityAnalystSettingsResourceGroupingOnMatch struct {
	Action types.String `tfsdk:"action"`
}

func NewDatadogSecurityAnalystSettingsResource() resource.Resource {
	return &datadogSecurityAnalystSettingsResource{}
}

func (r *datadogSecurityAnalystSettingsResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = datadogV2.NewBitsSecurityAnalystApi(providerData.DatadogApiInstances.HttpClient)
	r.Auth = providerData.Auth
}

func (r *datadogSecurityAnalystSettingsResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "security_analyst_settings"
}

func (r *datadogSecurityAnalystSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages the organization's Bits Security Analyst configuration settings. " +
			"This API is in preview. An organization has a single settings document, so declare this resource at most once per organization. " +
			"Setting `activated = false` performs a non-destructive pause that preserves existing detection rule activations, `filter_query`, and `min_severity` (unlike deactivating from the Datadog UI). " +
			"Setting `activated = true` does not automatically activate detection rules; manage per-rule activations with `datadog_security_analyst_rule_activation`. " +
			"Deleting this resource removes it from Terraform state and leaves the organization's settings unchanged.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Always `settings`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"activated": schema.BoolAttribute{
				Description: "Whether Bits Security Analyst investigations are enabled for the organization. Pausing (`false`) is non-destructive and preserves rule activations, `filter_query`, and `min_severity`. When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"min_severity": schema.Int64Attribute{
				Description: "Minimum Cloud SIEM signal severity investigated by Bits Security Analyst (`0` = info, `1` = low, `2` = medium, `3` = high, `4` = critical). When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 4),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"filter_query": schema.StringAttribute{
				Description: "Optional signal filter query limiting which signals Bits Security Analyst investigates. When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"benign_noise_threshold": schema.Int64Attribute{
				Description: "Minimum count of prior benign investigations before suggesting rule tuning (`>= 1`). When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"min_filtered_pct": schema.Int64Attribute{
				Description: "Minimum percentage of signals filtered before suggesting a rule tuning adjustment (`1` to `100`). When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 100),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"is_standalone": schema.BoolAttribute{
				Description: "Whether Bits Security Analyst runs in standalone mode. When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"grouping_settings": schema.SingleNestedAttribute{
				Description: "Signal grouping configuration for Bits Security Analyst investigations. When unset, Terraform leaves the current value unchanged.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"version": schema.Int64Attribute{
						Description: "Schema version for grouping settings (must be `1`).",
						Required:    true,
						Validators: []validator.Int64{
							int64validator.OneOf(1),
						},
					},
					"strategies": schema.ListNestedAttribute{
						Description: "Ordered list of selected Cloud SIEM signal grouping strategies (at most 1).",
						Required:    true,
						Validators: []validator.List{
							listvalidator.SizeAtMost(1),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"strategy_id": schema.StringAttribute{
									Description: "Identifier of the Cloud SIEM signal grouping strategy.",
									Required:    true,
								},
								"on_match": schema.SingleNestedAttribute{
									Description: "Behavior applied when a signal matches a grouping strategy.",
									Required:    true,
									Attributes: map[string]schema.Attribute{
										"action": schema.StringAttribute{
											Description: "Action taken when a signal matches a grouping strategy.",
											Required:    true,
											Validators: []validator.String{
												validators.NewEnumValidator[validator.String](datadogV2.NewSecurityAgentGroupingActionFromValue),
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (r *datadogSecurityAnalystSettingsResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	if request.ID != securityAnalystSettingsID {
		response.Diagnostics.AddError("invalid import ID", `the Bits Security Analyst settings import ID must be "settings"`)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *datadogSecurityAnalystSettingsResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state datadogSecurityAnalystSettingsResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, _, err := r.Api.GetSecurityAgentSettings(r.Auth)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error reading security_analyst_settings"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("response contains unparsed object", err.Error())
		return
	}

	updateSecurityAnalystSettingsState(&state, &resp)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *datadogSecurityAnalystSettingsResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	r.patch(ctx, request.Config, &response.State, &response.Diagnostics)
}

func (r *datadogSecurityAnalystSettingsResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	r.patch(ctx, request.Config, &response.State, &response.Diagnostics)
}

// Delete removes the resource from Terraform state without modifying the organization's settings.
func (r *datadogSecurityAnalystSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, response *resource.DeleteResponse) {
	response.Diagnostics.AddWarning(
		"Bits Security Analyst settings left unchanged",
		"The resource was removed from Terraform state. The organization's Bits Security Analyst settings keep their current values.",
	)
}

func (r *datadogSecurityAnalystSettingsResource) patch(ctx context.Context, config tfsdk.Config, target *tfsdk.State, diags *diag.Diagnostics) {
	var configured datadogSecurityAnalystSettingsResourceModel
	diags.Append(config.Get(ctx, &configured)...)
	if diags.HasError() {
		return
	}

	attrs, hasChanges, err := buildSecurityAnalystSettingsUpdateAttributes(&configured)
	if err != nil {
		diags.AddError("invalid security_analyst_settings configuration", err.Error())
		return
	}
	var resp datadogV2.SecurityAgentSettingsResponse
	if hasChanges {
		data := datadogV2.NewSecurityAgentSettingsUpdateData(*attrs, datadogV2.SECURITYAGENTSETTINGSTYPE_SECURITY_AGENT_SETTINGS)
		body := datadogV2.NewSecurityAgentSettingsUpdateRequest(*data)
		resp, _, err = r.Api.UpdateSecurityAgentSettings(r.Auth, *body)
		if err != nil {
			diags.Append(utils.FrameworkErrorDiag(err, "error updating security_analyst_settings"))
			return
		}
	} else {
		resp, _, err = r.Api.GetSecurityAgentSettings(r.Auth)
		if err != nil {
			diags.Append(utils.FrameworkErrorDiag(err, "error reading security_analyst_settings"))
			return
		}
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("response contains unparsed object", err.Error())
		return
	}

	var state datadogSecurityAnalystSettingsResourceModel
	updateSecurityAnalystSettingsState(&state, &resp)
	diags.Append(target.Set(ctx, &state)...)
}

func buildSecurityAnalystSettingsUpdateAttributes(configured *datadogSecurityAnalystSettingsResourceModel) (*datadogV2.SecurityAgentSettingsUpdateAttributes, bool, error) {
	attrs := datadogV2.NewSecurityAgentSettingsUpdateAttributes()
	hasChanges := false

	if !configured.Activated.IsNull() && !configured.Activated.IsUnknown() {
		attrs.SetActivated(configured.Activated.ValueBool())
		hasChanges = true
	}
	if !configured.MinSeverity.IsNull() && !configured.MinSeverity.IsUnknown() {
		v, err := int64ToInt32("min_severity", configured.MinSeverity.ValueInt64())
		if err != nil {
			return nil, false, err
		}
		attrs.SetMinSeverity(v)
		hasChanges = true
	}
	if !configured.FilterQuery.IsNull() && !configured.FilterQuery.IsUnknown() {
		attrs.SetFilterQuery(configured.FilterQuery.ValueString())
		hasChanges = true
	}
	if !configured.BenignNoiseThreshold.IsNull() && !configured.BenignNoiseThreshold.IsUnknown() {
		attrs.SetBenignNoiseThreshold(configured.BenignNoiseThreshold.ValueInt64())
		hasChanges = true
	}
	if !configured.MinFilteredPct.IsNull() && !configured.MinFilteredPct.IsUnknown() {
		v, err := int64ToInt32("min_filtered_pct", configured.MinFilteredPct.ValueInt64())
		if err != nil {
			return nil, false, err
		}
		attrs.SetMinFilteredPct(v)
		hasChanges = true
	}
	if !configured.IsStandalone.IsNull() && !configured.IsStandalone.IsUnknown() {
		attrs.SetIsStandalone(configured.IsStandalone.ValueBool())
		hasChanges = true
	}
	if configured.GroupingSettings != nil {
		strategies := make([]datadogV2.SecurityAgentGroupingStrategy, 0, len(configured.GroupingSettings.Strategies))
		for _, s := range configured.GroupingSettings.Strategies {
			if s == nil || s.OnMatch == nil {
				continue
			}
			onMatch := datadogV2.NewSecurityAgentGroupingOnMatch(datadogV2.SecurityAgentGroupingAction(s.OnMatch.Action.ValueString()))
			strategies = append(strategies, *datadogV2.NewSecurityAgentGroupingStrategy(*onMatch, s.StrategyId.ValueString()))
		}
		version, err := int64ToInt32("grouping_settings.version", configured.GroupingSettings.Version.ValueInt64())
		if err != nil {
			return nil, false, err
		}
		attrs.SetGroupingSettings(*datadogV2.NewSecurityAgentGroupingSettings(strategies, datadogV2.SecurityAgentGroupingSettingsVersion(version)))
		hasChanges = true
	}

	return attrs, hasChanges, nil
}

func int64ToInt32(name string, v int64) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%s value %d is out of range", name, v)
	}
	return int32(v), nil
}

func updateSecurityAnalystSettingsState(state *datadogSecurityAnalystSettingsResourceModel, resp *datadogV2.SecurityAgentSettingsResponse) {
	state.ID = types.StringValue(securityAnalystSettingsID)

	attrs := resp.Data.GetAttributes()
	state.Activated = types.BoolValue(attrs.GetActivated())
	state.MinSeverity = types.Int64Value(int64(attrs.GetMinSeverity()))
	state.FilterQuery = types.StringValue(attrs.GetFilterQuery())
	state.BenignNoiseThreshold = types.Int64Value(attrs.GetBenignNoiseThreshold())
	state.MinFilteredPct = types.Int64Value(int64(attrs.GetMinFilteredPct()))
	state.IsStandalone = types.BoolValue(attrs.GetIsStandalone())

	gs := attrs.GetGroupingSettings()
	strategies := make([]*datadogSecurityAnalystSettingsResourceGroupingStrategy, 0, len(gs.GetStrategies()))
	for _, s := range gs.GetStrategies() {
		onMatch := s.GetOnMatch()
		strategies = append(strategies, &datadogSecurityAnalystSettingsResourceGroupingStrategy{
			StrategyId: types.StringValue(s.GetStrategyId()),
			OnMatch: &datadogSecurityAnalystSettingsResourceGroupingOnMatch{
				Action: types.StringValue(string(onMatch.GetAction())),
			},
		})
	}
	state.GroupingSettings = &datadogSecurityAnalystSettingsResourceGroupingSettings{
		Version:    types.Int64Value(int64(gs.GetVersion())),
		Strategies: strategies,
	}
}
