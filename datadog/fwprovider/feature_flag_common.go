package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type featureFlagsAPI interface {
	CreateFeatureFlag(context.Context, datadogV2.CreateFeatureFlagRequest, ...datadogV2.CreateFeatureFlagOptionalParameters) (datadogV2.FeatureFlagResponse, *http.Response, error)
	GetFeatureFlag(context.Context, uuid.UUID) (datadogV2.FeatureFlagResponse, *http.Response, error)
	UpdateFeatureFlag(context.Context, uuid.UUID, datadogV2.UpdateFeatureFlagRequest, ...datadogV2.UpdateFeatureFlagOptionalParameters) (datadogV2.FeatureFlagResponse, *http.Response, error)
	ArchiveFeatureFlag(context.Context, uuid.UUID, ...datadogV2.ArchiveFeatureFlagOptionalParameters) (datadogV2.FeatureFlagResponse, *http.Response, error)
	CreateVariantForFeatureFlag(context.Context, uuid.UUID, datadogV2.CreateVariantRequest, ...datadogV2.CreateVariantForFeatureFlagOptionalParameters) (datadogV2.VariantResponse, *http.Response, error)
	UpdateVariantForFeatureFlag(context.Context, uuid.UUID, uuid.UUID, datadogV2.UpdateVariantRequest, ...datadogV2.UpdateVariantForFeatureFlagOptionalParameters) (*http.Response, error)
	DeleteVariantFromFeatureFlag(context.Context, uuid.UUID, uuid.UUID, ...datadogV2.DeleteVariantFromFeatureFlagOptionalParameters) (*http.Response, error)
}

type featureFlagModel struct {
	ID                  types.String         `tfsdk:"id"`
	Key                 types.String         `tfsdk:"key"`
	Name                types.String         `tfsdk:"name"`
	Description         types.String         `tfsdk:"description"`
	ValueType           types.String         `tfsdk:"value_type"`
	Variants            types.Map            `tfsdk:"variants"`
	JSONSchema          jsontypes.Normalized `tfsdk:"json_schema"`
	Tags                types.Set            `tfsdk:"tags"`
	DistributionChannel types.String         `tfsdk:"distribution_channel"`
	RequireApproval     types.Bool           `tfsdk:"require_approval"`
	TerraformManaged    types.Bool           `tfsdk:"terraform_managed"`
	Archived            types.Bool           `tfsdk:"archived"`
}

type featureFlagVariantModel struct {
	ID    types.String         `tfsdk:"id"`
	Name  types.String         `tfsdk:"name"`
	Value jsontypes.Normalized `tfsdk:"value"`
}

var featureFlagVariantType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"id": types.StringType, "name": types.StringType, "value": jsontypes.NormalizedType{},
}}

// Values remain strings on the wire. Use json.Number so INTEGER never passes
// through float64 (and loses precision above 2^53).
func featureFlagWireValue(valueType, encoded string) (string, error) {
	if !json.Valid([]byte(encoded)) {
		return "", fmt.Errorf("value must be valid JSON, for example jsonencode(\"control\")")
	}
	decoder := json.NewDecoder(strings.NewReader(encoded))
	decoder.UseNumber()
	var value interface{}
	if err := decoder.Decode(&value); err != nil {
		return "", fmt.Errorf("invalid JSON value")
	}
	switch valueType {
	case "STRING":
		if v, ok := value.(string); ok {
			return v, nil
		}
	case "BOOLEAN":
		if v, ok := value.(bool); ok {
			return strconv.FormatBool(v), nil
		}
	case "INTEGER":
		if v, ok := value.(json.Number); ok {
			if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
				return strconv.FormatInt(n, 10), nil
			}
		}
	case "NUMERIC":
		if v, ok := value.(json.Number); ok {
			if n, err := strconv.ParseFloat(string(v), 64); err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) {
				return string(v), nil
			}
		}
	case "JSON":
		if _, ok := value.(map[string]interface{}); ok {
			return strings.TrimSpace(encoded), nil
		}
	}
	return "", fmt.Errorf("value must match %s (INTEGER: signed int64; NUMERIC: finite float64; JSON: top-level object)", valueType)
}

func featureFlagVariants(ctx context.Context, model *featureFlagModel) (map[string]featureFlagVariantModel, diag.Diagnostics) {
	var variants map[string]featureFlagVariantModel
	diags := model.Variants.ElementsAs(ctx, &variants, false)
	return variants, diags
}

func validateFeatureFlag(ctx context.Context, model *featureFlagModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if !model.JSONSchema.IsNull() && !model.JSONSchema.IsUnknown() {
		if !model.ValueType.IsUnknown() && model.ValueType.ValueString() != "JSON" {
			diags.AddError("Invalid JSON schema", "json_schema can only be used with value_type JSON.")
		}
		if !json.Valid([]byte(model.JSONSchema.ValueString())) {
			diags.AddError("Invalid JSON schema", "json_schema must contain valid JSON.")
		}
	}
	if model.Variants.IsNull() || model.Variants.IsUnknown() {
		return diags
	}
	// Defer the cross-field check if any nested object is unknown.
	for _, v := range model.Variants.Elements() {
		if v.IsUnknown() {
			return diags
		}
		if v.IsNull() {
			diags.AddError("Invalid variant", "Variant entries cannot be null.")
			return diags
		}
	}
	variants, vd := featureFlagVariants(ctx, model)
	diags.Append(vd...)
	if diags.HasError() {
		return diags
	}
	if len(variants) == 0 {
		diags.AddError("Missing variants", "At least one variant is required.")
	}
	names := map[string]bool{}
	booleans := map[string]bool{}
	unknownValue := false
	for key, v := range variants {
		if len(key) == 0 || len(key) > 200 {
			diags.AddError("Invalid variant key", "Variant keys must contain 1–200 UTF-8 bytes.")
		}
		if !v.Name.IsUnknown() && !v.Name.IsNull() {
			if len(v.Name.ValueString()) > 200 {
				diags.AddError("Invalid variant name", "Variant names must not exceed 200 UTF-8 bytes.")
			}
			if names[v.Name.ValueString()] {
				diags.AddError("Duplicate variant name", "Variant names must be unique within the flag.")
			}
			names[v.Name.ValueString()] = true
		}
		if model.ValueType.IsUnknown() || v.Value.IsUnknown() || v.Value.IsNull() {
			unknownValue = true
			continue
		}
		wire, err := featureFlagWireValue(model.ValueType.ValueString(), v.Value.ValueString())
		if err != nil {
			diags.AddError("Invalid variant value", fmt.Sprintf("Variant %q: %s", key, err))
			continue
		}
		booleans[wire] = true
	}
	if model.ValueType.ValueString() == "BOOLEAN" && (len(variants) != 2 || (!unknownValue && (!booleans["true"] || !booleans["false"]))) {
		diags.AddError("Invalid Boolean variants", "BOOLEAN flags require exactly two variants: one true and one false.")
	}
	return diags
}

func featureFlagSortedKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func featureFlagCreateBody(ctx context.Context, model *featureFlagModel) (datadogV2.CreateFeatureFlagRequest, diag.Diagnostics) {
	diags := validateFeatureFlag(ctx, model)
	variants, vd := featureFlagVariants(ctx, model)
	diags.Append(vd...)
	a := datadogV2.CreateFeatureFlagAttributes{Key: model.Key.ValueString(), Name: model.Name.ValueString(), ValueType: datadogV2.ValueType(model.ValueType.ValueString())}
	a.SetDescription(model.Description.ValueString())
	a.SetTerraformManaged(true)
	if !model.DistributionChannel.IsNull() && !model.DistributionChannel.IsUnknown() {
		a.SetDistributionChannel(datadogV2.FeatureFlagDistributionChannel(model.DistributionChannel.ValueString()))
	}
	if !model.RequireApproval.IsNull() && !model.RequireApproval.IsUnknown() {
		a.SetRequireApproval(model.RequireApproval.ValueBool())
	}
	diags.Append(model.Tags.ElementsAs(ctx, &a.Tags, false)...)
	if !model.JSONSchema.IsNull() {
		a.SetJsonSchema(model.JSONSchema.ValueString())
	}
	for _, k := range featureFlagSortedKeys(variants) {
		v := variants[k]
		wire, err := featureFlagWireValue(model.ValueType.ValueString(), v.Value.ValueString())
		if err != nil {
			diags.AddError("Invalid variant value", err.Error())
			continue
		}
		if v.Name.ValueString() == "" || wire == "" {
			diags.AddError("Empty new variant", "The POC requires nonempty names and values when creating a variant.")
		}
		a.Variants = append(a.Variants, datadogV2.CreateVariant{Key: k, Name: v.Name.ValueString(), Value: wire})
	}
	return datadogV2.CreateFeatureFlagRequest{Data: datadogV2.CreateFeatureFlagData{Type: datadogV2.CreateFeatureFlagDataType("feature-flags"), Attributes: a}}, diags
}

// Map only definition fields. Environment configurations must never enter the
// Terraform model or be echoed into a metadata update.
func flattenFeatureFlag(ctx context.Context, model *featureFlagModel, flag datadogV2.FeatureFlag) diag.Diagnostics {
	var diags diag.Diagnostics
	if flag.Id == uuid.Nil || flag.UnparsedObject != nil || flag.Attributes.UnparsedObject != nil {
		diags.AddError("Invalid feature flag response", "The API returned an invalid flag definition or no UUID.")
		return diags
	}
	a := flag.Attributes
	next := *model
	next.ID = types.StringValue(flag.Id.String())
	next.Key = types.StringValue(a.Key)
	next.Name = types.StringValue(a.Name)
	next.Description = types.StringValue(a.Description)
	next.ValueType = types.StringValue(string(a.ValueType))
	next.Archived = types.BoolValue(a.ArchivedAt.Get() != nil)
	next.DistributionChannel = types.StringPointerValue(a.DistributionChannel)
	next.RequireApproval = types.BoolPointerValue(a.RequireApproval)
	next.TerraformManaged = types.BoolValue(a.GetTerraformManaged())
	next.JSONSchema = jsontypes.NewNormalizedNull()
	if a.JsonSchema.Get() != nil && *a.JsonSchema.Get() != "" {
		next.JSONSchema = jsontypes.NewNormalizedValue(*a.JsonSchema.Get())
	}
	tags := a.Tags
	if tags == nil {
		tags = []string{}
	}
	var d diag.Diagnostics
	next.Tags, d = types.SetValueFrom(ctx, types.StringType, tags)
	diags.Append(d...)
	variants := map[string]featureFlagVariantModel{}
	for _, v := range a.Variants {
		if v.Id == uuid.Nil || v.UnparsedObject != nil || v.Key == "" {
			diags.AddError("Invalid variant response", "The API returned a variant without a valid UUID/key.")
			return diags
		}
		if _, exists := variants[v.Key]; exists {
			diags.AddError("Duplicate variant key", "The API returned duplicate variant keys.")
			return diags
		}
		encoded := v.Value
		if a.ValueType == datadogV2.ValueType("STRING") {
			b, _ := json.Marshal(v.Value)
			encoded = string(b)
		}
		if _, err := featureFlagWireValue(string(a.ValueType), encoded); err != nil {
			diags.AddError("Invalid variant response", fmt.Sprintf("Variant %q has a value inconsistent with its flag type.", v.Key))
			return diags
		}
		variants[v.Key] = featureFlagVariantModel{ID: types.StringValue(v.Id.String()), Name: types.StringValue(v.Name), Value: jsontypes.NewNormalizedValue(encoded)}
	}
	next.Variants, d = types.MapValueFrom(ctx, featureFlagVariantType, variants)
	diags.Append(d...)
	if !diags.HasError() {
		*model = next
	}
	return diags
}

func featureFlagUpdateBody(ctx context.Context, prior, plan *featureFlagModel) (datadogV2.UpdateFeatureFlagRequest, bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	a := datadogV2.UpdateFeatureFlagAttributes{}
	changed := false
	if !prior.TerraformManaged.ValueBool() {
		a.SetTerraformManaged(true)
		changed = true
	}
	if !prior.Name.Equal(plan.Name) {
		a.SetName(plan.Name.ValueString())
		changed = true
	}
	if !plan.DistributionChannel.IsNull() && !plan.DistributionChannel.IsUnknown() && !prior.DistributionChannel.Equal(plan.DistributionChannel) {
		a.SetDistributionChannel(datadogV2.FeatureFlagDistributionChannel(plan.DistributionChannel.ValueString()))
		changed = true
	}
	if !plan.RequireApproval.IsNull() && !plan.RequireApproval.IsUnknown() && !prior.RequireApproval.Equal(plan.RequireApproval) {
		a.SetRequireApproval(plan.RequireApproval.ValueBool())
		changed = true
	}
	if !prior.Description.Equal(plan.Description) {
		a.SetDescription(plan.Description.ValueString())
		changed = true
	}
	if !prior.Tags.Equal(plan.Tags) {
		tags := []string{}
		diags.Append(plan.Tags.ElementsAs(ctx, &tags, false)...)
		a.SetTags(tags)
		changed = true
	}
	if !featureFlagJSONEqual(prior.JSONSchema, plan.JSONSchema) {
		a.SetJsonSchema(plan.JSONSchema.ValueString())
		changed = true
	}
	return datadogV2.UpdateFeatureFlagRequest{Data: datadogV2.UpdateFeatureFlagData{Type: datadogV2.UpdateFeatureFlagDataType("feature-flags"), Attributes: a}}, changed, diags
}

// Check status before err: the pinned SDK can fail to decode an undocumented
// suggestion body, and the useful diagnostic is that approval bypass failed.
func featureFlagMutationError(response *http.Response, err error, allowed ...int) error {
	if response != nil {
		for _, status := range allowed {
			if response.StatusCode == status {
				return err
			}
		}
		if response.StatusCode == http.StatusCreated || response.StatusCode == http.StatusAccepted {
			return fmt.Errorf("the API returned an approval suggestion instead of applying the change; configure feature_flag_approvals_override for Terraform and resolve the API approval-bypass contract")
		}
		if err == nil {
			return fmt.Errorf("unexpected API status %d", response.StatusCode)
		}
	}
	if err != nil {
		return err
	}
	if response == nil {
		return fmt.Errorf("the API returned no HTTP response")
	}
	return nil
}

// Use the custom type's semantic equality for JSON formatting changes while
// retaining its exact-number decoding (large INTEGER values must not round).
func featureFlagJSONEqual(a, b jsontypes.Normalized) bool {
	if a.IsNull() || b.IsNull() || a.IsUnknown() || b.IsUnknown() {
		return a.Equal(b)
	}
	equal, diags := a.StringSemanticEquals(context.Background(), b)
	return !diags.HasError() && equal
}
