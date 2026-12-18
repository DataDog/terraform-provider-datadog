package fwprovider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const apmRetentionFiltersWithUnknownFilterTypePayload = `{
  "data": [
    {
      "id": "filter-sampling-1",
      "type": "apm_retention_filter",
      "attributes": {
        "name": "Sampling Filter",
        "rate": 1.0,
        "enabled": true,
        "filter_type": "spans-sampling-processor",
        "filter": {"query": "service:web"}
      }
    },
    {
      "id": "filter-aiguard-2",
      "type": "apm_retention_filter",
      "attributes": {
        "name": "AI Guard Default",
        "rate": 1.0,
        "enabled": true,
        "filter_type": "spans-aiguard-sampling-processor",
        "filter": {"query": "*"}
      }
    },
    {
      "id": "filter-errors-3",
      "type": "apm_retention_filter",
      "attributes": {
        "name": "Errors Default",
        "rate": 1.0,
        "enabled": true,
        "filter_type": "spans-errors-sampling-processor",
        "filter": {"query": "status:error"}
      }
    }
  ]
}`

func newTestAPMRetentionFiltersAPI(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *datadogV2.APMRetentionFiltersApi) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()

	return server, datadogV2.NewAPMRetentionFiltersApi(datadog.NewAPIClient(config))
}

func TestCheckRetentionFiltersOrderResponseAllowsUnparsedFilterAttributesWithID(t *testing.T) {
	t.Parallel()

	var resp datadogV2.RetentionFiltersResponse
	require.NoError(t, json.Unmarshal([]byte(apmRetentionFiltersWithUnknownFilterTypePayload), &resp))

	require.Nil(t, resp.UnparsedObject)
	require.Len(t, resp.Data, 3)
	assert.Equal(t, "filter-aiguard-2", resp.Data[1].Id)
	assert.NotNil(t, resp.Data[1].UnparsedObject, "unknown filter_type must populate UnparsedObject on the filter element")
	assert.NotNil(t, resp.Data[1].Attributes.UnparsedObject, "unknown filter_type must populate UnparsedObject on attributes")

	assert.NoError(t, checkRetentionFiltersOrderResponse(resp))
	assert.Equal(t, []types.String{
		types.StringValue("filter-sampling-1"),
		types.StringValue("filter-aiguard-2"),
		types.StringValue("filter-errors-3"),
	}, GetApmFilterIds(resp))
}

func TestApmRetentionFiltersOrderResourceReadWithUnknownFilterType(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		statusCode     int
		payload        string
		wantError      bool
		wantErrContain string
		wantRemoved    bool
		wantFilterIDs  []string
	}{
		"unknown filter_type preserves order and IDs": {
			statusCode:    http.StatusOK,
			payload:       apmRetentionFiltersWithUnknownFilterTypePayload,
			wantFilterIDs: []string{"filter-sampling-1", "filter-aiguard-2", "filter-errors-3"},
		},
		"unknown resource type still preserves ID when populated": {
			statusCode:    http.StatusOK,
			payload:       `{"data":[{"id":"filter-unknown-type","type":"future_filter_type","attributes":{"name":"Future","rate":1.0,"enabled":true,"filter_type":"spans-sampling-processor","filter":{"query":"*"}}}]}`,
			wantFilterIDs: []string{"filter-unknown-type"},
		},
		"malformed top-level response fails instead of clearing state": {
			statusCode:     http.StatusOK,
			payload:        `{"data":"invalid"}`,
			wantError:      true,
			wantErrContain: "response contains unparsedObject",
		},
		"filter missing required id fails as unparsed": {
			statusCode:     http.StatusOK,
			payload:        `{"data":[{"type":"apm_retention_filter","attributes":{"name":"Missing ID","rate":1.0,"enabled":true,"filter_type":"spans-aiguard-sampling-processor","filter":{"query":"*"}}}]}`,
			wantError:      true,
			wantErrContain: "response contains unparsedObject",
		},
		"404 removes resource from state": {
			statusCode:  http.StatusNotFound,
			payload:     `{"errors":["not found"]}`,
			wantRemoved: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()

			_, api := newTestAPMRetentionFiltersAPI(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/v2/apm/config/retention-filters", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.payload))
			})

			res := &ApmRetentionFiltersOrderResource{Api: api, Auth: ctx}
			var schemaResp resource.SchemaResponse
			res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
			require.False(t, schemaResp.Diagnostics.HasError())

			priorState := tfsdk.State{Schema: schemaResp.Schema}
			require.False(t, priorState.Set(ctx, &ApmRetentionFiltersOrderModel{
				ID:        types.StringValue("filtersOrderID"),
				FilterIds: []types.String{types.StringValue("prior-id")},
			}).HasError())

			readResp := resource.ReadResponse{State: priorState}
			res.Read(ctx, resource.ReadRequest{State: priorState}, &readResp)

			if tc.wantError {
				require.True(t, readResp.Diagnostics.HasError())
				assert.Equal(t, tc.wantErrContain, readResp.Diagnostics.Errors()[0].Summary())
				assert.True(t, readResp.State.Raw.Equal(priorState.Raw), "failed Read must preserve prior state")
				return
			}

			require.False(t, readResp.Diagnostics.HasError(), "unexpected diagnostics: %v", readResp.Diagnostics)
			if tc.wantRemoved {
				assert.True(t, readResp.State.Raw.IsNull(), "404 must remove resource from state")
				return
			}

			var got ApmRetentionFiltersOrderModel
			require.False(t, readResp.State.Get(ctx, &got).HasError())
			assert.Equal(t, "filtersOrderID", got.ID.ValueString())
			gotIDs := make([]string, len(got.FilterIds))
			for i, id := range got.FilterIds {
				gotIDs[i] = id.ValueString()
			}
			assert.Equal(t, tc.wantFilterIDs, gotIDs)
		})
	}
}

func TestApmRetentionFiltersOrderResourceCreateAndUpdateWithUnknownFilterType(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var reorderCalls int
	_, api := newTestAPMRetentionFiltersAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/v2/apm/config/retention-filters-execution-order":
			reorderCalls++
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/apm/config/retention-filters":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(apmRetentionFiltersWithUnknownFilterTypePayload))
		default:
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	})

	res := &ApmRetentionFiltersOrderResource{Api: api, Auth: ctx}
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError())

	desiredIDs := []types.String{
		types.StringValue("filter-sampling-1"),
		types.StringValue("filter-aiguard-2"),
		types.StringValue("filter-errors-3"),
	}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &ApmRetentionFiltersOrderModel{
		ID:        types.StringUnknown(),
		FilterIds: desiredIDs,
	}).HasError())

	createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Create(ctx, resource.CreateRequest{Plan: plan}, &createResp)
	require.False(t, createResp.Diagnostics.HasError(), "unexpected create diagnostics: %v", createResp.Diagnostics)

	var created ApmRetentionFiltersOrderModel
	require.False(t, createResp.State.Get(ctx, &created).HasError())
	assert.Equal(t, "filtersOrderID", created.ID.ValueString())
	assert.Equal(t, desiredIDs, created.FilterIds)

	updateResp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Update(ctx, resource.UpdateRequest{Plan: plan, State: createResp.State}, &updateResp)
	require.False(t, updateResp.Diagnostics.HasError(), "unexpected update diagnostics: %v", updateResp.Diagnostics)

	var updated ApmRetentionFiltersOrderModel
	require.False(t, updateResp.State.Get(ctx, &updated).HasError())
	assert.Equal(t, "filtersOrderID", updated.ID.ValueString())
	assert.Equal(t, desiredIDs, updated.FilterIds)
	assert.Equal(t, 2, reorderCalls)
}

func TestApmRetentionFiltersOrderDataSourceReadWithUnknownFilterType(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	_, api := newTestAPMRetentionFiltersAPI(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/v2/apm/config/retention-filters", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(apmRetentionFiltersWithUnknownFilterTypePayload))
	})

	ds := &datadogApmRetentionFiltersOrderDataSource{Api: api, Auth: ctx}
	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError())

	configPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, configPlan.Set(ctx, &ApmRetentionFiltersOrderModel{}).HasError())
	config := tfsdk.Config{Raw: configPlan.Raw, Schema: schemaResp.Schema}

	readResp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	ds.Read(ctx, datasource.ReadRequest{Config: config}, &readResp)
	require.False(t, readResp.Diagnostics.HasError(), "unexpected diagnostics: %v", readResp.Diagnostics)

	var got ApmRetentionFiltersOrderModel
	require.False(t, readResp.State.Get(ctx, &got).HasError())
	assert.Equal(t, "apm-retention-filters", got.ID.ValueString())
	assert.Equal(t, []types.String{
		types.StringValue("filter-sampling-1"),
		types.StringValue("filter-aiguard-2"),
		types.StringValue("filter-errors-3"),
	}, got.FilterIds)
}
