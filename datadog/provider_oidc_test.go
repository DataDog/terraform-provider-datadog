package datadog

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	api "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/customoidcauth"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/githubauth"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/terraformauth"
)

// customOIDCTestToken returns an unsigned workload identity token scoped to
// the test org; subject tells tokens apart.
func customOIDCTestToken(t *testing.T, subject string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]interface{}{
		"iss": "https://kubernetes.example.com",
		"sub": subject,
		"aud": "datadog/" + workloadIdentityTestOrg,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	require.NoError(t, err)
	return "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(payload) + ".c2lnbmF0dXJl"
}

// writeCustomOIDCTestToken writes token as a projected token file would.
func writeCustomOIDCTestToken(t *testing.T, path, token string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(token), 0o600))
}

// fakeCustomOIDCDatadog serves Datadog's delegated-token exchange and
// /api/v2/roles. The handler only records what it saw, under mu, so tests
// assert from their own goroutine.
type fakeCustomOIDCDatadog struct {
	server *httptest.Server

	mu         sync.Mutex
	exchanged  []string // Authorization headers received by the exchange
	roles      []string // Authorization headers received by /api/v2/roles
	apiKeys    int      // /api/v2/roles requests that also carried API or application keys
	unexpected []string
}

func newFakeCustomOIDCDatadog(t *testing.T) *fakeCustomOIDCDatadog {
	t.Helper()
	clearWorkloadIdentityTestEnv(t)
	f := &fakeCustomOIDCDatadog{}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	t.Cleanup(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.unexpected) > 0 {
			t.Errorf("unexpected requests: %v", f.unexpected)
		}
	})
	return f
}

func (f *fakeCustomOIDCDatadog) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v2/delegated-token":
		f.exchanged = append(f.exchanged, r.Header.Get("Authorization"))
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"attributes": map[string]interface{}{
			"access_token": fmt.Sprintf("delegated-%d", len(f.exchanged)),
			"expires":      strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10),
		}}})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v2/roles":
		f.roles = append(f.roles, r.Header.Get("Authorization"))
		if r.Header.Get("DD-API-KEY") != "" || r.Header.Get("DD-APPLICATION-KEY") != "" {
			f.apiKeys++
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	default:
		f.unexpected = append(f.unexpected, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeCustomOIDCDatadog) snapshot() (exchanged, roles []string, apiKeys int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.exchanged...), append([]string(nil), f.roles...), f.apiKeys
}

func TestCustomOIDCWorkloadIdentityAuthentication(t *testing.T) {
	for _, implementation := range []string{"sdkv2", "framework"} {
		for _, source := range []string{"attribute", "DD_OIDC_TOKEN_FILE", "DATADOG_OIDC_TOKEN_FILE"} {
			t.Run(implementation+"/"+source, func(t *testing.T) {
				f := newFakeCustomOIDCDatadog(t)
				t.Setenv("TF_LOG", "DEBUG")
				var logs bytes.Buffer
				previousLogOutput := log.Writer()
				log.SetOutput(&logs)
				t.Cleanup(func() { log.SetOutput(previousLogOutput) })

				path := filepath.Join(t.TempDir(), "token")
				tokens := []string{customOIDCTestToken(t, "first"), customOIDCTestToken(t, "second")}
				writeCustomOIDCTestToken(t, path, tokens[0])

				values := map[string]interface{}{"api_url": f.server.URL, "org_uuid": workloadIdentityTestOrg}
				if source == "attribute" {
					values["cloud_provider_type"] = "oidc"
					values["oidc_token_file"] = path
				} else {
					t.Setenv("DD_CLOUD_PROVIDER_TYPE", "oidc")
					t.Setenv(source, path)
				}
				client, auth, err := configureWorkloadIdentityTestProvider(t, implementation, values)
				require.NoError(t, err)
				require.Equal(t, customoidcauth.Provider, client.GetConfig().DelegatedTokenConfig.Provider)
				require.Equal(t, workloadIdentityTestOrg, client.GetConfig().DelegatedTokenConfig.OrgUUID)

				roles := datadogV2.NewRolesApi(client)
				for range 2 {
					_, _, err := roles.ListRoles(auth)
					require.NoError(t, err)
				}
				// SDKv2 exchanges while validating, the framework on the first request;
				// either way the requests share that Datadog token.
				exchanged, _, _ := f.snapshot()
				require.Len(t, exchanged, 1)

				// The writer replaces the token; the next exchange must send the new one.
				writeCustomOIDCTestToken(t, path, tokens[1])
				credentials := auth.Value(api.ContextDelegatedToken).(*api.DelegatedTokenCredentials)
				credentials.Expiration = time.Now().Add(-time.Second)
				_, _, err = roles.ListRoles(auth)
				require.NoError(t, err)

				exchanged, rolesAuth, apiKeys := f.snapshot()
				require.Equal(t, []string{"Delegated oidc-" + tokens[0], "Delegated oidc-" + tokens[1]}, exchanged,
					"every exchange reads the file again and sends the Custom OIDC proof")
				require.Equal(t, []string{"Bearer delegated-1", "Bearer delegated-1", "Bearer delegated-2"}, rolesAuth)
				require.Zero(t, apiKeys)

				for _, token := range tokens {
					require.NotContains(t, logs.String(), token)
				}
				for i := 1; i <= len(exchanged); i++ {
					require.NotContains(t, logs.String(), fmt.Sprintf("delegated-%d", i))
				}
			})
		}
	}
}

func TestCustomOIDCWorkloadIdentityConfigurationErrors(t *testing.T) {
	for _, implementation := range []string{"sdkv2", "framework"} {
		t.Run(implementation+"/requires oidc_token_file", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			_, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "oidc", "org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL, "validate": "false",
			})
			require.ErrorContains(t, err, "oidc_token_file is required")
			exchanged, _, _ := f.snapshot()
			require.Empty(t, exchanged)
		})

		t.Run(implementation+"/requires a readable token file", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			_, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "oidc", "oidc_token_file": filepath.Join(t.TempDir(), "missing"),
				"org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL, "validate": "false",
			})
			require.ErrorContains(t, err, "reading oidc_token_file")
			exchanged, _, _ := f.snapshot()
			require.Empty(t, exchanged)
		})

		t.Run(implementation+"/requires org_uuid", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			path := filepath.Join(t.TempDir(), "token")
			writeCustomOIDCTestToken(t, path, customOIDCTestToken(t, "no-org"))
			_, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "oidc", "oidc_token_file": path, "api_url": f.server.URL,
			})
			require.ErrorContains(t, err, "orgUUID must be set when using cloud provider auth")
			exchanged, _, _ := f.snapshot()
			require.Empty(t, exchanged)
		})

		t.Run(implementation+"/a token for another audience never reaches Datadog", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			payload, err := json.Marshal(map[string]interface{}{
				"aud": "https://kubernetes.default.svc", "exp": time.Now().Add(time.Hour).Unix(),
			})
			require.NoError(t, err)
			token := "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(payload) + ".c2lnbmF0dXJl"
			path := filepath.Join(t.TempDir(), "token")
			writeCustomOIDCTestToken(t, path, token)
			client, auth, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "oidc", "oidc_token_file": path, "org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL,
			})
			if implementation == "framework" {
				// The framework provider exchanges on the first request, not at configure time.
				require.NoError(t, err)
				_, _, err = datadogV2.NewRolesApi(client).ListRoles(auth)
			}
			require.ErrorContains(t, err, "not scoped to Datadog")
			require.NotContains(t, err.Error(), token)
			exchanged, _, _ := f.snapshot()
			require.Empty(t, exchanged)
		})
	}
}

func TestCustomOIDCWorkloadIdentityPrecedence(t *testing.T) {
	for _, implementation := range []string{"sdkv2", "framework"} {
		t.Run(implementation+"/API keys in the provider block win over DD_CLOUD_PROVIDER_TYPE", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			path := filepath.Join(t.TempDir(), "token")
			writeCustomOIDCTestToken(t, path, customOIDCTestToken(t, "unused"))
			t.Setenv("DD_CLOUD_PROVIDER_TYPE", "oidc")
			t.Setenv("DD_OIDC_TOKEN_FILE", path)
			client, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"api_key": "test-api-key", "app_key": "test-app-key", "org_uuid": workloadIdentityTestOrg,
				"api_url": f.server.URL, "validate": "false",
			})
			require.NoError(t, err)
			require.Nil(t, client.GetConfig().DelegatedTokenConfig)
		})

		t.Run(implementation+"/cloud_provider_type in the provider block wins over a Terraform workload identity token", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			path := filepath.Join(t.TempDir(), "token")
			writeCustomOIDCTestToken(t, path, customOIDCTestToken(t, "block"))
			t.Setenv(terraformauth.TerraformWorkloadIdentityTokenEnv, workloadIdentityTestToken(t, "https://app.terraform.io"))
			client, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "oidc", "oidc_token_file": path, "org_uuid": workloadIdentityTestOrg,
				"api_url": f.server.URL, "validate": "false",
			})
			require.NoError(t, err)
			require.Equal(t, customoidcauth.Provider, client.GetConfig().DelegatedTokenConfig.Provider)
		})

		t.Run(implementation+"/oidc_token_file in the provider block wins over DD_OIDC_TOKEN_FILE", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			path := filepath.Join(t.TempDir(), "token")
			token := customOIDCTestToken(t, "block")
			writeCustomOIDCTestToken(t, path, token)
			t.Setenv("DD_OIDC_TOKEN_FILE", filepath.Join(t.TempDir(), "missing"))
			client, auth, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "oidc", "oidc_token_file": path, "org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL,
			})
			require.NoError(t, err)
			_, _, err = datadogV2.NewRolesApi(client).ListRoles(auth)
			require.NoError(t, err)
			exchanged, _, _ := f.snapshot()
			require.Equal(t, []string{"Delegated oidc-" + token}, exchanged)
		})

		t.Run(implementation+"/oidc_token_file is ignored for other cloud provider types", func(t *testing.T) {
			f := newFakeCustomOIDCDatadog(t)
			t.Setenv(githubauth.RequestURLEnv, f.server.URL+"/github/token")
			t.Setenv(githubauth.RequestTokenEnv, "actions-request-token")
			client, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "github", "oidc_token_file": filepath.Join(t.TempDir(), "missing"),
				"org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL, "validate": "false",
			})
			require.NoError(t, err)
			require.Equal(t, githubauth.Provider, client.GetConfig().DelegatedTokenConfig.Provider)
		})
	}
}

func TestCustomOIDCWorkloadIdentityUnknownTokenFile(t *testing.T) {
	clearWorkloadIdentityTestEnv(t)
	// A usable file in the environment must not stand in for an unknown provider-block path.
	path := filepath.Join(t.TempDir(), "token")
	writeCustomOIDCTestToken(t, path, customOIDCTestToken(t, "environment"))
	t.Setenv("DD_OIDC_TOKEN_FILE", path)

	p := Provider()
	config := terraform.NewResourceConfigRaw(map[string]interface{}{
		"cloud_provider_type": "oidc", "org_uuid": workloadIdentityTestOrg, "validate": "false",
	})
	config.CtyValue = cty.ObjectVal(map[string]cty.Value{
		"cloud_provider_type": cty.StringVal("oidc"), "oidc_token_file": cty.UnknownVal(cty.String),
	})
	diags := p.Configure(context.Background(), config)
	require.True(t, diags.HasError())
	require.Contains(t, fmt.Sprint(diags), "oidc_token_file must be known")

	_, _, err := configureWorkloadIdentityTestProvider(t, "framework", map[string]interface{}{
		"cloud_provider_type": "oidc", "oidc_token_file": tftypes.UnknownValue,
		"org_uuid": workloadIdentityTestOrg, "validate": "false",
	})
	require.ErrorContains(t, err, "oidc_token_file must be known")
}
