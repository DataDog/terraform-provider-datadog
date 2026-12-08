package model

import (
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func uniqueArrSchema(item *Schema) *Schema {
	return &Schema{Kind: SchemaKindArray, Items: item, UniqueItems: true}
}

func formattedSchema(typ, format string) *Schema {
	return &Schema{Kind: SchemaKindPrimitive, Type: typ, Format: format}
}

var _ = Describe("formatted, enum and set collections", func() {
	DescribeTable("a uniqueItems array maps to a set unless its element is an object or a union",
		func(s *Schema, wantTf, wantGo string) {
			tf, goType, err := FrameworkType(s)
			Expect(err).NotTo(HaveOccurred())
			Expect(tf).To(Equal(wantTf))
			Expect(goType).To(Equal(wantGo))
		},
		Entry("unique primitive elements become SetAttribute / types.Set",
			uniqueArrSchema(primSchema("string")), "schema.SetAttribute", "types.Set"),
		Entry("unique array elements become SetAttribute / types.Set",
			uniqueArrSchema(arrSchema(primSchema("string"))), "schema.SetAttribute", "types.Set"),
		Entry("unique object elements stay ListNestedAttribute",
			uniqueArrSchema(&Schema{Kind: SchemaKindObject}), "schema.ListNestedAttribute", "types.List"),
		Entry("a plain array stays ListAttribute",
			arrSchema(primSchema("integer")), "schema.ListAttribute", "types.List"),
	)

	It("spells a nested unique array as a SetType element", func() {
		elem, err := ElementType(uniqueArrSchema(primSchema("integer")))
		Expect(err).NotTo(HaveOccurred())
		Expect(elem).To(Equal("types.SetType{ElemType: types.Int64Type}"))
	})

	DescribeTable("accepts every element format the SDK maps to a convertible Go type",
		func(typ, format string) {
			attr, err := (&treeBuilder{kind: responseTree}).attribute(arrSchema(formattedSchema(typ, format)), "ids", false)
			Expect(err).NotTo(HaveOccurred())
			Expect(attr.ElementFormat).To(Equal(format))
		},
		Entry("int32", "integer", "int32"),
		Entry("int64", "integer", "int64"),
		Entry("unformatted integer", "integer", ""),
		Entry("float", "number", "float"),
		Entry("double", "number", "double"),
		Entry("date-time", "string", "date-time"),
		Entry("uuid", "string", "uuid"),
		Entry("email (a plain Go string in the SDK)", "string", "email"),
		Entry("unformatted string", "string", ""),
	)

	DescribeTable("fails an element format without a conversion, naming the format and the element path",
		func(s *Schema, wantPath, wantFormat string) {
			_, err := (&treeBuilder{kind: responseTree}).attribute(s, "ids", false)
			Expect(err).To(HaveOccurred())
			var attrErr *AttributeError
			Expect(errors.As(err, &attrErr)).To(BeTrue())
			Expect(attrErr.Path).To(Equal("ids"))
			Expect(attrErr.ElementPath).To(Equal(wantPath))
			Expect(err.Error()).To(ContainSubstring(`format "` + wantFormat + `"`))
		},
		Entry("a date string", arrSchema(formattedSchema("string", "date")), "", "date"),
		Entry("a binary string", arrSchema(formattedSchema("string", "binary")), "", "binary"),
		Entry("an int8 integer", mapSchema(formattedSchema("integer", "int8")), "", "int8"),
		Entry("a boolean format", arrSchema(formattedSchema("boolean", "flag")), "", "flag"),
		Entry("a uuid inside a map of lists", mapSchema(arrSchema(formattedSchema("string", "uuid"))), "ids{}[]", "uuid"),
	)

	It("rejects int32 and float inside a nested collection on a configurable resource attribute", func() {
		for _, format := range []struct{ typ, fmt string }{{"integer", "int32"}, {"number", "float"}} {
			s := arrSchema(arrSchema(formattedSchema(format.typ, format.fmt)))
			s.Provenance = &SchemaProvenance{InRequest: true, InResponse: true}
			_, err := (&treeBuilder{kind: resourceTree}).attribute(s, "ids", true)
			Expect(err).To(HaveOccurred(), format.fmt)
			var attrErr *AttributeError
			Expect(errors.As(err, &attrErr)).To(BeTrue())
			Expect(attrErr.ElementPath).To(Equal("ids[][]"))
			Expect(err.Error()).To(ContainSubstring(`format "` + format.fmt + `"`))
		}
	})

	It("keeps identity, int32 and float formats inside a nested collection on data sources and response-only attributes", func() {
		for _, s := range []*Schema{
			arrSchema(arrSchema(formattedSchema("integer", "int64"))),
			arrSchema(arrSchema(formattedSchema("integer", "int32"))),
			arrSchema(arrSchema(formattedSchema("number", "float"))),
		} {
			dsAttr, err := (&treeBuilder{kind: responseTree}).attribute(s, "ids", false)
			Expect(err).NotTo(HaveOccurred())
			Expect(dsAttr.ElementType).NotTo(BeEmpty())

			ro := CloneSchema(s)
			ro.ReadOnly = true
			ro.Provenance = &SchemaProvenance{InResponse: true}
			roAttr, err := (&treeBuilder{kind: resourceTree}).attribute(ro, "ids", false)
			Expect(err).NotTo(HaveOccurred())
			Expect(roAttr.ElementType).NotTo(BeEmpty())
		}
	})

	It("rejects an enum nested two collections deep and a non-string enum element", func() {
		_, err := (&treeBuilder{kind: responseTree}).attribute(arrSchema(arrSchema(&Schema{Kind: SchemaKindPrimitive, Type: "string", Enum: []string{"a"}})), "ids", false)
		Expect(err).To(MatchError(ContainSubstring("enum element inside a nested collection")))
		_, err = (&treeBuilder{kind: responseTree}).attribute(arrSchema(&Schema{Kind: SchemaKindPrimitive, Type: "integer", Enum: []string{"1"}}), "ids", false)
		Expect(err).To(MatchError(ContainSubstring(`enum of type "integer"`)))
	})

	It("adds a per-element enum validator matching the container", func() {
		enum := &Schema{Kind: SchemaKindPrimitive, Type: "string", RefName: "Operation", RequestRefName: "Operation", Enum: []string{"read", "write"}}
		list, err := (&treeBuilder{kind: responseTree}).attribute(arrSchema(enum), "ops", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(list.ElementIsEnum).To(BeTrue())
		Expect(list.ElementRequestRefName).To(Equal("Operation"))
		Expect(list.Validators).To(Equal([]ValidatorSpec{{Name: "listvalidator.ValueStringsAre", Args: []string{`stringvalidator.OneOf("read", "write")`}}}))

		set, err := (&treeBuilder{kind: responseTree}).attribute(uniqueArrSchema(enum), "ops", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(set.Validators[0].Name).To(Equal("setvalidator.ValueStringsAre"))

		m, err := (&treeBuilder{kind: responseTree}).attribute(mapSchema(enum), "ops", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Validators[0].Name).To(Equal("mapvalidator.ValueStringsAre"))
	})

	DescribeTable("adds a per-element format validator to a configurable list, set and map",
		func(typ, format, method, validator string) {
			for _, c := range []struct {
				schema *Schema
				pkg    string
			}{
				{arrSchema(formattedSchema(typ, format)), "listvalidator"},
				{uniqueArrSchema(formattedSchema(typ, format)), "setvalidator"},
				{mapSchema(formattedSchema(typ, format)), "mapvalidator"},
			} {
				c.schema.Provenance = &SchemaProvenance{InRequest: true, InResponse: true}
				attr, err := (&treeBuilder{kind: resourceTree}).attribute(c.schema, "values", true)
				Expect(err).NotTo(HaveOccurred(), c.pkg)
				Expect(attr.Validators).To(Equal([]ValidatorSpec{{Name: c.pkg + "." + method, Args: []string{validator}}}), c.pkg)
			}
		},
		Entry("int32 elements are range-checked so a cast cannot wrap",
			"integer", "int32", "ValueInt64sAre", "validators.Int32RangeValidator()"),
		Entry("float elements must round-trip through float32",
			"number", "float", "ValueFloat64sAre", "validators.Float32RoundTripValidator()"),
		Entry("uuid elements must be canonical",
			"string", "uuid", "ValueStringsAre", "validators.CanonicalUUIDValidator()"),
		Entry("date-time elements must be canonical UTC",
			"string", "date-time", "ValueStringsAre", "validators.CanonicalRFC3339Validator()"),
	)

	It("adds no format validator to identity formats, response-only attributes or data sources", func() {
		for _, s := range []*Schema{
			arrSchema(formattedSchema("integer", "int64")),
			arrSchema(formattedSchema("number", "double")),
			arrSchema(formattedSchema("string", "email")),
		} {
			s.Provenance = &SchemaProvenance{InRequest: true, InResponse: true}
			attr, err := (&treeBuilder{kind: resourceTree}).attribute(s, "values", true)
			Expect(err).NotTo(HaveOccurred())
			Expect(attr.Validators).To(BeEmpty(), s.Items.Format)
		}

		ro := arrSchema(formattedSchema("integer", "int32"))
		ro.ReadOnly = true
		ro.Provenance = &SchemaProvenance{InResponse: true}
		attr, err := (&treeBuilder{kind: resourceTree}).attribute(ro, "values", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(attr.Validators).To(BeEmpty())

		attr, err = (&treeBuilder{kind: responseTree}).attribute(arrSchema(formattedSchema("integer", "int32")), "values", false)
		Expect(err).NotTo(HaveOccurred())
		Expect(attr.Validators).To(BeEmpty())
	})

	Describe("merging uniqueItems across the create, update and read bodies", func() {
		group := func(createUnique, updateUnique, readUnique bool) *ResolvedGroup {
			ids := func(unique bool) *Schema {
				return &Schema{Kind: SchemaKindArray, Items: formattedSchema("integer", "int64"), UniqueItems: unique}
			}
			return &ResolvedGroup{
				Create: &Operation{OperationId: "CreateThing", RequestSchema: jsonAPIBody("ThingCreateRequest", map[string]*Schema{"ids": ids(createUnique)}, nil)},
				Update: &Operation{OperationId: "UpdateThing", RequestSchema: jsonAPIBody("ThingUpdateRequest", map[string]*Schema{"ids": ids(updateUnique)}, nil)},
				Read:   &Operation{OperationId: "GetThing", ResponseSchema: jsonAPIBody("ThingResponse", map[string]*Schema{"ids": ids(readUnique)}, nil)},
			}
		}

		It("keeps a set when every body declares it", func() {
			merged, diags, err := MergeResourceSchema(group(true, true, true))
			Expect(err).NotTo(HaveOccurred())
			Expect(attributesOf(merged)["ids"].UniqueItems).To(BeTrue())
			for _, d := range diags {
				Expect(d.Message).NotTo(ContainSubstring("uniqueItems"))
			}
		})

		It("falls back to a list with an info diagnostic when the bodies disagree", func() {
			merged, diags, err := MergeResourceSchema(group(true, true, false))
			Expect(err).NotTo(HaveOccurred())
			Expect(attributesOf(merged)["ids"].UniqueItems).To(BeFalse())
			Expect(diags).To(ContainElement(SatisfyAll(
				HaveField("Severity", SeverityInfo),
				HaveField("Message", ContainSubstring("disagree on uniqueItems")),
			)))
		})

		It("does not emit a uniqueItems diagnostic when object or union arrays disagree", func() {
			objGroup := func() *ResolvedGroup {
				arr := func(unique bool) *Schema {
					return &Schema{
						Kind:        SchemaKindArray,
						UniqueItems: unique,
						Items: &Schema{
							Kind:       SchemaKindObject,
							Properties: map[string]*Schema{"name": {Kind: SchemaKindPrimitive, Type: "string"}},
						},
					}
				}
				return &ResolvedGroup{
					Create: &Operation{OperationId: "CreateThing", RequestSchema: jsonAPIBody("ThingCreateRequest", map[string]*Schema{"items": arr(true)}, nil)},
					Update: &Operation{OperationId: "UpdateThing", RequestSchema: jsonAPIBody("ThingUpdateRequest", map[string]*Schema{"items": arr(true)}, nil)},
					Read:   &Operation{OperationId: "GetThing", ResponseSchema: jsonAPIBody("ThingResponse", map[string]*Schema{"items": arr(false)}, nil)},
				}
			}
			merged, diags, err := MergeResourceSchema(objGroup())
			Expect(err).NotTo(HaveOccurred())
			Expect(attributesOf(merged)["items"].UniqueItems).To(BeFalse())
			for _, d := range diags {
				Expect(d.Message).NotTo(ContainSubstring("uniqueItems"))
			}
		})
	})
})
