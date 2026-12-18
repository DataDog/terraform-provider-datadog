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

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const testFleetAccessScopeID = "3f2c8f4e-9a1b-4c5d-8e7f-0a1b2c3d4e5f"

func newTestFleetAccessScopeAPI(server *httptest.Server) *datadogV2.FleetAutomationApi {
	clientConfig := datadog.NewConfiguration()
	clientConfig.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	clientConfig.OperationServers = nil
	clientConfig.HTTPClient = server.Client()
	for _, op := range fleetAccessScopesUnstableOperations {
		clientConfig.SetUnstableOperationEnabled(op, true)
	}
	return datadogV2.NewFleetAutomationApi(datadog.NewAPIClient(clientConfig))
}

func fleetAccessScopeDataJSON(id, description, query string, upgrade, configure bool) string {
	return fmt.Sprintf(`{"id":%q,"type":"access_scope","attributes":{"description":%q,"query":%q,"features":{"upgrade":%t,"configure":%t},"created_at":"2026-12-18T10:00:00Z","created_by":"creator@example.com","updated_at":"2026-12-18T11:00:00Z","updated_by":"updater@example.com"}}`,
		id, description, query, upgrade, configure)
}

func validateFleetAccessScopeString(ctx context.Context, validators []validator.String, value string) bool {
	var response validator.StringResponse
	for _, v := range validators {
		v.ValidateString(ctx, validator.StringRequest{Path: path.Root("attr"), ConfigValue: types.StringValue(value)}, &response)
	}
	return !response.Diagnostics.HasError()
}

func TestFleetAccessScopeResourceSchemaValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var response resource.SchemaResponse
	NewFleetAccessScopeResource().Schema(ctx, resource.SchemaRequest{}, &response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", response.Diagnostics)
	}

	description := response.Schema.Attributes["description"].(resourceschema.StringAttribute)
	if !description.Required {
		t.Fatal("description must be required")
	}
	for value, valid := range map[string]bool{
		"Staging hosts":            true,
		"":                         false,
		"   ":                      false,
		" leading":                 false,
		"trailing ":                false,
		"tab\tinside":              false,
		strings.Repeat("é", 255):   true,
		strings.Repeat("a", 256):   false,
		"unicode ok: production 🚀": true,
	} {
		if got := validateFleetAccessScopeString(ctx, description.Validators, value); got != valid {
			t.Errorf("description %q: valid=%t, want %t", value, got, valid)
		}
	}

	query := response.Schema.Attributes["query"].(resourceschema.StringAttribute)
	if !query.Optional || !query.Computed || query.Default == nil || len(query.PlanModifiers) > 0 {
		t.Fatal("query must be optional and computed with an empty default, so removing it clears the scope's query")
	}
	for value, valid := range map[string]bool{
		"":                        true,
		"env:staging":             true,
		strings.Repeat("é", 2048): true,
		strings.Repeat("a", 2049): false,
		"env:\x00":                false,
	} {
		if got := validateFleetAccessScopeString(ctx, query.Validators, value); got != valid {
			t.Errorf("query of length %d: valid=%t, want %t", len(value), got, valid)
		}
	}

	features := response.Schema.Attributes["features"].(resourceschema.SingleNestedAttribute)
	if !features.Required {
		t.Fatal("features must be required")
	}
	featureTypes := map[string]attr.Type{"upgrade": types.BoolType, "configure": types.BoolType}
	for _, tc := range []struct {
		upgrade, configure types.Bool
		valid              bool
	}{
		{types.BoolValue(true), types.BoolValue(false), true},
		{types.BoolValue(false), types.BoolValue(true), true},
		{types.BoolValue(true), types.BoolValue(true), true},
		{types.BoolValue(false), types.BoolValue(false), false},
		{types.BoolNull(), types.BoolNull(), false},
		{types.BoolUnknown(), types.BoolValue(false), true},
	} {
		value := types.ObjectValueMust(featureTypes, map[string]attr.Value{"upgrade": tc.upgrade, "configure": tc.configure})
		var resp validator.ObjectResponse
		for _, v := range features.Validators {
			v.ValidateObject(ctx, validator.ObjectRequest{Path: path.Root("features"), ConfigValue: value}, &resp)
		}
		if got := !resp.Diagnostics.HasError(); got != tc.valid {
			t.Errorf("features upgrade=%s configure=%s: valid=%t, want %t", tc.upgrade, tc.configure, got, tc.valid)
		}
	}
}

func TestFleetAccessScopeResourceLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	scopePath := "/api/v2/fleet/access_scopes/" + testFleetAccessScopeID

	var createBody, updateBody map[string]any
	read404 := false
	delete404 := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/fleet/access_scopes":
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &createBody)
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"data":%s}`, fleetAccessScopeDataJSON(testFleetAccessScopeID, "Staging Access scope", "env:staging", false, true))
		case r.Method == http.MethodGet && r.URL.Path == scopePath:
			if read404 {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"errors":[{"title":"Access Scope Not Found"}]}`)
				return
			}
			fmt.Fprintf(w, `{"data":%s}`, fleetAccessScopeDataJSON(testFleetAccessScopeID, "Staging Access scope", "env:staging", false, true))
		case r.Method == http.MethodPatch && r.URL.Path == scopePath:
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &updateBody)
			fmt.Fprintf(w, `{"data":%s}`, fleetAccessScopeDataJSON(testFleetAccessScopeID, "Staging and QA", "", true, false))
		case r.Method == http.MethodDelete && r.URL.Path == scopePath:
			if delete404 {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"errors":[{"title":"Access Scope Not Found"}]}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusBadRequest)
		}
	}))
	defer server.Close()

	res := &fleetAccessScopeResource{Api: newTestFleetAccessScopeAPI(server), Auth: ctx}
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	// Create
	createPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := createPlan.Set(ctx, &fleetAccessScopeResourceModel{
		ID:          types.StringUnknown(),
		Description: types.StringValue("Staging Access scope"),
		Query:       types.StringValue("env:staging"),
		Features:    &fleetAccessScopeFeaturesModel{Upgrade: types.BoolValue(false), Configure: types.BoolValue(true)},
	}); diags.HasError() {
		t.Fatalf("setting create plan: %v", diags)
	}
	createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Create(ctx, resource.CreateRequest{Plan: createPlan}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("create failed: %v", createResp.Diagnostics)
	}
	var afterCreate fleetAccessScopeResourceModel
	createResp.State.Get(ctx, &afterCreate)
	if afterCreate.ID.ValueString() != testFleetAccessScopeID || afterCreate.Features.Configure.ValueBool() != true {
		t.Fatalf("unexpected state after create: %#v", afterCreate)
	}
	wantCreate := `{"data":{"attributes":{"description":"Staging Access scope","features":{"configure":true,"upgrade":false},"query":"env:staging"},"type":"access_scope"}}`
	if got, _ := json.Marshal(createBody); string(got) != wantCreate {
		t.Fatalf("create body:\n got %s\nwant %s", got, wantCreate)
	}

	// Read
	readResp := resource.ReadResponse{State: createResp.State}
	res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read failed: %v", readResp.Diagnostics)
	}

	// Update sends every managed attribute, including an emptied query, plus the ID.
	updatePlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := updatePlan.Set(ctx, &fleetAccessScopeResourceModel{
		ID:          types.StringValue(testFleetAccessScopeID),
		Description: types.StringValue("Staging and QA"),
		Query:       types.StringValue(""),
		Features:    &fleetAccessScopeFeaturesModel{Upgrade: types.BoolValue(true), Configure: types.BoolValue(false)},
	}); diags.HasError() {
		t.Fatalf("setting update plan: %v", diags)
	}
	updateResp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Update(ctx, resource.UpdateRequest{State: createResp.State, Plan: updatePlan}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("update failed: %v", updateResp.Diagnostics)
	}
	wantUpdate := fmt.Sprintf(`{"data":{"attributes":{"description":"Staging and QA","features":{"configure":false,"upgrade":true},"query":""},"id":%q,"type":"access_scope"}}`, testFleetAccessScopeID)
	if got, _ := json.Marshal(updateBody); string(got) != wantUpdate {
		t.Fatalf("update body:\n got %s\nwant %s", got, wantUpdate)
	}
	var afterUpdate fleetAccessScopeResourceModel
	updateResp.State.Get(ctx, &afterUpdate)
	if afterUpdate.Query.ValueString() != "" || !afterUpdate.Features.Upgrade.ValueBool() || afterUpdate.Features.Configure.ValueBool() {
		t.Fatalf("unexpected state after update: %#v", afterUpdate)
	}

	// A scope deleted outside Terraform is removed from state.
	read404 = true
	goneResp := resource.ReadResponse{State: updateResp.State}
	res.Read(ctx, resource.ReadRequest{State: updateResp.State}, &goneResp)
	if goneResp.Diagnostics.HasError() || !goneResp.State.Raw.IsNull() {
		t.Fatalf("expected 404 to remove the resource from state, got diags=%v", goneResp.Diagnostics)
	}

	// Delete succeeds, and is idempotent on 404.
	for _, notFound := range []bool{false, true} {
		delete404 = notFound
		deleteResp := resource.DeleteResponse{State: updateResp.State}
		res.Delete(ctx, resource.DeleteRequest{State: updateResp.State}, &deleteResp)
		if deleteResp.Diagnostics.HasError() {
			t.Fatalf("delete (404=%t) failed: %v", notFound, deleteResp.Diagnostics)
		}
	}

	// A malformed ID (for example from a bad import) fails before any request.
	badState := tfsdk.State{Schema: schemaResp.Schema}
	badState.Set(ctx, &fleetAccessScopeResourceModel{
		ID:          types.StringValue("not-a-uuid"),
		Description: types.StringValue("x"),
		Query:       types.StringValue(""),
		Features:    &fleetAccessScopeFeaturesModel{Upgrade: types.BoolValue(true), Configure: types.BoolValue(false)},
	})
	badResp := resource.ReadResponse{State: badState}
	res.Read(ctx, resource.ReadRequest{State: badState}, &badResp)
	if !badResp.Diagnostics.HasError() || !strings.Contains(badResp.Diagnostics.Errors()[0].Summary(), "Invalid Fleet Automation access scope ID") {
		t.Fatalf("expected an invalid ID diagnostic, got %v", badResp.Diagnostics)
	}
}

func TestFleetAccessScopeDataSources(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 101 scopes over two pages of 100, served in reverse ID order to check sorting.
	const total = 101
	ids := make([]string, total)
	for i := range ids {
		ids[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", total-i)
	}
	var listPages []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/fleet/access_scopes/" + testFleetAccessScopeID:
			fmt.Fprintf(w, `{"data":%s}`, fleetAccessScopeDataJSON(testFleetAccessScopeID, "Staging Access scope", "env:staging", false, true))
		case "/api/v2/fleet/access_scopes/00000000-0000-4000-8000-000000000000":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errors":[{"title":"Access Scope Not Found"}]}`)
		case "/api/v2/fleet/access_scopes":
			pageNumber, _ := strconv.Atoi(r.URL.Query().Get("page_number"))
			pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
			listPages = append(listPages, fmt.Sprintf("%d/%d", pageNumber, pageSize))
			start := min(pageNumber*pageSize, total)
			end := min(start+pageSize, total)
			items := make([]string, 0, end-start)
			for _, id := range ids[start:end] {
				items = append(items, fleetAccessScopeDataJSON(id, "Scope "+id, "", true, false))
			}
			fmt.Fprintf(w, `{"data":[%s],"meta":{"page":{"total_count":%d}}}`, strings.Join(items, ","), total)
		default:
			http.Error(w, "unexpected request: "+r.URL.String(), http.StatusBadRequest)
		}
	}))
	defer server.Close()
	api := newTestFleetAccessScopeAPI(server)

	// Singular
	singular := &fleetAccessScopeDataSource{Api: api, Auth: ctx}
	var singularSchema datasource.SchemaResponse
	singular.Schema(ctx, datasource.SchemaRequest{}, &singularSchema)
	readSingular := func(id string) (fleetAccessScopeDataSourceModel, datasource.ReadResponse) {
		config := tfsdk.Plan{Schema: singularSchema.Schema}
		config.Set(ctx, &fleetAccessScopeDataSourceModel{ID: types.StringValue(id)})
		resp := datasource.ReadResponse{State: tfsdk.State{Schema: singularSchema.Schema}}
		singular.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Raw: config.Raw, Schema: singularSchema.Schema}}, &resp)
		var state fleetAccessScopeDataSourceModel
		if !resp.Diagnostics.HasError() {
			resp.State.Get(ctx, &state)
		}
		return state, resp
	}
	state, resp := readSingular(testFleetAccessScopeID)
	if resp.Diagnostics.HasError() {
		t.Fatalf("reading singular data source: %v", resp.Diagnostics)
	}
	if state.Description.ValueString() != "Staging Access scope" || state.Query.ValueString() != "env:staging" ||
		state.Features.Upgrade.ValueBool() || !state.Features.Configure.ValueBool() ||
		state.CreatedAt.ValueString() != "2026-12-18T10:00:00Z" || state.UpdatedBy.ValueString() != "updater@example.com" {
		t.Fatalf("unexpected singular state: %#v", state)
	}
	if _, resp := readSingular("00000000-0000-4000-8000-000000000000"); !resp.Diagnostics.HasError() ||
		!strings.Contains(resp.Diagnostics.Errors()[0].Summary(), "not found") {
		t.Fatalf("expected a not found diagnostic, got %v", resp.Diagnostics)
	}

	// Plural walks every page and sorts by ID.
	plural := &fleetAccessScopesDataSource{Api: api, Auth: ctx}
	var pluralSchema datasource.SchemaResponse
	plural.Schema(ctx, datasource.SchemaRequest{}, &pluralSchema)
	pluralResp := datasource.ReadResponse{State: tfsdk.State{Schema: pluralSchema.Schema}}
	plural.Read(ctx, datasource.ReadRequest{}, &pluralResp)
	if pluralResp.Diagnostics.HasError() {
		t.Fatalf("reading plural data source: %v", pluralResp.Diagnostics)
	}
	var pluralState fleetAccessScopesDataSourceModel
	pluralResp.State.Get(ctx, &pluralState)
	if got := strings.Join(listPages, ","); got != "0/100,1/100" {
		t.Fatalf("expected two pages of 100, requested %s", got)
	}
	if len(pluralState.Scopes) != total || pluralState.TotalCount.ValueInt64() != total {
		t.Fatalf("expected %d scopes, got %d (total_count %d)", total, len(pluralState.Scopes), pluralState.TotalCount.ValueInt64())
	}
	for i := 1; i < len(pluralState.Scopes); i++ {
		if pluralState.Scopes[i-1].ID.ValueString() >= pluralState.Scopes[i].ID.ValueString() {
			t.Fatalf("scopes are not sorted by ID at index %d", i)
		}
	}
}
