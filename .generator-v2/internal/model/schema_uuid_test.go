package model

import "testing"

func TestScalarUUIDCanonicalValidation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		kind         treeKind
		required     bool
		responseOnly bool
		enum         bool
		secret       bool
		defaulted    bool
		plainString  bool
		want         bool
	}{
		{name: "required request", kind: requestTree, required: true, want: true},
		{name: "optional request", kind: requestTree, want: true},
		{name: "required resource", kind: resourceTree, required: true, want: true},
		{name: "optional computed resource", kind: resourceTree, want: true},
		{name: "defaulted resource", kind: resourceTree, defaulted: true, want: true},
		{name: "computed resource", kind: resourceTree, responseOnly: true},
		{name: "response", kind: responseTree},
		{name: "enum", kind: resourceTree, enum: true},
		{name: "write-only secret", kind: resourceTree, secret: true},
		{name: "plain string", kind: resourceTree, plainString: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			field := &Schema{
				Kind: SchemaKindPrimitive, Type: "string", Format: "uuid",
				Provenance: &SchemaProvenance{
					InRequest: !tc.responseOnly, RequestRequired: tc.required, InResponse: true,
				},
			}
			if tc.enum {
				field.Enum = []string{"550e8400-e29b-41d4-a716-446655440003"}
			}
			if tc.secret {
				field.WriteOnlySecret = true
			}
			if tc.defaulted {
				field.HasDefault = true
				field.Default = SchemaDefault{Value: NewStringDefault("550e8400-e29b-41d4-a716-446655440003")}
			}
			if tc.plainString {
				field.Format = ""
			}
			schema := objSchema(map[string]*Schema{"owner_id": field})
			if tc.required {
				schema.Required = []string{"owner_id"}
			}
			var tree *AttributeTree
			var err error
			switch tc.kind {
			case requestTree:
				tree, _, err = BuildRequestTree(schema)
			case responseTree:
				tree, _, err = BuildResponseTree(schema)
			case resourceTree:
				tree, _, err = BuildResourceTree(schema, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			if tree == nil || len(tree.Attributes) != 1 {
				t.Fatalf("expected one attribute, got %#v", tree)
			}
			got := false
			for _, validator := range tree.Attributes[0].Validators {
				got = got || validator.Name == "validators.CanonicalUUIDValidator"
			}
			if got != tc.want {
				t.Fatalf("canonical UUID validator = %v, want %v: %#v", got, tc.want, tree.Attributes[0])
			}
		})
	}
}
