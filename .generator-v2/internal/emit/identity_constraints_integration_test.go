//go:build integration

package emit

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/parser"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/providermod"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/sdkbind"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/sdkbinding"
)

// ansiColor matches terminal color codes such as "\x1b[32m".
var ansiColor = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TestGeneratedIdentityConstraintValidation runs the full parser-to-schema chain
// and executes the emitted validators against the provider's pinned framework.
// Its Go overlay never changes provider files and it makes no API requests.
func TestGeneratedIdentityConstraintValidation(t *testing.T) {
	tmp := t.TempDir()
	write := func(name string, content []byte) string {
		t.Helper()
		path := filepath.Join(tmp, name)
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	input, err := os.ReadFile(filepath.Join("..", "testdata", "fixtures", "resource_derived_metric", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(input, &document); err != nil {
		t.Fatal(err)
	}
	schemas := document["components"].(map[string]any)["schemas"].(map[string]any)
	createData := schemas["DerivedMetricCreateData"].(map[string]any)
	createData["properties"].(map[string]any)["id"] = map[string]any{
		"description": "Constrained caller-assigned identity.",
		"allOf":       []any{map[string]any{"type": "string", "pattern": "^a"}},
		"pattern":     "z$", "minLength": 2, "maxLength": 12,
	}
	input, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := parser.LoadSpec(write("openapi.json", input))
	if err != nil {
		t.Fatal(err)
	}
	var operation *model.Operation
	for _, op := range spec.Operations {
		if op.Tracking != nil && op.Tracking.ArtifactKind == model.ArtifactKindResource {
			operation = op
			break
		}
	}
	if operation == nil {
		t.Fatal("missing fixture resource")
	}
	for _, op := range operation.ResolvedGroup.Operations() {
		if err := sdkbind.BindOperation(op); err != nil {
			t.Fatal(err)
		}
		if _, err := sdkbinding.Bind(op, nil); err != nil {
			t.Fatal(err)
		}
	}
	operation.Tracking.ArtifactName = "derived_metric_identity_probe"
	artifact, err := model.BuildArtifact(operation)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildResourceView(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyResourceAPIAccessor(&view, nil); err != nil {
		t.Fatal(err)
	}
	source, err := RenderResource(view)
	if err != nil {
		t.Fatal(err)
	}
	root, err := providermod.Root("")
	if err != nil {
		t.Fatal(err)
	}
	// Go resolves source paths through symlinked checkouts before applying an
	// overlay. Match those canonical paths rather than silently testing only
	// the unmodified provider package.
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{}
	stage := func(name string, content []byte) {
		t.Helper()
		replace[filepath.Join(root, "datadog", "fwprovider", name)] = write(name, content)
	}
	stage("zz_identity_resource_probe.go", source)
	idSchema := operation.ResolvedGroup.Create.RequestSchema.Properties["data"].Properties["id"]
	for _, combined := range []bool{false, true} {
		op := teamSingularOperation()
		op.SDKBinding = &model.SDKOperationBinding{Required: []model.SDKArgument{{
			Name: "team_id", GoName: "teamId", GoType: "string", Location: "path", Schema: model.CloneSchema(idSchema),
		}}}
		name := "team_identity_probe"
		if combined {
			name = "team_identity_search_probe"
			op.ResponseDataRefName = "Team"
			op.Tracking.Group.Search = "ListTeams"
			op.ResolvedGroup = &model.ResolvedGroup{Search: &model.Operation{
				Path: "/api/v2/team", OperationId: "ListTeams", Tag: "Teams", ItemRefName: "Team",
				ResponseSchema: obj(map[string]*model.Schema{"data": {Kind: model.SchemaKindArray, Items: op.ResponseSchema.Properties["data"]}}),
			}}
		}
		op.Tracking.ArtifactName = name
		art, err := model.BuildArtifact(op)
		if err != nil {
			t.Fatal(err)
		}
		ds, err := BuildDataSourceView(art)
		if err != nil {
			t.Fatal(err)
		}
		if err := ApplyAPIAccessor(&ds, nil); err != nil {
			t.Fatal(err)
		}
		source, err := RenderDataSource(ds)
		if err != nil {
			t.Fatal(err)
		}
		stage("zz_"+name+".go", source)
	}
	stage("zz_identity_validation_probe_test.go", []byte(identityValidationTestSource))
	overlay, err := json.Marshal(struct{ Replace map[string]string }{Replace: replace})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := write("overlay.json", overlay)
	cmd := exec.Command("make", "test", "UNIT_PKGS=./datadog/fwprovider", "TESTARGS=-overlay="+overlayPath+" -run ^TestGeneratedIdentityValidators -count=1 -vet=off")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated identity validation: %v\n%s", err, output)
	}
	// gotestsum colors its output in GitHub Actions, so strip the color codes
	// before looking for the PASS line.
	plain := ansiColor.ReplaceAllString(string(output), "")
	if !strings.Contains(plain, "PASS datadog/fwprovider.TestGeneratedIdentityValidators ") {
		t.Fatalf("provider validation test did not execute:\n%s", output)
	}
	t.Log(string(output))
}

const identityValidationTestSource = `package fwprovider

import (
 "context"
 "strings"
 "testing"

 "github.com/hashicorp/terraform-plugin-framework/datasource"
 dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
 "github.com/hashicorp/terraform-plugin-framework/path"
 "github.com/hashicorp/terraform-plugin-framework/resource"
 rsschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
 "github.com/hashicorp/terraform-plugin-framework/schema/validator"
 "github.com/hashicorp/terraform-plugin-framework/types"
)

func TestGeneratedIdentityValidators(t *testing.T) {
 ctx := context.Background()
 res := NewDatadogDerivedMetricIdentityProbeResource()
 var resourceSchema resource.SchemaResponse
 res.Schema(ctx, resource.SchemaRequest{}, &resourceSchema)
 name := resourceSchema.Schema.Attributes["name"].(rsschema.StringAttribute)
 if len(name.Validators) != 4 || !name.Required { t.Fatalf("name schema: %+v", name) }
 cases := []struct{name string; checks []validator.String}{ {"resource name", name.Validators} }
 for _, tc := range []struct{ds datasource.DataSource; required bool}{
  {NewDatadogTeamIdentityProbeDataSource(), true},
  {NewDatadogTeamIdentitySearchProbeDataSource(), false},
 } {
  var response datasource.SchemaResponse
  tc.ds.Schema(ctx, datasource.SchemaRequest{}, &response)
  id := response.Schema.Attributes["id"].(dsschema.StringAttribute)
  if len(id.Validators) != 3 || id.Required != tc.required || id.Optional == tc.required { t.Fatalf("lookup schema: %+v", id) }
  cases = append(cases, struct{name string; checks []validator.String}{"lookup id", id.Validators})
 }
 for _, tc := range cases {
  t.Run(tc.name, func(t *testing.T) {
   for _, sample := range []struct{value types.String; reject bool}{
    {types.StringValue("az"), false},
    {types.StringValue("abc"), true}, // Only the outer pattern rejects this.
    {types.StringValue("xbz"), true}, // Only the inner pattern rejects this.
    {types.StringValue("a"+strings.Repeat("x", 11)+"z"), true},
    {types.StringNull(), false},
    {types.StringUnknown(), false},
   } {
    rejected := false
    for _, check := range tc.checks {
     var response validator.StringResponse
     check.ValidateString(ctx, validator.StringRequest{Path:path.Root("identity"), ConfigValue:sample.value}, &response)
     rejected = rejected || response.Diagnostics.HasError()
    }
    if rejected != sample.reject { t.Errorf("value=%s rejected=%v, want %v", sample.value.String(), rejected, sample.reject) }
   }
  })
 }
}
`
