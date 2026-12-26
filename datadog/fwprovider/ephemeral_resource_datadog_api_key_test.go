package fwprovider

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testAPIKeyValue = "0123456789abcdef-secret-api-key"

type testAPIKey struct{ id, name string }

// testAPIKeysHandler serves the list endpoint, which filters by substring, and the get endpoint.
func testAPIKeysHandler(t *testing.T, keys []testAPIKey) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "configured-api-key", r.Header.Get("DD-API-KEY"))
		assert.Equal(t, "configured-app-key", r.Header.Get("DD-APPLICATION-KEY"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v2/api_keys" {
			for _, key := range keys {
				if r.URL.Path == "/api/v2/api_keys/"+key.id {
					fmt.Fprintf(w, `{"data":{"id":%q,"type":"api_keys","attributes":{"name":%q,"key":%q,"remote_config_read_enabled":true}}}`, key.id, key.name, testAPIKeyValue)
					return
				}
			}
			http.Error(w, `{"errors":["API key not found"]}`, http.StatusNotFound)
			return
		}
		var matches []string
		for _, key := range keys {
			if strings.Contains(key.name, r.URL.Query().Get("filter")) {
				matches = append(matches, fmt.Sprintf(`{"id":%q,"type":"api_keys","attributes":{"name":%q,"last4":"-key"}}`, key.id, key.name))
			}
		}
		size, page := 10, 0
		if v := r.URL.Query().Get("page[size]"); v != "" {
			size, _ = strconv.Atoi(v)
		}
		if v := r.URL.Query().Get("page[number]"); v != "" {
			page, _ = strconv.Atoi(v)
		}
		assert.LessOrEqual(t, size, 100, "the documented maximum page size is 100")
		assert.LessOrEqual(t, page, len(matches)/size, "paging must stop after the last page")
		start, end := min(page*size, len(matches)), min((page+1)*size, len(matches))
		fmt.Fprintf(w, `{"data":[%s]}`, strings.Join(matches[start:end], ","))
	}
}

// openTestAPIKey validates and opens the ephemeral resource through the provider server, as Terraform does.
func openTestAPIKey(t *testing.T, handler http.HandlerFunc, config map[string]any) (map[string]tftypes.Value, []*tfprotov6.Diagnostic) {
	t.Helper()
	ctx := context.Background()
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)

	server := providerserver.NewProtocol6(New())()
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	schema := schemas.EphemeralResourceSchemas["datadog_api_key"]
	require.NotNil(t, schema, "the provider must register the ephemeral resource")

	dynamicValue := func(schema *tfprotov6.Schema, config map[string]any) *tfprotov6.DynamicValue {
		objectType := schema.ValueType().(tftypes.Object)
		values := map[string]tftypes.Value{}
		for name, attributeType := range objectType.AttributeTypes {
			values[name] = tftypes.NewValue(attributeType, config[name])
		}
		value, err := tfprotov6.NewDynamicValue(objectType, tftypes.NewValue(objectType, values))
		require.NoError(t, err)
		return &value
	}

	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: dynamicValue(schemas.Provider, map[string]any{
		"api_key": "configured-api-key", "app_key": "configured-app-key", "api_url": api.URL, "validate": "false", "http_client_retry_enabled": "false",
	})})
	require.NoError(t, err)
	require.Empty(t, configured.Diagnostics)

	resourceConfig := dynamicValue(schema, config)
	validated, err := server.ValidateEphemeralResourceConfig(ctx, &tfprotov6.ValidateEphemeralResourceConfigRequest{TypeName: "datadog_api_key", Config: resourceConfig})
	require.NoError(t, err)
	if len(validated.Diagnostics) > 0 {
		return nil, validated.Diagnostics
	}

	opened, err := server.OpenEphemeralResource(ctx, &tfprotov6.OpenEphemeralResourceRequest{TypeName: "datadog_api_key", Config: resourceConfig})
	require.NoError(t, err)
	if len(opened.Diagnostics) > 0 {
		return nil, opened.Diagnostics
	}
	result, err := opened.Result.Unmarshal(schema.ValueType())
	require.NoError(t, err)
	values := map[string]tftypes.Value{}
	require.NoError(t, result.As(&values))
	return values, nil
}

func requireTestAPIKey(t *testing.T, values map[string]tftypes.Value, key testAPIKey) {
	t.Helper()
	require.Equal(t, map[string]tftypes.Value{
		"id":                         tftypes.NewValue(tftypes.String, key.id),
		"name":                       tftypes.NewValue(tftypes.String, key.name),
		"key":                        tftypes.NewValue(tftypes.String, testAPIKeyValue),
		"remote_config_read_enabled": tftypes.NewValue(tftypes.Bool, true),
	}, values)
}

func requireTestAPIKeyError(t *testing.T, diagnostics []*tfprotov6.Diagnostic, expected string) {
	t.Helper()
	require.Len(t, diagnostics, 1)
	message := diagnostics[0].Summary + ": " + diagnostics[0].Detail
	require.Contains(t, message, expected)
	require.NotContains(t, message, testAPIKeyValue)
}

func TestEphemeralAPIKeyLookup(t *testing.T) {
	prod := testAPIKey{"id-prod", "prod"}
	var similar []testAPIKey
	for i := range 100 {
		similar = append(similar, testAPIKey{fmt.Sprintf("id-%d", i), fmt.Sprintf("a-prod-%d", i)})
	}

	for name, tc := range map[string]struct {
		keys          []testAPIKey
		config        map[string]any
		expectedError string
	}{
		"by id":                                  {keys: []testAPIKey{{"id-other", "other"}, prod}, config: map[string]any{"id": "id-prod"}},
		"by id not found":                        {keys: []testAPIKey{prod}, config: map[string]any{"id": "id-missing"}, expectedError: "API key not found"},
		"exact name wins over substring matches": {keys: []testAPIKey{{"id-eu", "prod-eu"}, prod, {"id-us", "prod-us"}}, config: map[string]any{"name": "prod"}},
		"exact name on page two":                 {keys: append(slices.Clone(similar), prod), config: map[string]any{"name": "prod"}},
		"same key listed on two pages":           {keys: append(slices.Clone(similar[1:]), prod, prod), config: map[string]any{"name": "prod"}},
		"one full page of substring matches":     {keys: similar, config: map[string]any{"name": "prod"}, expectedError: `No API key is named "prod"`},
		"name without matches":                   {config: map[string]any{"name": "prod"}, expectedError: `No API key is named "prod"`},
		"duplicate name":                         {keys: []testAPIKey{prod, {"id-prod-2", "prod"}}, config: map[string]any{"name": "prod"}, expectedError: `2 API keys are named "prod" (id-prod, id-prod-2)`},
		"id and name":                            {keys: []testAPIKey{prod}, config: map[string]any{"id": "id-prod", "name": "prod"}, expectedError: "Exactly one of these attributes must be configured: [id,name]"},
		"neither id nor name":                    {keys: []testAPIKey{prod}, expectedError: "Exactly one of these attributes must be configured: [id,name]"},
		"empty id":                               {keys: []testAPIKey{prod}, config: map[string]any{"id": ""}, expectedError: "string length must be at least 1"},
		"empty name":                             {keys: []testAPIKey{{"id-unnamed", ""}}, config: map[string]any{"name": ""}, expectedError: "string length must be at least 1"},
	} {
		t.Run(name, func(t *testing.T) {
			values, diagnostics := openTestAPIKey(t, testAPIKeysHandler(t, tc.keys), tc.config)
			if tc.expectedError != "" {
				requireTestAPIKeyError(t, diagnostics, tc.expectedError)
				return
			}
			require.Empty(t, diagnostics)
			requireTestAPIKey(t, values, prod)
		})
	}
}

func TestEphemeralAPIKeyListError(t *testing.T) {
	_, diagnostics := openTestAPIKey(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"errors":["Forbidden"]}`, http.StatusForbidden)
	}, map[string]any{"name": "prod"})
	requireTestAPIKeyError(t, diagnostics, "error listing API keys: 403 Forbidden")
}

func TestEphemeralAPIKeyUnusableResponse(t *testing.T) {
	for name, tc := range map[string]struct{ body, expectedError string }{
		"missing key":        {`{"data":{"id":"id-prod","type":"api_keys","attributes":{"name":"prod"}}}`, "did not return the value of API key id-prod"},
		"empty key":          {`{"data":{"id":"id-prod","type":"api_keys","attributes":{"name":"prod","key":""}}}`, "did not return the value of API key id-prod"},
		"truncated response": {`{"data":{"id":"id-prod","type":"api_keys","attributes":{"key":"` + testAPIKeyValue + `"`, "response for API key id-prod could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			_, diagnostics := openTestAPIKey(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.body)
			}, map[string]any{"id": "id-prod"})
			requireTestAPIKeyError(t, diagnostics, tc.expectedError)
		})
	}
}

func TestEphemeralAPIKeyIsNotLogged(t *testing.T) {
	t.Setenv("TF_LOG", "DEBUG")
	var logs bytes.Buffer
	output := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(output) })

	prod := testAPIKey{"id-prod", "prod"}
	values, diagnostics := openTestAPIKey(t, testAPIKeysHandler(t, []testAPIKey{prod}), map[string]any{"name": "prod"})
	require.Empty(t, diagnostics)
	requireTestAPIKey(t, values, prod)
	require.NotContains(t, logs.String(), testAPIKeyValue)
}
