package githubauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/stretchr/testify/require"
)

const (
	testOrg          = "11111111-1111-4111-8111-111111111111"
	testRequestToken = "actions-request-token"
)

// fakeEndpoints stands in for both the GitHub Actions OIDC token endpoint and
// Datadog's delegated-token exchange.
type fakeEndpoints struct {
	t      *testing.T
	server *httptest.Server

	mu          sync.Mutex
	issued      []string // GitHub OIDC tokens handed out, in order
	exchanged   []string // Authorization headers received by the exchange
	githubFails int      // GitHub responds 500 while positive
	exchangeErr bool     // the exchange rejects every proof, echoing it back
	badExchange bool     // the exchange returns a body without an access token
}

func newFakeEndpoints(t *testing.T) *fakeEndpoints {
	t.Helper()
	f := &fakeEndpoints{t: t}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	t.Setenv(RequestURLEnv, f.server.URL+"/github/token?api-version=2.0")
	t.Setenv(RequestTokenEnv, testRequestToken)
	return f
}

func (f *fakeEndpoints) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/github/token":
		require.Equal(f.t, http.MethodGet, r.Method)
		require.Equal(f.t, "2.0", r.URL.Query().Get("api-version"), "keep the runner's own query parameters")
		require.Equal(f.t, "datadog/"+testOrg, r.URL.Query().Get("audience"))
		require.Equal(f.t, "bearer "+testRequestToken, r.Header.Get("Authorization"))
		if f.githubFails > 0 {
			f.githubFails--
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"` + testRequestToken + `"}`))
			return
		}
		token := fmt.Sprintf("eyJhbGciOiJSUzI1NiJ9.github-%d.c2ln", len(f.issued)+1)
		f.issued = append(f.issued, token)
		_ = json.NewEncoder(w).Encode(map[string]string{"value": token})
	case "/api/v2/delegated-token":
		require.Equal(f.t, http.MethodPost, r.Method)
		f.exchanged = append(f.exchanged, r.Header.Get("Authorization"))
		if f.exchangeErr {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"errors":["` + r.Header.Get("Authorization") + `"]}`))
			return
		}
		if f.badExchange {
			_, _ = w.Write([]byte(`{"data":{"attributes":{"proof":"` + r.Header.Get("Authorization") + `"}}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"attributes": map[string]interface{}{
			"access_token": fmt.Sprintf("datadog-%d", len(f.exchanged)),
			"expires":      strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10),
		}}})
	default:
		f.t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// datadogContext points the SDK's delegated-token exchange at the fake.
func (f *fakeEndpoints) datadogContext() context.Context {
	u, _ := url.Parse(f.server.URL)
	ctx := context.WithValue(context.Background(), datadog.ContextServerIndex, 1)
	return context.WithValue(ctx, datadog.ContextServerVariables, map[string]string{
		"name": u.Host, "protocol": u.Scheme,
	})
}

func TestAuthenticateExchangesAFreshGitHubTokenEachTime(t *testing.T) {
	f := newFakeEndpoints(t)
	config := GetDelegatedTokenConfig(testOrg, nil)
	require.Equal(t, Provider, config.Provider)
	require.Equal(t, testOrg, config.OrgUUID)

	for i := 1; i <= 3; i++ {
		credentials, err := config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("datadog-%d", i), credentials.DelegatedToken)
		require.Equal(t, testOrg, credentials.OrgUUID)
	}
	require.Len(t, f.issued, 3, "each exchange requests a new GitHub OIDC token")
	require.NotEqual(t, f.issued[0], f.issued[1])
	for i, token := range f.issued {
		// Raw, so Datadog routes it to the GitHub integration rather than Custom OIDC.
		require.Equal(t, "Delegated "+token, f.exchanged[i])
	}
}

func TestAuthenticateRequiresTheActionsEnvironment(t *testing.T) {
	for _, missing := range []string{RequestURLEnv, RequestTokenEnv} {
		t.Run(missing, func(t *testing.T) {
			f := newFakeEndpoints(t)
			t.Setenv(missing, "")
			require.ErrorContains(t, ValidateEnvironment(), "id-token: write")
			config := GetDelegatedTokenConfig(testOrg, nil)
			_, err := config.ProviderAuth.Authenticate(f.datadogContext(), config)
			require.ErrorContains(t, err, "id-token: write")
			require.Empty(t, f.issued)
			require.Empty(t, f.exchanged)
		})
	}
	t.Run("present", func(t *testing.T) {
		newFakeEndpoints(t)
		require.NoError(t, ValidateEnvironment())
	})
}

func TestAuthenticateErrorsDoNotQuoteTokens(t *testing.T) {
	t.Run("GitHub rejects the request", func(t *testing.T) {
		f := newFakeEndpoints(t)
		f.githubFails = 1
		config := GetDelegatedTokenConfig(testOrg, nil)
		_, err := config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.ErrorContains(t, err, "500")
		require.NotContains(t, err.Error(), testRequestToken)
		require.Empty(t, f.exchanged, "no exchange without a GitHub token")
	})
	t.Run("Datadog rejects the token", func(t *testing.T) {
		f := newFakeEndpoints(t)
		f.exchangeErr = true
		config := GetDelegatedTokenConfig(testOrg, nil)
		_, err := config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.ErrorContains(t, err, "token exchange failed")
		require.Len(t, f.issued, 1)
		require.NotContains(t, err.Error(), f.issued[0])
		require.NotContains(t, err.Error(), testRequestToken)
	})
	t.Run("Datadog returns no access token", func(t *testing.T) {
		f := newFakeEndpoints(t)
		f.badExchange = true
		config := GetDelegatedTokenConfig(testOrg, nil)
		_, err := config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.ErrorContains(t, err, "invalid response")
		require.Len(t, f.issued, 1)
		require.NotContains(t, err.Error(), f.issued[0])
	})
}

func TestAuthenticateRejectsMalformedGitHubResponses(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":    `not-json`,
		"no value":    `{}`,
		"empty value": `{"value":""}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			t.Setenv(RequestURLEnv, server.URL+"?api-version=2.0")
			t.Setenv(RequestTokenEnv, testRequestToken)
			config := GetDelegatedTokenConfig(testOrg, nil)
			_, err := config.ProviderAuth.Authenticate(context.Background(), config)
			require.ErrorContains(t, err, "GitHub Actions OIDC token response")
		})
	}
}
