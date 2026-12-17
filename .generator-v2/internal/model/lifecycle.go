package model

import (
	"errors"
	"fmt"
	"slices"
)

// MissingRoleError reports an artifact whose tracking group does not resolve a
// role its shape cannot do without. It names the role, and the operationId when
// the annotation declared one, so a typo reads differently from an omission.
type MissingRoleError struct {
	// Artifact is the Terraform artifact name from the tracking field.
	Artifact string
	// Kind selects the noun the message uses, and says which shape was judged,
	// since which roles are mandatory depends on it.
	Kind ArtifactKind
	// Role is the group role that did not resolve.
	Role GroupRole
	// OperationId is the unresolved reference when the annotation named one, and
	// empty when the role was never declared — two different author errors.
	OperationId string
}

func (e *MissingRoleError) Error() string {
	cause := "is not declared"
	if e.OperationId != "" {
		cause = fmt.Sprintf("names operationId %q, which no operation in the spec declares", e.OperationId)
	}
	noun := "resource"
	if e.Kind == ArtifactKindDataSource {
		noun = "data source"
	}
	return fmt.Sprintf("model: %s %q: group.%s %s; a %s cannot be generated without that operation",
		noun, e.Artifact, e.Role, cause, noun)
}

// requireResolvedRoles fails op's artifact unless every listed role resolves to
// an operation, whether it was omitted or named an operationId that matched
// nothing. Callers name the roles their shape cannot do without.
func requireResolvedRoles(op *Operation, roles ...GroupRole) error {
	for _, role := range roles {
		if op.ResolvedGroup.Op(role) != nil {
			continue
		}
		return &MissingRoleError{
			Artifact:    op.Tracking.ArtifactName,
			Kind:        op.Tracking.ArtifactKind,
			Role:        role,
			OperationId: op.ResolvedGroup.UnresolvedId(role),
		}
	}
	return nil
}

// buildResourceLifecycle resolves the CRUD SDK calls for a resource and reports
// how a missing update role was handled; it assumes Create, Read and Delete
// already resolve. An undeclared update degrades: the resource is still
// generated, and UpdateUnsupported tells the schema builder to force
// replacement on every practitioner-settable attribute. A declared-but-dangling
// update fails instead — treating a typo as an absence would silently make
// every subsequent change destructive.
func buildResourceLifecycle(op *Operation) (*LifecycleBindings, []Diagnostic, error) {
	g := op.ResolvedGroup
	// id_parameter replaces positional inference on these artifact-local calls.
	// Shared operation bindings remain unchanged, including for siblings that
	// use the same endpoints without an explicit mapping.
	create, target := idSelector{mode: selectNoID}, idSelector{mode: selectTerminalID}
	if parameter := op.Tracking.IdParameter; parameter != "" {
		create = idSelector{mode: rejectNamedID, parameter: parameter}
		target = idSelector{mode: selectNamedID, parameter: parameter}
	}
	bindings := &LifecycleBindings{IdStrategy: op.Tracking.IdStrategy}
	var err error
	if bindings.Create, err = bodyCall(g.Create, create); err != nil {
		return nil, nil, resourceIDError(op, GroupRoleCreate, create, err)
	}
	// A parameter needed before the first PUT cannot come from its response,
	// even if it is the last segment of the GET path.
	if target.mode == selectTerminalID && g.sharedPUT() && g.Read.Method == "GET" &&
		g.Read.Path == g.Create.Path && !bindings.Create.RequestIDRequired &&
		g.Read.SDKBinding != nil && samePathInputs(bindings.Create.Arguments, g.Read.SDKBinding.Required) {
		data := envelopeData(g.Read.ResponseSchema)
		if data == nil || data.Properties["id"] == nil || data.Properties["id"].Nullable || !slices.Contains(data.Required, "id") {
			return nil, nil, fmt.Errorf("model: resource %q: import by parent inputs requires a non-null Read response data.id", op.Tracking.ArtifactName)
		}
		// WithDefaults would silently send an ID even without a SetId.
		if c := bindings.Create; c.RequestDeclaresID && !c.RequestIDReadOnly && envelopeData(g.Create.RequestSchema).Properties["id"].HasDefault {
			return nil, nil, fmt.Errorf("model: resource %q: the first PUT must omit optional data.id; remove its default", op.Tracking.ArtifactName)
		}
		bindings.ReadByParents = true
		for _, arg := range bindings.Create.Arguments {
			target.parents = append(target.parents, arg.Name)
		}
	}
	if bindings.Read, err = sdkCall(g.Read, target); err != nil {
		return nil, nil, resourceIDError(op, GroupRoleRead, target, err)
	}

	var diags []Diagnostic
	switch dangling := g.UnresolvedId(GroupRoleUpdate); {
	case g.Update != nil:
		if bindings.Update, err = bodyCall(g.Update, target); err != nil {
			return nil, nil, resourceIDError(op, GroupRoleUpdate, target, err)
		}
	case dangling != "":
		return nil, nil, &MissingRoleError{
			Artifact:    op.Tracking.ArtifactName,
			Kind:        op.Tracking.ArtifactKind,
			Role:        GroupRoleUpdate,
			OperationId: dangling,
		}
	default:
		bindings.UpdateUnsupported = true
		diags = append(diags, Diagnostic{
			Severity: SeverityWarning,
			Message: fmt.Sprintf(
				"resource %q: group.update is not declared, so no endpoint can modify this resource in place; every practitioner-settable attribute forces replacement, and any change to one destroys and recreates the resource",
				op.Tracking.ArtifactName),
		})
	}
	// Delete sends no request body. Its response may have a body, including an
	// unnamed one.
	if bindings.Delete, err = sdkCall(g.Delete, target); err != nil {
		return nil, nil, resourceIDError(op, GroupRoleDelete, target, err)
	}
	// A POST may create or accept a request instead of completing the action.
	// The SDK reports both outcomes as success, even without a response body.
	codes := g.Delete.SuccessCodes
	bindings.ConfirmDelete = g.Delete.Method == "POST" &&
		(slices.Contains(codes, "200") || slices.Contains(codes, "204")) &&
		(slices.Contains(codes, "201") || slices.Contains(codes, "202"))

	return bindings, diags, nil
}

func (g *ResolvedGroup) sharedPUT() bool {
	return g.Create.Method == "PUT" && g.Create.OperationId != "" && g.Update != nil && g.Update.OperationId == g.Create.OperationId
}

// Compare names, not argument order: import follows the GET signature.
func samePathInputs(create, read []SDKArgument) bool {
	if len(create) == 0 || len(create) != len(read) {
		return false
	}
	for _, arg := range create {
		if arg.Location != "path" || arg.TFName == "id" || !slices.ContainsFunc(read, func(r SDKArgument) bool {
			return r.Location == "path" && r.Name == arg.Name && r.GoType == arg.GoType
		}) {
			return false
		}
	}
	return true
}

// IDParameterError reports a resource lifecycle call whose id argument cannot
// be bound, under id_parameter or, with Inferred set, under positional
// inference. Selection failures never fall back to the other mode.
type IDParameterError struct {
	Artifact    string
	Role        GroupRole
	OperationId string
	Parameter   string
	Inferred    bool
	Reason      string
}

func (e *IDParameterError) Error() string {
	source := "id_parameter"
	if e.Inferred {
		source = "inferred id path argument"
	}
	return fmt.Sprintf("model: resource %q: group.%s operation %q: %s %q: %s",
		e.Artifact, e.Role, e.OperationId, source, e.Parameter, e.Reason)
}

// resourceIDError adds the artifact and lifecycle role to an id binding failure.
func resourceIDError(op *Operation, role GroupRole, sel idSelector, err error) error {
	var failure *idBindingError
	if !errors.As(err, &failure) {
		return err
	}
	return &IDParameterError{
		Artifact: op.Tracking.ArtifactName, Role: role,
		OperationId: op.ResolvedGroup.Op(role).OperationId, Parameter: failure.Parameter,
		Inferred: sel.mode == selectTerminalID, Reason: failure.Reason,
	}
}

// bodyCall resolves the SDK binding for an operation that sends a request body,
// which a read or a delete never does. sel binds no id for a create, whose path
// does not name the new record. The envelope facts it reads come off this
// operation's own RequestSchema, never the merged tree: a resource's Create and
// Update components are routinely distinct types declaring different fields, so
// per-role is the only correct source.
func bodyCall(op *Operation, sel idSelector) (*SDKCall, error) {
	call, err := sdkCall(op, sel)
	if err != nil {
		return nil, err
	}
	call.GoRequestType = op.RequestRefName

	data := envelopeData(op.RequestSchema)
	if data == nil {
		return call, nil
	}
	// An empty component name means the body left that level inline, so the SDK
	// generated nothing to construct it from; what that costs is decided
	// downstream, since a body with settable attributes cannot be built without
	// one but a body with none can.
	call.GoRequestDataType = data.RefName
	// The attributes node is kept whole, not just its component name, so the
	// request mapper can narrow the merged tree against it.
	if attributes := data.Properties["attributes"]; attributes != nil {
		call.GoRequestAttributesType = attributes.RefName
		call.RequestAttributesSchema = attributes
	}
	// A Terraform id is always a string, so the declared type is what decides
	// whether it can be sent verbatim or has to be parsed first.
	if id := data.Properties["id"]; id != nil {
		call.RequestDeclaresID = true
		call.RequestIDRequired = slices.Contains(data.Required, "id")
		call.RequestIDReadOnly = id.ReadOnly
		call.RequestIDGoType, _ = SDKScalarGoType(id)
		if len(id.Enum) > 0 {
			call.RequestIDGoType = ""
			if IsSDKStringEnum(id.RefName, id) {
				call.RequestIDGoType = id.RefName
				call.RequestIDEnum = true
			}
		}
	}
	// SDKDefaulted reproduces the SDK generator's own predicate rather than
	// reading the generated source: model_simple.j2 assigns a property in
	// WithDefaults() exactly when it declares a default, is neither object nor
	// array, and is not readOnly. A discriminator is always a string, so only the
	// default and readOnly halves can vary.
	if discriminator := data.Properties["type"]; discriminator != nil {
		call.RequestDiscriminator = &RequestDiscriminator{
			GoType:       discriminator.RefName,
			Values:       slices.Clone(discriminator.Enum),
			SDKDefaulted: discriminator.HasDefault && !discriminator.ReadOnly,
		}
	}
	return call, nil
}

// envelopeData resolves a body's JSON:API "data" member, the level every
// envelope fact hangs off. Nil for an absent body or one that is not enveloped.
func envelopeData(s *Schema) *Schema {
	if s == nil {
		return nil
	}
	return s.Properties["data"]
}
