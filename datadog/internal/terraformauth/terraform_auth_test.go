package terraformauth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestTerraformWorkloadIdentityDiscovery(t *testing.T) {
	const org = "11111111-1111-4111-8111-111111111111"
	const otherOrg = "22222222-2222-4222-8222-222222222222"
	token := func(issuer interface{}, audience interface{}) string {
		payload, err := json.Marshal(map[string]interface{}{"iss": issuer, "aud": audience, "exp": 1})
		require.NoError(t, err)
		return "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(payload) + ".c2lnbmF0dXJl"
	}
	us := token("https://app.terraform.io", "datadog/"+org)
	eu := token("https://app.eu.terraform.io", []string{"datadog/" + org})
	tfe := token("https://terraform.example.com", "datadog/"+org)
	tests := []struct {
		name          string
		tagged        string
		untagged      string
		configuredOrg string
		wantError     bool
		wantOrg       string
		wantProof     string
	}{
		{name: "absent"},
		{name: "tagged", tagged: us, wantProof: us},
		{name: "matching configured organization", configuredOrg: org, tagged: us, wantProof: us},
		{name: "mismatched tagged organization is terminal", configuredOrg: otherOrg, tagged: us, untagged: token("https://app.terraform.io", "datadog/"+otherOrg), wantError: true},
		{name: "mismatched untagged organization", configuredOrg: otherOrg, untagged: us, wantError: true},
		{name: "configured organization without WIT allows fallback", configuredOrg: org},
		{name: "configured organization with unrelated WIT allows fallback", configuredOrg: org, tagged: token("https://app.terraform.io", "vault")},
		{name: "configured UUID comparison ignores letter case", configuredOrg: "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA", tagged: token("https://app.terraform.io", "datadog/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"), wantOrg: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", wantProof: token("https://app.terraform.io", "datadog/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")},
		{name: "tagged wins", tagged: us, untagged: eu, wantProof: us},
		{name: "untagged", untagged: us, wantProof: us},
		{name: "HCP Europe", tagged: eu, wantProof: eu},
		{name: "TFE CustomOIDC", tagged: tfe, wantProof: "oidc-" + tfe},
		{name: "exact issuer routing", tagged: token("https://app.terraform.io.example.com", "datadog/"+org), wantProof: "oidc-" + token("https://app.terraform.io.example.com", "datadog/"+org)},
		{name: "unrelated tagged audience", tagged: token("https://app.terraform.io", "vault"), untagged: us, wantProof: us},
		{name: "unrelated untagged audience", untagged: token("https://app.terraform.io", "vault")},
		{name: "organization comes from tagged audience", tagged: token("https://app.terraform.io", "datadog/"+otherOrg), untagged: us, wantOrg: otherOrg, wantProof: token("https://app.terraform.io", "datadog/"+otherOrg)},
		{name: "malformed tagged token", tagged: "not-a-jwt", untagged: us, wantProof: us},
		{name: "invalid encoding", tagged: "header.!.signature"},
		{name: "invalid JSON", tagged: "header.bm90LWpzb24.signature"},
		{name: "missing issuer reaches ETS", tagged: token(nil, "datadog/"+org), untagged: us, wantProof: token(nil, "datadog/"+org)},
		{name: "empty issuer reaches ETS", tagged: token("", "datadog/"+org), untagged: us, wantProof: token("", "datadog/"+org)},
		{name: "malformed issuer reaches ETS", tagged: token(42, "datadog/"+org), untagged: us, wantProof: token(42, "datadog/"+org)},
		{name: "missing audience", tagged: token("https://app.terraform.io", nil)},
		{name: "invalid audience type", tagged: token("https://app.terraform.io", 42)},
		{name: "empty organization", tagged: token("https://app.terraform.io", "datadog/")},
		{name: "invalid UUID", tagged: token("https://app.terraform.io", "datadog/not-a-uuid")},
		{name: "extra audience path", tagged: token("https://app.terraform.io", "datadog/"+org+"/extra")},
		{name: "ambiguous organizations", tagged: token("https://app.terraform.io", []string{"datadog/" + otherOrg, "datadog/" + org})},
		{name: "invalid Datadog audience before valid one", tagged: token("https://app.terraform.io", []string{"datadog/invalid", "datadog/" + org})},
		{name: "array with unrelated audience", tagged: token("https://app.terraform.io", []string{"vault", "datadog/" + org}), wantProof: token("https://app.terraform.io", []string{"vault", "datadog/" + org})},
		// exp is deliberately in the past: a Datadog WIT must reach ETS, whose
		// rejection is terminal, instead of falling back to another identity.
		{name: "expired WIT is selected for ETS validation", tagged: us, wantProof: us},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(TerraformWorkloadIdentityTokenEnv, tt.tagged)
			t.Setenv(TerraformWorkloadIdentityTokenFallbackEnv, tt.untagged)
			config, err := GetDelegatedTokenConfig(tt.configuredOrg, "", nil)
			if tt.wantError {
				require.ErrorContains(t, err, "does not match configured org_uuid")
				require.Nil(t, config)
				require.NotContains(t, err.Error(), us)
				return
			}
			require.NoError(t, err)
			if tt.wantProof == "" {
				require.Nil(t, config)
				return
			}
			require.NotNil(t, config)
			wantOrg := tt.wantOrg
			if wantOrg == "" {
				wantOrg = org
			}
			require.Equal(t, wantOrg, config.OrgUUID)
			require.Equal(t, "terraform", config.Provider)
			require.Equal(t, tt.wantProof, config.ProviderAuth.(*terraformWorkloadIdentityAuth).proof)
		})
	}
}

func TestTerraformWorkloadIdentityExplicitTag(t *testing.T) {
	const org = "11111111-1111-4111-8111-111111111111"
	const otherOrg = "22222222-2222-4222-8222-222222222222"
	makeToken := func(audience string) string {
		payload, err := json.Marshal(map[string]string{"iss": "https://app.terraform.io", "aud": audience})
		require.NoError(t, err)
		return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
	}
	selected := makeToken("datadog/" + otherOrg)
	for _, tt := range []struct {
		name, tag, value, org, wantError string
	}{
		{"selected", "ORG_2", selected, otherOrg, ""},
		{"case sensitive", "org_2", selected, otherOrg, ""},
		{"numeric tag", "2", selected, otherOrg, ""},
		{"missing", "ORG_2", "", "", "TFC_WORKLOAD_IDENTITY_TOKEN_ORG_2"},
		{"malformed", "ORG_2", "secret-invalid-token", "", "valid datadog/<uuid> audience"},
		{"unrelated", "ORG_2", makeToken("vault"), "", "valid datadog/<uuid> audience"},
		{"mismatch", "ORG_2", selected, org, "does not match configured org_uuid"},
		{"invalid tag", "ORG-2", selected, "", "only letters, numbers, and underscores"},
		{"reserved tag", "TYPE", selected, "", "TYPE is reserved"},
		{"whitespace tag", " ORG_2", selected, "", "only letters, numbers, and underscores"},
		{"non ASCII tag", "ÓRG", selected, "", "only letters, numbers, and underscores"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(TerraformWorkloadIdentityTokenEnv, makeToken("datadog/"+org))
			t.Setenv(TerraformWorkloadIdentityTokenFallbackEnv, makeToken("datadog/"+org))
			t.Setenv(TerraformWorkloadIdentityTokenFallbackEnv+"_"+tt.tag, tt.value)
			config, err := GetDelegatedTokenConfig(tt.org, tt.tag, nil)
			if tt.wantError != "" {
				require.ErrorContains(t, err, tt.wantError)
				require.Nil(t, config)
				if tt.value != "" {
					require.NotContains(t, err.Error(), tt.value)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, otherOrg, config.OrgUUID)
			require.Equal(t, selected, config.ProviderAuth.(*terraformWorkloadIdentityAuth).proof)
		})
	}
}

// newExchangeServer starts a TLS 1.2 delegated-token endpoint that accepts only
// the given suites and records the TLS 1.2 suites each client offered.
func newExchangeServer(t *testing.T, suites []uint16) (*httptest.Server, func() []uint16) {
	t.Helper()
	var mu sync.Mutex
	var offered []uint16
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v2/delegated-token", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"attributes":{"access_token":"delegated"}}}`))
	}))
	srv.TLS = &tls.Config{
		MaxVersion:   tls.VersionTLS12,
		CipherSuites: suites,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			mu.Lock()
			defer mu.Unlock()
			offered = offered[:0]
			for _, id := range hello.CipherSuites {
				if id < tls.TLS_AES_128_GCM_SHA256 || id > tls.TLS_CHACHA20_POLY1305_SHA256 {
					offered = append(offered, id)
				}
			}
			return nil, nil
		},
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, func() []uint16 {
		mu.Lock()
		defer mu.Unlock()
		return append([]uint16(nil), offered...)
	}
}

func exchangeContext(t *testing.T, srv *httptest.Server) context.Context {
	t.Helper()
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	ctx := context.WithValue(context.Background(), datadog.ContextServerIndex, 1)
	return context.WithValue(ctx, datadog.ContextServerVariables, map[string]string{"name": u.Host, "protocol": "https"})
}

func trustingTransport(base *http.Transport, srv *httptest.Server) *http.Transport {
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	if base.TLSClientConfig == nil {
		base.TLSClientConfig = &tls.Config{}
	}
	base.TLSClientConfig.RootCAs = roots
	return base
}

// The exchange must use the provider's policy client, not http.DefaultClient,
// whose Go defaults still offer ECDHE suites with AES-CBC.
func TestTerraformWorkloadIdentityExchangeUsesTLSPolicy(t *testing.T) {
	const org = "11111111-1111-4111-8111-111111111111"
	payload, err := json.Marshal(map[string]string{"iss": "https://app.terraform.io", "aud": "datadog/" + org})
	require.NoError(t, err)
	t.Setenv(TerraformWorkloadIdentityTokenEnv, "header."+base64.RawURLEncoding.EncodeToString(payload)+".signature")
	t.Setenv(TerraformWorkloadIdentityTokenFallbackEnv, "")
	cbcOnly := []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA, tls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA}
	policy := utils.NewTLSConfig().CipherSuites
	authenticate := func(t *testing.T, srv *httptest.Server, client *http.Client) (*datadog.DelegatedTokenCredentials, error) {
		t.Helper()
		config, err := GetDelegatedTokenConfig("", "", client)
		require.NoError(t, err)
		return config.ProviderAuth.Authenticate(exchangeContext(t, srv), config)
	}

	t.Run("control: a client with Go's defaults accepts a CBC-only server", func(t *testing.T) {
		srv, _ := newExchangeServer(t, cbcOnly)
		creds, err := authenticate(t, srv, &http.Client{Transport: trustingTransport(&http.Transport{}, srv)})
		require.NoError(t, err, "the test server must work, or the refusal below proves nothing")
		require.Equal(t, "delegated", creds.DelegatedToken)
	})

	t.Run("the policy client refuses a CBC-only server", func(t *testing.T) {
		srv, offered := newExchangeServer(t, cbcOnly)
		_, err := authenticate(t, srv, &http.Client{Transport: trustingTransport(utils.NewTransport(), srv)})
		require.Error(t, err)
		require.ElementsMatch(t, policy, offered(), "TLS 1.2 suites offered")
	})

	t.Run("the policy client exchanges with a policy suite", func(t *testing.T) {
		srv, offered := newExchangeServer(t, append(append([]uint16(nil), cbcOnly...), policy...))
		creds, err := authenticate(t, srv, &http.Client{Transport: trustingTransport(utils.NewTransport(), srv)})
		require.NoError(t, err)
		require.Equal(t, "delegated", creds.DelegatedToken)
		require.ElementsMatch(t, policy, offered(), "TLS 1.2 suites offered")
	})

	t.Run("a nil client gets the policy client, not http.DefaultClient", func(t *testing.T) {
		srv, offered := newExchangeServer(t, cbcOnly)
		_, err := authenticate(t, srv, nil)
		require.Error(t, err)
		require.ElementsMatch(t, policy, offered(), "TLS 1.2 suites offered")
	})
}
