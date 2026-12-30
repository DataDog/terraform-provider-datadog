package fwprovider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const catalogEntityBeforeYAML = `
apiVersion: v3
kind: service
metadata:
  name: shopping-cart
  owner: team-a
  tags: [a, b]
  contacts:
    - name: support
      type: email
      contact: team@example.com
integrations:
  pagerduty:
    serviceURL: https://pd/1
extensions:
  datadoghq.com/x:
    a: 1
    b: 2
spec:
  tier: "1"
`

func TestBuildEntityPatchBody(t *testing.T) {
	t.Parallel()

	nextYAML := `
apiVersion: v3
kind: service
metadata:
  name: shopping-cart
  tags: [a, c]
  contacts:
    - name: support
      type: email
      contact: team@example.com
extensions:
  datadoghq.com/x:
    a: 1
spec:
  tier: "2"
`
	body, err := buildEntityPatchBody(catalogEntityBeforeYAML, nextYAML)
	require.NoError(t, err)

	assert.Equal(t, map[string]any{
		"apiVersion": "v3",
		"kind":       "service",
		"metadata": map[string]any{
			"name":  "shopping-cart",
			"owner": nil,
			"tags":  []any{"a", "c"},
		},
		"integrations": nil,
		"extensions": map[string]any{
			"datadoghq.com/x": map[string]any{"a": 1},
		},
		"spec": map[string]any{"tier": "2"},
	}, body)
}

func TestBuildEntityPatchBodyWithoutChangeKeepsIdentity(t *testing.T) {
	t.Parallel()

	body, err := buildEntityPatchBody(catalogEntityBeforeYAML, catalogEntityBeforeYAML)
	require.NoError(t, err)

	assert.Equal(t, map[string]any{
		"apiVersion": "v3",
		"kind":       "service",
		"metadata":   map[string]any{"name": "shopping-cart"},
	}, body)
}

func TestProjectEntityYAML(t *testing.T) {
	t.Parallel()

	remoteYAML := `
apiVersion: v3
kind: service
metadata:
  name: shopping-cart
  owner: team-b
  tags: [a, b]
  displayName: Added in the UI
integrations:
  pagerduty:
    serviceURL: https://pd/1
`
	declaredYAML := `
apiVersion: v3
kind: service
metadata:
  name: shopping-cart
  owner: team-a
  tags: [a]
`

	projected, err := projectEntityYAML(remoteYAML, declaredYAML)
	require.NoError(t, err)
	assert.YAMLEq(t, `
apiVersion: v3
kind: service
metadata:
  name: shopping-cart
  owner: team-b
  tags: [a, b]
`, projected)

	imported, err := projectEntityYAML(remoteYAML, "")
	require.NoError(t, err)
	assert.Equal(t, remoteYAML, imported)
}

func orgConfigWithValue(value any) datadogV2.OrgConfigGetResponse {
	return datadogV2.OrgConfigGetResponse{Data: datadogV2.OrgConfigRead{Attributes: datadogV2.OrgConfigReadAttributes{Value: value}}}
}

func TestPatchModeFromOrgConfig(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		response datadogV2.OrgConfigGetResponse
		err      error
		want     bool
	}{
		"setting on":       {response: orgConfigWithValue(true), want: true},
		"setting off":      {response: orgConfigWithValue(false), want: false},
		"read failed":      {err: errors.New("403 Forbidden"), want: true},
		"not a boolean":    {response: orgConfigWithValue("yes"), want: true},
		"value is missing": {response: orgConfigWithValue(nil), want: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _ := patchModeFromOrgConfig(tc.response, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIsPatchNotApplicable(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		body   string
		want   bool
	}{
		"entity or route missing":        {status: http.StatusNotFound, body: `{"errors":["not found"]}`, want: true},
		"entity cannot be patched":       {status: http.StatusBadRequest, body: `{"errors":["entity does not support partial updates"]}`, want: true},
		"stored with another apiVersion": {status: http.StatusBadRequest, body: `{"errors":[{"detail":"invalid patch: apiVersion does not match the stored entity"}]}`, want: true},
		"validation error":               {status: http.StatusBadRequest, body: `{"errors":["invalid patch: tier must be a string"]}`, want: false},
		"server error":                   {status: http.StatusInternalServerError, body: `{}`, want: false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			config := datadog.NewConfiguration()
			config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
			client := datadog.NewAPIClient(config)

			_, resp, err := utils.SendRequest(context.Background(), client, http.MethodPatch, catalogPath, map[string]any{"kind": "service"})
			require.Error(t, err)
			assert.Equal(t, tc.want, isPatchNotApplicable(resp, err))
		})
	}
}
