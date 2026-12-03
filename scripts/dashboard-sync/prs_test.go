package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two widgets that miss the same field in a shared list get one PR, and the
// field is written once. Each design-choice gap gets its own PR.
func TestPlanPRsGroupsWidgetsThatShareAList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "field_groups.go")
	src := `package dashboardmapping

// sharedFields corresponds to OpenAPI Shared.
var sharedFields = []FieldSpec{
	{HCLKey: "a"},
}

// otherFields corresponds to OpenAPI Other.
var otherFields = []FieldSpec{
	{HCLKey: "b"},
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	ix, err := indexSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	field := func(widget, schema, parent, key string) *Gap {
		return &Gap{Kind: kindSimpleField, Widget: widget, Path: "requests." + key, Schema: schema,
			parentKeys: []string{parent}, jsonKey: key, fieldText: `{HCLKey: "` + key + `"},`}
	}
	gaps := []*Gap{
		field("zeta", "Shared", "a", "new"),
		field("alpha", "Shared", "a", "new"),
		field("beta", "Other", "b", "c"),
		{Kind: kindNewWidget, Widget: "gamma"},
	}
	prs := planPRs(gaps, ix)

	got := map[string]string{}
	for _, pr := range prs {
		got[pr.ID] = pr.Kind + " " + strings.Join(pr.Widgets, ",") + " " + pr.Branch + ": " + pr.Title
	}
	want := map[string]string{
		"alpha":        "script alpha,zeta dashboard-terraform-sync/alpha: [datadog_dashboard_v2] Add `new` to the alpha and zeta widgets",
		"beta":         "script beta dashboard-terraform-sync/beta: [datadog_dashboard_v2] Add `c` to the beta widget",
		"design-gamma": "design gamma dashboard-terraform-sync/design-gamma: [datadog_dashboard_v2] Add the gamma widget",
	}
	if len(got) != len(want) {
		t.Errorf("got %d PRs, want %d: %v", len(got), len(want), got)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("PR %s:\n got  %q\n want %q", id, got[id], w)
		}
	}

	if err := applyGaps(ix, findPR(prs, "alpha").gaps); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), `"new"`); n != 1 {
		t.Errorf("the shared field was written %d times, want once:\n%s", n, out)
	}
	if strings.Contains(string(out), `"c"`) {
		t.Errorf("applying the alpha PR also wrote the beta PR's field:\n%s", out)
	}
	for _, g := range gaps[:2] {
		if !g.Applied {
			t.Errorf("%s gap not marked applied", g.Widget)
		}
	}
}

func TestScriptTitle(t *testing.T) {
	field := func(key string) *Gap { return &Gap{Kind: kindSimpleField, jsonKey: key} }
	enum := func(key string) *Gap { return &Gap{Kind: kindEnumValue, fieldHCLKey: key} }
	block := func(key string) *Gap { return &Gap{Kind: kindSharedBlock, reuseHCLKey: key} }
	cases := []struct {
		widgets []string
		gaps    []*Gap
		want    string
	}{
		{[]string{"scatterplot"}, []*Gap{field("palette")}, "Add `palette` to the scatterplot widget"},
		{[]string{"distribution"}, []*Gap{block("custom_link")}, "Add `custom_link` to the distribution widget"},
		{[]string{"toplist"}, []*Gap{field("a"), field("b"), field("c")}, "Add `a`, `b` and `c` to the toplist widget"},
		{[]string{"list_stream"}, []*Gap{field("a"), field("b"), field("c"), field("d")}, "Add 4 fields to the list stream widget"},
		{[]string{"toplist"}, []*Gap{enum("palette")}, "Add new `palette` values to the toplist widget"},
		{[]string{"a", "b", "c"}, []*Gap{field("x"), enum("y")}, "Add new fields and enum values to 3 widgets"},
	}
	for _, c := range cases {
		if got := scriptTitle(&PR{Widgets: c.widgets, gaps: c.gaps}); got != titlePrefix+c.want {
			t.Errorf("got %q, want %q", got, titlePrefix+c.want)
		}
	}
}

func TestSlugKeepsIDsSafe(t *testing.T) {
	for in, want := range map[string]string{
		"list_stream":              "list_stream",
		"requests.query.sort":      "requests-query-sort",
		"Weird $(touch x); name\n": "weird---touch-x---name",
	} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}
