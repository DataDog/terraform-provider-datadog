package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// BuildArtifact wraps a tracked Operation into an *Artifact and resolves its SDK
// call bindings, setting Name/Kind/SourceFile plus Lifecycle.IdStrategy and the
// SDK calls its kind implies. A singular data source resolves its one record by
// id, by search, or by both, depending on which group operations are declared;
// a plural one lists. A resource resolves the full CRUD set and leaves Schema to
// buildResourceArtifact.
func BuildArtifact(op *Operation) (*Artifact, error) {
	if op == nil || op.Tracking == nil {
		return nil, fmt.Errorf("model: BuildArtifact requires a tracked operation")
	}
	if len(op.Tracking.ExcludeFields) > 0 && op.Tracking.ArtifactKind != ArtifactKindResource {
		return nil, fmt.Errorf("model: exclude_fields is only supported on resources")
	}
	if op.GenerationError != nil {
		return nil, op.GenerationError
	}
	artifact, err := buildArtifact(op)
	if err != nil {
		return nil, err
	}
	identityValidators, diags := buildIdentityValidators(op, artifact)
	artifact.IdentityValidators = identityValidators
	artifact.Diagnostics = append(artifact.Diagnostics, diags...)
	// A group reference naming an operationId the spec does not declare is an
	// author error worth reporting even when the artifact still builds.
	if diags := unresolvedGroupDiagnostics(op); len(diags) > 0 {
		artifact.Diagnostics = append(diags, artifact.Diagnostics...)
	}
	artifact.UnstableOperations = unstableOperationKeys(op)
	return artifact, nil
}

// buildIdentityValidators preserves constraints for inputs rendered outside the
// ordinary attribute tree. Use Create's own ID schema for caller-assigned names:
// Update and Read describe the canonical API ID, which may be different.
func buildIdentityValidators(op *Operation, artifact *Artifact) ([]ValidatorSpec, []Diagnostic) {
	if artifact.Lifecycle == nil {
		return nil, nil
	}
	var schema *Schema
	path := "id"
	if artifact.Kind == ArtifactKindResource {
		create := artifact.Lifecycle.Create
		if create == nil || !create.RequestDeclaresID || create.RequestIDReadOnly {
			return nil, nil
		}
		if data := envelopeData(op.ResolvedGroup.Create.RequestSchema); data != nil {
			schema = data.Properties["id"]
		}
		path = "name"
	} else if artifact.Cardinality != CardinalityPlural && artifact.Lifecycle.Read != nil {
		for _, arg := range artifact.Lifecycle.Read.Arguments {
			if arg.TFName == "id" {
				schema = arg.Schema
				break
			}
		}
	}
	// Terraform identity inputs are strings even when their SDK argument is
	// numeric. Numeric validators cannot be attached to a StringAttribute.
	if schema == nil || schema.Kind != SchemaKindPrimitive || schema.Type != "string" {
		return nil, nil
	}
	return BuildPrimitiveValidators(schema, path)
}

// UnstableOperationKey is the identifier the SDK gates a beta endpoint on:
// the API version segment of its path joined to its operationId, e.g.
// "v2.GetTwilioIntegrationAccount". It is the same spelling
// SetUnstableOperationEnabled takes.
func UnstableOperationKey(op *Operation) string {
	return versionSegment(op.Path) + "." + op.OperationId
}

// unstableOperationKeys collects the x-unstable operations an artifact calls,
// sorted and deduplicated. It reads the resolved group rather than the built
// lifecycle, since a group role may resolve to an operation the artifact's kind
// binds no call for, and counts the annotated operation itself whether or not
// the group names it. Kind-agnostic: an x-unstable GET is gated like a create.
func unstableOperationKeys(op *Operation) []string {
	seen := map[string]struct{}{}
	add := func(o *Operation) {
		if o != nil && o.Unstable {
			seen[UnstableOperationKey(o)] = struct{}{}
		}
	}
	add(op)
	for _, role := range op.ResolvedGroup.Operations() {
		add(role)
	}
	if len(seen) == 0 {
		return nil
	}
	keys := slices.Collect(maps.Keys(seen))
	slices.Sort(keys)
	return keys
}

// buildArtifact selects the builder for op's kind, cardinality and lookup shape.
// Kind is tested first: cardinality describes how a data source resolves its
// records and says nothing about a resource, which always maps to exactly one.
func buildArtifact(op *Operation) (*Artifact, error) {
	if op.Tracking.ArtifactKind == ArtifactKindResource {
		return buildResourceArtifact(op)
	}
	if op.Tracking.Cardinality == CardinalityPlural {
		return buildPluralArtifact(op)
	}

	g := op.Tracking.Group
	hasRead := g != nil && g.Read != ""
	hasSearch := g != nil && g.Search != ""
	switch {
	case hasSearch && !hasRead:
		return buildSingularSearchArtifact(op)
	case hasSearch && hasRead:
		return buildSingularBothArtifact(op)
	default:
		// Read-only (group.read) or groupless: resolve the single record by id.
		return buildSingularByIdArtifact(op)
	}
}

// buildResourceArtifact builds a full-CRUD resource from the tracking group:
// the lifecycle, then the schema — the union of the Create request, Update
// request and Read response bodies — plus the path parameters.
func buildResourceArtifact(op *Operation) (*Artifact, error) {
	// Create and Read are load-bearing for the schema: without Create nothing is
	// Required and the schema silently becomes all-Optional, without Read nothing
	// is Computed and refresh can never reconcile state. Delete is load-bearing
	// for the lifecycle. Checked once here, before any sub-builder, each of which
	// assumes its preconditions already hold.
	if err := requireResolvedRoles(op, GroupRoleCreate, GroupRoleRead, GroupRoleDelete); err != nil {
		return nil, err
	}
	// The CLI prepares before SDK binding. Retain preparation for callers
	// building the model directly; a prepared copy has no pending exclusions.
	op, exclusionDiags, err := ExcludeResourceFields(op)
	if err != nil {
		return nil, err
	}
	lifecycle, diags, err := buildResourceLifecycle(op)
	if err != nil {
		return nil, err
	}
	merged, mergeDiags, err := MergeResourceSchema(op.ResolvedGroup)
	if err != nil {
		return nil, err
	}
	schema, treeDiags, err := BuildResourceTree(merged, lifecycle.UpdateUnsupported)
	if err != nil {
		return nil, err
	}
	diags = append(exclusionDiags, diags...)
	diags = append(diags, mergeDiags...)
	diags = append(diags, treeDiags...)

	if op.ResolvedGroup.sharedPUT() {
		replacementListFields(schema.Attributes, op.ResolvedGroup.Create.RequestSchema, false)
	}

	// A sub-resource's parent id lives only in the path, so the body merge never
	// sees it, yet all four lifecycle calls take it. Surface it as a top-level
	// attribute. mergeRequiredInputLeaves is the agreement check: all four roles
	// must describe the parameter identically, or the artifact fails.
	pathInputs, pathDiags, err := mergeRequiredInputLeaves(
		argumentsOf(lifecycle.Create), argumentsOf(lifecycle.Read),
		argumentsOf(lifecycle.Update), argumentsOf(lifecycle.Delete))
	if err != nil {
		return nil, err
	}
	diags = append(diags, pathDiags...)
	for _, input := range pathInputs {
		// Re-parenting a child under a different parent is a replace, not an
		// update: the API offers no endpoint that moves one. Applied here rather
		// than in BuildResourceTree, which only ever sees the body.
		input.PlanModifiers = []PlanModifierSpec{RequiresReplaceSpec(input.GoType)}
	}
	schema.Attributes = append(pathInputs, schema.Attributes...)

	return &Artifact{
		Name:        op.Tracking.ArtifactName,
		Kind:        ArtifactKindResource,
		Description: op.Tracking.TfDescription,
		SourceFile:  sourceFileFor(ArtifactKindResource, op.Tracking.ArtifactName),
		Schema:      schema,
		Lifecycle:   lifecycle,
		Diagnostics: diags,
	}, nil
}

// A shared PUT must send a required, non-null object list even when empty.
// Within that list, copying a computed value by position can send another
// object's ID or optional fields on reorder.
func replacementListFields(attrs []*Attribute, request *Schema, inList bool) {
	for _, attr := range attrs {
		var field *Schema
		if request != nil {
			field = request.Properties[attr.OpenAPIName]
		}
		if attr.TfType == "schema.ListNestedAttribute" {
			attr.PreserveEmpty = inList || (attr.Required && field != nil && !field.Nullable)
		}
		if inList && attr.TfType == "schema.SetNestedAttribute" && attr.InResponse && (attr.Required || attr.Optional) {
			attr.PlanModifiers = append(attr.PlanModifiers, PlanModifierSpec{Name: "planmodifiers.ReplacementSet"})
		}
		if inList && attr.Optional && attr.Computed && attr.Default == nil {
			attr.PlanModifiers = slices.DeleteFunc(attr.PlanModifiers, func(m PlanModifierSpec) bool {
				return strings.HasSuffix(m.Name, ".UseStateForUnknown")
			})
			// Omitting an optional object in a replacement removes that object.
			if attr.TfType == "schema.SingleNestedAttribute" {
				attr.Computed = false
			}
		}
		replacementListFields(attr.Children, field, inList || attr.PreserveEmpty)
	}
}

// buildSingularByIdArtifact resolves the one record by direct id lookup: its
// Schema is the by-id response tree and Lifecycle.Read the get-by-id call.
func buildSingularByIdArtifact(op *Operation) (*Artifact, error) {
	schema, diags, err := BuildResponseTree(op.ResponseSchema)
	if err != nil {
		return nil, err
	}
	read, err := sdkCall(op, idSelector{mode: selectTerminalID})
	if err != nil {
		return nil, dataSourceIDError(op, err)
	}
	inputs, inputDiags, err := buildRequiredInputLeaves(read.Arguments)
	if err != nil {
		return nil, err
	}
	diags = append(diags, inputDiags...)
	schema.Attributes = append(inputs, schema.Attributes...)
	return &Artifact{
		Name:        op.Tracking.ArtifactName,
		Kind:        op.Tracking.ArtifactKind,
		Cardinality: CardinalitySingular,
		Description: op.Tracking.TfDescription,
		Schema:      schema,
		SourceFile:  sourceFileFor(op.Tracking.ArtifactKind, op.Tracking.ArtifactName),
		Lifecycle: &LifecycleBindings{
			Read:       read,
			IdStrategy: op.Tracking.IdStrategy,
		},
		Diagnostics: diags,
	}, nil
}

// buildSingularSearchArtifact resolves the one record by searching a list; op
// is the list operation itself. The list element is reshaped into a singular
// {data:{…}} envelope so the by-id envelope flattener serves it unchanged, and
// the query parameters become Optional filters. No list/items block is emitted.
func buildSingularSearchArtifact(op *Operation) (*Artifact, error) {
	element := listElementSchema(op)
	if element == nil {
		return nil, fmt.Errorf("model: search data source %q has no result-array element to flatten", op.Tracking.ArtifactName)
	}
	record, recDiags, err := BuildResponseTree(singularEnvelope(element))
	if err != nil {
		return nil, err
	}
	search := listCall(op)
	inputs, inputDiags, err := buildRequiredInputLeaves(search.Arguments)
	if err != nil {
		return nil, err
	}
	filters, diags := buildFilterLeaves(op)
	diags = append(inputDiags, diags...)
	diags = append(diags, recDiags...)
	return &Artifact{
		Name:        op.Tracking.ArtifactName,
		Kind:        op.Tracking.ArtifactKind,
		Cardinality: CardinalitySingular,
		Description: op.Tracking.TfDescription,
		Schema:      &AttributeTree{Attributes: append(append(inputs, filters...), record.Attributes...)},
		SourceFile:  sourceFileFor(op.Tracking.ArtifactKind, op.Tracking.ArtifactName),
		Lifecycle: &LifecycleBindings{
			Search:     search,
			IdStrategy: op.Tracking.IdStrategy,
		},
		Diagnostics: diags,
	}, nil
}

// buildSingularBothArtifact resolves the one record by id when given one and by
// search otherwise: the by-id response tree, the by-id Read call, plus the list
// call and Optional filters from the list op's query parameters.
func buildSingularBothArtifact(op *Operation) (*Artifact, error) {
	if err := requireResolvedRoles(op, GroupRoleSearch); err != nil {
		return nil, err
	}
	searchOp := op.ResolvedGroup.Op(GroupRoleSearch)

	// One state mapper serves both lookups only when the by-id record and the
	// list element are the same shape. Stay "both" only when both $ref names are
	// known and equal; otherwise degrade to by-id-only (full shape, id required)
	// rather than risk a mapper reading the wrong fields, and record why.
	if op.ResponseDataRefName == "" || searchOp.ItemRefName == "" ||
		op.ResponseDataRefName != searchOp.ItemRefName {
		art, err := buildSingularByIdArtifact(op)
		if err != nil {
			return nil, err
		}
		art.Diagnostics = append(art.Diagnostics, Diagnostic{
			Severity: SeverityInfo,
			Message: fmt.Sprintf(
				"data source %q: search lookup dropped — could not confirm the by-id record shape matches the list element (by-id ref %q, list ref %q); generated by-id-only",
				op.Tracking.ArtifactName, op.ResponseDataRefName, searchOp.ItemRefName),
		})
		return art, nil
	}

	record, recDiags, err := BuildResponseTree(op.ResponseSchema)
	if err != nil {
		return nil, err
	}
	read, err := sdkCall(op, idSelector{mode: selectTerminalID})
	if err != nil {
		return nil, dataSourceIDError(op, err)
	}
	search := listCall(searchOp)
	inputs, inputDiags, err := mergeRequiredInputLeaves(read.Arguments, search.Arguments)
	if err != nil {
		return nil, err
	}
	filters, diags := buildFilterLeaves(searchOp)
	diags = append(inputDiags, diags...)
	diags = append(diags, recDiags...)
	return &Artifact{
		Name:        op.Tracking.ArtifactName,
		Kind:        op.Tracking.ArtifactKind,
		Cardinality: CardinalitySingular,
		Description: op.Tracking.TfDescription,
		Schema:      &AttributeTree{Attributes: append(append(inputs, filters...), record.Attributes...)},
		SourceFile:  sourceFileFor(op.Tracking.ArtifactKind, op.Tracking.ArtifactName),
		Lifecycle: &LifecycleBindings{
			Read:       read,
			Search:     search,
			IdStrategy: op.Tracking.IdStrategy,
		},
		Diagnostics: diags,
	}, nil
}

// unresolvedGroupDiagnostics reports every group reference whose operationId
// matches no operation in the spec, so an author's typo is never dropped
// silently. It reports rather than fails: a shape that cannot proceed without a
// role already rejected it via requireResolvedRoles, so what is left here is a
// reference to a role this artifact shape does not consume.
func unresolvedGroupDiagnostics(op *Operation) []Diagnostic {
	if op.ResolvedGroup == nil || len(op.ResolvedGroup.Unresolved) == 0 {
		return nil
	}
	diags := make([]Diagnostic, 0, len(op.ResolvedGroup.Unresolved))
	for _, ref := range op.ResolvedGroup.Unresolved {
		diags = append(diags, Diagnostic{
			Severity: SeverityWarning,
			Message: fmt.Sprintf("artifact %q: group.%s names operationId %q, which no operation in the spec declares; that role is unbound",
				op.Tracking.ArtifactName, ref.Role, ref.OperationId),
		})
	}
	return diags
}

// sourceFileFor is the output path for an artifact, keyed on kind so the two
// prefixes stay in one place. The CLI overwrites SourceFile with a path under
// --output-root, so the directory here is a default rather than a promise.
func sourceFileFor(kind ArtifactKind, name string) string {
	prefix := "data_source_datadog_"
	if kind == ArtifactKindResource {
		prefix = "resource_datadog_"
	}
	return "datadog/fwprovider/" + prefix + name + ".go"
}

// singularEnvelope wraps a list element schema in a one-property {data: element}
// object, mimicking a by-id response so the singular envelope flattener can hoist
// the element's leaves regardless of where the record was fetched.
func singularEnvelope(element *Schema) *Schema {
	return &Schema{
		Kind:       SchemaKindObject,
		Properties: map[string]*Schema{defaultResultsPath: element},
	}
}

// listElementSchema returns the element schema of op's results array
// (op.Pagination.ResultsPath, else "data"), or nil when that property is absent
// or not an array.
func listElementSchema(op *Operation) *Schema {
	resultsPath := defaultResultsPath
	if op.Pagination != nil && op.Pagination.ResultsPath != "" {
		resultsPath = op.Pagination.ResultsPath
	}
	if op.ResponseSchema == nil || op.ResponseSchema.Kind != SchemaKindObject {
		return nil
	}
	arr := op.ResponseSchema.Properties[resultsPath]
	if arr == nil || arr.Kind != SchemaKindArray {
		return nil
	}
	return arr.Items
}

// buildPluralArtifact derives a plural data-source artifact: scalar filter
// leaves from the query parameters, followed by the response tree, whose single
// top-level results array becomes the items block. It records the list-call
// bindings (item type, optional-params type, pagination) and any dropped
// filters as info Diagnostics.
func buildPluralArtifact(op *Operation) (*Artifact, error) {
	itemsBlock, itemDiags, err := buildItemsBlock(op)
	if err != nil {
		return nil, err
	}
	read := listCall(op)
	inputs, inputDiags, err := buildRequiredInputLeaves(read.Arguments)
	if err != nil {
		return nil, err
	}
	filters, diags := buildFilterLeaves(op)
	diags = append(inputDiags, diags...)
	diags = append(diags, itemDiags...)
	attrs := append(inputs, filters...)
	if itemsBlock != nil {
		attrs = append(attrs, itemsBlock)
	}

	name := op.Tracking.ArtifactName
	return &Artifact{
		Name:        name,
		Kind:        op.Tracking.ArtifactKind,
		Cardinality: CardinalityPlural,
		Description: op.Tracking.TfDescription,
		Schema:      &AttributeTree{Attributes: attrs},
		SourceFile:  sourceFileFor(ArtifactKindDataSource, name),
		Lifecycle: &LifecycleBindings{
			Read:       read,
			IdStrategy: op.Tracking.IdStrategy,
		},
		Diagnostics: diags,
	}, nil
}

// defaultResultsPath is the JSON:API response property holding a list's
// elements, used when no x-pagination resultsPath is declared.
const defaultResultsPath = "data"

// buildItemsBlock builds the plural items block from the results array alone
// (op.Pagination.ResultsPath, else "data"), dropping response siblings such as
// meta/links/included. Returns a nil Attribute when the response declares no
// such array; the diagnostics slice is always empty today, since an element
// either projects or fails.
func buildItemsBlock(op *Operation) (*Attribute, []Diagnostic, error) {
	resultsPath := defaultResultsPath
	if op.Pagination != nil && op.Pagination.ResultsPath != "" {
		resultsPath = op.Pagination.ResultsPath
	}
	if op.ResponseSchema == nil || op.ResponseSchema.Kind != SchemaKindObject {
		return nil, nil, nil
	}
	arr := op.ResponseSchema.Properties[resultsPath]
	if arr == nil {
		return nil, nil, nil
	}
	required := false
	for _, name := range op.ResponseSchema.Required {
		if name == resultsPath {
			required = true
			break
		}
	}
	attr, err := (&treeBuilder{kind: responseTree}).attribute(arr, "response."+resultsPath, required)
	return attr, nil, err
}

// SDKPackageForPath returns the versioned datadog-api-client-go package an
// operation path belongs to, e.g. "/api/v2/teams/{id}" → "datadogV2". A path
// with no version segment yields the bare "datadog" prefix, deliberately not a
// real package, so a consumer fails slowly rather than emitting a broken
// import.
func SDKPackageForPath(path string) string {
	return "datadog" + strings.ToUpper(versionSegment(path))
}

// idSelection is how one call picks the required path argument that receives
// Terraform's computed id. Inferred and explicit (id_parameter) selection share
// applySDKBinding, so both get the same ambiguity and collision checks.
type idSelection int

const (
	// selectNoID binds nothing to the id: a list call, or a Create without
	// id_parameter, whose path cannot name a record that does not exist yet.
	selectNoID idSelection = iota
	// selectTerminalID infers the id argument: the path parameter ending the
	// URL, when there is one.
	selectTerminalID
	// selectNamedID binds exactly the id_parameter path argument, which every
	// call using it must declare.
	selectNamedID
	// rejectNamedID is Create under id_parameter. The named argument must not be
	// required, since the id it carries comes from Create's own response, and no
	// other argument may claim the id either.
	rejectNamedID
)

// idSelector picks a call's id argument. parameter is the id_parameter name,
// set only for selectNamedID and rejectNamedID.
type idSelector struct {
	mode      idSelection
	parameter string
	// A shared PUT's parent inputs cannot be the server-assigned record ID.
	parents []string
}

func (s idSelector) matches(op *Operation, arg SDKArgument) bool {
	if arg.Location != "path" {
		return false
	}
	switch s.mode {
	case selectTerminalID:
		return !slices.Contains(s.parents, arg.Name) && strings.HasSuffix(strings.TrimRight(op.Path, "/"), "/{"+arg.Name+"}")
	case selectNamedID, rejectNamedID:
		return arg.Name == s.parameter
	}
	return false
}

// idBindingError reports why a call's id argument cannot be bound. Parameter is
// the id_parameter name, or the inferred argument's name. Callers add the
// artifact and lifecycle context.
type idBindingError struct {
	Parameter string
	Reason    string
}

func (e *idBindingError) Error() string {
	return fmt.Sprintf("id path argument %q: %s", e.Parameter, e.Reason)
}

// dataSourceIDError adds a data source's context to an id binding failure.
func dataSourceIDError(op *Operation, err error) error {
	return fmt.Errorf("model: data source %q: operation %q: inferred %w", op.Tracking.ArtifactName, op.OperationId, err)
}

// sdkCall resolves the datadog-api-client-go binding shared by every call shape:
// package, API struct, method, response type and bound arguments. sel picks the
// argument renamed to "id".
func sdkCall(op *Operation, sel idSelector) (*SDKCall, error) {
	call := &SDKCall{
		GoPackage:       SDKPackageForPath(op.Path),
		GoApiStruct:     SdkClassName(op.Tag),
		GoMethod:        op.OperationId,
		GoResponseType:  op.ResponseRefName,
		HasResponseBody: op.ResponseSchema != nil,
	}
	if data := envelopeData(op.ResponseSchema); data != nil && data.Kind == SchemaKindObject {
		call.GoResponseDataType = data.RefName
	}
	if err := applySDKBinding(call, op, sel); err != nil {
		return nil, err
	}
	return call, nil
}

// listCall resolves the binding for op's list call: the base read binding plus
// the element type, the optional-parameters struct (the SDK generates one iff
// the endpoint declares query parameters, pagination params included), and the
// pagination flag.
func listCall(op *Operation) *SDKCall {
	// Selecting no id argument cannot fail.
	c, _ := sdkCall(op, idSelector{mode: selectNoID})
	c.ItemType = op.ItemRefName
	c.Paginated = op.Pagination != nil
	if op.SDKBinding == nil && len(op.QueryParams) > 0 {
		c.OptionalParamsType = op.OperationId + "OptionalParameters"
	}
	return c
}

// applySDKBinding copies op's SDK arguments onto call and renames the one sel
// picks to "id". A failed selection never falls back to another mode.
func applySDKBinding(call *SDKCall, op *Operation, sel idSelector) error {
	selected := -1
	fail := func(reason string) error {
		parameter := sel.parameter
		if parameter == "" && selected >= 0 {
			parameter = call.Arguments[selected].Name
		}
		return &idBindingError{Parameter: parameter, Reason: reason}
	}
	const missing = "the operation has no required SDK path argument with this exact OpenAPI name; check id_parameter and the lifecycle operation"

	if op.SDKBinding == nil {
		if sel.mode == selectNamedID {
			return fail(missing)
		}
		return nil
	}
	call.BindingResolved = true
	call.OptionalParamsType = op.SDKBinding.OptionalParamsType
	for _, raw := range op.SDKBinding.Required {
		arg := raw
		arg.TFName = SnakeCase(arg.Name)
		if sel.matches(op, arg) {
			switch {
			case sel.mode == rejectNamedID:
				return fail("Create requires this path parameter before response data.id exists; choose a resource identity that is not required during Create")
			case selected >= 0:
				return fail("the operation has multiple matching path arguments; the binding must be unambiguous")
			}
			selected = len(call.Arguments)
		}
		call.Arguments = append(call.Arguments, arg)
	}
	for _, raw := range op.SDKBinding.Optional {
		arg := raw
		arg.TFName = SnakeCase(arg.Name)
		call.OptionalArguments = append(call.OptionalArguments, arg)
	}

	switch {
	case selected >= 0:
		// An inferred argument of an unsupported type is left to the emitter, which
		// reads the same conversion table and reports it as an unsupported node.
		// An explicit selection fails here instead, naming the annotation.
		if sel.mode == selectNamedID && !SupportsIDConversion(call.Arguments[selected]) {
			return fail(fmt.Sprintf("path argument type %q has no supported conversion from Terraform's string id; use a supported scalar or UUID path parameter", call.Arguments[selected].GoType))
		}
		call.Arguments[selected].TFName = "id"
	case sel.mode == selectNamedID:
		return fail(missing)
	case sel.mode != rejectNamedID:
		return nil // Nothing claims the id, so nothing can collide with it.
	}

	for i, arg := range call.Arguments {
		if i != selected && arg.TFName == "id" {
			return fail(fmt.Sprintf("another argument %q (%s) also claims Terraform's id; rename or remove the conflicting input", arg.Name, arg.Location))
		}
	}
	for _, arg := range call.OptionalArguments {
		if arg.TFName == "id" {
			return fail(fmt.Sprintf("another optional argument %q (%s) also claims Terraform's id; rename or remove the conflicting input", arg.Name, arg.Location))
		}
	}
	return nil
}

// SupportsIDConversion reports whether arg can receive Terraform's string id,
// by the same SDKIDConversion table the emitter spells the conversion from.
func SupportsIDConversion(arg SDKArgument) bool {
	if arg.Schema == nil || arg.Schema.Kind != SchemaKindPrimitive {
		return false
	}
	_, ok := SDKIDConversion(arg.GoType, IsSDKStringEnum(arg.GoType, arg.Schema))
	return ok
}

// argumentsOf returns a call's positional arguments, tolerating a nil call so
// a resource with no Update role still contributes its other three.
func argumentsOf(call *SDKCall) []SDKArgument {
	if call == nil {
		return nil
	}
	return call.Arguments
}

func buildRequiredInputLeaves(arguments []SDKArgument) ([]*Attribute, []Diagnostic, error) {
	var leaves []*Attribute
	var diags []Diagnostic
	for _, arg := range arguments {
		if arg.TFName == "id" {
			continue
		}
		if arg.Schema == nil || arg.Schema.Kind != SchemaKindPrimitive {
			return nil, nil, fmt.Errorf("model: SDK argument %s has unsupported scalar-first type %s", arg.Name, arg.GoType)
		}
		tfType, goType, err := FrameworkType(arg.Schema)
		if err != nil {
			return nil, nil, fmt.Errorf("model: SDK argument %s: %w", arg.Name, err)
		}
		description := arg.Description
		if description == "" {
			description = fmt.Sprintf("The %s argument.", arg.Name)
		}
		validators, valDiags := BuildPrimitiveValidators(arg.Schema, arg.TFName)
		diags = append(diags, valDiags...)
		leaves = append(leaves, &Attribute{
			Path: arg.TFName, TfType: tfType, GoType: goType, Format: arg.Schema.Format,
			Required: true, Description: description, FromPathParameter: true,
			Validators: validators,
		})
	}
	return leaves, diags, nil
}

func mergeRequiredInputLeaves(argumentGroups ...[]SDKArgument) ([]*Attribute, []Diagnostic, error) {
	seen := map[string]*Attribute{}
	var merged []*Attribute
	var diags []Diagnostic
	for _, arguments := range argumentGroups {
		for _, arg := range arguments {
			if arg.TFName == "id" {
				continue
			}
			if arg.Schema == nil || arg.Schema.Kind != SchemaKindPrimitive {
				return nil, nil, fmt.Errorf("model: SDK argument %s has unsupported scalar-first type %s", arg.Name, arg.GoType)
			}
			tfType, goType, err := FrameworkType(arg.Schema)
			if err != nil {
				return nil, nil, fmt.Errorf("model: SDK argument %s: %w", arg.Name, err)
			}
			if prior, ok := seen[arg.TFName]; ok {
				if prior.TfType != tfType {
					return nil, nil, fmt.Errorf("model: SDK argument %s has conflicting Terraform types %s and %s", arg.TFName, prior.TfType, tfType)
				}
				continue
			}
			description := arg.Description
			if description == "" {
				description = fmt.Sprintf("The %s argument.", arg.Name)
			}
			validators, valDiags := BuildPrimitiveValidators(arg.Schema, arg.TFName)
			diags = append(diags, valDiags...)
			leaf := &Attribute{
				Path: arg.TFName, TfType: tfType, GoType: goType, Format: arg.Schema.Format,
				Required: true, Description: description, FromPathParameter: true,
				Validators: validators,
			}
			seen[arg.TFName] = leaf
			merged = append(merged, leaf)
		}
	}
	return merged, diags, nil
}

// buildFilterLeaves converts op's scalar query parameters into Optional
// top-level filter attributes, preserving QueryParams' order. Pagination params
// are excluded; array- and enum-valued params are dropped with an info
// Diagnostic rather than failing. A required query parameter also gets an info
// Diagnostic, since the SDK-call binding cannot represent one.
func buildFilterLeaves(op *Operation) ([]*Attribute, []Diagnostic) {
	var leaves []*Attribute
	var diags []Diagnostic
	boundRequired := map[string]bool{}
	if op.SDKBinding != nil {
		for _, arg := range op.SDKBinding.Required {
			if arg.Location == "query" {
				boundRequired[arg.Name] = true
			}
		}
	}
	for _, p := range op.QueryParams {
		if boundRequired[p.Name] {
			continue
		}
		if op.Pagination != nil && (p.Name == op.Pagination.LimitParam || p.Name == op.Pagination.PageParam) {
			continue
		}
		if reason := unsupportedFilterReason(p.Schema); reason != "" {
			required := ""
			if p.Required {
				required = "required "
			}
			diags = append(diags, Diagnostic{
				Severity: SeverityInfo,
				Message:  fmt.Sprintf("dropped %squery parameter %q from filters: %s", required, p.Name, reason),
			})
			continue
		}
		tfType, goType, err := FrameworkType(p.Schema)
		if err != nil {
			required := ""
			if p.Required {
				required = "required "
			}
			diags = append(diags, Diagnostic{
				Severity: SeverityInfo,
				Message:  fmt.Sprintf("dropped %squery parameter %q from filters: %v", required, p.Name, err),
			})
			continue
		}
		if p.Required {
			diags = append(diags, Diagnostic{
				Severity: SeverityInfo,
				Message: fmt.Sprintf(
					"required query parameter %q is represented as an optional Terraform filter; generated example may be incomplete and requires review",
					p.Name,
				),
			})
		}
		path := SnakeCase(p.Name)
		validators, valDiags := BuildPrimitiveValidators(p.Schema, path)
		diags = append(diags, valDiags...)
		leaves = append(leaves, &Attribute{
			Path:        path,
			TfType:      tfType,
			GoType:      goType,
			Format:      p.Schema.Format,
			Optional:    true,
			Description: p.Description,
			Validators:  validators,
		})
	}
	return leaves, diags
}

// unsupportedFilterReason reports why a query parameter cannot become a filter,
// or "" when it can. Array- and enum-valued params are deferred (their SDK
// optional-params field is a slice or named enum type a string filter cannot
// set); everything non-scalar is unsupported.
func unsupportedFilterReason(s *Schema) string {
	if s == nil {
		return "parameter has no schema"
	}
	switch s.Kind {
	case SchemaKindArray:
		return "array-valued query parameters are not supported as filters"
	case SchemaKindPrimitive:
		if len(s.Enum) > 0 {
			return "enum-valued query parameters are not supported as filters"
		}
		return ""
	default:
		return fmt.Sprintf("query parameter kind %q is not supported as a filter", s.Kind)
	}
}

// versionSegment returns the API version path segment immediately after "/api/",
// e.g. "/api/v2/incidents/config/types/{id}" → "v2", or "" when the path has no
// segment after "api".
func versionSegment(path string) string {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	for i, s := range segs {
		if s == "api" && i+1 < len(segs) {
			return segs[i+1]
		}
	}
	return ""
}
