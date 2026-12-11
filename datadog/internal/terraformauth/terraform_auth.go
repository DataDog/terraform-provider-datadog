package terraformauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/google/uuid"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const (
	// TerraformWorkloadIdentityTokenEnv is the Datadog-specific token injected by HCP Terraform/TFE.
	TerraformWorkloadIdentityTokenEnv = "TFC_WORKLOAD_IDENTITY_TOKEN_DATADOG" // #nosec G101 -- environment variable name
	// TerraformWorkloadIdentityTokenFallbackEnv is the untagged Terraform workload identity token.
	TerraformWorkloadIdentityTokenFallbackEnv = "TFC_WORKLOAD_IDENTITY_TOKEN" // #nosec G101 -- environment variable name
)

var workloadIdentityTokenTagPattern = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// GetDelegatedTokenConfig discovers a Terraform workload identity token
// addressed to a Datadog organization. A nil configuration without an error
// lets the caller retain its existing authentication selection. Claims are inspected only for selection and
// routing. A configured organization must match the selected token's audience.
// ETS is responsible for signature, issuer, expiry and mapping validation.
// A nonempty tokenTag requires exactly that tagged token, with no fallback.
// The token exchange is sent with httpClient, which should be the provider's
// API client so the exchange gets the same TLS policy and proxy settings. A nil
// httpClient gets utils.NewHTTPClient, never http.DefaultClient.
func GetDelegatedTokenConfig(orgUUID, tokenTag string, httpClient *http.Client) (*datadog.DelegatedTokenConfig, error) {
	names := []string{TerraformWorkloadIdentityTokenEnv, TerraformWorkloadIdentityTokenFallbackEnv}
	if tokenTag != "" {
		if tokenTag == "TYPE" || !workloadIdentityTokenTagPattern.MatchString(tokenTag) {
			return nil, errors.New("workload_identity_token_tag must contain only letters, numbers, and underscores; TYPE is reserved")
		}
		names = []string{TerraformWorkloadIdentityTokenFallbackEnv + "_" + tokenTag}
	}
	for _, name := range names {
		token := os.Getenv(name)
		parts := strings.Split(token, ".")
		if len(parts) != 3 {
			continue
		}
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			continue
		}
		var claims struct {
			Issuer   json.RawMessage `json:"iss"`
			Audience json.RawMessage `json:"aud"`
		}
		if err := json.Unmarshal(payload, &claims); err != nil {
			continue
		}
		tokenOrgUUID := terraformAudienceOrgUUID(claims.Audience)
		if tokenOrgUUID == "" {
			continue
		}
		if orgUUID != "" && !strings.EqualFold(orgUUID, tokenOrgUUID) {
			return nil, fmt.Errorf("%s audience %q does not match configured org_uuid %q", name, "datadog/"+tokenOrgUUID, orgUUID)
		}

		// Inspect the issuer only to route TFE through CustomOIDC. Missing or
		// malformed issuers still reach ETS and must not cause credential fallback.
		proof := token
		var issuer string
		if err := json.Unmarshal(claims.Issuer, &issuer); err == nil && issuer != "" &&
			issuer != "https://app.terraform.io" && issuer != "https://app.eu.terraform.io" {
			proof = "oidc-" + token
		}
		return &datadog.DelegatedTokenConfig{
			OrgUUID:      tokenOrgUUID,
			Provider:     "terraform",
			ProviderAuth: &terraformWorkloadIdentityAuth{proof: proof, httpClient: httpClient},
		}, nil
	}
	if tokenTag != "" {
		return nil, fmt.Errorf("%s is missing or does not contain a workload identity token with a valid datadog/<uuid> audience", names[0])
	}
	return nil, nil
}

// terraformAudienceOrgUUID accepts the JWT string and array forms of aud. It
// requires an unambiguous Datadog organization so provider selection cannot
// disagree with ETS about which audience determines the organization.
func terraformAudienceOrgUUID(raw json.RawMessage) string {
	var audiences []string
	var audience string
	if err := json.Unmarshal(raw, &audience); err == nil {
		audiences = []string{audience}
	} else if err := json.Unmarshal(raw, &audiences); err != nil {
		return ""
	}
	var orgUUID string
	for _, audience := range audiences {
		if !strings.HasPrefix(audience, "datadog/") {
			continue
		}
		candidate := strings.TrimPrefix(audience, "datadog/")
		parsed, err := uuid.Parse(candidate)
		if err != nil || len(candidate) != 36 || !strings.EqualFold(candidate, parsed.String()) {
			return ""
		}
		if orgUUID != "" && orgUUID != candidate {
			return ""
		}
		orgUUID = candidate
	}
	return orgUUID
}

// terraformWorkloadIdentityAuth supplies the same SDK exchange/refresh interface
// as AWSAuth. Retain the selected proof for the lifetime of this provider: an ETS
// rejection must never trigger a different token or authentication method.
type terraformWorkloadIdentityAuth struct {
	proof      string
	httpClient *http.Client
}

func (a *terraformWorkloadIdentityAuth) Authenticate(ctx context.Context, config *datadog.DelegatedTokenConfig) (*datadog.DelegatedTokenCredentials, error) {
	credentials, err := a.getDelegatedToken(ctx, config.OrgUUID)
	if err != nil {
		// SDK response-decoding errors can include the response body. Avoid
		// exposing credentials from a malformed exchange response in diagnostics.
		if strings.HasPrefix(err.Error(), "failed to parse token response:") {
			return nil, errors.New("terraform workload identity token exchange returned an invalid response")
		}
		return nil, fmt.Errorf("terraform workload identity token exchange failed: %s", strings.ReplaceAll(err.Error(), a.proof, "[REDACTED]"))
	}
	if credentials == nil || credentials.DelegatedToken == "" {
		return nil, errors.New("terraform workload identity token exchange returned an empty access token")
	}
	return credentials, nil
}

// getDelegatedToken sends the same request as datadog.GetDelegatedToken, and
// returns the same errors, but with a.httpClient. The SDK function always uses
// http.DefaultClient, whose TLS settings do not follow Datadog's TLS policy, and
// has no variant that takes a client.
func (a *terraformWorkloadIdentityAuth) getDelegatedToken(ctx context.Context, orgUUID string) (*datadog.DelegatedTokenCredentials, error) {
	url, err := datadog.GetDelegatedTokenUrl(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get URL for delegated token: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Delegated "+a.proof)
	client := a.httpClient
	if client == nil {
		client = utils.NewHTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get token: %s", resp.Status)
	}
	credentials, err := datadog.ParseDelegatedTokenResponse(body, orgUUID, a.proof)
	if err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}
	return credentials, nil
}
