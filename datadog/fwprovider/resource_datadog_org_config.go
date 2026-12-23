package fwprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &orgConfigResource{}
	_ resource.ResourceWithImportState = &orgConfigResource{}
)

type orgConfigResource struct {
	Api  *datadogV2.OrganizationsApi
	Auth context.Context
}

type orgConfigModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Value       types.String `tfsdk:"value"`
	ValueType   types.String `tfsdk:"value_type"`
	Description types.String `tfsdk:"description"`
	ModifiedAt  types.String `tfsdk:"modified_at"`
}

func NewOrgConfigResource() resource.Resource {
	return &orgConfigResource{}
}

func (r *orgConfigResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetOrganizationsApiV2()
	r.Auth = providerData.Auth
}

func (r *orgConfigResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "org_config"
}

func (r *orgConfigResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Org Config resource. This can be used to manage the value of an organization configuration, such as `data_deletion_enabled`. Org configs are built into Datadog: this resource sets the value of an existing config rather than creating one, and removing it from Terraform only removes it from state, leaving the current value in place. Do not manage `security_contacts` with this resource if `datadog_organization_settings` already sets it.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the org config, for example `data_deletion_enabled`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"value": schema.StringAttribute{
				Required:    true,
				Description: "The value of the org config, as a string. A `string` config takes the value as is; every other value type takes it JSON-encoded, for example `\"false\"` for a `bool` config, `\"30\"` for an `int` config, or `jsonencode([\"a@example.com\"])` for a list config.",
			},
			"value_type": schema.StringAttribute{
				Computed:    true,
				Description: "The type of the org config value, as reported by Datadog, for example `bool`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"description": schema.StringAttribute{
				Computed:    true,
				Description: "The description of the org config.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"modified_at": schema.StringAttribute{
				Computed:    true,
				Description: "The time the org config was last modified, in RFC 3339 format. Empty when the config has never been modified.",
			},
		},
	}
}

func (r *orgConfigResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("name"), request, response)
}

func (r *orgConfigResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state orgConfigModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	resp, httpResp, err := r.Api.GetOrgConfig(r.Auth, state.Name.ValueString())
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving org config"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		response.Diagnostics.AddError("datadog_org_config: response contains unparsedObject", err.Error())
		return
	}

	response.Diagnostics.Append(updateOrgConfigState(&state, &resp)...)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *orgConfigResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state orgConfigModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.upsertOrgConfig(&state, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *orgConfigResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state orgConfigModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	r.upsertOrgConfig(&state, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *orgConfigResource) Delete(_ context.Context, _ resource.DeleteRequest, response *resource.DeleteResponse) {
	response.Diagnostics.AddWarning("resource cannot be deleted", "org configs are built into Datadog and cannot be deleted; the config keeps its current value and is only removed from Terraform state")
}

// upsertOrgConfig backs both Create and Update. It reads the config first because the
// value_type it reports decides how the configured string is sent to the API.
func (r *orgConfigResource) upsertOrgConfig(state *orgConfigModel, diags *diag.Diagnostics) {
	name := state.Name.ValueString()
	current, _, err := r.Api.GetOrgConfig(r.Auth, name)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error retrieving org config"))
		return
	}

	value, err := decodeOrgConfigValue(current.Data.Attributes.GetValueType(), state.Value.ValueString())
	if err != nil {
		diags.AddAttributeError(frameworkPath.Root("value"), "invalid org config value", err.Error())
		return
	}

	body := datadogV2.OrgConfigWriteRequest{
		Data: *datadogV2.NewOrgConfigWrite(*datadogV2.NewOrgConfigWriteAttributes(value), datadogV2.ORGCONFIGTYPE_ORG_CONFIGS),
	}
	resp, _, err := r.Api.UpdateOrgConfig(r.Auth, name, body)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error updating org config"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("datadog_org_config: response contains unparsedObject", err.Error())
		return
	}

	diags.Append(updateOrgConfigState(state, &resp)...)
}

// decodeOrgConfigValue turns the configured string into the value sent to the API. It
// rejects anything that would not read back as the same string, which would otherwise
// show up as a permanent diff.
func decodeOrgConfigValue(valueType, raw string) (interface{}, error) {
	if valueType == "string" {
		return raw, nil
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.UseNumber()
	var value interface{}
	if err := decoder.Decode(&value); err != nil || decoder.More() {
		return nil, fmt.Errorf("org config has value type %q, so its value must be JSON-encoded, got %q", valueType, raw)
	}
	if encoded, err := encodeOrgConfigValue(valueType, value); err != nil || encoded != raw {
		return nil, fmt.Errorf("value %q must be written in its canonical form %q", raw, encoded)
	}
	return value, nil
}

func encodeOrgConfigValue(valueType string, value interface{}) (string, error) {
	if s, ok := value.(string); ok && valueType == "string" {
		return s, nil
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

func updateOrgConfigState(state *orgConfigModel, resp *datadogV2.OrgConfigGetResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	attributes := resp.Data.GetAttributes()

	value, err := encodeOrgConfigValue(attributes.GetValueType(), attributes.GetValue())
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error encoding org config value"))
		return diags
	}

	state.ID = types.StringValue(attributes.GetName())
	state.Name = types.StringValue(attributes.GetName())
	state.Value = types.StringValue(value)
	state.ValueType = types.StringValue(attributes.GetValueType())
	state.Description = types.StringValue(attributes.GetDescription())
	state.ModifiedAt = types.StringValue("")
	if modifiedAt, ok := attributes.GetModifiedAtOk(); ok && modifiedAt != nil {
		state.ModifiedAt = types.StringValue(modifiedAt.Format(time.RFC3339))
	}
	return diags
}
