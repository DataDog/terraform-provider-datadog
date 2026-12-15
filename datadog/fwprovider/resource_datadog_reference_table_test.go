package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReferenceTableCreateRequestAdditionalProperties(t *testing.T) {
	r := &referenceTableResource{}
	for _, test := range []struct {
		name       string
		properties types.Map
		extraJSON  string
	}{
		{name: "omitted", properties: types.MapNull(types.StringType)},
		{name: "empty", properties: types.MapValueMust(types.StringType, nil)},
		{
			name: "configured",
			properties: types.MapValueMust(types.StringType, map[string]attr.Value{
				"product_type": types.StringValue("eudm"),
				"example":      types.StringValue(""),
			}),
			extraJSON: `,"product_type":"eudm","example":""`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := referenceTableModel{
				TableName:            types.StringValue("employees"),
				Source:               types.StringValue("S3"),
				AdditionalProperties: test.properties,
			}
			body, diags := r.buildReferenceTableRequestBody(context.Background(), &model)
			require.False(t, diags.HasError(), "%v", diags)
			got, err := json.Marshal(body)
			require.NoError(t, err)
			require.JSONEq(t, `{"data":{"type":"reference_table","attributes":{"schema":{"fields":null,"primary_keys":null},"source":"S3","table_name":"employees"`+
				test.extraJSON+`}}}`, string(got))
		})
	}
}

func TestReferenceTableAdditionalPropertiesValidation(t *testing.T) {
	r := &referenceTableResource{}
	ctx := context.Background()
	for _, test := range []struct {
		name         string
		properties   types.Map
		wantPath     path.Path
		deferToApply bool
	}{
		{
			name: "unknown map", properties: types.MapUnknown(types.StringType),
			wantPath: path.Root("additional_properties"), deferToApply: true,
		},
		{
			name: "unknown entry", properties: types.MapValueMust(types.StringType, map[string]attr.Value{"product_type": types.StringUnknown()}),
			wantPath: path.Root("additional_properties").AtMapKey("product_type"), deferToApply: true,
		},
		{
			name: "null entry", properties: types.MapValueMust(types.StringType, map[string]attr.Value{"product_type": types.StringNull()}),
			wantPath: path.Root("additional_properties").AtMapKey("product_type"),
		},
		{
			name: "case-insensitive collision", properties: types.MapValueMust(types.StringType, map[string]attr.Value{"TABLE_NAME": types.StringValue("override")}),
			wantPath: path.Root("additional_properties").AtMapKey("TABLE_NAME"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			configDiags := validateReferenceTableAdditionalProperties(test.properties, true)
			require.Equal(t, !test.deferToApply, configDiags.HasError(), "%v", configDiags)

			body, applyDiags := r.buildReferenceTableRequestBody(ctx, &referenceTableModel{AdditionalProperties: test.properties})
			require.Nil(t, body)
			require.Len(t, applyDiags.Errors(), 1)
			require.True(t, test.wantPath.Equal(applyDiags.Errors()[0].(diag.DiagnosticWithPath).Path()))
		})
	}

	// Check every modeled attribute in the SDK, including optional fields omitted by Terraform.
	for _, field := range reflect.VisibleFields(reflect.TypeFor[datadogV2.CreateTableRequestDataAttributes]()) {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if key == "" || key == "-" {
			continue
		}
		t.Run(key, func(t *testing.T) {
			model := referenceTableModel{
				AdditionalProperties: types.MapValueMust(types.StringType, map[string]attr.Value{key: types.StringValue("override")}),
			}
			body, diags := r.buildReferenceTableRequestBody(ctx, &model)
			require.Nil(t, body)
			require.Len(t, diags.Errors(), 1)
			require.Equal(t, "Reserved reference table attribute", diags.Errors()[0].Summary())
		})
	}
}

func TestReferenceTableAdditionalPropertiesAreCreateOnly(t *testing.T) {
	ctx := context.Background()
	r := &referenceTableResource{}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)

	omitted := types.MapNull(types.StringType)
	eudm := types.MapValueMust(types.StringType, map[string]attr.Value{"product_type": types.StringValue("eudm")})
	notebooks := types.MapValueMust(types.StringType, map[string]attr.Value{"product_type": types.StringValue("notebooks")})
	unknown := types.MapValueMust(types.StringType, map[string]attr.Value{"product_type": types.StringUnknown()})

	for _, test := range []struct {
		name            string
		before, after   types.Map
		wantPlanError   bool
		wantUpdateError string
	}{
		{"unchanged", eudm, eudm, false, ""},
		{"omitted and empty", omitted, types.MapValueMust(types.StringType, nil), false, ""},
		{"added", omitted, eudm, true, "Additional properties are create-only"},
		{"changed", eudm, notebooks, true, "Additional properties are create-only"},
		{"removed", eudm, omitted, true, "Additional properties are create-only"},
		{"unknown entry defers to apply", eudm, unknown, false, "Invalid additional property value"},
		{"unknown map defers to apply", eudm, types.MapUnknown(types.StringType), false, "Unknown additional properties"},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := referenceTableModel{
				ID:                   types.StringValue("table-id"),
				Tags:                 types.ListNull(types.StringType),
				AdditionalProperties: test.before,
			}
			state := tfsdk.State{Schema: schema.Schema}
			diags := state.Set(ctx, &before)
			require.False(t, diags.HasError(), "%v", diags)
			after := before
			after.AdditionalProperties = test.after
			plan := tfsdk.Plan{Schema: schema.Schema}
			diags = plan.Set(ctx, &after)
			require.False(t, diags.HasError(), "%v", diags)

			response := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: plan}, &response)
			require.Equal(t, test.wantPlanError, response.Diagnostics.HasError(), "%v", response.Diagnostics)
			if test.wantPlanError {
				require.Equal(t, "Additional properties are create-only", response.Diagnostics.Errors()[0].Summary())
			}

			if test.wantUpdateError != "" {
				// No API client is configured, so this also checks rejection before PATCH.
				var update resource.UpdateResponse
				r.Update(ctx, resource.UpdateRequest{State: state, Plan: plan}, &update)
				require.Len(t, update.Diagnostics.Errors(), 1)
				require.Equal(t, test.wantUpdateError, update.Diagnostics.Errors()[0].Summary())
			}
		})
	}
}

func TestReferenceTableAdditionalPropertiesLifecycle(t *testing.T) {
	ctx := context.Background()
	const tablesPath = "/api/v2/reference-tables/tables"
	var mu sync.Mutex
	description := "Employees"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch req.Method + " " + req.URL.Path {
		case "POST " + tablesPath:
			w.WriteHeader(http.StatusCreated)
		case "PATCH " + tablesPath + "/table-id":
			var body struct {
				Data struct {
					Attributes map[string]any
				}
			}
			if assert.NoError(t, json.NewDecoder(req.Body).Decode(&body)) {
				assert.NotContains(t, body.Data.Attributes, "product_type")
				assert.NotContains(t, body.Data.Attributes, "additional_properties")
				description, _ = body.Data.Attributes["description"].(string)
			}
			w.WriteHeader(http.StatusNoContent)
		case "GET " + tablesPath, "GET " + tablesPath + "/table-id":
			table := fmt.Sprintf(`{"id":"table-id","type":"reference_table","attributes":{"description":%q,"table_name":"employees","source":"S3"}}`, description)
			if req.URL.Path == tablesPath {
				assert.Equal(t, "employees", req.URL.Query().Get("filter[table_name][exact]"))
				table = "[" + table + "]"
			}
			fmt.Fprintf(w, `{"data":%s}`, table)
		default:
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	r := &referenceTableResource{Api: datadogV2.NewReferenceTablesApi(datadog.NewAPIClient(config)), Auth: ctx}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)

	model := referenceTableModel{
		TableName:            types.StringValue("employees"),
		Source:               types.StringValue("S3"),
		Description:          types.StringValue("Employees"),
		Tags:                 types.ListNull(types.StringType),
		AdditionalProperties: types.MapValueMust(types.StringType, map[string]attr.Value{"product_type": types.StringValue("eudm")}),
	}
	plan := tfsdk.Plan{Schema: schema.Schema}
	diags := plan.Set(ctx, &model)
	require.False(t, diags.HasError(), "%v", diags)

	read := func(state tfsdk.State) tfsdk.State {
		t.Helper()
		response := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &response)
		require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
		return response.State
	}
	checkProperties := func(state tfsdk.State, want types.Map) {
		t.Helper()
		var got types.Map
		diags := state.GetAttribute(ctx, path.Root("additional_properties"), &got)
		require.False(t, diags.HasError(), "%v", diags)
		require.True(t, want.Equal(got), "expected %s, got %s", want, got)
	}

	created := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	require.False(t, created.Diagnostics.HasError(), "%v", created.Diagnostics)
	checkProperties(created.State, model.AdditionalProperties)
	refreshed := read(created.State)
	require.True(t, created.State.Raw.Equal(refreshed.Raw), "refresh changed state")

	diags = refreshed.Get(ctx, &model)
	require.False(t, diags.HasError(), "%v", diags)
	model.Description = types.StringValue("Employee directory")
	diags = plan.Set(ctx, &model)
	require.False(t, diags.HasError(), "%v", diags)
	updated := resource.UpdateResponse{State: refreshed}
	r.Update(ctx, resource.UpdateRequest{State: refreshed, Plan: plan}, &updated)
	require.False(t, updated.Diagnostics.HasError(), "%v", updated.Diagnostics)
	checkProperties(updated.State, model.AdditionalProperties)
	require.True(t, plan.Raw.Equal(read(updated.State).Raw), "the refreshed state differs from the applied plan")

	imported := resource.ImportStateResponse{State: tfsdk.State{
		Schema: schema.Schema, Raw: tftypes.NewValue(plan.Raw.Type(), nil),
	}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "table-id"}, &imported)
	require.False(t, imported.Diagnostics.HasError(), "%v", imported.Diagnostics)
	importedState := read(imported.State)
	checkProperties(importedState, types.MapNull(types.StringType))
	var importedModel referenceTableModel
	diags = importedState.Get(ctx, &importedModel)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, model.ID, importedModel.ID)
	require.Equal(t, model.Description, importedModel.Description)
}
