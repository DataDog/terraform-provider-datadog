package emit

import (
	"fmt"
	"strings"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

// elementConversion is how one primitive collection element crosses between
// the framework's native Go value (what ElementsAs decodes into and
// ListValueFrom/SetValueFrom/MapValueFrom encode from) and the SDK's Go
// element type. ElementType's attr.Type mapping alone cannot tell them apart:
// an int32, an int64 and an unformatted integer all map to types.Int64Type, a
// date-time, a uuid and an enum string all to types.StringType.
type elementConversion struct {
	// Native is the framework-side Go element type: string, int64, float64 or
	// bool.
	Native string
	// SDK is the SDK's Go element type, package-qualified for an enum. Equal
	// to Native when the SDK spells the element the same way (identity).
	SDK string

	// ToSDK converts a native element to the SDK element without failing,
	// with %s standing for the element, e.g. "int32(%s)". Empty for identity
	// and for a fallible conversion.
	ToSDK string
	// ParseSDK is a fallible native-to-SDK conversion returning (value, error),
	// e.g. "uuid.Parse(%s)". ParseDeref marks one returning a pointer, as an
	// enum's validating New<Enum>FromValue does.
	ParseSDK   string
	ParseDeref bool

	// ToState converts an SDK element back to its native value, e.g.
	// "%s.String()". Empty for identity.
	ToState string
	// StateParse marks ToState as returning (value, error) whose error cannot
	// occur, e.g. the float32 round trip through its shortest decimal form.
	StateParse bool

	// Imports the conversion's generated code needs.
	UsesUUID, UsesTime, UsesStrconv bool
}

// identity reports whether the SDK element is the native one, so the
// collection is handed over (or read back) as is.
func (c elementConversion) identity() bool { return c.SDK == c.Native }

// nativeElementType maps a framework attr.Type element expression to the Go
// type ElementsAs decodes it into. reason is non-empty for anything else (a
// nested collection's ListType{...}), naming it.
func nativeElementType(elementType string) (goType, reason string) {
	switch elementType {
	case "types.StringType":
		return "string", ""
	case "types.Int64Type":
		return "int64", ""
	case "types.Float64Type":
		return "float64", ""
	case "types.BoolType":
		return "bool", ""
	default:
		return "", fmt.Sprintf("collection element type %q is not yet supported on a resource request", elementType)
	}
}

// elementConversionFor derives a's element conversion. enumType is the
// package-qualified SDK enum type for an enum element, which only the request
// side resolves (from the role's own schema); the state side passes "" and an
// enum element reads back with string(...). reason is non-empty when the
// element has no supported conversion, naming its format.
func elementConversionFor(a *model.Attribute, enumType string) (c elementConversion, reason string) {
	native, reason := nativeElementType(a.ElementType)
	if reason != "" {
		return elementConversion{}, reason
	}
	c = elementConversion{Native: native, SDK: native}
	format := a.ElementFormat

	if a.ElementIsEnum {
		// arg is how a native element is passed to the enum's validating
		// constructor, whose parameter is the enum's own scalar type.
		arg := "%s"
		switch native {
		case "string":
			if model.SDKStringFormat(format) != "string" {
				return elementConversion{}, fmt.Sprintf("a collection of enum elements with format %q is not supported", format)
			}
			c.ToState = "string(%s)"
		case "int64":
			scalar, ok := model.SDKScalarGoType(&model.Schema{Type: "integer", Format: format})
			if !ok {
				return elementConversion{}, fmt.Sprintf("a collection of integer enum elements with format %q is not supported", format)
			}
			if scalar == "int32" {
				// The element's int64 validator rejects any value outside the
				// enum, so the narrowing cast cannot wrap onto a member.
				arg = "int32(%s)"
			}
			c.ToState = "int64(%s)"
		default:
			return elementConversion{}, fmt.Sprintf("a collection of %s enum elements is not supported", native)
		}
		if enumType != "" {
			c.SDK = enumType
			constructor, ok := model.SDKEnumFromValueConstructor(enumType[strings.LastIndex(enumType, ".")+1:])
			if !ok {
				return elementConversion{}, fmt.Sprintf("enum element type %q has no SDK validating constructor", enumType)
			}
			c.ParseSDK = enumType[:strings.LastIndex(enumType, ".")+1] + constructor + "(" + arg + ")"
			c.ParseDeref = true
		} else {
			// The state side does not know the SDK's name for the element and
			// does not need it: string(...) or int64(...) reads either spelling
			// back.
			c.SDK = "enum"
		}
		return c, ""
	}

	switch native {
	case "int64":
		switch format {
		case "", "int64":
		case "int32":
			c.SDK, c.ToSDK, c.ToState = "int32", "int32(%s)", "int64(%s)"
		default:
			return elementConversion{}, unsupportedElementFormat(format, "integer")
		}
	case "float64":
		switch format {
		case "", "double":
		case "float":
			// Widening float32 directly exposes its binary error (0.1 becomes
			// 0.10000000149011612) and would never match the configured value;
			// its shortest float32 decimal does.
			c.SDK, c.ToSDK = "float32", "float32(%s)"
			c.ToState, c.StateParse, c.UsesStrconv = "strconv.ParseFloat(strconv.FormatFloat(float64(%s), 'g', -1, 32), 64)", true, true
		default:
			return elementConversion{}, unsupportedElementFormat(format, "number")
		}
	case "string":
		switch model.SDKStringFormat(format) {
		case "string":
		case "time.Time":
			if format != "date-time" {
				return elementConversion{}, unsupportedElementFormat(format, "string")
			}
			c.SDK, c.ParseSDK, c.ToState, c.UsesTime = "time.Time", "time.Parse(time.RFC3339, %s)", "%s.UTC().Format(time.RFC3339Nano)", true
		case "uuid.UUID":
			c.SDK, c.ParseSDK, c.ToState, c.UsesUUID = "uuid.UUID", "uuid.Parse(%s)", "%s.String()", true
		default:
			return elementConversion{}, unsupportedElementFormat(format, "string")
		}
	case "bool":
		if format != "" {
			return elementConversion{}, unsupportedElementFormat(format, "boolean")
		}
	}
	return c, ""
}

func unsupportedElementFormat(format, typ string) string {
	return fmt.Sprintf("collection element format %q (type %q) is not supported", format, typ)
}

// containerKind names a primitive collection's framework container for the
// templates' ValueFrom/Null constructors: "list", "set" or "map".
func containerKind(tfType string) string {
	switch tfType {
	case "schema.SetAttribute":
		return "set"
	case "schema.MapAttribute":
		return "map"
	default:
		return "list"
	}
}

// primitiveListAssignment builds the response-to-state mapping for a
// primitive-terminal list, set or map, converting each SDK element to its
// native value first when the two differ. reason is non-empty when the element
// has no supported conversion.
func (b *dataSourceBuilder) primitiveListAssignment(a *model.Attribute, lhs, getter, varName string) (ListAssignment, string) {
	la := ListAssignment{
		Kind:          "primitive",
		ContainerKind: containerKind(a.TfType),
		LHS:           lhs,
		GetterOk:      getter,
		Var:           varName,
		ElementType:   a.ElementType,
	}
	// The model restricts a nested chain's terminal to formats the framework
	// can encode by reflection (identity, int32 and float), so it needs no
	// per-element conversion here.
	if a.ElementFormat == "" && !a.ElementIsEnum {
		return la, ""
	}
	conv, reason := elementConversionFor(a, "")
	if reason != "" {
		return ListAssignment{}, reason
	}
	if conv.identity() {
		return la, ""
	}
	la.Element = &StateElementView{
		NativeType:  conv.Native,
		ElementsVar: varName + "Elements",
		ElemVar:     varName + "Element",
		ValueVar:    varName + "Value",
		Expr:        fmt.Sprintf(conv.ToState, varName+"Element"),
		Parse:       conv.StateParse,
	}
	b.stateUsesTime = b.stateUsesTime || conv.UsesTime
	b.stateUsesStrconv = b.stateUsesStrconv || conv.UsesStrconv
	return la, ""
}
