package datadog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func providerConfigurationWithTransport(transport roundTripFunc) *ProviderConfiguration {
	config := datadog.NewConfiguration()
	config.HTTPClient = &http.Client{Transport: transport}
	return &ProviderConfiguration{
		DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(config)},
		Auth:                context.Background(),
	}
}

func offline(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection reset by peer")
}

func TestResourceDatadogServiceDefinitionReadNetworkError(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceDatadogServiceDefinitionYAML().SchemaMap(), map[string]interface{}{})
	d.SetId("my-service")

	diags := resourceDatadogServiceDefinitionRead(context.Background(), d, providerConfigurationWithTransport(offline))

	if !diags.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	if d.Id() != "my-service" {
		t.Errorf("id = %q, the resource must stay in state", d.Id())
	}
}

func TestResourceDatadogServiceDefinitionReadRawNetworkError(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceDatadogServiceDefinitionYAML().SchemaMap(), map[string]interface{}{})
	d.SetId("my-service")
	transport := func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, rawServiceDefinitionPath) {
			return offline(r)
		}
		body := `{"data":{"attributes":{"meta":{"ingested-schema-version":"backstage.io/v1alpha1"},"schema":{}}}}`
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}

	diags := resourceDatadogServiceDefinitionRead(context.Background(), d, providerConfigurationWithTransport(transport))

	if !diags.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	if d.Id() != "my-service" {
		t.Errorf("id = %q, the resource must stay in state", d.Id())
	}
}

func TestResourceDatadogIntegrationSlackChannelReadNetworkError(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceDatadogIntegrationSlackChannel().SchemaMap(), map[string]interface{}{})
	d.SetId("my-account:#my-channel")

	diags := resourceDatadogIntegrationSlackChannelRead(context.Background(), d, providerConfigurationWithTransport(offline))

	if !diags.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	if d.Id() != "my-account:#my-channel" {
		t.Errorf("id = %q, the resource must stay in state", d.Id())
	}
}
