package model

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// treeKind selects how presence flags are assigned: responseTree marks every
// node Computed, requestTree marks each Required or Optional, resourceTree
// derives the flags per node from its Provenance.
type treeKind int

const (
	responseTree treeKind = iota
	requestTree
	resourceTree
)

// oneOfValueField is the single child name a non-object oneOf alternative
// (scalar, list, map, or nested union) wraps its whole value under.
const oneOfValueField = "value"

// UnsupportedKindError reports a schema kind that cannot become a Terraform
// attribute: a ref_cycle, an anyOf, or any other node classified unsupported.
type UnsupportedKindError struct {
	Path   string
	Kind   SchemaKind
	Reason string
}

func (e *UnsupportedKindError) Error() string {
	return fmt.Sprintf("model: cannot build attribute at %q: schema kind %q is not representable%s",
		e.Path, e.Kind, reasonText(e.Reason))
}

// AttributeError reports a representable node whose framework or element type
// cannot be mapped, naming the attribute path. Err is the mapping failure; its
// own "model: " prefix is dropped so the message carries the package once.
type AttributeError struct {
	Path string
	// ElementPath identifies the failing value in a nested collection. Empty for
	// single-level failures, whose diagnostic format is unchanged.
	ElementPath string
	Err         error
}

func (e *AttributeError) Error() string {
	reason := strings.TrimPrefix(e.Err.Error(), "model: ")
	if e.ElementPath != "" {
		reason = fmt.Sprintf("element at %q: %s", e.ElementPath, reason)
	}
	return fmt.Sprintf("model: cannot build attribute at %q: %s", e.Path, reason)
}

func (e *AttributeError) Unwrap() error { return e.Err }

func collectionAttributeError(path, marker string, err error) *AttributeError {
	result := &AttributeError{Path: path, Err: err}
	var nested *elementTypeError
	if errors.As(err, &nested) {
		result.ElementPath = path + marker + nested.path
	}
	return result
}

// OneOfProjectionError reports a union that cannot be projected into a Terraform
// envelope, naming the envelope, the offending alternative and the schema path,
// and wrapping the underlying per-alternative failure when there is one.
type OneOfProjectionError struct {
	// Envelope is the generated envelope name (OneOfSpec.Name).
	Envelope string
	// Variant is the Terraform variant name, empty when the whole envelope failed.
	Variant string
	// Path is the union's schema path.
	Path string
	// Reason states the failure directly; when empty, Err carries it.
	Reason string
	Err    error
}

func (e *OneOfProjectionError) Error() string {
	reason := e.Reason
	if reason == "" && e.Err != nil {
		reason = e.Err.Error()
	}
	if e.Variant != "" {
		return fmt.Sprintf(
			"model: cannot project oneOf envelope %q alternative %q at %q: %s",
			e.Envelope, e.Variant, e.Path, reason,
		)
	}
	return fmt.Sprintf("model: cannot project oneOf envelope %q at %q: %s", e.Envelope, e.Path, reason)
}

func (e *OneOfProjectionError) Unwrap() error { return e.Err }

// MissingProvenanceError reports a resource-tree node with no Provenance to
// derive presence flags from. A merge gives every node it walks one; content
// inside a oneOf alternative is cloned verbatim and so has none.
type MissingProvenanceError struct {
	Path string
}

func (e *MissingProvenanceError) Error() string {
	return fmt.Sprintf("model: cannot derive resource presence at %q: node carries no merge provenance", e.Path)
}

// BuildResponseTree converts a response-body schema into an AttributeTree,
// rooting every attribute path at "response." and marking every node Computed.
// The diagnostics are the walk's non-fatal notes; none are produced today,
// since a node either projects or errors.
func BuildResponseTree(s *Schema) (*AttributeTree, []Diagnostic, error) {
	return (&treeBuilder{kind: responseTree}).build(s, "response")
}

// BuildRequestTree converts a request-body schema into an AttributeTree, rooting
// every attribute path at "request." and marking each node Required or Optional
// rather than Computed.
func BuildRequestTree(s *Schema) (*AttributeTree, []Diagnostic, error) {
	return (&treeBuilder{kind: requestTree}).build(s, "request")
}

// BuildResourceTree converts a merged resource schema into an AttributeTree
// rooted at "resource.". Presence flags come from each node's Provenance, and
// plan modifiers follow from those flags plus updateUnsupported — when true,
// every request-settable attribute gets RequiresReplace().
func BuildResourceTree(s *Schema, updateUnsupported bool) (*AttributeTree, []Diagnostic, error) {
	tree, diagnostics, err := (&treeBuilder{kind: resourceTree, updateUnsupported: updateUnsupported}).build(s, "resource")
	if err != nil {
		return nil, nil, err
	}
	markWriteOnlyAncestorsConfigurationOwned(tree.Attributes)
	return tree, diagnostics, nil
}

// treeBuilder carries the state of one AttributeTree conversion; the recursion
// is otherwise a function of the schema node, its path and its nesting context.
type treeBuilder struct {
	kind treeKind
	// oneOfProvenance is the enclosing union's Provenance while walking one of
	// its alternatives, resourceTree only. A merge clones a oneOf's content
	// verbatim, so nodes inside an alternative carry none of their own and
	// applyPresence falls back to this.
	oneOfProvenance *SchemaProvenance
	// updateUnsupported is fixed for the whole walk: true when no Update role
	// exists, so every request-settable attribute gets RequiresReplace(). Path
	// parameters get it unconditionally elsewhere, so its presence on an
	// attribute does not imply this flag.
	updateUnsupported bool
	// diagnostics collects non-fatal notes (such as skipped non-RE2 regex
	// patterns or contradictory bounds) produced during schema conversion.
	diagnostics []Diagnostic
	// A response-backed set must be rebuilt from the returned objects. There
	// is no position at which to recover a field the API does not return.
	inResponseSet bool
}

// build converts s into a tree rooted at root. A root object explodes its
// properties into top-level attributes; any other kind — a bare union or a
// collection included — becomes one attribute at Path == root. A nil schema
// yields an empty tree.
func (b *treeBuilder) build(s *Schema, root string) (*AttributeTree, []Diagnostic, error) {
	tree := &AttributeTree{}
	if s == nil {
		return tree, nil, nil
	}
	if s.Kind == SchemaKindObject {
		attrs, err := b.children(s, root+".")
		if err != nil {
			return nil, nil, err
		}
		tree.Attributes = attrs
		return tree, b.diagnostics, nil
	}
	// A body root is always present, so it is required whenever it is input —
	// except a union, which states its own optionality, there being no
	// enclosing object's required list to consult.
	attr, err := b.attribute(s, root, !rootUnionOptional(s))
	if err != nil {
		return nil, nil, err
	}
	tree.Attributes = []*Attribute{attr}
	return tree, b.diagnostics, nil
}

// attribute converts one schema node at path into an Attribute, recursing into
// its properties, element or value schema. required says whether the node must
// be configured. A non-representable kind errors rather than being skipped, so
// no field can silently vanish from the schema.
func (b *treeBuilder) attribute(s *Schema, path string, required bool) (*Attribute, error) {
	// A union has no framework type of its own; it projects into a synthetic
	// envelope instead.
	if s.Kind == SchemaKindOneOf {
		return b.envelope(s, path, required)
	}

	// The remaining kinds (unsupported, ref_cycle, depth_exceeded) have no
	// Terraform representation.
	switch s.Kind {
	case SchemaKindPrimitive, SchemaKindObject, SchemaKindArray, SchemaKindMap:
		// representable — continue
	default:
		return nil, &UnsupportedKindError{
			Path:   path,
			Kind:   s.Kind,
			Reason: s.UnsupportedReason,
		}
	}

	tfType, goType, err := FrameworkType(s)
	if err != nil {
		return nil, &AttributeError{Path: path, Err: err}
	}

	attr := &Attribute{
		Path:        path,
		TfType:      tfType,
		GoType:      goType,
		Format:      s.Format,
		Sensitive:   s.Sensitive,
		Description: s.Description,
	}
	b.applyWriteOnlyMetadata(attr, s)
	attr.SDKBareValue = b.kind == responseTree && required && !s.Nullable
	if b.resourceDefaultEligible(s) {
		attr.Default = scalarDefaultLiteral(s.Default.Value)
	}
	if err := b.applyPresence(attr, s, required); err != nil {
		return nil, err
	}
	if b.inResponseSet && !attr.InResponse {
		return nil, &AttributeError{Path: path, Err: errors.New("request-only fields cannot be correlated with returned set elements")}
	}

	// A string enum gets a stringvalidator.OneOf; other enums get no validator.
	if s.Kind == SchemaKindPrimitive && isStringEnum(s) {
		attr.IsEnum = true
		attr.RequestModelRefName = s.RequestRefName
		args := make([]string, len(s.Enum))
		for i, v := range s.Enum {
			args[i] = strconv.Quote(v)
		}
		attr.Validators = []ValidatorSpec{{Name: "stringvalidator.OneOf", Args: args}}
	}

	configurable := b.kind != responseTree && (attr.Required || attr.Optional) && !attr.WriteOnlySecret
	if configurable && s.Kind == SchemaKindPrimitive {
		specs, diags := BuildPrimitiveValidators(s, path)
		attr.Validators = append(attr.Validators, specs...)
		b.diagnostics = append(b.diagnostics, diags...)
	}

	// Recurse into object shapes, or record the element type for a collection
	// chain terminating in a primitive.
	switch s.Kind {
	case SchemaKindObject:
		children, err := b.children(s, path+".")
		if err != nil {
			return nil, err
		}
		attr.Children, attr.ModelRefName, attr.RequestModelRefName = children, s.RefName, s.RequestRefName

	case SchemaKindArray:
		if configurable {
			specs, diags := BuildCollectionSizeValidators(s, attr.GoType, path)
			attr.Validators = append(attr.Validators, specs...)
			b.diagnostics = append(b.diagnostics, diags...)
		}
		switch s.Items.Kind {
		case SchemaKindObject:
			// Scope the set flag to this item, but keep collecting diagnostics on b.
			parentSet := b.inResponseSet
			if attr.TfType == "schema.SetNestedAttribute" {
				attr.PreserveEmpty = true
				b.inResponseSet = attr.InResponse
			}
			children, err := b.children(s.Items, path+"[].")
			b.inResponseSet = parentSet
			if err != nil {
				return nil, err
			}
			// The element supplies the struct, so it names it.
			attr.Children, attr.ModelRefName, attr.RequestModelRefName = children, s.Items.RefName, s.Items.RequestRefName
		case SchemaKindOneOf:
			// The list carries the envelope, so its children are the variant
			// attributes and no attribute stands at the element path.
			variants, envelope, err := b.oneOfVariants(s.Items, path+"[]")
			if err != nil {
				return nil, err
			}
			attr.Children, attr.OneOf = variants, envelope
		default:
			var err error
			allowReflective := b.kind == responseTree || !(attr.Required || attr.Optional)
			attr.ElementType, attr.ElementFormat, attr.ElementIsEnum, err = elementInfo(s.Items, allowReflective)
			if err != nil {
				return nil, collectionAttributeError(path, "[]", err)
			}
			b.applyElementEnum(attr, s.Items)
			b.applyElementFormatValidators(attr, s.Items)
			b.applyElementConstraintValidators(attr, s.Items, path+"[]")
		}

	case SchemaKindMap:
		if configurable {
			specs, diags := BuildCollectionSizeValidators(s, attr.GoType, path)
			attr.Validators = append(attr.Validators, specs...)
			b.diagnostics = append(b.diagnostics, diags...)
		}
		switch s.Items.Kind {
		case SchemaKindObject:
			// A map<object> is a NestedAttributeObject.
			children, err := b.children(s.Items, path+"{}.")
			if err != nil {
				return nil, err
			}
			attr.Children, attr.ModelRefName = children, s.Items.RefName
		case SchemaKindOneOf:
			variants, envelope, err := b.oneOfVariants(s.Items, path+"{}")
			if err != nil {
				return nil, err
			}
			attr.Children, attr.OneOf = variants, envelope
		default:
			var err error
			allowReflective := b.kind == responseTree || !(attr.Required || attr.Optional)
			attr.ElementType, attr.ElementFormat, attr.ElementIsEnum, err = elementInfo(s.Items, allowReflective)
			if err != nil {
				return nil, collectionAttributeError(path, "{}", err)
			}
			b.applyElementEnum(attr, s.Items)
			b.applyElementFormatValidators(attr, s.Items)
			b.applyElementConstraintValidators(attr, s.Items, path+"{}")
		}
	}

	return attr, nil
}

// applyElementEnum records an enum element's request component and the
// per-element validator restricting configured members to the enum values,
// e.g. listvalidator.ValueStringsAre(stringvalidator.OneOf("a", "b")) or
// setvalidator.ValueInt64sAre(int64validator.OneOf(1, 2)). The
// validator reports a bad member at its own element path during validation,
// before any request is built.
func (b *treeBuilder) applyElementEnum(attr *Attribute, items *Schema) {
	if !attr.ElementIsEnum {
		return
	}
	attr.ElementRequestRefName = items.RequestRefName
	if attr.ElementRequestRefName == "" && b.kind != resourceTree {
		attr.ElementRequestRefName = items.RefName
	}
	pkg := strings.ToLower(FrameworkTypeName(attr.GoType)) + "validator"
	args := make([]string, len(items.Enum))
	if items.Type == "integer" {
		// The members are emitted as int64 literals; elementInfo has already
		// rejected an integer enum whose format the SDK does not map, so each
		// member is a decimal integer in the spec.
		for i, v := range items.Enum {
			args[i] = v
		}
		attr.Validators = append(attr.Validators, ValidatorSpec{
			Name: pkg + ".ValueInt64sAre",
			Args: []string{"int64validator.OneOf(" + strings.Join(args, ", ") + ")"},
		})
		return
	}
	for i, v := range items.Enum {
		args[i] = strconv.Quote(v)
	}
	attr.Validators = append(attr.Validators, ValidatorSpec{
		Name: pkg + ".ValueStringsAre",
		Args: []string{"stringvalidator.OneOf(" + strings.Join(args, ", ") + ")"},
	})
}

// applyElementFormatValidators attaches per-element validators to configurable
// collections whose elements are canonicalized or narrowed in state (uuid,
// date-time, float, int32), preventing plan-vs-apply inconsistency, float32
// overflow and int32 wraparound on the request-side cast.
func (b *treeBuilder) applyElementFormatValidators(attr *Attribute, items *Schema) {
	if b.kind == responseTree || !(attr.Required || attr.Optional) || items == nil || items.Kind != SchemaKindPrimitive {
		return
	}
	// An enum element's OneOf validator already restricts it to members that
	// elementInfo checked fit the SDK's type, so a format check would be
	// redundant.
	if attr.ElementIsEnum {
		return
	}
	pkg := strings.ToLower(FrameworkTypeName(attr.GoType)) + "validator"
	switch {
	case items.Type == "string" && items.Format == "uuid":
		attr.Validators = append(attr.Validators, ValidatorSpec{
			Name: pkg + ".ValueStringsAre",
			Args: []string{"validators.CanonicalUUIDValidator()"},
		})
	case items.Type == "string" && items.Format == "date-time":
		attr.Validators = append(attr.Validators, ValidatorSpec{
			Name: pkg + ".ValueStringsAre",
			Args: []string{"validators.CanonicalRFC3339Validator()"},
		})
	case items.Type == "number" && items.Format == "float":
		attr.Validators = append(attr.Validators, ValidatorSpec{
			Name: pkg + ".ValueFloat64sAre",
			Args: []string{"validators.Float32RoundTripValidator()"},
		})
	case items.Type == "integer" && items.Format == "int32":
		attr.Validators = append(attr.Validators, ValidatorSpec{
			Name: pkg + ".ValueInt64sAre",
			Args: []string{"validators.Int32RangeValidator()"},
		})
	}
}

// applyElementConstraintValidators attaches per-element OpenAPI constraint
// validators (string lengths/patterns, numeric bounds) to configurable
// collections whose elements are primitive.
func (b *treeBuilder) applyElementConstraintValidators(attr *Attribute, items *Schema, elemPath string) {
	if b.kind == responseTree || !(attr.Required || attr.Optional) || attr.WriteOnlySecret || items == nil || items.Kind != SchemaKindPrimitive {
		return
	}
	if attr.ElementIsEnum {
		return
	}
	specs, diags := BuildPrimitiveValidators(items, elemPath)
	b.diagnostics = append(b.diagnostics, diags...)
	if len(specs) == 0 {
		return
	}
	var valueFn string
	switch items.Type {
	case "string":
		valueFn = "ValueStringsAre"
	case "integer":
		valueFn = "ValueInt64sAre"
	case "number":
		valueFn = "ValueFloat64sAre"
	default:
		return
	}
	pkg := strings.ToLower(FrameworkTypeName(attr.GoType)) + "validator"
	args := make([]string, len(specs))
	for i, spec := range specs {
		args[i] = spec.Name + "(" + strings.Join(spec.Args, ", ") + ")"
	}
	attr.Validators = append(attr.Validators, ValidatorSpec{
		Name: pkg + "." + valueFn,
		Args: args,
	})
}

// resourceDefaultEligible limits native defaults to configurable primitive
// fields originating in a request role. Response-only, secret and compound
// defaults remain metadata and cannot affect Terraform planning.
func (b *treeBuilder) resourceDefaultEligible(s *Schema) bool {
	if b.kind != resourceTree || s.Kind != SchemaKindPrimitive || s.Default.Value == nil ||
		s.Sensitive || s.WriteOnlySecret {
		return false
	}
	p := b.provenanceOf(s)
	return p != nil && p.InRequest
}

// provenanceOf resolves the role provenance to judge s by: a oneOf alternative
// inherits the union's, having none of its own.
func (b *treeBuilder) provenanceOf(s *Schema) *SchemaProvenance {
	if s.Provenance != nil {
		return s.Provenance
	}
	return b.oneOfProvenance
}

func scalarDefaultLiteral(value *ScalarDefault) *Literal {
	expr := value.GoExpr()
	if expr == "" {
		return nil
	}
	return &Literal{GoExpr: expr}
}

// isStringEnum reports whether s is a string constrained to a fixed set of
// values.
func isStringEnum(s *Schema) bool {
	return s.Type == "string" && len(s.Enum) > 0
}

// elementInfo derives a collection's element triple: the attr.Type expression,
// plus the element's own Format and enum-ness, which that expression would
// otherwise lose (a date-time or enum string maps to plain types.StringType).
func elementInfo(items *Schema, allowReflectiveFormats bool) (elementType, format string, isEnum bool, err error) {
	elementType, err = ElementType(items)
	if err != nil {
		return "", "", false, err
	}
	if err := checkElementShape(items, allowReflectiveFormats); err != nil {
		return "", "", false, err
	}
	return elementType, items.Format, isCollectionEnum(items), nil
}

// isCollectionEnum reports whether a collection element is an enum the
// generator converts per element: a string enum, or an integer enum the SDK
// declares as a named int32 or int64 type with a validating constructor.
func isCollectionEnum(s *Schema) bool {
	return len(s.Enum) > 0 && (s.Type == "string" || s.Type == "integer")
}

// checkElementShape rejects a primitive collection element whose OpenAPI format
// or enum the generated code cannot convert between its Terraform value and the
// SDK's Go type. A direct element may carry any format in
// CollectionElementFormatSupported, or be a string enum; a nested chain
// (list of lists, map of lists, ...) is converted by reflection alone, so on
// configurable resource attributes only identity formats are accepted there,
// while data sources and response-only attributes also accept formats that
// ListValueFrom/SetValueFrom/MapValueFrom convert by reflection (int32, float).
// A failure names the format and, through the element path, where it sits.
func checkElementShape(items *Schema, allowReflectiveFormats bool) error {
	switch items.Kind {
	case SchemaKindArray, SchemaKindMap:
		marker := "[]"
		if items.Kind == SchemaKindMap {
			marker = "{}"
		}
		if err := checkNestedTerminal(items.Items, allowReflectiveFormats); err != nil {
			return prependElementPath(marker, err)
		}
		return nil
	case SchemaKindPrimitive:
		if len(items.Enum) > 0 && !isCollectionEnum(items) {
			return fmt.Errorf("model: collection element enum of type %q is not supported; only string and integer enums are", items.Type)
		}
		if !CollectionElementFormatSupported(items.Type, items.Format) {
			return fmt.Errorf("model: collection element format %q (type %q) is not supported", items.Format, items.Type)
		}
		if items.Type == "integer" {
			bits := 64
			if goType, _ := SDKScalarGoType(items); goType == "int32" {
				bits = 32
			}
			for _, v := range items.Enum {
				if _, err := strconv.ParseInt(v, 10, bits); err != nil {
					return fmt.Errorf("model: collection element enum member %q is not a %d-bit integer", v, bits)
				}
			}
		}
		if isStringEnum(items) && items.Format != "" && SDKStringFormat(items.Format) != "string" {
			return fmt.Errorf("model: collection element enum with format %q is not supported", items.Format)
		}
	}
	return nil
}

// checkNestedTerminal walks a nested collection chain to its primitive terminal
// and rejects a format or enum that would need an explicit element conversion.
func checkNestedTerminal(s *Schema, allowReflectiveFormats bool) error {
	if s == nil {
		return nil
	}
	switch s.Kind {
	case SchemaKindArray, SchemaKindMap:
		marker := "[]"
		if s.Kind == SchemaKindMap {
			marker = "{}"
		}
		if err := checkNestedTerminal(s.Items, allowReflectiveFormats); err != nil {
			return prependElementPath(marker, err)
		}
	case SchemaKindPrimitive:
		if len(s.Enum) > 0 {
			return fmt.Errorf("model: an enum element inside a nested collection is not supported")
		}
		ok := collectionElementIdentityFormat(s.Type, s.Format)
		if allowReflectiveFormats {
			ok = collectionElementReflectiveFormat(s.Type, s.Format)
		}
		if !ok {
			return fmt.Errorf("model: nested collection element format %q (type %q) is not supported", s.Format, s.Type)
		}
	}
	return nil
}

func collectionElementReflectiveFormat(typ, format string) bool {
	if collectionElementIdentityFormat(typ, format) {
		return true
	}
	return (typ == "integer" && format == "int32") || (typ == "number" && format == "float")
}

// CollectionElementFormatSupported reports whether a primitive collection
// element of the given OpenAPI type and format has a generated conversion to
// and from the SDK's Go element type: int32/int64 integers, float/double
// numbers, date-time and uuid strings, and every string format the SDK keeps
// as a plain Go string. date and binary strings, and any other numeric or
// boolean format, have none.
func CollectionElementFormatSupported(typ, format string) bool {
	switch typ {
	case "integer":
		return format == "" || format == "int32" || format == "int64"
	case "number":
		return format == "" || format == "float" || format == "double"
	case "string":
		switch SDKStringFormat(format) {
		case "string", "time.Time", "uuid.UUID":
			return format != "date"
		}
		return false
	case "boolean":
		return format == ""
	}
	return false
}

// collectionElementIdentityFormat reports a format whose SDK Go type is the
// framework's native element type, so no explicit conversion is needed.
func collectionElementIdentityFormat(typ, format string) bool {
	switch typ {
	case "integer":
		return format == "" || format == "int64"
	case "number":
		return format == "" || format == "double"
	case "string":
		return SDKStringFormat(format) == "string"
	case "boolean":
		return format == ""
	}
	return false
}

// SDKStringFormat is the Go type the pinned SDK spells a string of the given
// format as, mirroring SDKScalarGoType's string branch.
func SDKStringFormat(format string) string {
	spelling, _ := SDKScalarGoType(&Schema{Type: "string", Format: format})
	return spelling
}

// children builds one child attribute per property of parent, each pathed
// prefix+SnakeCase(key). Keys are visited sorted, so the result is Path-sorted
// and the recursion deterministic. Required-ness comes from parent.Required.
func (b *treeBuilder) children(parent *Schema, prefix string) ([]*Attribute, error) {
	props := parent.Properties
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	required := make(map[string]bool, len(parent.Required))
	for _, name := range parent.Required {
		required[name] = true
	}

	children := make([]*Attribute, 0, len(props))
	for _, key := range keys {
		// Terraform attribute names must be snake_case; SnakeCase is idempotent
		// on names already in that form.
		child, err := b.attribute(props[key], prefix+SnakeCase(key), required[key])
		if err != nil {
			return nil, err
		}
		// Keep the raw OpenAPI key: SnakeCase is not injective (hostTags,
		// host_tags and host-tags all give host_tags), so Path cannot be
		// inverted back to it.
		child.OpenAPIName = key
		children = append(children, child)
	}
	return children, nil
}

// envelope projects a union standing at its own position in the tree — a root
// or an object property — into the synthetic block holding its variants.
func (b *treeBuilder) envelope(s *Schema, path string, required bool) (*Attribute, error) {
	variants, envelope, err := b.oneOfVariants(s, path)
	if err != nil {
		return nil, err
	}
	attr := &Attribute{
		Path:        path,
		TfType:      "schema.SingleNestedAttribute",
		GoType:      "types.Object",
		Sensitive:   s.Sensitive,
		Description: s.Description,
		Children:    variants,
		OneOf:       envelope,
	}
	b.applyWriteOnlyMetadata(attr, s)
	// Required only when the containing field demands a value and the union may
	// not be absent — a nullable union is an absent envelope, not a null
	// variant. Keyed on Nullable alone: OneOf.Optional either restates
	// `required`, or (on a resource tree) has been OR-ed across three bodies
	// into the weaker "some body may omit this". Only a root reads it.
	if err := b.applyPresence(attr, s, required && !s.OneOf.Nullable); err != nil {
		return nil, err
	}
	return attr, nil
}

// oneOfVariants projects a normalized union's alternatives into one nested
// attribute each and returns them with the envelope metadata. basePath is the
// union's own schema path: the envelope attribute's path for a root or property
// union, the element path ("choices[]", "choices{}") for a collection's
// element, where the collection attribute carries the envelope itself.
func (b *treeBuilder) oneOfVariants(s *Schema, basePath string) ([]*Attribute, *OneOfEnvelope, error) {
	spec := s.OneOf
	if spec == nil {
		return nil, nil, &UnsupportedKindError{
			Path:   basePath,
			Kind:   s.Kind,
			Reason: "oneOf node carries no normalized union",
		}
	}
	if spec.Name == "" {
		return nil, nil, &OneOfProjectionError{
			Path:   basePath,
			Reason: "union has no generated envelope name to build a model from",
		}
	}
	if len(spec.Variants) == 0 {
		return nil, nil, &OneOfProjectionError{
			Envelope: spec.Name,
			Path:     basePath,
			Reason:   "union has no non-null alternative to select",
		}
	}

	envelope := &OneOfEnvelope{
		Name:    spec.Name,
		GoModel: oneOfModelName(spec.Name),
		SDKType: spec.SDKType,
		Path:    basePath,
		// A nullable union maps to an absent envelope, so it is as optional
		// as one whose containing field is optional.
		Optional: spec.Optional || spec.Nullable,
		Computed: b.kind == responseTree,
		Variants: make([]OneOfEnvelopeVariant, 0, len(spec.Variants)),
	}

	// Order by Terraform name so no OpenAPI or caller construction order reaches
	// the output. The parser already sorts; a copy is sorted here so any caller
	// is correct without the spec being mutated.
	ordered := make([]OneOfVariant, len(spec.Variants))
	copy(ordered, spec.Variants)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].TFName < ordered[j].TFName })

	blocks := make([]*Attribute, 0, len(ordered))
	for _, variant := range ordered {
		block, projected, err := b.oneOfVariant(s, envelope, variant, basePath)
		if err != nil {
			return nil, nil, err
		}
		blocks = append(blocks, block)
		envelope.Variants = append(envelope.Variants, projected)
	}
	return blocks, envelope, nil
}

// oneOfVariant projects one alternative into its nested attribute. An object
// alternative exposes its own fields; every other shape gets a single child
// named "value" holding the alternative itself. The block's presence derives
// from union's Provenance, not its own, a variant being a choice; its children
// do carry their own.
func (b *treeBuilder) oneOfVariant(
	union *Schema,
	envelope *OneOfEnvelope,
	variant OneOfVariant,
	basePath string,
) (*Attribute, OneOfEnvelopeVariant, error) {
	fail := func(reason string, err error) (*Attribute, OneOfEnvelopeVariant, error) {
		return nil, OneOfEnvelopeVariant{}, &OneOfProjectionError{
			Envelope: envelope.Name,
			Variant:  variant.TFName,
			Path:     basePath,
			Reason:   reason,
			Err:      err,
		}
	}
	if variant.TFName == "" {
		return fail("alternative has no stable Terraform variant name", nil)
	}
	if variant.Schema == nil {
		return fail("alternative has no normalized schema", nil)
	}

	path := basePath + "." + variant.TFName
	block := &Attribute{
		Path:        path,
		TfType:      "schema.SingleNestedAttribute",
		GoType:      "types.Object",
		Sensitive:   variant.Schema.Sensitive,
		Description: variant.Schema.Description,
	}
	b.applyWriteOnlyMetadata(block, variant.Schema)
	// A variant is a choice, never mandatory: exactly-one selection is enforced
	// by the envelope's validator and by request mapping, not by marking every
	// branch Required.
	if err := b.applyPresence(block, union, false); err != nil {
		return fail("", err)
	}

	// The alternative's content carries no Provenance, so publish the union's as
	// the fallback. A directly nested union has none either: keep whatever
	// enclosing union was active rather than clobbering it to nil. Restored on
	// the way out either way.
	outerProvenance := b.oneOfProvenance
	if union.Provenance != nil {
		b.oneOfProvenance = union.Provenance
	}
	defer func() { b.oneOfProvenance = outerProvenance }()

	valueWrapped := variant.Schema.Kind != SchemaKindObject
	if valueWrapped {
		// The wrapped value is present whenever its variant is selected.
		value, err := b.attribute(variant.Schema, path+"."+oneOfValueField, true)
		if err != nil {
			return fail("", err)
		}
		block.Children = []*Attribute{value}
	} else {
		children, err := b.children(variant.Schema, path+".")
		if err != nil {
			return fail("", err)
		}
		block.Children = children
	}

	goField := variant.GoName
	if goField == "" {
		goField = SdkName(variant.TFName)
	}
	return block, OneOfEnvelopeVariant{
		TFName:  variant.TFName,
		GoField: goField,
		GoModel: oneOfModelName(envelope.Name + goField),
		// Carried through, never derived: SDK and Terraform naming diverge.
		SDKField:       variant.SDKField,
		SDKConstructor: variant.SDKConstructor,
		SDKPointer:     variant.SDKPointer,
		ValueWrapped:   valueWrapped,
		AbsentOnCreate: variant.AbsentOnCreate,
		AbsentOnUpdate: variant.AbsentOnUpdate,
		Attribute:      block,
	}, nil
}

// applyWriteOnlyMetadata copies a schema's write-only facts onto attribute, and
// only for a resourceTree: a response schema may carry OpenAPI writeOnly for
// normalization and display sensitivity, but only a request-selected
// managed-resource field drives write-only expansion.
func (b *treeBuilder) applyWriteOnlyMetadata(attribute *Attribute, schema *Schema) {
	if b.kind != resourceTree {
		return
	}
	attribute.WriteOnlySecret = schema.WriteOnlySecret
	attribute.SecretRequiredOnCreate = schema.SecretRequiredOnCreate
	attribute.SecretRequiredOnUpdate = schema.SecretRequiredOnUpdate
	attribute.WriteOnlyDescription = schema.WriteOnlyDescription
}

// markWriteOnlyAncestorsConfigurationOwned enforces the Framework containment
// rule over an already-projected tree: a request-settable nested ancestor of a
// write-only descendant keeps its Required or Optional flag but loses Computed
// and UseStateForUnknown. Sibling branches are untouched. Reports whether this
// level contains a write-only attribute.
func markWriteOnlyAncestorsConfigurationOwned(attributes []*Attribute) bool {
	containsWriteOnly := false
	for _, attribute := range attributes {
		descendantWriteOnly := markWriteOnlyAncestorsConfigurationOwned(attribute.Children)
		if descendantWriteOnly && (attribute.Required || attribute.Optional) {
			attribute.PreserveConfiguredPresence = attribute.Optional && attribute.Computed && attribute.InResponse
			attribute.Computed = false
			attribute.PlanModifiers = slices.DeleteFunc(attribute.PlanModifiers, func(modifier PlanModifierSpec) bool {
				return strings.HasSuffix(modifier.Name, ".UseStateForUnknown")
			})
		}
		containsWriteOnly = containsWriteOnly || attribute.WriteOnlySecret || descendantWriteOnly
	}
	return containsWriteOnly
}

// applyPresence sets a's presence flags, plus resourceTree's plan modifiers.
// responseTree is all Computed; requestTree is Required per `required` and
// Optional otherwise; resourceTree reads s.Provenance (falling back to
// b.oneOfProvenance) and is the only kind that can set two flags at once
// (Optional+Computed). resourceTree honors `required` only alongside InRequest,
// since the oneOf wrapped-value call site passes it unconditionally, and a
// native default outranks `required`: Terraform fills the omitted value, so
// the attribute becomes Optional+Computed instead. Returns
// MissingProvenanceError when resourceTree finds no Provenance at all.
func (b *treeBuilder) applyPresence(a *Attribute, s *Schema, required bool) error {
	switch b.kind {
	case responseTree:
		a.Computed = true
	case requestTree:
		a.Required = required
		a.Optional = !required
	case resourceTree:
		p := b.provenanceOf(s)
		if p == nil {
			return &MissingProvenanceError{Path: a.Path}
		}
		switch {
		// resourceDefaultEligible has already established InRequest here.
		case a.Default != nil:
			a.Optional, a.Computed = true, true
		case required && p.InRequest:
			a.Required = true
		case s.Kind == SchemaKindPrimitive && s.Type == "string" && s.Format == "uuid" &&
			p.NullableInCreate && p.NullableInUpdate && !a.WriteOnlySecret:
			// Optional+Computed would adopt the prior ID when configuration
			// removes it, preventing an explicit clear from reaching the API.
			a.Optional, a.ClearOnRemoval = true, true
		case p.InRequest && p.InResponse:
			a.Optional, a.Computed = true, true
		case p.InRequest:
			a.Optional = true
		default:
			a.Computed = true
		}
		a.InResponse = p.InResponse
		a.PlanModifiers = b.resourcePlanModifiers(a, s, p)
	}
	// UUID responses use canonical lowercase spelling. Require the same input
	// contract as UUID collection elements before sending a configured value.
	// Enum metadata is attached after applyPresence, so inspect the schema here.
	if s.Kind == SchemaKindPrimitive && s.Type == "string" && s.Format == "uuid" &&
		!isStringEnum(s) && !a.WriteOnlySecret && (a.Required || a.Optional) {
		a.Validators = append(a.Validators, ValidatorSpec{Name: "validators.CanonicalUUIDValidator"})
	}
	return nil
}

// resourcePlanModifiers derives a's plan modifiers, typed from a.GoType:
// UseStateForUnknown() when a is both Optional and Computed, RequiresReplace()
// for a create-only input or when updates are unsupported. A Computed-only attribute gets
// neither, since the server may change such a value during apply.
// Role provenance distinguishes a create-only input from a mutable field.
func (b *treeBuilder) resourcePlanModifiers(a *Attribute, s *Schema, provenance *SchemaProvenance) []PlanModifierSpec {
	useStateForUnknown := a.Optional && a.Computed && !b.inResponseSet
	requiresReplace := provenance.InRequest && (b.updateUnsupported || provenance.CreateOnly)
	if !useStateForUnknown && !requiresReplace {
		return nil
	}
	var modifiers []PlanModifierSpec
	if useStateForUnknown {
		modifiers = append(modifiers, PlanModifierSpec{Name: PlanModifierPackage(a.GoType) + ".UseStateForUnknown"})
	}
	if requiresReplace {
		modifier := RequiresReplaceSpec(a.GoType)
		// Descendants get their own replacement modifiers. Compare only the
		// parent's structure so computed children becoming unknown do not make
		// an unchanged immutable object replace a resource on a mutable update.
		switch {
		case s.Kind == SchemaKindObject || s.Kind == SchemaKindOneOf:
			modifier.Name = "planmodifiers.RequiresReplaceObjectStructure"
		case a.TfType == "schema.ListNestedAttribute":
			modifier.Name = "planmodifiers.RequiresReplaceListStructure"
		}
		modifiers = append(modifiers, modifier)
	}
	return modifiers
}

// RequiresReplaceSpec is the RequiresReplace() plan modifier for an attribute
// of goType — the single spelling of that modifier.
func RequiresReplaceSpec(goType string) PlanModifierSpec {
	return PlanModifierSpec{Name: PlanModifierPackage(goType) + ".RequiresReplace"}
}

// PlanModifierPackage returns the planmodifier subpackage for goType, e.g.
// "types.String" -> "stringplanmodifier". Every GoType FrameworkType produces
// follows this convention.
func PlanModifierPackage(goType string) string {
	return strings.ToLower(FrameworkTypeName(goType)) + "planmodifier"
}

// FrameworkTypeName is goType without the "types." qualifier, the stem both
// framework subpackages and their Static<Type> constructors are named from.
func FrameworkTypeName(goType string) string {
	return strings.TrimPrefix(goType, "types.")
}

// oneOfModelName is the generated Go struct name for an envelope or variant.
// Deriving it from the envelope name rather than the use site lets two uses of
// one reusable union share a single model.
func oneOfModelName(name string) string { return name + "Model" }

// rootUnionOptional reports whether s is a union its own OpenAPI field left
// optional or nullable — the one presence fact a body root cannot read off an
// enclosing object's required list, having no enclosing object.
func rootUnionOptional(s *Schema) bool {
	return s.Kind == SchemaKindOneOf && s.OneOf != nil && (s.OneOf.Optional || s.OneOf.Nullable)
}
