package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFleetConfigPolicyResourceSchemaConstraints(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var response resource.SchemaResponse
	NewFleetConfigPolicyResource().Schema(ctx, resource.SchemaRequest{}, &response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", response.Diagnostics)
	}

	name := response.Schema.Attributes["name"].(resourceschema.StringAttribute)
	if !name.Required || len(name.Validators) < 2 {
		t.Fatal("name must be required and validated for length and non-blank")
	}
	for _, badName := range []string{"", "   "} {
		var resp validator.StringResponse
		for _, v := range name.Validators {
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(badName)}, &resp)
		}
		if !resp.Diagnostics.HasError() {
			t.Fatalf("expected invalid name %q to be rejected", badName)
		}
	}

	for _, clearableAttr := range []string{"description", "query", "status"} {
		attrSchema := response.Schema.Attributes[clearableAttr].(resourceschema.StringAttribute)
		if !attrSchema.Optional || !attrSchema.Computed || attrSchema.Default == nil {
			t.Fatalf("%s must be optional, computed, and have an explicit default", clearableAttr)
		}
		if len(attrSchema.PlanModifiers) > 0 {
			t.Fatalf("%s must not use UseStateForUnknown plan modifiers so omitting it clears state", clearableAttr)
		}
	}

	tagsAttr := response.Schema.Attributes["tags"].(resourceschema.SetAttribute)
	if !tagsAttr.Optional || !tagsAttr.Computed || tagsAttr.Default == nil || len(tagsAttr.PlanModifiers) > 0 {
		t.Fatal("tags must be optional+computed with empty default and no UseStateForUnknown")
	}

	versionAttr := response.Schema.Attributes["version"].(resourceschema.Int64Attribute)
	if !versionAttr.Computed || versionAttr.Optional || versionAttr.Required || len(versionAttr.PlanModifiers) > 0 {
		t.Fatal("version must be Computed-only without UseStateForUnknown")
	}

	if _, exists := response.Schema.Attributes["latest_reconciliation"]; exists {
		t.Fatal("volatile latest_reconciliation must not be on the managed resource schema")
	}

	statusAttr := response.Schema.Attributes["status"].(resourceschema.StringAttribute)
	var statusResp validator.StringResponse
	statusAttr.Validators[0].ValidateString(ctx, validator.StringRequest{Path: path.Root("status"), ConfigValue: types.StringValue("paused")}, &statusResp)
	if !statusResp.Diagnostics.HasError() {
		t.Fatal("invalid status must be rejected")
	}
}

func TestFleetConfigOperationsValidator(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	v := fleetConfigOperationsValidator{}

	validCases := []string{
		`[{"file_op":"merge-patch","file_path":"/datadog.yaml","patch":{"tags":["env:prod"]}},{"file_op":"merge-patch","file_path":"/conf.d/postgres.d/conf.yaml","patch":{"instances":[{"password":"ENC[vault_pg_password]"}]}}]`,
		`[{"file_op":"delete","file_path":"/conf.d/custom.d/conf.yaml"}]`,
		`[{"file_op":"jq","file_path":"/datadog.yaml","transform":".tags += [$tag]","arguments":{"tag":"env:prod"}}]`,
	}
	for _, valid := range validCases {
		var resp validator.StringResponse
		v.ValidateString(ctx, validator.StringRequest{Path: path.Root("config_operations"), ConfigValue: types.StringValue(valid)}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("expected valid config_operations %s to pass, got %v", valid, resp.Diagnostics)
		}
	}

	invalidCases := []struct {
		name  string
		value string
	}{
		{"empty array", `[]`},
		{"not json", `not-json`},
		{"relative path without leading slash", `[{"file_op":"delete","file_path":"datadog.yaml"}]`},
		{"linux prefix path", `[{"file_op":"delete","file_path":"/etc/datadog-agent/datadog.yaml"}]`},
		{"windows prefix path", `[{"file_op":"delete","file_path":"c:/programdata/datadog/datadog.yaml"}]`},
		{"backslash path", `[{"file_op":"delete","file_path":"\\datadog.yaml"}]`},
		{"merge-patch non-object", `[{"file_op":"merge-patch","file_path":"/datadog.yaml","patch":["a"]}]`},
		{"jq missing transform", `[{"file_op":"jq","file_path":"/datadog.yaml","arguments":{"tag":"a"}}]`},
		{"jq non-object arguments", `[{"file_op":"jq","file_path":"/datadog.yaml","transform":".","arguments":[]}]`},
		{"unknown file_op", `[{"file_op":"replace","file_path":"/datadog.yaml"}]`},
		{"SEC placeholder rejected in v1", `[{"file_op":"merge-patch","file_path":"/conf.d/postgres.d/conf.yaml","patch":{"instances":[{"password":"SEC[12345678-1234-1234-1234-1234567890ab]"}]}}]`},
		{"RES placeholder rejected in v1", `[{"file_op":"merge-patch","file_path":"/conf.d/postgres.d/conf.yaml","patch":{"instances":[{"password":"RES[12345678-1234-1234-1234-1234567890ab]"}]}}]`},
	}
	for _, tc := range invalidCases {
		var resp validator.StringResponse
		v.ValidateString(ctx, validator.StringRequest{Path: path.Root("config_operations"), ConfigValue: types.StringValue(tc.value)}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatalf("case %q: expected config_operations %s to be rejected", tc.name, tc.value)
		}
	}
}

func TestFleetTargetPackageValidators(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	nameValidator := fleetTargetPackageNameValidator{}
	var okResp validator.StringResponse
	nameValidator.ValidateString(ctx, validator.StringRequest{Path: path.Root("target_packages"), ConfigValue: types.StringValue("datadog-apm-library-java")}, &okResp)
	if okResp.Diagnostics.HasError() {
		t.Fatalf("expected datadog-apm-library-java to pass, got %v", okResp.Diagnostics)
	}

	for _, bad := range []string{"datadog-apm-inject", "datadog-agent", "DATADOG-APM-library-java"} {
		var resp validator.StringResponse
		nameValidator.ValidateString(ctx, validator.StringRequest{Path: path.Root("target_packages"), ConfigValue: types.StringValue(bad)}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatalf("expected package name %q to be rejected", bad)
		}
	}

	dupValidator := fleetTargetPackagesUniqueNamesValidator{}
	dupList, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()}, []fleetConfigPolicyTargetPackageModel{
		{Name: types.StringValue("datadog-apm-library-java"), Version: types.StringValue("1.50.0")},
		{Name: types.StringValue("datadog-apm-library-java"), Version: types.StringValue("1.51.0")},
	})
	if diags.HasError() {
		t.Fatalf("building duplicate list: %v", diags)
	}
	var listResp validator.ListResponse
	dupValidator.ValidateList(ctx, validator.ListRequest{Path: path.Root("target_packages"), ConfigValue: dupList}, &listResp)
	if !listResp.Diagnostics.HasError() {
		t.Fatal("expected duplicate target_packages names to be rejected")
	}
}

func TestBuildFleetConfigPolicyUpdateRequestSendsExplicitStatusAndVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	state := testFleetConfigPolicyResourceModel(t, "inactive", 3)
	plan := testFleetConfigPolicyResourceModel(t, "inactive", 0)
	plan.Description = types.StringValue("")
	plan.Query = types.StringValue("")
	plan.Tags = types.SetValueMust(types.StringType, []attr.Value{})
	plan.TargetPackages = fleetConfigPolicyEmptyTargetPackagesList()

	req, diags := buildFleetConfigPolicyUpdateRequest(ctx, &state, &plan)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshaling request: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshaling request: %v", err)
	}
	data := decoded["data"].(map[string]any)
	if data["id"] != "abcd-abcde-abcd" {
		t.Fatalf("expected data.id to be set, got %v", data["id"])
	}
	attrs := data["attributes"].(map[string]any)
	if attrs["status"] != "inactive" {
		t.Fatalf("expected explicit status=inactive on PUT, got %v", attrs["status"])
	}
	if attrs["version"] != float64(3) {
		t.Fatalf("expected version=3 on PUT, got %v", attrs["version"])
	}
	if attrs["description"] != "" || attrs["query"] != "" {
		t.Fatalf("expected empty description and query to be sent explicitly to clear, got description=%v query=%v", attrs["description"], attrs["query"])
	}

	// When state.Version is unknown/0, version must be omitted (not 0 or null).
	stateNoVersion := testFleetConfigPolicyResourceModel(t, "inactive", 0)
	stateNoVersion.Version = types.Int64Null()
	reqNoVer, diags := buildFleetConfigPolicyUpdateRequest(ctx, &stateNoVersion, &plan)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	rawNoVer, err := json.Marshal(reqNoVer)
	if err != nil {
		t.Fatalf("marshaling request without version: %v", err)
	}
	if strings.Contains(string(rawNoVer), `"version"`) {
		t.Fatalf("expected version key to be omitted when state version is null, got %s", rawNoVer)
	}
}

func TestFleetConfigPolicyResourceLifecycleAndInjectorFiltering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	var capturedMethods []string
	var lastPutBody string
	read404 := false
	put409 := false
	delete404 := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedMethods = append(capturedMethods, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/fleet/config_policies":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, fleetConfigPolicyWriteResponseJSON("pol-12345-abcd", 1, "inactive", true))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/fleet/config_policies/pol-12345-abcd":
			if read404 {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"errors":["not found"]}`)
				return
			}
			fmt.Fprint(w, fleetConfigPolicyReadResponseJSON("pol-12345-abcd", 1, "inactive", true, false))
		case r.Method == http.MethodPut && r.URL.Path == "/api/v2/fleet/config_policies/pol-12345-abcd":
			bodyBytes, _ := io.ReadAll(r.Body)
			lastPutBody = string(bodyBytes)
			if put409 {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"errors":["version mismatch"]}`)
				return
			}
			fmt.Fprint(w, fleetConfigPolicyWriteResponseJSON("pol-12345-abcd", 2, "inactive", false))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v2/fleet/config_policies/pol-12345-abcd":
			if delete404 {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"errors":["not found"]}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusBadRequest)
		}
	}))
	defer server.Close()

	api := newTestFleetConfigPolicyAPI(server)
	res := &fleetConfigPolicyResource{Api: api, Auth: ctx}
	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	// 1. Create: server injects datadog-apm-inject, resource filters it from target_packages
	// while exposing both packages in resolved_target_packages.
	createModel := testFleetConfigPolicyResourceModel(t, "inactive", 0)
	createModel.ID = types.StringUnknown()
	createModel.Version = types.Int64Unknown()
	createModel.ResolvedTargetPackages = types.ListUnknown(types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()})
	createPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := createPlan.Set(ctx, &createModel); diags.HasError() {
		t.Fatalf("setting create plan: %v", diags)
	}
	createResp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Create(ctx, resource.CreateRequest{Plan: createPlan}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("create failed: %v", createResp.Diagnostics)
	}
	var afterCreate fleetConfigPolicyResourceModel
	if diags := createResp.State.Get(ctx, &afterCreate); diags.HasError() {
		t.Fatalf("reading create state: %v", diags)
	}
	if afterCreate.ID.ValueString() != "pol-12345-abcd" || afterCreate.Version.ValueInt64() != 1 {
		t.Fatalf("unexpected create state: id=%s version=%d", afterCreate.ID.ValueString(), afterCreate.Version.ValueInt64())
	}
	var userPkgs, resolvedPkgs []fleetConfigPolicyTargetPackageModel
	afterCreate.TargetPackages.ElementsAs(ctx, &userPkgs, false)
	afterCreate.ResolvedTargetPackages.ElementsAs(ctx, &resolvedPkgs, false)
	if len(userPkgs) != 1 || userPkgs[0].Name.ValueString() != "datadog-apm-library-java" {
		t.Fatalf("expected datadog-apm-inject to be filtered from target_packages, got %#v", userPkgs)
	}
	if len(resolvedPkgs) != 2 || resolvedPkgs[1].Name.ValueString() != "datadog-apm-inject" {
		t.Fatalf("expected resolved_target_packages to contain server-injected injector, got %#v", resolvedPkgs)
	}

	// 2. Read: normal read preserves filtered target_packages and resolved_target_packages.
	readResp := resource.ReadResponse{State: createResp.State}
	res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read failed: %v", readResp.Diagnostics)
	}

	// 3. Update 409 Conflict produces an actionable version-conflict diagnostic.
	put409 = true
	updateModel := afterCreate
	updateModel.Description = types.StringValue("")
	updateModel.TargetPackages = fleetConfigPolicyEmptyTargetPackagesList()
	updateModel.Version = types.Int64Unknown()
	updateModel.ResolvedTargetPackages = types.ListUnknown(types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()})
	updatePlan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := updatePlan.Set(ctx, &updateModel); diags.HasError() {
		t.Fatalf("setting update plan: %v", diags)
	}
	conflictResp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Update(ctx, resource.UpdateRequest{State: createResp.State, Plan: updatePlan}, &conflictResp)
	if !conflictResp.Diagnostics.HasError() || !strings.Contains(conflictResp.Diagnostics.Errors()[0].Summary(), "version conflict") {
		t.Fatalf("expected version conflict diagnostic on 409, got %v", conflictResp.Diagnostics)
	}

	// 4. Update succeeds and increments version to 2.
	put409 = false
	updateResp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	res.Update(ctx, resource.UpdateRequest{State: createResp.State, Plan: updatePlan}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("update failed: %v", updateResp.Diagnostics)
	}
	if !strings.Contains(lastPutBody, `"version":1`) || !strings.Contains(lastPutBody, `"status":"inactive"`) {
		t.Fatalf("expected PUT body to carry version:1 and status:inactive, got %s", lastPutBody)
	}
	var afterUpdate fleetConfigPolicyResourceModel
	updateResp.State.Get(ctx, &afterUpdate)
	if afterUpdate.Version.ValueInt64() != 2 {
		t.Fatalf("expected version=2 after update, got %d", afterUpdate.Version.ValueInt64())
	}

	// 5. Read 404 removes resource from state cleanly.
	read404 = true
	read404Resp := resource.ReadResponse{State: updateResp.State}
	res.Read(ctx, resource.ReadRequest{State: updateResp.State}, &read404Resp)
	if read404Resp.Diagnostics.HasError() {
		t.Fatalf("read 404 should remove state without error, got %v", read404Resp.Diagnostics)
	}
	if !read404Resp.State.Raw.IsNull() {
		t.Fatal("expected state to be removed on Read 404")
	}

	// 6. Delete 404 is idempotent.
	delete404 = true
	deleteResp := resource.DeleteResponse{State: updateResp.State}
	res.Delete(ctx, resource.DeleteRequest{State: updateResp.State}, &deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("delete 404 must be idempotent, got %v", deleteResp.Diagnostics)
	}

	if len(capturedMethods) != 6 {
		t.Fatalf("expected 6 API calls, got %d: %v", len(capturedMethods), capturedMethods)
	}
}

func newTestFleetConfigPolicyAPI(server *httptest.Server) *datadogV2.FleetAutomationApi {
	clientConfig := datadog.NewConfiguration()
	clientConfig.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	clientConfig.OperationServers = nil
	clientConfig.HTTPClient = server.Client()
	for _, op := range []string{
		"v2.ListFleetConfigPoliciesV2",
		"v2.CreateFleetConfigPolicyV2",
		"v2.GetFleetConfigPolicyV2",
		"v2.UpdateFleetConfigPolicyV2",
		"v2.DeleteFleetConfigPolicyV2",
	} {
		clientConfig.SetUnstableOperationEnabled(op, true)
	}
	return datadogV2.NewFleetAutomationApi(datadog.NewAPIClient(clientConfig))
}

func testFleetConfigPolicyResourceModel(t *testing.T, status string, version int64) fleetConfigPolicyResourceModel {
	t.Helper()
	ctx := context.Background()
	tags, diags := types.SetValueFrom(ctx, types.StringType, []string{"team:fleet"})
	if diags.HasError() {
		t.Fatalf("building tags: %v", diags)
	}
	pkgs, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: fleetConfigPolicyTargetPackageAttrTypes()}, []fleetConfigPolicyTargetPackageModel{
		{Name: types.StringValue("datadog-apm-library-java"), Version: types.StringValue("1.50.0")},
	})
	if diags.HasError() {
		t.Fatalf("building target_packages: %v", diags)
	}
	return fleetConfigPolicyResourceModel{
		ID:                     types.StringValue("abcd-abcde-abcd"),
		Name:                   types.StringValue("Production agent tags"),
		Description:            types.StringValue("Managed by Terraform"),
		Status:                 types.StringValue(status),
		Query:                  types.StringValue("env:staging"),
		Tags:                   tags,
		ConfigOperations:       jsontypes.NewNormalizedValue(`[{"file_op": "merge-patch", "file_path": "/datadog.yaml", "patch": {"tags": ["env:staging"]}}]`),
		TargetPackages:         pkgs,
		ResolvedTargetPackages: pkgs,
		Version:                types.Int64Value(version),
	}
}

func fleetConfigPolicyWriteResponseJSON(id string, version int64, status string, withPackages bool) string {
	pkgs := `[]`
	if withPackages {
		pkgs = `[{"name":"datadog-apm-library-java","version":"1.50.0"},{"name":"datadog-apm-inject","version":"0.42.0"}]`
	}
	return fmt.Sprintf(`{"data":{"id":%q,"type":"config_policy","attributes":{"version":%d,"name":"Production agent tags","description":"Managed by Terraform","target_packages":%s,"status":%q,"tags":["team:fleet"],"query":"env:staging","config_operations":"[{\"file_op\":\"merge-patch\",\"file_path\":\"/datadog.yaml\",\"patch\":{\"tags\":[\"env:staging\"]}}]","created_by":"user@example.com","updated_by":"user@example.com","created_at_unix":1735689600,"updated_at_unix":1735689700}}}`, id, version, pkgs, status)
}

func fleetConfigPolicyReadResponseJSON(id string, version int64, status string, withPackages bool, withReconciliation bool) string {
	return fmt.Sprintf(`{"data":%s}`, fleetConfigPolicyReadDataJSON(id, version, status, withPackages, withReconciliation))
}

func fleetConfigPolicyReadDataJSON(id string, version int64, status string, withPackages bool, withReconciliation bool) string {
	pkgs := `[]`
	if withPackages {
		pkgs = `[{"name":"datadog-apm-library-java","version":"1.50.0"},{"name":"datadog-apm-inject","version":"0.42.0"}]`
	}
	recon := `null`
	if withReconciliation {
		recon = `{"job_id":"job-12345","high_level_status":"done","start_time_unix":1735689600,"end_time_unix":1735689900,"counts_per_status":{"succeeded":42,"pending":0}}`
	}
	return fmt.Sprintf(`{"id":%q,"type":"config_policy","attributes":{"version":%d,"name":"Production agent tags","description":"Managed by Terraform","target_packages":%s,"status":%q,"tags":["team:fleet"],"query":"env:staging","config_operations":"[{\"file_op\":\"merge-patch\",\"file_path\":\"/datadog.yaml\",\"patch\":{\"tags\":[\"env:staging\"]}}]","created_by":"user@example.com","updated_by":"user@example.com","created_at_unix":1735689600,"updated_at_unix":1735689700,"latest_reconciliation":%s}}`, id, version, pkgs, status, recon)
}

func TestCanonicalizeFleetConfigOperationsJSON(t *testing.T) {
	t.Parallel()

	input := `[{"patch": {"log_level": "warn", "count": 9007199254740993}, "file_op": "merge-patch", "file_path": "/datadog.yaml"}, {"jq": ".a > 1 && .b < 2", "file_path": "/datadog.yaml", "file_op": "jq"}]`
	want := `[{"file_op":"merge-patch","file_path":"/datadog.yaml","patch":{"count":9007199254740993,"log_level":"warn"}},{"file_op":"jq","file_path":"/datadog.yaml","jq":".a > 1 && .b < 2"}]`
	if got := canonicalizeFleetConfigOperationsJSON(input); got != want {
		t.Fatalf("canonicalizeFleetConfigOperationsJSON() =\n%s\nwant:\n%s", got, want)
	}

	if got := canonicalizeFleetConfigOperationsJSON("not-json"); got != "not-json" {
		t.Fatalf("expected invalid JSON to fall back verbatim, got %q", got)
	}
}
