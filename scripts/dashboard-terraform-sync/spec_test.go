package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const tinySpec = "components:\n  schemas:\n    Widget:\n      type: object\n"

// When the default URL fails, the fallbacks run in order and the first one
// that works supplies the spec; the report names its file.
func TestLoadSpecUsesFirstWorkingFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "openapi.yaml")
	if err := os.WriteFile(path, []byte(tinySpec), 0o644); err != nil {
		t.Fatal(err)
	}
	oldURL, oldFallbacks := defaultSpecURL, specFallbacks
	defer func() { defaultSpecURL, specFallbacks = oldURL, oldFallbacks }()
	defaultSpecURL = srv.URL
	usedSecond := false
	specFallbacks = []func() (string, string, error){
		func() (string, string, error) { return "", "", errors.New("git blocked") },
		func() (string, string, error) { usedSecond = true; return path, "test module", nil },
	}

	doc, used, err := loadSpec(defaultSpecURL)
	if err != nil {
		t.Fatal(err)
	}
	if !usedSecond || doc.schemas["Widget"] == nil {
		t.Errorf("spec not read from the second fallback")
	}
	if used != path {
		t.Errorf("report source = %q, want %q", used, path)
	}
}

// A spec given with -spec never falls back, so a bad path fails loudly.
func TestLoadSpecExplicitSourceDoesNotFallBack(t *testing.T) {
	oldFallbacks := specFallbacks
	defer func() { specFallbacks = oldFallbacks }()
	specFallbacks = []func() (string, string, error){
		func() (string, string, error) {
			t.Fatal("fallback used for an explicit -spec")
			return "", "", nil
		},
	}
	if _, _, err := loadSpec(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Error("want an error for a missing -spec file")
	}
}
