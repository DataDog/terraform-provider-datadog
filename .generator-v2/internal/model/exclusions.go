package model

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var excludedFieldPath = regexp.MustCompile(`^data\.attributes\.[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z_][A-Za-z0-9_-]*)*$`)

// ExcludeResourceFields projects only this artifact's CRUD schemas. Operations
// and schemas are shared across resource/data-source families, so filtering the
// originals would silently change sibling artifacts and subsequent generations.
// Run before SDK binding, lifecycle construction and merging: an excluded
// property can have incompatible or unsupported kinds in Create and Read.
// The returned operation consumes a private copy of the exclusion list so
// BuildArtifact can accept the prepared operation without pruning it again.
// Callers must retain the returned diagnostics. Unannotated operations are no-ops.
func ExcludeResourceFields(op *Operation) (*Operation, []Diagnostic, error) {
	if op == nil || op.Tracking == nil {
		return nil, nil, fmt.Errorf("model: ExcludeResourceFields requires a tracked operation")
	}
	if len(op.Tracking.ExcludeFields) == 0 {
		return op, nil, nil
	}
	if op.Tracking.ArtifactKind != ArtifactKindResource {
		return nil, nil, fmt.Errorf("model: exclude_fields is only supported on resources")
	}
	if op.GenerationError != nil {
		return nil, nil, op.GenerationError
	}
	if err := requireResolvedRoles(op, GroupRoleCreate, GroupRoleRead, GroupRoleDelete); err != nil {
		return nil, nil, err
	}
	paths := slices.Clone(op.Tracking.ExcludeFields)
	slices.Sort(paths)
	seen := make(map[string]bool)
	for _, path := range paths {
		if !excludedFieldPath.MatchString(path) {
			return nil, nil, exclusionError(op, path, "must start with data.attributes and contain only named object properties")
		}
		parts := strings.Split(path, ".")
		for i := 1; i <= len(parts); i++ {
			if seen[strings.Join(parts[:i], ".")] {
				return nil, nil, exclusionError(op, path, "duplicate or overlapping exclusions are not supported")
			}
		}
		seen[path] = true
		identity := string(op.Tracking.IdStrategy)
		if identity == path || strings.HasPrefix(identity, path+".") {
			return nil, nil, exclusionError(op, path, "cannot exclude the resource identity")
		}
	}
	projected := *op
	group := *op.ResolvedGroup
	projected.ResolvedGroup = &group
	for _, slot := range []**Operation{&group.Create, &group.Read, &group.Update, &group.Delete} {
		if *slot == nil {
			continue
		}
		copy := **slot
		copy.RequestSchema = CloneSchema(copy.RequestSchema)
		copy.ResponseSchema = CloneSchema(copy.ResponseSchema)
		*slot = &copy
	}
	var diagnostics []Diagnostic
	for _, path := range paths {
		var matches []string
		for _, role := range []GroupRole{GroupRoleCreate, GroupRoleRead, GroupRoleUpdate, GroupRoleDelete} {
			operation := group.Op(role)
			if operation == nil {
				continue
			}
			for _, body := range []struct {
				name    string
				schema  *Schema
				request bool
			}{
				{"request", operation.RequestSchema, true},
				{"response", operation.ResponseSchema, false},
			} {
				matched, err := excludeBodyProperty(body.schema, strings.Split(path, "."), body.request)
				if err != nil {
					return nil, nil, exclusionError(op, path, fmt.Sprintf("%s %s (%s): %v", role, body.name, operation.OperationId, err))
				}
				if matched {
					matches = append(matches, string(role)+" "+body.name)
				}
			}
		}
		if len(matches) == 0 {
			return nil, nil, exclusionError(op, path, "does not match any CRUD request or response property")
		}
		diagnostics = append(diagnostics, Diagnostic{Severity: SeverityInfo, Message: fmt.Sprintf(
			"resource %q: exclude_fields omitted %q from %s; API and shared schemas are unchanged",
			op.Tracking.ArtifactName, path, strings.Join(matches, ", "))})
	}
	tracking := *op.Tracking
	tracking.ExcludeFields = nil
	projected.Tracking = &tracking
	return &projected, diagnostics, nil
}

func exclusionError(op *Operation, path, reason string) error {
	return fmt.Errorf("model: resource %q: exclude_fields %q: %s", op.Tracking.ArtifactName, path, reason)
}

// excludeBodyProperty deliberately does not traverse collections or unions. An
// absent body/property is fine: Create, Read and Update routinely differ, but a
// declared exclusion must match somewhere. Required response properties may be
// excluded; required/defaulted request properties cannot be safely omitted from
// SDK constructors, including constructors called through WithDefaults().
func excludeBodyProperty(root *Schema, parts []string, request bool) (bool, error) {
	parent := root
	for _, part := range parts[:len(parts)-1] {
		if parent == nil {
			return false, nil
		}
		if parent.Kind != SchemaKindObject {
			return false, fmt.Errorf("cannot traverse %s; only named objects are supported", parent.Kind)
		}
		parent = parent.Properties[part]
	}
	if parent == nil {
		return false, nil
	}
	if parent.Kind != SchemaKindObject {
		return false, fmt.Errorf("cannot traverse %s; only named objects are supported", parent.Kind)
	}
	name := parts[len(parts)-1]
	field := parent.Properties[name]
	if field == nil {
		return false, nil
	}
	if field.Kind == SchemaKindOneOf {
		return false, fmt.Errorf("cannot exclude a union or its discriminator")
	}
	if request && slices.Contains(parent.Required, name) {
		return false, fmt.Errorf("cannot exclude a required request property")
	}
	if request && field.HasDefault {
		return false, fmt.Errorf("cannot exclude a defaulted request property; the SDK may populate it")
	}
	delete(parent.Properties, name)
	parent.Required = slices.DeleteFunc(parent.Required, func(required string) bool { return required == name })
	return true, nil
}
