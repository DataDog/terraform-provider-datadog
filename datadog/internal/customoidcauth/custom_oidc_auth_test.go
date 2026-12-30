package customoidcauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/stretchr/testify/require"
)

const testOrg = "11111111-1111-4111-8111-111111111111"

// testToken returns an unsigned JWT; the provider checks audience and expiry
// but leaves the signature to Datadog.
func testToken(t *testing.T, audience string, expiry time.Time, subject string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]interface{}{
		"iss": "https://issuer.example.com",
		"sub": subject,
		"aud": audience,
		"exp": expiry.Unix(),
	})
	require.NoError(t, err)
	return "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(payload) + ".c2lnbmF0dXJl"
}

func writeToken(t *testing.T, path, token string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(token+"\n"), 0o600))
}

// fakeDatadog stands in for Datadog's delegated-token exchange. The handler
// only records what it saw, under mu; tests assert from their own goroutine.
type fakeDatadog struct {
	server *httptest.Server

	mu          sync.Mutex
	exchanged   []string // Authorization headers received by the exchange
	unexpected  []string // requests to any other path
	exchangeErr bool     // the exchange rejects every proof, echoing it back
}

func newFakeDatadog(t *testing.T) *fakeDatadog {
	t.Helper()
	f := &fakeDatadog{}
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

func (f *fakeDatadog) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost || r.URL.Path != "/api/v2/delegated-token" {
		f.unexpected = append(f.unexpected, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f.exchanged = append(f.exchanged, r.Header.Get("Authorization"))
	if f.exchangeErr {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":["` + r.Header.Get("Authorization") + `"]}`))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"attributes": map[string]interface{}{
		"access_token": fmt.Sprintf("datadog-%d", len(f.exchanged)),
		"expires":      strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10),
	}}})
}

func (f *fakeDatadog) exchanges() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.exchanged...)
}

// datadogContext points the delegated-token exchange at the fake.
func (f *fakeDatadog) datadogContext() context.Context {
	u, _ := url.Parse(f.server.URL)
	ctx := context.WithValue(context.Background(), datadog.ContextServerIndex, 1)
	return context.WithValue(ctx, datadog.ContextServerVariables, map[string]string{
		"name": u.Host, "protocol": u.Scheme,
	})
}

func TestAuthenticateRereadsTheTokenFile(t *testing.T) {
	f := newFakeDatadog(t)
	path := filepath.Join(t.TempDir(), "token")
	tokens := []string{
		testToken(t, "datadog/"+testOrg, time.Now().Add(time.Hour), "first"),
		testToken(t, "datadog/"+testOrg, time.Now().Add(time.Hour), "second"),
	}
	writeToken(t, path, tokens[0])
	config, err := GetDelegatedTokenConfig(testOrg, path, f.server.Client())
	require.NoError(t, err)
	require.Equal(t, Provider, config.Provider)
	require.Equal(t, testOrg, config.OrgUUID)

	for i, token := range tokens {
		writeToken(t, path, token)
		credentials, err := config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("datadog-%d", i+1), credentials.DelegatedToken)
		require.Equal(t, testOrg, credentials.OrgUUID)
	}
	exchanged := f.exchanges()
	require.Len(t, exchanged, len(tokens))
	for i, token := range tokens {
		// The oidc- prefix routes the token to the Custom OIDC integration.
		require.Equal(t, "Delegated oidc-"+token, exchanged[i], "each exchange reads the file again")
	}
}

func TestValidateTokenFile(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "token")
	writeToken(t, present, testToken(t, "datadog/"+testOrg, time.Now().Add(time.Hour), "present"))
	require.NoError(t, ValidateTokenFile(present))

	require.ErrorContains(t, ValidateTokenFile(""), "oidc_token_file is required")
	require.ErrorContains(t, ValidateTokenFile(filepath.Join(dir, "missing")), "reading oidc_token_file")
	require.ErrorContains(t, ValidateTokenFile(dir), "not a regular file")

	_, err := GetDelegatedTokenConfig(testOrg, "", nil)
	require.ErrorContains(t, err, "oidc_token_file is required")
}

func TestAuthenticateRefusesTokensNotScopedToTheOrg(t *testing.T) {
	for name, token := range map[string]string{
		"another org":     testToken(t, "datadog/22222222-2222-4222-8222-222222222222", time.Now().Add(time.Hour), "other"),
		"another service": testToken(t, "https://example.com", time.Now().Add(time.Hour), "other"),
		"expired":         testToken(t, "datadog/"+testOrg, time.Now().Add(-time.Minute), "expired"),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeDatadog(t)
			path := filepath.Join(t.TempDir(), "token")
			writeToken(t, path, token)
			config, err := GetDelegatedTokenConfig(testOrg, path, f.server.Client())
			require.NoError(t, err)
			_, err = config.ProviderAuth.Authenticate(f.datadogContext(), config)
			require.ErrorContains(t, err, "not scoped to Datadog")
			require.NotContains(t, err.Error(), token)
			require.Empty(t, f.exchanges(), "the token never reaches Datadog")
		})
	}
}

func TestAuthenticateErrorsDoNotQuoteTokens(t *testing.T) {
	t.Run("the file disappears", func(t *testing.T) {
		f := newFakeDatadog(t)
		path := filepath.Join(t.TempDir(), "token")
		writeToken(t, path, testToken(t, "datadog/"+testOrg, time.Now().Add(time.Hour), "gone"))
		config, err := GetDelegatedTokenConfig(testOrg, path, f.server.Client())
		require.NoError(t, err)
		require.NoError(t, os.Remove(path))
		_, err = config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.ErrorContains(t, err, "custom OIDC workload identity federation")
		require.ErrorContains(t, err, "workload token file")
		require.Empty(t, f.exchanges())
	})
	t.Run("Datadog rejects the token", func(t *testing.T) {
		f := newFakeDatadog(t)
		f.exchangeErr = true
		path := filepath.Join(t.TempDir(), "token")
		token := testToken(t, "datadog/"+testOrg, time.Now().Add(time.Hour), "rejected")
		writeToken(t, path, token)
		config, err := GetDelegatedTokenConfig(testOrg, path, f.server.Client())
		require.NoError(t, err)
		_, err = config.ProviderAuth.Authenticate(f.datadogContext(), config)
		require.ErrorContains(t, err, "401")
		require.NotContains(t, err.Error(), token)
		require.Len(t, f.exchanges(), 1)
	})
}
