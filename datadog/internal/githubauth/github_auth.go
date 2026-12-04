// Package githubauth authenticates from a GitHub Actions job through Datadog
// workload identity federation. Each exchange requests a new GitHub Actions
// OIDC token, so the provider can renew its Datadog token for as long as the
// job runs.
package githubauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
)

const (
	// Provider is the cloud_provider_type value and DelegatedTokenConfig
	// provider name for GitHub Actions.
	Provider = "github"

	// RequestURLEnv and RequestTokenEnv are set by the GitHub Actions runner
	// when the job has the id-token: write permission.
	RequestURLEnv   = "ACTIONS_ID_TOKEN_REQUEST_URL"
	RequestTokenEnv = "ACTIONS_ID_TOKEN_REQUEST_TOKEN" // #nosec G101 -- environment variable name

	// requestTimeout bounds one request for a GitHub OIDC token.
	requestTimeout = 30 * time.Second
	// maxResponseBytes caps how much of GitHub's response is read.
	maxResponseBytes = 1 << 20
)

var errMissingEnvironment = fmt.Errorf("%s and %s are not set; GitHub Actions workload identity federation must run in a GitHub Actions job with `permissions: id-token: write`", RequestURLEnv, RequestTokenEnv)

// ValidateEnvironment reports whether the GitHub Actions runner has made an
// OIDC token available to this job.
func ValidateEnvironment() error {
	if os.Getenv(RequestURLEnv) == "" || os.Getenv(RequestTokenEnv) == "" {
		return errMissingEnvironment
	}
	return nil
}

// GetDelegatedTokenConfig returns a configuration that exchanges a GitHub
// Actions OIDC token, with audience datadog/<orgUUID>, for a Datadog token. The
// SDK calls Authenticate whenever the Datadog token is missing or past its
// expiration. A nil httpClient uses http.DefaultClient for GitHub requests.
func GetDelegatedTokenConfig(orgUUID string, httpClient *http.Client) *datadog.DelegatedTokenConfig {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &datadog.DelegatedTokenConfig{
		OrgUUID:      orgUUID,
		Provider:     Provider,
		ProviderAuth: &githubActionsAuth{httpClient: httpClient},
	}
}

type githubActionsAuth struct {
	httpClient *http.Client
}

func (a *githubActionsAuth) Authenticate(ctx context.Context, config *datadog.DelegatedTokenConfig) (*datadog.DelegatedTokenCredentials, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// A GitHub OIDC token lives for minutes, so every exchange gets a new one.
	idToken, err := a.requestIDToken(ctx, "datadog/"+config.OrgUUID)
	if err != nil {
		return nil, err
	}
	// The token is sent unprefixed so Datadog routes it to the GitHub
	// integration; an "oidc-" prefix would select Custom OIDC instead.
	credentials, err := datadog.GetDelegatedToken(ctx, config.OrgUUID, idToken)
	if err != nil {
		// SDK response-decoding errors can include the response body.
		if strings.HasPrefix(err.Error(), "failed to parse token response:") {
			return nil, errors.New("GitHub Actions workload identity token exchange returned an invalid response")
		}
		return nil, fmt.Errorf("GitHub Actions workload identity token exchange failed: %s", strings.ReplaceAll(err.Error(), idToken, "[REDACTED]"))
	}
	if credentials == nil || credentials.DelegatedToken == "" {
		return nil, errors.New("GitHub Actions workload identity token exchange returned an empty access token")
	}
	return credentials, nil
}

// requestIDToken asks the GitHub Actions runner for an OIDC token. Neither the
// request token nor GitHub's response body is ever quoted in an error.
func (a *githubActionsAuth) requestIDToken(ctx context.Context, audience string) (string, error) {
	requestURL, requestToken := os.Getenv(RequestURLEnv), os.Getenv(RequestTokenEnv)
	if requestURL == "" || requestToken == "" {
		return "", errMissingEnvironment
	}
	u, err := url.Parse(requestURL)
	if err != nil {
		return "", fmt.Errorf("%s is not a valid URL", RequestURLEnv)
	}
	query := u.Query()
	query.Set("audience", audience)
	u.RawQuery = query.Encode()

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// The URL comes from the GitHub Actions runner, the only party that can issue the token.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil) //nolint:gosec // runner-supplied URL
	if err != nil {
		return "", fmt.Errorf("building the GitHub Actions OIDC token request: %w", err)
	}
	req.Header.Set("Authorization", "bearer "+requestToken)
	req.Header.Set("Accept", "application/json")
	resp, err := a.httpClient.Do(req) //nolint:gosec // runner-supplied URL
	if err != nil {
		return "", fmt.Errorf("requesting a GitHub Actions OIDC token: %s", strings.ReplaceAll(err.Error(), requestToken, "[REDACTED]"))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("requesting a GitHub Actions OIDC token: %s", resp.Status)
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&body); err != nil {
		return "", errors.New("the GitHub Actions OIDC token response is not valid JSON")
	}
	if body.Value == "" {
		return "", errors.New("the GitHub Actions OIDC token response has no token value")
	}
	return body.Value, nil
}
