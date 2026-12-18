package model

import (
	"errors"
	"fmt"
)

// FrameworkType maps a schema node to its framework type strings: tfType is the
// schema.* symbol (e.g. schema.StringAttribute), goType the types.* value (e.g.
// types.String). Objects map to nested attributes, never to block syntax. A
// oneOf node has no entry — its shape depends on where the union sits — but a
// collection of unions does, nesting the variants like an object's properties.
func FrameworkType(s *Schema) (tfType, goType string, err error) {
	switch s.Kind {
	case SchemaKindPrimitive:
		return primitiveFrameworkType(s)

	case SchemaKindObject:
		return "schema.SingleNestedAttribute", "types.Object", nil

	case SchemaKindArray:
		if s.Items == nil {
			return "", "", fmt.Errorf("model: array schema has nil items, no element type to map")
		}
		switch s.Items.Kind {
		case SchemaKindPrimitive, SchemaKindArray, SchemaKindMap:
			// uniqueItems makes a primitive-terminal array an unordered set.
			if s.UniqueItems {
				return "schema.SetAttribute", "types.Set", nil
			}
			return "schema.ListAttribute", "types.List", nil
		case SchemaKindObject, SchemaKindOneOf:
			// Union envelopes still use the ordered list mapper.
			if s.UniqueItems && s.Items.Kind == SchemaKindObject {
				return "schema.SetNestedAttribute", "types.Set", nil
			}
			return "schema.ListNestedAttribute", "types.List", nil
		default:
			return "", "", fmt.Errorf("model: array element kind %q is not representable%s", s.Items.Kind, reasonText(s.Items.UnsupportedReason))
		}

	case SchemaKindMap:
		if s.Items == nil {
			return "", "", fmt.Errorf("model: map schema has nil value, no value type to map")
		}
		switch s.Items.Kind {
		case SchemaKindPrimitive, SchemaKindArray, SchemaKindMap:
			return "schema.MapAttribute", "types.Map", nil
		case SchemaKindObject, SchemaKindOneOf:
			return "schema.MapNestedAttribute", "types.Map", nil
		default:
			return "", "", fmt.Errorf("model: map value kind %q is not representable%s", s.Items.Kind, reasonText(s.Items.UnsupportedReason))
		}

	default:
		return "", "", fmt.Errorf("model: schema kind %q is not representable%s", s.Kind, reasonText(s.UnsupportedReason))
	}
}

// primitiveFrameworkType maps a primitive's scalar Type to its framework types,
// ignoring Format (int32/int64 → Int64, double → Float64). An unknown or empty
// type errors, naming the type and format.
func primitiveFrameworkType(s *Schema) (tfType, goType string, err error) {
	switch s.Type {
	case "string":
		return "schema.StringAttribute", "types.String", nil
	case "integer":
		return "schema.Int64Attribute", "types.Int64", nil
	case "number":
		return "schema.Float64Attribute", "types.Float64", nil
	case "boolean":
		return "schema.BoolAttribute", "types.Bool", nil
	default:
		return "", "", fmt.Errorf("model: primitive type %q (format %q) is not representable", s.Type, s.Format)
	}
}

// elementTypeError retains the path through a collection chain without changing
// the underlying mapping error's message.
type elementTypeError struct {
	path string
	err  error
}

func (e *elementTypeError) Error() string { return e.err.Error() }
func (e *elementTypeError) Unwrap() error { return e.err }

func prependElementPath(marker string, err error) error {
	var nested *elementTypeError
	if errors.As(err, &nested) {
		marker += nested.path
	}
	return &elementTypeError{path: marker, err: err}
}

// ElementType recursively maps a collection element/value schema to its
// framework attr.Type expression, e.g.
// types.MapType{ElemType: types.ListType{ElemType: types.StringType}}. Objects
// nest via Children instead and have no attr.Type expression here.
func ElementType(elem *Schema) (string, error) {
	if elem == nil {
		return "", fmt.Errorf("model: collection has nil element, no element type to map")
	}
	switch elem.Kind {
	case SchemaKindPrimitive:
		switch elem.Type {
		case "string":
			return "types.StringType", nil
		case "integer":
			return "types.Int64Type", nil
		case "number":
			return "types.Float64Type", nil
		case "boolean":
			return "types.BoolType", nil
		default:
			return "", fmt.Errorf("model: primitive element type %q has no framework element type", elem.Type)
		}
	case SchemaKindArray:
		child, err := ElementType(elem.Items)
		if err != nil {
			return "", prependElementPath("[]", err)
		}
		if elem.UniqueItems {
			return "types.SetType{ElemType: " + child + "}", nil
		}
		return "types.ListType{ElemType: " + child + "}", nil
	case SchemaKindMap:
		child, err := ElementType(elem.Items)
		if err != nil {
			return "", prependElementPath("{}", err)
		}
		return "types.MapType{ElemType: " + child + "}", nil
	default:
		return "", fmt.Errorf("model: collection element kind %q has no framework element type%s", elem.Kind, reasonText(elem.UnsupportedReason))
	}
}

// reasonText renders an optional error reason as ": <reason>", or "" when the
// reason is empty.
func reasonText(reason string) string {
	if reason == "" {
		return ""
	}
	return ": " + reason
}
