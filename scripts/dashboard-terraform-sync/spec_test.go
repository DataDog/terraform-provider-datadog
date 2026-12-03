package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const tinySpec = "components:\n  schemas:\n    Widget:\n      type: object\n"

// When the default URL fails, the spec comes from the pinned module and the
// report names that file.
func TestLoadSpecFallsBackToPinnedModule(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "openapi.yaml")
	if err := os.WriteFile(path, []byte(tinySpec), 0o644); err != nil {
		t.Fatal(err)
	}
	oldURL, oldModule := defaultSpecURL, moduleSpec
	defer func() { defaultSpecURL, moduleSpec = oldURL, oldModule }()
	defaultSpecURL = srv.URL
	moduleSpec = func() (string, string, error) { return path, "v2.1.0", nil }

	doc, used, err := loadSpec(defaultSpecURL)
	if err != nil {
		t.Fatal(err)
	}
	if doc.schemas["Widget"] == nil {
		t.Errorf("spec not read from the module copy")
	}
	if used != path {
		t.Errorf("report source = %q, want the module copy %q", used, path)
	}
}

// A spec given with -spec never falls back, so a bad path fails loudly.
func TestLoadSpecExplicitSourceDoesNotFallBack(t *testing.T) {
	oldModule := moduleSpec
	defer func() { moduleSpec = oldModule }()
	moduleSpec = func() (string, string, error) {
		t.Fatal("fallback used for an explicit -spec")
		return "", "", nil
	}
	if _, _, err := loadSpec(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Error("want an error for a missing -spec file")
	}
}
