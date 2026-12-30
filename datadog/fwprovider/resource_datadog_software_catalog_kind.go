package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const softwareCatalogKindVisibilityTimeout = 30 * time.Second

var (
	_ resource.ResourceWithConfigure   = &softwareCatalogKindResource{}
	_ resource.ResourceWithImportState = &softwareCatalogKindResource{}

	// Same pattern as https://github.com/DataDog/schema/blob/main/service-catalog/v3/custom.schema.json
	softwareCatalogKindRegex = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
)

type softwareCatalogKindResource struct {
	Api  *datadogV2.SoftwareCatalogApi
	Auth context.Context
}

type softwareCatalogKindModel struct {
	ID          types.String `tfsdk:"id"`
	Kind        types.String `tfsdk:"kind"`
	DisplayName types.String `tfsdk:"display_name"`
	Description types.String `tfsdk:"description"`
}

func NewSoftwareCatalogKindResource() resource.Resource {
	return &softwareCatalogKindResource{}
}

func (r *softwareCatalogKindResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetSoftwareCatalogApiV2()
	r.Auth = providerData.Auth
}

func (r *softwareCatalogKindResource) Metadata(_ context.Context, _ resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "software_catalog_kind"
}

func (r *softwareCatalogKindResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Provides a Datadog Software Catalog kind resource. This can be used to create and manage custom entity kinds, such as `library`, for the entities in Datadog Software Catalog. A kind that already exists must be imported before Terraform can manage it.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"kind": schema.StringAttribute{
				Description: "The name of the kind, for example, `my-job`. Changing it replaces the kind.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(softwareCatalogKindRegex, "must be in kebab-case format, start with a letter, and contain only lowercase letters, digits, and single hyphens"),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "The display name of the kind. Datadog generates it if it is not set when the kind is created. Removing it from the configuration keeps the current display name.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"description": schema.StringAttribute{
				Description: "A short description of the kind.",
				Optional:    true,
			},
		},
	}
}

func (r *softwareCatalogKindResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)
}

func (r *softwareCatalogKindResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var state softwareCatalogKindModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	// The API has no plain create: its upsert would silently overwrite an existing kind.
	name := state.Kind.ValueString()
	kind, err := r.findKind(name)
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error listing software catalog kinds"))
		return
	}
	if kind != nil {
		response.Diagnostics.AddAttributeError(path.Root("kind"), "software catalog kind already exists",
			fmt.Sprintf("The kind %q already exists in Datadog. To manage it with Terraform, import it first: terraform import datadog_software_catalog_kind.<name> %s", name, name))
		return
	}

	if state.DisplayName.IsUnknown() {
		state.DisplayName = types.StringNull()
	}
	_, _, err = r.Api.UpsertCatalogKind(r.Auth, datadogV2.KindObjAsUpsertCatalogKindRequest(&datadogV2.KindObj{
		Kind:        name,
		DisplayName: state.DisplayName.ValueStringPointer(),
		Description: state.Description.ValueStringPointer(),
	}))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating software catalog kind"))
		return
	}

	// Save before waiting, so that a failed wait does not leave an untracked kind.
	state.ID = state.Kind
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)

	// The API accepts the write with a 202, so the kind may not be listed yet.
	err = retry.RetryContext(ctx, softwareCatalogKindVisibilityTimeout, func() *retry.RetryError {
		var err error
		if kind, err = r.findKind(name); err != nil {
			return retry.NonRetryableError(err)
		}
		if kind == nil {
			return retry.RetryableError(fmt.Errorf("the kind %q was accepted, but it is not listed in Software Catalog yet", name))
		}
		return nil
	})
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error waiting for software catalog kind"))
		return
	}
	if state.DisplayName.IsNull() {
		response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("display_name"), kind.GetDisplayName())...)
	}
}

func (r *softwareCatalogKindResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state softwareCatalogKindModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	kind, err := r.findKind(state.ID.ValueString())
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error listing software catalog kinds"))
		return
	}
	if kind == nil {
		response.State.RemoveResource(ctx)
		return
	}

	state.Kind = state.ID
	state.DisplayName = types.StringValue(kind.GetDisplayName())
	// Removing the description sends an empty one, so an empty description must also match an unset one.
	if description := kind.GetDescription(); description != "" || !state.Description.IsNull() {
		state.Description = types.StringValue(description)
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *softwareCatalogKindResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var state softwareCatalogKindModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	_, _, err := r.Api.UpsertCatalogKind(r.Auth, datadogV2.KindObjAsUpsertCatalogKindRequest(&datadogV2.KindObj{
		Kind:        state.Kind.ValueString(),
		DisplayName: state.DisplayName.ValueStringPointer(),
		// Sent even when it is not configured: the API does not document whether an omitted description is cleared or kept.
		Description: datadog.PtrString(state.Description.ValueString()),
	}))
	if err != nil {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating software catalog kind"))
		return
	}
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (r *softwareCatalogKindResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state softwareCatalogKindModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	httpResp, err := r.Api.DeleteCatalogKind(r.Auth, state.ID.ValueString())
	if err != nil && (httpResp == nil || httpResp.StatusCode != http.StatusNotFound) {
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting software catalog kind"))
	}
}

// findKind returns nil when no kind has this exact name.
func (r *softwareCatalogKindResource) findKind(name string) (*datadogV2.KindAttributes, error) {
	items, cancel := r.Api.ListCatalogKindWithPagination(r.Auth)
	defer cancel()
	for item := range items {
		if item.Error != nil {
			return nil, item.Error
		}
		if err := utils.CheckForUnparsed(item.Item); err != nil {
			return nil, err
		}
		if attributes := item.Item.GetAttributes(); attributes.GetName() == name {
			return &attributes, nil
		}
	}
	return nil, nil
}
