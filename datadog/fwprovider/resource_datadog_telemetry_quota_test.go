package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const telemetryQuotaTestPath = "/api/v2/governance/telemetry_quotas"

func telemetryQuotaTestResource(t *testing.T, handler http.HandlerFunc) *telemetryQuotaResource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	cfg := datadog.NewConfiguration()
	cfg.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	cfg.RetryConfiguration.EnableRetry = true
	cfg.RetryConfiguration.MaxRetries = 1
	cfg.RetryConfiguration.BackOffBase = 0
	cfg.RetryConfiguration.RetryJitter = 0
	for _, op := range []string{"v2.CreateTelemetryQuota", "v2.GetTelemetryQuota", "v2.UpdateTelemetryQuota", "v2.DeleteTelemetryQuota"} {
		cfg.SetUnstableOperationEnabled(op, true)
	}
	r := &telemetryQuotaResource{}
	var response resource.ConfigureResponse
	r.Configure(context.Background(), resource.ConfigureRequest{ProviderData: &FrameworkProvider{Auth: context.Background(), DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(cfg)}}}, &response)
	require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
	require.True(t, cfg.RetryConfiguration.EnableRetry, "resource must not mutate shared retry configuration")
	return r
}

func telemetryQuotaTestState(t *testing.T, m telemetryQuotaModel) tfsdk.State {
	t.Helper()
	state := tfsdk.State{Schema: telemetryQuotaSchema()}
	require.False(t, state.Set(context.Background(), &m).HasError())
	return state
}

func telemetryQuotaTestPlan(t *testing.T, m telemetryQuotaModel) tfsdk.Plan {
	t.Helper()
	return tfsdk.Plan{Schema: telemetryQuotaSchema(), Raw: telemetryQuotaTestState(t, m).Raw}
}

// telemetryQuotaTestReply writes a quota response. Create and update responses don't include status.
func telemetryQuotaTestReply(w http.ResponseWriter, status int, attributes string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"data":{"id":%q,"type":"telemetry_quota","attributes":{
		"origin":"logs","granularity":"daily","created_at":"2026-12-16T10:00:00Z","updated_at":"2026-12-16T11:00:00Z",
		"created_by":"11111111-2222-3333-4444-555555555555","notification_thresholds":[],%s}}}`, telemetryQuotaTestID, attributes)
}

func TestTelemetryQuotaLifecycle(t *testing.T) {
	ctx := context.Background()
	var calls []string
	var patchBody map[string]interface{}
	r := telemetryQuotaTestResource(t, func(w http.ResponseWriter, req *http.Request) {
		calls = append(calls, req.Method+" "+req.URL.Path)
		switch req.Method {
		case http.MethodPost:
			require.Equal(t, telemetryQuotaTestPath, req.URL.Path)
			telemetryQuotaTestReply(w, http.StatusCreated, `"name":"quota","limit":1000,"enabled":false,"sampling_rate":50,"sampling_threshold":100`)
		case http.MethodGet:
			require.Equal(t, telemetryQuotaTestPath+"/"+telemetryQuotaTestID, req.URL.Path)
			if patchBody == nil {
				telemetryQuotaTestReply(w, http.StatusOK, `"name":"quota","limit":1000,"enabled":false,"sampling_rate":50,"sampling_threshold":100,"status":"disabled"`)
			} else {
				telemetryQuotaTestReply(w, http.StatusOK, `"name":"quota","limit":2000,"enabled":false,"status":"disabled"`)
			}
		case http.MethodPatch:
			require.Equal(t, telemetryQuotaTestPath+"/"+telemetryQuotaTestID, req.URL.Path)
			require.NoError(t, json.NewDecoder(req.Body).Decode(&patchBody))
			telemetryQuotaTestReply(w, http.StatusOK, `"name":"quota","limit":2000,"enabled":false`)
		case http.MethodDelete:
			require.Equal(t, telemetryQuotaTestPath+"/"+telemetryQuotaTestID, req.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request %s %s", req.Method, req.URL.Path)
		}
	})

	m := telemetryQuotaTestModel()
	m.DroppingThreshold = types.Int64Null()
	m.ID = types.StringUnknown()
	m.Status = types.StringUnknown()
	m.CreatedBy = types.StringUnknown()
	m.CreatedAt = types.StringUnknown()
	m.UpdatedAt = types.StringUnknown()
	created := resource.CreateResponse{State: tfsdk.State{Schema: telemetryQuotaSchema()}}
	r.Create(ctx, resource.CreateRequest{Plan: telemetryQuotaTestPlan(t, m)}, &created)
	require.False(t, created.Diagnostics.HasError(), "%v", created.Diagnostics)
	var got telemetryQuotaModel
	require.False(t, created.State.Get(ctx, &got).HasError())
	require.Equal(t, telemetryQuotaTestID, got.ID.ValueString())
	require.Equal(t, "disabled", got.Status.ValueString(), "create reads status with a GET")
	require.True(t, got.NotificationThresholds.IsNull())

	read := resource.ReadResponse{State: created.State}
	r.Read(ctx, resource.ReadRequest{State: created.State}, &read)
	require.False(t, read.Diagnostics.HasError(), "%v", read.Diagnostics)

	// Raise the limit and turn sampling off.
	plan := got
	plan.Limit = types.Int64Value(2000)
	plan.SamplingRate = types.Int64Null()
	plan.SamplingThreshold = types.Int64Null()
	plan.Status = types.StringUnknown()
	plan.UpdatedAt = types.StringUnknown()
	updated := resource.UpdateResponse{State: read.State}
	r.Update(ctx, resource.UpdateRequest{State: read.State, Plan: telemetryQuotaTestPlan(t, plan)}, &updated)
	require.False(t, updated.Diagnostics.HasError(), "%v", updated.Diagnostics)
	require.Equal(t, map[string]interface{}{"limit": float64(2000), "sampling_rate": float64(0), "sampling_threshold": float64(0)},
		patchBody["data"].(map[string]interface{})["attributes"])
	require.False(t, updated.State.Get(ctx, &got).HasError())
	require.Equal(t, int64(2000), got.Limit.ValueInt64())
	require.True(t, got.SamplingRate.IsNull())
	require.Equal(t, "disabled", got.Status.ValueString())

	deleted := resource.DeleteResponse{State: updated.State}
	r.Delete(ctx, resource.DeleteRequest{State: updated.State}, &deleted)
	require.False(t, deleted.Diagnostics.HasError(), "%v", deleted.Diagnostics)

	item := telemetryQuotaTestPath + "/" + telemetryQuotaTestID
	require.Equal(t, []string{
		"POST " + telemetryQuotaTestPath, "GET " + item, "GET " + item, "PATCH " + item, "GET " + item, "DELETE " + item,
	}, calls)
}

func TestTelemetryQuotaUpdateWithoutChangesKeepsComputedValues(t *testing.T) {
	calls := 0
	r := telemetryQuotaTestResource(t, func(w http.ResponseWriter, req *http.Request) {
		calls++
		require.Equal(t, http.MethodGet, req.Method, "no PATCH is sent when nothing changed")
		telemetryQuotaTestReply(w, http.StatusOK, `"name":"quota","limit":1000,"enabled":false,"status":"ok"`)
	})
	state := telemetryQuotaTestState(t, telemetryQuotaTestModel())
	plan := telemetryQuotaTestModel()
	plan.Status = types.StringUnknown()
	plan.UpdatedAt = types.StringUnknown()
	resp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{State: state, Plan: telemetryQuotaTestPlan(t, plan)}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	var got telemetryQuotaModel
	require.False(t, resp.State.Get(context.Background(), &got).HasError())
	require.Equal(t, "2026-12-16T10:00:00Z", got.UpdatedAt.ValueString())
	require.Equal(t, "ok", got.Status.ValueString())
	require.Equal(t, 1, calls)
}

func TestTelemetryQuotaCreateFailuresDontRetry(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			r := telemetryQuotaTestResource(t, func(w http.ResponseWriter, req *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				fmt.Fprint(w, `{"errors":[{"status":"409","title":"Conflict","detail":"exists"}]}`)
			})
			m := telemetryQuotaTestModel()
			m.ID = types.StringUnknown()
			resp := resource.CreateResponse{State: tfsdk.State{Schema: telemetryQuotaSchema()}}
			r.Create(context.Background(), resource.CreateRequest{Plan: telemetryQuotaTestPlan(t, m)}, &resp)
			require.True(t, resp.Diagnostics.HasError())
			require.Equal(t, 1, calls)
			require.True(t, resp.State.Raw.IsNull())
			if status == http.StatusConflict {
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "same origin, granularity, and scope")
			}
		})
	}
}

func TestTelemetryQuotaCreateKeepsQuotaWhenStatusReadFails(t *testing.T) {
	r := telemetryQuotaTestResource(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"errors":["forbidden"]}`)
			return
		}
		telemetryQuotaTestReply(w, http.StatusCreated, `"name":"quota","limit":1000,"enabled":false`)
	})
	m := telemetryQuotaTestModel()
	m.SamplingRate = types.Int64Null()
	m.SamplingThreshold = types.Int64Null()
	m.DroppingThreshold = types.Int64Null()
	m.ID = types.StringUnknown()
	m.Status = types.StringUnknown()
	resp := resource.CreateResponse{State: tfsdk.State{Schema: telemetryQuotaSchema()}}
	r.Create(context.Background(), resource.CreateRequest{Plan: telemetryQuotaTestPlan(t, m)}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	require.Equal(t, 1, resp.Diagnostics.WarningsCount())
	var got telemetryQuotaModel
	require.False(t, resp.State.Get(context.Background(), &got).HasError())
	require.Equal(t, telemetryQuotaTestID, got.ID.ValueString())
	require.True(t, got.Status.IsNull())
}

func TestTelemetryQuotaReadDeleteMissingAndForbidden(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			r := telemetryQuotaTestResource(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				fmt.Fprint(w, `{"errors":["unavailable"]}`)
			})
			state := telemetryQuotaTestState(t, telemetryQuotaTestModel())
			read := resource.ReadResponse{State: state}
			r.Read(context.Background(), resource.ReadRequest{State: state}, &read)
			require.Equal(t, status == http.StatusForbidden, read.Diagnostics.HasError())
			require.Equal(t, status == http.StatusNotFound, read.State.Raw.IsNull())
			del := resource.DeleteResponse{State: state}
			r.Delete(context.Background(), resource.DeleteRequest{State: state}, &del)
			require.Equal(t, status == http.StatusForbidden, del.Diagnostics.HasError())
		})
	}
}

func TestTelemetryQuotaImport(t *testing.T) {
	r := &telemetryQuotaResource{}
	empty := telemetryQuotaModel{NotificationThresholds: types.ListNull(telemetryQuotaNotificationThresholdObjectType)}

	resp := resource.ImportStateResponse{State: telemetryQuotaTestState(t, empty)}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: telemetryQuotaTestID}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	var m telemetryQuotaModel
	require.False(t, resp.State.Get(context.Background(), &m).HasError())
	require.Equal(t, telemetryQuotaTestID, m.ID.ValueString())

	resp = resource.ImportStateResponse{State: telemetryQuotaTestState(t, empty)}
	r.ImportState(context.Background(), resource.ImportStateRequest{ID: "logs/daily"}, &resp)
	require.True(t, resp.Diagnostics.HasError())
	require.True(t, strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "quota UUID"))
}
