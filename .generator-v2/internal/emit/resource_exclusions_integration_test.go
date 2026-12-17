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

// TestSavedFilterFieldExclusionRuntime compiles the generated saved-filter
// resource against the real SDK and exercises Terraform against a local HTTP API.
// Metadata remains in API responses but never enters Terraform requests/state.
func TestSavedFilterFieldExclusionRuntime(t *testing.T) {
	spec, err := parser.LoadSpec(filepath.Join("..", "testdata", "mini-oas", "saved_filter_exclusions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var op *model.Operation
	for _, candidate := range spec.Operations {
		if candidate.Tracking != nil && candidate.Tracking.ArtifactKind == model.ArtifactKindResource && candidate.Tracking.ArtifactName == "feature_flag_saved_filter_probe" {
			op = candidate
			break
		}
	}
	if op == nil {
		t.Fatal("saved-filter resource missing from fixture")
	}
	op, _, err = model.ExcludeResourceFields(op)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range op.ResolvedGroup.Operations(model.GroupRoleCreate, model.GroupRoleRead, model.GroupRoleUpdate, model.GroupRoleDelete) {
		if err := sdkbind.BindOperation(role); err != nil {
			t.Fatal(err)
		}
		if _, err := sdkbinding.Bind(role, nil); err != nil {
			t.Fatal(err)
		}
	}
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
		filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_exclusion_probe.go"):      write("resource.go", source),
		filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_exclusion_probe_test.go"): write("resource_test.go", []byte(savedFilterExclusionTestSource)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := write("overlay.json", overlay)
	cmd := exec.Command("make", "test", "UNIT_PKGS=./datadog/fwprovider", "TESTARGS=-run ^TestGeneratedSavedFilterExclusion -count=1 -vet=off")
	cmd.Dir = root
	// Retain CI's compiler limits when adding the probe's source overlay.
	cmd.Env = append(os.Environ(), "GOFLAGS="+strings.TrimSpace(os.Getenv("GOFLAGS")+" -overlay="+overlayPath), "GOPROXY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated resource lifecycle: %v\n%s", err, out)
	}
	t.Log(string(out))
}

const savedFilterExclusionTestSource = `package fwprovider

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "reflect"
 "strings"
 "sync"
 "testing"

 "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
 "github.com/hashicorp/terraform-plugin-framework/datasource"
 "github.com/hashicorp/terraform-plugin-framework/provider"
 "github.com/hashicorp/terraform-plugin-framework/providerserver"
 "github.com/hashicorp/terraform-plugin-framework/resource"
 "github.com/hashicorp/terraform-plugin-go/tfprotov6"
 tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
 "github.com/hashicorp/terraform-plugin-testing/terraform"
 "github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type exclusionProbeProvider struct{ client *datadog.APIClient }
func (*exclusionProbeProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) { r.TypeName="datadog_" }
func (*exclusionProbeProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {}
func (p *exclusionProbeProvider) Configure(_ context.Context, _ provider.ConfigureRequest, r *provider.ConfigureResponse) {
 r.ResourceData=&FrameworkProvider{DatadogApiInstances:&utils.ApiInstances{HttpClient:p.client},Auth:context.Background()}
}
func (*exclusionProbeProvider) Resources(context.Context) []func() resource.Resource {
 return []func() resource.Resource{func() resource.Resource {
  inner:=NewDatadogFeatureFlagSavedFilterProbeResource()
  return NewFrameworkResourceWrapper(&inner)
 }}
}
func (*exclusionProbeProvider) DataSources(context.Context) []func() datasource.DataSource { return nil }

func TestGeneratedSavedFilterExclusion(t *testing.T) {
 for _,kind:=range []string{"LIST","RULES"} { t.Run(kind,func(t *testing.T) {
  const id="11111111-1111-4111-8111-111111111111"
  const res="datadog_feature_flag_saved_filter_probe.test"
  const metadataKey="migration_metadata"
  migration:=map[string]interface{}{"source":"migration-cli","attempt":float64(2),"nested":map[string]interface{}{"synced":true}}
  var mu sync.Mutex
  var stored map[string]interface{}
  creates,updates:=0,0
  archived:=false
  server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
   mu.Lock(); defer mu.Unlock()
   w.Header().Set("Content-Type","application/json")
   if !strings.HasPrefix(r.URL.Path,"/api/v2/feature-flags/saved-filters") { t.Errorf("unexpected path %s",r.URL.Path); w.WriteHeader(404); return }
   if r.Method==http.MethodPost && r.URL.Path=="/api/v2/feature-flags/saved-filters/"+id+"/archive" {
    archived=true; w.WriteHeader(204); return
   }
   if r.Method==http.MethodPost || r.Method==http.MethodPatch {
    var body struct { Data struct { Attributes map[string]interface{} } }
    if err:=json.NewDecoder(r.Body).Decode(&body);err!=nil { t.Error(err);w.WriteHeader(400);return }
    if _,sent:=body.Data.Attributes[metadataKey];sent { t.Error("Terraform sent excluded migration metadata");w.WriteHeader(400);return }
    if r.Method==http.MethodPost {
     creates++
     // Simulate metadata added by another API consumer. The subsequent
     // import must not adopt it as Terraform-owned state.
     stored=map[string]interface{}{metadataKey:migration,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","created_by":"migration-probe"}
    } else { updates++ }
    for key,value:=range body.Data.Attributes { stored[key]=value }
    // Response rule/condition IDs are required by the public read schema.
    for _,rule:=range stored["targeting_rules"].([]interface{}) {
     rule:=rule.(map[string]interface{})
     rule["id"]="22222222-2222-4222-8222-222222222222"
     for _,condition:=range rule["conditions"].([]interface{}) {
      condition.(map[string]interface{})["id"]="33333333-3333-4333-8333-333333333333"
     }
    }
    if r.Method==http.MethodPost { w.WriteHeader(201) }
   } else if r.Method!=http.MethodGet || stored==nil { w.WriteHeader(404);return }
   if err:=json.NewEncoder(w).Encode(map[string]interface{}{"data":map[string]interface{}{"type":"saved-filters","id":id,"attributes":stored}});err!=nil { t.Error(err) }
  }))
  defer server.Close()
  cfg:=datadog.NewConfiguration()
  cfg.Servers=datadog.ServerConfigurations{{URL:server.URL}}
  cfg.HTTPClient=server.Client()
  client:=datadog.NewAPIClient(cfg)
  config:=func(description,values string) string {
   return fmt.Sprintf("resource %q %q {\n name=%q\n creation_type=%q\n description=%q\n targeting_rules=[{conditions=[{attribute=%q,operator=%q,value=%s}]}]\n}\n","datadog_feature_flag_saved_filter_probe","test","Migration metadata probe",kind,description,"user_id","ONE_OF",values)
  }
  check:=func(wantUpdates int) tfresource.TestCheckFunc {
   return func(*terraform.State) error {
    mu.Lock();defer mu.Unlock()
    if creates!=1 || updates!=wantUpdates { return fmt.Errorf("creates=%d updates=%d; want 1/%d",creates,updates,wantUpdates) }
    if !reflect.DeepEqual(stored[metadataKey],migration) { return fmt.Errorf("migration metadata was changed") }
    return nil
   }
  }
  updated:=config("Updated","[\"alpha\",\"beta\"]")
  tfresource.UnitTest(t,tfresource.TestCase{
   ProtoV6ProviderFactories:map[string]func()(tfprotov6.ProviderServer,error){"datadog":providerserver.NewProtocol6WithError(&exclusionProbeProvider{client:client})},
   CheckDestroy:func(*terraform.State) error {
    mu.Lock();defer mu.Unlock()
    if !archived { return fmt.Errorf("destroy did not archive the filter") }
    if !reflect.DeepEqual(stored[metadataKey],migration) { return fmt.Errorf("destroy changed metadata") }
    return nil
   },
   Steps:[]tfresource.TestStep{
    {Config:config("Original","[\"alpha\"]"),Check:tfresource.ComposeTestCheckFunc(check(0),tfresource.TestCheckNoResourceAttr(res,metadataKey),tfresource.TestCheckResourceAttr(res,"creation_type",kind))},
    {ResourceName:res,ImportState:true,ImportStateVerify:true},
    {Config:updated,Check:tfresource.ComposeTestCheckFunc(check(1),tfresource.TestCheckNoResourceAttr(res,metadataKey),tfresource.TestCheckResourceAttr(res,"description","Updated"),tfresource.TestCheckResourceAttr(res,"targeting_rules.0.conditions.0.value.#","2"))},
    {Config:updated,PlanOnly:true,ExpectNonEmptyPlan:false},
   },
  })
 }) }
}
`
