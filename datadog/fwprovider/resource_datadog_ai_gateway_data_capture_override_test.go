package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestBuildAiGatewayDataCaptureMetadata(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name       string
		configured types.Set
		want       string
	}{
		// The API keeps omitted items, so an unset metadata_capture must not be sent.
		{"unset items are omitted", types.SetNull(types.StringType), "null"},
		{"an empty set is sent to clear the items", types.SetValueMust(types.StringType, []attr.Value{}), "[]"},
		{"configured items are sent", types.SetValueMust(types.StringType, []attr.Value{types.StringValue("tool_usage")}), `["tool_usage"]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metadata, diags := buildAiGatewayDataCaptureMetadata(ctx, tt.configured)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			got, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAiGatewayDataCaptureScopeEqual(t *testing.T) {
	const teamID = "55555555-5555-5555-5555-555555555555"
	tags := types.MapValueMust(types.StringType, map[string]attr.Value{"ml_app": types.StringValue("coding")})
	model := func(teamID types.String, tags types.Map) *aiGatewayDataCaptureOverrideModel {
		return &aiGatewayDataCaptureOverrideModel{TeamID: teamID, UserID: types.StringNull(), Tags: tags}
	}

	tests := []struct {
		name string
		a, b *aiGatewayDataCaptureOverrideModel
		want bool
	}{
		{"same scope", model(types.StringValue(teamID), tags), model(types.StringValue(teamID), tags), true},
		{"UUID spelling doesn't count as a change", model(types.StringValue("55555555-5555-5555-5555-55555555555A"), tags), model(types.StringValue("55555555-5555-5555-5555-55555555555a"), tags), true},
		{"removed team", model(types.StringNull(), tags), model(types.StringValue(teamID), tags), false},
		{"changed tags", model(types.StringValue(teamID), types.MapNull(types.StringType)), model(types.StringValue(teamID), tags), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := aiGatewayDataCaptureScopeEqual(tt.a, tt.b); got != tt.want {
				t.Errorf("got %t, want %t", got, tt.want)
			}
		})
	}
}

func TestFindAiGatewayDataCaptureOverride(t *testing.T) {
	const managedID = "11111111-1111-1111-1111-111111111111"
	const otherID = "22222222-2222-2222-2222-222222222222"
	override := func(id, items string) string {
		return fmt.Sprintf(`{"id": %s, "name": "o", "mode": "metadata_only", "metadata_capture": [%s], "scope": {}, "scope_restricted": false,
			"revision": 3, "created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-01T00:00:00Z"}`, id, items)
	}
	configuration := func(defaultMode, defaultItems string, overrides ...string) string {
		return fmt.Sprintf(`{"data": {"id": "organization", "type": "data-capture-configurations", "attributes": {
			"configuration_revision": "rev-1", "default_mode": %q, "default_metadata_capture": [%s], "overrides": [%s]}}}`,
			defaultMode, defaultItems, strings.Join(overrides, ","))
	}
	known, unknown := `"tool_usage"`, `"tool_usage", "a_newer_item"`
	quoted := func(id string) string { return `"` + id + `"` }

	tests := []struct {
		name      string
		body      string
		wantFound bool
		wantErr   string
	}{
		{"finds the override", configuration("metadata_only", known, override(quoted(otherID), known), override(quoted(managedID), known)), true, ""},
		{"ignores unknown items in another override", configuration("metadata_only", known, override(quoted(otherID), unknown), override(quoted(managedID), known)), true, ""},
		{"ignores unknown items in the organization default", configuration("metadata_only", unknown, override(quoted(managedID), known)), true, ""},
		{"reports a missing override", configuration("metadata_only", known, override(quoted(otherID), unknown)), false, ""},
		{"rejects unknown items in this override", configuration("metadata_only", known, override(quoted(managedID), unknown)), false, "a_newer_item"},
		{"rejects an override that can't be decoded", configuration("metadata_only", known, override("5", known), override(quoted(managedID), known)), false, "unparsed"},
		{"rejects a configuration that can't be decoded", configuration("a_newer_mode", known, override(quoted(managedID), known)), false, "unparsed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resp datadogV2.AiGatewayCaptureConfigurationResponse
			if err := json.Unmarshal([]byte(tt.body), &resp); err != nil {
				t.Fatal(err)
			}
			revision, found, err := findAiGatewayDataCaptureOverride(resp, uuid.MustParse(managedID))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if revision != "rev-1" {
				t.Errorf("revision = %q, want rev-1", revision)
			}
			if (found != nil) != tt.wantFound {
				t.Fatalf("found = %v, want found = %t", found, tt.wantFound)
			}
			if found != nil && found.GetId().String() != managedID {
				t.Errorf("found override %s, want %s", found.GetId(), managedID)
			}
		})
	}
}
