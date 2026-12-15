package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateUpdatesCodeownersAndRespectsCheck(t *testing.T) {
	specPath := filepath.Join("..", "testdata", "mini-oas", "scripts", "gen-test", "datastore.yaml")
	dir := t.TempDir()
	outputRoot := filepath.Join(dir, "datadog", "fwprovider")
	examplesRoot := filepath.Join(dir, "examples", "data-sources")
	codeownersDir := filepath.Join(dir, ".github")
	if err := os.MkdirAll(codeownersDir, 0o755); err != nil {
		t.Fatal(err)
	}
	codeownersPath := filepath.Join(codeownersDir, "CODEOWNERS")
	initial := "/* @DataDog/api-reliability\n\n# Resource-specific sweepers\n"
	if err := os.WriteFile(codeownersPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	args := []string{
		"generate",
		"--spec", specPath,
		"--output-root", outputRoot,
		"--examples-output-root", examplesRoot,
		"--report", filepath.Join(dir, "report.json"),
	}

	if err := runTfgen(args...); err != nil {
		t.Fatalf("generate: %v", err)
	}

	got := mustRead(t, codeownersPath)
	if !strings.Contains(got, "datadog/**/*datadog_datastore*                     @DataDog/api-reliability") {
		t.Fatalf("expected CODEOWNERS entry for datadog_datastore, got:\n%s", got)
	}
	if !strings.Contains(got, "examples/**/datadog_datastore*                     @DataDog/api-reliability") {
		t.Fatalf("expected CODEOWNERS example entry for datadog_datastore, got:\n%s", got)
	}

	// --check passes when CODEOWNERS is up to date.
	if err := runTfgen(append(args, "--check")...); err != nil {
		t.Fatalf("generate --check after sync: %v", err)
	}

	// Reset CODEOWNERS and verify --check fails without modifying disk.
	if err := os.WriteFile(codeownersPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runTfgen(append(args, "--check")...)
	if !errors.Is(err, errCheckFailed) {
		t.Fatalf("expected errCheckFailed when CODEOWNERS is stale, got: %v", err)
	}
	if afterCheck := mustRead(t, codeownersPath); afterCheck != initial {
		t.Fatalf("--check modified CODEOWNERS:\n%s", afterCheck)
	}
}
