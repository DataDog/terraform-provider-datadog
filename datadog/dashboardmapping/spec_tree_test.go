package dashboardmapping

import (
	"reflect"
	"sort"
	"testing"
)

func TestSpecTreeIsSortedAndUnique(t *testing.T) {
	tree := SpecTree()
	if !sort.SliceIsSorted(tree, func(i, j int) bool { return tree[i].Path < tree[j].Path }) {
		t.Fatal("SpecTree isn't sorted by path")
	}
	seen := map[string]bool{}
	for _, r := range tree {
		if seen[r.Path] {
			t.Errorf("duplicate path %s", r.Path)
		}
		seen[r.Path] = true
	}
}

func TestSpecTreeCoversEveryWidget(t *testing.T) {
	paths := map[string]bool{}
	for _, r := range SpecTree() {
		paths[r.Path] = true
	}
	for _, spec := range allWidgetSpecs {
		if !paths["widget."+spec.HCLKey] {
			t.Errorf("widget %s is missing", spec.HCLKey)
		}
	}
	for _, f := range DashboardTopLevelFields {
		if !paths["dashboard."+f.HCLKey] {
			t.Errorf("top-level field %s is missing", f.HCLKey)
		}
	}
}

func TestSpecTreeIsStable(t *testing.T) {
	if !reflect.DeepEqual(SpecTree(), SpecTree()) {
		t.Fatal("two dumps of the same code differ")
	}
}
