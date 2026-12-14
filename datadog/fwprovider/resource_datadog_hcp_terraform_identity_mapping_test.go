package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestHcpTerraformIdentityMappingCreate(t *testing.T) {
	const (
		mappingID         = "6f1c7a52-3d2e-4f8b-9a41-0c5d8e7b2f19"
		accountIdentifier = "service-account@example.com"
		accountHandle     = "12bbdc5c-5966-47e0-8733-285f9e44bcf4"
		accountUUID       = "12bbdc5c-5966-47e0-8733-285f9e44bcf4"
		issuerURL         = "https://app.terraform.io"
		subPattern        = "organization:example-org:project:Default Project:workspace:example-workspace:run_phase:*"
		audience          = "datadog/abcdef12-3456-7890-abcd-ef1234567890"
	)

	tests := []struct {
		name         string
		statusCode   int
		errorBody    string
		wantDetail   string
		responseType string
		getStatus    int
		wantError    bool
		wantGet      bool
	}{
		{
			name:         "succeeds and preserves configured email over normalized handle",
			responseType: "terraform_cloud_auth_config",
			getStatus:    http.StatusOK,
			wantError:    false,
			wantGet:      true,
		},
		{
			name:       "backend validation error with string errors",
			statusCode: http.StatusBadRequest,
			errorBody:  `{"errors":["Invalid sub_pattern"]}`,
			wantDetail: "Invalid sub_pattern",
			wantError:  true,
		},
		{
			name:       "backend validation error with structured errors",
			statusCode: http.StatusBadRequest,
			errorBody:  `{"errors":[{"status":"400","title":"Bad Request","detail":"organization segment cannot be a wildcard","source":{"pointer":"/data/attributes/sub_pattern"}}]}`,
			wantDetail: "organization segment cannot be a wildcard",
			wantError:  true,
		},
		{
			name:       "backend conflict error",
			statusCode: http.StatusConflict,
			errorBody:  `{"errors":["sub pattern already exists"]}`,
			wantDetail: "sub pattern already exists",
			wantError:  true,
		},
		{
			name:       "backend permission denied",
			statusCode: http.StatusForbidden,
			errorBody:  `{"errors":["Caller lacks permissions of target account"]}`,
			wantDetail: "Caller lacks permissions of target account",
			wantError:  true,
		},
		{
			name:         "visibility GET fails",
			responseType: "terraform_cloud_auth_config",
			getStatus:    http.StatusForbidden,
			wantError:    true,
			wantGet:      true,
		},
		{
			name:         "POST response contains an unparsed type",
			responseType: "future_terraform_cloud_auth_config",
			wantError:    true,
			wantGet:      false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			sawGet := false
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				w.Header().Set("Content-Type", "application/json")
				switch {
				case request.Method == http.MethodPost && request.URL.Path == "/api/v2/wif/terraform/persona_mapping":
					if test.errorBody != "" {
						w.WriteHeader(test.statusCode)
						fmt.Fprint(w, test.errorBody)
						return
					}
					w.WriteHeader(http.StatusCreated)
					fmt.Fprintf(w, `{"data":{"id":%q,"type":%q,"attributes":{"account_identifier":%q,"account_uuid":%q,"issuer_url":%q,"sub_pattern":%q,"audience":%q}}}`,
						mappingID, test.responseType, accountHandle, accountUUID, issuerURL, subPattern, audience)
				case request.Method == http.MethodGet && request.URL.Path == "/api/v2/wif/terraform/persona_mapping/"+mappingID:
					sawGet = true
					if test.getStatus == http.StatusOK {
						w.WriteHeader(http.StatusOK)
						fmt.Fprintf(w, `{"data":{"id":%q,"type":%q,"attributes":{"account_identifier":%q,"account_uuid":%q,"issuer_url":%q,"sub_pattern":%q,"audience":%q}}}`,
							mappingID, test.responseType, accountHandle, accountUUID, issuerURL, subPattern, audience)
						return
					}
					w.WriteHeader(test.getStatus)
					fmt.Fprint(w, `{"errors":[{"detail":"visibility failed"}]}`)
				default:
					t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			config := datadog.NewConfiguration()
			config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
			config.OperationServers = nil
			config.HTTPClient = server.Client()
			config.SetUnstableOperationEnabled("v2.CreateTerraformCloudAuthPersonaMapping", true)
			config.SetUnstableOperationEnabled("v2.GetTerraformCloudAuthPersonaMapping", true)
			r := &hcpTerraformIdentityMappingResource{
				Api:  datadogV2.NewCloudAuthenticationApi(datadog.NewAPIClient(config)),
				Auth: context.Background(),
			}

			var schemaResponse resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			planned := hcpTerraformIdentityMappingModel{
				ID:                types.StringUnknown(),
				AccountIdentifier: types.StringValue(accountIdentifier),
				AccountUUID:       types.StringUnknown(),
				Audience:          types.StringUnknown(),
				IssuerURL:         types.StringValue(issuerURL),
				SubPattern:        types.StringValue(subPattern),
			}
			plan := tfsdk.Plan{Schema: schemaResponse.Schema}
			if diags := plan.Set(ctx, &planned); diags.HasError() {
				t.Fatalf("building plan: %v", diags.Errors())
			}

			response := resource.CreateResponse{State: tfsdk.State{Raw: plan.Raw, Schema: schemaResponse.Schema}}
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &response)
			if response.Diagnostics.HasError() != test.wantError {
				t.Fatalf("Create hasError = %t (diags=%v), want %t", response.Diagnostics.HasError(), response.Diagnostics.Errors(), test.wantError)
			}
			if sawGet != test.wantGet {
				t.Fatalf("visibility GET called = %t, want %t", sawGet, test.wantGet)
			}

			if test.errorBody != "" {
				diags := response.Diagnostics.Errors()
				if len(diags) != 1 {
					t.Fatalf("got %d error diagnostics, want 1: %v", len(diags), diags)
				}
				if got := diags[0].Summary(); got != "Error creating HCP Terraform identity mapping" {
					t.Fatalf("diagnostic summary = %q", got)
				}
				for _, detail := range []string{test.wantDetail, test.errorBody} {
					if !strings.Contains(diags[0].Detail(), detail) {
						t.Errorf("diagnostic detail = %q, want to contain %q", diags[0].Detail(), detail)
					}
				}
				if got := requests.Load(); got != 1 {
					t.Errorf("got %d requests, want 1", got)
				}
				if !response.State.Raw.Equal(plan.Raw) {
					t.Error("failed create changed state")
				}
				return
			}

			var state hcpTerraformIdentityMappingModel
			if diags := response.State.Get(ctx, &state); diags.HasError() {
				t.Fatalf("reading response state: %v", diags.Errors())
			}
			if got := state.ID.ValueString(); got != mappingID {
				t.Fatalf("id = %q, want %q", got, mappingID)
			}
			if got := state.AccountIdentifier.ValueString(); got != accountIdentifier {
				t.Fatalf("account_identifier = %q, want %q", got, accountIdentifier)
			}
			if got := state.AccountUUID.ValueString(); got != accountUUID {
				t.Fatalf("account_uuid = %q, want %q", got, accountUUID)
			}
			if got := state.Audience.ValueString(); got != audience {
				t.Fatalf("audience = %q, want %q", got, audience)
			}
			if got := state.IssuerURL.ValueString(); got != issuerURL {
				t.Fatalf("issuer_url = %q, want %q", got, issuerURL)
			}
			if got := state.SubPattern.ValueString(); got != subPattern {
				t.Fatalf("sub_pattern = %q, want %q", got, subPattern)
			}
		})
	}
}

func TestHcpTerraformIdentityMappingUpdateState(t *testing.T) {
	apiResponse := newHcpTerraformIdentityMappingResponse(
		"mapping-id",
		"service-account-handle",
		"account-uuid",
		"https://app.eu.terraform.io",
		"organization:example-org:project:Default Project:workspace:example-workspace:run_phase:plan",
		"datadog/abcdef12-3456-7890-abcd-ef1234567890",
	)
	r := &hcpTerraformIdentityMappingResource{}

	t.Run("preserves configured email when API returns handle", func(t *testing.T) {
		state := hcpTerraformIdentityMappingModel{
			AccountIdentifier: types.StringValue("terraform-service-account@example.com"),
		}

		r.updateState(&state, apiResponse)

		if got := state.AccountIdentifier.ValueString(); got != "terraform-service-account@example.com" {
			t.Fatalf("account_identifier = %q, want configured email", got)
		}
		if got := state.AccountUUID.ValueString(); got != "account-uuid" {
			t.Fatalf("account_uuid = %q, want account-uuid", got)
		}
		if got := state.IssuerURL.ValueString(); got != "https://app.eu.terraform.io" {
			t.Fatalf("issuer_url = %q, want EU issuer", got)
		}
		if got := state.Audience.ValueString(); got != "datadog/abcdef12-3456-7890-abcd-ef1234567890" {
			t.Fatalf("audience = %q, want computed audience", got)
		}
	})

	t.Run("uses API handle during import", func(t *testing.T) {
		state := hcpTerraformIdentityMappingModel{AccountIdentifier: types.StringNull()}

		r.updateState(&state, apiResponse)

		if got := state.AccountIdentifier.ValueString(); got != "service-account-handle" {
			t.Fatalf("account_identifier = %q, want API handle", got)
		}
	})

	t.Run("sets issuer_url null when legacy mapping has empty issuer", func(t *testing.T) {
		legacyResponse := newHcpTerraformIdentityMappingResponse(
			"legacy-id",
			"service-account-handle",
			"account-uuid",
			"",
			"organization:example-org:project:*:workspace:*:run_phase:*",
			"datadog/abcdef12-3456-7890-abcd-ef1234567890",
		)
		state := hcpTerraformIdentityMappingModel{AccountIdentifier: types.StringNull()}

		r.updateState(&state, legacyResponse)

		if !state.IssuerURL.IsNull() {
			t.Fatalf("issuer_url = %q, want null for legacy empty issuer", state.IssuerURL.ValueString())
		}
	})
}

func newHcpTerraformIdentityMappingResponse(id, accountIdentifier, accountUUID, issuerURL, subPattern, audience string) *datadogV2.TerraformCloudAuthPersonaMappingResponse {
	attributes := datadogV2.NewTerraformCloudAuthPersonaMappingAttributesResponse(accountIdentifier, accountUUID, subPattern)
	if issuerURL != "" {
		attributes.SetIssuerUrl(issuerURL)
	}
	if audience != "" {
		attributes.SetAudience(audience)
	}
	data := datadogV2.NewTerraformCloudAuthPersonaMappingDataResponse(
		*attributes,
		id,
		datadogV2.TERRAFORMCLOUDAUTHPERSONAMAPPINGTYPE_TERRAFORM_CLOUD_AUTH_CONFIG,
	)
	return datadogV2.NewTerraformCloudAuthPersonaMappingResponse(*data)
}

func TestHcpTerraformIdentityMappingRead(t *testing.T) {
	for _, tc := range []struct {
		name        string
		statuses    []int
		cancel      bool
		wantError   bool
		wantRemoved bool
	}{
		{name: "transient 404 preserves mapping", statuses: []int{http.StatusNotFound, http.StatusOK}},
		{name: "persistent 404 removes mapping", statuses: []int{http.StatusNotFound}, wantRemoved: true},
		{name: "forbidden preserves mapping", statuses: []int{http.StatusForbidden}, wantError: true},
		{name: "server error preserves mapping", statuses: []int{http.StatusInternalServerError}, wantError: true},
		{name: "cancellation after 404 preserves mapping", statuses: []int{http.StatusNotFound}, cancel: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodGet || request.URL.Path != "/api/v2/wif/terraform/persona_mapping/mapping-id" {
					t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
				}
				index := min(int(requests.Add(1))-1, len(tc.statuses)-1)
				status := tc.statuses[index]
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status == http.StatusOK {
					if err := json.NewEncoder(w).Encode(newHcpTerraformIdentityMappingResponse(
						"mapping-id",
						"handle",
						"account-uuid",
						"https://app.terraform.io",
						"organization:example-org:project:Default Project:workspace:example-workspace:run_phase:*",
						"datadog/abcdef12-3456-7890-abcd-ef1234567890",
					)); err != nil {
						t.Error(err)
					}
				} else {
					fmt.Fprint(w, `{"errors":[{"detail":"read failed"}]}`)
				}
				if tc.cancel {
					cancel()
				}
			}))
			defer server.Close()
			config := datadog.NewConfiguration()
			config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
			config.OperationServers = nil
			config.HTTPClient = server.Client()
			config.SetUnstableOperationEnabled("v2.GetTerraformCloudAuthPersonaMapping", true)
			r := &hcpTerraformIdentityMappingResource{
				Api:  datadogV2.NewCloudAuthenticationApi(datadog.NewAPIClient(config)),
				Auth: context.Background(),
			}
			var schemaResponse resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			prior := hcpTerraformIdentityMappingModel{
				ID:                types.StringValue("mapping-id"),
				AccountIdentifier: types.StringValue("configured@example.com"),
				AccountUUID:       types.StringValue("account-uuid"),
				Audience:          types.StringValue("datadog/abcdef12-3456-7890-abcd-ef1234567890"),
				IssuerURL:         types.StringValue("https://app.terraform.io"),
				SubPattern:        types.StringValue("organization:example-org:project:Default Project:workspace:example-workspace:run_phase:*"),
			}
			state := tfsdk.State{Schema: schemaResponse.Schema}
			if diags := state.Set(ctx, &prior); diags.HasError() {
				t.Fatalf("building state: %v", diags.Errors())
			}
			response := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &response)
			if response.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("error diagnostics = %v, want error %t", response.Diagnostics.Errors(), tc.wantError)
			}
			if response.State.Raw.IsNull() != tc.wantRemoved {
				t.Fatalf("state removed = %t, want %t", response.State.Raw.IsNull(), tc.wantRemoved)
			}
			if !tc.wantRemoved && !response.State.Raw.Equal(state.Raw) {
				t.Fatal("read did not preserve the existing mapping and configured identifier")
			}
			if tc.wantError && requests.Load() != 1 {
				t.Fatalf("unexpected retries: got %d requests", requests.Load())
			}
		})
	}
}

func TestHcpTerraformIdentityMappingDelete(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		wantError bool
	}{
		{name: "no content succeeds", status: http.StatusNoContent},
		{name: "not found is idempotent", status: http.StatusNotFound},
		{name: "forbidden returns error", status: http.StatusForbidden, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodDelete || request.URL.Path != "/api/v2/wif/terraform/persona_mapping/mapping-id" {
					t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.status >= 400 {
					fmt.Fprint(w, `{"errors":[{"detail":"delete failed"}]}`)
				}
			}))
			defer server.Close()

			config := datadog.NewConfiguration()
			config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
			config.OperationServers = nil
			config.HTTPClient = server.Client()
			config.SetUnstableOperationEnabled("v2.DeleteTerraformCloudAuthPersonaMapping", true)
			r := &hcpTerraformIdentityMappingResource{
				Api:  datadogV2.NewCloudAuthenticationApi(datadog.NewAPIClient(config)),
				Auth: context.Background(),
			}
			var schemaResponse resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			prior := hcpTerraformIdentityMappingModel{
				ID:                types.StringValue("mapping-id"),
				AccountIdentifier: types.StringValue("handle"),
				AccountUUID:       types.StringValue("account-uuid"),
				Audience:          types.StringValue("datadog/abcdef12-3456-7890-abcd-ef1234567890"),
				IssuerURL:         types.StringValue("https://app.terraform.io"),
				SubPattern:        types.StringValue("organization:example-org:project:Default Project:workspace:example-workspace:run_phase:*"),
			}
			state := tfsdk.State{Schema: schemaResponse.Schema}
			if diags := state.Set(ctx, &prior); diags.HasError() {
				t.Fatalf("building state: %v", diags.Errors())
			}

			response := resource.DeleteResponse{State: state}
			r.Delete(ctx, resource.DeleteRequest{State: state}, &response)
			if response.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("error diagnostics = %v, want error %t", response.Diagnostics.Errors(), tc.wantError)
			}
		})
	}
}
