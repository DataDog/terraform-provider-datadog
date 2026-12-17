package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"sort"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type featureFlagLookupAPI interface {
	ListFeatureFlags(context.Context, ...datadogV2.ListFeatureFlagsOptionalParameters) (datadogV2.ListFeatureFlagsResponse, *http.Response, error)
}

type featureFlagLookupModel struct {
	TerraformManaged types.Bool   `tfsdk:"terraform_managed"`
	ID               types.String `tfsdk:"id"`
	Key              types.String `tfsdk:"key"`
	Name             types.String `tfsdk:"name"`
	Description      types.String `tfsdk:"description"`
	ValueType        types.String `tfsdk:"value_type"`
	Tags             types.Set    `tfsdk:"tags"`
}

type featureFlagsLookupModel struct {
	Key   types.String             `tfsdk:"key"`
	Flags []featureFlagLookupModel `tfsdk:"flags"`
}

type featureFlagDataSource struct {
	Api    featureFlagLookupAPI
	Auth   context.Context
	plural bool
}

var _ datasource.DataSourceWithConfigure = &featureFlagDataSource{}

func NewFeatureFlagDataSource() datasource.DataSource  { return &featureFlagDataSource{} }
func NewFeatureFlagsDataSource() datasource.DataSource { return &featureFlagDataSource{plural: true} }

func (d *featureFlagDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "feature_flag"
	if d.plural {
		resp.TypeName = "feature_flags"
	}
}

func (d *featureFlagDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	p, ok := req.ProviderData.(*FrameworkProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *FrameworkProvider, got %T.", req.ProviderData))
		return
	}
	d.Api = p.DatadogApiInstances.GetFeatureFlagsApiV2()
	d.Auth = p.Auth
}

func featureFlagLookupAttributes(requiredKey bool) map[string]schema.Attribute {
	keyAttr := schema.StringAttribute{Required: requiredKey, Computed: !requiredKey, Description: "Exact, case-sensitive flag key."}
	if requiredKey {
		keyAttr.Validators = []validator.String{stringvalidator.LengthAtLeast(1)}
	}
	return map[string]schema.Attribute{
		"terraform_managed": schema.BoolAttribute{Computed: true, Description: "Whether the flag is marked as managed by Terraform. Reading this data source does not change ownership."},
		"id":                schema.StringAttribute{Computed: true, Description: "UUID of the existing flag. Can be used as the ID in an import block."},
		"key":               keyAttr,
		"name":              schema.StringAttribute{Computed: true, Description: "Display name of the flag."},
		"description":       schema.StringAttribute{Computed: true, Description: "Description of the flag."},
		"value_type":        schema.StringAttribute{Computed: true, Description: "Variant value type of the flag."},
		"tags":              schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Tags currently attached to the flag."},
	}
}

func (d *featureFlagDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Looks up exactly one non-archived feature flag by its exact key. Fails if no flag or multiple flags match. This read-only lookup does not adopt or manage the flag; use its id in an import block to recover resource state. Requires feature flag read permission.", Attributes: featureFlagLookupAttributes(true)}
	if d.plural {
		resp.Schema = schema.Schema{Description: "Lists non-archived feature flags, optionally filtered by exact key. Reads all pages and returns flags sorted by UUID. An empty result is successful. Requires feature flag read permission.", Attributes: map[string]schema.Attribute{
			"key":   schema.StringAttribute{Optional: true, Description: "Optional exact, case-sensitive flag key filter. Omit to list all non-archived flags.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"flags": schema.ListNestedAttribute{Computed: true, Description: "Matching non-archived flags sorted by UUID.", NestedObject: schema.NestedAttributeObject{Attributes: featureFlagLookupAttributes(false)}},
		}}
	}
}

func (d *featureFlagDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var key types.String
	if d.plural {
		var config featureFlagsLookupModel
		resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
		key = config.Key
	} else {
		var config featureFlagLookupModel
		resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
		key = config.Key
	}
	if resp.Diagnostics.HasError() {
		return
	}
	flags, err := d.lookup(key)
	if err != nil {
		resp.Diagnostics.AddError("Error looking up feature flags", err.Error())
		return
	}
	if !d.plural && len(flags) != 1 {
		resp.Diagnostics.AddError("Feature flag lookup requires exactly one match", fmt.Sprintf("Found %d non-archived flags with exact key %q. Check the key and provider organization/site. Archived flags cannot be adopted by this lookup.", len(flags), key.ValueString()))
		return
	}
	models := make([]featureFlagLookupModel, 0, len(flags))
	for _, f := range flags {
		tags := f.Attributes.Tags
		if tags == nil {
			tags = []string{}
		}
		tagSet, diags := types.SetValueFrom(ctx, types.StringType, tags)
		resp.Diagnostics.Append(diags...)
		models = append(models, featureFlagLookupModel{TerraformManaged: types.BoolValue(f.Attributes.GetTerraformManaged()), ID: types.StringValue(f.Id.String()), Key: types.StringValue(f.Attributes.Key), Name: types.StringValue(f.Attributes.Name), Description: types.StringValue(f.Attributes.Description), ValueType: types.StringValue(string(f.Attributes.ValueType)), Tags: tagSet})
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if d.plural {
		resp.Diagnostics.Append(resp.State.Set(ctx, &featureFlagsLookupModel{Key: key, Flags: models})...)
	} else {
		resp.Diagnostics.Append(resp.State.Set(ctx, &models[0])...)
	}
}

func (d *featureFlagDataSource) lookup(key types.String) ([]datadogV2.FeatureFlagListItem, error) {
	// Offset pages can repeat or skip a flag that is created, updated or archived while the
	// list is read. Restart a listing that changed underneath it.
	for attempt := 0; attempt < 3; attempt++ {
		flags, stable, err := d.lookupPages(key)
		if err != nil || stable {
			return flags, err
		}
	}
	return nil, fmt.Errorf("the flag list changed while it was read: the API repeated flags across pages or changed its total; retry")
}

// lookupPages reads every page once. stable is false when a flag repeats across pages or the
// total changes between pages.
func (d *featureFlagDataSource) lookupPages(key types.String) ([]datadogV2.FeatureFlagListItem, bool, error) {
	// The API caps page[limit] at 50. Its default order is updated_at, which edits reshuffle.
	// In creation order, new flags go at the end; archives and favorites still move flags.
	const pageSize int64 = 50
	flags := make([]datadogV2.FeatureFlagListItem, 0)
	seen := map[uuid.UUID]bool{}
	var expectedTotal int64
	hasTotal := false
	for offset := int64(0); ; {
		opts := datadogV2.NewListFeatureFlagsOptionalParameters().WithIsArchived(false).WithSort("created_at").WithPageLimit(pageSize).WithPageOffset(offset)
		if !key.IsNull() {
			opts.WithKey(key.ValueString())
		}
		result, httpResp, err := d.Api.ListFeatureFlags(d.Auth, *opts)
		if err != nil {
			return nil, false, utils.TranslateClientError(err, httpResp, "error listing feature flags")
		}
		if result.UnparsedObject != nil {
			return nil, false, fmt.Errorf("API returned an unrecognized feature flag list")
		}
		if result.Meta != nil && result.Meta.Page != nil && result.Meta.Page.Total != nil {
			if hasTotal && expectedTotal != *result.Meta.Page.Total {
				return nil, false, nil
			}
			expectedTotal = *result.Meta.Page.Total
			hasTotal = true
		}
		for _, f := range result.Data {
			if f.Id == uuid.Nil || f.UnparsedObject != nil || f.Attributes.UnparsedObject != nil {
				return nil, false, fmt.Errorf("API returned an invalid feature flag")
			}
			if seen[f.Id] {
				return nil, false, nil
			}
			seen[f.Id] = true
			if f.Attributes.ArchivedAt.Get() != nil || (!key.IsNull() && f.Attributes.Key != key.ValueString()) {
				continue
			}
			flags = append(flags, f)
		}
		offset += int64(len(result.Data))
		// Honor explicit next links even if the server caps pages below the requested limit.
		more := result.Links != nil && result.Links.GetNext() != ""
		if !more && len(result.Data) < int(pageSize) {
			break
		}
		if len(result.Data) == 0 {
			return nil, false, fmt.Errorf("API returned an empty page with a next link")
		}
	}
	sort.Slice(flags, func(i, j int) bool { return flags[i].Id.String() < flags[j].Id.String() })
	return flags, true, nil
}
