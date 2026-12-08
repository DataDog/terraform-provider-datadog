package model

import (
	"errors"
	"reflect"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// ---------------------------------------------------------------------------
//  Schema construction helpers — keep the table cases readable. Set Enum /
//  Sensitive / Description / Format on the returned node inline where a case
//  needs them.
// ---------------------------------------------------------------------------

func primSchema(typ string) *Schema { return &Schema{Kind: SchemaKindPrimitive, Type: typ} }
func objSchema(props map[string]*Schema) *Schema {
	return &Schema{Kind: SchemaKindObject, Properties: props}
}
func arrSchema(item *Schema) *Schema { return &Schema{Kind: SchemaKindArray, Items: item} }

// defaulted is a primitive string carrying one decoded default; a nil value
// makes it a plain undeclared field. problemDefault is the declared-but-
// unusable counterpart.
func defaulted(value *ScalarDefault) *Schema {
	out := primSchema("string")
	out.HasDefault = value != nil
	out.Default = SchemaDefault{Value: value}
	return out
}

func problemDefault(problem string) *Schema {
	out := primSchema("string")
	out.HasDefault = true
	out.Default = SchemaDefault{Problem: problem}
	return out
}
func mapSchema(val *Schema) *Schema { return &Schema{Kind: SchemaKindMap, Items: val} }
func oneOfSchema(path, name string, variants ...OneOfVariant) *Schema {
	return &Schema{
		Kind: SchemaKindOneOf,
		OneOf: &OneOfSpec{
			Name:     name,
			Path:     path,
			Variants: variants,
		},
	}
}
func primitiveOneOfVariant(name, typ string) OneOfVariant {
	return OneOfVariant{
		TFName:       name,
		GoName:       SdkName(name),
		Schema:       primSchema(typ),
		ValueWrapped: true,
	}
}
func objectOneOfVariant(name string, props map[string]*Schema) OneOfVariant {
	return OneOfVariant{
		TFName: name,
		GoName: SdkName(name),
		Schema: objSchema(props),
	}
}

// richSchema is a response schema exercising one of every shape, including the
// block→attribute switch (cfg is a map<object{settings:object}>). A fresh tree
// is built each call so callers never share mutable state.
func richSchema() *Schema {
	status := primSchema("string")
	status.Enum = []string{"ok", "warn", "alert"}
	return objSchema(map[string]*Schema{
		"id":      primSchema("string"),
		"status":  status,
		"tags":    arrSchema(primSchema("string")),
		"options": objSchema(map[string]*Schema{"notify": primSchema("boolean")}),
		"items":   arrSchema(objSchema(map[string]*Schema{"name": primSchema("string")})),
		"meta":    mapSchema(primSchema("string")),
		"cfg": mapSchema(objSchema(map[string]*Schema{
			"settings": objSchema(map[string]*Schema{"x": primSchema("string")}),
		})),
	})
}

// attrByPath descends the tree (into Children) for the attribute at path, failing
// the spec if it is absent.
func attrByPath(tree *AttributeTree, path string) *Attribute {
	GinkgoHelper()
	var find func(attrs []*Attribute) *Attribute
	find = func(attrs []*Attribute) *Attribute {
		for _, a := range attrs {
			if a.Path == path {
				return a
			}
			if got := find(a.Children); got != nil {
				return got
			}
		}
		return nil
	}
	got := find(tree.Attributes)
	Expect(got).NotTo(BeNil(), "no attribute at path %q", path)
	return got
}

// allAttrs flattens every attribute in the tree, parents before children.
func allAttrs(tree *AttributeTree) []*Attribute {
	var out []*Attribute
	var walk func(attrs []*Attribute)
	walk = func(attrs []*Attribute) {
		for _, a := range attrs {
			out = append(out, a)
			walk(a.Children)
		}
	}
	walk(tree.Attributes)
	return out
}

// pathsOf is the Path of each attribute, in slice order.
func pathsOf(attrs []*Attribute) []string {
	out := make([]string, len(attrs))
	for i, a := range attrs {
		out[i] = a.Path
	}
	return out
}

// ---------------------------------------------------------------------------
//  Path root & overall shape
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree / BuildRequestTree path root and shape", func() {

	It("roots a response object's property paths at response.", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"name": primSchema("string")}))
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Attributes).To(HaveLen(1))
		Expect(tree.Attributes[0].Path).To(Equal("response.name"))
	})

	It("roots the same schema at request. through the other entry point (shared core)", func() {
		tree, _, err := BuildRequestTree(objSchema(map[string]*Schema{"name": primSchema("string")}))
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Attributes).To(HaveLen(1))
		Expect(tree.Attributes[0].Path).To(Equal("request.name"))
	})

	It("explodes a root object's properties into top-level attributes without wrapping the object", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"a": primSchema("string"),
			"b": primSchema("integer"),
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(pathsOf(tree.Attributes)).To(Equal([]string{"response.a", "response.b"}))
		Expect(tree.Attributes[0].TfType).To(Equal("schema.StringAttribute"))
	})

	It("builds a root array-of-object as one attribute at response with [] element children", func() {
		tree, _, err := BuildResponseTree(arrSchema(objSchema(map[string]*Schema{"name": primSchema("string")})))
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Attributes).To(HaveLen(1))
		root := tree.Attributes[0]
		Expect(root.Path).To(Equal("response"))
		Expect(root.TfType).To(Equal("schema.ListNestedAttribute"))
		Expect(root.GoType).To(Equal("types.List"))
		Expect(root.Children).To(HaveLen(1))
		Expect(root.Children[0].Path).To(Equal("response[].name"))
	})

	It("builds a root primitive as one attribute at response", func() {
		tree, _, err := BuildResponseTree(primSchema("boolean"))
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Attributes).To(HaveLen(1))
		Expect(tree.Attributes[0].Path).To(Equal("response"))
		Expect(tree.Attributes[0].TfType).To(Equal("schema.BoolAttribute"))
	})

	It("marks only required, non-nullable response properties as bare SDK values", func() {
		s := objSchema(map[string]*Schema{
			"required_name":     primSchema("string"),
			"required_nullable": {Kind: SchemaKindPrimitive, Type: "string", Nullable: true},
			"optional_name":     primSchema("string"),
		})
		s.Required = []string{"required_name", "required_nullable"}

		tree, _, err := BuildResponseTree(s)
		Expect(err).NotTo(HaveOccurred())
		bare := map[string]bool{}
		for _, attr := range tree.Attributes {
			bare[attr.Path] = attr.SDKBareValue
		}
		Expect(bare).To(Equal(map[string]bool{
			"response.optional_name":     false,
			"response.required_name":     true,
			"response.required_nullable": false,
		}))

		By("leaving request trees guarded, since only response mapping reads it")
		request, _, err := BuildRequestTree(s)
		Expect(err).NotTo(HaveOccurred())
		for _, attr := range request.Attributes {
			Expect(attr.SDKBareValue).To(BeFalse(), attr.Path)
		}
	})

	It("returns an empty tree for a nil schema (no body → no attributes)", func() {
		tree, _, err := BuildResponseTree(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Attributes).To(BeEmpty())
	})
})

// ---------------------------------------------------------------------------
//  Flags, description, defaults
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree flags, description and defaults", func() {

	It("marks every attribute Computed and never Required or Optional (data-source MVP)", func() {
		tree, _, err := BuildResponseTree(richSchema())
		Expect(err).NotTo(HaveOccurred())
		for _, a := range allAttrs(tree) {
			Expect(a.Computed).To(BeTrue(), "attr %s must be Computed", a.Path)
			Expect(a.Required).To(BeFalse(), "attr %s must not be Required", a.Path)
			Expect(a.Optional).To(BeFalse(), "attr %s must not be Optional", a.Path)
		}
	})

	It("copies Sensitive from the schema node", func() {
		secret := primSchema("string")
		secret.Sensitive = true
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"secret": secret,
			"plain":  primSchema("string"),
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.secret").Sensitive).To(BeTrue())
		Expect(attrByPath(tree, "response.plain").Sensitive).To(BeFalse())
	})

	It("copies Description from the schema node", func() {
		thing := primSchema("string")
		thing.Description = "the thing"
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"thing": thing}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.thing").Description).To(Equal("the thing"))
	})

	It("leaves Default nil on every attribute", func() {
		tree, _, err := BuildResponseTree(richSchema())
		Expect(err).NotTo(HaveOccurred())
		for _, a := range allAttrs(tree) {
			Expect(a.Default).To(BeNil(), "attr %s must have a nil Default", a.Path)
		}
	})

	It("maps an int32 integer property to Int64Attribute (format ignored)", func() {
		i32 := primSchema("integer")
		i32.Format = "int32"
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"n": i32}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.n").TfType).To(Equal("schema.Int64Attribute"))
	})
})

// ---------------------------------------------------------------------------
//  Type delegation & composites
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree type delegation and composites", func() {

	It("builds array<string> as a ListAttribute leaf carrying ElementType", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"tags": arrSchema(primSchema("string"))}))
		Expect(err).NotTo(HaveOccurred())
		tags := attrByPath(tree, "response.tags")
		Expect(tags.TfType).To(Equal("schema.ListAttribute"))
		Expect(tags.GoType).To(Equal("types.List"))
		Expect(tags.ElementType).To(Equal("types.StringType"))
		Expect(tags.Children).To(BeEmpty())
	})

	It("builds array<object> as a ListNestedAttribute with [] element children and no ElementType", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"items": arrSchema(objSchema(map[string]*Schema{"name": primSchema("string")})),
		}))
		Expect(err).NotTo(HaveOccurred())
		items := attrByPath(tree, "response.items")
		Expect(items.TfType).To(Equal("schema.ListNestedAttribute"))
		Expect(items.GoType).To(Equal("types.List"))
		Expect(items.ElementType).To(Equal(""))
		Expect(pathsOf(items.Children)).To(Equal([]string{"response.items[].name"}))
	})

	It("builds map<string> as a MapAttribute leaf carrying ElementType", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"labels": mapSchema(primSchema("string"))}))
		Expect(err).NotTo(HaveOccurred())
		labels := attrByPath(tree, "response.labels")
		Expect(labels.TfType).To(Equal("schema.MapAttribute"))
		Expect(labels.GoType).To(Equal("types.Map"))
		Expect(labels.ElementType).To(Equal("types.StringType"))
		Expect(labels.Children).To(BeEmpty())
	})

	DescribeTable("builds recursively typed collections as leaf attributes",
		func(name string, schema *Schema, wantTFType, wantGoType, wantElementType string) {
			tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{name: schema}))
			Expect(err).NotTo(HaveOccurred())
			attr := attrByPath(tree, "response."+name)
			Expect(attr.TfType).To(Equal(wantTFType))
			Expect(attr.GoType).To(Equal(wantGoType))
			Expect(attr.ElementType).To(Equal(wantElementType))
			Expect(attr.Children).To(BeEmpty())
		},
		Entry("array of arrays", "matrix", arrSchema(arrSchema(primSchema("string"))),
			"schema.ListAttribute", "types.List", "types.ListType{ElemType: types.StringType}"),
		Entry("map of arrays", "groups", mapSchema(arrSchema(primSchema("string"))),
			"schema.MapAttribute", "types.Map", "types.ListType{ElemType: types.StringType}"),
		Entry("array of typed maps", "rows", arrSchema(mapSchema(primSchema("string"))),
			"schema.ListAttribute", "types.List", "types.MapType{ElemType: types.StringType}"),
		Entry("deep map-map-list", "providers", mapSchema(mapSchema(arrSchema(primSchema("string")))),
			"schema.MapAttribute", "types.Map", "types.MapType{ElemType: types.ListType{ElemType: types.StringType}}"),
	)

	It("builds map<object> as a MapNestedAttribute with {} value children", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"configs": mapSchema(objSchema(map[string]*Schema{"x": primSchema("string")})),
		}))
		Expect(err).NotTo(HaveOccurred())
		configs := attrByPath(tree, "response.configs")
		Expect(configs.TfType).To(Equal("schema.MapNestedAttribute"))
		Expect(configs.GoType).To(Equal("types.Map"))
		Expect(pathsOf(configs.Children)).To(Equal([]string{"response.configs{}.x"}))
	})

	It("builds a nested object (no map ancestor) as a SingleNestedAttribute with .key children", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"options": objSchema(map[string]*Schema{"notify": primSchema("boolean")}),
		}))
		Expect(err).NotTo(HaveOccurred())
		options := attrByPath(tree, "response.options")
		Expect(options.TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(options.GoType).To(Equal("types.Object"))
		Expect(pathsOf(options.Children)).To(Equal([]string{"response.options.notify"}))
		Expect(options.Children[0].TfType).To(Equal("schema.BoolAttribute"))
	})

	It("surfaces an element-type error for a nested collection ending in unsupported JSON", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"matrix": arrSchema(arrSchema(&Schema{Kind: SchemaKindUnsupported})),
		}))
		Expect(tree).To(BeNil())
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("unsupported"))
	})
})

// ---------------------------------------------------------------------------
//  Nesting-form context switch (block ↔ attribute)
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree nesting-form context switch", func() {

	It("rewrites object and array-of-object fields to attribute form inside a map value", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"cfg": mapSchema(objSchema(map[string]*Schema{
				"settings": objSchema(map[string]*Schema{"x": primSchema("string")}),
				"hist":     arrSchema(objSchema(map[string]*Schema{"y": primSchema("string")})),
			})),
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.cfg{}.settings").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.cfg{}.hist").TfType).To(Equal("schema.ListNestedAttribute"))
		// primitive leaves are identical in both worlds, and the switch propagates deeper
		Expect(attrByPath(tree, "response.cfg{}.settings.x").TfType).To(Equal("schema.StringAttribute"))
	})

	It("keeps nested objects in block form outside any map (object-in-object, object-in-list)", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"outer": objSchema(map[string]*Schema{
				"inner": objSchema(map[string]*Schema{"v": primSchema("string")}),
			}),
			"list": arrSchema(objSchema(map[string]*Schema{
				"elem": objSchema(map[string]*Schema{"w": primSchema("string")}),
			})),
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.outer").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.outer.inner").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.list").TfType).To(Equal("schema.ListNestedAttribute"))
		Expect(attrByPath(tree, "response.list[].elem").TfType).To(Equal("schema.SingleNestedAttribute"))
	})
})

// ---------------------------------------------------------------------------
//  Enums → validators
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree enums to validators", func() {

	It("turns a string enum into a stringvalidator.OneOf validator with Go-quoted args", func() {
		status := primSchema("string")
		status.Enum = []string{"active", "inactive", "pending"}
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"status": status}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.status").Validators).To(Equal([]ValidatorSpec{
			{Name: "stringvalidator.OneOf", Args: []string{`"active"`, `"inactive"`, `"pending"`}},
		}))
	})

	It("adds no validator to a property without an enum", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"name": primSchema("string")}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.name").Validators).To(BeEmpty())
	})

	It("adds no validator to a non-string (integer) enum property", func() {
		level := primSchema("integer")
		level.Enum = []string{"1", "2", "3"}
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"level": level}))
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.level").Validators).To(BeEmpty())
	})
})

// ---------------------------------------------------------------------------
//  Determinism & ordering
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree determinism and ordering", func() {

	It("sorts top-level attributes and all Children ascending by Path", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"zeta":  primSchema("string"),
			"alpha": primSchema("string"),
			"mid": objSchema(map[string]*Schema{
				"z_child": primSchema("string"),
				"a_child": primSchema("string"),
			}),
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(pathsOf(tree.Attributes)).To(Equal([]string{"response.alpha", "response.mid", "response.zeta"}))
		Expect(pathsOf(attrByPath(tree, "response.mid").Children)).To(Equal([]string{"response.mid.a_child", "response.mid.z_child"}))
	})

	It("produces deeply-equal trees across two builds of the same input", func() {
		s := richSchema()
		first, _, err := BuildResponseTree(s)
		Expect(err).NotTo(HaveOccurred())
		second, _, err := BuildResponseTree(s)
		Expect(err).NotTo(HaveOccurred())
		Expect(reflect.DeepEqual(first, second)).To(BeTrue(), "two builds of the same schema must be deeply equal")
	})
})

// ---------------------------------------------------------------------------
//  Defensive guard (kinds the representability gate should have rejected)
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree defensive guard", func() {

	DescribeTable("returns a typed *UnsupportedKindError naming the node when a non-representable kind reaches the builder",
		func(badKind SchemaKind) {
			tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
				"self": {Kind: badKind},
			}))
			Expect(tree).To(BeNil())
			var uke *UnsupportedKindError
			Expect(errors.As(err, &uke)).To(BeTrue(), "expected *UnsupportedKindError, got %T: %v", err, err)
			Expect(uke.Path).To(Equal("response.self"))
			Expect(uke.Kind).To(Equal(badKind))
			// Error() names the path and kind, and flags the broken invariant.
			Expect(uke.Error()).To(SatisfyAll(
				ContainSubstring(`"response.self"`),
				ContainSubstring(string(badKind)),
				ContainSubstring("not representable"),
			))
		},
		Entry("a ref_cycle node", SchemaKindRefCycle),
		Entry("an unsupported node", SchemaKindUnsupported),
	)

	DescribeTable("propagates the guard error with the full nested path to the offending node",
		func(schema *Schema, wantPath string) {
			tree, _, err := BuildResponseTree(schema)
			Expect(tree).To(BeNil())
			var uke *UnsupportedKindError
			Expect(errors.As(err, &uke)).To(BeTrue(), "expected *UnsupportedKindError, got %T: %v", err, err)
			Expect(uke.Path).To(Equal(wantPath))
			Expect(uke.Kind).To(Equal(SchemaKindRefCycle))
		},
		Entry("inside a nested object",
			objSchema(map[string]*Schema{"outer": objSchema(map[string]*Schema{"bad": {Kind: SchemaKindRefCycle}})}),
			"response.outer.bad"),
		Entry("inside an array-of-object element",
			objSchema(map[string]*Schema{"list": arrSchema(objSchema(map[string]*Schema{"bad": {Kind: SchemaKindRefCycle}}))}),
			"response.list[].bad"),
		Entry("inside a map-of-object value",
			objSchema(map[string]*Schema{"m": mapSchema(objSchema(map[string]*Schema{"bad": {Kind: SchemaKindRefCycle}}))}),
			"response.m{}.bad"),
	)

	It("retains a parser-supplied reason when an unsupported node fails one artifact", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"choice": {
				Kind:              SchemaKindUnsupported,
				UnsupportedReason: `parser: oneOf at "response.choice" has colliding variant name "object"`,
			},
		}))
		Expect(tree).To(BeNil())

		var unsupported *UnsupportedKindError
		Expect(errors.As(err, &unsupported)).To(BeTrue())
		Expect(unsupported.Path).To(Equal("response.choice"))
		Expect(unsupported.Kind).To(Equal(SchemaKindUnsupported))
		Expect(unsupported.Reason).To(ContainSubstring("colliding variant name"))
		Expect(err.Error()).To(ContainSubstring(`oneOf at "response.choice"`))
	})

	It("includes an unsupported reason without losing the full attribute path", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"composed": {
				Kind:              SchemaKindUnsupported,
				UnsupportedReason: `allOf property "status" is declared by multiple branches`,
			},
		}))
		Expect(tree).To(BeNil())
		var uke *UnsupportedKindError
		Expect(errors.As(err, &uke)).To(BeTrue(), "expected *UnsupportedKindError, got %T: %v", err, err)
		Expect(uke.Path).To(Equal("response.composed"))
		Expect(uke.Kind).To(Equal(SchemaKindUnsupported))
		Expect(uke.Reason).To(Equal(`allOf property "status" is declared by multiple branches`))
		Expect(uke.Error()).To(Equal(
			`model: cannot build attribute at "response.composed": schema kind "unsupported" is not representable: allOf property "status" is declared by multiple branches`,
		))
	})

	It("names the attribute path once when a map value type cannot be mapped", func() {
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"labels": {
				Kind:  SchemaKindMap,
				Items: &Schema{Kind: SchemaKindUnsupported, UnsupportedReason: "no value type"},
			},
		}))
		Expect(tree).To(BeNil())
		var attrErr *AttributeError
		Expect(errors.As(err, &attrErr)).To(BeTrue(), "expected *AttributeError, got %T: %v", err, err)
		Expect(attrErr.Path).To(Equal("response.labels"))
		Expect(attrErr.ElementPath).To(BeEmpty())
		Expect(err.Error()).To(Equal(
			`model: cannot build attribute at "response.labels": map value kind "unsupported" is not representable: no value type`,
		))
	})

	DescribeTable("names the failing element while retaining the collection attribute path",
		func(schema *Schema, suffix, reason string) {
			tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"labels": schema}))
			Expect(tree).To(BeNil())
			var attrErr *AttributeError
			Expect(errors.As(err, &attrErr)).To(BeTrue())
			Expect(attrErr.Path).To(Equal("response.labels"))
			Expect(attrErr.ElementPath).To(Equal("response.labels" + suffix))
			Expect(err.Error()).To(Equal(`model: cannot build attribute at "response.labels": element at "response.labels` + suffix + `": ` + reason))
			// The mapping failure remains reachable through the complete unwrap chain.
			cause := error(attrErr)
			for errors.Unwrap(cause) != nil {
				cause = errors.Unwrap(cause)
			}
			Expect(cause.Error()).To(Equal("model: " + reason))
		},
		Entry("map of map", mapSchema(mapSchema(&Schema{Kind: SchemaKindUnsupported, UnsupportedReason: "no value type"})), "{}{}",
			`collection element kind "unsupported" has no framework element type: no value type`),
		Entry("list of map", arrSchema(mapSchema(&Schema{Kind: SchemaKindUnsupported})), "[]{}",
			`collection element kind "unsupported" has no framework element type`),
		Entry("map of list", mapSchema(arrSchema(&Schema{Kind: SchemaKindUnsupported})), "{}[]",
			`collection element kind "unsupported" has no framework element type`),
		Entry("deeper mixed collections", arrSchema(mapSchema(arrSchema(mapSchema(&Schema{Kind: SchemaKindUnsupported})))), "[]{}[]{}",
			`collection element kind "unsupported" has no framework element type`),
		Entry("nil nested item", mapSchema(arrSchema(nil)), "{}[]",
			`collection has nil element, no element type to map`),
		Entry("invalid nested primitive", arrSchema(mapSchema(primSchema("decimal"))), "[]{}",
			`primitive element type "decimal" has no framework element type`),
	)

	It("preserves a single-level list diagnostic", func() {
		_, _, err := BuildResponseTree(objSchema(map[string]*Schema{
			"labels": arrSchema(&Schema{Kind: SchemaKindUnsupported, UnsupportedReason: "no value type"}),
		}))
		var attrErr *AttributeError
		Expect(errors.As(err, &attrErr)).To(BeTrue())
		Expect(attrErr.Path).To(Equal("response.labels"))
		Expect(attrErr.ElementPath).To(BeEmpty())
		Expect(err.Error()).To(Equal(`model: cannot build attribute at "response.labels": array element kind "unsupported" is not representable: no value type`))
	})

	It("builds a recursively typed non-object root", func() {
		tree, _, err := BuildResponseTree(arrSchema(arrSchema(primSchema("string"))))
		Expect(err).NotTo(HaveOccurred())
		Expect(tree.Attributes).To(HaveLen(1))
		Expect(tree.Attributes[0].TfType).To(Equal("schema.ListAttribute"))
		Expect(tree.Attributes[0].ElementType).To(Equal("types.ListType{ElemType: types.StringType}"))
	})

	It("builds a well-formed object nested several levels deep without error", func() {
		deep := objSchema(map[string]*Schema{
			"l1": objSchema(map[string]*Schema{
				"l2": objSchema(map[string]*Schema{
					"l3": objSchema(map[string]*Schema{"leaf": primSchema("string")}),
				}),
			}),
		})
		tree, _, err := BuildResponseTree(deep)
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "response.l1.l2.l3.leaf").TfType).To(Equal("schema.StringAttribute"))
	})
})

var _ = Describe("BuildResponseTree retains oneOf envelopes", func() {

	assertRetained := func(
		buildTree func(*Schema) (*AttributeTree, []Diagnostic, error),
		schema *Schema,
		path, tfType string,
		required, computed bool,
		wantPaths ...string,
	) *AttributeTree {
		GinkgoHelper()

		tree, diags, err := buildTree(schema)
		Expect(err).NotTo(HaveOccurred())
		Expect(diags).To(BeEmpty(), "supported oneOf at %q must not emit diagnostics", path)

		envelope := attrByPath(tree, path)
		Expect(envelope.TfType).To(Equal(tfType))
		Expect(envelope.Required).To(Equal(required))
		Expect(envelope.Computed).To(Equal(computed))
		envelopeAttrs := allAttrs(&AttributeTree{Attributes: []*Attribute{envelope}})
		Expect(pathsOf(envelopeAttrs)).To(Equal(wantPaths))
		for _, attr := range envelopeAttrs {
			Expect(attr.Computed).To(Equal(computed), "unexpected Computed flag at %q", attr.Path)
		}
		return tree
	}

	It("retains a root oneOf as an envelope at the response root", func() {
		tree := assertRetained(
			BuildResponseTree,
			oneOfSchema(
				"response",
				"RootChoice",
				primitiveOneOfVariant("boolean", "boolean"),
				primitiveOneOfVariant("string", "string"),
			),
			"response",
			"schema.SingleNestedAttribute",
			false,
			true,
			"response",
			"response.boolean",
			"response.boolean.value",
			"response.string",
			"response.string.value",
		)
		Expect(attrByPath(tree, "response.boolean").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.boolean.value").TfType).To(Equal("schema.BoolAttribute"))
		Expect(attrByPath(tree, "response.string").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.string.value").TfType).To(Equal("schema.StringAttribute"))
	})

	It("retains a oneOf object property as an envelope attribute", func() {
		tree := assertRetained(
			BuildResponseTree,
			objSchema(map[string]*Schema{
				"choice": oneOfSchema(
					"response.choice",
					"Choice",
					objectOneOfVariant("object", map[string]*Schema{"name": primSchema("string")}),
					primitiveOneOfVariant("string", "string"),
				),
			}),
			"response.choice",
			"schema.SingleNestedAttribute",
			false,
			true,
			"response.choice",
			"response.choice.object",
			"response.choice.object.name",
			"response.choice.string",
			"response.choice.string.value",
		)
		Expect(attrByPath(tree, "response.choice.object").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.choice.object.name").TfType).To(Equal("schema.StringAttribute"))
		Expect(attrByPath(tree, "response.choice.string").TfType).To(Equal("schema.SingleNestedAttribute"))
		Expect(attrByPath(tree, "response.choice.string.value").TfType).To(Equal("schema.StringAttribute"))
	})

	It("retains a oneOf nested inside another object", func() {
		assertRetained(
			BuildResponseTree,
			objSchema(map[string]*Schema{
				"container": objSchema(map[string]*Schema{
					"choice": oneOfSchema(
						"response.container.choice",
						"ContainerChoice",
						objectOneOfVariant("enabled", map[string]*Schema{"enabled": primSchema("boolean")}),
						objectOneOfVariant("threshold", map[string]*Schema{"threshold": primSchema("number")}),
					),
				}),
			}),
			"response.container.choice",
			"schema.SingleNestedAttribute",
			false,
			true,
			"response.container.choice",
			"response.container.choice.enabled",
			"response.container.choice.enabled.enabled",
			"response.container.choice.threshold",
			"response.container.choice.threshold.threshold",
		)
	})

	DescribeTable("retains a collection whose element is a oneOf envelope",
		func(collection *Schema, tfType, elementPath string) {
			tree := assertRetained(
				BuildResponseTree,
				objSchema(map[string]*Schema{"choices": collection}),
				"response.choices",
				tfType,
				false,
				true,
				"response.choices",
				elementPath+".boolean",
				elementPath+".boolean.value",
				elementPath+".string",
				elementPath+".string.value",
			)
			variantType := "schema.SingleNestedAttribute"
			if tfType == "schema.MapNestedAttribute" {
				variantType = "schema.SingleNestedAttribute"
			}
			Expect(attrByPath(tree, elementPath+".boolean").TfType).To(Equal(variantType))
			Expect(attrByPath(tree, elementPath+".boolean.value").TfType).To(Equal("schema.BoolAttribute"))
			Expect(attrByPath(tree, elementPath+".string").TfType).To(Equal(variantType))
			Expect(attrByPath(tree, elementPath+".string.value").TfType).To(Equal("schema.StringAttribute"))
		},
		Entry(
			"array element",
			arrSchema(oneOfSchema(
				"response.choices[]",
				"ChoicesItem",
				primitiveOneOfVariant("boolean", "boolean"),
				primitiveOneOfVariant("string", "string"),
			)),
			"schema.ListNestedAttribute",
			"response.choices[]",
		),
		Entry(
			"map value",
			mapSchema(oneOfSchema(
				"response.choices{}",
				"ChoicesValue",
				primitiveOneOfVariant("boolean", "boolean"),
				primitiveOneOfVariant("string", "string"),
			)),
			"schema.MapNestedAttribute",
			"response.choices{}",
		),
	)

	DescribeTable("retains a root collection whose element is a oneOf envelope",
		func(collection *Schema, tfType, elementPath string) {
			assertRetained(
				BuildResponseTree,
				collection,
				"response",
				tfType,
				false,
				true,
				"response",
				elementPath+".boolean",
				elementPath+".boolean.value",
				elementPath+".string",
				elementPath+".string.value",
			)
		},
		Entry(
			"root array",
			arrSchema(oneOfSchema(
				"response[]",
				"RootItem",
				primitiveOneOfVariant("boolean", "boolean"),
				primitiveOneOfVariant("string", "string"),
			)),
			"schema.ListNestedAttribute",
			"response[]",
		),
		Entry(
			"root map",
			mapSchema(oneOfSchema(
				"response{}",
				"RootValue",
				primitiveOneOfVariant("boolean", "boolean"),
				primitiveOneOfVariant("string", "string"),
			)),
			"schema.MapNestedAttribute",
			"response{}",
		),
	)

	It("retains a required request oneOf instead of treating it as computed response state", func() {
		assertRetained(
			BuildRequestTree,
			oneOfSchema(
				"request",
				"RequestChoice",
				primitiveOneOfVariant("boolean", "boolean"),
				primitiveOneOfVariant("string", "string"),
			),
			"request",
			"schema.SingleNestedAttribute",
			true,
			false,
			"request",
			"request.boolean",
			"request.boolean.value",
			"request.string",
			"request.string.value",
		)
	})

	DescribeTable("retains a oneOf nested in a collection element object",
		func(schema *Schema, path, tfType string, wantPaths []string) {
			assertRetained(BuildResponseTree, schema, path, tfType, false, true, wantPaths...)
		},
		Entry(
			"array element object",
			objSchema(map[string]*Schema{
				"containers": arrSchema(objSchema(map[string]*Schema{
					"choice": oneOfSchema(
						"response.containers[].choice",
						"ContainerChoice",
						primitiveOneOfVariant("boolean", "boolean"),
						primitiveOneOfVariant("string", "string"),
					),
				})),
			}),
			"response.containers[].choice",
			"schema.SingleNestedAttribute",
			[]string{
				"response.containers[].choice",
				"response.containers[].choice.boolean",
				"response.containers[].choice.boolean.value",
				"response.containers[].choice.string",
				"response.containers[].choice.string.value",
			},
		),
		Entry(
			"map value object",
			objSchema(map[string]*Schema{
				"containers": mapSchema(objSchema(map[string]*Schema{
					"choice": oneOfSchema(
						"response.containers{}.choice",
						"ContainerChoice",
						primitiveOneOfVariant("boolean", "boolean"),
						primitiveOneOfVariant("string", "string"),
					),
				})),
			}),
			"response.containers{}.choice",
			"schema.SingleNestedAttribute",
			[]string{
				"response.containers{}.choice",
				"response.containers{}.choice.boolean",
				"response.containers{}.choice.boolean.value",
				"response.containers{}.choice.string",
				"response.containers{}.choice.string.value",
			},
		),
	)

	It("retains a recursively nested oneOf inside an object alternative", func() {
		inner := oneOfSchema(
			"response.object.nested",
			"NestedChoice",
			primitiveOneOfVariant("boolean", "boolean"),
			primitiveOneOfVariant("string", "string"),
		)
		outer := oneOfSchema(
			"response",
			"OuterChoice",
			objectOneOfVariant("object", map[string]*Schema{"nested": inner}),
			primitiveOneOfVariant("string", "string"),
		)

		assertRetained(
			BuildResponseTree,
			outer,
			"response",
			"schema.SingleNestedAttribute",
			false,
			true,
			"response",
			"response.object",
			"response.object.nested",
			"response.object.nested.boolean",
			"response.object.nested.boolean.value",
			"response.object.nested.string",
			"response.object.nested.string.value",
			"response.string",
			"response.string.value",
		)
	})
})

// ---------------------------------------------------------------------------
//  Golden full-tree shape — locks the whole conversion in one assertion
// ---------------------------------------------------------------------------

var _ = Describe("BuildResponseTree golden tree", func() {

	It("builds a schema with every shape into exactly the expected attribute tree", func() {
		tree, _, err := BuildResponseTree(richSchema())
		Expect(err).NotTo(HaveOccurred())

		want := &AttributeTree{Attributes: []*Attribute{
			{Path: "response.cfg", OpenAPIName: "cfg", TfType: "schema.MapNestedAttribute", GoType: "types.Map", Computed: true,
				Children: []*Attribute{
					{Path: "response.cfg{}.settings", OpenAPIName: "settings", TfType: "schema.SingleNestedAttribute", GoType: "types.Object", Computed: true,
						Children: []*Attribute{
							{Path: "response.cfg{}.settings.x", OpenAPIName: "x", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true},
						}},
				}},
			{Path: "response.id", OpenAPIName: "id", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true},
			{Path: "response.items", OpenAPIName: "items", TfType: "schema.ListNestedAttribute", GoType: "types.List", Computed: true,
				Children: []*Attribute{
					{Path: "response.items[].name", OpenAPIName: "name", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true},
				}},
			{Path: "response.meta", OpenAPIName: "meta", TfType: "schema.MapAttribute", GoType: "types.Map", ElementType: "types.StringType", Computed: true},
			{Path: "response.options", OpenAPIName: "options", TfType: "schema.SingleNestedAttribute", GoType: "types.Object", Computed: true,
				Children: []*Attribute{
					{Path: "response.options.notify", OpenAPIName: "notify", TfType: "schema.BoolAttribute", GoType: "types.Bool", Computed: true},
				}},
			{Path: "response.status", OpenAPIName: "status", TfType: "schema.StringAttribute", GoType: "types.String", Computed: true, IsEnum: true,
				Validators: []ValidatorSpec{{Name: "stringvalidator.OneOf", Args: []string{`"ok"`, `"warn"`, `"alert"`}}}},
			{Path: "response.tags", OpenAPIName: "tags", TfType: "schema.ListAttribute", GoType: "types.List", ElementType: "types.StringType", Computed: true},
		}}

		Expect(tree).To(Equal(want))
	})
})

// ---------------------------------------------------------------------------
//  BuildResourceTree — presence flags derived from Provenance
// ---------------------------------------------------------------------------

// provSchema is a primitive schema stamped with Provenance, the shape a
// resource schema merge produces and BuildResourceTree consumes.
func provSchema(typ string, p SchemaProvenance) *Schema {
	return &Schema{Kind: SchemaKindPrimitive, Type: typ, Provenance: &p}
}

func writeOnlySchema(schema *Schema, requiredOnCreate, requiredOnUpdate bool) *Schema {
	setTestBoolField(schema, "WriteOnlySecret", true)
	setTestBoolField(schema, "SecretRequiredOnCreate", requiredOnCreate)
	setTestBoolField(schema, "SecretRequiredOnUpdate", requiredOnUpdate)
	return schema
}

var _ = Describe("BuildResourceTree presence flags", func() {
	assertFlags := func(tree *AttributeTree, path string, required, optional, computed bool) {
		GinkgoHelper()
		a := attrByPath(tree, path)
		Expect(a.Required).To(Equal(required), "Required at %q", path)
		Expect(a.Optional).To(Equal(optional), "Optional at %q", path)
		Expect(a.Computed).To(Equal(computed), "Computed at %q", path)
	}

	It("turns a required create default into an omittable known resource value", func() {
		authType := provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true})
		authType.HasDefault = true
		authType.Default = SchemaDefault{Value: NewStringDefault("basic")}
		tree, _, err := BuildResourceTree(&Schema{
			Kind:       SchemaKindObject,
			Required:   []string{"auth_type"},
			Properties: map[string]*Schema{"auth_type": authType},
		}, false)
		Expect(err).NotTo(HaveOccurred())

		got := attrByPath(tree, "resource.auth_type")
		Expect(got.Required).To(BeFalse())
		Expect(got.Optional).To(BeTrue())
		Expect(got.Computed).To(BeTrue())
		Expect(got.Default).To(Equal(&Literal{GoExpr: `"basic"`}))
		Expect(got.PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "stringplanmodifier.UseStateForUnknown"}}))
	})

	It("keeps enum validation and plan modifiers on a defaulted field", func() {
		authType := provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true})
		authType.RefName = "IntegrationAccountAuthType"
		authType.Enum = []string{"basic", "token"}
		authType.HasDefault = true
		authType.Default = SchemaDefault{Value: NewStringDefault("basic")}

		tree, _, err := BuildResourceTree(&Schema{
			Kind:       SchemaKindObject,
			Required:   []string{"auth_type"},
			Properties: map[string]*Schema{"auth_type": authType},
		}, true)
		Expect(err).NotTo(HaveOccurred())

		got := attrByPath(tree, "resource.auth_type")
		Expect(got.Optional).To(BeTrue())
		Expect(got.Computed).To(BeTrue())
		Expect(got.Default).To(Equal(&Literal{GoExpr: `"basic"`}))
		Expect(got.Validators).To(Equal([]ValidatorSpec{{
			Name: "stringvalidator.OneOf", Args: []string{`"basic"`, `"token"`},
		}}))
		Expect(got.PlanModifiers).To(Equal([]PlanModifierSpec{
			{Name: "stringplanmodifier.UseStateForUnknown"},
			{Name: "stringplanmodifier.RequiresReplace"},
		}))
	})

	It("does not expose defaults that are null, response-only, secret, write-only, or compound", func() {
		nullDefault := provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true})
		nullDefault.HasDefault = true
		responseOnly := provSchema("string", SchemaProvenance{InResponse: true})
		responseOnly.HasDefault = true
		responseOnly.Default = SchemaDefault{Value: NewStringDefault("server")}
		sensitive := provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true})
		sensitive.Sensitive = true
		sensitive.HasDefault = true
		sensitive.Default = SchemaDefault{Value: NewStringDefault("redacted")}
		writeOnly := writeOnlySchema(
			provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true}), true, true)
		writeOnly.HasDefault = true
		writeOnly.Default = SchemaDefault{Value: NewStringDefault("redacted")}
		compound := arrSchema(primSchema("string"))
		compound.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}
		compound.HasDefault = true
		compound.Default = SchemaDefault{Value: NewStringDefault("not-a-list")}

		root := objSchema(map[string]*Schema{
			"null_default":  nullDefault,
			"response_only": responseOnly,
			"sensitive":     sensitive,
			"write_only":    writeOnly,
			"compound":      compound,
			"optional":      provSchema("string", SchemaProvenance{InRequest: true}),
		})
		root.Required = []string{"null_default", "sensitive", "write_only", "compound"}
		tree, _, err := BuildResourceTree(root, false)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(tree, "resource.null_default").Required).To(BeTrue())
		Expect(attrByPath(tree, "resource.optional").Optional).To(BeTrue())
		for _, path := range []string{
			"resource.null_default", "resource.response_only", "resource.sensitive",
			"resource.write_only", "resource.compound",
		} {
			Expect(attrByPath(tree, path).Default).To(BeNil(), path)
		}
	})

	It("defaults a nested child without assigning a default to its parent", func() {
		child := provSchema("boolean", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true})
		child.Default = SchemaDefault{Value: NewBoolDefault(false)}
		parent := &Schema{
			Kind:       SchemaKindObject,
			Required:   []string{"enabled"},
			Provenance: &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true},
			Properties: map[string]*Schema{"enabled": child},
		}
		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{"settings": parent}), false)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(tree, "resource.settings").Default).To(BeNil())
		got := attrByPath(tree, "resource.settings.enabled")
		Expect(got.Optional).To(BeTrue())
		Expect(got.Computed).To(BeTrue())
		Expect(got.Default).To(Equal(&Literal{GoExpr: "false"}))
	})

	It("derives all four FR-034a flag combinations from Provenance", func() {
		// required is children()'s own per-key check against the parent's
		// Required list, not something read off each child's Provenance
		// directly — a real merge keeps the two consistent (requiredFromCreate
		// mirrors RequestRequired), so the fixture must too.
		tree, _, err := BuildResourceTree(&Schema{
			Kind:     SchemaKindObject,
			Required: []string{"required_rw", "required_wo"},
			Properties: map[string]*Schema{
				"required_rw": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}),
				"required_wo": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: false}),
				"server_dflt": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}),
				"write_only":  provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: false}),
				"read_only":   provSchema("string", SchemaProvenance{InRequest: false, RequestRequired: false, InResponse: true}),
			},
		}, false)
		Expect(err).NotTo(HaveOccurred())

		assertFlags(tree, "resource.required_rw", true, false, false)
		assertFlags(tree, "resource.required_wo", true, false, false)
		assertFlags(tree, "resource.server_dflt", false, true, true)
		assertFlags(tree, "resource.write_only", false, true, false)
		assertFlags(tree, "resource.read_only", false, false, true)

		By("InResponse mirrors Provenance.InResponse regardless of which flag combination fired — " +
			"rows 1 and 2 both collapse to Required, but only row 1 actually has a response getter")
		Expect(attrByPath(tree, "resource.required_rw").InResponse).To(BeTrue())
		Expect(attrByPath(tree, "resource.required_wo").InResponse).To(BeFalse())
		Expect(attrByPath(tree, "resource.server_dflt").InResponse).To(BeTrue())
		Expect(attrByPath(tree, "resource.write_only").InResponse).To(BeFalse())
		Expect(attrByPath(tree, "resource.read_only").InResponse).To(BeTrue())
	})

	It("carries Schema.RequestRefName through as RequestModelRefName, for an object and for an enum leaf", func() {
		settings := &Schema{
			Kind:           SchemaKindObject,
			RefName:        "SettingsResponse",
			RequestRefName: "SettingsUpdateRequest",
			Provenance:     &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true},
			Properties: map[string]*Schema{
				"enabled": provSchema("boolean", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}),
			},
		}
		priority := provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true})
		priority.RefName = "PriorityResponse"
		priority.RequestRefName = "PriorityCreateRequest"
		priority.Enum = []string{"low", "high"}

		tree, _, err := BuildResourceTree(&Schema{
			Kind:     SchemaKindObject,
			Required: []string{"priority"},
			Properties: map[string]*Schema{
				"settings": settings,
				"priority": priority,
			},
		}, false)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(tree, "resource.settings").RequestModelRefName).To(Equal("SettingsUpdateRequest"))
		Expect(attrByPath(tree, "resource.priority").RequestModelRefName).To(Equal("PriorityCreateRequest"))
	})

	It("never emits Required together with Optional or Computed, and never emits zero flags, anywhere in the tree", func() {
		union := oneOfSchema("resource.choice", "Choice", primitiveOneOfVariant("v", "string"))
		union.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}

		tree, _, err := BuildResourceTree(&Schema{
			Kind:     SchemaKindObject,
			Required: []string{"required_rw", "required_wo"},
			Properties: map[string]*Schema{
				"required_rw": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}),
				"required_wo": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: false}),
				"server_dflt": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}),
				"write_only":  provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: false}),
				"read_only":   provSchema("string", SchemaProvenance{InRequest: false, RequestRequired: false, InResponse: true}),
				"nested": {
					Kind:       SchemaKindObject,
					Provenance: &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true},
					Properties: map[string]*Schema{
						"inner": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}),
					},
				},
				"choice": union,
			},
		}, false)
		Expect(err).NotTo(HaveOccurred())

		for _, a := range allAttrs(tree) {
			flagCount := 0
			for _, set := range []bool{a.Required, a.Optional, a.Computed} {
				if set {
					flagCount++
				}
			}
			Expect(flagCount).NotTo(BeZero(), "attribute %q carries no presence flag at all", a.Path)
			Expect(a.Required && (a.Optional || a.Computed)).To(
				BeFalse(), "attribute %q carries Required together with Optional or Computed", a.Path)
		}
	})

	It("roots paths at \"resource.\" and recurses into nested objects the same as the other trees", func() {
		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{
			"config": {
				Kind:       SchemaKindObject,
				Required:   []string{"name"},
				Provenance: &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true},
				Properties: map[string]*Schema{
					"name": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}),
				},
			},
		}), false)
		Expect(err).NotTo(HaveOccurred())
		assertFlags(tree, "resource.config", false, true, true)
		assertFlags(tree, "resource.config.name", true, false, false)
	})

	It("fails with MissingProvenanceError when a node carries none", func() {
		_, _, err := BuildResourceTree(objSchema(map[string]*Schema{
			"orphan": primSchema("string"),
		}), false)
		Expect(err).To(HaveOccurred())
		var missing *MissingProvenanceError
		Expect(errors.As(err, &missing)).To(BeTrue())
		Expect(missing.Path).To(Equal("resource.orphan"))
	})

	It("never marks a oneOf variant block Required, and carries Computed only when the union is in the response", func() {
		writeOnly := oneOfSchema("resource.choice_write", "WriteChoice", primitiveOneOfVariant("value_a", "string"))
		writeOnly.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: false}

		both := oneOfSchema("resource.choice_both", "BothChoice", primitiveOneOfVariant("value_b", "string"))
		both.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}

		readOnly := oneOfSchema("resource.choice_read", "ReadChoice", primitiveOneOfVariant("value_c", "string"))
		readOnly.Provenance = &SchemaProvenance{InRequest: false, RequestRequired: false, InResponse: true}

		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{
			"choice_write": writeOnly,
			"choice_both":  both,
			"choice_read":  readOnly,
		}), false)
		Expect(err).NotTo(HaveOccurred())

		assertFlags(tree, "resource.choice_write.value_a", false, true, false)
		assertFlags(tree, "resource.choice_both.value_b", false, true, true)
		assertFlags(tree, "resource.choice_read.value_c", false, false, true)

		// The wrapped value inherits the enclosing union's Provenance, since a
		// resource merge never deep-merges oneOf content. Selecting a variant
		// makes its value Required whenever the union itself is
		// request-settable — but never for a purely response-only union,
		// where that would wrongly demand practitioner input for something
		// the practitioner can never configure.
		assertFlags(tree, "resource.choice_write.value_a.value", true, false, false)
		assertFlags(tree, "resource.choice_both.value_b.value", true, false, false)
		assertFlags(tree, "resource.choice_read.value_c.value", false, false, true)
	})

	It("threads the enclosing union's Provenance into an object alternative's own properties too", func() {
		union := oneOfSchema("resource.choice", "Choice",
			objectOneOfVariant("obj", map[string]*Schema{"name": primSchema("string")}),
		)
		union.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}

		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{"choice": union}), false)
		Expect(err).NotTo(HaveOccurred())

		assertFlags(tree, "resource.choice.obj", false, true, true)
		// "name" isn't in the object alternative's own (empty) Required list,
		// so it falls back to the same Optional+Computed pairing as the block.
		assertFlags(tree, "resource.choice.obj.name", false, true, true)
	})

	It("keeps the outer union's Provenance as the fallback through a directly nested oneOf alternative", func() {
		inner := oneOfSchema("resource.choice.nested.value", "InnerChoice", primitiveOneOfVariant("value_x", "string"))
		// inner carries no Provenance of its own, exactly like a resource
		// merge's verbatim clone of nested oneOf content.

		outer := oneOfSchema("resource.choice", "OuterChoice", OneOfVariant{
			TFName:       "nested",
			GoName:       SdkName("nested"),
			Schema:       inner,
			ValueWrapped: true,
		})
		outer.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}

		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{"choice": outer}), false)
		Expect(err).NotTo(HaveOccurred())

		// Every level here — the outer block, the inner union's own wrapped
		// "value" position, and the inner variant block and its own wrapped
		// value — has no Provenance of its own, and must all fall back to
		// the outermost union's, not get clobbered to nil partway down.
		assertFlags(tree, "resource.choice.nested", false, true, true)
		assertFlags(tree, "resource.choice.nested.value", true, false, false)
		assertFlags(tree, "resource.choice.nested.value.value_x", false, true, true)
		assertFlags(tree, "resource.choice.nested.value.value_x.value", true, false, false)
	})
})

// ---------------------------------------------------------------------------
//  BuildResourceTree — plan modifiers
// ---------------------------------------------------------------------------

var _ = Describe("BuildResourceTree plan modifiers", func() {
	It("emits UseStateForUnknown() only on Optional+Computed attributes, typed per GoType", func() {
		schema := objSchema(map[string]*Schema{
			"server_dflt_str":  provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}),
			"server_dflt_bool": {Kind: SchemaKindPrimitive, Type: "boolean", Provenance: &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}},
			"required":         provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}),
			"write_only":       provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: false}),
			"read_only":        provSchema("string", SchemaProvenance{InRequest: false, RequestRequired: false, InResponse: true}),
		})
		// required's presence flags come from this list, not from its own
		// Provenance.RequestRequired directly (see the note on the next test).
		schema.Required = []string{"required"}

		tree, _, err := BuildResourceTree(schema, false)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(tree, "resource.server_dflt_str").PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "stringplanmodifier.UseStateForUnknown"}}))
		Expect(attrByPath(tree, "resource.server_dflt_bool").PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "boolplanmodifier.UseStateForUnknown"}}))

		// required is Required-only, write_only and read_only are never both
		// Optional and Computed: none of the three gets UseStateForUnknown.
		Expect(attrByPath(tree, "resource.required").PlanModifiers).To(BeEmpty())
		Expect(attrByPath(tree, "resource.write_only").PlanModifiers).To(BeEmpty())
		Expect(attrByPath(tree, "resource.read_only").PlanModifiers).To(BeEmpty())
	})

	It("emits RequiresReplace() on every request-settable attribute when the group resolves no Update role, never on Computed-only", func() {
		schema := objSchema(map[string]*Schema{
			"required":    provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: true, InResponse: true}),
			"server_dflt": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}),
			"write_only":  provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: false}),
			"read_only":   provSchema("string", SchemaProvenance{InRequest: false, RequestRequired: false, InResponse: true}),
		})
		schema.Required = []string{"required"}

		tree, _, err := BuildResourceTree(schema, true)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(tree, "resource.required").PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "stringplanmodifier.RequiresReplace"}}))
		// Optional+Computed and request-settable: both modifiers stack, in order.
		Expect(attrByPath(tree, "resource.server_dflt").PlanModifiers).To(Equal([]PlanModifierSpec{
			{Name: "stringplanmodifier.UseStateForUnknown"},
			{Name: "stringplanmodifier.RequiresReplace"},
		}))
		Expect(attrByPath(tree, "resource.write_only").PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "stringplanmodifier.RequiresReplace"}}))
		// Computed-only: no endpoint could reconcile a forced replace anyway.
		Expect(attrByPath(tree, "resource.read_only").PlanModifiers).To(BeEmpty())
	})

	It("omits RequiresReplace() entirely when the group resolves an Update role", func() {
		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{
			"write_only": provSchema("string", SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: false}),
		}), false)
		Expect(err).NotTo(HaveOccurred())
		Expect(attrByPath(tree, "resource.write_only").PlanModifiers).To(BeEmpty())
	})

	It("types the modifier from GoType for list and object attributes too", func() {
		tags := &Schema{
			Kind:       SchemaKindArray,
			Items:      primSchema("string"),
			Provenance: &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true},
		}
		union := oneOfSchema("resource.choice", "Choice", primitiveOneOfVariant("v", "string"))
		union.Provenance = &SchemaProvenance{InRequest: true, RequestRequired: false, InResponse: true}

		tree, _, err := BuildResourceTree(objSchema(map[string]*Schema{
			"tags":   tags,
			"choice": union,
		}), false)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(tree, "resource.tags").PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "listplanmodifier.UseStateForUnknown"}}))
		// The oneOf envelope's own GoType is always types.Object.
		Expect(attrByPath(tree, "resource.choice").PlanModifiers).To(Equal(
			[]PlanModifierSpec{{Name: "objectplanmodifier.UseStateForUnknown"}}))
	})
})

// ---------------------------------------------------------------------------
//  BuildResourceTree — write-only metadata and containment (T153 red tests)
// ---------------------------------------------------------------------------

var _ = Describe("BuildResourceTree write-only metadata", func() {
	DescribeTable("carries selector metadata and the original SDK property identity without expanding companions",
		func(schema *Schema, openAPIName, wantPath string, requiredOnCreate, requiredOnUpdate bool) {
			schema.Provenance = &SchemaProvenance{
				InRequest:       true,
				RequestRequired: requiredOnCreate,
				InResponse:      false,
			}
			writeOnlySchema(schema, requiredOnCreate, requiredOnUpdate)
			root := objSchema(map[string]*Schema{openAPIName: schema})
			if requiredOnCreate {
				root.Required = []string{openAPIName}
			}

			tree, _, err := BuildResourceTree(root, false)
			Expect(err).NotTo(HaveOccurred())
			attribute := attrByPath(tree, wantPath)
			Expect(attribute.OpenAPIName).To(Equal(openAPIName))
			Expect(testBoolField(attribute, "WriteOnlySecret")).To(BeTrue())
			Expect(testBoolField(attribute, "SecretRequiredOnCreate")).To(Equal(requiredOnCreate))
			Expect(testBoolField(attribute, "SecretRequiredOnUpdate")).To(Equal(requiredOnUpdate))
			Expect(pathsOf(allAttrs(tree))).NotTo(ContainElement(wantPath + "_wo"))
			Expect(pathsOf(allAttrs(tree))).NotTo(ContainElement(wantPath + "_wo_version"))
		},
		Entry("required root string", primSchema("string"), "apiToken", "resource.api_token", true, false),
		Entry("optional root string required by Update", primSchema("string"), "password", "resource.password", false, true),
		Entry("non-string marker retained for the emitter support decision", primSchema("boolean"), "enabledSecret", "resource.enabled_secret", false, false),
		Entry("collection marker retained for the emitter support decision", arrSchema(primSchema("string")), "secretItems", "resource.secret_items", false, false),
	)

	It("never turns normalized response/data-source writeOnly metadata into a Terraform write-only attribute", func() {
		responseSecret := writeOnlySchema(primSchema("string"), false, false)
		responseSecret.Sensitive = true
		tree, _, err := BuildResponseTree(objSchema(map[string]*Schema{"password": responseSecret}))
		Expect(err).NotTo(HaveOccurred())

		attribute := attrByPath(tree, "response.password")
		Expect(testBoolField(attribute, "WriteOnlySecret")).To(BeFalse())
		Expect(attribute.Sensitive).To(BeTrue(), "response-side sensitivity remains ordinary display redaction")
	})

	DescribeTable("makes every request-settable nested ancestor configuration-owned while preserving readable siblings",
		func(buildRoot func() *Schema, ancestorPaths []string, readablePath string) {
			root := buildRoot()
			tree, _, err := BuildResourceTree(root, false)
			Expect(err).NotTo(HaveOccurred())

			for _, path := range ancestorPaths {
				attribute := attrByPath(tree, path)
				Expect(attribute.Computed).To(BeFalse(), "Computed at %q", path)
				Expect(attribute.PreserveConfiguredPresence).To(Equal(attribute.Optional && attribute.InResponse),
					"response mapping presence guard at %q", path)
				Expect(attribute.PlanModifiers).NotTo(ContainElement(
					PlanModifierSpec{Name: PlanModifierPackage(attribute.GoType) + ".UseStateForUnknown"}),
					"UseStateForUnknown at %q", path)
			}
			readable := attrByPath(tree, readablePath)
			Expect(readable.Optional).To(BeTrue())
			Expect(readable.Computed).To(BeTrue())
			Expect(readable.PlanModifiers).To(ContainElement(
				PlanModifierSpec{Name: PlanModifierPackage(readable.GoType) + ".UseStateForUnknown"}))
		},
		Entry("one-level nested object",
			func() *Schema {
				password := provSchema("string", SchemaProvenance{InRequest: true, InResponse: false})
				writeOnlySchema(password, false, false)
				authentication := objSchema(map[string]*Schema{
					"password": password,
					"username": provSchema("string", SchemaProvenance{InRequest: true, InResponse: true}),
				})
				authentication.Provenance = &SchemaProvenance{InRequest: true, InResponse: true}
				return objSchema(map[string]*Schema{"authentication": authentication})
			},
			[]string{"resource.authentication"},
			"resource.authentication.username",
		),
		Entry("recursive object path through a oneOf variant",
			func() *Schema {
				password := writeOnlySchema(primSchema("string"), true, true)
				credentials := objSchema(map[string]*Schema{
					"password": password,
					"username": primSchema("string"),
				})
				credentials.Required = []string{"password"}
				basic := objectOneOfVariant("basic", map[string]*Schema{"credentials": credentials})
				basic.Schema.Required = []string{"credentials"}
				method := oneOfSchema("resource.authentication.method", "AuthenticationMethod", basic)
				method.Provenance = &SchemaProvenance{InRequest: true, InResponse: true}
				authentication := objSchema(map[string]*Schema{"method": method})
				authentication.Required = []string{"method"}
				authentication.Provenance = &SchemaProvenance{InRequest: true, InResponse: true}
				return objSchema(map[string]*Schema{"authentication": authentication})
			},
			[]string{
				"resource.authentication",
				"resource.authentication.method",
				"resource.authentication.method.basic",
				"resource.authentication.method.basic.credentials",
			},
			"resource.authentication.method.basic.credentials.username",
		),
	)
})
