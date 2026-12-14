package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestAmazonOpenSearchDestinationExpandFlattenRoundTrip(t *testing.T) {
	ctx := context.Background()
	inputs, _ := types.ListValueFrom(ctx, types.StringType, []string{"source-1"})
	dest := &destinationModel{
		Id:     types.StringValue("aos-dest-1"),
		Inputs: inputs,
	}
	src := &amazonOpenSearchDestinationModel{
		BulkIndex:      types.StringNull(),
		EndpointUrlKey: types.StringValue("AMAZON_OPENSEARCH_ENDPOINT_URL"),
		Auth: []amazonOpenSearchAuthModel{{
			Strategy:    types.StringValue("basic"),
			AwsRegion:   types.StringNull(),
			AssumeRole:  types.StringNull(),
			ExternalId:  types.StringNull(),
			SessionName: types.StringNull(),
			UsernameKey: types.StringValue("AMAZON_OPENSEARCH_USERNAME"),
			PasswordKey: types.StringValue("AMAZON_OPENSEARCH_PASSWORD"),
		}},
		DataStream: []opensearchDestinationDataStreamModel{{
			Dtype:     types.StringValue("logs"),
			Dataset:   types.StringValue("{{log_types}}"),
			Namespace: types.StringValue("default"),
		}},
	}

	item := expandAmazonOpenSearchDestination(ctx, dest, src)
	body, err := json.Marshal(item.ObservabilityPipelineAmazonOpenSearchDestination)
	require.NoError(t, err)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &payload))
	require.Equal(t, "AMAZON_OPENSEARCH_ENDPOINT_URL", payload["endpoint_url_key"])
	require.Equal(t, map[string]interface{}{
		"dtype":     "logs",
		"dataset":   "{{log_types}}",
		"namespace": "default",
	}, payload["data_stream"])
	require.Equal(t, map[string]interface{}{
		"strategy":     "basic",
		"username_key": "AMAZON_OPENSEARCH_USERNAME",
		"password_key": "AMAZON_OPENSEARCH_PASSWORD",
	}, payload["auth"])

	var apiDest datadogV2.ObservabilityPipelineAmazonOpenSearchDestination
	require.NoError(t, json.Unmarshal(body, &apiDest))
	require.Nil(t, apiDest.UnparsedObject)
	require.Empty(t, apiDest.AdditionalProperties)
	require.Empty(t, apiDest.Auth.AdditionalProperties)

	flattened := flattenAmazonOpenSearchDestination(&apiDest)
	require.Equal(t, src, flattened)
}

func TestAmazonOpenSearchDestinationFlattenWithoutAuth(t *testing.T) {
	var apiDest datadogV2.ObservabilityPipelineAmazonOpenSearchDestination
	require.NoError(t, json.Unmarshal([]byte(`{
		"id": "aos-dest-1",
		"inputs": ["source-1"],
		"type": "amazon_opensearch",
		"endpoint_url_key": "AMAZON_OPENSEARCH_ENDPOINT_URL",
		"bulk_index": "logs"
	}`), &apiDest))

	flattened := flattenAmazonOpenSearchDestination(&apiDest)
	require.Nil(t, flattened.Auth)
	require.Equal(t, types.StringValue("AMAZON_OPENSEARCH_ENDPOINT_URL"), flattened.EndpointUrlKey)
	require.Equal(t, types.StringValue("logs"), flattened.BulkIndex)
}

func TestDatadogLogsDestinationRouteNameRoundTrip(t *testing.T) {
	ctx := context.Background()
	inputs, diags := types.ListValueFrom(ctx, types.StringType, []string{"source-1"})
	require.False(t, diags.HasError())
	dest := &destinationModel{
		Id:     types.StringValue("datadog-logs-destination"),
		Inputs: inputs,
	}
	src := &datadogLogsDestinationModel{
		Routes: []datadogLogsDestinationRouteModel{{
			RouteId:   types.StringValue("route-us1"),
			Name:      types.StringValue("Production logs"),
			Include:   types.StringValue("service:api"),
			Site:      types.StringValue("us1"),
			ApiKeyKey: types.StringValue("API_KEY_IDENT"),
		}},
	}

	item := expandDatadogLogsDestination(ctx, dest, src)
	apiDestination := item.ObservabilityPipelineDatadogLogsDestination
	require.NotNil(t, apiDestination)
	payload, err := json.Marshal(apiDestination)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"id": "datadog-logs-destination",
		"type": "datadog_logs",
		"inputs": ["source-1"],
		"routes": [{
			"route_id": "route-us1",
			"name": "Production logs",
			"include": "service:api",
			"site": "us1",
			"api_key_key": "API_KEY_IDENT"
		}]
	}`, string(payload))

	var destination datadogV2.ObservabilityPipelineDatadogLogsDestination
	require.NoError(t, json.Unmarshal(payload, &destination))
	flattened := flattenDatadogLogsDestination(ctx, &destination)
	require.Equal(t, src, flattened)
}

func TestObservabilityPipelineUIMetadataExpand(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name        string
		metadata    types.String
		wantPresent bool
	}{
		{"null", types.StringNull(), false},
		{"unknown", types.StringUnknown(), false},
		{"empty_object", types.StringValue("e30="), true},
		{"opaque", types.StringValue("eyJzaGFyZWRQcm9jZXNzb3JHcm91cElkIjoiZ3JvdXAtMSJ9\r\n"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := observabilityPipelineUIMetadataModel(t, tc.metadata)
			payload, diags := expandPipeline(ctx, state)
			require.False(t, diags.HasError(), "%v", diags)
			body, err := json.Marshal(payload)
			require.NoError(t, err)
			config := observabilityPipelineUIMetadataWireConfig(t, body)
			if tc.wantPresent {
				require.Equal(t, tc.metadata.ValueString(), config["ui_metadata"])
			} else {
				require.NotContains(t, config, "ui_metadata")
			}
		})
	}
}

func TestObservabilityPipelineUIMetadataReadAndUpdate(t *testing.T) {
	ctx := context.Background()
	metadata := types.StringValue("eyJzaGFyZWRQcm9jZXNzb3JHcm91cElkIjoiZ3JvdXAtMSJ9\r\n")
	state := observabilityPipelineUIMetadataModel(t, metadata)
	payload, diags := expandPipeline(ctx, state)
	require.False(t, diags.HasError(), "%v", diags)
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	var response datadogV2.ObservabilityPipeline
	require.NoError(t, json.Unmarshal(body, &response))

	imported := &observabilityPipelineModel{}
	flattenPipeline(ctx, imported, &response)
	require.Equal(t, metadata, imported.Config[0].UIMetadata)
	imported.Name = types.StringValue("renamed pipeline")
	updated, diags := expandPipeline(ctx, imported)
	require.False(t, diags.HasError(), "%v", diags)
	body, err = json.Marshal(updated)
	require.NoError(t, err)
	require.Equal(t, metadata.ValueString(), observabilityPipelineUIMetadataWireConfig(t, body)["ui_metadata"])
}

func TestObservabilityPipelineUIMetadataReadClearsAbsentValue(t *testing.T) {
	ctx := context.Background()
	responseState := observabilityPipelineUIMetadataModel(t, types.StringNull())
	payload, diags := expandPipeline(ctx, responseState)
	require.False(t, diags.HasError(), "%v", diags)
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	var response datadogV2.ObservabilityPipeline
	require.NoError(t, json.Unmarshal(body, &response))

	state := observabilityPipelineUIMetadataModel(t, types.StringValue("e30="))
	flattenPipeline(ctx, state, &response)
	require.True(t, state.Config[0].UIMetadata.IsNull())
	updated, diags := expandPipeline(ctx, state)
	require.False(t, diags.HasError(), "%v", diags)
	body, err = json.Marshal(updated)
	require.NoError(t, err)
	require.NotContains(t, observabilityPipelineUIMetadataWireConfig(t, body), "ui_metadata")
}

func TestObservabilityPipelineUIMetadataResponseDiags(t *testing.T) {
	metadata, changed := "private-invalid-ui-hint", "changed-ui-hint"
	for _, tc := range []struct {
		name      string
		requested *string
		returned  *string
		wantError bool
	}{
		{"omitted", nil, nil, false},
		{"computed", nil, &metadata, false},
		{"preserved", &metadata, &metadata, false},
		{"discarded", &metadata, nil, true},
		{"changed", &metadata, &changed, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := datadogV2.NewObservabilityPipelineConfigWithDefaults()
			response := datadogV2.NewObservabilityPipelineConfigWithDefaults()
			if tc.requested != nil {
				request.SetUiMetadata(*tc.requested)
			}
			if tc.returned != nil {
				response.SetUiMetadata(*tc.returned)
			}
			diags := pipelineUIMetadataResponseDiags(*request, *response)
			require.Equal(t, tc.wantError, diags.HasError())
			require.Zero(t, diags.WarningsCount())
			if tc.wantError {
				require.Equal(t, "UI metadata was not accepted", diags[0].Summary())
				require.Contains(t, diags[0].Detail(), "You can safely omit ui_metadata to use the value returned by the API.")
				require.NotContains(t, diags[0].Detail(), metadata)
				require.NotContains(t, diags[0].Detail(), changed)
			}
		})
	}
}

func observabilityPipelineUIMetadataModel(t *testing.T, metadata types.String) *observabilityPipelineModel {
	t.Helper()
	inputs, diags := types.ListValueFrom(context.Background(), types.StringType, []string{"source-1"})
	require.False(t, diags.HasError())
	return &observabilityPipelineModel{Name: types.StringValue("pipeline"), Config: []configModel{{
		UIMetadata:   metadata,
		Sources:      []*sourceModel{{Id: types.StringValue("source-1"), DatadogAgentSource: []*datadogAgentSourceModel{{}}}},
		Destinations: []*destinationModel{{Id: types.StringValue("destination-1"), Inputs: inputs, DatadogLogsDestination: []*datadogLogsDestinationModel{{}}}},
	}}}
}

func observabilityPipelineUIMetadataWireConfig(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var wire map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &wire))
	return wire["data"].(map[string]interface{})["attributes"].(map[string]interface{})["config"].(map[string]interface{})
}
