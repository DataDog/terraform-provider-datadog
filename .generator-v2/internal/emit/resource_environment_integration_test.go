//go:build integration

package emit

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/parser"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/providermod"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/sdkbind"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/sdkbinding"
)

// TestEnvironmentNullableUUIDRuntime compiles the actual environment API shapes
// against the provider's pinned SDK, then applies generated code with Terraform
// against an in-memory HTTP API. No Datadog credentials or live requests are used.
func TestEnvironmentNullableUUIDRuntime(t *testing.T) {
	spec, err := parser.LoadSpec(filepath.Join("..", "testdata", "mini-oas", "feature_flag_environment_nullable_uuid.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var op *model.Operation
	for _, candidate := range spec.Operations {
		if candidate.Tracking != nil && candidate.Tracking.ArtifactKind == model.ArtifactKindResource && candidate.Tracking.ArtifactName == "feature_flag_environment" {
			op = candidate
			break
		}
	}
	if op == nil {
		t.Fatal("environment resource missing from fixture")
	}
	for _, role := range op.ResolvedGroup.Operations(model.GroupRoleCreate, model.GroupRoleRead, model.GroupRoleUpdate, model.GroupRoleDelete) {
		if err := sdkbind.BindOperation(role); err != nil {
			t.Fatal(err)
		}
		if _, err := sdkbinding.Bind(role, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Give the probe its own symbols, so the test remains additive after the
	// production environment resource is merged into the provider.
	op.Tracking.ArtifactName = "feature_flag_environment_probe"
	artifact, err := model.BuildArtifact(op)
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
	tmp := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(tmp, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	overlay, err := json.Marshal(struct{ Replace map[string]string }{Replace: map[string]string{
		filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_environment_probe.go"):      write("resource.go", source),
		filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_environment_probe_test.go"): write("resource_test.go", []byte(environmentNullableUUIDTestSource)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := write("overlay.json", overlay)
	cmd := exec.Command("make", "test", "UNIT_PKGS=./datadog/fwprovider", "TESTARGS=-run ^TestGeneratedEnvironmentNullableUUID -count=1 -vet=off")
	cmd.Dir = root
	// Retain CI's compiler limits when adding the probe's source overlay.
	cmd.Env = append(os.Environ(), "GOFLAGS="+strings.TrimSpace(os.Getenv("GOFLAGS")+" -overlay="+overlayPath), "GOPROXY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated resource lifecycle: %v\n%s", err, out)
	}
	t.Log(string(out))
}

const environmentNullableUUIDTestSource = `package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type nullableEnvironmentProvider struct{ client *datadog.APIClient }
func (*nullableEnvironmentProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) { r.TypeName = "datadog_" }
func (*nullableEnvironmentProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {}
func (p *nullableEnvironmentProvider) Configure(_ context.Context, _ provider.ConfigureRequest, r *provider.ConfigureResponse) {
	r.ResourceData = &FrameworkProvider{DatadogApiInstances: &utils.ApiInstances{HttpClient: p.client}, Auth: context.Background()}
}
func (*nullableEnvironmentProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource {
		inner := NewDatadogFeatureFlagEnvironmentProbeResource()
		return NewFrameworkResourceWrapper(&inner)
	}}
}
func (*nullableEnvironmentProvider) DataSources(context.Context) []func() datasource.DataSource { return nil }

func TestGeneratedEnvironmentNullableUUID(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	const owner = "550e8400-e29b-41d4-a716-446655440003"
	const replacement = "550e8400-e29b-41d4-a716-446655440004"
	const attr = "subject_authorization_oidc_provider_id"
	const res = "datadog_feature_flag_environment_probe.test"
	var mu sync.Mutex
	var stored map[string]interface{}
	var lastUpdate map[string]interface{}
	creates := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasPrefix(r.URL.Path, "/api/v2/feature-flags/environments") { t.Errorf("unexpected API path %s", r.URL.Path); w.WriteHeader(404); return }
		if r.Method == http.MethodDelete { stored = nil; w.WriteHeader(204); return }
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			var body struct{ Data struct{ Attributes map[string]interface{} } }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Error(err); w.WriteHeader(400); return }
			if r.Method == http.MethodPost {
				creates++
				stored = map[string]interface{}{"subject_authorization_state":"disabled", attr:nil, "terraform_managed":true, "observe_full_evaluation_data":false, "is_production":false, "require_feature_flag_approval":false}
			} else { lastUpdate = body.Data.Attributes }
			for key, value := range body.Data.Attributes { stored[key] = value }
			if value, ok := stored[attr].(string); ok {
				parsed, err := uuid.Parse(value)
				if err != nil { t.Error(err); w.WriteHeader(400); return }
				stored[attr] = parsed.String() // The real API canonicalizes UUIDs.
			}
			if stored["subject_authorization_state"] == "enabled" && stored[attr] == nil { w.WriteHeader(400); return }
			if r.Method == http.MethodPost { w.WriteHeader(201) }
		} else if stored == nil { w.WriteHeader(404); return }
		json.NewEncoder(w).Encode(map[string]interface{}{"data":map[string]interface{}{"type":"environments", "id":id, "attributes":stored}})
	}))
	defer server.Close()
	cfg := datadog.NewConfiguration()
	cfg.Servers = datadog.ServerConfigurations{{URL:server.URL}}
	cfg.HTTPClient = server.Client()
	client := datadog.NewAPIClient(cfg)
	config := func(state, owner string) string {
		value := ""
		if owner != "" { value = fmt.Sprintf("subject_authorization_oidc_provider_id = %q\n", owner) }
		return fmt.Sprintf("resource %q %q {\nname = %q\nqueries = [%q]\nsubject_authorization_state = %q\n%s}\n", "datadog_feature_flag_environment_probe", "test", "QA", "qa", state, value)
	}
	checkAPI := func(wantNull bool, wantID string) tfresource.TestCheckFunc {
		return func(*terraform.State) error {
			mu.Lock(); defer mu.Unlock()
			if creates != 1 { return fmt.Errorf("created %d times, want one", creates) }
			if wantNull {
				value, present := lastUpdate[attr]
				if !present || value != nil || stored[attr] != nil { return fmt.Errorf("clear must send explicit null; update=%v stored=%v", lastUpdate, stored) }
			} else if stored[attr] != strings.ToLower(wantID) { return fmt.Errorf("stored provider = %v, want %s", stored[attr], wantID) }
			return nil
		}
	}
	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"datadog":providerserver.NewProtocol6WithError(&nullableEnvironmentProvider{client:client})},
		CheckDestroy:func(*terraform.State) error { mu.Lock(); defer mu.Unlock(); if stored != nil { return fmt.Errorf("environment was not deleted") }; return nil },
		Steps:[]tfresource.TestStep{
			// Known noncanonical values must fail before the API creates anything.
			{Config:config("enabled", strings.ToUpper(owner)), PlanOnly:true, ExpectError:regexp.MustCompile("Non-canonical UUID")},
			{Config:config("enabled", "{"+owner+"}"), PlanOnly:true, ExpectError:regexp.MustCompile("Non-canonical UUID")},
			{Config:config("enabled", "not-a-uuid"), PlanOnly:true, ExpectError:regexp.MustCompile("Invalid UUID")},
			{Config:config("enabled", owner), PreConfig:func() { mu.Lock(); defer mu.Unlock(); if creates != 0 { t.Fatalf("invalid configuration created %d environments", creates) } }, Check:tfresource.ComposeTestCheckFunc(tfresource.TestCheckResourceAttr(res, attr, owner), tfresource.TestCheckResourceAttr(res, "terraform_managed", "true"), checkAPI(false, owner))},
			// Disabling with the ID still configured must preserve the link.
			{Config:config("disabled", owner), Check:tfresource.ComposeTestCheckFunc(tfresource.TestCheckResourceAttr(res, attr, owner), checkAPI(false, owner))},
			// Only the ID is removed in this step: planning must notice the clear
			// without relying on another attribute changing at the same time.
			{Config:config("disabled", ""), Check:tfresource.ComposeTestCheckFunc(tfresource.TestCheckNoResourceAttr(res, attr), checkAPI(true, ""))},
			{ResourceName:res, ImportState:true, ImportStateVerify:true},
			{Config:config("enabled", replacement), Check:tfresource.ComposeTestCheckFunc(tfresource.TestCheckResourceAttr(res, attr, replacement), checkAPI(false, replacement))},
		},
	})
}
`
