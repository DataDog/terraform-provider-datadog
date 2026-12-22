package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

func TestAccCIVisibilityGitHubStatus_LocalLifecycle(t *testing.T) {
	var mu sync.Mutex
	accountEnabled, repositoryEnabled := false, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if req.URL.Path != "/api/v2/ci/github/accounts" {
			http.Error(w, "unexpected path", http.StatusNotFound)
			return
		}
		if req.Method == http.MethodPatch {
			var body struct {
				Data struct {
					Attributes struct {
						Account    string `json:"account"`
						Host       string `json:"host"`
						Enabled    *bool  `json:"enabled"`
						Repository *struct {
							Name    string `json:"name"`
							Enabled bool   `json:"enabled"`
						} `json:"repository"`
					} `json:"attributes"`
				} `json:"data"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			attrs := body.Data.Attributes
			if attrs.Host != "github.com" || attrs.Account != "example" {
				http.Error(w, "unexpected account", http.StatusBadRequest)
				return
			}
			if attrs.Enabled != nil {
				accountEnabled = *attrs.Enabled
			}
			if attrs.Repository != nil {
				if attrs.Repository.Name != "app" {
					http.Error(w, "unexpected repository", http.StatusBadRequest)
					return
				}
				repositoryEnabled = attrs.Repository.Enabled
			}
		} else if req.Method != http.MethodGet {
			http.Error(w, "unexpected method", http.StatusMethodNotAllowed)
			return
		}
		entry := map[string]interface{}{
			"id": "github.com/example", "type": "ci_github_account",
			"attributes": map[string]interface{}{
				"host": "github.com", "account": "example", "enabled": accountEnabled, "repo_count": 1,
				"repositories": []interface{}{map[string]interface{}{"name": "app", "enabled": repositoryEnabled}},
			},
		}
		var data interface{} = entry
		if req.Method == http.MethodGet {
			data = []interface{}{entry}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]interface{}{"data": data}); err != nil {
			t.Errorf("writing response: %v", err)
		}
	}))
	defer server.Close()

	cfg := datadog.NewConfiguration()
	cfg.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	cfg.OperationServers = nil
	cfg.HTTPClient = server.Client()
	fw := &fwprovider.FrameworkProvider{
		Auth: context.Background(), DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(cfg)},
		ConfigureCallbackFunc: func(*fwprovider.FrameworkProvider, *provider.ConfigureRequest, *fwprovider.ProviderSchema) diag.Diagnostics {
			return nil
		},
	}
	config := func(enabled bool) string {
		return fmt.Sprintf(`
provider "datadog" { validate = "false" }
resource "datadog_ci_visibility_github_status" "account" {
  host = "github.com"
  account = "example"
  enabled = %[1]t
}
resource "datadog_ci_visibility_github_status" "repository" {
  host = "github.com"
  account = "example"
  repository = "app"
  enabled = %[1]t
}
data "datadog_ci_visibility_github_account" "test" {
  host = "github.com"
  account = "example"
  depends_on = [datadog_ci_visibility_github_status.account, datadog_ci_visibility_github_status.repository]
}
data "datadog_ci_visibility_github_accounts" "test" {
  depends_on = [datadog_ci_visibility_github_status.account, datadog_ci_visibility_github_status.repository]
}
`, enabled)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"datadog": providerserver.NewProtocol6WithError(fw),
		},
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("datadog_ci_visibility_github_status.account", "id", "github.com/example"),
					resource.TestCheckResourceAttr("datadog_ci_visibility_github_status.repository", "id", "github.com/example/app"),
					resource.TestCheckResourceAttr("data.datadog_ci_visibility_github_account.test", "enabled", "true"),
					resource.TestCheckResourceAttr("data.datadog_ci_visibility_github_accounts.test", "accounts.0.repositories.0.enabled", "true"),
				),
			},
			{
				Config: config(false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("datadog_ci_visibility_github_status.account", "enabled", "false"),
					resource.TestCheckResourceAttr("datadog_ci_visibility_github_status.repository", "enabled", "false"),
				),
			},
			{ResourceName: "datadog_ci_visibility_github_status.account", ImportState: true, ImportStateVerify: true},
			{ResourceName: "datadog_ci_visibility_github_status.repository", ImportState: true, ImportStateVerify: true},
			{Config: config(true)},
		},
	})
	mu.Lock()
	defer mu.Unlock()
	if !accountEnabled || !repositoryEnabled {
		t.Error("destroy must leave account and repository settings unchanged")
	}
}
