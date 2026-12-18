package emit

import (
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

func constrainedIdentitySchema() *model.Schema {
	min, max := int64(2), int64(12)
	return &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string", Description: "Caller-supplied identity.", MinLength: &min, MaxLength: &max, Pattern: "^a", AdditionalPatterns: []string{"z$"}}
}

func TestCallerAssignedNameConstraintValidators(t *testing.T) {
	op := identityResourceOperation()
	data := op.ResolvedGroup.Create.RequestSchema.Properties["data"]
	data.Properties["id"] = constrainedIdentitySchema()
	data.Required = append(data.Required, "id")
	// The API's canonical ID can differ from the name accepted by Create.
	op.ResolvedGroup.Update.RequestSchema.Properties["data"].Properties["id"].Pattern = "^update$"
	op.ResolvedGroup.Read.ResponseSchema.Properties["data"].Properties["id"].Pattern = "^response$"
	art, err := model.BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildResourceView(art)
	if err != nil {
		t.Fatal(err)
	}
	var validators []string
	for _, attr := range view.Schema.Attributes {
		if attr.TFName == "name" {
			validators = attr.Validators
		}
	}
	for _, want := range []string{
		"stringvalidator.LengthAtLeast(1)",
		"stringvalidator.UTF8LengthBetween(2, 12)",
		`stringvalidator.RegexMatches(regexp.MustCompile("^a"), "")`,
		`stringvalidator.RegexMatches(regexp.MustCompile("z$"), "")`,
	} {
		found := false
		for _, got := range validators {
			found = found || got == want
		}
		if !found {
			t.Errorf("missing %s in name validators %v", want, validators)
		}
	}
	assertIdentityValidatorSource(t, view.UsesRegexp, view.UsesValidators, func() ([]byte, error) { return RenderResource(view) })
}

func TestSingularLookupIdentityConstraintValidators(t *testing.T) {
	for _, tc := range []struct {
		name      string
		operation func() *model.Operation
	}{
		{"required by-id lookup", incidentTypeOperation},
		{"optional combined lookup", datastoreBothOperation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := tc.operation()
			parameter := op.Path[strings.LastIndex(op.Path, "{")+1 : len(op.Path)-1]
			op.SDKBinding = &model.SDKOperationBinding{Required: []model.SDKArgument{{Name: parameter, GoName: "lookupId", GoType: "string", Location: "path", Schema: constrainedIdentitySchema()}}}
			op.ResponseSchema.Properties["data"].Properties["id"].Pattern = "^response$"
			art, err := model.BuildArtifact(op)
			if err != nil {
				t.Fatal(err)
			}
			view, err := BuildDataSourceView(art)
			if err != nil {
				t.Fatal(err)
			}
			if !view.ByID || len(view.IDValidators) != 3 {
				t.Fatalf("lookup identity validators lost: %+v", view)
			}
			assertIdentityValidatorSource(t, view.UsesRegexp, view.UsesValidators, func() ([]byte, error) { return RenderDataSource(view) })
		})
	}
}

func assertIdentityValidatorSource(t *testing.T, usesRegexp, usesValidators bool, render func() ([]byte, error)) {
	t.Helper()
	if !usesRegexp || !usesValidators {
		t.Fatal("identity validators did not collect import flags")
	}
	source, err := render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"regexp"`,
		`"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"`,
		`"github.com/hashicorp/terraform-plugin-framework/schema/validator"`,
		"Validators: []validator.String{",
		"stringvalidator.UTF8LengthBetween(2, 12)",
		`stringvalidator.RegexMatches(regexp.MustCompile("^a"), "")`,
		`stringvalidator.RegexMatches(regexp.MustCompile("z$"), "")`,
	} {
		if !strings.Contains(string(source), want) {
			t.Errorf("rendered identity missing %s", want)
		}
	}
	if strings.Contains(string(source), "^response$") || strings.Contains(string(source), "^update$") {
		t.Fatal("canonical ID constraints leaked onto configurable identity")
	}
}

func TestComputedIdentitiesDoNotEmitInputValidators(t *testing.T) {
	op := incidentTypeResourceOperation(true)
	op.ResolvedGroup.Read.ResponseSchema.Properties["data"].Properties["id"] = constrainedIdentitySchema()
	art, err := model.BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildResourceView(art)
	if err != nil {
		t.Fatal(err)
	}
	if len(art.IdentityValidators) != 0 || view.UsesRegexp {
		t.Fatal("computed resource ID received input constraints")
	}
	search := powerpackSearchOperation()
	search.ResponseSchema.Properties["data"].Items.Properties["id"] = constrainedIdentitySchema()
	art, err = model.BuildArtifact(search)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := BuildDataSourceView(art)
	if err != nil {
		t.Fatal(err)
	}
	if len(art.IdentityValidators) != 0 || len(ds.IDValidators) != 0 || ds.UsesRegexp {
		t.Fatal("computed search ID received input constraints")
	}
}

func TestLookupIdentityDoesNotAttachNumericValidatorsToString(t *testing.T) {
	op := incidentTypeOperation()
	min := float64(1)
	op.SDKBinding = &model.SDKOperationBinding{Required: []model.SDKArgument{{Name: "incident_type_id", GoName: "lookupId", GoType: "int64", Location: "path", Schema: &model.Schema{Kind: model.SchemaKindPrimitive, Type: "integer", Format: "int64", Minimum: &min}}}}
	art, err := model.BuildArtifact(op)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildDataSourceView(art)
	if err != nil {
		t.Fatal(err)
	}
	if len(art.IdentityValidators) != 0 || len(view.IDValidators) != 0 {
		t.Fatal("numeric validators cannot validate a Terraform string identity")
	}
}

func TestIdentityPatternWarningUsesTerraformInputPath(t *testing.T) {
	for _, resource := range []bool{false, true} {
		op := incidentTypeOperation()
		path := "id"
		schema := &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string", Pattern: "(?=a)"}
		if resource {
			op = identityResourceOperation()
			data := op.ResolvedGroup.Create.RequestSchema.Properties["data"]
			data.Properties["id"] = schema
			data.Required = append(data.Required, "id")
			path = "name"
		} else {
			op.SDKBinding = &model.SDKOperationBinding{Required: []model.SDKArgument{{Name: "incident_type_id", GoName: "lookupId", GoType: "string", Location: "path", Schema: schema}}}
		}
		art, err := model.BuildArtifact(op)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, diag := range art.Diagnostics {
			if diag.Severity == model.SeverityWarning && strings.Contains(diag.Message, `attribute "`+path+`": skipping OpenAPI pattern`) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s warning: %+v", path, art.Diagnostics)
		}
		if len(art.IdentityValidators) != 0 {
			t.Fatal("unsupported pattern must not be emitted")
		}
	}
}
