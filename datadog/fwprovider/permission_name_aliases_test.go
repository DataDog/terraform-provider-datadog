package fwprovider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync/atomic"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var testPermissionIDByName = map[string]string{
	"hosts_read":          "235",
	"infrastructure_read": "235",
	"dashboards_read":     "1",
	"monitors_read":       "2",
}

func sortedCopy(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}

func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	g, w := sortedCopy(got), sortedCopy(want)
	if len(g) != len(w) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range g {
		if g[i] != w[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestPreferPriorScopeNames(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		prior    []string
		returned []string
		want     []string
	}{
		{"old name in config, API returns new name", []string{"hosts_read", "dashboards_read"}, []string{"infrastructure_read", "dashboards_read"}, []string{"hosts_read", "dashboards_read"}},
		{"new name in config, API returns new name", []string{"infrastructure_read"}, []string{"infrastructure_read"}, []string{"infrastructure_read"}},
		{"new name in config, API echoes old name", []string{"infrastructure_read"}, []string{"hosts_read"}, []string{"infrastructure_read"}},
		{"scope added outside Terraform is stored as returned", []string{"dashboards_read"}, []string{"dashboards_read", "monitors_read"}, []string{"dashboards_read", "monitors_read"}},
		{"scope removed outside Terraform is dropped", []string{"hosts_read", "dashboards_read"}, []string{"infrastructure_read"}, []string{"hosts_read"}},
		{"both spellings in config, API returns one", []string{"hosts_read", "infrastructure_read"}, []string{"infrastructure_read"}, []string{"hosts_read", "infrastructure_read"}},
		{"returned name not in permission list", []string{"hosts_read"}, []string{"brand_new_scope"}, []string{"brand_new_scope"}},
		{"prior name not in permission list", []string{"unknown_scope"}, []string{"infrastructure_read"}, []string{"infrastructure_read"}},
		{"empty returned scopes", []string{"hosts_read"}, []string{}, []string{}},
		{"empty prior scopes", []string{}, []string{"infrastructure_read"}, []string{"infrastructure_read"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertStrings(t, preferPriorScopeNames(tc.prior, tc.returned, testPermissionIDByName), tc.want)
		})
	}
}

const testPermissionsResponse = `{"data":[
 {"id":"235","type":"permissions","attributes":{"name":"infrastructure_read","name_aliases":["infrastructure_read","hosts_read"]}},
 {"id":"1","type":"permissions","attributes":{"name":"dashboards_read","name_aliases":["dashboards_read"]}}
]}`

func newTestScopeNameResolver(t *testing.T, status int, body string) (scopeNameResolver, *int32) {
	t.Helper()
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/api/v2/permissions" || r.URL.Query().Get("include_scopes") != "true" {
			t.Errorf("unexpected request %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	cfg := datadog.NewConfiguration()
	cfg.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	cfg.OperationServers = nil
	cfg.HTTPClient = server.Client()
	cfg.RetryConfiguration.EnableRetry = false
	return scopeNameResolver{
		cache: &permissionAliasCache{},
		api:   datadogV2.NewRolesApi(datadog.NewAPIClient(cfg)),
		auth:  context.Background(),
	}, &calls
}

func stringSet(names ...string) types.Set {
	elems := make([]attr.Value, 0, len(names))
	for _, n := range names {
		elems = append(elems, types.StringValue(n))
	}
	return types.SetValueMust(types.StringType, elems)
}

func TestScopeNameResolver(t *testing.T) {
	t.Parallel()

	t.Run("keeps alias and fetches permissions once", func(t *testing.T) {
		t.Parallel()
		r, calls := newTestScopeNameResolver(t, http.StatusOK, testPermissionsResponse)
		for i := 0; i < 3; i++ {
			got := r.resolve(stringSet("hosts_read", "dashboards_read"), []string{"infrastructure_read", "dashboards_read"})
			assertStrings(t, got, []string{"hosts_read", "dashboards_read"})
		}
		if *calls != 1 {
			t.Fatalf("expected 1 permissions request, got %d", *calls)
		}
	})

	t.Run("does not fetch when API returns the prior scopes", func(t *testing.T) {
		t.Parallel()
		r, calls := newTestScopeNameResolver(t, http.StatusOK, testPermissionsResponse)
		assertStrings(t, r.resolve(stringSet("hosts_read"), []string{"hosts_read"}), []string{"hosts_read"})
		assertStrings(t, r.resolve(types.SetNull(types.StringType), []string{"infrastructure_read"}), []string{"infrastructure_read"})
		if *calls != 0 {
			t.Fatalf("expected no permissions request, got %d", *calls)
		}
	})

	t.Run("forbidden falls back to returned scopes and is not retried", func(t *testing.T) {
		t.Parallel()
		r, calls := newTestScopeNameResolver(t, http.StatusForbidden, `{"errors":["Forbidden"]}`)
		for i := 0; i < 2; i++ {
			got := r.resolve(stringSet("hosts_read"), []string{"infrastructure_read"})
			assertStrings(t, got, []string{"infrastructure_read"})
		}
		if *calls != 1 {
			t.Fatalf("expected 1 permissions request, got %d", *calls)
		}
	})

	t.Run("server error falls back and is retried on the next call", func(t *testing.T) {
		t.Parallel()
		r, calls := newTestScopeNameResolver(t, http.StatusInternalServerError, `{"errors":["boom"]}`)
		for i := 0; i < 2; i++ {
			got := r.resolve(stringSet("hosts_read"), []string{"infrastructure_read"})
			assertStrings(t, got, []string{"infrastructure_read"})
		}
		if *calls != 2 {
			t.Fatalf("expected 2 permissions requests, got %d", *calls)
		}
	})

	t.Run("zero-value resolver returns scopes unchanged", func(t *testing.T) {
		t.Parallel()
		got := scopeNameResolver{}.resolve(stringSet("hosts_read"), []string{"infrastructure_read"})
		assertStrings(t, got, []string{"infrastructure_read"})
	})
}

// newAliasTestServer serves /api/v2/permissions and answers every other request with keyJSON,
// whose scopes use the canonical name the backend returns after a rename.
func newAliasTestServer(t *testing.T, keyJSON string) *datadog.APIClient {
	t.Helper()
	client, _ := newCountingAliasTestServer(t, keyJSON)
	return client
}

// newCountingAliasTestServer is newAliasTestServer that also counts /api/v2/permissions requests.
func newCountingAliasTestServer(t *testing.T, keyJSON string) (*datadog.APIClient, *int32) {
	t.Helper()
	var permissionCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/permissions" {
			atomic.AddInt32(&permissionCalls, 1)
			_, _ = w.Write([]byte(testPermissionsResponse))
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = w.Write([]byte(keyJSON))
	}))
	t.Cleanup(server.Close)
	cfg := datadog.NewConfiguration()
	cfg.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	cfg.OperationServers = nil
	cfg.HTTPClient = server.Client()
	return datadog.NewAPIClient(cfg), &permissionCalls
}

func scopesFromState(t *testing.T, ctx context.Context, s tfsdk.State) []string {
	t.Helper()
	var scopes types.Set
	if diags := s.GetAttribute(ctx, path.Root("scopes"), &scopes); diags.HasError() {
		t.Fatalf("reading scopes: %v", diags)
	}
	return getScopesFromStateAttribute(scopes)
}

func TestApplicationKeyKeepsConfiguredScopeAlias(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	client := newAliasTestServer(t, `{"data":{"id":"key-id","type":"application_keys","attributes":{"name":"k","key":"secret","scopes":["infrastructure_read","dashboards_read"]}}}`)
	provider := &FrameworkProvider{Auth: ctx, DatadogApiInstances: &utils.ApiInstances{HttpClient: client}, permissionAliases: &permissionAliasCache{}}
	res := NewApplicationKeyResource().(*applicationKeyResource)
	res.Configure(ctx, resource.ConfigureRequest{ProviderData: provider}, &resource.ConfigureResponse{})
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	plan.Set(ctx, &applicationKeyResourceModel{
		ID:     types.StringUnknown(),
		Name:   types.StringValue("k"),
		Key:    types.StringUnknown(),
		Scopes: stringSet("hosts_read", "dashboards_read"),
	})
	want := []string{"hosts_read", "dashboards_read"}

	createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Create(ctx, resource.CreateRequest{Plan: plan}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("create: %v", createResp.Diagnostics)
	}
	assertStrings(t, scopesFromState(t, ctx, createResp.State), want)

	readResp := resource.ReadResponse{State: createResp.State}
	res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read: %v", readResp.Diagnostics)
	}
	assertStrings(t, scopesFromState(t, ctx, readResp.State), want)

	updatePlan := tfsdk.Plan{Schema: schemaResp.Schema, Raw: readResp.State.Raw}
	updateResp := resource.UpdateResponse{State: readResp.State}
	res.Update(ctx, resource.UpdateRequest{Plan: updatePlan, State: readResp.State}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("update: %v", updateResp.Diagnostics)
	}
	assertStrings(t, scopesFromState(t, ctx, updateResp.State), want)
}

func TestServiceAccountCredentialsKeepConfiguredScopeAlias(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cases := []struct {
		name     string
		resource resource.ResourceWithConfigure
		keyJSON  string
		plan     any
	}{
		{
			name:     "service_account_application_key",
			resource: NewServiceAccountApplicationKeyResource().(resource.ResourceWithConfigure),
			keyJSON:  `{"data":{"id":"key-id","type":"application_keys","attributes":{"name":"k","key":"secret","scopes":["infrastructure_read"]}}}`,
			plan: &serviceAccountApplicationKeyModel{
				ID: types.StringUnknown(), ServiceAccountId: types.StringValue("sa"), Name: types.StringValue("k"),
				Key: types.StringUnknown(), CreatedAt: types.StringUnknown(), Last4: types.StringUnknown(), Scopes: stringSet("hosts_read"),
			},
		},
		{
			name:     "service_access_token",
			resource: NewServiceAccessTokenResource().(resource.ResourceWithConfigure),
			keyJSON:  `{"data":{"id":"token-id","type":"service_access_tokens","attributes":{"name":"k","key":"secret","scopes":["infrastructure_read"]}}}`,
			plan: &serviceAccessTokenModel{
				ID: types.StringUnknown(), ServiceAccountId: types.StringValue("sa"), Name: types.StringValue("k"),
				Scopes: stringSet("hosts_read"), ExpiresAt: types.StringNull(), Key: types.StringUnknown(),
				CreatedAt: types.StringUnknown(), LastUsedAt: types.StringUnknown(), PublicPortion: types.StringUnknown(),
			},
		},
	}
	want := []string{"hosts_read"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := newAliasTestServer(t, tc.keyJSON)
			provider := &FrameworkProvider{Auth: ctx, DatadogApiInstances: &utils.ApiInstances{HttpClient: client}, permissionAliases: &permissionAliasCache{}}
			tc.resource.Configure(ctx, resource.ConfigureRequest{ProviderData: provider}, &resource.ConfigureResponse{})
			var schemaResp resource.SchemaResponse
			tc.resource.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			if diags := plan.Set(ctx, tc.plan); diags.HasError() {
				t.Fatalf("setting plan: %v", diags)
			}
			createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			tc.resource.Create(ctx, resource.CreateRequest{Plan: plan}, &createResp)
			if createResp.Diagnostics.HasError() {
				t.Fatalf("create: %v", createResp.Diagnostics)
			}
			assertStrings(t, scopesFromState(t, ctx, createResp.State), want)

			readResp := resource.ReadResponse{State: createResp.State}
			tc.resource.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
			if readResp.Diagnostics.HasError() {
				t.Fatalf("read: %v", readResp.Diagnostics)
			}
			assertStrings(t, scopesFromState(t, ctx, readResp.State), want)

			updatePlan := tfsdk.Plan{Schema: schemaResp.Schema, Raw: readResp.State.Raw}
			updateResp := resource.UpdateResponse{State: readResp.State}
			tc.resource.Update(ctx, resource.UpdateRequest{Plan: updatePlan, State: readResp.State}, &updateResp)
			if updateResp.Diagnostics.HasError() {
				t.Fatalf("update: %v", updateResp.Diagnostics)
			}
			assertStrings(t, scopesFromState(t, ctx, updateResp.State), want)
		})
	}
}

// Resources are configured through FrameworkResourceWrapper, which gives each one a copy of
// the provider; the alias cache must survive that copy and be shared across resources.
func TestPermissionAliasCacheSharedAcrossWrappedResources(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	client, permissionCalls := newCountingAliasTestServer(t, `{"data":{"id":"key-id","type":"application_keys","attributes":{"name":"k","scopes":["infrastructure_read"]}}}`)
	provider := New().(*FrameworkProvider)
	provider.Auth = ctx
	provider.DatadogApiInstances = &utils.ApiInstances{HttpClient: client}

	cases := []struct {
		inner resource.Resource
		state any
	}{
		{NewApplicationKeyResource(), &applicationKeyResourceModel{
			ID: types.StringValue("key-id"), Name: types.StringValue("k"), Key: types.StringValue(""), Scopes: stringSet("hosts_read"),
		}},
		{NewServiceAccountApplicationKeyResource(), &serviceAccountApplicationKeyModel{
			ID: types.StringValue("key-id"), ServiceAccountId: types.StringValue("sa"), Name: types.StringValue("k"),
			Key: types.StringValue(""), CreatedAt: types.StringNull(), Last4: types.StringNull(), Scopes: stringSet("hosts_read"),
		}},
	}
	for _, tc := range cases {
		inner := tc.inner
		wrapped := NewFrameworkResourceWrapper(&inner)
		var metaResp resource.MetadataResponse
		wrapped.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "datadog"}, &metaResp)
		wrapped.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: provider}, &resource.ConfigureResponse{})

		var schemaResp resource.SchemaResponse
		wrapped.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		state := tfsdk.State{Schema: schemaResp.Schema}
		if diags := state.Set(ctx, tc.state); diags.HasError() {
			t.Fatalf("setting state: %v", diags)
		}
		readResp := resource.ReadResponse{State: state}
		wrapped.Read(ctx, resource.ReadRequest{State: state}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("%s read: %v", metaResp.TypeName, readResp.Diagnostics)
		}
		assertStrings(t, scopesFromState(t, ctx, readResp.State), []string{"hosts_read"})
	}
	if got := atomic.LoadInt32(permissionCalls); got != 1 {
		t.Fatalf("expected 1 permissions request across resources, got %d", got)
	}
}
