package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	fleetAccessScopeDescriptionMaxLength = 255
	fleetAccessScopeQueryMaxLength       = 2048
	// The list endpoint's maximum page size.
	fleetAccessScopesPageSize = int64(100)
)

// fleetAccessScopesUnstableOperations are the Preview operations behind the access scope
// resource and data sources. The provider and its test clients must enable all of them.
var fleetAccessScopesUnstableOperations = []string{
	"v2.ListFleetAccessScopesV2",
	"v2.CreateFleetAccessScopeV2",
	"v2.GetFleetAccessScopeV2",
	"v2.UpdateFleetAccessScopeV2",
	"v2.DeleteFleetAccessScopeV2",
}

type fleetAccessScopesAPI interface {
	CreateFleetAccessScopeV2(context.Context, datadogV2.FleetAccessScopeCreateRequest) (datadogV2.FleetAccessScopeResponse, *http.Response, error)
	DeleteFleetAccessScopeV2(context.Context, uuid.UUID) (*http.Response, error)
	GetFleetAccessScopeV2(context.Context, uuid.UUID) (datadogV2.FleetAccessScopeResponse, *http.Response, error)
	ListFleetAccessScopesV2(context.Context, ...datadogV2.ListFleetAccessScopesV2OptionalParameters) (datadogV2.FleetAccessScopesResponse, *http.Response, error)
	UpdateFleetAccessScopeV2(context.Context, uuid.UUID, datadogV2.FleetAccessScopeUpdateRequest) (datadogV2.FleetAccessScopeResponse, *http.Response, error)
}

type fleetAccessScopeFeaturesModel struct {
	Upgrade   types.Bool `tfsdk:"upgrade"`
	Configure types.Bool `tfsdk:"configure"`
}

type fleetAccessScopeResourceModel struct {
	ID          types.String                   `tfsdk:"id"`
	Description types.String                   `tfsdk:"description"`
	Query       types.String                   `tfsdk:"query"`
	Features    *fleetAccessScopeFeaturesModel `tfsdk:"features"`
}

type fleetAccessScopeDataSourceModel struct {
	ID          types.String                   `tfsdk:"id"`
	Description types.String                   `tfsdk:"description"`
	Query       types.String                   `tfsdk:"query"`
	Features    *fleetAccessScopeFeaturesModel `tfsdk:"features"`
	CreatedAt   types.String                   `tfsdk:"created_at"`
	CreatedBy   types.String                   `tfsdk:"created_by"`
	UpdatedAt   types.String                   `tfsdk:"updated_at"`
	UpdatedBy   types.String                   `tfsdk:"updated_by"`
}

// fleetAccessScopeDescriptionValidator mirrors the server: it trims the description and
// rejects control characters. Rejecting surrounding whitespace at plan time avoids an
// inconsistent result when the server stores the trimmed value.
type fleetAccessScopeDescriptionValidator struct{}

func (v fleetAccessScopeDescriptionValidator) Description(_ context.Context) string {
	return "value must not be blank, have leading or trailing whitespace, or contain control characters"
}

func (v fleetAccessScopeDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetAccessScopeDescriptionValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	value := request.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		response.Diagnostics.AddAttributeError(request.Path, "Invalid access scope description", "The description must not be blank.")
	case strings.TrimSpace(value) != value:
		response.Diagnostics.AddAttributeError(request.Path, "Invalid access scope description", "The description must not have leading or trailing whitespace.")
	case strings.IndexFunc(value, unicode.IsControl) >= 0:
		response.Diagnostics.AddAttributeError(request.Path, "Invalid access scope description", "The description must not contain control characters.")
	}
}

type fleetAccessScopeQueryValidator struct{}

func (v fleetAccessScopeQueryValidator) Description(_ context.Context) string {
	return "value must not contain NUL characters"
}

func (v fleetAccessScopeQueryValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetAccessScopeQueryValidator) ValidateString(_ context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	if strings.ContainsRune(request.ConfigValue.ValueString(), 0) {
		response.Diagnostics.AddAttributeError(request.Path, "Invalid access scope query", "The query must not contain NUL characters.")
	}
}

// fleetAccessScopeFeaturesValidator requires at least one deployment type, as the API does.
type fleetAccessScopeFeaturesValidator struct{}

func (v fleetAccessScopeFeaturesValidator) Description(_ context.Context) string {
	return "at least one of `upgrade` or `configure` must be true"
}

func (v fleetAccessScopeFeaturesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v fleetAccessScopeFeaturesValidator) ValidateObject(ctx context.Context, request validator.ObjectRequest, response *validator.ObjectResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}
	attrs := request.ConfigValue.Attributes()
	sawUnknown := false
	for _, name := range []string{"upgrade", "configure"} {
		value, ok := attrs[name].(types.Bool)
		if !ok {
			continue
		}
		if value.IsUnknown() {
			sawUnknown = true
			continue
		}
		if value.ValueBool() {
			return
		}
	}
	if sawUnknown {
		return
	}
	response.Diagnostics.AddAttributeError(request.Path, "Invalid access scope features", "At least one of `upgrade` or `configure` must be true.")
}

func parseFleetAccessScopeID(id string) (uuid.UUID, diag.Diagnostics) {
	var diags diag.Diagnostics
	parsed, err := uuid.Parse(id)
	if err != nil {
		diags.AddError("Invalid Fleet Automation access scope ID", fmt.Sprintf("Access scope ID %q is not a valid UUID: %v", id, err))
	}
	return parsed, diags
}

func fleetAccessScopeFeaturesFromModel(model *fleetAccessScopeFeaturesModel) datadogV2.FleetAccessScopeFeatures {
	features := datadogV2.FleetAccessScopeFeatures{}
	if model == nil {
		return features
	}
	if !model.Upgrade.IsNull() && !model.Upgrade.IsUnknown() {
		features.SetUpgrade(model.Upgrade.ValueBool())
	}
	if !model.Configure.IsNull() && !model.Configure.IsUnknown() {
		features.SetConfigure(model.Configure.ValueBool())
	}
	return features
}

func fleetAccessScopeFeaturesToModel(features datadogV2.FleetAccessScopeFeatures) *fleetAccessScopeFeaturesModel {
	return &fleetAccessScopeFeaturesModel{
		Upgrade:   types.BoolValue(features.GetUpgrade()),
		Configure: types.BoolValue(features.GetConfigure()),
	}
}

func buildFleetAccessScopeCreateRequest(model *fleetAccessScopeResourceModel) datadogV2.FleetAccessScopeCreateRequest {
	attributes := datadogV2.NewFleetAccessScopeCreateAttributes(model.Description.ValueString(), fleetAccessScopeFeaturesFromModel(model.Features))
	attributes.SetQuery(model.Query.ValueString())
	return *datadogV2.NewFleetAccessScopeCreateRequest(*datadogV2.NewFleetAccessScopeCreateData(*attributes, datadogV2.FLEETACCESSSCOPETYPE_ACCESS_SCOPE))
}

// buildFleetAccessScopeUpdateRequest sends every managed attribute even though the API
// is a partial update, so the result never depends on what the server already holds.
func buildFleetAccessScopeUpdateRequest(id uuid.UUID, model *fleetAccessScopeResourceModel) datadogV2.FleetAccessScopeUpdateRequest {
	attributes := datadogV2.FleetAccessScopeUpdateAttributes{}
	attributes.SetDescription(model.Description.ValueString())
	attributes.SetQuery(model.Query.ValueString())
	attributes.SetFeatures(fleetAccessScopeFeaturesFromModel(model.Features))
	data := datadogV2.NewFleetAccessScopeUpdateData(attributes, datadogV2.FLEETACCESSSCOPETYPE_ACCESS_SCOPE)
	data.SetId(id)
	return *datadogV2.NewFleetAccessScopeUpdateRequest(*data)
}

func updateFleetAccessScopeResourceModel(model *fleetAccessScopeResourceModel, scope datadogV2.FleetAccessScope) {
	attributes := scope.GetAttributes()
	model.ID = types.StringValue(scope.GetId().String())
	model.Description = types.StringValue(attributes.GetDescription())
	model.Query = types.StringValue(attributes.GetQuery())
	model.Features = fleetAccessScopeFeaturesToModel(attributes.GetFeatures())
}

func fleetAccessScopeDataSourceModelFromAPI(scope datadogV2.FleetAccessScope) fleetAccessScopeDataSourceModel {
	attributes := scope.GetAttributes()
	return fleetAccessScopeDataSourceModel{
		ID:          types.StringValue(scope.GetId().String()),
		Description: types.StringValue(attributes.GetDescription()),
		Query:       types.StringValue(attributes.GetQuery()),
		Features:    fleetAccessScopeFeaturesToModel(attributes.GetFeatures()),
		CreatedAt:   types.StringValue(attributes.GetCreatedAt().UTC().Format(time.RFC3339)),
		CreatedBy:   types.StringValue(attributes.GetCreatedBy()),
		UpdatedAt:   types.StringValue(attributes.GetUpdatedAt().UTC().Format(time.RFC3339)),
		UpdatedBy:   types.StringValue(attributes.GetUpdatedBy()),
	}
}

// listAllFleetAccessScopes walks every page: the endpoint returns 10 scopes per page by default.
func listAllFleetAccessScopes(ctx context.Context, api fleetAccessScopesAPI) ([]datadogV2.FleetAccessScope, int64, *http.Response, error) {
	var scopes []datadogV2.FleetAccessScope
	var totalCount int64
	for page := int64(0); ; page++ {
		params := datadogV2.NewListFleetAccessScopesV2OptionalParameters().WithPageNumber(page).WithPageSize(fleetAccessScopesPageSize)
		response, httpResponse, err := api.ListFleetAccessScopesV2(ctx, *params)
		if err != nil {
			return nil, 0, httpResponse, err
		}
		data := response.GetData()
		scopes = append(scopes, data...)
		meta := response.GetMeta()
		pageMeta := meta.GetPage()
		totalCount = pageMeta.GetTotalCount()
		if len(data) == 0 || int64(len(data)) < fleetAccessScopesPageSize || int64(len(scopes)) >= totalCount {
			return scopes, totalCount, httpResponse, nil
		}
	}
}
