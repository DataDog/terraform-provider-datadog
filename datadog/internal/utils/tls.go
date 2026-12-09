package utils

import (
	"crypto/tls"
	"net/http"
)

// tlsPolicyCipherSuites are the TLS 1.2 cipher suites allowed by Datadog's TLS
// policy: ECDHE key exchange with AES-GCM or ChaCha20-Poly1305. Go's defaults
// also offer ECDHE suites with AES-CBC and SHA-1. TLS 1.3 suites are not
// configurable in Go and are all AEAD.
var tlsPolicyCipherSuites = []uint16{
	tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
	tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
	tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
	tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
}

// NewTLSConfig returns the TLS configuration for connections to Datadog:
// TLS 1.2 or later, and only the policy's TLS 1.2 cipher suites.
func NewTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		CipherSuites: append([]uint16(nil), tlsPolicyCipherSuites...),
	}
}

// ApplyTLSPolicy restricts t to Datadog's TLS policy. It keeps any TLS settings
// already on t, such as InsecureSkipVerify or RootCAs, and only sets the
// minimum version and the TLS 1.2 cipher suites. Proxy settings are untouched.
func ApplyTLSPolicy(t *http.Transport) *http.Transport {
	if t.TLSClientConfig == nil {
		t.TLSClientConfig = NewTLSConfig()
		return t
	}
	t.TLSClientConfig = t.TLSClientConfig.Clone()
	if t.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.TLSClientConfig.MinVersion = tls.VersionTLS12
	}
	t.TLSClientConfig.CipherSuites = append([]uint16(nil), tlsPolicyCipherSuites...)
	return t
}

// WithTLSPolicy applies ApplyTLSPolicy to c's transport when it is an
// *http.Transport, or to a new default transport when c has none.
func WithTLSPolicy(c *http.Client) *http.Client {
	switch t := c.Transport.(type) {
	case nil:
		c.Transport = ApplyTLSPolicy(http.DefaultTransport.(*http.Transport).Clone())
	case *http.Transport:
		ApplyTLSPolicy(t)
	}
	return c
}
