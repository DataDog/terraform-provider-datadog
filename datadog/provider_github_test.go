package datadog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	api "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/githubauth"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/terraformauth"
)

const githubTestRequestToken = "actions-request-token"

// fakeGitHubActions serves the GitHub Actions OIDC token endpoint, Datadog's
// delegated-token exchange and /api/v2/roles from one server, and points the
// Actions environment at it.
type fakeGitHubActions struct {
	server    *httptest.Server
	issued    []string
	exchanges int
	requests  int
}

func newFakeGitHubActions(t *testing.T) *fakeGitHubActions {
	t.Helper()
	clearWorkloadIdentityTestEnv(t)
	f := &fakeGitHubActions{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/github/token":
			require.Equal(t, "datadog/"+workloadIdentityTestOrg, r.URL.Query().Get("audience"))
			require.Equal(t, "bearer "+githubTestRequestToken, r.Header.Get("Authorization"))
			token := fmt.Sprintf("eyJhbGciOiJSUzI1NiJ9.github-%d.c2ln", len(f.issued)+1)
			f.issued = append(f.issued, token)
			_ = json.NewEncoder(w).Encode(map[string]string{"value": token})
		case "/api/v2/delegated-token":
			f.exchanges++
			require.Equal(t, "Delegated "+f.issued[len(f.issued)-1], r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"attributes": map[string]interface{}{
				"access_token": fmt.Sprintf("delegated-%d", f.exchanges),
				"expires":      strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10),
			}}})
		case "/api/v2/roles":
			f.requests++
			require.Equal(t, fmt.Sprintf("Bearer delegated-%d", f.exchanges), r.Header.Get("Authorization"))
			require.Empty(t, r.Header.Get("DD-API-KEY"))
			require.Empty(t, r.Header.Get("DD-APPLICATION-KEY"))
			_, _ = w.Write([]byte(`{"data":[]}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.server.Close)
	t.Setenv(githubauth.RequestURLEnv, f.server.URL+"/github/token?api-version=2.0")
	t.Setenv(githubauth.RequestTokenEnv, githubTestRequestToken)
	return f
}

func TestGitHubActionsWorkloadIdentityAuthentication(t *testing.T) {
	for _, implementation := range []string{"sdkv2", "framework"} {
		for _, source := range []string{"attribute", "DD_CLOUD_PROVIDER_TYPE"} {
			t.Run(implementation+"/"+source, func(t *testing.T) {
				f := newFakeGitHubActions(t)
				t.Setenv("TF_LOG", "DEBUG")
				var logs bytes.Buffer
				previousLogOutput := log.Writer()
				log.SetOutput(&logs)
				t.Cleanup(func() { log.SetOutput(previousLogOutput) })

				values := map[string]interface{}{"api_url": f.server.URL, "org_uuid": workloadIdentityTestOrg}
				if source == "attribute" {
					values["cloud_provider_type"] = "github"
				} else {
					t.Setenv(source, "github")
				}
				client, auth, err := configureWorkloadIdentityTestProvider(t, implementation, values)
				require.NoError(t, err)
				require.Equal(t, githubauth.Provider, client.GetConfig().DelegatedTokenConfig.Provider)
				require.Equal(t, workloadIdentityTestOrg, client.GetConfig().DelegatedTokenConfig.OrgUUID)

				roles := datadogV2.NewRolesApi(client)
				for range 2 {
					_, _, err := roles.ListRoles(auth)
					require.NoError(t, err)
				}
				// SDKv2 exchanges while validating, the framework on the first request;
				// either way the requests share that Datadog token.
				require.Equal(t, 1, f.exchanges)
				require.Equal(t, 2, f.requests)

				credentials := auth.Value(api.ContextDelegatedToken).(*api.DelegatedTokenCredentials)
				credentials.Expiration = time.Now().Add(-time.Second)
				_, _, err = roles.ListRoles(auth)
				require.NoError(t, err)
				require.Equal(t, 2, f.exchanges, "an expired token is refreshed")
				require.Len(t, f.issued, f.exchanges, "every exchange uses a new GitHub OIDC token")

				for _, token := range f.issued {
					require.NotContains(t, logs.String(), token)
				}
				require.NotContains(t, logs.String(), githubTestRequestToken)
				for i := 1; i <= f.exchanges; i++ {
					require.NotContains(t, logs.String(), fmt.Sprintf("delegated-%d", i))
				}
			})
		}
	}
}

func TestGitHubActionsWorkloadIdentityConfigurationErrors(t *testing.T) {
	for _, implementation := range []string{"sdkv2", "framework"} {
		t.Run(implementation+"/requires the Actions environment", func(t *testing.T) {
			f := newFakeGitHubActions(t)
			t.Setenv(githubauth.RequestTokenEnv, "")
			_, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "github", "org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL, "validate": "false",
			})
			require.ErrorContains(t, err, "id-token: write")
			require.Empty(t, f.issued)
		})

		t.Run(implementation+"/requires org_uuid", func(t *testing.T) {
			f := newFakeGitHubActions(t)
			_, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "github", "api_url": f.server.URL,
			})
			require.ErrorContains(t, err, "orgUUID must be set when using cloud provider auth")
			require.Empty(t, f.issued)
		})
	}
}

func TestGitHubActionsWorkloadIdentityPrecedence(t *testing.T) {
	for _, implementation := range []string{"sdkv2", "framework"} {
		t.Run(implementation+"/API keys in the provider block win over DD_CLOUD_PROVIDER_TYPE", func(t *testing.T) {
			f := newFakeGitHubActions(t)
			t.Setenv("DD_CLOUD_PROVIDER_TYPE", "github")
			client, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"api_key": "test-api-key", "app_key": "test-app-key", "org_uuid": workloadIdentityTestOrg, "validate": "false",
			})
			require.NoError(t, err)
			require.Nil(t, client.GetConfig().DelegatedTokenConfig)
			require.Empty(t, f.issued)
		})

		t.Run(implementation+"/cloud_provider_type in the provider block wins over a Terraform workload identity token", func(t *testing.T) {
			f := newFakeGitHubActions(t)
			t.Setenv(terraformauth.TerraformWorkloadIdentityTokenEnv, workloadIdentityTestToken(t, "https://app.terraform.io"))
			client, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "github", "org_uuid": workloadIdentityTestOrg, "api_url": f.server.URL, "validate": "false",
			})
			require.NoError(t, err)
			require.Equal(t, githubauth.Provider, client.GetConfig().DelegatedTokenConfig.Provider)
		})

		t.Run(implementation+"/an unknown cloud_provider_type is still rejected", func(t *testing.T) {
			newFakeGitHubActions(t)
			_, _, err := configureWorkloadIdentityTestProvider(t, implementation, map[string]interface{}{
				"cloud_provider_type": "gitlab", "org_uuid": workloadIdentityTestOrg, "validate": "false",
			})
			require.Error(t, err)
			require.True(t, strings.Contains(err.Error(), "cloud_provider_type must be set to a valid value"))
		})
	}
}
