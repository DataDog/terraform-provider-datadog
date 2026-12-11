package fwutils

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestUUIDStringValue(t *testing.T) {
	id := uuid.MustParse("550e8400-e29b-41d4-a716-446655440003")
	other := uuid.MustParse("550e8400-e29b-41d4-a716-446655440004")
	for _, tc := range []struct {
		name  string
		prior types.String
		value *uuid.UUID
		want  types.String
	}{
		{"uppercase is preserved", types.StringValue(strings.ToUpper(id.String())), &id, types.StringValue(strings.ToUpper(id.String()))},
		{"equivalent parsed spelling is preserved", types.StringValue("{" + id.String() + "}"), &id, types.StringValue("{" + id.String() + "}")},
		{"different identity is refreshed", types.StringValue(other.String()), &id, types.StringValue(id.String())},
		{"import has no prior spelling", types.StringNull(), &id, types.StringValue(id.String())},
		{"unknown becomes known", types.StringUnknown(), &id, types.StringValue(id.String())},
		{"invalid prior is refreshed", types.StringValue("invalid"), &id, types.StringValue(id.String())},
		{"cleared identity becomes null", types.StringValue(id.String()), nil, types.StringNull()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := UUIDStringValue(tc.prior, tc.value); !got.Equal(tc.want) {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}
