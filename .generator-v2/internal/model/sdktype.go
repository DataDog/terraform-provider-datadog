package model

import "strings"

// This file ports the parts of the Datadog go-sdk generator that decide how its
// generated code spells a scalar schema. Every rule here is re-derived from the
// pinned generator's own source — never a lookup of the generated package, and
// never reflection. Upstream:
//
//  .generator/src/generator/formatter.py         simple_type
//  .generator/src/generator/templates/model_enum.j2

// SDKScalarGoType returns the Go type datadog-api-client-go's generated code
// uses for a scalar schema, derived from type+format rather than looked up in
// the generated package (a port of formatter.py simple_type with
// render_nullable=False). The second result is false where the Python raises
// KeyError — an integer or number carrying a format the SDK does not map — so
// an unmapped *string* format still falls back to string, mirroring the
// upstream .get(type_format, "string").
func SDKScalarGoType(s *Schema) (string, bool) {
	if s == nil {
		return "", false
	}
	switch s.Type {
	case "integer":
		switch s.Format {
		case "", "int32":
			return "int32", true
		case "int64":
			return "int64", true
		default:
			return "", false
		}
	case "number":
		switch s.Format {
		case "":
			return "float", true
		case "double":
			return "float64", true
		default:
			return "", false
		}
	case "string":
		switch s.Format {
		case "date", "date-time":
			return "time.Time", true
		case "binary":
			return "_io.Reader", true
		case "uuid":
			return "uuid.UUID", true
		default:
			return "string", true
		}
	case "boolean":
		return "bool", true
	default:
		return "", false
	}
}

// SDKEnumFromValueConstructor names the validating constructor the SDK declares
// for an enum component, from templates/model_enum.j2:
//
//	func New{{ name }}FromValue(v {{ model|simple_type }}) (*{{ name }}, error)
//
// where name is the component's Go type. The second result is false for a
// composite spelling, which names no component and so has no constructor.
func SDKEnumFromValueConstructor(goType string) (string, bool) {
	if !IsBareSDKTypeName(goType) {
		return "", false
	}
	return "New" + goType + "FromValue", true
}

// IsSDKStringEnum reports whether goType is a named SDK enum whose validating
// constructor takes a plain string, so it can receive Terraform's string id
// unchanged. An enum over another scalar, or over a formatted string the SDK
// spells as uuid.UUID or time.Time, has a constructor taking that type instead.
func IsSDKStringEnum(goType string, s *Schema) bool {
	if s == nil || len(s.Enum) == 0 || !IsBareSDKTypeName(goType) {
		return false
	}
	scalar, ok := SDKScalarGoType(s)
	return ok && scalar == "string"
}

// IDConversion says how an SDK argument of one Go type is recovered from
// Terraform's id, which is always a string. SDKIDConversion is the only table of
// supported types: the model reads it to accept an id binding and the emitter
// reads it to spell the conversion, so the two cannot disagree.
type IDConversion struct {
	// Parse is the parse call as a format string over the id's string
	// expression, e.g. "uuid.Parse(%s)". Empty means either the string is used
	// as is or, with EnumConstructor set, the constructor recovers the value.
	Parse string
	// Cast wraps the parsed value in a conversion to the Go type, for types
	// narrower than what strconv returns.
	Cast bool
	// EnumConstructor names the SDK's validating constructor for a string enum,
	// unqualified; the emitter adds the SDK package. It returns a pointer.
	EnumConstructor string
}

// SDKIDConversion returns the conversion from Terraform's string id to an SDK
// argument of goType. stringEnum is IsSDKStringEnum for that argument. The
// second result is false for a type the generator cannot bind to the id.
func SDKIDConversion(goType string, stringEnum bool) (IDConversion, bool) {
	switch goType {
	case "string":
		return IDConversion{}, true
	case "uuid.UUID":
		return IDConversion{Parse: "uuid.Parse(%s)"}, true
	case "int64":
		return IDConversion{Parse: "strconv.ParseInt(%s, 10, 64)"}, true
	// Narrower types parse at their own bit size, so an out-of-range id fails
	// with a range error instead of wrapping onto a different resource.
	case "int":
		return IDConversion{Parse: "strconv.ParseInt(%s, 10, 0)", Cast: true}, true
	case "int32":
		return IDConversion{Parse: "strconv.ParseInt(%s, 10, 32)", Cast: true}, true
	case "float64":
		return IDConversion{Parse: "strconv.ParseFloat(%s, 64)"}, true
	case "float32":
		return IDConversion{Parse: "strconv.ParseFloat(%s, 32)", Cast: true}, true
	case "bool":
		return IDConversion{Parse: "strconv.ParseBool(%s)"}, true
	}
	if constructor, ok := SDKEnumFromValueConstructor(goType); ok && stringEnum {
		return IDConversion{EnumConstructor: constructor}, true
	}
	return IDConversion{}, false
}

// IsBareSDKTypeName reports whether goType names a component rather than being a
// composite spelling. The punctuation set covers every composite the binder
// produces: [] slice, * pointer, {} interface or struct literal, . qualifier.
func IsBareSDKTypeName(goType string) bool {
	return goType != "" && !strings.ContainsAny(goType, "[]*{}.")
}
