package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/parser"
)

// readThingResourceFixture returns the annotated full-CRUD resource spec at
// testdata/mini-oas/scripts/gen-test/thing_resource.yaml.
func readThingResourceFixture(t *testing.T) string {
	t.Helper()
	spec, err := os.ReadFile(filepath.Join("..", "testdata", "mini-oas", "scripts", "gen-test", "thing_resource.yaml"))
	if err != nil {
		t.Fatalf("reading thing resource spec: %v", err)
	}
	return string(spec)
}

// TestGenerateCreatesAndRegistersResource drives a full-CRUD resource through
// parsing, model construction, resource-view building and rendering, and
// proves the CLI wires it into the provider: the resource file is written
// under --output-root (not a path hard-coded relative to the working
// directory), and resources_generated.go registers its constructor. A second,
// unmodified run is idempotent.
func TestGenerateCreatesAndRegistersResource(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "thing.yaml")
	if err := os.WriteFile(specPath, []byte(readThingResourceFixture(t)), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func() error {
		return runTfgen("generate", "--spec", specPath,
			"--output-root", dir,
			"--examples-output-root", filepath.Join(dir, "examples"),
			"--tests-output-root", filepath.Join(dir, "tests"),
			"--report", filepath.Join(dir, "report.json"))
	}

	if err := run(); err != nil {
		t.Fatalf("generate: %v", err)
	}

	resourcePath := filepath.Join(dir, "resource_datadog_thing.go")
	generated := mustRead(t, resourcePath)
	for _, want := range []string{
		"func NewDatadogThingResource() resource.Resource",
		"func (r *datadogThingResource) Create(",
		"func (r *datadogThingResource) Read(",
		"func (r *datadogThingResource) Update(",
		"func (r *datadogThingResource) Delete(",
		// The JSON:API envelope is built level by level, each from its own
		// New<Type>WithDefaults() (T138), and the "type" discriminator the API
		// requires is sent explicitly rather than left to the SDK's own default,
		// which the spec here does not declare (T143).
		"bodyAttributes := datadogV2.NewThingAttributesWithDefaults()",
		"bodyAttributes.SetName(state.Name.ValueString())",
		"bodyData := datadogV2.NewThingCreateDataWithDefaults()",
		`bodyData.SetType(datadogV2.ThingType("things"))`,
		"bodyData.SetAttributes(*bodyAttributes)",
		"body := datadogV2.NewThingCreateRequestWithDefaults()",
		"body.SetData(*bodyData)",
	} {
		if !strings.Contains(generated, want) {
			t.Errorf("generated resource missing %q:\n%s", want, generated)
		}
	}
	// Reaching through the wrapper is what left the discriminator empty; it
	// must not come back.
	if strings.Contains(generated, "body.Data.Attributes.") {
		t.Errorf("generated resource reaches through the request wrapper instead of building the envelope:\n%s", generated)
	}

	registered := mustRead(t, filepath.Join(dir, "resources_generated.go"))
	if !strings.Contains(registered, "NewDatadogThingResource") {
		t.Errorf("generated constructor not registered in resources_generated.go:\n%s", registered)
	}

	// A second run over the identical spec must not rewrite either file.
	beforeResource, err := os.Stat(resourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatalf("second generate: %v", err)
	}
	afterResource, err := os.Stat(resourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if !afterResource.ModTime().Equal(beforeResource.ModTime()) {
		t.Errorf("second identical run rewrote %s (want unchanged)", resourcePath)
	}
}

// TestGenerateWiresResourceOverwrite proves that opting a spec into
// "overwrites" removes the named hand-written constructor from
// framework_provider.go's Resources slice without disturbing its neighbors,
// while the generated constructor lands in both the new resource file and
// resources_generated.go.
func TestGenerateWiresResourceOverwrite(t *testing.T) {
	spec := readThingResourceFixture(t)
	withOverwrites := strings.Replace(spec,
		"        artifact_name: thing\n",
		"        artifact_name: thing\n        overwrites: NewDatadogThingResource\n", 1)
	if !strings.Contains(withOverwrites, "overwrites: NewDatadogThingResource") {
		t.Fatal("failed to inject overwrites into the thing resource spec fixture")
	}

	dir := t.TempDir()
	specPath := filepath.Join(dir, "thing.yaml")
	if err := os.WriteFile(specPath, []byte(withOverwrites), 0o644); err != nil {
		t.Fatal(err)
	}

	provider := "package fwprovider\n\n" +
		"var Resources = []func() resource.Resource{\n" +
		"\tNewAPIKeyResource,\n\tNewDatadogThingResource,\n\tNewHostsResource,\n}\n"
	providerPath := filepath.Join(dir, "framework_provider.go")
	if err := os.WriteFile(providerPath, []byte(provider), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := runTfgen("generate", "--spec", specPath,
		"--output-root", dir,
		"--examples-output-root", filepath.Join(dir, "examples"),
		"--tests-output-root", filepath.Join(dir, "tests"),
		"--report", filepath.Join(dir, "report.json")); err != nil {
		t.Fatalf("generate: %v", err)
	}

	registered := mustRead(t, filepath.Join(dir, "resources_generated.go"))
	if !strings.Contains(registered, "NewDatadogThingResource") {
		t.Errorf("generated constructor not registered in resources_generated.go:\n%s", registered)
	}

	prov := mustRead(t, providerPath)
	if strings.Contains(prov, "NewDatadogThingResource") {
		t.Errorf("overwritten hand-written constructor not removed from Resources:\n%s", prov)
	}
	if !strings.Contains(prov, "NewAPIKeyResource") || !strings.Contains(prov, "NewHostsResource") {
		t.Errorf("removal disturbed neighboring Resources entries:\n%s", prov)
	}
}

// End-to-end annotation parsing, model projection, Go emission and
// reporting. The original public schema stays unchanged across both runs.
func TestGenerateResourceExcludesAPIMetadata(t *testing.T) {
	spec := strings.Replace(readThingResourceFixture(t), "      required: [name]\n      properties:", "      required: [name]\n      properties:\n        migration_metadata:\n          type: object\n          additionalProperties: {}", 1)
	dir := t.TempDir()
	specPath := filepath.Join(dir, "thing.yaml")
	run := func(input string) error {
		if err := os.WriteFile(specPath, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		return runTfgen("generate", "--spec", specPath, "--output-root", dir, "--examples-output-root", filepath.Join(dir, "examples"), "--tests-output-root", filepath.Join(dir, "tests"), "--report", filepath.Join(dir, "report.json"))
	}
	if err := run(spec); err == nil {
		t.Fatal("unconstrained metadata generated without opt-out")
	}
	annotated := strings.Replace(spec, "        artifact_name: thing\n", "        artifact_name: thing\n        exclude_fields: [data.attributes.migration_metadata]\n", 1)
	if err := run(annotated); err != nil {
		t.Fatalf("excluded metadata should generate: %v", err)
	}
	source := mustRead(t, filepath.Join(dir, "resource_datadog_thing.go"))
	for _, unwanted := range []string{"migration_metadata", "MigrationMetadata"} {
		if strings.Contains(source, unwanted) {
			t.Fatalf("excluded field %q leaked into Go", unwanted)
		}
	}
	if !strings.Contains(source, "SetName") || !strings.Contains(source, "GetNameOk") {
		t.Fatal("name mapping lost")
	}
	report := mustRead(t, filepath.Join(dir, "report.json"))
	if !strings.Contains(report, "exclude_fields omitted") {
		t.Fatal("report omitted exclusion diagnostic")
	}
	if err := run(spec); err == nil {
		t.Fatal("second unannotated run silently reused excluded schema")
	}
}

// An excluded parent can contain a union that cannot bind to the SDK. Resource
// projection must run before SDK binding, without changing the shared operations
// a sibling artifact still needs to validate.
func TestResourceExclusionsPrecedeSDKBinding(t *testing.T) {
	for _, parent := range []string{"object", "map"} {
		t.Run(parent, func(t *testing.T) {
			nested := `        migration_metadata:
          type: object
          properties:
            detail:
              type: object
              additionalProperties:
                oneOf:
                  - type: string
                  - type: boolean
`
			if parent == "map" {
				nested = `        migration_metadata:
          type: object
          additionalProperties:
            oneOf:
              - type: string
              - type: boolean
`
			}
			input := strings.Replace(readThingResourceFixture(t), "      required: [name]\n      properties:\n", "      required: [name]\n      properties:\n"+nested, 1)
			input = strings.Replace(input, "        artifact_name: thing\n", "        artifact_name: thing\n        exclude_fields: [data.attributes.migration_metadata]\n", 1)
			dir := t.TempDir()
			specPath := filepath.Join(dir, "thing.yaml")
			if err := os.WriteFile(specPath, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			spec, err := parser.LoadSpec(specPath)
			if err != nil {
				t.Fatal(err)
			}
			var op *model.Operation
			for _, candidate := range spec.Operations {
				if candidate.Tracking != nil && candidate.Tracking.ArtifactKind == model.ArtifactKindResource && candidate.Tracking.ArtifactName == "thing" {
					op = candidate
					break
				}
			}
			if op == nil {
				t.Fatal("thing resource missing")
			}
			beforeCreate := model.CloneSchema(op.ResolvedGroup.Create.RequestSchema)
			beforeRead := model.CloneSchema(op.ResolvedGroup.Read.ResponseSchema)
			for _, want := range []string{"created", "unchanged"} {
				entry, _ := generateResourceArtifact(op, dir, false, nil, nil)
				if string(entry.Status) != want {
					t.Fatalf("want status %s; got %s: %+v", want, entry.Status, entry.Diagnostics)
				}
				matches := 0
				for _, diag := range entry.Diagnostics {
					if strings.Contains(diag.Message, "exclude_fields omitted") {
						matches++
					}
				}
				if matches != 1 {
					t.Fatalf("want exactly one exclusion diagnostic, got %+v", entry.Diagnostics)
				}
			}
			if !reflect.DeepEqual(beforeCreate, op.ResolvedGroup.Create.RequestSchema) || !reflect.DeepEqual(beforeRead, op.ResolvedGroup.Read.ResponseSchema) {
				t.Fatal("projection/binding mutated shared schemas")
			}
			if len(op.Tracking.ExcludeFields) != 1 {
				t.Fatal("original exclusion configuration was consumed")
			}
			source := mustRead(t, filepath.Join(dir, "resource_datadog_thing.go"))
			if strings.Contains(source, "MigrationMetadata") || strings.Contains(source, "migration_metadata") {
				t.Fatal("excluded field leaked into generated resource")
			}
			// Keep the same backing operations, with no exclusion on this sibling.
			sibling := *op
			tracking := *op.Tracking
			tracking.ExcludeFields = nil
			sibling.Tracking = &tracking
			entry, _ := generateResourceArtifact(&sibling, dir, false, nil, nil)
			if string(entry.Status) != "failed" || !strings.Contains(fmt.Sprint(entry.Diagnostics), "unresolved SDK oneOf") {
				t.Fatalf("unexcluded sibling must retain SDK failure: %+v", entry)
			}
		})
	}
}
