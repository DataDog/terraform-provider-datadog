package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIntegrationAwsAccountCcmConfigRequestIncludesTerraformSetupMethod(t *testing.T) {
	r := &integrationAwsAccountCcmConfigResource{}

	req, diags := r.buildIntegrationAwsAccountCcmConfigRequestBody(
		context.Background(),
		&integrationAwsAccountCcmConfigModel{},
		true,
	)
	if diags.HasError() {
		t.Fatalf("building request returned diagnostics: %v", diags)
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshaling request: %v", err)
	}

	var payload struct {
		Meta map[string]string `json:"meta"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshaling request: %v", err)
	}
	if got := payload.Meta["setup_method"]; got != "terraform" {
		t.Fatalf("expected setup method %q, got %q in %s", "terraform", got, body)
	}
}

func TestIntegrationAwsAccountCcmConfigRequestMigrateFromCloudAccountId(t *testing.T) {
	tests := []struct {
		name     string
		value    types.Int64
		isCreate bool
		want     *float64
	}{
		{name: "create sends the legacy CUR cloud account", value: types.Int64Value(14589), isCreate: true, want: float64Ptr(14589)},
		{name: "update never starts a migration", value: types.Int64Value(14589), isCreate: false},
		{name: "create without the attribute is a plain setup", value: types.Int64Null(), isCreate: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &integrationAwsAccountCcmConfigResource{}
			req, diags := r.buildIntegrationAwsAccountCcmConfigRequestBody(
				context.Background(),
				&integrationAwsAccountCcmConfigModel{MigrateFromCloudAccountId: tt.value},
				tt.isCreate,
			)
			if diags.HasError() {
				t.Fatalf("building request returned diagnostics: %v", diags)
			}

			body, err := json.Marshal(req)
			if err != nil {
				t.Fatalf("marshaling request: %v", err)
			}
			var payload struct {
				Meta map[string]interface{} `json:"meta"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatalf("unmarshaling request: %v", err)
			}

			got, ok := payload.Meta["migrate_from_cloud_account_id"]
			if tt.want == nil {
				if ok {
					t.Fatalf("expected no migrate_from_cloud_account_id, got %v in %s", got, body)
				}
				return
			}
			if got != *tt.want {
				t.Fatalf("expected migrate_from_cloud_account_id %v, got %v in %s", *tt.want, got, body)
			}
			if payload.Meta["setup_method"] != "terraform" {
				t.Fatalf("expected setup method terraform in %s", body)
			}
		})
	}
}

func float64Ptr(v float64) *float64 {
	return &v
}
