package fwprovider

import (
	"slices"
	"testing"
)

func TestAppBuilderAppTagsToUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		plan       string
		state      string
		wantTags   []string
		wantUpdate bool
	}{
		{name: "create with tags", plan: `{"tags":["team:apps"]}`, state: "", wantTags: []string{"team:apps"}, wantUpdate: true},
		{name: "create with empty tags is a no-op", plan: `{"tags":[]}`, state: ""},
		{name: "no tags key leaves tags alone", plan: `{"name":"app"}`, state: `{"tags":["team:apps"]}`},
		{name: "null tags leaves tags alone", plan: `{"tags":null}`, state: `{"tags":["team:apps"]}`},
		{name: "unchanged tags in a different order", plan: `{"tags":["b","a"]}`, state: `{"tags":["a","b"]}`},
		{name: "changed tags", plan: `{"tags":["a","c"]}`, state: `{"tags":["a","b"]}`, wantTags: []string{"a", "c"}, wantUpdate: true},
		{name: "empty tags clear existing tags", plan: `{"tags":[]}`, state: `{"tags":["a"]}`, wantTags: []string{}, wantUpdate: true},
		{name: "tags added when state has none", plan: `{"tags":["a"]}`, state: `{"name":"app"}`, wantTags: []string{"a"}, wantUpdate: true},
		{name: "tags matching state after API normalization", plan: `{"tags":[" Team:Apps ","my tag","a","a"]}`, state: `{"tags":["my_tag","team:apps","a"]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags, update, err := appBuilderAppTagsToUpdate(tt.plan, tt.state)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if update != tt.wantUpdate || !slices.Equal(tags, tt.wantTags) {
				t.Fatalf("got (%v, %v), want (%v, %v)", tags, update, tt.wantTags, tt.wantUpdate)
			}
			// An empty, non-nil slice is what makes UpdateAppTags send "tags":[] to clear them.
			if tt.wantUpdate && tags == nil {
				t.Fatal("tags to send must not be nil")
			}
		})
	}
}

func TestAppBuilderAppTagsToUpdateRejectsInvalidTags(t *testing.T) {
	t.Parallel()

	if _, _, err := appBuilderAppTagsToUpdate(`{"tags":[1]}`, ""); err == nil {
		t.Fatal("expected an error for non-string tags")
	}
}
