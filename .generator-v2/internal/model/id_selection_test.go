package model

import (
	"errors"
	"strings"
	"testing"
)

// inferredIDResourceOp is the explicit fixture without id_parameter, its id
// parameter moved to the end of every path so inference selects it.
func inferredIDResourceOp() *Operation {
	op := explicitIDResourceOp()
	op.Tracking.IdParameter = ""
	for _, endpoint := range []*Operation{op.ResolvedGroup.Read, op.ResolvedGroup.Update, op.ResolvedGroup.Delete} {
		endpoint.Path = "/api/v2/accounts/{account_id}/types/{incident_type_id}"
	}
	return op
}

func TestInferredIDSelectionBindsTerminalParameter(t *testing.T) {
	artifact, err := BuildArtifact(inferredIDResourceOp())
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []*SDKCall{artifact.Lifecycle.Read, artifact.Lifecycle.Update, artifact.Lifecycle.Delete} {
		if call.Arguments[0].TFName != "id" || call.Arguments[1].TFName != "account_id" {
			t.Errorf("%s arguments = %#v, want incident_type_id aliased to id", call.GoMethod, call.Arguments)
		}
	}
}

// Inferred selection runs the same collision checks as id_parameter, so a
// second argument claiming Terraform's id fails instead of silently binding to
// it.
func TestInferredIDSelectionRejectsCollisions(t *testing.T) {
	tests := []struct {
		name   string
		role   GroupRole
		mutate func(*Operation)
	}{
		{"required collision", GroupRoleRead, func(op *Operation) { op.ResolvedGroup.Read.SDKBinding.Required[1].Name = "id" }},
		{"optional collision", GroupRoleDelete, func(op *Operation) {
			op.ResolvedGroup.Delete.SDKBinding.Optional = []SDKArgument{{Name: "id", Location: "query", GoType: "string", Schema: primSchema("string")}}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			op := inferredIDResourceOp()
			tt.mutate(op)
			artifact, err := BuildArtifact(op)
			var bindingErr *IDParameterError
			if artifact != nil || !errors.As(err, &bindingErr) {
				t.Fatalf("BuildArtifact = (%v, %v), want nil artifact and IDParameterError", artifact, err)
			}
			if !bindingErr.Inferred || bindingErr.Role != tt.role || bindingErr.Parameter != "incident_type_id" {
				t.Fatalf("error lost binding context: %#v", bindingErr)
			}
			for _, context := range []string{"inferred id path argument", "incident_type_id", "also claims Terraform's id"} {
				if !strings.Contains(err.Error(), context) {
					t.Errorf("error %q lacks %q", err.Error(), context)
				}
			}
		})
	}
}

func TestInferredIDSelectionRejectsDataSourceCollision(t *testing.T) {
	op := incidentTypeOp()
	id := SDKArgument{Name: "incident_type_id", GoName: "incidentTypeId", GoType: "string", Location: "path", Schema: primSchema("string")}
	op.SDKBinding = &SDKOperationBinding{
		Required: []SDKArgument{id},
		Optional: []SDKArgument{{Name: "id", Location: "query", GoType: "string", Schema: primSchema("string")}},
	}
	artifact, err := BuildArtifact(op)
	if artifact != nil || err == nil {
		t.Fatalf("BuildArtifact = (%v, %v), want a collision error", artifact, err)
	}
	for _, context := range []string{`data source "incident_type"`, "GetIncidentType", "inferred id path argument", "also claims Terraform's id"} {
		if !strings.Contains(err.Error(), context) {
			t.Errorf("error %q lacks %q", err.Error(), context)
		}
	}
}

// An inferred argument of an unsupported type still builds; the emitter reports
// it as an unsupported node, as before inference shared the explicit checks.
func TestInferredIDSelectionLeavesUnsupportedTypesToTheEmitter(t *testing.T) {
	op := inferredIDResourceOp()
	op.ResolvedGroup.Read.SDKBinding.Required[0].GoType = "time.Time"
	if _, err := BuildArtifact(op); err != nil {
		t.Fatalf("inferred unsupported id type must not fail the model: %v", err)
	}
}

func TestSDKIDConversionIsTheOneSupportedTypeTable(t *testing.T) {
	stringEnum := &Schema{Kind: SchemaKindPrimitive, Type: "string", Enum: []string{"a"}}
	intEnum := &Schema{Kind: SchemaKindPrimitive, Type: "integer", Enum: []string{"1"}}
	uuidEnum := &Schema{Kind: SchemaKindPrimitive, Type: "string", Format: "uuid", Enum: []string{"a"}}
	for _, tt := range []struct {
		goType string
		schema *Schema
		want   bool
	}{
		{"string", primSchema("string"), true},
		{"uuid.UUID", primSchema("string"), true},
		{"int", primSchema("integer"), true},
		{"int32", primSchema("integer"), true},
		{"int64", primSchema("integer"), true},
		{"float32", primSchema("number"), true},
		{"float64", primSchema("number"), true},
		{"bool", primSchema("boolean"), true},
		{"ThingType", stringEnum, true},
		{"ThingType", intEnum, false},
		{"ThingType", uuidEnum, false},
		{"ThingType", primSchema("string"), false},
		{"time.Time", primSchema("string"), false},
		{"[]string", stringEnum, false},
	} {
		arg := SDKArgument{GoType: tt.goType, Schema: tt.schema}
		if got := SupportsIDConversion(arg); got != tt.want {
			t.Errorf("SupportsIDConversion(%s, %s/%s enum=%v) = %v, want %v", tt.goType, tt.schema.Type, tt.schema.Format, tt.schema.Enum, got, tt.want)
		}
	}
}
