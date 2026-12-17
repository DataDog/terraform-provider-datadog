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

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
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
	return tfsdk.State(testFeatureFlagPlan(t, r, m))
}
func testFeatureFlagConfig(t *testing.T, r *featureFlagResource, m featureFlagModel) tfsdk.Config {
	return tfsdk.Config(testFeatureFlagPlan(t, r, m))
}

// testFeatureFlagUpdate runs Update the way the framework does: the response state starts as the plan.
func testFeatureFlagUpdate(t *testing.T, r *featureFlagResource, prior, plan, config featureFlagModel) resource.UpdateResponse {
	t.Helper()
	p := testFeatureFlagPlan(t, r, plan)
	response := resource.UpdateResponse{State: tfsdk.State(p)}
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
	plan.DefaultVariantKey = types.StringValue("control")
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
	if create.Data.Attributes.GetDefaultVariantKey() != "control" {
		t.Fatal("create must send default_variant_key")
	}
}
func TestFeatureFlagCreateErrorDiagnostic(t *testing.T) {
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		testFeatureFlagWrite(t, w, http.StatusConflict, map[string]any{"errors": []string{"flag key already exists"}})
	})
	var resp resource.CreateResponse
	r.Create(context.Background(), resource.CreateRequest{Plan: testFeatureFlagPlan(t, r, testFeatureFlagModel(t))}, &resp)
	if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != "Error creating feature flag" ||
		!strings.Contains(resp.Diagnostics[0].Detail(), "flag key already exists") {
		t.Fatalf("expected create summary and API detail, got %v", resp.Diagnostics)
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
	response := resource.CreateResponse{State: tfsdk.State(plan)}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &response)
	if response.Diagnostics.HasError() || len(response.Diagnostics.Warnings()) != 1 {
		t.Fatal("a failed confirmation read must warn, not fail the create:", response.Diagnostics)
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
	created := resource.CreateResponse{State: tfsdk.State(plan)}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	if created.Diagnostics.HasError() {
		t.Fatal(created.Diagnostics)
	}
	model.Name = types.StringValue("Renamed")
	model.Description = types.StringValue("Updated description")
	model.DistributionChannel = types.StringValue("SERVER")
	model.RequireApproval = types.BoolValue(true)
	plan = testFeatureFlagPlan(t, r, model)
	updated := resource.UpdateResponse{State: tfsdk.State(plan)}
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
				r.archiveConflictTimeout = 50 * time.Millisecond
				r.archiveConflictInterval = 10 * time.Millisecond
				response := resource.DeleteResponse{}
				r.Delete(context.Background(), resource.DeleteRequest{State: testFeatureFlagState(t, r, testFeatureFlagModel(t))}, &response)
				wantError := status == 201 || !archived
				if response.Diagnostics.HasError() != wantError {
					t.Fatalf("diagnostics: %v", response.Diagnostics)
				}
				if wantError && response.Diagnostics[0].Summary() != "Error archiving feature flag" {
					t.Fatalf("missing archive summary: %v", response.Diagnostics)
				}
			})
		}
	}
}

// Archive returns 409 while another change to the flag finishes, then succeeds.
func TestFeatureFlagArchiveRetriesTransientConflict(t *testing.T) {
	flag := testFeatureFlagAPIResponse()
	posts := 0
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == http.MethodPost {
			posts++
			if posts < 3 {
				testFeatureFlagWrite(t, w, http.StatusConflict, map[string]any{"errors": []string{"another mutation is in progress"}})
				return
			}
			flag.Data.Attributes.SetArchivedAt(time.Now().UTC())
		}
		testFeatureFlagWrite(t, w, http.StatusOK, flag)
	})
	r.archiveConflictTimeout = 10 * time.Second
	r.archiveConflictInterval = 10 * time.Millisecond
	var resp resource.DeleteResponse
	r.Delete(context.Background(), resource.DeleteRequest{State: testFeatureFlagState(t, r, testFeatureFlagModel(t))}, &resp)
	if resp.Diagnostics.HasError() || posts != 3 {
		t.Fatalf("posts=%d diags=%v", posts, resp.Diagnostics)
	}
}

func TestFeatureFlagArchiveRetryStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	flag := testFeatureFlagAPIResponse()
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Method == http.MethodPost {
			cancel()
			testFeatureFlagWrite(t, w, http.StatusConflict, map[string]any{"errors": []string{"pending"}})
			return
		}
		testFeatureFlagWrite(t, w, http.StatusOK, flag)
	})
	r.archiveConflictTimeout = 10 * time.Second
	r.archiveConflictInterval = 5 * time.Second
	var resp resource.DeleteResponse
	r.Delete(ctx, resource.DeleteRequest{State: testFeatureFlagState(t, r, testFeatureFlagModel(t))}, &resp)
	if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != "Error archiving feature flag" {
		t.Fatalf("expected archive error on cancel, got %v", resp.Diagnostics)
	}
}

func TestFeatureFlagDeleteGoneAndUnconfirmed(t *testing.T) {
	for _, tt := range []struct {
		name         string
		get, archive int
		want         string
	}{
		{"gone_before", http.StatusNotFound, 0, ""},
		{"gone_during", http.StatusOK, http.StatusNotFound, ""},
		{"200_not_applied", http.StatusOK, http.StatusOK, "Archive was not confirmed"},
		{"read_forbidden", http.StatusForbidden, 0, "Error reading feature flag before archive"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			posts := 0
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				status := tt.get
				if q.Method == http.MethodPost {
					posts++
					status = tt.archive
				}
				if status != http.StatusOK {
					testFeatureFlagWrite(t, w, status, map[string]any{"errors": []string{"x"}})
					return
				}
				testFeatureFlagWrite(t, w, http.StatusOK, testFeatureFlagAPIResponse()) // never archived
			})
			var resp resource.DeleteResponse
			r.Delete(context.Background(), resource.DeleteRequest{State: testFeatureFlagState(t, r, testFeatureFlagModel(t))}, &resp)
			if tt.want == "" && resp.Diagnostics.HasError() || tt.want != "" && (!resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != tt.want) {
				t.Fatal(resp.Diagnostics)
			}
			if tt.get != http.StatusOK && posts != 0 {
				t.Fatal("archived a missing/unreadable flag")
			}
		})
	}
}

func TestFeatureFlagImportRejects(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name, id string
		status   int
		want     string
	}{
		{"archived", testFeatureFlagID, http.StatusOK, "Cannot import archived flag"},
		{"missing", testFeatureFlagID, http.StatusNotFound, "Error importing feature flag"},
		{"not_uuid", "poc-flag", 0, "Invalid feature flag ID"},
		{"nil_uuid", uuid.Nil.String(), 0, "Invalid feature flag ID"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				if tt.status == 0 {
					t.Error("no API call expected")
				}
				if tt.status != http.StatusOK {
					testFeatureFlagWrite(t, w, tt.status, map[string]any{"errors": []string{"x"}})
					return
				}
				f := testFeatureFlagAPIResponse()
				f.Data.Attributes.SetArchivedAt(time.Now().UTC())
				testFeatureFlagWrite(t, w, http.StatusOK, f)
			})
			var s resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &s)
			resp := resource.ImportStateResponse{State: tfsdk.State{Schema: s.Schema, Raw: tftypes.NewValue(s.Schema.Type().TerraformType(ctx), nil)}}
			r.ImportState(ctx, resource.ImportStateRequest{ID: tt.id}, &resp)
			if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != tt.want || !resp.State.Raw.IsNull() {
				t.Fatal(resp.Diagnostics)
			}
		})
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
func TestFeatureFlagVariantTransitionsDeferredToAPI(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	prior := testFeatureFlagModel(t)
	old, _ := featureFlagVariants(ctx, &prior)
	old["other"] = featureFlagVariantModel{ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("Other"), Value: jsontypes.NewNormalizedValue(`"other"`)}
	old["legacy"] = featureFlagVariantModel{ID: types.StringValue("550e8400-e29b-41d4-a716-446655440003"), Name: types.StringValue("Legacy"), Value: jsontypes.NewNormalizedValue(`"legacy"`)}
	prior.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, old)
	variant := func(name, value string) featureFlagVariantModel {
		return featureFlagVariantModel{ID: types.StringUnknown(), Name: types.StringValue(name), Value: jsontypes.NewNormalizedValue(value)}
	}
	for name, desired := range map[string]map[string]featureFlagVariantModel{
		"reuse freed names": {"control": variant("Legacy", `"original"`), "other": variant("Other", `"changed"`), "new": variant("Control", `"new"`)},
		"swap":              {"control": variant("Other", `"original"`), "other": variant("Control", `"other"`), "legacy": variant("Legacy", `"legacy"`)},
		"chain":             {"control": variant("Other", `"original"`), "other": variant("Renamed", `"other"`), "legacy": variant("Legacy", `"legacy"`)},
	} {
		t.Run(name, func(t *testing.T) {
			plan := prior
			plan.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, desired)
			resp := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: testFeatureFlagState(t, r, prior), Plan: resp.Plan, Config: testFeatureFlagConfig(t, r, plan)}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("API owns variant name transitions; ModifyPlan should not block %s: %v", name, resp.Diagnostics)
			}
		})
	}
	plan := prior
	plan.ValueType = types.StringValue("JSON")
	if d := validateFeatureFlagIdentity(&prior, &plan); !d.HasError() {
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
			if response.Diagnostics[0].Summary() != "Error updating feature flag" || !strings.Contains(response.Diagnostics[0].Detail(), "rejected") {
				t.Fatalf("expected update summary and API detail, got %v", response.Diagnostics)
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

func TestFeatureFlagIntegerNegativeZero(t *testing.T) {
	ctx := context.Background()
	flag := testFeatureFlagAPIResponse()
	flag.Data.Attributes.ValueType = "INTEGER"
	flag.Data.Attributes.Variants[0].Value = "0"
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		switch q.Method {
		case http.MethodPost:
			testFeatureFlagWrite(t, w, http.StatusCreated, flag)
		case http.MethodGet, http.MethodPut:
			testFeatureFlagWrite(t, w, http.StatusOK, flag)
		default:
			t.Errorf("unexpected %s %s", q.Method, q.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	model := testFeatureFlagWithVariants(t, "INTEGER", map[string]featureFlagVariantModel{
		"control": {ID: types.StringUnknown(), Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue("-0")},
	})
	model.ID = types.StringUnknown()
	check := func(state tfsdk.State, diags diag.Diagnostics) {
		t.Helper()
		var value jsontypes.Normalized
		diags.Append(state.GetAttribute(ctx, path.Root("variants").AtMapKey("control").AtName("value"), &value)...)
		if diags.HasError() || value.ValueString() != "-0" {
			t.Fatalf("expected planned text -0 in state, got %s: %v", value, diags)
		}
	}
	plan := testFeatureFlagPlan(t, r, model)
	created := resource.CreateResponse{State: tfsdk.State(plan)}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	check(created.State, created.Diagnostics)

	refreshed := resource.ReadResponse{State: created.State}
	r.Read(ctx, resource.ReadRequest{State: created.State}, &refreshed)
	check(refreshed.State, refreshed.Diagnostics)

	// An existing flag can have "0" in state from a previous apply or import.
	prior := testFeatureFlagModel(t)
	if d := flattenFeatureFlag(ctx, &prior, flag.Data); d.HasError() {
		t.Fatal(d)
	}
	model.ID = prior.ID
	updated := testFeatureFlagUpdate(t, r, prior, model, model)
	check(updated.State, updated.Diagnostics)
}

func TestFeatureFlagFlattenIntegerValues(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct{ known, observed, want string }{
		{"0", "-0", "0"},
		{" -0 ", "0", " -0 "},
		{"-0", "1", "1"},
		{"9223372036854775807", "9223372036854775806", "9223372036854775806"},
	} {
		model := testFeatureFlagWithVariants(t, "INTEGER", map[string]featureFlagVariantModel{
			"control": {Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue(tt.known)},
		})
		flag := testFeatureFlagAPIResponse()
		flag.Data.Attributes.ValueType = "INTEGER"
		flag.Data.Attributes.Variants[0].Value = tt.observed
		if d := flattenFeatureFlag(ctx, &model, flag.Data); d.HasError() {
			t.Fatal(d)
		}
		variants, d := featureFlagVariants(ctx, &model)
		if got := variants["control"].Value.ValueString(); d.HasError() || got != tt.want {
			t.Errorf("known %q, observed %q: got %q, want %q: %v", tt.known, tt.observed, got, tt.want, d)
		}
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

func TestFeatureFlagFlattenJSONSchemaNumbers(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name     string
		known    string
		observed string
		want     string
	}{
		{"exponent_to_integer", `{"maximum": 1e3}`, `{"maximum": 1000}`, `{"maximum": 1e3}`},
		{"multiple_normalizations", `{"minimum": -0, "maximum": 1.5e2, "multipleOf": 1e-3}`, `{"maximum": 150, "minimum": 0, "multipleOf": 0.001}`, `{"minimum": -0, "maximum": 1.5e2, "multipleOf": 1e-3}`},
		{"plus_exp_and_array", `{"maximum": 1e+03, "enum": [1000.00, -1e2]}`, `{"enum": [1000, -100], "maximum": 1000}`, `{"maximum": 1e+03, "enum": [1000.00, -1e2]}`},
		{"huge_exponent_exact", `{"maximum": 1e100000000}`, `{"maximum": 10e99999999}`, `{"maximum": 1e100000000}`},
		{"distinct_large_integers", `{"maximum": 9223372036854775807}`, `{"maximum": 9223372036854775806}`, `{"maximum": 9223372036854775806}`},
		{"string_versus_number", `{"const": "1000"}`, `{"const": 1000}`, `{"const": 1000}`},
		{"changed_number", `{"maximum": 1e3}`, `{"maximum": 2000}`, `{"maximum": 2000}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model := testFeatureFlagWithVariants(t, "JSON", map[string]featureFlagVariantModel{
				"control": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("Control"), Value: jsontypes.NewNormalizedValue(`{"ok":true}`)},
			})
			model.JSONSchema = jsontypes.NewNormalizedValue(tt.known)
			flag := testFeatureFlagAPIResponse()
			flag.Data.Attributes.ValueType = datadogV2.ValueType("JSON")
			flag.Data.Attributes.SetJsonSchema(tt.observed)
			flag.Data.Attributes.Variants[0].Value = `{"ok":true}`
			if d := flattenFeatureFlag(ctx, &model, flag.Data); d.HasError() {
				t.Fatal(d)
			}
			if got := model.JSONSchema.ValueString(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFeatureFlagBooleanTransitionDeferredToAPIAndIdentity(t *testing.T) {
	r := &featureFlagResource{}
	ctx := context.Background()
	prior := testFeatureFlagWithVariants(t, "BOOLEAN", map[string]featureFlagVariantModel{
		"off": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("Off"), Value: jsontypes.NewNormalizedValue("false")},
		"on":  {ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("On"), Value: jsontypes.NewNormalizedValue("true")},
	})
	state := testFeatureFlagState(t, r, prior)

	// In-place Boolean key and value edits are left to the API rather than rejected by ModifyPlan.
	for name, variants := range map[string]map[string]featureFlagVariantModel{
		"rename_key": {
			"disabled": {ID: types.StringUnknown(), Name: types.StringValue("Off"), Value: jsontypes.NewNormalizedValue("false")},
			"on":       {ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("On"), Value: jsontypes.NewNormalizedValue("true")},
		},
		"flip_values": {
			"off": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("Off"), Value: jsontypes.NewNormalizedValue("true")},
			"on":  {ID: types.StringValue("550e8400-e29b-41d4-a716-446655440002"), Name: types.StringValue("On"), Value: jsontypes.NewNormalizedValue("false")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			plan := testFeatureFlagWithVariants(t, "BOOLEAN", variants)
			result := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: result.Plan, Config: testFeatureFlagConfig(t, r, plan)}, &result)
			if result.Diagnostics.HasError() {
				t.Fatalf("API owns Boolean in-place transitions; ModifyPlan should not block %s: %v", name, result.Diagnostics)
			}
		})
	}

	plan := prior
	plan.Key = types.StringValue("replacement-flag")
	result := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: result.Plan, Config: testFeatureFlagConfig(t, r, plan)}, &result)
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
		req := resource.ModifyPlanRequest{State: state, Plan: plan, Config: testFeatureFlagConfig(t, r, prior)}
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

func TestFeatureFlagUpdatePlanComputedValues(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	server := providerserver.NewProtocol6(New())()
	dynamic := func(t *testing.T, m featureFlagModel) *tfprotov6.DynamicValue {
		t.Helper()
		raw := testFeatureFlagPlan(t, r, m).Raw
		v, err := tfprotov6.NewDynamicValue(raw.Type(), raw)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	prior := testFeatureFlagModel(t)
	variants, d := featureFlagVariants(ctx, &prior)
	if d.HasError() {
		t.Fatal(d)
	}
	variants["added"] = featureFlagVariantModel{Name: types.StringValue("Added"), Value: jsontypes.NewNormalizedValue(`"new"`)}
	// Terraform's proposed state carries existing computed values. Config omits them.
	proposed := testFeatureFlagWithVariants(t, "STRING", variants)
	proposed.Name = types.StringValue("Renamed")
	control := variants["control"]
	control.ID = types.StringNull()
	variants["control"] = control
	config := testFeatureFlagWithVariants(t, "STRING", variants)
	config.Name = proposed.Name
	config.ID, config.Archived, config.TerraformManaged = types.StringNull(), types.BoolNull(), types.BoolNull()

	for _, tt := range []struct {
		name     string
		channel  types.String
		approval types.Bool
	}{
		{"omitted", types.StringNull(), types.BoolNull()},
		{"configured", types.StringValue("SERVER"), types.BoolValue(true)},
		{"unknown", types.StringUnknown(), types.BoolUnknown()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config, proposed := config, proposed
			config.DistributionChannel, config.RequireApproval = tt.channel, tt.approval
			if !tt.channel.IsNull() {
				proposed.DistributionChannel = tt.channel
			}
			if !tt.approval.IsNull() {
				proposed.RequireApproval = tt.approval
			}

			resp, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
				TypeName:         "datadog_feature_flag",
				PriorState:       dynamic(t, prior),
				Config:           dynamic(t, config),
				ProposedNewState: dynamic(t, proposed),
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range resp.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					t.Fatalf("%s: %s", d.Summary, d.Detail)
				}
			}
			plan := testFeatureFlagPlan(t, r, proposed)
			plan.Raw, err = resp.PlannedState.Unmarshal(plan.Raw.Type())
			if err != nil {
				t.Fatal(err)
			}
			var got featureFlagModel
			if d := plan.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if len(resp.RequiresReplace) != 0 || !got.Archived.Equal(prior.Archived) || !got.DistributionChannel.Equal(proposed.DistributionChannel) || !got.RequireApproval.Equal(proposed.RequireApproval) {
				t.Errorf("unexpected update plan: %+v, replacements: %v", got, resp.RequiresReplace)
			}
			planned, d := featureFlagVariants(ctx, &got)
			if d.HasError() || planned["control"].ID.ValueString() != testFeatureVariantID || !planned["added"].ID.IsUnknown() {
				t.Errorf("expected only the new variant ID to be unknown: %v, %v", planned, d)
			}
		})
	}
}

func TestFeatureFlagUpdateDetectsStaleOmittedSettings(t *testing.T) {
	flag := testFeatureFlagAPIResponse()
	flag.Data.Attributes.Name = "Renamed"
	flag.Data.Attributes.SetDistributionChannel("SERVER")
	flag.Data.Attributes.SetRequireApproval(true)
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		var body datadogV2.UpdateFeatureFlagRequest
		if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Data.Attributes.HasDistributionChannel() || body.Data.Attributes.HasRequireApproval() {
			t.Error("a saved plan must not write unconfigured settings")
		}
		testFeatureFlagWrite(t, w, http.StatusOK, flag)
	})
	prior := testFeatureFlagModel(t)
	plan := prior
	plan.Name = types.StringValue("Renamed")
	config := plan
	config.DistributionChannel = types.StringNull()
	config.RequireApproval = types.BoolNull()
	resp := testFeatureFlagUpdate(t, r, prior, plan, config)
	if resp.Diagnostics.ErrorsCount() != 2 {
		t.Fatalf("expected both stale settings to be reported: %v", resp.Diagnostics)
	}
	var got featureFlagModel
	if d := resp.State.Get(context.Background(), &got); d.HasError() {
		t.Fatal(d)
	}
	if !got.Name.Equal(plan.Name) || got.DistributionChannel.ValueString() != "SERVER" || !got.RequireApproval.ValueBool() {
		t.Fatalf("expected state to reflect the successful update and external changes: %+v", got)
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

// An unchanged require_approval value is omitted on update; a change is sent.
func TestFeatureFlagRequireApprovalSentOnlyWhenChanged(t *testing.T) {
	for _, tt := range []struct {
		name        string
		prior, next bool
		wantSent    bool
	}{
		{"unchanged_false", false, false, false},
		{"unchanged_true", true, true, false},
		{"disable", true, false, true},
		{"enable", false, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var sent interface{}
			var present bool
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				var body map[string]map[string]map[string]interface{}
				if q.Method == http.MethodPut {
					_ = json.NewDecoder(q.Body).Decode(&body)
					sent, present = body["data"]["attributes"]["require_approval"]
				}
				flag := testFeatureFlagAPIResponse()
				flag.Data.Attributes.Description = "metadata only"
				flag.Data.Attributes.SetRequireApproval(tt.next)
				testFeatureFlagWrite(t, w, http.StatusOK, flag)
			})
			prior := testFeatureFlagModel(t)
			prior.RequireApproval = types.BoolValue(tt.prior)
			plan := prior
			plan.Description = types.StringValue("metadata only")
			plan.RequireApproval = types.BoolValue(tt.next)
			resp := testFeatureFlagUpdate(t, r, prior, plan, plan)
			if resp.Diagnostics.HasError() || present != tt.wantSent || (present && sent != tt.next) {
				t.Fatalf("present=%v sent=%v diags=%v", present, sent, resp.Diagnostics)
			}
		})
	}

	// If an unchanged configured require_approval drifted externally after planning, report the stale
	// plan and save the observed value instead of producing an inconsistent apply result.
	t.Run("unchanged_drifted_externally", func(t *testing.T) {
		r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
			var body datadogV2.UpdateFeatureFlagRequest
			if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Data.Attributes.HasRequireApproval() {
				t.Error("unchanged require_approval must be omitted")
			}
			flag := testFeatureFlagAPIResponse()
			flag.Data.Attributes.Description = "metadata only"
			flag.Data.Attributes.SetRequireApproval(true)
			testFeatureFlagWrite(t, w, http.StatusOK, flag)
		})
		prior := testFeatureFlagModel(t)
		prior.RequireApproval = types.BoolValue(false)
		plan := prior
		plan.Description = types.StringValue("metadata only")
		resp := testFeatureFlagUpdate(t, r, prior, plan, plan)
		if resp.Diagnostics.ErrorsCount() != 1 || !strings.Contains(resp.Diagnostics[0].Detail(), "matched the last known value") {
			t.Fatalf("expected stale require_approval diagnostic, got %v", resp.Diagnostics)
		}
		var got featureFlagModel
		if d := resp.State.Get(context.Background(), &got); d.HasError() {
			t.Fatal(d)
		}
		if !got.RequireApproval.ValueBool() || got.Description.ValueString() != "metadata only" {
			t.Fatalf("expected state to record updated description and observed require_approval: %+v", got)
		}
	})
}

func testFeatureFlagDefaultVariantKeyAttribute(t *testing.T) rschema.StringAttribute {
	t.Helper()
	var s resource.SchemaResponse
	(&featureFlagResource{}).Schema(context.Background(), resource.SchemaRequest{}, &s)
	attr, ok := s.Schema.Attributes["default_variant_key"].(rschema.StringAttribute)
	if !ok {
		t.Fatalf("default_variant_key must be a string attribute: %T", s.Schema.Attributes["default_variant_key"])
	}
	return attr
}

func TestFeatureFlagDefaultVariantKeyValidation(t *testing.T) {
	ctx := context.Background()
	base := testFeatureFlagModel(t)
	boolean := testFeatureFlagModel(t)
	boolean.ValueType = types.StringValue("BOOLEAN")
	boolean.Variants, _ = types.MapValueFrom(ctx, featureFlagVariantType, map[string]featureFlagVariantModel{
		"false": {ID: types.StringNull(), Name: types.StringValue("False"), Value: jsontypes.NewNormalizedValue("false")},
		"true":  {ID: types.StringNull(), Name: types.StringValue("True"), Value: jsontypes.NewNormalizedValue("true")},
	})
	unknownVariants := base
	unknownVariants.Variants = types.MapUnknown(featureFlagVariantType)
	for _, tt := range []struct {
		name    string
		model   featureFlagModel
		key     types.String
		wantErr bool
	}{
		{"matches", base, types.StringValue("control"), false},
		{"no_match", base, types.StringValue("treatment"), true},
		{"unset", base, types.StringNull(), false},
		{"unknown_key", base, types.StringUnknown(), false},
		{"unknown_variants", unknownVariants, types.StringValue("treatment"), false},
		{"empty_left_to_schema_validator", base, types.StringValue(""), false},
		{"boolean_false_variant", boolean, types.StringValue("false"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := tt.model
			m.DefaultVariantKey = tt.key
			d := validateFeatureFlagDefaultVariantKeyMatch(&m)
			if d.HasError() != tt.wantErr {
				t.Fatal(d)
			}
			if tt.wantErr {
				withPath, ok := d[0].(diag.DiagnosticWithPath)
				if !ok || !withPath.Path().Equal(path.Root("default_variant_key")) {
					t.Fatalf("error must point at default_variant_key: %v", d)
				}
			}
		})
	}

	stale := base
	stale.DefaultVariantKey = types.StringValue("treatment")
	r := &featureFlagResource{}
	var validated resource.ValidateConfigResponse
	r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: testFeatureFlagConfig(t, r, stale)}, &validated)
	if !validated.Diagnostics.HasError() || !strings.Contains(validated.Diagnostics[0].Detail(), `"treatment"`) {
		t.Fatalf("config must be checked: %v", validated.Diagnostics)
	}
	if _, d := featureFlagCreateBody(ctx, &stale); !d.HasError() {
		t.Fatal("create must reject a key that matches no variant")
	}
	// After creation the key only records what creation used; the update path must not check it,
	// or deleting the variant that was the initial default would be blocked.
	if d := validateFeatureFlag(ctx, &stale); d.HasError() {
		t.Fatal(d)
	}
	if _, d := featureFlagUpdateBody(ctx, &stale, &stale); d.HasError() {
		t.Fatal(d)
	}
	// A value unknown at plan time can resolve to "" at apply time, when schema validators don't run.
	empty := base
	empty.DefaultVariantKey = types.StringValue("")
	if body, d := featureFlagCreateBody(ctx, &empty); !d.HasError() || body.Data.Attributes.HasDefaultVariantKey() {
		t.Fatalf("create must reject an empty key and not send it: %v", d)
	}

	// Schema validators don't run through ValidateConfig, so run them directly.
	attr := testFeatureFlagDefaultVariantKeyAttribute(t)
	for _, tt := range []struct {
		value string
		valid bool
	}{{"", false}, {"k", true}, {strings.Repeat("k", 200), true}, {strings.Repeat("k", 201), false}} {
		var resp validator.StringResponse
		for _, v := range attr.Validators {
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root("default_variant_key"), ConfigValue: types.StringValue(tt.value)}, &resp)
		}
		if resp.Diagnostics.HasError() == tt.valid {
			t.Errorf("length %d: valid=%v, got %v", len(tt.value), tt.valid, resp.Diagnostics)
		}
	}
}

func TestFeatureFlagCreateSendsDefaultVariantKey(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name string
		key  types.String
		want types.String
	}{
		{"set", types.StringValue("control"), types.StringValue("control")},
		{"unset", types.StringNull(), types.StringNull()},
		// ModifyPlan normally plans null; Create must still handle a plan that carries unknown.
		{"unset_unknown_plan", types.StringUnknown(), types.StringNull()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var sent map[string]interface{}
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				switch q.Method {
				case "POST":
					var body struct {
						Data struct {
							Attributes map[string]interface{} `json:"attributes"`
						} `json:"data"`
					}
					if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					sent = body.Data.Attributes
					testFeatureFlagWrite(t, w, 201, testFeatureFlagAPIResponse())
				case "GET":
					testFeatureFlagWrite(t, w, 200, testFeatureFlagAPIResponse())
				default:
					t.Errorf("unexpected %s %s", q.Method, q.URL.Path)
					w.WriteHeader(400)
				}
			})
			model := testFeatureFlagModel(t)
			model.ID = types.StringUnknown()
			model.DefaultVariantKey = tt.key
			plan := testFeatureFlagPlan(t, r, model)
			created := resource.CreateResponse{State: tfsdk.State(plan)}
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
			if created.Diagnostics.HasError() {
				t.Fatal(created.Diagnostics)
			}
			got, present := sent["default_variant_key"]
			if tt.want.IsNull() == present || (present && got != tt.want.ValueString()) {
				t.Fatalf("create body default_variant_key = %v (present %v), want %v", got, present, tt.want)
			}
			var state featureFlagModel
			if d := created.State.Get(ctx, &state); d.HasError() {
				t.Fatal(d)
			}
			if !state.DefaultVariantKey.Equal(tt.want) {
				t.Fatalf("state default_variant_key = %v, want %v", state.DefaultVariantKey, tt.want)
			}
		})
	}
}

func TestFeatureFlagDefaultVariantKeySchema(t *testing.T) {
	ctx := context.Background()
	attr := testFeatureFlagDefaultVariantKeyAttribute(t)
	if !attr.Optional || !attr.Computed || attr.Required {
		t.Fatalf("default_variant_key must be Optional and Computed: %#v", attr)
	}
	r := &featureFlagResource{}
	existing := func(key types.String) tfsdk.State {
		prior := testFeatureFlagModel(t)
		prior.DefaultVariantKey = key
		return testFeatureFlagState(t, r, prior)
	}
	creating := existing(types.StringNull())
	creating.Raw = tftypes.NewValue(creating.Raw.Type(), nil)
	for _, tt := range []struct {
		name         string
		state        tfsdk.State
		stateValue   types.String
		config, plan types.String
		want         types.String
	}{
		// When other attributes change, the framework marks a Computed attribute that config omits
		// as unknown; the plan modifiers must put the state value back.
		{"line_removed_keeps_creation_value", existing(types.StringValue("control")), types.StringValue("control"), types.StringNull(), types.StringUnknown(), types.StringValue("control")},
		{"never_set_stays_null", existing(types.StringNull()), types.StringNull(), types.StringNull(), types.StringUnknown(), types.StringNull()},
		{"create_left_to_modify_plan_and_create", creating, types.StringNull(), types.StringNull(), types.StringUnknown(), types.StringUnknown()},
		{"unknown_config_stays_unknown", existing(types.StringValue("control")), types.StringValue("control"), types.StringUnknown(), types.StringUnknown(), types.StringUnknown()},
		// A configured change stays visible; the plan-time edit check decides whether it's allowed.
		{"configured_change_is_kept", existing(types.StringValue("control")), types.StringValue("control"), types.StringValue("treatment"), types.StringValue("treatment"), types.StringValue("treatment")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.StringRequest{Path: path.Root("default_variant_key"), State: tt.state, StateValue: tt.stateValue, ConfigValue: tt.config, PlanValue: tt.plan}
			for _, m := range attr.PlanModifiers {
				resp := planmodifier.StringResponse{PlanValue: req.PlanValue}
				m.PlanModifyString(ctx, req, &resp)
				// Replacement would archive the flag, so no modifier may ever request it.
				if resp.RequiresReplace || resp.Diagnostics.HasError() {
					t.Fatalf("modifier %T: requires replace %v, diagnostics %v", m, resp.RequiresReplace, resp.Diagnostics)
				}
				req.PlanValue = resp.PlanValue
			}
			if !req.PlanValue.Equal(tt.want) {
				t.Fatalf("planned %v, want %v", req.PlanValue, tt.want)
			}
		})
	}
}

func TestFeatureFlagModifyPlanCreateDefaultVariantKey(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	for _, tt := range []struct {
		name         string
		config, want types.String
	}{
		{"unset_plans_null", types.StringNull(), types.StringNull()},
		{"set_is_kept", types.StringValue("control"), types.StringValue("control")},
		{"unknown_stays_unknown", types.StringUnknown(), types.StringUnknown()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model := testFeatureFlagModel(t)
			model.ID = types.StringUnknown()
			model.DefaultVariantKey = tt.config
			config := testFeatureFlagConfig(t, r, model)
			// The framework hands ModifyPlan an unknown value for a Computed attribute config omits.
			if tt.config.IsNull() {
				model.DefaultVariantKey = types.StringUnknown()
			}
			plan := testFeatureFlagPlan(t, r, model)
			state := testFeatureFlagState(t, r, model)
			state.Raw = tftypes.NewValue(state.Raw.Type(), nil)
			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: plan, Config: config}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			var got featureFlagModel
			if d := resp.Plan.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if !got.DefaultVariantKey.Equal(tt.want) {
				t.Fatalf("planned %v, want %v", got.DefaultVariantKey, tt.want)
			}
		})
	}
}

func TestFeatureFlagDefaultVariantKeySurvivesReadAndImport(t *testing.T) {
	ctx := context.Background()
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		testFeatureFlagWrite(t, w, 200, testFeatureFlagAPIResponse())
	})
	read := func(t *testing.T, state tfsdk.State) featureFlagModel {
		t.Helper()
		resp := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		var got featureFlagModel
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatal(d)
		}
		return got
	}
	// The API never returns the key, so a refresh keeps whatever state holds.
	for _, key := range []types.String{types.StringValue("control"), types.StringNull()} {
		prior := testFeatureFlagModel(t)
		prior.Name = types.StringValue("stale name")
		prior.DefaultVariantKey = key
		got := read(t, testFeatureFlagState(t, r, prior))
		if got.Name.ValueString() != "POC flag" || !got.DefaultVariantKey.Equal(key) {
			t.Fatalf("refresh must update server fields and keep default_variant_key %v: got name %q, key %v", key, got.Name.ValueString(), got.DefaultVariantKey)
		}
	}
	// Import has nothing to recover it from, so it stays null.
	var s resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &s)
	imported := resource.ImportStateResponse{State: tfsdk.State{Schema: s.Schema, Raw: tftypes.NewValue(s.Schema.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: testFeatureFlagID}, &imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	got := read(t, imported.State)
	if got.ID.ValueString() != testFeatureFlagID || got.Key.ValueString() != "poc-flag" || !got.DefaultVariantKey.IsNull() {
		t.Fatalf("import then read must fill server fields and leave default_variant_key null: %#v", got)
	}
}

func TestFeatureFlagDefaultVariantKeyPlan(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	control, treatment := types.StringValue("control"), types.StringValue("treatment")
	for _, tt := range []struct {
		name                string
		prior, plan, config types.String
		changeKey           bool
		unknownVariants     bool
		want                []string
	}{
		{"unchanged", control, control, control, false, false, nil},
		// With the line removed, the plan already carries the prior value (Computed, UseStateForUnknown).
		{"line_removed", control, control, types.StringNull(), false, false, nil},
		{"never_set", types.StringNull(), types.StringNull(), types.StringNull(), false, false, nil},
		{"unknown_plan", control, types.StringUnknown(), types.StringUnknown(), false, false, nil},
		{"unknown_plan_never_set", types.StringNull(), types.StringUnknown(), types.StringUnknown(), false, false, nil},
		{"changed", control, treatment, treatment, false, false, []string{"Default variant key cannot be changed"}},
		// The schema keeps the prior value instead, but a planned null must not clear it silently.
		{"planned_null_over_value", control, types.StringNull(), types.StringNull(), false, false, []string{"Default variant key cannot be changed"}},
		{"added_to_existing_flag", types.StringNull(), treatment, treatment, false, false, []string{"Default variant key only applies at creation"}},
		{"changed_with_flag_key", control, treatment, treatment, true, false, []string{"Feature flag key cannot be changed", "Default variant key cannot be changed"}},
		{"changed_with_unknown_variants", control, treatment, treatment, false, true, []string{"Default variant key cannot be changed"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prior := testFeatureFlagModel(t)
			prior.DefaultVariantKey = tt.prior
			plan := prior
			plan.DefaultVariantKey = tt.plan
			if tt.changeKey {
				plan.Key = types.StringValue("other-flag")
			}
			if tt.unknownVariants {
				plan.Variants = types.MapUnknown(featureFlagVariantType)
			}
			config := plan
			config.DefaultVariantKey = tt.config
			resp := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: testFeatureFlagState(t, r, prior), Plan: resp.Plan, Config: testFeatureFlagConfig(t, r, config)}, &resp)
			if len(resp.RequiresReplace) != 0 {
				t.Fatalf("an edit must never replace the flag: %v", resp.RequiresReplace)
			}
			var got []string
			for _, d := range resp.Diagnostics {
				got = append(got, d.Summary())
				if d.Severity() != diag.SeverityError {
					t.Errorf("unexpected non-error diagnostic: %v", d)
				}
				if !strings.HasPrefix(d.Summary(), "Default variant key") {
					continue
				}
				withPath, ok := d.(diag.DiagnosticWithPath)
				if !ok || !withPath.Path().Equal(path.Root("default_variant_key")) {
					t.Errorf("error must point at default_variant_key: %v", d)
				}
				if !strings.Contains(d.Detail(), "ignore_changes = [default_variant_key]") || !strings.Contains(d.Detail(), "made no API call, and it never replaces the flag") {
					t.Errorf("error must explain the escape hatch and that nothing is changed: %s", d.Detail())
				}
				if !tt.prior.IsNull() && !strings.Contains(d.Detail(), `Restore "control"`) {
					t.Errorf("error must name the value to restore: %s", d.Detail())
				}
				if !tt.prior.IsNull() && tt.plan.IsNull() && !strings.Contains(d.Detail(), "changing it to null") {
					t.Errorf("a planned null must be named as null: %s", d.Detail())
				}
			}
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Fatalf("diagnostics %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFeatureFlagUpdateRechecksDefaultVariantKey(t *testing.T) {
	ctx := context.Background()
	control, treatment := types.StringValue("control"), types.StringValue("treatment")
	// A saved plan is applied without ModifyPlan running again, so Update must reject the edit itself,
	// even when it comes with a valid change.
	for _, tt := range []struct {
		name        string
		prior, plan types.String
		rename      bool
		summary     string
	}{
		{"changed", control, treatment, false, "Default variant key cannot be changed"},
		{"changed_with_rename", control, treatment, true, "Default variant key cannot be changed"},
		{"added_to_existing_flag", types.StringNull(), treatment, false, "Default variant key only applies at creation"},
		{"added_with_rename", types.StringNull(), treatment, true, "Default variant key only applies at creation"},
		{"planned_null_over_value", control, types.StringNull(), true, "Default variant key cannot be changed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				t.Errorf("no API call expected, got %s %s", q.Method, q.URL.Path)
				w.WriteHeader(500)
			})
			prior := testFeatureFlagModel(t)
			prior.DefaultVariantKey = tt.prior
			plan := prior
			plan.DefaultVariantKey = tt.plan
			if tt.rename {
				plan.Name = types.StringValue("Renamed")
			}
			state := testFeatureFlagState(t, r, prior)
			// The framework starts the Update response from the prior state.
			resp := resource.UpdateResponse{State: state}
			r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan), Config: testFeatureFlagConfig(t, r, plan)}, &resp)
			if len(resp.Diagnostics) != 1 || resp.Diagnostics[0].Summary() != tt.summary {
				t.Fatalf("want exactly %q, got %v", tt.summary, resp.Diagnostics)
			}
			if withPath, ok := resp.Diagnostics[0].(diag.DiagnosticWithPath); !ok || !withPath.Path().Equal(path.Root("default_variant_key")) {
				t.Fatalf("error must point at default_variant_key: %v", resp.Diagnostics)
			}
			var got featureFlagModel
			if d := resp.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			if !got.DefaultVariantKey.Equal(tt.prior) || got.Name.ValueString() != prior.Name.ValueString() {
				t.Fatalf("rejected edit reached state: key %v, name %q", got.DefaultVariantKey, got.Name.ValueString())
			}
		})
	}

	// With the line removed, the plan carries the creation-time key; a real change is still applied,
	// without the key, and state keeps it. An unknown planned key (never expected at apply) also keeps it.
	for _, planned := range []types.String{control, types.StringUnknown()} {
		puts := 0
		flag := testFeatureFlagAPIResponse()
		r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
			if q.Method != "PUT" || q.URL.Path != testFeatureFlagUpdatePath {
				t.Errorf("unexpected %s %s", q.Method, q.URL.Path)
				w.WriteHeader(400)
				return
			}
			puts++
			var body struct {
				Data struct {
					Attributes map[string]interface{} `json:"attributes"`
				} `json:"data"`
			}
			if err := json.NewDecoder(q.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if _, present := body.Data.Attributes["default_variant_key"]; present {
				t.Error("update must not send default_variant_key")
			}
			flag.Data.Attributes.Name, _ = body.Data.Attributes["name"].(string)
			testFeatureFlagWrite(t, w, 200, flag)
		})
		prior := testFeatureFlagModel(t)
		prior.DefaultVariantKey = control
		plan := prior
		plan.Name = types.StringValue("Renamed")
		plan.DefaultVariantKey = planned
		config := plan
		config.DefaultVariantKey = types.StringNull()
		state := testFeatureFlagState(t, r, prior)
		resp := resource.UpdateResponse{State: state}
		r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan), Config: testFeatureFlagConfig(t, r, config)}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		var got featureFlagModel
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatal(d)
		}
		if puts != 1 || got.Name.ValueString() != "Renamed" || !got.DefaultVariantKey.Equal(control) {
			t.Fatalf("planned %v: puts %d, name %q, default_variant_key %v", planned, puts, got.Name.ValueString(), got.DefaultVariantKey)
		}
	}
}

func testFeatureFlagWithVariants(t *testing.T, valueType string, variants map[string]featureFlagVariantModel) featureFlagModel {
	t.Helper()
	m := testFeatureFlagModel(t)
	m.ValueType = types.StringValue(valueType)
	var d diag.Diagnostics
	m.Variants, d = types.MapValueFrom(context.Background(), featureFlagVariantType, variants)
	if d.HasError() {
		t.Fatal(d)
	}
	return m
}

func TestFeatureFlagValueTypeChangeReportsOnlyTheIdentityError(t *testing.T) {
	ctx := context.Background()
	stringFlag := testFeatureFlagModel(t)
	jsonFlag := testFeatureFlagWithVariants(t, "JSON", map[string]featureFlagVariantModel{
		"on": {ID: types.StringValue(testFeatureVariantID), Name: types.StringValue("On"), Value: jsontypes.NewNormalizedValue(`{"a":1}`)},
	})
	jsonFlag.JSONSchema = jsontypes.NewNormalizedValue(`{"type":"object"}`)
	for _, tt := range []struct {
		name  string
		prior featureFlagModel
		to    string
	}{
		// "original" isn't a JSON object: config validation used to fail with Invalid variant value.
		{"string_to_json", stringFlag, "JSON"},
		// One string variant breaks the Boolean rules too.
		{"string_to_boolean", stringFlag, "BOOLEAN"},
		// The schema is only allowed on JSON flags, and {"a":1} isn't a string.
		{"json_with_schema_to_string", jsonFlag, "STRING"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan := tt.prior
			plan.ValueType = types.StringValue(tt.to)
			wantOnly := func(t *testing.T, where string, d diag.Diagnostics) {
				t.Helper()
				if len(d) != 1 || d[0].Summary() != "Feature flag value type cannot be changed" {
					t.Fatalf("%s: want only the value type error, got %v", where, d)
				}
				if withPath, ok := d[0].(diag.DiagnosticWithPath); !ok || !withPath.Path().Equal(path.Root("value_type")) {
					t.Fatalf("%s: error must point at value_type: %v", where, d)
				}
			}

			r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
				t.Errorf("no API call expected, got %s %s", q.Method, q.URL.Path)
				w.WriteHeader(500)
			})
			var validated resource.ValidateConfigResponse
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: testFeatureFlagConfig(t, r, plan)}, &validated)
			if validated.Diagnostics.HasError() {
				t.Fatalf("config validation must leave value_type checks to the plan: %v", validated.Diagnostics)
			}

			planned := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: testFeatureFlagState(t, r, tt.prior), Plan: planned.Plan, Config: testFeatureFlagConfig(t, r, plan)}, &planned)
			wantOnly(t, "ModifyPlan", planned.Diagnostics)

			// A saved plan skips ModifyPlan, so Update must report the same single error.
			state := testFeatureFlagState(t, r, tt.prior)
			updated := resource.UpdateResponse{State: state}
			r.Update(ctx, resource.UpdateRequest{State: state, Plan: testFeatureFlagPlan(t, r, plan), Config: testFeatureFlagConfig(t, r, plan)}, &updated)
			wantOnly(t, "Update", updated.Diagnostics)
		})
	}
}

func TestFeatureFlagValueErrorsAtPlanTime(t *testing.T) {
	ctx := context.Background()
	r := &featureFlagResource{}
	variant := func(value string) map[string]featureFlagVariantModel {
		return map[string]featureFlagVariantModel{"v": {ID: types.StringNull(), Name: types.StringValue("V"), Value: jsontypes.NewNormalizedValue(value)}}
	}
	withSchema := testFeatureFlagModel(t)
	withSchema.JSONSchema = jsontypes.NewNormalizedValue(`{"type":"object"}`)
	for _, tt := range []struct {
		name     string
		prior    *featureFlagModel // nil: creating
		plan     featureFlagModel
		wantPlan string
	}{
		{"create_integer_with_string_value", nil, testFeatureFlagWithVariants(t, "INTEGER", variant(`"x"`)), "Invalid variant value"},
		{"create_boolean_with_one_variant", nil, testFeatureFlagWithVariants(t, "BOOLEAN", variant(`true`)), "Invalid Boolean variants"},
		{"create_string_with_schema", nil, withSchema, "Invalid JSON schema"},
		{"update_same_type_invalid_value", func() *featureFlagModel { m := testFeatureFlagModel(t); return &m }(), testFeatureFlagWithVariants(t, "STRING", variant(`42`)), "Invalid variant value"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan := tt.plan
			var validated resource.ValidateConfigResponse
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: testFeatureFlagConfig(t, r, plan)}, &validated)
			if validated.Diagnostics.HasError() {
				t.Fatalf("value_type checks moved to the plan, ValidateConfig reported %v", validated.Diagnostics)
			}
			state := testFeatureFlagState(t, r, plan)
			if tt.prior == nil {
				plan.ID = types.StringUnknown()
				state.Raw = tftypes.NewValue(state.Raw.Type(), nil)
			} else {
				state = testFeatureFlagState(t, r, *tt.prior)
			}
			planned := resource.ModifyPlanResponse{Plan: testFeatureFlagPlan(t, r, plan)}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: planned.Plan, Config: testFeatureFlagConfig(t, r, plan)}, &planned)
			if !planned.Diagnostics.HasError() || planned.Diagnostics[0].Summary() != tt.wantPlan {
				t.Fatalf("want %q at plan time, got %v", tt.wantPlan, planned.Diagnostics)
			}
		})
	}

	// Checks that don't depend on value_type still fail config validation.
	emptyName := testFeatureFlagWithVariants(t, "STRING", map[string]featureFlagVariantModel{"v": {ID: types.StringNull(), Name: types.StringValue(""), Value: jsontypes.NewNormalizedValue(`"x"`)}})
	var validated resource.ValidateConfigResponse
	r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: testFeatureFlagConfig(t, r, emptyName)}, &validated)
	if !validated.Diagnostics.HasError() || validated.Diagnostics[0].Summary() != "Empty variant name" {
		t.Fatalf("want Empty variant name from config validation, got %v", validated.Diagnostics)
	}
}
