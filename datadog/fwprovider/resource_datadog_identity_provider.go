package fwprovider

import (
	"context"
	"fmt"
	"strings"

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
	_ resource.ResourceWithConfigure   = &identityProviderResource{}
	_ resource.ResourceWithImportState = &identityProviderResource{}
)

type identityProviderResource struct {
	Api  *datadogV2.IdentityProvidersApi
	Auth context.Context
}

type identityProviderModel struct {
	ID                   types.String `tfsdk:"id"`
	AuthenticationMethod types.String `tfsdk:"authentication_method"`
	Enabled              types.Bool   `tfsdk:"enabled"`
}

func NewIdentityProviderResource() resource.Resource {
	return &identityProviderResource{}
}

func (r *identityProviderResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetIdentityProvidersApiV2()
	r.Auth = providerData.Auth
}

func (r *identityProviderResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "identity_provider"
}

func (r *identityProviderResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog identity provider resource. This can be used to enable or disable a login method, such as SAML, for your organization. " +
			"Identity providers are built into Datadog: this resource configures an existing one rather than creating it, and destroying it only removes it from the Terraform state and leaves the login method as it is. " +
			"Requires the `org_management` permission. " +
			"**Warning:** disabling a login method can lock users out of Datadog. Before you disable one, make sure that your users can log in with another method.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"authentication_method": schema.StringAttribute{
				Required:    true,
				Description: "The authentication method of the identity provider, for example `SAML`, `google_oidc`, or `standard`. The value is case-sensitive. If your organization has no such method, the error message lists the methods that it has.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"enabled": schema.BoolAttribute{
				Required:    true,
				Description: "Whether the identity provider is enabled for the organization.",
			},
		},
	}
}

func (r *identityProviderResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	id := r.findID(request.ID, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func (r *identityProviderResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state identityProviderModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	identityProviders := r.list(&response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	for _, identityProvider := range identityProviders {
		if identityProvider.Id == state.ID.ValueString() {
			state.AuthenticationMethod = types.StringValue(identityProvider.Attributes.AuthenticationMethod)
			state.Enabled = types.BoolValue(identityProvider.Attributes.Enabled)
			response.Diagnostics.Append(response.State.Set(ctx, &state)...)
			return
		}
	}
	response.State.RemoveResource(ctx)
}

func (r *identityProviderResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state identityProviderModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := r.findID(state.AuthenticationMethod.ValueString(), &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	state.ID = types.StringValue(id)
	r.updateEnabled(&state, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *identityProviderResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state identityProviderModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	r.updateEnabled(&state, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *identityProviderResource) Delete(_ context.Context, _ resource.DeleteRequest, response *resource.DeleteResponse) {
	response.Diagnostics.AddWarning("resource cannot be deleted", "identity providers are built into Datadog and cannot be deleted; the identity provider is only removed from the Terraform state and the login method stays as it is")
}

func (r *identityProviderResource) list(diags *diag.Diagnostics) []datadogV2.IdentityProviderData {
	resp, _, err := r.Api.ListIdentityProviders(r.Auth)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error retrieving identity providers"))
		return nil
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("datadog_identity_provider: response contains unparsedObject", err.Error())
		return nil
	}
	return resp.Data
}

func (r *identityProviderResource) findID(authenticationMethod string, diags *diag.Diagnostics) string {
	var ids, methods []string
	for _, identityProvider := range r.list(diags) {
		methods = append(methods, identityProvider.Attributes.AuthenticationMethod)
		if identityProvider.Attributes.AuthenticationMethod == authenticationMethod {
			ids = append(ids, identityProvider.Id)
		}
	}
	if diags.HasError() {
		return ""
	}
	switch len(ids) {
	case 1:
		return ids[0]
	case 0:
		diags.AddError("identity provider not found",
			fmt.Sprintf("the organization has no identity provider with the authentication method %q, only: %s", authenticationMethod, strings.Join(methods, ", ")))
	default:
		diags.AddError("identity provider is ambiguous",
			fmt.Sprintf("the organization has several identity providers with the authentication method %q: %s", authenticationMethod, strings.Join(ids, ", ")))
	}
	return ""
}

func (r *identityProviderResource) updateEnabled(state *identityProviderModel, diags *diag.Diagnostics) {
	body := datadogV2.NewIdentityProviderUpdateRequest(*datadogV2.NewIdentityProviderUpdateData(
		*datadogV2.NewIdentityProviderUpdateAttributes(state.Enabled.ValueBool()),
		state.ID.ValueString(),
		datadogV2.IDENTITYPROVIDERTYPE_IDENTITY_PROVIDERS,
	))
	resp, _, err := r.Api.UpdateIdentityProvider(r.Auth, state.ID.ValueString(), *body)
	if err != nil {
		diags.Append(utils.FrameworkErrorDiag(err, "error updating identity provider"))
		return
	}
	if err := utils.CheckForUnparsed(resp); err != nil {
		diags.AddError("datadog_identity_provider: response contains unparsedObject", err.Error())
		return
	}
	if enabled := resp.Data.Attributes.Enabled; enabled != state.Enabled.ValueBool() {
		diags.AddError("identity provider was not updated",
			fmt.Sprintf("Datadog accepted the request for %q but answered with enabled = %t", state.AuthenticationMethod.ValueString(), enabled))
	}
}
