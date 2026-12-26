package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/go-cty/cty"
	ctyjson "github.com/hashicorp/go-cty/cty/json"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// The SDK passes nil instead of a map for a block that has only zero values. It does that only for a planned resource,
// so the test plans and applies over the plugin protocol.
func TestLogsIndexCreateWithEmptyFilter(t *testing.T) {
	for name, tc := range map[string]struct{ filter, exclusionFilters, wantFilter, wantExclusionFilters string }{
		"index filter": {
			filter:               `[{"query": ""}]`,
			exclusionFilters:     `[]`,
			wantFilter:           `{"query": ""}`,
			wantExclusionFilters: `[]`,
		},
		"exclusion filter": {
			filter:               `[{"query": "service:foo"}]`,
			exclusionFilters:     `[{"name": "all", "is_enabled": true, "filter": [{"query": ""}]}]`,
			wantFilter:           `{"query": "service:foo"}`,
			wantExclusionFilters: `[{"name": "all", "is_enabled": true, "filter": {"query": "", "sample_rate": 0}}]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var created struct {
				Filter           json.RawMessage `json:"filter"`
				ExclusionFilters json.RawMessage `json:"exclusion_filters"`
			}
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.Method == http.MethodPost {
					_ = json.Unmarshal(body, &created)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(body)
			}))
			defer api.Close()

			config := datadog.NewConfiguration()
			config.Servers = datadog.ServerConfigurations{{URL: api.URL}}
			config.OperationServers = nil
			r := resourceDatadogLogsIndex()
			provider := &schema.Provider{ResourcesMap: map[string]*schema.Resource{"datadog_logs_index": r}}
			provider.SetMeta(&ProviderConfiguration{
				DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(config)},
				Auth:                context.Background(),
			})
			server := schema.NewGRPCProviderServer(provider)

			ty := r.CoreConfigSchema().ImpliedType()
			value, err := ctyjson.Unmarshal([]byte(fmt.Sprintf(
				`{"name": "main", "daily_limit_reset": [], "filter": %s, "exclusion_filter": %s}`, tc.filter, tc.exclusionFilters)), ty)
			require.NoError(t, err)
			encodedConfig, err := msgpack.Marshal(value, ty)
			require.NoError(t, err)
			encodedNull, err := msgpack.Marshal(cty.NullVal(ty), ty)
			require.NoError(t, err)
			configured, prior := &tfprotov5.DynamicValue{MsgPack: encodedConfig}, &tfprotov5.DynamicValue{MsgPack: encodedNull}

			plan, err := server.PlanResourceChange(context.Background(), &tfprotov5.PlanResourceChangeRequest{
				TypeName: "datadog_logs_index", PriorState: prior, Config: configured, ProposedNewState: configured,
			})
			require.NoError(t, err)
			require.Empty(t, plan.Diagnostics)
			applied, err := server.ApplyResourceChange(context.Background(), &tfprotov5.ApplyResourceChangeRequest{
				TypeName: "datadog_logs_index", PriorState: prior, Config: configured,
				PlannedState: plan.PlannedState, PlannedPrivate: plan.PlannedPrivate,
			})
			require.NoError(t, err)
			require.Empty(t, applied.Diagnostics)
			require.JSONEq(t, tc.wantFilter, string(created.Filter))
			require.JSONEq(t, tc.wantExclusionFilters, string(created.ExclusionFilters))
		})
	}
}
