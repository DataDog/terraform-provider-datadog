package fwutils

import (
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// UUIDStringValue preserves a configured UUID's spelling when the API returns
// the same identity in its canonical form. Terraform requires known planned
// strings to remain unchanged after apply, including their letter case.
func UUIDStringValue(prior types.String, value *uuid.UUID) types.String {
	if value == nil {
		return types.StringNull()
	}
	if !prior.IsNull() && !prior.IsUnknown() {
		if parsed, err := uuid.Parse(prior.ValueString()); err == nil && parsed == *value {
			return prior
		}
	}
	return types.StringValue(value.String())
}
