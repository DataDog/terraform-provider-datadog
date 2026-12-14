package emit

import (
	"go/format"
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

func TestResourceNullableUUIDAssociation(t *testing.T) {
	op := widgetResourceOperation()
	for _, body := range []*model.Schema{op.ResolvedGroup.Create.RequestSchema, op.ResolvedGroup.Update.RequestSchema, op.ResolvedGroup.Read.ResponseSchema} {
		operationAttributes(body).Properties["owner_id"] = &model.Schema{
			Kind: model.SchemaKindPrimitive, Type: "string", Format: "uuid", Nullable: true,
			Description: "Associated owner; null clears the association.",
		}
	}
	art, err := model.BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildResourceView(art)
	if err != nil {
		t.Fatal(err)
	}
	var owner *AttrView
	for i := range view.Schema.Attributes {
		if view.Schema.Attributes[i].TFName == "owner_id" {
			owner = &view.Schema.Attributes[i]
		}
	}
	if owner == nil || !owner.Optional || owner.Computed || len(owner.PlanModifiers) != 0 {
		t.Fatalf("nullable association must be optional/configuration-owned, got %#v", owner)
	}
	src, err := RenderResource(view)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := format.Source(src); err != nil {
		t.Fatalf("invalid generated Go: %v\n%s", err, src)
	}
	text := string(src)
	for _, want := range []string{
		`else if state.OwnerId.IsNull() {`,
		`bodyAttributes.SetOwnerIdNil()`,
		`validators.CanonicalUUIDValidator()`,
		`"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"`,
		`state.OwnerId = types.StringValue(ownerId.String())`,
		`else if ok {`,
		`state.OwnerId = types.StringNull()`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in generated resource", want)
		}
	}
	if got := strings.Count(text, "bodyAttributes.SetOwnerIdNil()"); got != 2 {
		t.Errorf("got %d explicit-null setters, want Create and Update", got)
	}
	if !view.UsesCustomValidators || !view.UsesValidators {
		t.Error("scalar UUID validation must import the shared validators and framework interfaces")
	}
	if owner == nil || len(owner.Validators) != 1 || owner.Validators[0] != "validators.CanonicalUUIDValidator()" {
		t.Fatalf("nullable UUID must use the existing canonical validator: %#v", owner)
	}
	for _, unwanted := range []string{
		"UUIDStringValue", "datadog/internal/fwutils", "terraform-plugin-framework-validators/validators",
	} {
		if strings.Contains(text, unwanted) {
			t.Errorf("unexpected %q in generated resource", unwanted)
		}
	}
}

func TestResourceNullableReadAloneDoesNotEnableClearing(t *testing.T) {
	op := widgetResourceOperation()
	for _, body := range []*model.Schema{op.ResolvedGroup.Create.RequestSchema, op.ResolvedGroup.Update.RequestSchema, op.ResolvedGroup.Read.ResponseSchema} {
		operationAttributes(body).Properties["owner_id"] = &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string", Format: "uuid"}
	}
	operationAttributes(op.ResolvedGroup.Read.ResponseSchema).Properties["owner_id"].Nullable = true
	art, err := model.BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildResourceView(art)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range view.Schema.Attributes {
		if a.TFName == "owner_id" && (!a.Optional || !a.Computed) {
			t.Fatalf("non-nullable request association must keep Optional+Computed: %#v", a)
		}
	}
	src, err := RenderResource(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "SetOwnerIdNil()") {
		t.Fatal("response nullability must not invent request nil setters")
	}
}

func TestResourceNullableUUIDClearingBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name        string
		createNull  bool
		updateNull  bool
		required    bool
		withDefault bool
	}{
		{name: "create nullable only", createNull: true},
		{name: "update nullable only", updateNull: true},
		{name: "required", createNull: true, updateNull: true, required: true},
		{name: "defaulted", createNull: true, updateNull: true, withDefault: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := widgetResourceOperation()
			for i, body := range []*model.Schema{op.ResolvedGroup.Create.RequestSchema, op.ResolvedGroup.Update.RequestSchema, op.ResolvedGroup.Read.ResponseSchema} {
				attrs := operationAttributes(body)
				field := &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string", Format: "uuid", Nullable: true}
				if i == 0 {
					field.Nullable = tc.createNull
				}
				if i == 1 {
					field.Nullable = tc.updateNull
				}
				if tc.withDefault {
					field.HasDefault = true
					field.Default = model.SchemaDefault{Value: model.NewStringDefault("550e8400-e29b-41d4-a716-446655440003")}
				}
				attrs.Properties["owner_id"] = field
				if tc.required && i < 2 {
					attrs.Required = append(attrs.Required, "owner_id")
				}
			}
			art, err := model.BuildArtifact(op)
			if err != nil {
				t.Fatal(err)
			}
			view, err := BuildResourceView(art)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range view.Schema.Attributes {
				if a.TFName == "owner_id" && (a.Required != tc.required || a.Computed != !tc.required) {
					t.Fatalf("existing required/default presence must be preserved: %#v", a)
				}
			}
			src, err := RenderResource(view)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(src), "SetOwnerIdNil()") {
				t.Fatal("clearing must not change required, defaulted, or partly nullable requests")
			}
		})
	}
}
