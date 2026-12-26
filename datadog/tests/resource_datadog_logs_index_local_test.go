package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"sync"
	"testing"

	common "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/terraform-providers/terraform-provider-datadog/datadog"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// Exercise Terraform planning, the provider, and the API client against an offline HTTP
// fixture. It models the recorded responses; it does not verify the live API.
func TestUnitDatadogLogsIndex_DailyLimit(t *testing.T) {
	t.Parallel()
	const (
		address   = "datadog_logs_index.foo"
		indexName = "test-index"
		allLimits = `
  daily_limit_reset {
    reset_time       = "10:00"
    reset_utc_offset = "+02:00"
  }
  daily_limit_warning_threshold_percentage = 70`
		// Appended to the resource "foo", so that daily_limit is unknown while the resource "source" is created.
		unknownLimit = `
  daily_limit = datadog_logs_index.source.id == "with-limit" ? 3000 : null`
	)
	source := func(name string) string {
		return fmt.Sprintf(`
resource "datadog_logs_index" "source" {
  name = "%s"
  filter {
    query = "*"
  }
}
`, name)
	}

	var mu sync.Mutex
	var update string // body of the last update of the index "test-index"
	indexes := map[string]map[string]interface{}{}
	setLimit := func(name string, limit, reset, threshold interface{}) {
		indexes[name]["daily_limit"] = limit
		indexes[name]["daily_limit_reset"] = reset
		indexes[name]["daily_limit_warning_threshold_percentage"] = threshold
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		name := path.Base(r.URL.Path)
		body := map[string]interface{}{}
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decoding request: %v", err)
			}
		}
		switch r.Method {
		case http.MethodPost:
			name = body["name"].(string)
			indexes[name] = map[string]interface{}{"name": name}
		case http.MethodPut:
			if name == indexName {
				encoded, _ := json.Marshal(body)
				update = string(encoded)
			}
		case http.MethodDelete:
			delete(indexes, name)
			w.WriteHeader(http.StatusAccepted)
			return
		}
		index, ok := indexes[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// Omitted fields keep their value, and a new daily limit gets a default reset time.
		for key, value := range body {
			index[key] = value
		}
		if index["daily_limit"] != nil && index["daily_limit_reset"] == nil {
			index["daily_limit_reset"] = map[string]interface{}{"reset_time": "14:00", "reset_utc_offset": "+00:00"}
		}
		if body["disable_daily_limit"] == true {
			setLimit(name, nil, nil, nil)
		}
		if err := json.NewEncoder(w).Encode(index); err != nil {
			t.Errorf("encoding response: %v", err)
		}
	}))
	defer server.Close()

	config := common.NewConfiguration()
	config.Servers = common.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	accProvider := datadog.Provider()
	accProvider.ConfigureContextFunc = func(context.Context, *schema.ResourceData) (interface{}, diag.Diagnostics) {
		return &datadog.ProviderConfiguration{
			Auth:                context.Background(),
			DatadogApiInstances: &utils.ApiInstances{HttpClient: common.NewAPIClient(config)},
		}, nil
	}

	planned := func(attribute string, value knownvalue.Check) plancheck.PlanCheck {
		return plancheck.ExpectKnownValue(address, tfjsonpath.New(attribute), value)
	}
	unknown := func(attribute string) plancheck.PlanCheck {
		return plancheck.ExpectUnknownValue(address, tfjsonpath.New(attribute))
	}
	noReset := knownvalue.ListSizeExact(0)
	noUpdate := []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionNoop)}
	disableInUI := func() { setLimit(indexName, nil, nil, nil) }
	enableInUI := func() {
		setLimit(indexName, 500, map[string]interface{}{"reset_time": "08:00", "reset_utc_offset": "+01:00"}, 60)
	}

	// Each step starts from the result of the step before it. After each step, the plan must be empty.
	steps := []struct {
		name       string
		outside    func() // change made outside of Terraform
		limits     string
		other      string
		plan       []plancheck.PlanCheck
		wantUpdate string // without the fields that every update sends
		wantLimit  string
	}{
		{
			name:   "create with a limit",
			limits: "daily_limit = 1000" + allLimits,
			plan: []plancheck.PlanCheck{
				planned("daily_limit", knownvalue.Int64Exact(1000)),
				unknown("disable_daily_limit"),
			},
			wantLimit: "1000",
		},
		{
			name: "remove the limit",
			plan: []plancheck.PlanCheck{
				planned("disable_daily_limit", knownvalue.Bool(true)),
				planned("daily_limit", knownvalue.Null()),
				planned("daily_limit_reset", noReset),
				planned("daily_limit_warning_threshold_percentage", knownvalue.Int64Exact(0)),
			},
			wantUpdate: `"disable_daily_limit":true`,
			wantLimit:  "0",
		},
		{
			name:   "add the limit again",
			limits: "daily_limit = 2000",
			plan: []plancheck.PlanCheck{
				planned("disable_daily_limit", knownvalue.Bool(false)),
				planned("daily_limit", knownvalue.Int64Exact(2000)),
				unknown("daily_limit_reset"),
				unknown("daily_limit_warning_threshold_percentage"),
			},
			wantUpdate: `"daily_limit":2000`,
			wantLimit:  "2000",
		},
		{
			name:   "remove only the limit and configure the other options",
			limits: allLimits,
			plan: []plancheck.PlanCheck{
				planned("disable_daily_limit", knownvalue.Bool(true)),
				planned("daily_limit", knownvalue.Null()),
			},
			wantUpdate: `"daily_limit_reset":{"reset_time":"10:00","reset_utc_offset":"+02:00"},"daily_limit_warning_threshold_percentage":70,"disable_daily_limit":true`,
			wantLimit:  "0",
		},
		{
			name:   "add the limit again with the other options",
			limits: "daily_limit = 1000" + allLimits,
			plan: []plancheck.PlanCheck{
				planned("disable_daily_limit", knownvalue.Bool(false)),
				planned("daily_limit", knownvalue.Int64Exact(1000)),
				planned("daily_limit_reset", knownvalue.ListSizeExact(1)),
				planned("daily_limit_warning_threshold_percentage", knownvalue.Int64Exact(70)),
			},
			wantUpdate: `"daily_limit":1000,"daily_limit_reset":{"reset_time":"10:00","reset_utc_offset":"+02:00"},"daily_limit_warning_threshold_percentage":70`,
			wantLimit:  "1000",
		},
		{
			name:       "limit disabled in the UI",
			outside:    disableInUI,
			limits:     "daily_limit = 1000",
			plan:       []plancheck.PlanCheck{planned("disable_daily_limit", knownvalue.Bool(false))},
			wantUpdate: `"daily_limit":1000`,
			wantLimit:  "1000",
		},
		{
			name:       "disable_daily_limit is true",
			limits:     "daily_limit = 1000\n  disable_daily_limit = true",
			plan:       []plancheck.PlanCheck{planned("disable_daily_limit", knownvalue.Bool(true))},
			wantUpdate: `"daily_limit":1000,"daily_limit_reset":{"reset_time":"14:00","reset_utc_offset":"+00:00"},"disable_daily_limit":true`,
			wantLimit:  "0",
		},
		{
			name:       "disable_daily_limit is false",
			limits:     "daily_limit = 1000\n  disable_daily_limit = false",
			plan:       []plancheck.PlanCheck{planned("disable_daily_limit", knownvalue.Bool(false))},
			wantUpdate: `"daily_limit":1000`,
			wantLimit:  "1000",
		},
		{
			name:    "limit set in the UI and never configured",
			outside: enableInUI,
			plan: []plancheck.PlanCheck{
				planned("disable_daily_limit", knownvalue.Bool(true)),
				planned("daily_limit", knownvalue.Null()),
			},
			wantUpdate: `"disable_daily_limit":true`,
			wantLimit:  "0",
		},
		{
			name:      "ignore_changes without a limit",
			limits:    "daily_limit = 1000\n  lifecycle {\n    ignore_changes = [daily_limit]\n  }",
			plan:      noUpdate,
			wantLimit: "0",
		},
		{
			name:      "ignore_changes with a limit set in the UI",
			outside:   enableInUI,
			limits:    "lifecycle {\n    ignore_changes = [daily_limit]\n  }",
			plan:      noUpdate,
			wantLimit: "500",
		},
		{
			name:   "unknown limit that turns out to be null",
			limits: unknownLimit,
			other:  source("without-limit"),
			plan: []plancheck.PlanCheck{
				unknown("disable_daily_limit"),
				unknown("daily_limit"),
				unknown("daily_limit_reset"),
				unknown("daily_limit_warning_threshold_percentage"),
				// An index that is created without a limit
				plancheck.ExpectUnknownValue("datadog_logs_index.source", tfjsonpath.New("disable_daily_limit")),
			},
			wantUpdate: `"disable_daily_limit":true`,
			wantLimit:  "0",
		},
		{
			name: "unknown limit and reset time that turn out to be set",
			limits: unknownLimit + `
  dynamic "daily_limit_reset" {
    for_each = datadog_logs_index.source.id == "with-limit" ? [1] : []
    content {
      reset_time       = "12:00"
      reset_utc_offset = "+02:00"
    }
  }`,
			other:      source("with-limit"),
			plan:       []plancheck.PlanCheck{unknown("disable_daily_limit"), unknown("daily_limit")},
			wantUpdate: `"daily_limit":3000,"daily_limit_reset":{"reset_time":"12:00","reset_utc_offset":"+02:00"}`,
			wantLimit:  "3000",
		},
		{
			name:    "unknown limit that turns out to be null on an index without a limit",
			outside: disableInUI,
			limits:  unknownLimit + allLimits,
			other:   source("without-limit"),
			plan: []plancheck.PlanCheck{
				unknown("disable_daily_limit"),
				unknown("daily_limit_reset"),
				unknown("daily_limit_warning_threshold_percentage"),
			},
			wantLimit: "0",
		},
	}

	testCase := resource.TestCase{
		IsUnitTest: true,
		ProviderFactories: map[string]func() (*schema.Provider, error){
			"datadog": func() (*schema.Provider, error) { return accProvider, nil },
		},
	}
	for _, step := range steps {
		wantUpdate := ""
		if step.wantUpdate != "" {
			wantUpdate = fmt.Sprintf(`{%s,"exclusion_filters":[],"filter":{"query":"non-existent-query"},"tags":[]}`, step.wantUpdate)
		}
		testCase.Steps = append(testCase.Steps, resource.TestStep{
			PreConfig: func() {
				t.Log(step.name)
				update = ""
				if step.outside != nil {
					step.outside()
				}
			},
			Config:           testAccCheckDatadogLogsIndexDailyLimitConfig(indexName, step.limits) + step.other,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: step.plan},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(address, "daily_limit", step.wantLimit),
				resource.TestCheckResourceAttr(address, "disable_daily_limit", fmt.Sprint(step.wantLimit == "0")),
				func(*terraform.State) error {
					if update != wantUpdate {
						return fmt.Errorf("got the update %s, want %s", update, wantUpdate)
					}
					return nil
				},
			),
		})
	}
	resource.Test(t, testCase)
}
