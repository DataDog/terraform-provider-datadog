package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/stretchr/testify/require"
)

// fakeSoftwareCatalogKindAPI keeps the kinds in memory and serves them in pages.
type fakeSoftwareCatalogKindAPI struct {
	kinds               []map[string]any // attributes of each kind
	hiddenRequests      int              // GET requests after a POST that do not show the new kind yet, negative for all of them
	failWrites          int              // status of every POST and DELETE, 0 for success
	failLists           bool
	failListsAfterWrite bool
	posts               []string
	requests            []string
}

func (f *fakeSoftwareCatalogKindAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	switch {
	case r.Method != http.MethodGet && f.failWrites != 0:
		w.WriteHeader(f.failWrites)
		fmt.Fprint(w, `{"errors":["write failed"]}`)
	case r.Method == http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		f.posts = append(f.posts, string(body))
		var kind map[string]any
		_ = json.Unmarshal(body, &kind)
		kind["name"] = kind["kind"]
		delete(kind, "kind")
		if kind["displayName"] == nil {
			kind["displayName"] = "Generated Name"
		}
		f.remove(kind["name"].(string))
		f.kinds = append(f.kinds, kind)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"data":[]}`)
	case r.Method == http.MethodDelete:
		f.remove(strings.TrimPrefix(r.URL.Path, "/api/v2/catalog/kind/"))
		w.WriteHeader(http.StatusNoContent)
	case f.failLists || f.failListsAfterWrite && len(f.posts) > 0:
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"errors":["list failed"]}`)
	default:
		kinds := f.kinds
		if len(f.posts) > 0 && f.hiddenRequests != 0 {
			f.hiddenRequests--
			kinds = kinds[:len(kinds)-1]
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("page[offset]"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("page[limit]"))
		data := []map[string]any{}
		for i := offset; i < len(kinds) && i < offset+limit; i++ {
			data = append(data, map[string]any{"id": fmt.Sprintf("uuid-%d", i), "type": "kind", "attributes": kinds[i]})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}
}

func (f *fakeSoftwareCatalogKindAPI) remove(name string) {
	for i, kind := range f.kinds {
		if kind["name"] == name {
			f.kinds = append(f.kinds[:i:i], f.kinds[i+1:]...)
			return
		}
	}
}

func (f *fakeSoftwareCatalogKindAPI) resource(t *testing.T) *softwareCatalogKindResource {
	t.Helper()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	return &softwareCatalogKindResource{Api: datadogV2.NewSoftwareCatalogApi(datadog.NewAPIClient(config)), Auth: context.Background()}
}

func softwareCatalogKindTestState(t *testing.T, model *softwareCatalogKindModel) tfsdk.State {
	t.Helper()
	var response resource.SchemaResponse
	NewSoftwareCatalogKindResource().Schema(context.Background(), resource.SchemaRequest{}, &response)
	state := tfsdk.State{Schema: response.Schema}
	require.False(t, state.Set(context.Background(), model).HasError())
	return state
}

func softwareCatalogKindFromState(t *testing.T, state tfsdk.State) *softwareCatalogKindModel {
	t.Helper()
	if state.Raw.IsNull() {
		return nil
	}
	var model softwareCatalogKindModel
	require.False(t, state.Get(context.Background(), &model).HasError())
	return &model
}

func newSoftwareCatalogKindTestModel(kind string) *softwareCatalogKindModel {
	return &softwareCatalogKindModel{ID: types.StringUnknown(), Kind: types.StringValue(kind), DisplayName: types.StringUnknown()}
}

func createSoftwareCatalogKind(ctx context.Context, t *testing.T, r resource.Resource, model *softwareCatalogKindModel) resource.CreateResponse {
	t.Helper()
	plan := softwareCatalogKindTestState(t, model)
	response := resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan(plan)}, &response)
	return response
}

func TestSoftwareCatalogKindLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	// The new kind is on the second page, and the first pass over both pages after the write does not show it.
	api := &fakeSoftwareCatalogKindAPI{hiddenRequests: 2}
	for i := range 100 {
		api.kinds = append(api.kinds, map[string]any{"name": fmt.Sprintf("my-job-%d", i)})
	}
	r := api.resource(t)

	created := createSoftwareCatalogKind(ctx, t, r, newSoftwareCatalogKindTestModel("my-job"))
	require.False(t, created.Diagnostics.HasError(), "%v", created.Diagnostics)
	want := &softwareCatalogKindModel{ID: types.StringValue("my-job"), Kind: types.StringValue("my-job"), DisplayName: types.StringValue("Generated Name")}
	require.Equal(t, want, softwareCatalogKindFromState(t, created.State))
	require.JSONEq(t, `{"kind":"my-job"}`, api.posts[0])

	// An import only knows the ID.
	read := resource.ReadResponse{State: created.State}
	r.Read(ctx, resource.ReadRequest{State: softwareCatalogKindTestState(t, &softwareCatalogKindModel{ID: want.ID})}, &read)
	require.False(t, read.Diagnostics.HasError(), "%v", read.Diagnostics)
	require.Equal(t, want, softwareCatalogKindFromState(t, read.State))

	for _, step := range []struct {
		description types.String
		wantBody    string
	}{
		{types.StringValue("A job"), `{"kind":"my-job","displayName":"Generated Name","description":"A job"}`},
		{types.StringNull(), `{"kind":"my-job","displayName":"Generated Name","description":""}`},
	} {
		want.Description = step.description
		plan := softwareCatalogKindTestState(t, want)
		updated := resource.UpdateResponse{State: read.State}
		r.Update(ctx, resource.UpdateRequest{Plan: tfsdk.Plan(plan), State: read.State}, &updated)
		require.False(t, updated.Diagnostics.HasError(), "%v", updated.Diagnostics)
		require.JSONEq(t, step.wantBody, api.posts[len(api.posts)-1])
		r.Read(ctx, resource.ReadRequest{State: updated.State}, &read)
		require.False(t, read.Diagnostics.HasError(), "%v", read.Diagnostics)
		require.Equal(t, want, softwareCatalogKindFromState(t, read.State))
	}

	deleted := resource.DeleteResponse{State: read.State}
	r.Delete(ctx, resource.DeleteRequest{State: read.State}, &deleted)
	require.False(t, deleted.Diagnostics.HasError(), "%v", deleted.Diagnostics)
	require.Equal(t, "DELETE /api/v2/catalog/kind/my-job", api.requests[len(api.requests)-1])

	// Only similar names are left, so the kind is gone.
	r.Read(ctx, resource.ReadRequest{State: read.State}, &read)
	require.False(t, read.Diagnostics.HasError(), "%v", read.Diagnostics)
	require.Nil(t, softwareCatalogKindFromState(t, read.State))
}

func TestSoftwareCatalogKindCreateSendsConfiguredValues(t *testing.T) {
	t.Parallel()
	api := &fakeSoftwareCatalogKindAPI{}
	model := newSoftwareCatalogKindTestModel("my-job")
	model.DisplayName, model.Description = types.StringValue("My Job"), types.StringValue("")
	created := createSoftwareCatalogKind(context.Background(), t, api.resource(t), model)
	require.False(t, created.Diagnostics.HasError(), "%v", created.Diagnostics)
	require.JSONEq(t, `{"kind":"my-job","displayName":"My Job","description":""}`, api.posts[0])
	model.ID = model.Kind
	require.Equal(t, model, softwareCatalogKindFromState(t, created.State))
}

func TestSoftwareCatalogKindCreateFailures(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		api       fakeSoftwareCatalogKindAPI
		wantError string
		wantPosts int
		tracked   bool
	}{
		"kind already exists": {
			api:       fakeSoftwareCatalogKindAPI{kinds: []map[string]any{{"name": "my-job", "displayName": "Someone's Job"}}},
			wantError: "terraform import datadog_software_catalog_kind.<name> my-job",
		},
		"list fails before write":   {api: fakeSoftwareCatalogKindAPI{failLists: true}, wantError: "list failed"},
		"write fails":               {api: fakeSoftwareCatalogKindAPI{failWrites: http.StatusForbidden}, wantError: "write failed"},
		"list fails after write":    {api: fakeSoftwareCatalogKindAPI{failListsAfterWrite: true}, wantError: "list failed", wantPosts: 1, tracked: true},
		"kind never becomes listed": {api: fakeSoftwareCatalogKindAPI{hiddenRequests: -1}, wantError: "not listed", wantPosts: 1, tracked: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			created := createSoftwareCatalogKind(ctx, t, test.api.resource(t), newSoftwareCatalogKindTestModel("my-job"))
			require.Len(t, created.Diagnostics.Errors(), 1)
			require.Contains(t, created.Diagnostics.Errors()[0].Detail(), test.wantError)
			require.Len(t, test.api.posts, test.wantPosts)
			got := softwareCatalogKindFromState(t, created.State)
			if !test.tracked {
				require.Nil(t, got)
				return
			}
			require.Equal(t, &softwareCatalogKindModel{ID: types.StringValue("my-job"), Kind: types.StringValue("my-job")}, got)
		})
	}
}

func TestSoftwareCatalogKindRead(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		attributes map[string]any
		prior      types.String
		want       types.String
		wantError  bool
	}{
		"no description":                    {map[string]any{"name": "my-job"}, types.StringNull(), types.StringNull(), false},
		"empty description, not configured": {map[string]any{"name": "my-job", "description": ""}, types.StringNull(), types.StringNull(), false},
		"empty description, configured":     {map[string]any{"name": "my-job"}, types.StringValue(""), types.StringValue(""), false},
		"description removed in Datadog":    {map[string]any{"name": "my-job"}, types.StringValue("A job"), types.StringValue(""), false},
		"description added in Datadog":      {map[string]any{"name": "my-job", "description": "A job"}, types.StringNull(), types.StringValue("A job"), false},
		"unreadable kind":                   {map[string]any{"name": 1}, types.StringNull(), types.StringNull(), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeSoftwareCatalogKindAPI{kinds: []map[string]any{test.attributes}}
			prior := &softwareCatalogKindModel{ID: types.StringValue("my-job"), Kind: types.StringValue("my-job"), DisplayName: types.StringValue(""), Description: test.prior}
			state := softwareCatalogKindTestState(t, prior)
			read := resource.ReadResponse{State: state}
			api.resource(t).Read(context.Background(), resource.ReadRequest{State: state}, &read)
			require.Equal(t, test.wantError, read.Diagnostics.HasError(), "%v", read.Diagnostics)
			prior.Description = test.want
			require.Equal(t, prior, softwareCatalogKindFromState(t, read.State))
		})
	}
}

func TestSoftwareCatalogKindFailedWritesKeepState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	prior := &softwareCatalogKindModel{ID: types.StringValue("my-job"), Kind: types.StringValue("my-job"), DisplayName: types.StringValue("My Job")}
	planned := *prior
	planned.Description = types.StringValue("A job")
	state := softwareCatalogKindTestState(t, prior)
	api := &fakeSoftwareCatalogKindAPI{failWrites: http.StatusForbidden}
	r := api.resource(t)

	updated := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: tfsdk.Plan(softwareCatalogKindTestState(t, &planned)), State: state}, &updated)
	require.True(t, updated.Diagnostics.HasError())
	require.Equal(t, prior, softwareCatalogKindFromState(t, updated.State))

	deleted := resource.DeleteResponse{State: state}
	r.Delete(ctx, resource.DeleteRequest{State: state}, &deleted)
	require.True(t, deleted.Diagnostics.HasError())

	api.failWrites = http.StatusNotFound
	deleted = resource.DeleteResponse{State: state}
	r.Delete(ctx, resource.DeleteRequest{State: state}, &deleted)
	require.False(t, deleted.Diagnostics.HasError(), "a kind that is already gone is deleted: %v", deleted.Diagnostics)
}

func TestSoftwareCatalogKindValidation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		kind, displayName types.String
		valid             bool
	}{
		{types.StringValue("library"), types.StringNull(), true},
		{types.StringValue("my-job-2"), types.StringValue("My Job"), true},
		{types.StringUnknown(), types.StringUnknown(), true},
		{types.StringValue(""), types.StringNull(), false},
		{types.StringValue("My-Job"), types.StringNull(), false},
		{types.StringValue("my_job"), types.StringNull(), false},
		{types.StringValue("my--job"), types.StringNull(), false},
		{types.StringValue("2-jobs"), types.StringNull(), false},
		{types.StringValue("my-job"), types.StringValue(""), false},
	} {
		response, err := providerserver.NewProtocol6(New())().ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
			TypeName: "datadog_software_catalog_kind",
			Config:   softwareCatalogKindDynamicValue(t, &softwareCatalogKindModel{Kind: test.kind, DisplayName: test.displayName}),
		})
		require.NoError(t, err)
		require.Equal(t, test.valid, len(response.Diagnostics) == 0, "kind %s, display_name %s: %v", test.kind, test.displayName, response.Diagnostics)
	}
}

func TestSoftwareCatalogKindPlan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	prior := &softwareCatalogKindModel{ID: types.StringValue("my-job"), Kind: types.StringValue("my-job"), DisplayName: types.StringValue("My Job"), Description: types.StringValue("A job")}
	for kind, wantReplace := range map[string]bool{"my-job": false, "other-job": true} {
		// display_name and description are no longer configured.
		response, err := providerserver.NewProtocol6(New())().PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
			TypeName:         "datadog_software_catalog_kind",
			PriorState:       softwareCatalogKindDynamicValue(t, prior),
			Config:           softwareCatalogKindDynamicValue(t, &softwareCatalogKindModel{Kind: types.StringValue(kind)}),
			ProposedNewState: softwareCatalogKindDynamicValue(t, &softwareCatalogKindModel{ID: prior.ID, Kind: types.StringValue(kind), DisplayName: prior.DisplayName}),
		})
		require.NoError(t, err)
		require.Empty(t, response.Diagnostics)
		require.Equal(t, wantReplace, len(response.RequiresReplace) > 0)
		state := softwareCatalogKindTestState(t, prior)
		state.Raw, err = response.PlannedState.Unmarshal(state.Schema.Type().TerraformType(ctx))
		require.NoError(t, err)
		require.Equal(t, &softwareCatalogKindModel{ID: prior.ID, Kind: types.StringValue(kind), DisplayName: prior.DisplayName}, softwareCatalogKindFromState(t, state))
	}
}

func softwareCatalogKindDynamicValue(t *testing.T, model *softwareCatalogKindModel) *tfprotov6.DynamicValue {
	t.Helper()
	state := softwareCatalogKindTestState(t, model)
	value, err := tfprotov6.NewDynamicValue(state.Schema.(schema.Schema).Type().TerraformType(context.Background()), state.Raw)
	require.NoError(t, err)
	return &value
}
