package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const testFeatureFlagID = "550e8400-e29b-41d4-a716-446655440000"
const testFeatureVariantID = "550e8400-e29b-41d4-a716-446655440001"

func testFeatureFlagModel(t *testing.T) featureFlagModel {
	t.Helper()
	variants, d := types.MapValueFrom(context.Background(), featureFlagVariantType, map[string]featureFlagVariantModel{
		"control": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue(`"original"`)},
	})
	if d.HasError() {
		t.Fatal(d)
	}
	return featureFlagModel{ID: types.StringValue(testFeatureFlagID), Key: types.StringValue("poc-flag"), Name: types.StringValue("POC flag"), Description: types.StringValue(""), ValueType: types.StringValue("STRING"), Variants: variants, JSONSchema: jsontypes.NewNormalizedNull(), Tags: types.SetValueMust(types.StringType, nil), DistributionChannel: types.StringValue("ALL"), RequireApproval: types.BoolValue(false), TerraformManaged: types.BoolValue(true), Archived: types.BoolValue(false)}
}
func testFeatureFlagAPIResponse() datadogV2.FeatureFlagResponse {
	a := datadogV2.FeatureFlagAttributes{Key: "poc-flag", Name: "POC flag", Description: "", ValueType: datadogV2.ValueType("STRING"), Variants: []datadogV2.Variant{{Id: uuid.MustParse(testFeatureVariantID), Key: "control", Name: "Control", Value: "original"}}}
	a.SetDistributionChannel("ALL")
	a.SetRequireApproval(false)
	a.SetTerraformManaged(true)
	return datadogV2.FeatureFlagResponse{Data: datadogV2.FeatureFlag{Id: uuid.MustParse(testFeatureFlagID), Type: datadogV2.CreateFeatureFlagDataType("feature-flags"), Attributes: a}}
}
func testFeatureFlagResource(t *testing.T, handler http.HandlerFunc) *featureFlagResource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	return &featureFlagResource{Api: datadogV2.NewFeatureFlagsApi(datadog.NewAPIClient(config)), Auth: context.Background()}
}
func testFeatureFlagPlan(t *testing.T, r *featureFlagResource, m featureFlagModel) tfsdk.Plan {
	t.Helper()
	var schema resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schema)
	plan := tfsdk.Plan{Schema: schema.Schema}
	if d := plan.Set(context.Background(), &m); d.HasError() {
		t.Fatal(d)
	}
	return plan
}
func testFeatureFlagState(t *testing.T, r *featureFlagResource, m featureFlagModel) tfsdk.State {
	p := testFeatureFlagPlan(t, r, m)
	return tfsdk.State{Schema: p.Schema, Raw: p.Raw}
}
func testFeatureFlagConfig(t *testing.T, r *featureFlagResource, m featureFlagModel) tfsdk.Config {
	p := testFeatureFlagPlan(t, r, m)
	return tfsdk.Config{Schema: p.Schema, Raw: p.Raw}
}

// testFeatureFlagUpdate runs Update the way the framework does: the response state starts as the plan.
func testFeatureFlagUpdate(t *testing.T, r *featureFlagResource, prior, plan, config featureFlagModel) resource.UpdateResponse {
	t.Helper()
	p := testFeatureFlagPlan(t, r, plan)
	response := resource.UpdateResponse{State: tfsdk.State{Schema: p.Schema, Raw: p.Raw}}
	r.Update(context.Background(), resource.UpdateRequest{State: testFeatureFlagState(t, r, prior), Plan: p, Config: testFeatureFlagConfig(t, r, config)}, &response)
	return response
}

// testFeatureFlagWire returns data.id and the attributes exactly as sent on the wire.
func testFeatureFlagWire(t *testing.T, body interface{}) (string, map[string]interface{}) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Data struct {
			ID         string                 `json:"id"`
			Attributes map[string]interface{} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	return wire.Data.ID, wire.Data.Attributes
}

const testFeatureFlagUpdatePath = "/api/v2/feature-flags/" + testFeatureFlagID

func testFeatureFlagWrite(t *testing.T, w http.ResponseWriter, status int, body interface{}) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Error(err)
	}
}
func TestFeatureFlagValues(t *testing.T) {
	for _, tt := range []struct {
		kind, input, want string
		valid             bool
	}{
		{"INTEGER", "9223372036854775807", "9223372036854775807", true},
		{"INTEGER", "9223372036854775808", "", false}, {"INTEGER", "1.1", "", false},
		{"BOOLEAN", "false", "false", true}, {"NUMERIC", "0", "0", true}, {"NUMERIC", "1e400", "", false},
		{"STRING", `"control"`, "control", true}, {"STRING", `""`, "", true},
		{"JSON", `{"nested":null}`, `{"nested":null}`, true}, {"JSON", "[]", "", false}, {"JSON", "null", "", false},
		{"BOOLEAN", "false true", "", false},
	} {
		t.Run(tt.kind+tt.input, func(t *testing.T) {
			got, err := featureFlagWireValue(tt.kind, tt.input)
			if (err == nil) != tt.valid || got != tt.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}
func TestFeatureFlagUpdateBodyIsCompleteDefinition(t *testing.T) {
	ctx := context.Background()
	plan := testFeatureFlagModel(t)
	config := plan
	config.DistributionChannel = types.StringNull()
	config.RequireApproval = types.BoolNull()
	body, d := featureFlagUpdateBody(ctx, &plan, &config)
	if d.HasError() {
		t.Fatal(d)
	}
	_, attrs := testFeatureFlagWire(t, body)
	// The API keeps omitted fields, so an unset json_schema and tags are sent empty to clear them;
	// unconfigured settings are omitted so the API preserves them. key and value_type cannot change.
	for _, field := range []string{"key", "value_type", "distribution_channel", "require_approval", "default_variant_key", "staleness_status", "terraform_managed"} {
		if _, present := attrs[field]; present {
			t.Errorf("%s must be omitted: %v", field, attrs)
		}
	}
	if schema, present := attrs["json_schema"]; !present || schema != "" {
		t.Errorf("json_schema must be sent empty to clear it: %v", attrs)
	}
	if tags, present := attrs["tags"]; !present || len(tags.([]interface{})) != 0 {
		t.Errorf("tags must be sent empty to clear them: %v", attrs)
	}
	if attrs["name"] != "POC flag" || attrs["description"] != "" {
		t.Fatalf("incomplete definition: %v", attrs)
	}
	variants := attrs["variants"].([]interface{})
	if len(variants) != 1 || variants[0].(map[string]interface{})["key"] != "control" || variants[0].(map[string]interface{})["value"] != "original" {
		t.Fatalf("variants must be sent decoded and complete: %v", variants)
	}
	create, d := featureFlagCreateBody(ctx, &plan)
	if d.HasError() || create.Data.Attributes.Variants[0].Value != "original" {
		t.Fatal("STRING was not decoded")
	}
}
func TestFeatureFlagCreatePreservesIDAfterReadFailure(t *testing.T) {
	ctx := context.Background()
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == http.MethodPost {
			testFeatureFlagWrite(t, w, 201, testFeatureFlagAPIResponse())
			return
		}
		testFeatureFlagWrite(t, w, 503, map[string]interface{}{"errors": []string{"unavailable"}})
	})
	model := testFeatureFlagModel(t)
	model.ID = types.StringUnknown()
	model.DistributionChannel = types.StringUnknown()
	model.RequireApproval = types.BoolUnknown()
	model.Archived = types.BoolUnknown()
	plan := testFeatureFlagPlan(t, r, model)
	response := resource.CreateResponse{State: tfsdk.State{Raw: plan.Raw, Schema: plan.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &response)
	if !response.Diagnostics.HasError() {
		t.Fatal("read failure must be reported")
	}
	var got featureFlagModel
	if d := response.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.ID.ValueString() != testFeatureFlagID || got.DistributionChannel.IsUnknown() {
		t.Fatalf("identity/defaults lost: %#v", got)
	}
}
func TestFeatureFlagLifecycle(t *testing.T) {
	ctx := context.Background()
	flag := testFeatureFlagAPIResponse()
	writes := 0
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method != "GET" && q.URL.Query().Get("creation_source") != "TF" {
			t.Error("create, update and archive must be attributed to Terraform")
		}
		switch {
		case q.Method == "POST" && q.URL.Path == "/api/v2/feature-flags":
			writes++
			testFeatureFlagWrite(t, w, 201, flag)
		case q.Method == "GET":
			testFeatureFlagWrite(t, w, 200, flag)
		case q.Method == "PUT" && q.URL.Path == testFeatureFlagUpdatePath:
			writes++
			var body datadogV2.UpdateFeatureFlagRequest
			if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			a := body.Data.Attributes
			if a.GetName() != "Renamed" || a.GetDescription() != "Updated description" || a.GetDistributionChannel() != datadogV2.FeatureFlagDistributionChannel("SERVER") || !a.GetRequireApproval() || len(a.Variants) != 1 {
				t.Errorf("update must send the complete definition: %#v", body.Data)
			}
			flag.Data.Attributes.Name = body.Data.Attributes.GetName()
			flag.Data.Attributes.Description = body.Data.Attributes.GetDescription()
			flag.Data.Attributes.SetDistributionChannel(string(body.Data.Attributes.GetDistributionChannel()))
			flag.Data.Attributes.SetRequireApproval(body.Data.Attributes.GetRequireApproval())
			testFeatureFlagWrite(t, w, 200, flag)
		case q.Method == "POST" && strings.HasSuffix(q.URL.Path, "/archive"):
			writes++
			flag.Data.Attributes.SetArchivedAt(time.Now().UTC())
			testFeatureFlagWrite(t, w, 200, flag)
		default:
			t.Errorf("unexpected %s %s", q.Method, q.URL.Path)
			w.WriteHeader(400)
		}
	})
	model := testFeatureFlagModel(t)
	plan := testFeatureFlagPlan(t, r, model)
	created := resource.CreateResponse{State: tfsdk.State{Raw: plan.Raw, Schema: plan.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	if created.Diagnostics.HasError() {
		t.Fatal(created.Diagnostics)
	}
	model.Name = types.StringValue("Renamed")
	model.Description = types.StringValue("Updated description")
	model.DistributionChannel = types.StringValue("SERVER")
	model.RequireApproval = types.BoolValue(true)
	plan = testFeatureFlagPlan(t, r, model)
	updated := resource.UpdateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: plan.Raw}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: created.State, Config: testFeatureFlagConfig(t, r, model)}, &updated)
	if updated.Diagnostics.HasError() {
		t.Fatal(updated.Diagnostics)
	}
	var got featureFlagModel
	if d := updated.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.Name.ValueString() != "Renamed" || got.Description.ValueString() != "Updated description" || got.DistributionChannel.ValueString() != "SERVER" || !got.RequireApproval.ValueBool() || got.ID.ValueString() != testFeatureFlagID {
		t.Fatal("incorrect updated state")
	}
	imported := resource.ImportStateResponse{State: tfsdk.State{Schema: plan.Schema, Raw: tftypes.NewValue(plan.Schema.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: testFeatureFlagID}, &imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	if writes != 2 {
		t.Fatal("import wrote to API")
	}
	deleted := resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: updated.State}, &deleted)
	if deleted.Diagnostics.HasError() {
		t.Fatal(deleted.Diagnostics)
	}
	if writes != 3 || flag.Data.Attributes.ArchivedAt.Get() == nil || !flag.Data.Attributes.GetTerraformManaged() {
		t.Fatal("destroy must archive")
	}
	r.Delete(ctx, resource.DeleteRequest{State: updated.State}, &deleted)
	if deleted.Diagnostics.HasError() || writes != 3 {
		t.Fatal("already archived destroy must be read-only")
	}
}
func TestFeatureFlagSuggestionFailsAndPreservesObservedState(t *testing.T) {
	ctx := context.Background()
	flag := testFeatureFlagAPIResponse()
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == "PUT" {
			testFeatureFlagWrite(t, w, 201, map[string]interface{}{"data": map[string]string{"type": "suggestions", "id": "pending"}})
			return
		}
		testFeatureFlagWrite(t, w, 200, flag)
	})
	prior := testFeatureFlagModel(t)
	plan := prior
	plan.Name = types.StringValue("not applied")
	response := testFeatureFlagUpdate(t, r, prior, plan, plan)
	if !response.Diagnostics.HasError() {
		t.Fatal("suggestion cannot be successful")
	}
	if !strings.Contains(fmt.Sprint(response.Diagnostics), "approval") {
		t.Fatal(response.Diagnostics)
	}
	var got featureFlagModel
	if d := response.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.Name.ValueString() != "POC flag" || got.ID.ValueString() != testFeatureFlagID {
		t.Fatal("unapplied desired state was stored")
	}
}
func TestFeatureFlagArchiveSuggestionAndConflict(t *testing.T) {
	for _, status := range []int{201, 409} {
		for _, archived := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d/%t", status, archived), func(t *testing.T) {
				flag := testFeatureFlagAPIResponse()
				attempted := false
				r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
					if q.Method == "POST" {
						attempted = true
						testFeatureFlagWrite(t, w, status, map[string]interface{}{"errors": []string{"not applied"}})
						return
					}
					if attempted && archived {
						flag.Data.Attributes.SetArchivedAt(time.Now().UTC())
					}
					testFeatureFlagWrite(t, w, 200, flag)
				})
				response := resource.DeleteResponse{}
				r.Delete(context.Background(), resource.DeleteRequest{State: testFeatureFlagState(t, r, testFeatureFlagModel(t))}, &response)
				wantError := status == 201 || !archived
				if response.Diagnostics.HasError() != wantError {
					t.Fatalf("diagnostics: %v", response.Diagnostics)
				}
			})
		}
	}
}
func TestFeatureFlagReadNotFoundVersusForbidden(t *testing.T) {
	for _, status := range []int{404, 403} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				testFeatureFlagWrite(t, w, status, map[string]interface{}{"errors": []string{"failure"}})
			})
			state := testFeatureFlagState(t, r, testFeatureFlagModel(t))
			response := resource.ReadResponse{State: state}
			r.Read(context.Background(), resource.ReadRequest{State: state}, &response)
			if response.State.Raw.IsNull() != (status == 404) || response.Diagnostics.HasError() != (status == 403) {
				t.Fatal(response.Diagnostics)
			}
		})
	}
}
func TestFeatureFlagVariantTransitions(t *testing.T) {
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	old, _ := featureFlagVariants(ctx, &prior)
	old["other"] = featureFlagVariantModel{ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("Other"), Value: jsontypes.NewNormalizedValue(`"other"`)}
	old["legacy"] = featureFlagVariantModel{ID: types.StringValue("550e8400-e29b-41d4-a716-446655440003"), Name: types.StringValue("Legacy"), Value: jsontypes.NewNormalizedValue(`"legacy"`)}
	prior.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, old)
	variant := func(name, value string) featureFlagVariantModel {
		return featureFlagVariantModel{ID: types.StringUnknown(), Name: types.StringValue(name), Value: jsontypes.NewNormalizedValue(value)}
	}
	for name, tc := range map[string]struct {
		desired map[string]featureFlagVariantModel
		wantErr bool
	}{
		// legacy is removed and control takes its name; new takes the name control gives up.
		"reuse freed names": {map[string]featureFlagVariantModel{"control": variant("Legacy", `"original"`), "other": variant("Other", `"changed"`), "new": variant("Control", `"new"`)}, false},
		"swap":              {map[string]featureFlagVariantModel{"control": variant("Other", `"original"`), "other": variant("Control", `"other"`), "legacy": variant("Legacy", `"legacy"`)}, true},
		"chain":             {map[string]featureFlagVariantModel{"control": variant("Other", `"original"`), "other": variant("Renamed", `"other"`), "legacy": variant("Legacy", `"legacy"`)}, true},
	} {
		t.Run(name, func(t *testing.T) {
			plan := prior
			plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, tc.desired)
			d := validateFeatureFlagTransition(&prior, &plan, old, tc.desired)
			if d.HasError() != tc.wantErr {
				t.Fatalf("wantErr=%t, diagnostics=%v", tc.wantErr, d)
			}
			if tc.wantErr && !strings.Contains(d[0].Summary(), "cannot move between existing variants") {
				t.Fatal(d)
			}
		})
	}
	plan := prior
	plan.ValueType = types.StringValue("JSON")
	if d := validateFeatureFlagTransition(&prior, &plan, old, old); !d.HasError() {
		t.Fatal("type edit must fail")
	}
}
func TestFeatureFlagUpdateSendsVariantChangesInOneRequest(t *testing.T) {
	ctx := context.Background()
	const otherID = "550e8400-e29b-41d4-a716-446655440002"
	flag := testFeatureFlagAPIResponse()
	flag.Data.Attributes.Variants = append(flag.Data.Attributes.Variants, datadogV2.Variant{Id: uuid.MustParse(otherID), Key: "other", Name: "Other", Value: "other"})
	prior := testFeatureFlagModel(t)
	if d := flattenFeatureFlag(ctx, &prior, flag.Data); d.HasError() {
		t.Fatal(d)
	}
	writes := 0
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method != http.MethodPut || q.URL.Path != testFeatureFlagUpdatePath {
			t.Errorf("unexpected %s %s", q.Method, q.URL.Path)
			w.WriteHeader(400)
			return
		}
		writes++
		var body datadogV2.UpdateFeatureFlagRequest
		if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		names := map[string]string{}
		for _, v := range body.Data.Attributes.Variants {
			names[v.Key] = v.Name
		}
		// other is removed and control takes its name; new takes the name control gives up.
		if len(names) != 2 || names["control"] != "Other" || names["new"] != "Control" {
			t.Errorf("changes must be sent as one definition: %v", names)
		}
		flag.Data.Attributes.Variants = []datadogV2.Variant{
			{Id: uuid.MustParse(testFeatureVariantID), Key: "control", Name: "Other", Value: "original"},
			{Id: uuid.MustParse("550e8400-e29b-41d4-a716-446655440009"), Key: "new", Name: "Control", Value: "new"},
		}
		testFeatureFlagWrite(t, w, 200, flag)
	})
	plan := prior
	plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, map[string]featureFlagVariantModel{
		"control": {ID: types.StringUnknown(), Name: types.StringValue("Other"), Value: jsontypes.NewNormalizedValue(`"original"`)},
		"new":     {ID: types.StringUnknown(), Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue(`"new"`)},
	})
	plan.DistributionChannel = types.StringUnknown()
	plan.RequireApproval = types.BoolUnknown()
	config := plan
	config.DistributionChannel = types.StringNull()
	config.RequireApproval = types.BoolNull()
	response := testFeatureFlagUpdate(t, r, prior, plan, config)
	if response.Diagnostics.HasError() || writes != 1 {
		t.Fatalf("writes %d, %v", writes, response.Diagnostics)
	}
	var got featureFlagModel
	if d := response.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	observed, _ := featureFlagVariants(ctx, &got)
	if observed["control"].Name.ValueString() != "Other" || observed["control"].ID.ValueString() != testFeatureVariantID || observed["new"].ID.ValueString() != "550e8400-e29b-41d4-a716-446655440009" {
		t.Fatalf("state must come from the response: %v", observed)
	}
	if _, exists := observed["other"]; exists {
		t.Fatal("removed variant must leave state")
	}
	if got.DistributionChannel.ValueString() != "ALL" || got.RequireApproval.IsUnknown() {
		t.Fatal("computed settings must be known after apply")
	}
}

func TestFeatureFlagUpdateFailureLeavesStateUnchanged(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			ctx := context.Background()
			flag := testFeatureFlagAPIResponse()
			writes := 0
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				if q.Method == http.MethodPut {
					writes++
					testFeatureFlagWrite(t, w, status, map[string]interface{}{"errors": []string{"rejected"}})
					return
				}
				testFeatureFlagWrite(t, w, 200, flag)
			})
			prior := testFeatureFlagModel(t)
			plan := prior
			plan.Name = types.StringValue("not applied")
			response := testFeatureFlagUpdate(t, r, prior, plan, plan)
			if !response.Diagnostics.HasError() || writes != 1 {
				t.Fatalf("writes %d, %v", writes, response.Diagnostics)
			}
			var got featureFlagModel
			if d := response.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if got.Name.ValueString() != "POC flag" || got.ID.ValueString() != testFeatureFlagID {
				t.Fatal("unapplied desired state was stored")
			}
		})
	}
}

func TestFeatureFlagUpdateLostResponseRefreshesState(t *testing.T) {
	ctx := context.Background()
	flag := testFeatureFlagAPIResponse()
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == http.MethodPut {
			// The update committed, but the response failed.
			flag.Data.Attributes.Name = "Renamed"
			testFeatureFlagWrite(t, w, 500, map[string]interface{}{"errors": []string{"internal"}})
			return
		}
		testFeatureFlagWrite(t, w, 200, flag)
	})
	prior := testFeatureFlagModel(t)
	plan := prior
	plan.Name = types.StringValue("Renamed")
	response := testFeatureFlagUpdate(t, r, prior, plan, plan)
	if !response.Diagnostics.HasError() {
		t.Fatal("a failed response must be reported")
	}
	var got featureFlagModel
	if d := response.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.Name.ValueString() != "Renamed" {
		t.Fatal("state must be refreshed from the API after a failed response")
	}
}

func TestFeatureFlagJSONEquality(t *testing.T) {
	if !featureFlagJSONEqual(jsontypes.NewNormalizedValue("true"), jsontypes.NewNormalizedValue(" true ")) {
		t.Fatal("Boolean whitespace must not count as value mutation")
	}
	if featureFlagJSONEqual(jsontypes.NewNormalizedValue("9223372036854775807"), jsontypes.NewNormalizedValue("9223372036854775806")) {
		t.Fatal("distinct int64 values must not compare equal")
	}
}

func TestFeatureFlagFlattenKeepsEquivalentJSONText(t *testing.T) {
	ctx := context.Background()
	model := testFeatureFlagModel(t)
	model.ValueType = types.StringValue("JSON")
	model.JSONSchema = jsontypes.NewNormalizedValue(`{"type":"object","required":["version"]}`)
	model.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, map[string]featureFlagVariantModel{
		"control": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue(`{"version":1,"color":"red"}`)},
	})
	flag := testFeatureFlagAPIResponse()
	flag.Data.Attributes.ValueType = datadogV2.ValueType("JSON")
	// The API stores JSON as JSONB: keys reordered, spaces added.
	flag.Data.Attributes.SetJsonSchema(`{"required": ["version"], "type": "object"}`)
	flag.Data.Attributes.Variants[0].Value = `{"color": "red", "version": 1}`
	if d := flattenFeatureFlag(ctx, &model, flag.Data); d.HasError() {
		t.Fatal(d)
	}
	variants, _ := featureFlagVariants(ctx, &model)
	if model.JSONSchema.ValueString() != `{"type":"object","required":["version"]}` || variants["control"].Value.ValueString() != `{"version":1,"color":"red"}` {
		t.Fatalf("equivalent JSON must keep the known text: %s, %s", model.JSONSchema.ValueString(), variants["control"].Value.ValueString())
	}
	// A real change still comes from the API.
	flag.Data.Attributes.SetJsonSchema(`{"type": "object"}`)
	flag.Data.Attributes.Variants[0].Value = `{"version": 2}`
	if d := flattenFeatureFlag(ctx, &model, flag.Data); d.HasError() {
		t.Fatal(d)
	}
	variants, _ = featureFlagVariants(ctx, &model)
	if model.JSONSchema.ValueString() != `{"type": "object"}` || variants["control"].Value.ValueString() != `{"version": 2}` {
		t.Fatal("changed JSON must be taken from the API")
	}
}

func TestFeatureFlagBooleanPlanGuardAndIdentity(t *testing.T) {
	r := &featureFlagResource{}
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	prior.ValueType = types.StringValue("BOOLEAN")
	old := map[string]featureFlagVariantModel{
		"off": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("Off"), Value: jsontypes.NewNormalizedValue("false")},
		"on":  {ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("On"), Value: jsontypes.NewNormalizedValue("true")},
	}
	prior.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, old)
	plan := prior
	v := old["off"]
	delete(old, "off")
	old["disabled"] = v
	plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, old)
	state := testFeatureFlagState(t, r, prior)
	result := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan)}, &result)
	if !result.Diagnostics.HasError() {
		t.Fatal("in-place key changes must be rejected")
	}
	plan.Key = types.StringValue("replacement-flag")
	result = resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan)}, &result)
	if !result.Diagnostics.HasError() || !strings.Contains(result.Diagnostics[0].Summary(), "key cannot be changed") {
		t.Fatal(result.Diagnostics)
	}
}

func TestFeatureFlagPartialFailureAndFailedRecoveryRetainIdentity(t *testing.T) {
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		testFeatureFlagWrite(t, w, 503, map[string]interface{}{"errors": []string{"unavailable"}})
	})
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	plan := prior
	plan.Name = types.StringValue("not known applied")
	response := testFeatureFlagUpdate(t, r, prior, plan, plan)
	if len(response.Diagnostics) < 2 {
		t.Fatalf("expected mutation and recovery errors, got %v", response.Diagnostics)
	}
	var got featureFlagModel
	if d := response.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.ID.ValueString() != testFeatureFlagID || got.Name.ValueString() != prior.Name.ValueString() {
		t.Fatal("last known state must survive failed recovery")
	}
}

func TestFeatureFlagIdentityPlan(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	prior := testFeatureFlagModel(t)
	for _, tt := range []struct {
		name      string
		key, kind types.String
		want      string
	}{
		{"key", types.StringValue("different"), prior.ValueType, "key cannot be changed"},
		{"type", prior.Key, types.StringValue("JSON"), "value type cannot be changed"},
		{"known_key_unknown_type", types.StringValue("different"), types.StringUnknown(), "key cannot be changed"},
		{"known_type_unknown_key", types.StringUnknown(), types.StringValue("JSON"), "value type cannot be changed"},
		{"unchanged", prior.Key, prior.ValueType, ""},
		{"unknown", types.StringUnknown(), types.StringUnknown(), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan := prior
			plan.Key = tt.key
			plan.ValueType = tt.kind
			resp := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: testFeatureFlagState(t, r, prior), Plan: resp.Plan}, &resp)
			if tt.want == "" {
				if resp.Diagnostics.HasError() {
					t.Fatal(resp.Diagnostics)
				}
				return
			}
			if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Summary(), tt.want) || !strings.Contains(resp.Diagnostics[0].Detail(), "separate datadog_feature_flag resource") {
				t.Fatal(resp.Diagnostics)
			}
		})
	}
	// A fresh create and an explicit destroy have no identity-edit comparison.
	state := testFeatureFlagState(t, r, prior)
	plan := testFeatureFlagPlan(t, r, prior)
	null := tftypes.NewValue(plan.Raw.Type(), nil)
	for _, creating := range []bool{true, false} {
		req := resource.ModifyPlanRequest{State: state, Plan: plan}
		if creating {
			req.State.Raw = null
		} else {
			req.Plan.Raw = null
		}
		resp := resource.ModifyPlanResponse{Plan: req.Plan}
		r.ModifyPlan(ctx, req, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
	}
}

func TestFeatureFlagLeavesOwnershipToTheAPI(t *testing.T) {
	ctx := context.Background()
	plan := testFeatureFlagModel(t)
	body, d := featureFlagUpdateBody(ctx, &plan, &plan)
	if d.HasError() {
		t.Fatal(d)
	}
	if _, attrs := testFeatureFlagWire(t, body); attrs["terraform_managed"] != nil {
		t.Fatalf("update must not send ownership: %v", attrs)
	}
	create, d := featureFlagCreateBody(ctx, &plan)
	if d.HasError() {
		t.Fatal(d)
	}
	if _, attrs := testFeatureFlagWire(t, create); attrs["terraform_managed"] != nil {
		t.Fatalf("create must not send ownership: %v", attrs)
	}
}

func TestFeatureFlagOwnershipPlanIsReadOnly(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	prior := testFeatureFlagModel(t)
	prior.TerraformManaged = types.BoolValue(false)
	plan := testFeatureFlagPlan(t, r, prior)
	resp := resource.ModifyPlanResponse{Plan: plan}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: testFeatureFlagState(t, r, prior), Plan: plan}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var got featureFlagModel
	if d := resp.Plan.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if !got.TerraformManaged.ValueBool() {
		t.Fatal("apply must plan to claim ownership")
	}
}

func TestFeatureFlagDistributionChannelRequests(t *testing.T) {
	ctx := context.Background()
	for _, channel := range []types.String{types.StringValue("ALL"), types.StringValue("CLIENT"), types.StringValue("SERVER"), types.StringNull(), types.StringUnknown()} {
		t.Run(channel.String(), func(t *testing.T) {
			plan := testFeatureFlagModel(t)
			plan.DistributionChannel = channel
			create, d := featureFlagCreateBody(ctx, &plan)
			if d.HasError() {
				t.Fatal(d)
			}
			known := !channel.IsNull() && !channel.IsUnknown()
			if create.Data.Attributes.HasDistributionChannel() != known {
				t.Fatal("create must send only configured availability")
			}
			if known && string(create.Data.Attributes.GetDistributionChannel()) != channel.ValueString() {
				t.Fatal("incorrect create availability")
			}
			// The plan can hold the current value while the configuration omits it; only the configuration counts.
			plan.DistributionChannel = types.StringValue("SERVER")
			config := plan
			config.DistributionChannel = channel
			update, d := featureFlagUpdateBody(ctx, &plan, &config)
			if d.HasError() {
				t.Fatal(d)
			}
			if update.Data.Attributes.HasDistributionChannel() != known {
				t.Fatal("update must send only configured availability")
			}
			if known && string(update.Data.Attributes.GetDistributionChannel()) != channel.ValueString() {
				t.Fatal("incorrect update availability")
			}
		})
	}
}

func TestFeatureFlagRequireApprovalRequests(t *testing.T) {
	ctx := context.Background()
	for _, value := range []types.Bool{types.BoolValue(false), types.BoolValue(true), types.BoolNull(), types.BoolUnknown()} {
		t.Run(value.String(), func(t *testing.T) {
			plan := testFeatureFlagModel(t)
			plan.RequireApproval = value
			create, d := featureFlagCreateBody(ctx, &plan)
			if d.HasError() {
				t.Fatal(d)
			}
			known := !value.IsNull() && !value.IsUnknown()
			if create.Data.Attributes.HasRequireApproval() != known {
				t.Fatal("creation must omit unknown/unconfigured approval settings")
			}
			if known && create.Data.Attributes.GetRequireApproval() != value.ValueBool() {
				t.Fatal("incorrect create approval setting")
			}
			// An explicit false requires the approvals override permission, so it must never be sent
			// unless configured, even when the plan holds false from state.
			plan.RequireApproval = types.BoolValue(false)
			config := plan
			config.RequireApproval = value
			update, d := featureFlagUpdateBody(ctx, &plan, &config)
			if d.HasError() {
				t.Fatal(d)
			}
			_, attrs := testFeatureFlagWire(t, update)
			got, present := attrs["require_approval"]
			if present != known || (known && got != value.ValueBool()) {
				t.Fatalf("incorrect wire presence/value (false must not be omitted): %v", attrs)
			}
		})
	}
}

func TestFeatureFlagEmptyVariantNamesAndValues(t *testing.T) {
	ctx := context.Background()
	m := testFeatureFlagModel(t)
	variant := featureFlagVariantModel{ID: types.StringUnknown(), Name: types.StringValue("Blank"), Value: jsontypes.NewNormalizedValue(`""`)}
	setVariant := func() {
		var d diag.Diagnostics
		m.Variants, d = types.MapValueFrom(ctx, featureFlagVariantType, map[string]featureFlagVariantModel{"blank": variant})
		if d.HasError() {
			t.Fatal(d)
		}
	}
	setVariant()
	if d := validateFeatureFlag(ctx, &m); d.HasError() {
		t.Fatal(d)
	}
	create, d := featureFlagCreateBody(ctx, &m)
	if d.HasError() {
		t.Fatal(d)
	}
	update, d := featureFlagUpdateBody(ctx, &m, &m)
	if d.HasError() {
		t.Fatal(d)
	}
	for _, body := range []any{create, update} {
		_, attrs := testFeatureFlagWire(t, body)
		v := attrs["variants"].([]any)[0].(map[string]any)
		if v["value"] != "" {
			t.Fatalf("expected an explicit empty value in %T, got %v", body, v)
		}
	}

	variant.Name = types.StringValue("")
	setVariant()
	if d := validateFeatureFlag(ctx, &m); !d.HasError() {
		t.Fatal("expected a validation error for an empty variant name")
	}
}

func TestFeatureFlagApprovalUpdateFailurePreservesSetting(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusCreated} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			ctx := context.Background()
			flag := testFeatureFlagAPIResponse()
			flag.Data.Attributes.SetRequireApproval(true)
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				if q.Method == http.MethodPut {
					var body datadogV2.UpdateFeatureFlagRequest
					if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if !body.Data.Attributes.HasRequireApproval() || body.Data.Attributes.GetRequireApproval() {
						t.Error("expected explicit false")
					}
					testFeatureFlagWrite(t, w, status, map[string]interface{}{"errors": []string{"approval override required"}})
					return
				}
				testFeatureFlagWrite(t, w, http.StatusOK, flag)
			})
			prior := testFeatureFlagModel(t)
			prior.RequireApproval = types.BoolValue(true)
			plan := prior
			plan.RequireApproval = types.BoolValue(false)
			response := testFeatureFlagUpdate(t, r, prior, plan, plan)
			if !response.Diagnostics.HasError() {
				t.Fatal("rejected/suggested setting must not be treated as applied")
			}
			var got featureFlagModel
			if d := response.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if !got.RequireApproval.ValueBool() {
				t.Fatal("unapplied false was saved to state")
			}
		})
	}
}
