package utils

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/go-cleanhttp"
)

var wantPolicyCipherSuites = []uint16{
	tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
	tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
}

func assertTLSPolicy(t *testing.T, cfg *tls.Config) {
	t.Helper()
	if cfg == nil {
		t.Fatal("TLSClientConfig is nil")
	}
	if cfg.MinVersion != tls.VersionTLS12 {
		t.Errorf("MinVersion = %#x, want TLS 1.2", cfg.MinVersion)
	}
	if !slices.Equal(cfg.CipherSuites, wantPolicyCipherSuites) {
		t.Errorf("CipherSuites = %v, want %v", cfg.CipherSuites, wantPolicyCipherSuites)
	}
	for _, id := range cfg.CipherSuites {
		name := tls.CipherSuiteName(id)
		if !strings.HasPrefix(name, "TLS_ECDHE_") || !(strings.Contains(name, "_GCM_") || strings.Contains(name, "_CHACHA20_POLY1305_")) {
			t.Errorf("cipher suite %s is not ECDHE with an AEAD cipher", name)
		}
	}
}

func TestNewTransportUsesTLSPolicy(t *testing.T) {
	tr := NewTransport()
	assertTLSPolicy(t, tr.TLSClientConfig)
	if tr.Proxy == nil {
		t.Error("Proxy is nil, want http.ProxyFromEnvironment")
	}
	if tr.TLSClientConfig.InsecureSkipVerify {
		t.Error("InsecureSkipVerify is set")
	}
}

func TestNewHTTPClientUsesTLSPolicy(t *testing.T) {
	ua, ok := NewHTTPClient().Transport.(*resourceUserAgentTransport)
	if !ok {
		t.Fatalf("Transport is %T, want *resourceUserAgentTransport", NewHTTPClient().Transport)
	}
	assertTLSPolicy(t, ua.base.(*http.Transport).TLSClientConfig)
}

func TestNewTLSConfigReturnsIndependentCopies(t *testing.T) {
	a := NewTLSConfig()
	a.CipherSuites[0] = tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA
	assertTLSPolicy(t, NewTLSConfig())
}

func TestApplyTLSPolicyKeepsExistingSettings(t *testing.T) {
	roots := x509.NewCertPool()
	original := &tls.Config{
		InsecureSkipVerify: true,
		RootCAs:            roots,
		ServerName:         "example.com",
		MinVersion:         tls.VersionTLS10,
		CipherSuites:       []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA},
	}
	tr := ApplyTLSPolicy(&http.Transport{TLSClientConfig: original, Proxy: http.ProxyFromEnvironment})

	assertTLSPolicy(t, tr.TLSClientConfig)
	if !tr.TLSClientConfig.InsecureSkipVerify || tr.TLSClientConfig.RootCAs != roots || tr.TLSClientConfig.ServerName != "example.com" {
		t.Errorf("existing TLS settings were not kept: %+v", tr.TLSClientConfig)
	}
	if tr.Proxy == nil {
		t.Error("Proxy was cleared")
	}
	if original.MinVersion != tls.VersionTLS10 || len(original.CipherSuites) != 1 {
		t.Error("the caller's tls.Config was modified")
	}
}

func TestApplyTLSPolicyKeepsHigherMinVersion(t *testing.T) {
	tr := ApplyTLSPolicy(&http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13}})
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS13 {
		t.Errorf("MinVersion = %#x, want TLS 1.3", tr.TLSClientConfig.MinVersion)
	}
}

func TestWithTLSPolicy(t *testing.T) {
	c := WithTLSPolicy(cleanhttp.DefaultClient())
	tr := c.Transport.(*http.Transport)
	assertTLSPolicy(t, tr.TLSClientConfig)
	if tr.Proxy == nil {
		t.Error("cleanhttp proxy setting was cleared")
	}

	c = WithTLSPolicy(&http.Client{})
	assertTLSPolicy(t, c.Transport.(*http.Transport).TLSClientConfig)
}

// assertNoTLSPolicy fails if tr carries the policy's settings. Go itself may
// add an empty TLSClientConfig with HTTP/2 NextProtos to a transport on first
// use or Clone, so only the policy's own fields are checked.
func assertNoTLSPolicy(t *testing.T, what string, tr *http.Transport) {
	t.Helper()
	if cfg := tr.TLSClientConfig; cfg != nil && (cfg.MinVersion != 0 || cfg.CipherSuites != nil) {
		t.Errorf("%s was modified: MinVersion %#x, CipherSuites %v", what, cfg.MinVersion, cfg.CipherSuites)
	}
}

func TestWithTLSPolicyDoesNotModifyItsArguments(t *testing.T) {
	c := WithTLSPolicy(http.DefaultClient)
	if http.DefaultClient.Transport != nil {
		t.Fatal("http.DefaultClient.Transport was set")
	}
	assertTLSPolicy(t, c.Transport.(*http.Transport).TLSClientConfig)
	assertNoTLSPolicy(t, "http.DefaultTransport", http.DefaultTransport.(*http.Transport))

	c = WithTLSPolicy(&http.Client{Transport: http.DefaultTransport})
	if c.Transport == http.DefaultTransport {
		t.Fatal("http.DefaultTransport was returned instead of a clone")
	}
	assertTLSPolicy(t, c.Transport.(*http.Transport).TLSClientConfig)
	assertNoTLSPolicy(t, "http.DefaultTransport", http.DefaultTransport.(*http.Transport))

	own := &http.Transport{}
	original := &http.Client{Transport: own}
	c = WithTLSPolicy(original)
	if original.Transport != own {
		t.Error("the caller's client was modified")
	}
	if c == original || c.Transport == own {
		t.Error("WithTLSPolicy returned the caller's client or transport")
	}
	assertNoTLSPolicy(t, "the caller's transport", own)
	assertTLSPolicy(t, c.Transport.(*http.Transport).TLSClientConfig)
}

// newTLS12Server starts a TLS 1.2-only server that accepts only the given suites.
func newTLS12Server(t *testing.T, suites []uint16) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{MaxVersion: tls.VersionTLS12, CipherSuites: suites}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func trustServer(tr *http.Transport, srv *httptest.Server) {
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	tr.TLSClientConfig.RootCAs = roots
}

func TestTLSPolicyHandshake(t *testing.T) {
	cbcOnly := []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA, tls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA}

	t.Run("default Go client accepts a CBC-only server", func(t *testing.T) {
		srv := newTLS12Server(t, cbcOnly)
		tr := &http.Transport{TLSClientConfig: &tls.Config{}}
		trustServer(tr, srv)
		resp, err := (&http.Client{Transport: tr}).Get(srv.URL)
		if err != nil {
			t.Fatalf("control request failed, so the test below proves nothing: %v", err)
		}
		resp.Body.Close()
	})

	t.Run("policy client refuses a CBC-only server", func(t *testing.T) {
		srv := newTLS12Server(t, cbcOnly)
		tr := NewTransport()
		trustServer(tr, srv)
		resp, err := (&http.Client{Transport: tr}).Get(srv.URL)
		if err == nil {
			resp.Body.Close()
			t.Fatalf("handshake succeeded with %s", tls.CipherSuiteName(resp.TLS.CipherSuite))
		}
	})

	t.Run("policy client connects with an AEAD suite", func(t *testing.T) {
		srv := newTLS12Server(t, append([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA}, wantPolicyCipherSuites...))
		tr := NewTransport()
		trustServer(tr, srv)
		resp, err := (&http.Client{Transport: tr}).Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if !slices.Contains(wantPolicyCipherSuites, resp.TLS.CipherSuite) {
			t.Errorf("negotiated %s, want a policy suite", tls.CipherSuiteName(resp.TLS.CipherSuite))
		}
	})
}
