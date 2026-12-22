package model

import (
	"reflect"
	"strings"
	"testing"
)

const migrationMetadataPath = "data.attributes.migration_metadata"

func exclusionResourceOp() *Operation {
	op := incidentTypeResourceOp()
	body := func(metadata *Schema) *Schema {
		attrs := objSchema(map[string]*Schema{"name": primSchema("string")})
		if metadata != nil {
			attrs.Properties["migration_metadata"] = metadata
		}
		return objSchema(map[string]*Schema{"data": objSchema(map[string]*Schema{"attributes": attrs})})
	}
	op.RequestSchema = body(&Schema{Kind: SchemaKindMap, Items: &Schema{Kind: SchemaKindUnsupported, UnsupportedReason: "unconstrained values"}})
	op.ResolvedGroup.Read.ResponseSchema = body(&Schema{Kind: SchemaKindUnsupported, UnsupportedReason: "no declared type"})
	op.ResponseSchema = op.ResolvedGroup.Read.ResponseSchema
	op.ResolvedGroup.Update.RequestSchema = body(nil)
	op.ResolvedGroup.Update.ResponseSchema = op.ResponseSchema
	return op
}

func exclusionAttrs(root *Schema) *Schema { return root.Properties["data"].Properties["attributes"] }

func TestResourceFieldExclusionsBeforeMerge(t *testing.T) {
	op := exclusionResourceOp()
	if _, err := BuildArtifact(op); err == nil || !strings.Contains(err.Error(), `kind "map" vs "unsupported"`) {
		t.Fatalf("unannotated mismatch must fail, got %v", err)
	}
	beforeCreate, beforeRead := CloneSchema(op.RequestSchema), CloneSchema(op.ResponseSchema)
	op.Tracking.ExcludeFields = []string{migrationMetadataPath}
	first, err := BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildArtifact(op)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated generation differs: %v", err)
	}
	if !reflect.DeepEqual(op.RequestSchema, beforeCreate) || !reflect.DeepEqual(op.ResponseSchema, beforeRead) {
		t.Fatal("field exclusion mutated shared schemas")
	}
	if got := first.Lifecycle.Create.RequestAttributesSchema.Properties["migration_metadata"]; got != nil {
		t.Fatal("excluded field leaked into request binding")
	}
	if first.Lifecycle.Create.RequestAttributesSchema.Properties["name"] == nil {
		t.Fatal("unrelated name input lost")
	}
	if len(first.Diagnostics) != 1 || !strings.Contains(first.Diagnostics[0].Message, "create request, create response, read response, update response") {
		t.Fatalf("want explicit diagnostic covering matched roles, got %+v", first.Diagnostics)
	}
	// A sibling with no exclusion still sees the original mismatch.
	sibling := *op
	tracking := *op.Tracking
	tracking.ExcludeFields = nil
	sibling.Tracking = &tracking
	if _, err := BuildArtifact(&sibling); err == nil {
		t.Fatal("sibling artifact silently inherited exclusions")
	}
}

func TestResourceFieldExclusionGuards(t *testing.T) {
	cases := []struct {
		name, path, want string
		mutate           func(*Operation)
	}{
		{name: "typo", path: "data.attributes.migration_metdata", want: "does not match"},
		{name: "envelope", path: "data.attributes", want: "must start"},
		{name: "wildcard", path: "data.attributes.*", want: "must start"},
		{name: "array index", path: "data.attributes.rules[0].metadata", want: "must start"},
		{name: "required create", path: migrationMetadataPath, want: "required request", mutate: func(op *Operation) { exclusionAttrs(op.RequestSchema).Required = []string{"migration_metadata"} }},
		{name: "required update", path: "data.attributes.name", want: "required request", mutate: func(op *Operation) { exclusionAttrs(op.ResolvedGroup.Update.RequestSchema).Required = []string{"name"} }},
		{name: "SDK default", path: migrationMetadataPath, want: "defaulted request", mutate: func(op *Operation) {
			exclusionAttrs(op.RequestSchema).Properties["migration_metadata"].HasDefault = true
		}},
		{name: "identity", path: migrationMetadataPath, want: "resource identity", mutate: func(op *Operation) { op.Tracking.IdStrategy = IdStrategy(migrationMetadataPath) }},
		{name: "duplicate", path: migrationMetadataPath, want: "overlapping", mutate: func(op *Operation) {
			op.Tracking.ExcludeFields = append(op.Tracking.ExcludeFields, migrationMetadataPath)
		}},
		{name: "overlap", path: migrationMetadataPath, want: "overlapping", mutate: func(op *Operation) {
			op.Tracking.ExcludeFields = append(op.Tracking.ExcludeFields, migrationMetadataPath+".value")
		}},
		{name: "map traversal", path: migrationMetadataPath + ".value", want: "cannot traverse map"},
		{name: "array traversal", path: migrationMetadataPath + ".value", want: "cannot traverse array", mutate: func(op *Operation) {
			exclusionAttrs(op.RequestSchema).Properties["migration_metadata"].Kind = SchemaKindArray
		}},
		{name: "union traversal", path: migrationMetadataPath + ".value", want: "cannot traverse one_of", mutate: func(op *Operation) {
			exclusionAttrs(op.RequestSchema).Properties["migration_metadata"].Kind = SchemaKindOneOf
		}},
		{name: "union target", path: migrationMetadataPath, want: "cannot exclude a union", mutate: func(op *Operation) {
			exclusionAttrs(op.RequestSchema).Properties["migration_metadata"].Kind = SchemaKindOneOf
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op := exclusionResourceOp()
			op.Tracking.ExcludeFields = []string{tc.path}
			if tc.mutate != nil {
				tc.mutate(op)
			}
			before := CloneSchema(op.RequestSchema)
			_, err := BuildArtifact(op)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			if !reflect.DeepEqual(before, op.RequestSchema) {
				t.Fatal("failed exclusion mutated original")
			}
		})
	}
}

func TestResourceFieldExclusionNestedAndResponseOnly(t *testing.T) {
	op := exclusionResourceOp()
	// Exclude a response-only, required server field. Request requiredness, not
	// response requiredness, decides whether omission is safe for constructors.
	delete(exclusionAttrs(op.RequestSchema).Properties, "migration_metadata")
	attrs := exclusionAttrs(op.ResponseSchema)
	attrs.Properties["migration_metadata"] = objSchema(map[string]*Schema{"label": primSchema("string"), "extra": {Kind: SchemaKindUnsupported}})
	attrs.Properties["migration_metadata"].Required = []string{"extra"}
	op.Tracking.ExcludeFields = []string{migrationMetadataPath + ".extra"}
	artifact, err := BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifact.Diagnostics) != 1 {
		t.Fatalf("missing exclusion diagnostic: %+v", artifact.Diagnostics)
	}
	original := attrs.Properties["migration_metadata"]
	if len(original.Required) != 1 || original.Properties["extra"] == nil {
		t.Fatal("response required list or properties mutated")
	}
}

func TestResourceFieldExclusionNoop(t *testing.T) {
	op := incidentTypeResourceOp()
	got, diags, err := ExcludeResourceFields(op)
	if err != nil || got != op || len(diags) != 0 {
		t.Fatalf("unannotated operations should be untouched: %v", err)
	}
	op.Tracking.ArtifactKind = ArtifactKindDataSource
	op.Tracking.ExcludeFields = []string{migrationMetadataPath}
	if _, err := BuildArtifact(op); err == nil || !strings.Contains(err.Error(), "only supported on resources") {
		t.Fatalf("data-source exclusion accepted: %v", err)
	}
}

func TestPreparedResourceExclusionsAreConsumedOnce(t *testing.T) {
	op := exclusionResourceOp()
	op.Tracking.ExcludeFields = []string{migrationMetadataPath}
	prepared, diags, err := ExcludeResourceFields(op)
	if err != nil || len(diags) != 1 {
		t.Fatalf("prepare exclusions: %v; %+v", err, diags)
	}
	if prepared.Tracking == op.Tracking || len(prepared.Tracking.ExcludeFields) != 0 || len(op.Tracking.ExcludeFields) != 1 {
		t.Fatal("preparation must consume only its private exclusion list")
	}
	again, againDiags, err := ExcludeResourceFields(prepared)
	if err != nil || again != prepared || len(againDiags) != 0 {
		t.Fatalf("second preparation must be a no-op: %v", err)
	}
	artifact, err := BuildArtifact(prepared)
	if err != nil {
		t.Fatalf("building prepared resource reapplied exclusions: %v", err)
	}
	if len(artifact.Diagnostics) != 0 {
		t.Fatalf("prepared resource repeated exclusion diagnostic: %+v", artifact.Diagnostics)
	}
}

func TestResourceExclusionsRejectUnpreparedInvalidOperations(t *testing.T) {
	if _, _, err := ExcludeResourceFields(nil); err == nil {
		t.Fatal("nil operation accepted")
	}
	op := exclusionResourceOp()
	op.Tracking.ExcludeFields = []string{migrationMetadataPath}
	op.ResolvedGroup = nil
	if _, _, err := ExcludeResourceFields(op); err == nil {
		t.Fatal("missing CRUD roles accepted")
	}
}
