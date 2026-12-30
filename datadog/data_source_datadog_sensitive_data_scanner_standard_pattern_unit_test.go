package datadog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	datadogClient "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestSensitiveDataScannerStandardPatternFilter(t *testing.T) {
	const multipleResults = "Your query returned more than one result, please try a more specific search criteria"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/api/v2/sensitive-data-scanner/config/standard-patterns" {
			t.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"data": [
			{"id": "cyprus-tax", "type": "sensitive_data_scanner_standard_pattern", "attributes": {"name": "Cyprus Tax Identification Number Scanner"}},
			{"id": "us-tax", "type": "sensitive_data_scanner_standard_pattern", "attributes": {"name": "US Tax Identification Number Scanner"}},
			{"id": "duplicate-1", "type": "sensitive_data_scanner_standard_pattern", "attributes": {"name": "Duplicate Scanner"}},
			{"id": "duplicate-2", "type": "sensitive_data_scanner_standard_pattern", "attributes": {"name": "Duplicate Scanner"}}
		]}`))
		if err != nil {
			t.Errorf("writing response: %v", err)
		}
	}))
	defer server.Close()

	config := datadogClient.NewConfiguration()
	config.Servers = datadogClient.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	providerConfig := &ProviderConfiguration{
		DatadogApiInstances: &utils.ApiInstances{HttpClient: datadogClient.NewAPIClient(config)},
		Auth:                context.Background(),
	}

	for _, tc := range []struct {
		name      string
		filter    string
		wantID    string
		wantName  string
		wantError string
	}{
		{name: "exact name wins over a longer name containing it", filter: "US Tax Identification Number Scanner", wantID: "us-tax", wantName: "US Tax Identification Number Scanner"},
		{name: "partial filter with one match", filter: "cyprus tax", wantID: "cyprus-tax", wantName: "Cyprus Tax Identification Number Scanner"},
		{name: "ambiguous partial filter", filter: "Tax Identification", wantError: multipleResults},
		{name: "exact name differing in case stays ambiguous", filter: "us tax identification number scanner", wantError: multipleResults},
		{name: "several patterns with the exact name", filter: "Duplicate Scanner", wantError: multipleResults},
		{name: "no match", filter: "foobarbaz", wantError: "Couldn't find the standard pattern with name foobarbaz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataSource := dataSourceDatadogSensitiveDataScannerStandardPattern()
			data := schema.TestResourceDataRaw(t, dataSource.SchemaMap(), map[string]interface{}{"filter": tc.filter})

			diags := dataSource.ReadContext(context.Background(), data, providerConfig)
			if tc.wantError != "" {
				require.Len(t, diags, 1)
				require.Equal(t, tc.wantError, diags[0].Summary)
				require.Empty(t, data.Id())
				return
			}
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, tc.wantID, data.Id())
			require.Equal(t, tc.wantName, data.Get("name"))
		})
	}
}
