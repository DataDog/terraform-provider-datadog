package model

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// ----------------------------------------------------------------------------
// Schema combination helpers
// ----------------------------------------------------------------------------

// MergeNormalizedSchemas intersects the constraints of a oneOf alternative with
// those declared adjacent to the oneOf keyword. Both must hold at once, so
// enums intersect and a kind/type/format conflict yields an Unsupported schema
// carrying the reason rather than an error, confining the failure to the one
// affected alternative.
func MergeNormalizedSchemas(variant, common *Schema) *Schema {
	if variant == nil {
		return common
	}
	if common == nil {
		return variant
	}
	if common.Kind == SchemaKindUnsupported {
		out := CloneSchema(common)
		out.WriteOnlySecret = out.WriteOnlySecret || variant.WriteOnlySecret
		if out.Description == "" {
			out.Description = variant.Description
		}
		return out
	}
	if variant.Kind == SchemaKindOneOf && variant.OneOf != nil {
		variant.WriteOnlySecret = variant.WriteOnlySecret || common.WriteOnlySecret
		for i := range variant.OneOf.Variants {
			variant.OneOf.Variants[i].Schema = MergeNormalizedSchemas(variant.OneOf.Variants[i].Schema, common)
			variant.OneOf.Variants[i].ValueWrapped = OneOfValueWrapped(variant.OneOf.Variants[i].Schema)
		}
		return variant
	}
	if variant.Kind == SchemaKindUnsupported {
		variant.WriteOnlySecret = variant.WriteOnlySecret || common.WriteOnlySecret
		if variant.UnsupportedReason != "" {
			return variant
		}
		if common.Description == "" {
			common.Description = variant.Description
		}
		return common
	}
	if variant.Kind != common.Kind {
		return &Schema{
			Kind:              SchemaKindUnsupported,
			Description:       variant.Description,
			WriteOnlySecret:   variant.WriteOnlySecret || common.WriteOnlySecret,
			UnsupportedReason: fmt.Sprintf("oneOf alternative kind %q conflicts with adjacent schema kind %q", variant.Kind, common.Kind),
		}
	}

	switch variant.Kind {
	case SchemaKindObject:
		if variant.Properties == nil {
			variant.Properties = make(map[string]*Schema)
		}
		for key, commonProperty := range common.Properties {
			if property, exists := variant.Properties[key]; exists {
				variant.Properties[key] = MergeNormalizedSchemas(property, commonProperty)
			} else {
				variant.Properties[key] = commonProperty
			}
		}
		variant.Required = sortedUniqueStrings(append(variant.Required, common.Required...))
	case SchemaKindArray, SchemaKindMap:
		variant.Items = MergeNormalizedSchemas(variant.Items, common.Items)
		// An intersection keeps every constraint either side declares.
		variant.UniqueItems = variant.UniqueItems || common.UniqueItems
	case SchemaKindPrimitive:
		if variant.Type != "" && common.Type != "" && variant.Type != common.Type {
			return &Schema{
				Kind:              SchemaKindUnsupported,
				Description:       variant.Description,
				WriteOnlySecret:   variant.WriteOnlySecret || common.WriteOnlySecret,
				UnsupportedReason: fmt.Sprintf("oneOf alternative type %q conflicts with adjacent type %q", variant.Type, common.Type),
			}
		}
		if variant.Type == "" {
			variant.Type = common.Type
		}
		if variant.Format != "" && common.Format != "" && variant.Format != common.Format {
			return &Schema{
				Kind:              SchemaKindUnsupported,
				Description:       variant.Description,
				WriteOnlySecret:   variant.WriteOnlySecret || common.WriteOnlySecret,
				UnsupportedReason: fmt.Sprintf("oneOf alternative format %q conflicts with adjacent format %q", variant.Format, common.Format),
			}
		}
		if variant.Format == "" {
			variant.Format = common.Format
		}
		switch {
		case len(variant.Enum) == 0:
			variant.Enum = append([]string(nil), common.Enum...)
		case len(common.Enum) > 0:
			intersection := intersectStrings(variant.Enum, common.Enum)
			if len(intersection) == 0 {
				return &Schema{
					Kind:              SchemaKindUnsupported,
					Description:       variant.Description,
					WriteOnlySecret:   variant.WriteOnlySecret || common.WriteOnlySecret,
					UnsupportedReason: "oneOf alternative enum has no values in common with adjacent enum",
				}
			}
			variant.Enum = intersection
		}
	}
	variant.Sensitive = variant.Sensitive || common.Sensitive
	variant.WriteOnlySecret = variant.WriteOnlySecret || common.WriteOnlySecret
	variant.HasDefault = variant.HasDefault || common.HasDefault
	variant.Default = variant.Default.Union(common.Default)
	IntersectValidationConstraints(variant, common)
	return variant
}

// Union folds another declaration for the same field into d, as each composed
// schema — an allOf branch, or a oneOf alternative and its common schema —
// contributes one. The first usable value wins and an equal repeat is
// harmless; two different values cancel out and leave a problem behind. The
// first problem seen survives, so the earliest declaration is reported.
func (d SchemaDefault) Union(other SchemaDefault) SchemaDefault {
	out := d
	if out.Problem == "" {
		out.Problem = other.Problem
	}
	switch {
	case other.Value == nil:
	case out.Value == nil:
		out.Value = other.Value
	case !out.Value.Equal(other.Value):
		out.Value = nil
		out.Problem = "conflicting defaults are declared by composed schemas"
	}
	return cloneSchemaDefault(out)
}

// cloneSchemaDefault detaches d's value so the copy can be mutated
// independently, matching CloneSchema's deep-copy contract.
func cloneSchemaDefault(d SchemaDefault) SchemaDefault {
	if d.Value != nil {
		value := *d.Value
		d.Value = &value
	}
	return d
}

// OneOfValueWrapped reports whether a oneOf alternative's Terraform variant
// model wraps its value in a single "value" field (primitive, array and map
// alternatives) rather than exposing its own fields directly (objects).
func OneOfValueWrapped(schema *Schema) bool {
	if schema == nil {
		return false
	}
	switch schema.Kind {
	case SchemaKindPrimitive, SchemaKindArray, SchemaKindMap:
		return true
	default:
		return false
	}
}

// CloneSchema returns a deep copy of s, including Items, Properties, Variants
// and OneOf.
func CloneSchema(s *Schema) *Schema {
	if s == nil {
		return nil
	}
	out := *s
	out.Default = cloneSchemaDefault(s.Default)
	out.Enum = append([]string(nil), s.Enum...)
	out.AdditionalPatterns = append([]string(nil), s.AdditionalPatterns...)
	out.MinLength = cloneInt64Ptr(s.MinLength)
	out.MaxLength = cloneInt64Ptr(s.MaxLength)
	out.MinItems = cloneInt64Ptr(s.MinItems)
	out.MaxItems = cloneInt64Ptr(s.MaxItems)
	out.MinProperties = cloneInt64Ptr(s.MinProperties)
	out.MaxProperties = cloneInt64Ptr(s.MaxProperties)
	out.Minimum = cloneFloat64Ptr(s.Minimum)
	out.Maximum = cloneFloat64Ptr(s.Maximum)
	out.ExclusiveMinimum = cloneFloat64Ptr(s.ExclusiveMinimum)
	out.ExclusiveMaximum = cloneFloat64Ptr(s.ExclusiveMaximum)
	out.Required = append([]string(nil), s.Required...)
	out.Items = CloneSchema(s.Items)
	if s.Properties != nil {
		out.Properties = make(map[string]*Schema, len(s.Properties))
		for name, child := range s.Properties {
			out.Properties[name] = CloneSchema(child)
		}
	}
	if s.Variants != nil {
		out.Variants = make([]*Schema, len(s.Variants))
		for i, variant := range s.Variants {
			out.Variants[i] = CloneSchema(variant)
		}
	}
	if s.OneOf != nil {
		oneOf := *s.OneOf
		oneOf.Variants = make([]OneOfVariant, len(s.OneOf.Variants))
		for i, variant := range s.OneOf.Variants {
			oneOf.Variants[i] = variant
			oneOf.Variants[i].Schema = CloneSchema(variant.Schema)
		}
		oneOf.Discriminator = cloneDiscriminator(s.OneOf.Discriminator)
		out.OneOf = &oneOf
	}
	return &out
}

func sortedUniqueStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	sort.Strings(values)
	return slices.Compact(values)
}

func intersectStrings(left, right []string) []string {
	allowed := make(map[string]struct{}, len(right))
	for _, value := range right {
		allowed[value] = struct{}{}
	}
	var intersection []string
	for _, value := range left {
		if _, ok := allowed[value]; ok {
			intersection = append(intersection, value)
		}
	}
	return sortedUniqueStrings(intersection)
}

// ----------------------------------------------------------------------------
// Resource schema merge
// ----------------------------------------------------------------------------

// SchemaMergeError reports a structural disagreement among the Create request,
// Update request and Read response bodies at one schema path: a differing
// Kind, primitive Type, or Format. An array/map element conflict surfaces as
// this same error one recursion deeper, at the "[]"/"{}" path.
type SchemaMergeError struct {
	// Path is the schema path where the bodies disagree, dot-delimited from
	// the merged tree's root, with "[]"/"{}" for an array/map element.
	Path string
	// Aspect names what disagreed: "kind", "type", or "format".
	Aspect string
	// Left and Right are the two conflicting spellings, e.g. "object" and
	// "primitive", or "string" and "integer".
	Left, Right string
}

func (e *SchemaMergeError) Error() string {
	return fmt.Sprintf("model: resource schema merge conflict at %q: %s %q vs %q", e.Path, e.Aspect, e.Left, e.Right)
}

// WriteOnlyLifecycleError reports an Update-only secret that Create cannot
// configure. Create-only secrets instead force replacement on change.
type WriteOnlyLifecycleError struct {
	Path        string
	MissingRole string
}

// SchemaDefaultError reports an unusable request default at one correlated
// resource field. Role names the request the problem was found in, and is
// empty when Reason already describes both sides. Secret defaults are outside
// the feature and never enter validation, so no value here is sensitive.
type SchemaDefaultError struct {
	Artifact string
	Path     string
	Role     string
	Reason   string
}

func (e *SchemaDefaultError) Error() string {
	prefix := fmt.Sprintf("model: resource %q has an invalid default at %q", e.Artifact, e.Path)
	if e.Role != "" {
		prefix += " in the " + e.Role + " request"
	}
	return prefix + ": " + e.Reason
}

func (e *WriteOnlyLifecycleError) Error() string {
	return fmt.Sprintf(
		"model: write-only field %q is missing from the %s request; write-only fields must be accepted by Create",
		e.Path,
		e.MissingRole,
	)
}

// MergeResourceSchema unions the Create request, Update request and Read
// response bodies of group into one Schema tree, stamping Provenance at every
// correlated position. Nodes correlate by property name at equal depth from
// each body's root; a OneOf/Unsupported/RefCycle/DepthExceeded node instead has
// its subtree cloned verbatim from the preferred side (see mergeVerbatim).
// group.Search and the Create/Update responses are never read: a field only
// they carry would become Computed state refresh can never repopulate. Assumes
// group.Create and group.Read resolve.
func MergeResourceSchema(group *ResolvedGroup) (*Schema, []Diagnostic, error) {
	var updateRequest *Schema
	if group.Update != nil {
		updateRequest = group.Update.RequestSchema
	}

	m := &resourceMerger{
		artifact:        resourceArtifactName(group),
		warnedWriteOnly: make(map[string]struct{}),
	}
	merged, err := m.mergeNode(group.Create.RequestSchema, updateRequest, group.Read.ResponseSchema, false, false, "")
	if err != nil {
		return nil, nil, err
	}
	return merged, m.diagnostics, nil
}

// resourceMerger accumulates the info diagnostics raised while walking the
// three bodies.
type resourceMerger struct {
	artifact        string
	diagnostics     []Diagnostic
	warnedWriteOnly map[string]struct{}
	// createAbsentDepth counts enclosing oneOf alternatives Create does not
	// list. Beneath one, Create's schema is nil because the whole alternative
	// is unavailable, not because it omitted a write-only field.
	createAbsentDepth int
}

func resourceArtifactName(group *ResolvedGroup) string {
	for _, operation := range []*Operation{group.Create, group.Update, group.Read, group.Delete, group.Search} {
		if operation != nil && operation.Tracking != nil && operation.Tracking.ArtifactName != "" {
			return operation.Tracking.ArtifactName
		}
	}
	return ""
}

// writeOnlyMetadata selects generated write-only behavior only from request
// roles. Sensitivity remains an independent cosmetic field, and a response-only
// writeOnly marker therefore cannot opt a resource or data source into generated
// write-only handling.
func (m *resourceMerger) writeOnlyMetadata(
	create, update, read *Schema,
	createRequired, updateRequired bool,
	path string,
) (writeOnly, requiredOnCreate, requiredOnUpdate bool, description string) {
	writeOnly = create != nil && create.WriteOnlySecret || update != nil && update.WriteOnlySecret
	if !writeOnly {
		return false, false, false, ""
	}
	requiredOnCreate = create != nil && createRequired
	requiredOnUpdate = update != nil && updateRequired
	for _, request := range []*Schema{create, update} {
		if request != nil && request.WriteOnlySecret && request.Description != "" {
			description = request.Description
			break
		}
	}
	if read != nil {
		m.warnWriteOnlyResponseConflict(path)
	}
	return writeOnly, requiredOnCreate, requiredOnUpdate, description
}

func (m *resourceMerger) warnWriteOnlyResponseConflict(path string) {
	key := m.artifact + "\x00" + path
	if _, exists := m.warnedWriteOnly[key]; exists {
		return
	}
	m.warnedWriteOnly[key] = struct{}{}
	m.diagnostics = append(m.diagnostics, Diagnostic{
		Severity: SeverityWarning,
		Message: fmt.Sprintf(
			"resource %q: request write-only field %q is also present in the Read response; suppressing response mapping",
			m.artifact,
			path,
		),
	})
}

// mergeNode combines the three bodies' schemas at one correlated tree
// position. create/update/read are nil when that body does not reach this
// position; createRequired and updateRequired are fixed independently by the
// caller from each enclosing request object's Required list (a node cannot
// answer either fact about itself).
func (m *resourceMerger) mergeNode(create, update, read *Schema, createRequired, updateRequired bool, path string) (*Schema, error) {
	// readOnly properties may be reused in request components, but are not
	// accepted inputs. Remove those roles before deriving presence, defaults,
	// and replacement behavior, including every descendant of a read-only node.
	if create != nil && create.ReadOnly {
		create = nil
	}
	if update != nil && update.ReadOnly {
		update = nil
	}
	if create == nil && update == nil && read == nil {
		return nil, nil
	}
	if update != nil && update.WriteOnlySecret && create == nil && m.createAbsentDepth == 0 {
		return nil, &WriteOnlyLifecycleError{Path: path, MissingRole: "Create"}
	}
	if err := m.validateRequestDefault(create, update, path); err != nil {
		return nil, err
	}
	kind, err := kindConflict(create, update, read, path)
	if err != nil {
		return nil, err
	}
	switch kind {
	case SchemaKindObject:
		return m.mergeObject(create, update, read, createRequired, updateRequired, path)
	case SchemaKindArray, SchemaKindMap:
		return m.mergeCollection(kind, create, update, read, createRequired, updateRequired, path)
	case SchemaKindPrimitive:
		return m.mergePrimitive(create, update, read, createRequired, updateRequired, path)
	case SchemaKindOneOf:
		return m.mergeOneOf(create, update, read, createRequired, updateRequired, path)
	default:
		// Unsupported, RefCycle, DepthExceeded: nothing under such a node is
		// representable, so there is no subtree worth correlating — the merged node
		// is the preferred side's clone.
		return m.mergeVerbatim(create, update, read, createRequired, updateRequired, path)
	}
}

// validateRequestDefault applies the lifecycle policy before the Create value
// is copied onto the merged schema. Create is authoritative. An Update-only
// default is ignored; when Create has a usable value, Update may omit it or
// repeat it, but may not supply an invalid or different value.
func (m *resourceMerger) validateRequestDefault(create, update *Schema, path string) error {
	if create == nil || create.Sensitive || create.WriteOnlySecret ||
		update != nil && (update.Sensitive || update.WriteOnlySecret) {
		return nil
	}
	fail := func(role, reason string) error {
		return &SchemaDefaultError{Artifact: m.artifact, Path: path, Role: role, Reason: reason}
	}
	if create.Default.Problem != "" {
		return fail("Create", create.Default.Problem)
	}
	if create.Default.Value == nil || update == nil {
		return nil
	}
	if update.Default.Problem != "" {
		return fail("Update", update.Default.Problem)
	}
	if update.Default.Value != nil && !create.Default.Value.Equal(update.Default.Value) {
		return fail("", fmt.Sprintf(
			"Create default %s conflicts with Update default %s",
			create.Default.Value.GoExpr(),
			update.Default.Value.GoExpr(),
		))
	}
	return nil
}

func (m *resourceMerger) mergeObject(create, update, read *Schema, createRequired, updateRequired bool, path string) (*Schema, error) {
	// Each body's required list is consulted once per property, so index both
	// up front rather than rescanning the slices for every key.
	createRequiredKeys := requiredKeySet(create)
	updateRequiredKeys := requiredKeySet(update)

	properties := make(map[string]*Schema)
	for _, key := range unionObjectKeys(create, update, read) {
		var childCreate, childUpdate, childRead *Schema
		childCreateRequired := false
		childUpdateRequired := false
		if create != nil {
			childCreate = create.Properties[key]
			_, childCreateRequired = createRequiredKeys[key]
		}
		if update != nil {
			childUpdate = update.Properties[key]
			_, childUpdateRequired = updateRequiredKeys[key]
		}
		if read != nil {
			childRead = read.Properties[key]
		}
		child, err := m.mergeNode(childCreate, childUpdate, childRead, childCreateRequired, childUpdateRequired, ChildPath(path, key))
		if err != nil {
			return nil, err
		}
		if child != nil {
			properties[key] = child
		}
	}
	return m.stampCommon(&Schema{
		Kind:       SchemaKindObject,
		Properties: properties,
		Required:   requiredFromCreate(create),
	}, create, update, read, createRequired, updateRequired, path), nil
}

// requiredKeySet indexes a body's Required list for O(1) membership tests. A
// nil body yields a nil set, which reads as "requires nothing".
func requiredKeySet(s *Schema) map[string]struct{} {
	if s == nil {
		return nil
	}
	keys := make(map[string]struct{}, len(s.Required))
	for _, key := range s.Required {
		keys[key] = struct{}{}
	}
	return keys
}

// stampCommon fills the fields every merged node carries whatever its kind: the
// cosmetic trio (RefName, Description, Enum, Sensitive), the request-side
// component name, the write-only quartet, and the provenance stamp. It returns
// out, so a merge can construct its kind-specific fields and stamp the rest in
// one expression.
func (m *resourceMerger) stampCommon(out, create, update, read *Schema, createRequired, updateRequired bool, path string) *Schema {
	out.RefName, out.Description, out.Enum, out.Sensitive = m.cosmeticFields(create, update, read, path)
	out.RequestRefName = pickRequestRefName(create, update)
	out.WriteOnlySecret, out.SecretRequiredOnCreate, out.SecretRequiredOnUpdate, out.WriteOnlyDescription =
		m.writeOnlyMetadata(create, update, read, createRequired, updateRequired, path)
	out.Provenance = stampProvenance(create, update, read, createRequired, out.WriteOnlySecret)
	if create != nil {
		out.HasDefault = create.HasDefault
		out.Default = cloneSchemaDefault(create.Default)
	}
	return out
}

func (m *resourceMerger) mergeCollection(kind SchemaKind, create, update, read *Schema, createRequired, updateRequired bool, path string) (*Schema, error) {
	var childCreate, childUpdate, childRead *Schema
	if create != nil {
		childCreate = create.Items
	}
	if update != nil {
		childUpdate = update.Items
	}
	if read != nil {
		childRead = read.Items
	}
	suffix := "[]"
	if kind == SchemaKindMap {
		suffix = "{}"
	}
	// An array/map element has no name of its own to appear in a parent's
	// Required list, so it is never itself request-required.
	items, err := m.mergeNode(childCreate, childUpdate, childRead, false, false, ChildPath(path, suffix))
	if err != nil {
		return nil, err
	}
	m.elementFormatPresence(childCreate, childUpdate, childRead, items, ChildPath(path, suffix))
	var unique bool
	if kind == SchemaKindArray && items.Kind != SchemaKindObject && items.Kind != SchemaKindOneOf {
		unique = m.uniqueItems(create, update, read, path)
	}
	out := &Schema{
		Kind:        kind,
		Items:       items,
		UniqueItems: unique,
	}
	m.reconcileValidationConstraints(out, create, update, path)
	return m.stampCommon(out, create, update, read, createRequired, updateRequired, path), nil
}

// elementFormatPresence records a warning when a primitive collection element
// declares a format in some bodies and none in others (for example, Create and
// Update send plain strings while Read returns `format: uuid`). The merge keeps
// the declared format for every role, so the request and state conversions
// follow it even where the SDK's type for that body is the plain Go type, which
// can break the generated code.
func (m *resourceMerger) elementFormatPresence(create, update, read, merged *Schema, path string) {
	if merged == nil || merged.Kind != SchemaKindPrimitive || merged.Format == "" {
		return
	}
	var with, without []string
	for _, b := range []struct {
		name   string
		schema *Schema
	}{{"create", create}, {"update", update}, {"read", read}} {
		switch {
		case b.schema == nil:
		case b.schema.Format == "":
			without = append(without, b.name)
		default:
			with = append(with, b.name)
		}
	}
	if len(without) == 0 {
		return
	}
	m.diagnostics = append(m.diagnostics, Diagnostic{
		Severity: SeverityWarning,
		Message: fmt.Sprintf(
			"resource schema merge: collection element at %q declares format %q in the %s body but no format in the %s body — the generated conversion uses %q for every body, which may not match the SDK type; declare the same format on every body",
			path, merged.Format, strings.Join(with, "/"), strings.Join(without, "/"), merged.Format,
		),
	})
}

// uniqueItems reports whether every present body declares the array
// `uniqueItems: true`. A set is only sound when each side agrees: a request
// may promise uniqueness the response does not, and a response with duplicate
// members cannot be stored in a Terraform set. A disagreement keeps the list
// and records one info diagnostic naming the path.
func (m *resourceMerger) uniqueItems(create, update, read *Schema, path string) bool {
	present := presentSchemas(create, update, read)
	unique, declared := true, false
	for _, s := range present {
		unique = unique && s.UniqueItems
		declared = declared || s.UniqueItems
	}
	if declared && !unique {
		m.diagnostics = append(m.diagnostics, Diagnostic{
			Severity: SeverityInfo,
			Message: fmt.Sprintf(
				"resource schema merge: the create/update/read bodies disagree on uniqueItems at %q — emitting a list; declare uniqueItems: true on every body to emit a set",
				path,
			),
		})
	}
	return unique && len(present) > 0
}

func (m *resourceMerger) mergePrimitive(create, update, read *Schema, createRequired, updateRequired bool, path string) (*Schema, error) {
	present := presentSchemas(create, update, read)
	typ, err := reconcileField(path, "type", present, func(s *Schema) string { return s.Type })
	if err != nil {
		return nil, err
	}
	format, err := reconcileField(path, "format", present, func(s *Schema) string { return s.Format })
	if err != nil {
		return nil, err
	}
	out := &Schema{
		Kind:   SchemaKindPrimitive,
		Type:   typ,
		Format: format,
	}
	m.reconcileValidationConstraints(out, create, update, path)
	return m.stampCommon(out, create, update, read, createRequired, updateRequired, path), nil
}

func (m *resourceMerger) mergeVerbatim(create, update, read *Schema, createRequired, updateRequired bool, path string) (*Schema, error) {
	out := CloneSchema(preferredSchema(create, update, read))
	return m.stampCommon(out, create, update, read, createRequired, updateRequired, path), nil
}

// pickRequestRefName returns the Create body's component name at this node,
// falling back to Update's. Unlike RefName it never prefers Read: a response
// component is routinely named differently from the request one for the same
// field ("...Request" vs "...Response"), so Read's name cannot substitute.
func pickRequestRefName(create, update *Schema) string {
	if create != nil && create.RefName != "" {
		return create.RefName
	}
	if update != nil && update.RefName != "" {
		return update.RefName
	}
	return ""
}

// cosmeticFields reconciles the four cosmetic fields — RefName and Description
// favoring the Read response, Enum members unioned (never intersected: a
// validator must accept everything the response can return), Sensitive the
// disjunction — and records one info Diagnostic when the present bodies
// actually disagreed on any of them.
func (m *resourceMerger) cosmeticFields(create, update, read *Schema, path string) (refName, description string, enum []string, sensitive bool) {
	var refDisagree, descDisagree, enumDisagree, sensDisagree bool
	refName, refDisagree = pickString(func(s *Schema) string { return s.RefName }, create, update, read)
	description, descDisagree = pickString(func(s *Schema) string { return s.Description }, create, update, read)
	enum, enumDisagree = unionEnum(create, update, read)
	sensitive, sensDisagree = anySensitive(create, update, read)

	if refDisagree || descDisagree || enumDisagree || sensDisagree {
		m.diagnostics = append(m.diagnostics, Diagnostic{
			Severity: SeverityInfo,
			Message: fmt.Sprintf(
				"resource schema merge: reconciled a cosmetic difference between the create/update/read bodies at %q — favoring the read response for name/description, unioning enum members, OR-ing sensitive",
				path,
			),
		})
	}
	return refName, description, enum, sensitive
}

func stampProvenance(create, update, read *Schema, createRequired, writeOnly bool) *SchemaProvenance {
	return &SchemaProvenance{
		NullableInCreate: create != nil && create.Nullable,
		NullableInUpdate: update != nil && update.Nullable,
		InRequest:        create != nil || update != nil,
		CreateOnly:       create != nil && update == nil,
		RequestRequired:  createRequired,
		InResponse:       read != nil && !writeOnly,
	}
}

// kindConflict reports the Kind every present (non-nil) body agrees on, or a
// SchemaMergeError naming the two conflicting spellings.
func kindConflict(create, update, read *Schema, path string) (SchemaKind, error) {
	present := presentSchemas(create, update, read)
	kind, err := reconcileField(path, "kind", present, func(s *Schema) string { return string(s.Kind) })
	if err != nil {
		return "", err
	}
	return SchemaKind(kind), nil
}

// reconcileField picks the one value every present body that sets it agrees
// on for a structural aspect ("kind", "type", or "format") — skipping a body
// that doesn't set it at all — and returns a SchemaMergeError naming both
// spellings the moment two present bodies disagree.
func reconcileField(path, aspect string, present []*Schema, get func(*Schema) string) (string, error) {
	var value string
	for _, s := range present {
		switch v := get(s); {
		case v == "":
		case value == "":
			value = v
		case v != value:
			return "", &SchemaMergeError{Path: path, Aspect: aspect, Left: value, Right: v}
		}
	}
	return value, nil
}

func presentSchemas(create, update, read *Schema) []*Schema {
	var out []*Schema
	if create != nil {
		out = append(out, create)
	}
	if update != nil {
		out = append(out, update)
	}
	if read != nil {
		out = append(out, read)
	}
	return out
}

func unionObjectKeys(create, update, read *Schema) []string {
	seen := make(map[string]struct{})
	for _, s := range presentSchemas(create, update, read) {
		for key := range s.Properties {
			seen[key] = struct{}{}
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// ChildPath joins parent and child into a dot-delimited schema path, e.g.
// "data.attributes.name", except when child is the array/map element marker
// ("[]"/"{}"), which appends without a dot.
func ChildPath(parent, child string) string {
	if parent == "" {
		return child
	}
	if child == "[]" || child == "{}" {
		return parent + child
	}
	return parent + "." + child
}

func requiredFromCreate(create *Schema) []string {
	if create == nil {
		return nil
	}
	return sortedUniqueStrings(append([]string(nil), create.Required...))
}

// preferenceOrder returns Read, Create, Update in that order — read wins a
// disagreement, else create, else update. An entry is nil when that side is
// absent.
func preferenceOrder(create, update, read *Schema) [3]*Schema {
	return [3]*Schema{read, create, update}
}

// preferredSchema returns the first present side in preferenceOrder.
func preferredSchema(create, update, read *Schema) *Schema {
	for _, s := range preferenceOrder(create, update, read) {
		if s != nil {
			return s
		}
	}
	return nil
}

// pickString returns get's value, preferring the Read side, then Create, then
// Update, skipping an empty value even from the preferred side. disagreed
// reports whether the present sides actually carried more than one distinct
// non-empty value, so the caller knows whether a reconciliation happened or
// every side already agreed.
func pickString(get func(*Schema) string, create, update, read *Schema) (value string, disagreed bool) {
	seen := map[string]bool{}
	for _, s := range presentSchemas(create, update, read) {
		if v := get(s); v != "" {
			seen[v] = true
		}
	}
	disagreed = len(seen) > 1
	for _, s := range preferenceOrder(create, update, read) {
		if s == nil {
			continue
		}
		if v := get(s); v != "" {
			return v, disagreed
		}
	}
	return "", disagreed
}

// unionEnum unions the Enum members of every present side. disagreed reports
// whether at least two sides carried enum members and at least one of them was
// missing a member another side had.
func unionEnum(create, update, read *Schema) (values []string, disagreed bool) {
	var all []string
	withEnum := 0
	// A side's deduped enum is a subset of the union by construction, so a side
	// smaller than the union is missing a member another side had; tracking the
	// largest here avoids re-deduping every side in a second pass.
	maxDeduped := 0
	for _, s := range presentSchemas(create, update, read) {
		if len(s.Enum) == 0 {
			continue
		}
		withEnum++
		all = append(all, s.Enum...)
		if n := len(sortedUniqueStrings(slices.Clone(s.Enum))); n > maxDeduped {
			maxDeduped = n
		}
	}
	values = sortedUniqueStrings(all)
	if withEnum < 2 {
		return values, false
	}
	return values, maxDeduped != len(values)
}

func anySensitive(create, update, read *Schema) (sensitive, disagreed bool) {
	var sawTrue, sawFalse bool
	for _, s := range presentSchemas(create, update, read) {
		if s.Sensitive {
			sawTrue = true
		} else {
			sawFalse = true
		}
	}
	return sawTrue, sawTrue && sawFalse
}

// ----------------------------------------------------------------------------
// oneOf merge
// ----------------------------------------------------------------------------

// OneOfMergeError reports a union the Create request, Update request and Read
// response bodies describe in ways that cannot be correlated into one
// Terraform envelope: a request lists an alternative the Read response cannot
// return, the bodies otherwise list alternatives that do not line up even
// after their CRUD-role suffixes are removed, or one body names two
// alternatives that collapse onto the same stripped name.
type OneOfMergeError struct {
	// Path is the union's schema path in the merged tree.
	Path string
	// Reason states what could not be correlated.
	Reason string
	// Create, Update and Read are each body's alternatives as that body spells
	// them, sorted; nil when the body does not reach this node. Deliberately the
	// pre-strip names, so the message shows what the specification says.
	Create, Update, Read []string
}

func (e *OneOfMergeError) Error() string {
	return fmt.Sprintf(
		"model: resource schema merge cannot correlate the oneOf at %q: %s (create: %v, update: %v, read: %v)",
		e.Path, e.Reason, e.Create, e.Update, e.Read)
}

// mergeOneOf unions the three bodies' spellings of one union. Unlike the other
// non-object kinds it is deep-merged, because its alternatives are objects
// whose properties differ by role exactly as a nested object's do (a password
// required on Create, optional on Update, absent on the response), so each
// correlated alternative goes back through mergeNode and comes out with
// Provenance at every property. The name alternatives correlate under is also
// the name the variant block is published under, so the two cannot drift. The
// SDK binding stays the preferred (Read) body's, as RefName does.
func (m *resourceMerger) mergeOneOf(create, update, read *Schema, createRequired, updateRequired bool, path string) (*Schema, error) {
	// A node classified oneOf but carrying no normalized union has no
	// alternatives to correlate. That defect is reported elsewhere with its own
	// actionable message, so hand it on untouched.
	for _, s := range presentSchemas(create, update, read) {
		if s.OneOf == nil {
			return m.mergeVerbatim(create, update, read, createRequired, updateRequired, path)
		}
	}

	sides, names, err := correlateOneOf(create, update, read, path)
	if err != nil {
		return nil, err
	}
	// The preferred body does not change per alternative — only the lookup key
	// does — so resolve it once.
	preferred := sides.preferred()

	spec := &OneOfSpec{Variants: make([]OneOfVariant, 0, len(names))}
	for _, name := range names {
		altCreate, altUpdate, altRead := sides.create[name].Schema, sides.update[name].Schema, sides.read[name].Schema
		if altCreate == nil && altUpdate == nil && altRead == nil {
			// mergeNode has no side to prefer and would clone nil.
			return nil, &OneOfMergeError{
				Path:   path,
				Reason: fmt.Sprintf("alternative %q has no normalized schema in any body", name),
			}
		}
		// A nil side is a body that never reaches the union: no opinion.
		_, onCreate := sides.create[name]
		_, onUpdate := sides.update[name]
		absentOnCreate := sides.create != nil && !onCreate
		absentOnUpdate := sides.update != nil && !onUpdate
		merged, err := m.mergeAlternative(altCreate, altUpdate, altRead, absentOnCreate, ChildPath(path, name))
		if err != nil {
			return nil, err
		}
		source := preferred[name]
		spec.Variants = append(spec.Variants, OneOfVariant{
			TFName:         name,
			GoName:         SdkName(name),
			Schema:         merged,
			RefName:        source.RefName,
			SDKField:       source.SDKField,
			SDKConstructor: source.SDKConstructor,
			SDKPointer:     source.SDKPointer,
			ValueWrapped:   OneOfValueWrapped(merged),
			AbsentOnCreate: absentOnCreate,
			AbsentOnUpdate: absentOnUpdate,
		})
	}

	preferredSpec := preferredSchema(create, update, read).OneOf
	// Name is the envelope's generated-model identity, stripped for the same
	// reason a variant's block name is: a resource that later gains an Update
	// endpoint must not rename a struct it already emitted.
	spec.Name = StripOneOfRoleSuffix(preferredSpec.Name)
	spec.Path = preferredSpec.Path
	spec.RefName = preferredSpec.RefName
	spec.SDKType = preferredSpec.SDKType
	spec.Discriminator = cloneDiscriminator(preferredSpec.Discriminator)
	// Absence is permitted wherever any body permits it: a union the Read
	// response may omit must not make refresh fail. The Create body's own
	// requirement travels separately, in the enclosing object's required list.
	for _, s := range presentSchemas(create, update, read) {
		spec.Optional = spec.Optional || s.OneOf.Optional
		spec.Nullable = spec.Nullable || s.OneOf.Nullable
	}

	return m.stampCommon(&Schema{
		Kind:  SchemaKindOneOf,
		OneOf: spec,
	}, create, update, read, createRequired, updateRequired, path), nil
}

// mergeAlternative merges one correlated alternative, recording for the walk
// beneath it whether Create omits it entirely. An alternative is a
// choice, never an entry in an enclosing object's required list, so it is
// never itself request-required.
func (m *resourceMerger) mergeAlternative(create, update, read *Schema, absentOnCreate bool, path string) (*Schema, error) {
	if absentOnCreate {
		m.createAbsentDepth++
		defer func() { m.createAbsentDepth-- }()
	}
	return m.mergeNode(create, update, read, false, false, path)
}

// correlateOneOf lines the three bodies' alternatives up under one name each,
// returning a create/update/read triple of name-keyed alternatives plus the
// sorted names they agreed on. A nil map is a body that does not reach the
// union. The bodies' own names are tried first, since a spelling every body
// shares is already role-independent; only if they disagree is
// StripOneOfRoleSuffix applied, to every side at once so the comparison stays
// symmetric. The stripped pass also accepts requests that list only some of
// the alternatives, as long as the Read response lists every one of them: an
// API may accept an alternative on Update only, but refresh must be able to
// read back whatever a request can send.
func correlateOneOf(create, update, read *Schema, path string) (sides oneOfSides, names []string, err error) {
	for _, strip := range []bool{false, true} {
		if sides, err = indexOneOfSides(create, update, read, path, strip); err != nil {
			return sides, nil, err
		}
		if names = sides.names(); sides.agree(len(names)) || strip && sides.readListsAll(len(names)) {
			return sides, names, nil
		}
	}
	reason := "the bodies that reach this union do not list the same alternatives, " +
		"even after their CRUD-role suffixes are removed"
	if missing := sides.missingFromRead(); len(missing) > 0 {
		reason = fmt.Sprintf("alternative(s) %q are accepted on a request but missing from the Read response, "+
			"so refresh could not read them back", missing)
	}
	return sides, nil, &OneOfMergeError{
		Path:   path,
		Reason: reason,
		Create: alternativeNames(create),
		Update: alternativeNames(update),
		Read:   alternativeNames(read),
	}
}

// oneOfSides holds the three bodies' alternatives keyed by the name they are
// being correlated under. A nil map is a body that does not reach the union —
// "no opinion", not "no alternatives".
type oneOfSides struct{ create, update, read map[string]OneOfVariant }

func indexOneOfSides(create, update, read *Schema, path string, strip bool) (oneOfSides, error) {
	var sides oneOfSides
	var err error
	if sides.create, err = oneOfAlternativesByName(create, path, strip); err != nil {
		return sides, err
	}
	if sides.update, err = oneOfAlternativesByName(update, path, strip); err != nil {
		return sides, err
	}
	sides.read, err = oneOfAlternativesByName(read, path, strip)
	return sides, err
}

// preferred returns the body whose alternatives supply the merged node's
// cosmetic and SDK-facing fields: Read, then Create, then Update — the same
// rule preferenceOrder states for schemas.
func (s oneOfSides) preferred() map[string]OneOfVariant {
	switch {
	case s.read != nil:
		return s.read
	case s.create != nil:
		return s.create
	default:
		return s.update
	}
}

// names is every alternative any body carries, sorted so the merged variant
// order cannot depend on which body was walked first.
func (s oneOfSides) names() []string {
	all := map[string]struct{}{}
	for _, side := range []map[string]OneOfVariant{s.create, s.update, s.read} {
		for name := range side {
			all[name] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(all))
}

// agree reports whether every body that reaches the union carries all of the
// alternatives. Each side's names are unique by construction, so having the
// full count is the same as having the full set.
func (s oneOfSides) agree(total int) bool {
	for _, side := range []map[string]OneOfVariant{s.create, s.update, s.read} {
		if side != nil && len(side) != total {
			return false
		}
	}
	return true
}

// readListsAll reports whether the Read response reaches the union and carries
// every alternative any body does, so each request's alternatives are a subset
// of Read's.
func (s oneOfSides) readListsAll(total int) bool {
	return s.read != nil && len(s.read) == total
}

// missingFromRead returns, sorted, the alternatives a request lists but a Read
// response that reaches the union does not; nil when Read does not reach it.
func (s oneOfSides) missingFromRead() []string {
	if s.read == nil {
		return nil
	}
	missing := map[string]struct{}{}
	for _, side := range []map[string]OneOfVariant{s.create, s.update} {
		for name := range side {
			if _, ok := s.read[name]; !ok {
				missing[name] = struct{}{}
			}
		}
	}
	return slices.Sorted(maps.Keys(missing))
}

// oneOfAlternativesByName indexes one body's alternatives by name, optionally
// role-stripped, rejecting a body whose own alternatives collapse onto one
// name — two spellings of one variant block cannot both be published.
func oneOfAlternativesByName(s *Schema, path string, strip bool) (map[string]OneOfVariant, error) {
	if s == nil {
		return nil, nil
	}
	out := make(map[string]OneOfVariant, len(s.OneOf.Variants))
	for _, variant := range s.OneOf.Variants {
		name := variant.TFName
		if strip {
			name = StripOneOfRoleSuffix(name)
		}
		if _, duplicate := out[name]; duplicate {
			return nil, &OneOfMergeError{
				Path:   path,
				Reason: fmt.Sprintf("one body has two alternatives whose role-independent name is %q", name),
			}
		}
		out[name] = variant
	}
	return out, nil
}

// alternativeNames lists one body's alternatives as that body spells them,
// for a diagnostic. Nil when the body does not reach the union.
func alternativeNames(s *Schema) []string {
	if s == nil || s.OneOf == nil {
		return nil
	}
	names := make([]string, 0, len(s.OneOf.Variants))
	for _, variant := range s.OneOf.Variants {
		names = append(names, variant.TFName)
	}
	return sortedUniqueStrings(names)
}

// cloneDiscriminator deep-copies a union's discriminator so the merged spec
// does not share a Mapping with the body it was preferred from.
func cloneDiscriminator(d *OneOfDiscriminator) *OneOfDiscriminator {
	if d == nil {
		return nil
	}
	out := *d
	if d.Mapping != nil {
		out.Mapping = make(map[string]string, len(d.Mapping))
		for key, value := range d.Mapping {
			out.Mapping[key] = value
		}
	}
	return &out
}
