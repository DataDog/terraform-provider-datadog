// Package customoidcauth authenticates through Datadog workload identity
// federation's Custom OIDC integration with a workload identity token read
// from a file. The file is read again on every exchange, so a token that
// something else keeps fresh, such as a Kubernetes projected service account
// token, renews the provider's Datadog token for as long as the run lasts.
package customoidcauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	oidcauth "github.com/DataDog/datadog-api-client-go/v2/auth/oidc"
	oidctoken "github.com/DataDog/datadog-api-client-go/v2/auth/oidc/token"
)

const (
	// Provider is the cloud_provider_type value for Custom OIDC.
	Provider = "oidc"

	// exchangeTimeout bounds one delegated-token exchange, as the client's
	// own default does; the provider's HTTP client has no timeout.
	exchangeTimeout = 30 * time.Second
)

var errMissingTokenFile = errors.New("oidc_token_file is required when cloud_provider_type is oidc; it can also be set with the DD_OIDC_TOKEN_FILE environment variable")

// ValidateTokenFile reports whether path names a readable regular file. It
// does not check the token itself: the exchange does that, and the writer may
// replace an expired token before the first exchange.
func ValidateTokenFile(path string) error {
	if path == "" {
		return errMissingTokenFile
	}
	if _, err := oidctoken.ReadFile(path); err != nil {
		return fmt.Errorf("reading oidc_token_file: %w", err)
	}
	return nil
}

// GetDelegatedTokenConfig returns a configuration that exchanges the token in
// path, which must have the single audience datadog/<orgUUID>, for a Datadog
// token. The SDK calls Authenticate whenever the Datadog token is missing or
// past its expiration. A nil httpClient uses the client library's default.
func GetDelegatedTokenConfig(orgUUID, path string, httpClient *http.Client) (*datadog.DelegatedTokenConfig, error) {
	if path == "" {
		return nil, errMissingTokenFile
	}
	options := []oidcauth.Option{oidcauth.WithTokenFile(path)}
	if httpClient != nil {
		client := *httpClient
		if client.Timeout == 0 {
			client.Timeout = exchangeTimeout
		}
		options = append(options, oidcauth.WithHTTPClient(&client))
	}
	provider, err := oidcauth.New(options...)
	if err != nil {
		return nil, fmt.Errorf("configuring Custom OIDC workload identity federation: %w", err)
	}
	return &datadog.DelegatedTokenConfig{
		OrgUUID:      orgUUID,
		Provider:     oidcauth.ProviderName,
		ProviderAuth: &customOIDCAuth{provider: provider},
	}, nil
}

// customOIDCAuth names the integration in errors. The client library reads and
// scope-checks the token, and its errors never quote the token or the
// exchange's response body.
type customOIDCAuth struct {
	provider *oidcauth.Provider
}

func (a *customOIDCAuth) Authenticate(ctx context.Context, config *datadog.DelegatedTokenConfig) (*datadog.DelegatedTokenCredentials, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	credentials, err := a.provider.Authenticate(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("custom OIDC workload identity federation: %w", err)
	}
	return credentials, nil
}
