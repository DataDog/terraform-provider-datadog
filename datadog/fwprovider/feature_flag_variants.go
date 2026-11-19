package fwprovider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type featureFlagVariantOperation struct {
	kind  string
	key   string
	id    uuid.UUID
	name  string
	value string
}

// Identity edits must never silently archive the original flag through replacement.
func validateFeatureFlagIdentity(prior, plan *featureFlagModel) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, field := range []struct {
		name, label string
		old, next   types.String
	}{
		{"key", "key", prior.Key, plan.Key},
		{"value_type", "value type", prior.ValueType, plan.ValueType},
	} {
		if field.old.IsNull() || field.old.IsUnknown() || field.next.IsNull() || field.next.IsUnknown() || field.old.Equal(field.next) {
			continue
		}
		diags.AddAttributeError(path.Root(field.name), "Feature flag "+field.label+" cannot be changed",
			fmt.Sprintf("This flag already exists with %s %q; changing it to %q is not supported. Restore the original %s to update this flag. To create a new flag while keeping this one, declare a separate datadog_feature_flag resource with a different key and keep the existing resource in your configuration. No replacement or archival will be performed for this edit.", field.name, field.old.ValueString(), field.next.ValueString(), field.name))
	}
	return diags
}

func validateFeatureFlagTransition(prior, plan *featureFlagModel, old, desired map[string]featureFlagVariantModel) diag.Diagnostics {
	diags := validateFeatureFlagIdentity(prior, plan)
	if diags.HasError() {
		return diags
	}
	valuesChanged := len(old) != len(desired)
	for k, v := range desired {
		prev, exists := old[k]
		if !exists || !featureFlagJSONEqual(prev.Value, v.Value) {
			valuesChanged = true
		}
		wire, err := featureFlagWireValue(plan.ValueType.ValueString(), v.Value.ValueString())
		if err != nil {
			diags.AddError("Invalid variant value", fmt.Sprintf("Variant %q: %s", k, err))
			continue
		}
		if (!exists || prev.Name.ValueString() != v.Name.ValueString()) && v.Name.ValueString() == "" {
			diags.AddError("Cannot clear variant name", "New names must be nonempty; the API interprets an empty update as preserving the previous name.")
		}
		if (!exists || !featureFlagJSONEqual(prev.Value, v.Value)) && wire == "" {
			diags.AddError("Cannot clear variant value", "New STRING values must be nonempty; the API interprets an empty update as preserving the previous value.")
		}
	}
	if prior.ValueType.ValueString() == "BOOLEAN" && valuesChanged {
		diags.AddError("Cannot change Boolean variants", "Boolean variant keys and values cannot change in place. Only names may change.")
	}
	if valuesChanged && !featureFlagJSONEqual(prior.JSONSchema, plan.JSONSchema) {
		diags.AddError("Separate schema and value changes", "This POC requires JSON schema and variant-value changes in separate applies. Use a schema compatible with both old and new values during the transition.")
	}
	return diags
}

func planFeatureFlagVariants(ctx context.Context, prior, plan *featureFlagModel, flag datadogV2.FeatureFlag) ([]featureFlagVariantOperation, diag.Diagnostics) {
	old, diags := featureFlagVariants(ctx, prior)
	desired, ds := featureFlagVariants(ctx, plan)
	diags.Append(ds...)
	if diags.HasError() {
		return nil, diags
	}
	if !prior.Key.Equal(plan.Key) || !prior.ValueType.Equal(plan.ValueType) {
		diags.AddError("Flag identity changed", "Key and value_type require replacement, not an in-place update.")
		return nil, diags
	}
	diags.Append(validateFeatureFlagTransition(prior, plan, old, desired)...)
	if diags.HasError() {
		return nil, diags
	}
	pending := map[string]featureFlagVariantOperation{}
	occupied := map[string]string{}
	for k, v := range old {
		occupied[v.Name.ValueString()] = k
		if _, exists := desired[k]; !exists {
			id, err := uuid.Parse(v.ID.ValueString())
			if err != nil {
				diags.AddError("Invalid variant ID", "The API returned a malformed variant UUID.")
				continue
			}
			for _, env := range flag.Attributes.FeatureFlagEnvironments {
				if env.GetDefaultVariantId() == id.String() || env.GetOverrideVariantId() == id.String() {
					diags.AddError("Variant is in use", fmt.Sprintf("Variant %q is an environment default or override. Select another variant outside this resource before removing it.", k))
				}
			}
			pending[k] = featureFlagVariantOperation{kind: "delete", key: k, id: id, name: v.Name.ValueString()}
		}
	}
	for k, v := range desired {
		prev, exists := old[k]
		if exists && prev.Name.Equal(v.Name) && featureFlagJSONEqual(prev.Value, v.Value) {
			continue
		}
		wire, err := featureFlagWireValue(plan.ValueType.ValueString(), v.Value.ValueString())
		if err != nil {
			diags.AddError("Invalid variant value", err.Error())
			continue
		}
		op := featureFlagVariantOperation{kind: "create", key: k, name: v.Name.ValueString(), value: wire}
		if exists {
			op.kind = "update"
			op.id, err = uuid.Parse(prev.ID.ValueString())
			if err != nil {
				diags.AddError("Invalid variant ID", "The API returned a malformed variant UUID.")
			}
		}
		pending[k] = op
	}
	if diags.HasError() {
		return nil, diags
	}
	// Simulate the complete sequence before the first write. Existing names must
	// be vacated before re-use; never manufacture transient names to break cycles.
	var operations []featureFlagVariantOperation
	count := len(old)
	for len(pending) > 0 {
		progress := false
		for _, kind := range []string{"create", "update", "delete"} {
			for _, k := range featureFlagSortedKeys(pending) {
				op := pending[k]
				if op.kind != kind {
					continue
				}
				if kind == "delete" {
					if count <= 1 {
						continue
					}
					delete(occupied, op.name)
					count--
				} else {
					if owner, inUse := occupied[op.name]; inUse && owner != k {
						continue
					}
					if kind == "update" {
						delete(occupied, old[k].Name.ValueString())
					} else {
						count++
					}
					occupied[op.name] = k
				}
				operations = append(operations, op)
				delete(pending, k)
				progress = true
			}
		}
		if !progress {
			diags.AddError("Unsafe variant transition", "The changes have a name collision or would temporarily remove all variants. Use explicit staged changes with unique names; no API writes were made.")
			return nil, diags
		}
	}
	return operations, diags
}

func (r *featureFlagResource) applyVariantOperation(id uuid.UUID, op featureFlagVariantOperation) (*http.Response, error) {
	switch op.kind {
	case "create":
		_, response, err := r.Api.CreateVariantForFeatureFlag(r.Auth, id, datadogV2.CreateVariantRequest{Data: datadogV2.CreateVariantData{Type: datadogV2.VariantDataType("variants"), Attributes: datadogV2.CreateVariant{Key: op.key, Name: op.name, Value: op.value}}}, *datadogV2.NewCreateVariantForFeatureFlagOptionalParameters().WithCreationSource(datadogV2.FeatureFlagCreationSource("TF")))
		return response, featureFlagMutationError(response, err, http.StatusCreated)
	case "update":
		attributes := datadogV2.UpdateVariantAttributes{}
		attributes.SetName(op.name)
		attributes.SetValue(op.value)
		response, err := r.Api.UpdateVariantForFeatureFlag(r.Auth, id, op.id, datadogV2.UpdateVariantRequest{Data: datadogV2.UpdateVariantData{Type: datadogV2.VariantDataType("variants"), Attributes: attributes}}, *datadogV2.NewUpdateVariantForFeatureFlagOptionalParameters().WithCreationSource(datadogV2.FeatureFlagCreationSource("TF")))
		return response, featureFlagMutationError(response, err, http.StatusOK, http.StatusNoContent)
	case "delete":
		response, err := r.Api.DeleteVariantFromFeatureFlag(r.Auth, id, op.id, *datadogV2.NewDeleteVariantFromFeatureFlagOptionalParameters().WithCreationSource(datadogV2.FeatureFlagCreationSource("TF")))
		return response, featureFlagMutationError(response, err, http.StatusNoContent)
	default:
		return nil, fmt.Errorf("unknown variant operation")
	}
}
