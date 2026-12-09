package datadog

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/terraformauth"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// newClientHelloRecorder starts a TLS server that records the TLS 1.2 cipher
// suites each client offers. Its certificate is not trusted by the provider's
// clients, so requests fail after the ClientHello; only the offer is checked.
func newClientHelloRecorder(t *testing.T) (*httptest.Server, func() []uint16) {
	t.Helper()
	var mu sync.Mutex
	var offered []uint16
	seen := false
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		mu.Lock()
		defer mu.Unlock()
		seen = true
		offered = offered[:0]
		for _, id := range hello.CipherSuites {
			if id < tls.TLS_AES_128_GCM_SHA256 || id > tls.TLS_CHACHA20_POLY1305_SHA256 {
				offered = append(offered, id)
			}
		}
		return nil, nil
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, func() []uint16 {
		mu.Lock()
		defer mu.Unlock()
		require.True(t, seen, "no ClientHello reached the server")
		got := offered
		offered, seen = nil, false
		return got
	}
}

// Fails if the providers stop restricting either HTTP client to the TLS policy,
// for example if the WithTLSPolicy call on the community client is removed.
func TestProviderHTTPClientsUseTLSPolicy(t *testing.T) {
	policy := utils.NewTLSConfig().CipherSuites
	for _, implementation := range []string{"sdkv2", "framework"} {
		t.Run(implementation, func(t *testing.T) {
			clearWorkloadIdentityTestEnv(t)
			srv, offered := newClientHelloRecorder(t)
			clients, err := configureTestProvider(t, implementation, map[string]interface{}{
				"api_key":  "test-api-key",
				"app_key":  "test-app-key",
				"validate": "false",
			})
			require.NoError(t, err)

			_, err = clients.api.GetConfig().HTTPClient.Get(srv.URL)
			require.Error(t, err, "the test server's certificate should not be trusted")
			require.ElementsMatch(t, policy, offered(), "TLS 1.2 suites offered by the official API client")

			_, err = clients.community.Get(srv.URL)
			require.Error(t, err, "the test server's certificate should not be trusted")
			require.ElementsMatch(t, policy, offered(), "TLS 1.2 suites offered by the community client")
		})
	}
}

// Fails if the workload identity token exchange goes back to http.DefaultClient.
func TestTerraformWorkloadIdentityExchangeUsesTLSPolicy(t *testing.T) {
	policy := utils.NewTLSConfig().CipherSuites
	for _, implementation := range []string{"sdkv2", "framework"} {
		t.Run(implementation, func(t *testing.T) {
			clearWorkloadIdentityTestEnv(t)
			t.Setenv(terraformauth.TerraformWorkloadIdentityTokenEnv, workloadIdentityTestToken(t, "https://app.terraform.io"))
			srv, offered := newClientHelloRecorder(t)
			clients, err := configureTestProvider(t, implementation, map[string]interface{}{
				"api_url":  srv.URL,
				"validate": "false",
			})
			require.NoError(t, err)
			require.Equal(t, "terraform", clients.api.GetConfig().DelegatedTokenConfig.Provider)

			_, err = clients.api.GetDelegatedToken(clients.auth)
			require.Error(t, err, "the test server's certificate should not be trusted")
			require.ElementsMatch(t, policy, offered(), "TLS 1.2 suites offered by the token exchange")
		})
	}
}
