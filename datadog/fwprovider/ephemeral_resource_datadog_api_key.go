package fwprovider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/ephemeralvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// The list endpoint's maximum page size.
const apiKeysPageSize = int64(100)

var (
	_ ephemeral.EphemeralResourceWithConfigure        = &apiKeyEphemeralResource{}
	_ ephemeral.EphemeralResourceWithConfigValidators = &apiKeyEphemeralResource{}
)

func NewAPIKeyEphemeralResource() ephemeral.EphemeralResource {
	return &apiKeyEphemeralResource{}
}

type apiKeyEphemeralResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Key          types.String `tfsdk:"key"`
	RemoteConfig types.Bool   `tfsdk:"remote_config_read_enabled"`
}

type apiKeyEphemeralResource struct {
	Api  *datadogV2.KeyManagementApi
	Auth context.Context
}

func (r *apiKeyEphemeralResource) Configure(_ context.Context, request ephemeral.ConfigureRequest, _ *ephemeral.ConfigureResponse) {
	providerData := request.ProviderData.(*FrameworkProvider)
	config := *providerData.DatadogApiInstances.HttpClient.GetConfig()
	// The SDK debug logger writes response bodies, which contain the key, to the Terraform log.
	config.Debug = false
	r.Api = datadogV2.NewKeyManagementApi(datadog.NewAPIClient(&config))
	r.Auth = providerData.Auth
}

func (r *apiKeyEphemeralResource) Metadata(_ context.Context, _ ephemeral.MetadataRequest, response *ephemeral.MetadataResponse) {
	response.TypeName = "api_key"
}

func (r *apiKeyEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, response *ephemeral.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Use this ephemeral resource to retrieve an existing Datadog API key without storing it in the Terraform state or plan, for example, to pass it to a secrets manager.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the API key. Exactly one of `id` or `name` must be set.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"name": schema.StringAttribute{
				Description: "The exact name of the API key. The lookup fails if several API keys have this name. To retrieve a key created in the same apply, use `id` instead. Exactly one of `id` or `name` must be set.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"key": schema.StringAttribute{
				Description: "The value of the API key.",
				Computed:    true,
				Sensitive:   true,
			},
			"remote_config_read_enabled": schema.BoolAttribute{
				Description: "Whether the API key is used for remote config.",
				Computed:    true,
			},
		},
	}
}

func (r *apiKeyEphemeralResource) ConfigValidators(_ context.Context) []ephemeral.ConfigValidator {
	return []ephemeral.ConfigValidator{
		ephemeralvalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}

func (r *apiKeyEphemeralResource) Open(ctx context.Context, request ephemeral.OpenRequest, response *ephemeral.OpenResponse) {
	var result apiKeyEphemeralResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &result)...)
	if response.Diagnostics.HasError() {
		return
	}

	id := result.ID.ValueString()
	if result.ID.IsNull() {
		name := result.Name.ValueString()
		ids, err := r.findIDsByName(name)
		if err != nil {
			response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error listing API keys"))
			return
		}
		switch len(ids) {
		case 0:
			response.Diagnostics.AddAttributeError(path.Root("name"), "API key not found", fmt.Sprintf("No API key is named %q.", name))
			return
		case 1:
			id = ids[0]
		default:
			response.Diagnostics.AddAttributeError(path.Root("name"), "API key name is not unique", fmt.Sprintf("%d API keys are named %q (%s). Use id instead of name.", len(ids), name, strings.Join(ids, ", ")))
			return
		}
	}

	apiKeyResponse, httpResponse, err := r.Api.GetAPIKey(r.Auth, id)
	if err != nil {
		if httpResponse != nil && httpResponse.StatusCode < 300 {
			// The error includes the body of the successful response, which contains the key.
			response.Diagnostics.AddError("error getting API key", fmt.Sprintf("The response for API key %s could not be read.", id))
			return
		}
		response.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error getting API key"))
		return
	}

	apiKey := apiKeyResponse.GetData()
	attributes := apiKey.GetAttributes()
	if attributes.GetKey() == "" {
		response.Diagnostics.AddError("API key value not available", fmt.Sprintf("Datadog did not return the value of API key %s.", id))
		return
	}

	result.ID = types.StringValue(apiKey.GetId())
	result.Name = types.StringValue(attributes.GetName())
	result.Key = types.StringValue(attributes.GetKey())
	result.RemoteConfig = types.BoolValue(attributes.GetRemoteConfigReadEnabled())
	response.Diagnostics.Append(response.Result.Set(ctx, &result)...)
}

// findIDsByName walks every page: the API filters by substring and returns 10 keys per page by default.
func (r *apiKeyEphemeralResource) findIDsByName(name string) ([]string, error) {
	var ids []string
	for page := int64(0); ; page++ {
		response, _, err := r.Api.ListAPIKeys(r.Auth, *datadogV2.NewListAPIKeysOptionalParameters().WithFilter(name).WithPageSize(apiKeysPageSize).WithPageNumber(page))
		if err != nil {
			return nil, err
		}
		apiKeys := response.GetData()
		for _, apiKey := range apiKeys {
			attributes := apiKey.GetAttributes()
			// A key created during paging can push another key to the next page, which lists it twice.
			if attributes.GetName() == name && !slices.Contains(ids, apiKey.GetId()) {
				ids = append(ids, apiKey.GetId())
			}
		}
		if int64(len(apiKeys)) < apiKeysPageSize {
			return ids, nil
		}
	}
}
