package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFleetConfigPolicyDataSourcesReadAPI(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/fleet/config_policies/pol-b":
			fmt.Fprint(w, fleetConfigPolicyReadResponseJSON("pol-b", 2, "inactive", true, true))
		case "/api/v2/fleet/config_policies/pol-missing":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errors":["not found"]}`)
		case "/api/v2/fleet/config_policies":
			fmt.Fprintf(
				w,
				`{"data":[%s,%s],"meta":{"page":{"total_count":2}}}`,
				fleetConfigPolicyReadDataJSON("pol-z", 1, "active", false, false),
				fleetConfigPolicyReadDataJSON("pol-a", 3, "inactive", true, true),
			)
		default:
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	api := newTestFleetConfigPolicyAPI(server)

	// Singular data source read with reconciliation summary + resolved target_packages.
	singular := &fleetConfigPolicyDataSource{Api: api, Auth: ctx}
	var singularSchema datasource.SchemaResponse
	singular.Schema(ctx, datasource.SchemaRequest{}, &singularSchema)

	configPlan := tfsdk.Plan{Schema: singularSchema.Schema}
	if diags := configPlan.Set(ctx, &fleetConfigPolicyDataSourceModel{
		ID:             types.StringValue("pol-b"),
		Tags:           types.SetNull(types.StringType),
		TargetPackages: types.ListNull(types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()}),
	}); diags.HasError() {
		t.Fatalf("building singular config: %v", diags)
	}
	singularResp := datasource.ReadResponse{State: tfsdk.State{Schema: singularSchema.Schema}}
	singular.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Raw: configPlan.Raw, Schema: singularSchema.Schema}}, &singularResp)
	if singularResp.Diagnostics.HasError() {
		t.Fatalf("reading singular data source: %v", singularResp.Diagnostics)
	}
	var singularState fleetConfigPolicyDataSourceModel
	if diags := singularResp.State.Get(ctx, &singularState); diags.HasError() {
		t.Fatalf("decoding singular state: %v", diags)
	}
	if singularState.ID.ValueString() != "pol-b" || singularState.Version.ValueInt64() != 2 {
		t.Fatalf("unexpected singular state: %#v", singularState)
	}
	if singularState.LatestReconciliation == nil || singularState.LatestReconciliation.JobID.ValueString() != "job-12345" || singularState.LatestReconciliation.EndTimeUnix.ValueInt64() != 1735689900 {
		t.Fatalf("unexpected latest_reconciliation: %#v", singularState.LatestReconciliation)
	}
	var singularPkgs []fleetConfigPolicyTargetPackageModel
	singularState.TargetPackages.ElementsAs(ctx, &singularPkgs, false)
	if len(singularPkgs) != 2 {
		t.Fatalf("expected 2 prepared target packages on data source, got %#v", singularPkgs)
	}

	// Singular data source 404 returns a clear not-found error.
	missingPlan := tfsdk.Plan{Schema: singularSchema.Schema}
	missingPlan.Set(ctx, &fleetConfigPolicyDataSourceModel{
		ID:             types.StringValue("pol-missing"),
		Tags:           types.SetNull(types.StringType),
		TargetPackages: types.ListNull(types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()}),
	})
	missingResp := datasource.ReadResponse{State: tfsdk.State{Schema: singularSchema.Schema}}
	singular.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Raw: missingPlan.Raw, Schema: singularSchema.Schema}}, &missingResp)
	if !missingResp.Diagnostics.HasError() {
		t.Fatal("expected 404 on singular data source to return an error")
	}

	// Plural data source sorts policies by ID and exposes total_count + null/non-null reconciliations.
	plural := &fleetConfigPoliciesDataSource{Api: api, Auth: ctx}
	var pluralSchema datasource.SchemaResponse
	plural.Schema(ctx, datasource.SchemaRequest{}, &pluralSchema)
	pluralResp := datasource.ReadResponse{State: tfsdk.State{Schema: pluralSchema.Schema}}
	plural.Read(ctx, datasource.ReadRequest{}, &pluralResp)
	if pluralResp.Diagnostics.HasError() {
		t.Fatalf("reading plural data source: %v", pluralResp.Diagnostics)
	}
	var pluralState fleetConfigPoliciesDataSourceModel
	if diags := pluralResp.State.Get(ctx, &pluralState); diags.HasError() {
		t.Fatalf("decoding plural state: %v", diags)
	}
	if pluralState.TotalCount.ValueInt64() != 2 || len(pluralState.Policies) != 2 {
		t.Fatalf("unexpected plural count: %#v", pluralState)
	}
	if pluralState.Policies[0].ID.ValueString() != "pol-a" || pluralState.Policies[1].ID.ValueString() != "pol-z" {
		t.Fatalf("expected policies sorted by ID, got %s then %s", pluralState.Policies[0].ID.ValueString(), pluralState.Policies[1].ID.ValueString())
	}
	if pluralState.Policies[0].LatestReconciliation == nil || pluralState.Policies[1].LatestReconciliation != nil {
		t.Fatalf("unexpected reconciliation presence: first=%#v second=%#v", pluralState.Policies[0].LatestReconciliation, pluralState.Policies[1].LatestReconciliation)
	}
}
