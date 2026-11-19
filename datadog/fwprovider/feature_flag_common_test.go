package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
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
func TestFeatureFlagRequestOwnershipAndClearing(t *testing.T) {
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	plan := prior
	prior.JSONSchema = jsontypes.NewNormalizedValue(`{"type":"object"}`)
	prior.Tags, _ = types.SetValueFrom(ctx, types.StringType, []string{"old"})
	plan.Name = types.StringValue("Renamed")
	body, changed, d := featureFlagUpdateBody(ctx, &prior, &plan)
	if d.HasError() || !changed {
		t.Fatal(d)
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]interface{}
	if err = json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	attrs := payload["data"].(map[string]interface{})["attributes"].(map[string]interface{})
	if len(attrs) != 3 || attrs["name"] != "Renamed" || attrs["json_schema"] != "" || len(attrs["tags"].([]interface{})) != 0 {
		t.Fatalf("unexpected metadata request: %s", encoded)
	}
	create, d := featureFlagCreateBody(ctx, &plan)
	if d.HasError() {
		t.Fatal(d)
	}
	if create.Data.Attributes.Variants[0].Value != "original" {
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
			t.Error("mutation missing TF attribution")
		}
		switch {
		case q.Method == "POST" && q.URL.Path == "/api/v2/feature-flags":
			writes++
			testFeatureFlagWrite(t, w, 201, flag)
		case q.Method == "GET":
			testFeatureFlagWrite(t, w, 200, flag)
		case q.Method == "PUT":
			writes++
			var body datadogV2.UpdateFeatureFlagRequest
			if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Data.Attributes.GetName() != "Renamed" || body.Data.Attributes.GetDescription() != "Updated description" || body.Data.Attributes.GetDistributionChannel() != datadogV2.FeatureFlagDistributionChannel("SERVER") || !body.Data.Attributes.GetRequireApproval() {
				t.Errorf("metadata changes were not sent together: %#v", body.Data.Attributes)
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
	updated := resource.UpdateResponse{State: created.State}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: created.State}, &updated)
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
	state := testFeatureFlagState(t, r, prior)
	plan := prior
	plan.Name = types.StringValue("not applied")
	response := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan)}, &response)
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
	plan := prior
	old, _ := featureFlagVariants(ctx, &prior)
	old["other"] = featureFlagVariantModel{ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("Other"), Value: jsontypes.NewNormalizedValue(`"other"`)}
	prior.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, old)
	desired := map[string]featureFlagVariantModel{}
	for k, v := range old {
		desired[k] = v
	}
	v := desired["control"]
	v.Name = types.StringValue("Other")
	desired["control"] = v
	v = desired["other"]
	v.Name = types.StringValue("Control")
	desired["other"] = v
	plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, desired)
	if _, d := planFeatureFlagVariants(ctx, &prior, &plan, testFeatureFlagAPIResponse().Data); !d.HasError() {
		t.Fatal("name swap cycle must fail before writes")
	}
	// An update that vacates a name must precede an addition using that name.
	desired = map[string]featureFlagVariantModel{}
	for k, v := range old {
		desired[k] = v
	}
	v = desired["control"]
	v.Name = types.StringValue("Renamed")
	desired["control"] = v
	desired["new"] = featureFlagVariantModel{ID: types.StringUnknown(), Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue(`"new"`)}
	plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, desired)
	ops, d := planFeatureFlagVariants(ctx, &prior, &plan, testFeatureFlagAPIResponse().Data)
	if d.HasError() || len(ops) != 2 || ops[0].kind != "update" || ops[1].kind != "create" {
		t.Fatalf("operations=%v diagnostics=%v", ops, d)
	}
	// Identity changes must fail before reconciling variants.
	prior.ValueType = types.StringValue("BOOLEAN")
	plan.ValueType = types.StringValue("STRING")
	if d := validateFeatureFlagTransition(&prior, &plan, old, desired); !d.HasError() {
		t.Fatal("type edit must fail")
	}
	prior.ValueType = types.StringValue("STRING")
	plan.JSONSchema = jsontypes.NewNormalizedValue(`{}`)
	if d := validateFeatureFlagTransition(&prior, &plan, old, desired); !d.HasError() {
		t.Fatal("simultaneous schema/variant change should fail")
	}
}
func TestFeatureFlagPartialVariantFailure(t *testing.T) {
	flag := testFeatureFlagAPIResponse()
	updates := 0
	flag.Data.Attributes.Variants = append(flag.Data.Attributes.Variants, datadogV2.Variant{Id: uuid.MustParse("550e8400-e29b-41d4-a716-446655440002"), Key: "other", Name: "Other", Value: "old"})
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == "PUT" {
			updates++
			if updates == 2 {
				testFeatureFlagWrite(t, w, 409, map[string]interface{}{"errors": []string{"conflict"}})
				return
			}
			flag.Data.Attributes.Variants[0].Value = "new"
			w.WriteHeader(204)
			return
		}
		if q.Method != "GET" {
			t.Errorf("unexpected method %s", q.Method)
		}
		testFeatureFlagWrite(t, w, 200, flag)
	})
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	if d := flattenFeatureFlag(ctx, &prior, flag.Data); d.HasError() {
		t.Fatal(d)
	}
	plan := prior
	vs, _ := featureFlagVariants(ctx, &plan)
	for k, v := range vs {
		v.Value = jsontypes.NewNormalizedValue(`"new"`)
		vs[k] = v
	}
	plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, vs)
	state := testFeatureFlagState(t, r, prior)
	response := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan)}, &response)
	if !response.Diagnostics.HasError() || updates != 2 {
		t.Fatalf("updates %d, %v", updates, response.Diagnostics)
	}
	var got featureFlagModel
	if d := response.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	observed, d := featureFlagVariants(ctx, &got)
	if d.HasError() {
		t.Fatal(d)
	}
	if observed["control"].Value.ValueString() != `"new"` || observed["other"].Value.ValueString() != `"old"` {
		t.Fatal("partial state not recovered")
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

func TestFeatureFlagReferencedVariantRemoval(t *testing.T) {
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	plan := prior
	flag := testFeatureFlagAPIResponse()
	env := datadogV2.FeatureFlagEnvironment{EnvironmentId: uuid.New(), Status: datadogV2.FeatureFlagStatus("ENABLED")}
	env.SetDefaultVariantId(testFeatureVariantID)
	flag.Data.Attributes.FeatureFlagEnvironments = []datadogV2.FeatureFlagEnvironment{env}
	desired := map[string]featureFlagVariantModel{"new": {ID: types.StringUnknown(), Name: types.StringValue("New"), Value: jsontypes.NewNormalizedValue(`"new"`)}}
	plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, desired)
	if ops, d := planFeatureFlagVariants(ctx, &prior, &plan, flag.Data); !d.HasError() || len(ops) != 0 {
		t.Fatal("referenced removal must fail before writes")
	}
}

func TestFeatureFlagPartialFailureAndFailedRecoveryRetainIdentity(t *testing.T) {
	flag := testFeatureFlagAPIResponse()
	reads := 0
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == "GET" {
			reads++
			if reads == 1 {
				testFeatureFlagWrite(t, w, 200, flag)
				return
			}
		}
		testFeatureFlagWrite(t, w, 503, map[string]interface{}{"errors": []string{"unavailable"}})
	})
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	plan := prior
	plan.Name = types.StringValue("not known applied")
	state := testFeatureFlagState(t, r, prior)
	response := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan)}, &response)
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

func TestFeatureFlagClaimsManagementOnApply(t *testing.T) {
	ctx := context.Background()
	prior := testFeatureFlagModel(t)
	prior.TerraformManaged = types.BoolValue(false)
	plan := prior
	plan.TerraformManaged = types.BoolValue(true)
	body, changed, d := featureFlagUpdateBody(ctx, &prior, &plan)
	if d.HasError() || !changed || !body.Data.Attributes.GetTerraformManaged() {
		t.Fatalf("expected ownership claim: %v", d)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	attrs := payload["data"].(map[string]interface{})["attributes"].(map[string]interface{})
	if len(attrs) != 1 || attrs["terraform_managed"] != true {
		t.Fatalf("claim modified unrelated metadata: %s", raw)
	}
	create, d := featureFlagCreateBody(ctx, &plan)
	if d.HasError() || !create.Data.Attributes.GetTerraformManaged() {
		t.Fatalf("creation must claim ownership: %v", d)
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
			prior := testFeatureFlagModel(t)
			prior.DistributionChannel = types.StringValue("SERVER")
			plan := prior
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
			update, changed, d := featureFlagUpdateBody(ctx, &prior, &plan)
			if d.HasError() {
				t.Fatal(d)
			}
			wantChange := known && channel.ValueString() != "SERVER"
			if changed != wantChange || update.Data.Attributes.HasDistributionChannel() != wantChange {
				t.Fatal("omitted or unchanged availability must be preserved")
			}
			if wantChange && string(update.Data.Attributes.GetDistributionChannel()) != channel.ValueString() {
				t.Fatal("incorrect update availability")
			}
		})
	}
}

func TestFeatureFlagRequireApprovalRequests(t *testing.T) {
	ctx := context.Background()
	for _, previous := range []bool{false, true} {
		for _, value := range []types.Bool{types.BoolValue(false), types.BoolValue(true), types.BoolNull(), types.BoolUnknown()} {
			t.Run(fmt.Sprintf("prior=%t/plan=%s", previous, value.String()), func(t *testing.T) {
				prior := testFeatureFlagModel(t)
				prior.RequireApproval = types.BoolValue(previous)
				plan := prior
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
				update, changed, d := featureFlagUpdateBody(ctx, &prior, &plan)
				if d.HasError() {
					t.Fatal(d)
				}
				want := known && previous != value.ValueBool()
				if changed != want || update.Data.Attributes.HasRequireApproval() != want {
					t.Fatal("omitted, unknown and unchanged approval settings must be preserved")
				}
				raw, err := json.Marshal(update)
				if err != nil {
					t.Fatal(err)
				}
				var wire struct {
					Data struct {
						Attributes map[string]interface{} `json:"attributes"`
					} `json:"data"`
				}
				if err := json.Unmarshal(raw, &wire); err != nil {
					t.Fatal(err)
				}
				got, present := wire.Data.Attributes["require_approval"]
				if present != want || (want && got != value.ValueBool()) {
					t.Fatalf("incorrect wire presence/value (false must not be omitted): %s", raw)
				}
			})
		}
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
			state := testFeatureFlagState(t, r, prior)
			plan := prior
			plan.RequireApproval = types.BoolValue(false)
			response := resource.UpdateResponse{State: state}
			r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan)}, &response)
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
