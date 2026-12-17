package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type featureFlagsAPI interface {
	CreateFeatureFlag(context.Context, datadogV2.CreateFeatureFlagRequest, ...datadogV2.CreateFeatureFlagOptionalParameters) (datadogV2.FeatureFlagResponse, *http.Response, error)
	GetFeatureFlag(context.Context, uuid.UUID) (datadogV2.FeatureFlagResponse, *http.Response, error)
	UpdateFeatureFlag(context.Context, uuid.UUID, datadogV2.UpdateFeatureFlagRequest, ...datadogV2.UpdateFeatureFlagOptionalParameters) (datadogV2.FeatureFlagResponse, *http.Response, error)
	ArchiveFeatureFlag(context.Context, uuid.UUID, ...datadogV2.ArchiveFeatureFlagOptionalParameters) (datadogV2.FeatureFlagResponse, *http.Response, error)
}

type featureFlagModel struct {
	ID                  types.String         `tfsdk:"id"`
	Key                 types.String         `tfsdk:"key"`
	Name                types.String         `tfsdk:"name"`
	Description         types.String         `tfsdk:"description"`
	ValueType           types.String         `tfsdk:"value_type"`
	Variants            types.Map            `tfsdk:"variants"`
	DefaultVariantKey   types.String         `tfsdk:"default_variant_key"`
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

// validateFeatureFlag checks the complete definition. Create and update bodies run it at apply time.
func validateFeatureFlag(ctx context.Context, model *featureFlagModel) diag.Diagnostics {
	diags := validateFeatureFlagShape(ctx, model)
	diags.Append(validateFeatureFlagValueType(ctx, model)...)
	return diags
}

// featureFlagKnownVariants decodes the variants once all of them are known. ok is false when they are
// unknown or null, or when an entry is null, which is reported as an error.
func featureFlagKnownVariants(ctx context.Context, model *featureFlagModel) (map[string]featureFlagVariantModel, bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	if model.Variants.IsNull() || model.Variants.IsUnknown() {
		return nil, false, diags
	}
	// Defer the cross-field checks if any nested object is unknown.
	for _, v := range model.Variants.Elements() {
		if v.IsUnknown() {
			return nil, false, diags
		}
		if v.IsNull() {
			diags.AddError("Invalid variant", "Variant entries cannot be null.")
			return nil, false, diags
		}
	}
	variants, d := featureFlagVariants(ctx, model)
	diags.Append(d...)
	return variants, !diags.HasError(), diags
}

// validateFeatureFlagShape checks the parts of the definition that don't depend on value_type.
// ValidateConfig runs only this part: config validation can't tell whether the flag already exists,
// and checking the variants against a value_type the user just changed would hide the plan-time
// error that value_type can't change.
func validateFeatureFlagShape(ctx context.Context, model *featureFlagModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if !model.JSONSchema.IsNull() && !model.JSONSchema.IsUnknown() && !json.Valid([]byte(model.JSONSchema.ValueString())) {
		diags.AddError("Invalid JSON schema", "json_schema must contain valid JSON.")
	}
	variants, ok, d := featureFlagKnownVariants(ctx, model)
	diags.Append(d...)
	if !ok {
		return diags
	}
	if len(variants) == 0 {
		diags.AddError("Missing variants", "At least one variant is required.")
	}
	names := map[string]bool{}
	for key, v := range variants {
		if len(key) == 0 || len(key) > 200 {
			diags.AddError("Invalid variant key", "Variant keys must contain 1–200 UTF-8 bytes.")
		}
		if v.Name.IsUnknown() || v.Name.IsNull() {
			continue
		}
		if v.Name.ValueString() == "" {
			diags.AddError("Empty variant name", fmt.Sprintf("Variant %q must have a nonempty name.", key))
		}
		if len(v.Name.ValueString()) > 200 {
			diags.AddError("Invalid variant name", "Variant names must not exceed 200 UTF-8 bytes.")
		}
		if names[v.Name.ValueString()] {
			diags.AddError("Duplicate variant name", "Variant names must be unique within the flag.")
		}
		names[v.Name.ValueString()] = true
	}
	return diags
}

// validateFeatureFlagValueType checks the definition against its value_type: json_schema only on JSON
// flags, each variant value, and the Boolean variant rules. ModifyPlan runs it after checking that
// value_type didn't change on an existing flag, and the create and update bodies run it again.
func validateFeatureFlagValueType(ctx context.Context, model *featureFlagModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if !model.JSONSchema.IsNull() && !model.JSONSchema.IsUnknown() && !model.ValueType.IsUnknown() && model.ValueType.ValueString() != "JSON" {
		diags.AddError("Invalid JSON schema", "json_schema can only be used with value_type JSON.")
	}
	// validateFeatureFlagShape reports a null entry; don't repeat it.
	variants, ok, _ := featureFlagKnownVariants(ctx, model)
	if !ok {
		return diags
	}
	booleans := map[string]bool{}
	unknownValue := false
	for key, v := range variants {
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

// featureFlagCreateBody builds the create request. default_variant_key is sent only here: the API
// uses it once, to set the default variant of every environment that exists at creation.
func featureFlagCreateBody(ctx context.Context, model *featureFlagModel) (datadogV2.CreateFeatureFlagRequest, diag.Diagnostics) {
	a, diags := featureFlagAttributes(ctx, model)
	diags.Append(validateFeatureFlagDefaultVariantKeyMatch(model)...)
	if key := model.DefaultVariantKey; !key.IsNull() && !key.IsUnknown() {
		// Schema validators don't run at apply time, so a value that was unknown at plan time and
		// resolved to "" would otherwise reach the API, which treats it as unset.
		if key.ValueString() == "" {
			diags.AddAttributeError(path.Root("default_variant_key"), "Empty default variant key", "default_variant_key must match a key in variants; remove it to use the implicit default.")
		} else {
			a.SetDefaultVariantKey(key.ValueString())
		}
	}
	return datadogV2.CreateFeatureFlagRequest{Data: datadogV2.CreateFeatureFlagData{Type: datadogV2.CreateFeatureFlagDataType("feature-flags"), Attributes: a}}, diags
}

// featureFlagUpdateBody builds the Terraform update: the flag update with the complete set of
// variants, which the API applies in one transaction. The API keeps any field the request omits,
// so every definition field is sent: an empty json_schema and empty tags clear them. Availability
// and approval settings left out of the configuration are omitted so the API preserves them.
func featureFlagUpdateBody(ctx context.Context, plan, config *featureFlagModel) (datadogV2.UpdateFeatureFlagRequest, diag.Diagnostics) {
	desired := *plan
	desired.DistributionChannel = config.DistributionChannel
	desired.RequireApproval = config.RequireApproval
	definition, diags := featureFlagAttributes(ctx, &desired)
	a := datadogV2.UpdateFeatureFlagAttributes{}
	a.SetName(definition.Name)
	a.SetDescription(definition.GetDescription())
	a.SetJsonSchema(definition.GetJsonSchema())
	a.SetTags(append([]string{}, definition.Tags...))
	if definition.HasDistributionChannel() {
		a.SetDistributionChannel(definition.GetDistributionChannel())
	}
	if definition.HasRequireApproval() {
		a.SetRequireApproval(definition.GetRequireApproval())
	}
	a.SetVariants(definition.Variants)
	return datadogV2.UpdateFeatureFlagRequest{Data: datadogV2.UpdateFeatureFlagData{Type: datadogV2.UpdateFeatureFlagDataType("feature-flags"), Attributes: a}}, diags
}

// featureFlagAttributes builds the complete flag definition shared by create and update. Omitted
// tags and json_schema clear them; omitted availability and approval settings use the server
// default on create and are preserved on update. Ownership is not sent: the API marks flags that
// Terraform creates or updates as Terraform-managed.
func featureFlagAttributes(ctx context.Context, model *featureFlagModel) (datadogV2.CreateFeatureFlagAttributes, diag.Diagnostics) {
	diags := validateFeatureFlag(ctx, model)
	variants, vd := featureFlagVariants(ctx, model)
	diags.Append(vd...)
	a := datadogV2.CreateFeatureFlagAttributes{Key: model.Key.ValueString(), Name: model.Name.ValueString(), ValueType: datadogV2.ValueType(model.ValueType.ValueString())}
	a.SetDescription(model.Description.ValueString())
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
		a.Variants = append(a.Variants, datadogV2.CreateVariant{Key: k, Name: v.Name.ValueString(), Value: wire})
	}
	return a, diags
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
		next.JSONSchema = featureFlagKeepJSONSchemaText(model.JSONSchema, jsontypes.NewNormalizedValue(*a.JsonSchema.Get()))
	}
	var priorVariants map[string]featureFlagVariantModel
	if !model.Variants.IsNull() && !model.Variants.IsUnknown() {
		if d := model.Variants.ElementsAs(ctx, &priorVariants, false); d.HasError() {
			priorVariants = nil
		}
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
		wire, err := featureFlagWireValue(string(a.ValueType), encoded)
		if err != nil {
			diags.AddError("Invalid variant response", fmt.Sprintf("Variant %q has a value inconsistent with its flag type.", v.Key))
			return diags
		}
		value := jsontypes.NewNormalizedValue(encoded)
		if prev, ok := priorVariants[v.Key]; ok && a.ValueType == "INTEGER" {
			// JSON normalization distinguishes -0 from 0. Compare canonical int64
			// values so Terraform keeps the exact planned or prior text for either.
			if priorWire, err := featureFlagWireValue("INTEGER", prev.Value.ValueString()); err == nil && priorWire == wire {
				value = prev.Value
			}
		} else if ok {
			value = featureFlagKeepJSONText(prev.Value, value)
		}
		variants[v.Key] = featureFlagVariantModel{ID: types.StringValue(v.Id.String()), Name: types.StringValue(v.Name), Value: value}
	}
	next.Variants, d = types.MapValueFrom(ctx, featureFlagVariantType, variants)
	diags.Append(d...)
	if !diags.HasError() {
		*model = next
	}
	return diags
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
			return fmt.Errorf("the API returned an approval request instead of applying the change; approve, reject or delete the request in Datadog before you apply again, and grant the feature_flag_approvals_override permission to the account Terraform uses so that its changes skip approval")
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

// featureFlagKeepJSONText keeps the known text when the API returns the same JSON formatted
// differently (reordered keys or whitespace). The framework applies this semantic equality itself
// only to successful operations, so without it a refresh after a failed update would store the
// API's text and the next plan would show a whitespace-only diff.
func featureFlagKeepJSONText(known, observed jsontypes.Normalized) jsontypes.Normalized {
	if !known.IsNull() && !known.IsUnknown() && featureFlagJSONEqual(known, observed) {
		return known
	}
	return observed
}

// featureFlagKeepJSONSchemaText keeps the known schema text when the API returns the same JSON
// document with different formatting or number spelling. Datadog stores json_schema as Postgres
// JSONB, which reorders keys, adds spaces, and normalizes numbers (for example, 1e3 to 1000 and
// -0 to 0).
func featureFlagKeepJSONSchemaText(known, observed jsontypes.Normalized) jsontypes.Normalized {
	if !known.IsNull() && !known.IsUnknown() && featureFlagJSONSchemaEqual(known, observed) {
		return known
	}
	return observed
}

func featureFlagJSONSchemaEqual(a, b jsontypes.Normalized) bool {
	if a.IsNull() || b.IsNull() || a.IsUnknown() || b.IsUnknown() {
		return a.Equal(b)
	}
	va, ok := featureFlagDecodeJSON(a.ValueString())
	if !ok {
		return false
	}
	vb, ok := featureFlagDecodeJSON(b.ValueString())
	if !ok {
		return false
	}
	return featureFlagJSONValuesEqual(va, vb)
}

func featureFlagDecodeJSON(raw string) (any, bool) {
	if !json.Valid([]byte(raw)) {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, false
	}
	return value, true
}

func featureFlagJSONValuesEqual(a, b any) bool {
	switch va := a.(type) {
	case nil:
		return b == nil
	case bool:
		vb, ok := b.(bool)
		return ok && va == vb
	case string:
		vb, ok := b.(string)
		return ok && va == vb
	case json.Number:
		vb, ok := b.(json.Number)
		if !ok {
			return false
		}
		ca, oka := featureFlagCanonicalJSONNumber(string(va))
		cb, okb := featureFlagCanonicalJSONNumber(string(vb))
		return oka && okb && ca == cb
	case []any:
		vb, ok := b.([]any)
		if !ok || len(va) != len(vb) {
			return false
		}
		for i := range va {
			if !featureFlagJSONValuesEqual(va[i], vb[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		vb, ok := b.(map[string]any)
		if !ok || len(va) != len(vb) {
			return false
		}
		for k, ea := range va {
			eb, exists := vb[k]
			if !exists || !featureFlagJSONValuesEqual(ea, eb) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// featureFlagCanonicalJSONNumber returns a unique exact representation of a valid JSON number
// (for example, "1e3", "1000", and "1000.0" all canonicalize to the same string; "-0" and "0"
// both canonicalize to "0") without float64 rounding or expanding large exponents.
func featureFlagCanonicalJSONNumber(s string) (string, bool) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	mantissa := s
	exp := new(big.Int)
	if idx := strings.IndexAny(s, "eE"); idx >= 0 {
		mantissa = s[:idx]
		if _, ok := exp.SetString(s[idx+1:], 10); !ok {
			return "", false
		}
	}
	intPart, fracPart, hasDot := strings.Cut(mantissa, ".")
	if hasDot {
		exp.Sub(exp, big.NewInt(int64(len(fracPart))))
	}
	digits := strings.TrimLeft(intPart+fracPart, "0")
	if digits == "" {
		return "0", true
	}
	trimmed := strings.TrimRight(digits, "0")
	if trailing := len(digits) - len(trimmed); trailing > 0 {
		exp.Add(exp, big.NewInt(int64(trailing)))
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return sign + trimmed + "e" + exp.String(), true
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
