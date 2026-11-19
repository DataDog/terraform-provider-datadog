package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func lookupFlag(id, key string, archived bool) map[string]interface{} {
	a := map[string]interface{}{"terraform_managed": false, "key": key, "name": "Existing flag", "description": "Description", "value_type": "STRING", "variants": []interface{}{}, "tags": []string{"team:ffe"}}
	if archived {
		a["archived_at"] = "2026-11-12T00:00:00Z"
	}
	return map[string]interface{}{"id": id, "type": "feature-flags", "attributes": a}
}

func TestFeatureFlagDataSourceRead(t *testing.T) {
	for _, tt := range []struct {
		name      string
		plural    bool
		matches   int
		wantError bool
	}{
		{"singular", false, 1, false}, {"missing", false, 0, true}, {"ambiguous", false, 2, true}, {"empty_list", true, 0, false}, {"list", true, 2, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/api/v2/feature-flags" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.URL.Query().Get("key") != "poc-flag" || r.URL.Query().Get("is_archived") != "false" {
					t.Errorf("incorrect filters: %s", r.URL.RawQuery)
				}
				data := []interface{}{}
				for i := 0; i < tt.matches; i++ {
					data = append(data, lookupFlag(fmt.Sprintf("550e8400-e29b-41d4-a716-%012d", i), "poc-flag", false))
				}
				testFeatureFlagWrite(t, w, 200, map[string]interface{}{"data": data})
			})
			d := &featureFlagDataSource{Api: r.Api.(*datadogV2.FeatureFlagsApi), Auth: ctx, plural: tt.plural}
			var sr datasource.SchemaResponse
			d.Schema(ctx, datasource.SchemaRequest{}, &sr)
			input := tfsdk.State{Schema: sr.Schema}
			var ds interface{}
			if tt.plural {
				ds = &featureFlagsLookupModel{Key: types.StringValue("poc-flag")}
			} else {
				ds = &featureFlagLookupModel{Key: types.StringValue("poc-flag"), Tags: types.SetNull(types.StringType)}
			}
			if diag := input.Set(ctx, ds); diag.HasError() {
				t.Fatal(diag)
			}
			resp := datasource.ReadResponse{State: tfsdk.State{Schema: sr.Schema}}
			d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: sr.Schema, Raw: input.Raw}}, &resp)
			if resp.Diagnostics.HasError() != tt.wantError {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if tt.wantError {
				return
			}
			if tt.plural {
				var got featureFlagsLookupModel
				if ds := resp.State.Get(ctx, &got); ds.HasError() {
					t.Fatal(ds)
				}
				if len(got.Flags) != tt.matches {
					t.Fatalf("flags: %v", got.Flags)
				}
			} else {
				var got featureFlagLookupModel
				if ds := resp.State.Get(ctx, &got); ds.HasError() {
					t.Fatal(ds)
				}
				if got.ID.ValueString() != "550e8400-e29b-41d4-a716-000000000000" || got.Key.ValueString() != "poc-flag" || len(got.Tags.Elements()) != 1 {
					t.Fatalf("unexpected state: %v", got)
				}
			}
		})
	}
}

func TestFeatureFlagLookupPaginationAndFiltering(t *testing.T) {
	calls := 0
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" {
			t.Fatal("lookup must be read only")
		}
		if r.URL.Query().Get("page[limit]") != "100" {
			t.Error("missing page size")
		}
		if calls == 1 {
			if r.URL.Query().Get("page[offset]") != "0" {
				t.Error("wrong initial offset")
			}
			testFeatureFlagWrite(t, w, 200, map[string]interface{}{"data": []interface{}{lookupFlag(testFeatureVariantID, "poc-flag", false), lookupFlag("550e8400-e29b-41d4-a716-446655440002", "poc-flag", true), lookupFlag("550e8400-e29b-41d4-a716-446655440003", "poc-flag-suffix", false)}, "links": map[string]string{"next": "/api/v2/feature-flags?page[offset]=3"}})
		} else {
			if r.URL.Query().Get("page[offset]") != "3" {
				t.Error("wrong next offset")
			}
			testFeatureFlagWrite(t, w, 200, map[string]interface{}{"data": []interface{}{lookupFlag(testFeatureFlagID, "poc-flag", false)}})
		}
	})
	d := &featureFlagDataSource{Api: r.Api.(*datadogV2.FeatureFlagsApi), Auth: context.Background()}
	got, err := d.lookup(types.StringValue("poc-flag"))
	if err != nil || calls != 2 || len(got) != 2 || got[0].Id.String() != testFeatureFlagID {
		t.Fatalf("got=%v calls=%d err=%v", got, calls, err)
	}
}

func TestFeatureFlagLookupErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   interface{}
		want   string
	}{
		{"forbidden", 403, map[string]interface{}{"errors": []string{"Forbidden"}}, "403"},
		{"server", 500, map[string]interface{}{"errors": []string{"failure"}}, "500"},
		{"malformed", 200, map[string]interface{}{"data": []interface{}{map[string]string{"id": "not-a-uuid"}}}, ""},
		{"empty_next", 200, map[string]interface{}{"data": []interface{}{}, "links": map[string]string{"next": "next"}}, "empty page"},
		{"repeated", 200, map[string]interface{}{"data": []interface{}{lookupFlag(testFeatureFlagID, "poc-flag", false)}, "links": map[string]string{"next": "next"}}, "repeated flag"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := testFeatureFlagResource(t, func(w http.ResponseWriter, r *http.Request) { testFeatureFlagWrite(t, w, tt.status, tt.body) })
			d := &featureFlagDataSource{Api: r.Api.(*datadogV2.FeatureFlagsApi), Auth: context.Background()}
			_, err := d.lookup(types.StringNull())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q error, got %v", tt.want, err)
			}
		})
	}
}
