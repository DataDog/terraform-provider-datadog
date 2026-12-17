package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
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
		if r.URL.Query().Get("page[limit]") != "50" || r.URL.Query().Get("sort") != "created_at" {
			t.Error("missing page size or stable sort")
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

// fakeFlagList serves the documented list contract: page[limit] defaults to 25 and is capped at 50,
// default order updated_at descending (sort=created_at orders by creation), meta.page.total, and a
// next link while more remain. between runs once, before the second page.
type fakeFlagList struct {
	created []string // creation order
	updated []string // most recently updated first
	between func(f *fakeFlagList, served []string)
	served  []string
	ran     bool
}

func (f *fakeFlagList) update(id string) {
	rest := []string{id}
	for _, x := range f.updated {
		if x != id {
			rest = append(rest, x)
		}
	}
	f.updated = rest
}

func (f *fakeFlagList) archive(id string) {
	drop := func(in []string) []string {
		out := []string{}
		for _, x := range in {
			if x != id {
				out = append(out, x)
			}
		}
		return out
	}
	f.created, f.updated = drop(f.created), drop(f.updated)
}

func (f *fakeFlagList) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		limit, _ := strconv.Atoi(q.URL.Query().Get("page[limit]"))
		if limit <= 0 {
			limit = 25
		} else if limit > 50 {
			limit = 50
		}
		offset, _ := strconv.Atoi(q.URL.Query().Get("page[offset]"))
		if offset > 0 && f.between != nil && !f.ran {
			f.ran = true
			f.between(f, f.served)
		}
		list := f.updated
		if q.URL.Query().Get("sort") == "created_at" {
			list = f.created
		}
		end := offset + limit
		if end > len(list) {
			end = len(list)
		}
		data := []interface{}{}
		if offset < len(list) {
			for _, id := range list[offset:end] {
				data = append(data, lookupFlag(id, "flag-"+id[len(id)-4:], false))
				f.served = append(f.served, id)
			}
		}
		body := map[string]interface{}{"data": data, "meta": map[string]interface{}{"page": map[string]interface{}{"total": len(list), "limit": limit, "offset": offset}}}
		if end < len(list) {
			body["links"] = map[string]string{"next": fmt.Sprintf("/api/v2/feature-flags?page[offset]=%d", end)}
		}
		testFeatureFlagWrite(t, w, 200, body)
	}
}

func newFakeFlagList(n int) *fakeFlagList {
	f := &fakeFlagList{}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("550e8400-e29b-41d4-a716-%012d", i+2000)
		f.created = append(f.created, id)
		f.updated = append([]string{id}, f.updated...) // newest first
	}
	return f
}

func testFeatureFlagLookupAll(t *testing.T, f *fakeFlagList) ([]datadogV2.FeatureFlagListItem, error) {
	r := testFeatureFlagResource(t, f.handler(t))
	d := &featureFlagDataSource{Api: r.Api.(*datadogV2.FeatureFlagsApi), Auth: context.Background(), plural: true}
	return d.lookup(types.StringNull())
}

// A flag edited while the plural lookup pages moves to the front of the default
// updated_at-desc order, so sorting by created_at avoids re-serving an already-seen flag.
func TestFeatureFlagLookupConcurrentUpdate(t *testing.T) {
	f := newFakeFlagList(120)
	f.between = func(f *fakeFlagList, served []string) { f.update(f.updated[len(f.updated)-1]) }
	got, err := testFeatureFlagLookupAll(t, f)
	if err != nil || len(got) != 120 {
		t.Fatalf("len=%d err=%v", len(got), err)
	}
}

// A flag archived while the plural lookup pages shifts remaining flags; changing meta.page.total
// restarts the listing so no active flag is skipped.
func TestFeatureFlagLookupConcurrentArchive(t *testing.T) {
	f := newFakeFlagList(120)
	var victim string
	f.between = func(f *fakeFlagList, served []string) { victim = served[0]; f.archive(victim) }
	got, err := testFeatureFlagLookupAll(t, f)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, g := range got {
		ids[g.Id.String()] = true
	}
	for _, id := range f.created {
		if !ids[id] {
			t.Fatalf("active flag %s missing from %d results", id, len(got))
		}
	}
	if ids[victim] || len(got) != 119 {
		t.Fatalf("archived flag returned or wrong count: %d", len(got))
	}
}

func TestFeatureFlagLookupFullPageNoNextAndNoKey(t *testing.T) {
	calls := 0
	r := testFeatureFlagResource(t, func(w http.ResponseWriter, q *http.Request) {
		calls++
		if _, sent := q.URL.Query()["key"]; sent {
			t.Error("omitted key was sent")
		}
		data := []interface{}{}
		switch q.URL.Query().Get("page[offset]") {
		case "0":
			for i := 0; i < 50; i++ {
				data = append(data, lookupFlag(fmt.Sprintf("550e8400-e29b-41d4-a716-%012d", i+1000), fmt.Sprint("flag-", i), false))
			}
		case "50":
			data = append(data, lookupFlag(testFeatureFlagID, "last", false))
		}
		testFeatureFlagWrite(t, w, 200, map[string]interface{}{"data": data}) // no links
	})
	d := &featureFlagDataSource{Api: r.Api.(*datadogV2.FeatureFlagsApi), Auth: context.Background(), plural: true}
	if got, err := d.lookup(types.StringNull()); err != nil || calls != 2 || len(got) != 51 {
		t.Fatalf("calls=%d len=%d err=%v", calls, len(got), err)
	}
}

func TestFeatureFlagLookupSchemaKeyValidators(t *testing.T) {
	ctx := context.Background()

	var singular datasource.SchemaResponse
	NewFeatureFlagDataSource().Schema(ctx, datasource.SchemaRequest{}, &singular)
	singularKey, ok := singular.Schema.Attributes["key"].(dschema.StringAttribute)
	if !ok || !singularKey.Required || len(singularKey.Validators) != 1 {
		t.Fatalf("singular key must be required with length validator: %#v", singular.Schema.Attributes["key"])
	}

	var plural datasource.SchemaResponse
	NewFeatureFlagsDataSource().Schema(ctx, datasource.SchemaRequest{}, &plural)
	pluralKey, ok := plural.Schema.Attributes["key"].(dschema.StringAttribute)
	if !ok || !pluralKey.Optional || len(pluralKey.Validators) != 1 {
		t.Fatalf("plural filter key must be optional with length validator: %#v", plural.Schema.Attributes["key"])
	}
	flagsAttr, ok := plural.Schema.Attributes["flags"].(dschema.ListNestedAttribute)
	if !ok {
		t.Fatalf("flags must be ListNestedAttribute: %#v", plural.Schema.Attributes["flags"])
	}
	nestedKey, ok := flagsAttr.NestedObject.Attributes["key"].(dschema.StringAttribute)
	if !ok || !nestedKey.Computed || nestedKey.Required || len(nestedKey.Validators) != 0 {
		t.Fatalf("computed nested flags.key must not carry input validators: %#v", flagsAttr.NestedObject.Attributes["key"])
	}
}
