//go:build integration

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/providermod"
	testinfra "github.com/terraform-providers/terraform-provider-datadog/generator/internal/testdata"
)

// Exercise explicit JSON null mapping through the generated feature flag
// fixture against real SDK decoding (NullableTime / NullableString) and a
// local HTTP server, then prove the probe fails when either the explicit-null
// branch or the Update unknown normalization is removed, or when an
// optional+computed planned value is nulled (inconsistent result after apply).
func TestGenerateFeatureFlagExplicitNull(t *testing.T) {
	providerRoot, err := providermod.Root("")
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join("..", "testdata", "fixtures", "resource_feature_flag")
	dir := generateFixture(t, providerRoot, filepath.Join(fixture, "openapi.yaml"))
	name := "resource_datadog_tfgen_feature_flag_fixture.go"
	probe := filepath.Join(fixture, "explicit_null_test.go.txt")
	run := func(t *testing.T, source string) testinfra.CompileResult {
		t.Helper()
		result, err := testinfra.RunTests([]testinfra.StagedFile{
			{ProviderPath: filepath.Join("datadog", "fwprovider", name), SourcePath: source},
			{ProviderPath: filepath.Join("datadog", "fwprovider", "zz_tfgen_feature_flag_null_test.go"), SourcePath: probe},
		}, "^TestTFGenFeatureFlagExplicitNull$")
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	mutate := func(t *testing.T, from, to string) string {
		t.Helper()
		generated := mustReadBytes(t, filepath.Join(dir, name))
		if bytes.Count(generated, []byte(from)) != 1 {
			t.Fatalf("expected exactly one occurrence of:\n%s", from)
		}
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, bytes.Replace(generated, []byte(from), []byte(to), 1), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	if result := run(t, filepath.Join(dir, name)); !result.OK() {
		t.Fatal(result.Diagnostics)
	}
	t.Run("probe fails without the explicit-null branch", func(t *testing.T) {
		broken := mutate(t, "\t} else if ok {\n\t\tstate.ArchivedAt = types.StringNull()\n\t}", "\t}")
		result := run(t, broken)
		if result.OK() || !strings.Contains(result.Diagnostics, "after an explicit null response, want null") {
			t.Fatalf("expected the explicit-null assertion to fail:\n%s", result.Diagnostics)
		}
	})
	t.Run("probe fails when an optional+computed value is nulled", func(t *testing.T) {
		// Re-introduce the inconsistent-result bug: nulling a known planned value.
		broken := mutate(t, "\t\tstate.JsonSchema = types.StringValue(*jsonSchema)\n\t}",
			"\t\tstate.JsonSchema = types.StringValue(*jsonSchema)\n\t} else if ok {\n\t\tstate.JsonSchema = types.StringNull()\n\t}")
		result := run(t, broken)
		if result.OK() || !strings.Contains(result.Diagnostics, "want configured value kept") {
			t.Fatalf("expected the planned-value assertion to fail:\n%s", result.Diagnostics)
		}
	})
	t.Run("probe fails without Update unknown normalization", func(t *testing.T) {
		generated := string(mustReadBytes(t, filepath.Join(dir, name)))
		update := generated[strings.Index(generated, ") Update("):strings.Index(generated, ") Delete(")]
		block := "\tif state.ArchivedAt.IsUnknown() {\n\t\tstate.ArchivedAt = types.StringNull()\n\t}\n"
		if !strings.Contains(update, block) {
			t.Fatal("Update does not normalize archived_at")
		}
		// Replace only the Update copy (Create carries an identical block).
		patched := strings.Replace(update, block, "", 1)
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(strings.Replace(generated, update, patched, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		result := run(t, path)
		if result.OK() || !strings.Contains(result.Diagnostics, "sparse Update archived_at") {
			t.Fatalf("expected the sparse Update assertion to fail:\n%s", result.Diagnostics)
		}
	})
}
