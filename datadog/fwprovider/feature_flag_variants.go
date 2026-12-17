package fwprovider

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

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

// validateFeatureFlagDefaultVariantKeyMatch checks that default_variant_key names a declared variant.
// It runs on config and on create only. After creation the value only records what creation used,
// and it stays in update plans after its line is removed, so checking it there would block deleting
// the variant that was the initial default.
func validateFeatureFlagDefaultVariantKeyMatch(model *featureFlagModel) diag.Diagnostics {
	var diags diag.Diagnostics
	key := model.DefaultVariantKey
	if key.IsNull() || key.IsUnknown() || key.ValueString() == "" || model.Variants.IsNull() || model.Variants.IsUnknown() {
		return diags
	}
	if _, ok := model.Variants.Elements()[key.ValueString()]; !ok {
		diags.AddAttributeError(path.Root("default_variant_key"), "Unknown default variant",
			fmt.Sprintf("default_variant_key %q must match a key in variants.", key.ValueString()))
	}
	return diags
}

// validateFeatureFlagDefaultVariantKey enforces that, after creation, the planned default_variant_key
// equals the prior one: the API uses it only when a flag is created. Removing it from the configuration
// never shows up here as a change, because the Computed value keeps the prior state.
func validateFeatureFlagDefaultVariantKey(prior, plan *featureFlagModel) diag.Diagnostics {
	var diags diag.Diagnostics
	old, next := prior.DefaultVariantKey, plan.DefaultVariantKey
	if next.IsUnknown() || old.Equal(next) {
		return diags
	}
	const guidance = " To change an environment's default variant, change it in Datadog. In a module or for_each shared by several flags, add lifecycle { ignore_changes = [default_variant_key] } so existing flags are left unchanged while new flags still use it. Terraform made no API call, and it never replaces the flag for this attribute."
	if old.IsNull() {
		diags.AddAttributeError(path.Root("default_variant_key"), "Default variant key only applies at creation",
			fmt.Sprintf("This flag already exists (it was imported, or created without default_variant_key), so default_variant_key %q would have no effect: the API uses it only when Terraform creates a flag, to set the default variant of each environment that exists then. Remove it from the configuration.", next.ValueString())+guidance)
		return diags
	}
	target := "null"
	if !next.IsNull() {
		target = fmt.Sprintf("%q", next.ValueString())
	}
	diags.AddAttributeError(path.Root("default_variant_key"), "Default variant key cannot be changed",
		fmt.Sprintf("This flag was created with default_variant_key %q; changing it to %s is not supported, because the API uses it only at creation. Restore %q or remove the attribute; removing it changes nothing.", old.ValueString(), target, old.ValueString())+guidance)
	return diags
}
