package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const (
	caseProjectTestType  = "datadog_case_management_project"
	caseProjectTestID    = "7774339f-477b-4dcd-b076-9c0d601c241e"
	caseProjectTestTypes = `"default_work_type_id":"00000000-0000-0000-0000-000000000001"`
	// Settings that the API returns for a new project.
	caseProjectTestNotification = `"notification":{"destinations":[1],"enabled":true,"notify_on_case_assignment":true,"notify_on_case_closed":true,"notify_on_case_comment":true,"notify_on_case_comment_mention":true,"notify_on_case_priority_change":true,"notify_on_case_status_change":true,"notify_on_case_unassignment":true}`
)

// caseProjectTest runs the provider against a fake API with one project, the way Terraform calls it.
type caseProjectTest struct {
	*testing.T
	server   tfprotov6.ProviderServer
	schema   resource.SchemaResponse
	project  map[string]any       // attributes of the project, nil when it does not exist
	respond  func(map[string]any) // changes the attributes in a response
	fail     string               // method that answers with 403
	replace  bool                 // PATCH replaces the settings instead of merging them
	list     []string             // keys that the list endpoint returns
	requests []string
}

func newCaseProjectTest(t *testing.T) *caseProjectTest {
	c := &caseProjectTest{T: t}
	api := httptest.NewServer(http.HandlerFunc(c.handle))
	t.Cleanup(api.Close)
	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: api.URL}}
	c.server = providerserver.NewProtocol6(&FrameworkProvider{
		Auth:                context.Background(),
		DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(config)},
		ConfigureCallbackFunc: func(*FrameworkProvider, *provider.ConfigureRequest, *ProviderSchema) diag.Diagnostics {
			return nil
		},
	})()
	_, err := c.server.ConfigureProvider(context.Background(), &tfprotov6.ConfigureProviderRequest{Config: &tfprotov6.DynamicValue{JSON: []byte(`{}`)}})
	require.NoError(t, err)
	NewCaseManagementProjectResource().Schema(context.Background(), resource.SchemaRequest{}, &c.schema)
	return c
}

func (c *caseProjectTest) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c.requests = append(c.requests, strings.TrimSpace(r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api/v2/cases/projects")+" "+string(body)))
	w.Header().Set("Content-Type", "application/json")
	if r.Method == c.fail {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"errors":["Forbidden"]}`)
		return
	}
	var request struct {
		Data struct{ Attributes map[string]any }
	}
	_ = json.Unmarshal(body, &request)
	switch r.Method {
	case http.MethodPost:
		c.project = caseProjectTestJSON(c, `{`+caseProjectTestTypes+`,"restricted":false,"settings":{`+caseProjectTestNotification+`}}`)
	case http.MethodPatch, http.MethodGet:
		if c.project == nil {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errors":[{"title":"project not found"}]}`)
			return
		}
	case http.MethodDelete:
		w.WriteHeader(map[bool]int{true: http.StatusNoContent, false: http.StatusNotFound}[c.project != nil])
		c.project = nil
		return
	}
	for name, value := range request.Data.Attributes {
		current, isObject := c.project[name].(map[string]any)
		if !isObject || c.replace {
			c.project[name] = value
			continue
		}
		for setting, value := range value.(map[string]any) {
			current[setting] = value
		}
	}
	// The API does not return the team.
	encoded, _ := json.Marshal(c.project)
	attributes := caseProjectTestJSON(c, string(encoded))
	delete(attributes, "team_uuid")
	if c.respond != nil {
		c.respond(attributes)
	}
	project := map[string]any{"id": caseProjectTestID, "type": "project", "attributes": attributes}
	if r.Method == http.MethodGet && !strings.HasSuffix(r.URL.Path, caseProjectTestID) {
		projects := []any{}
		for _, key := range c.list {
			listed := maps.Clone(attributes)
			listed["key"] = key
			projects = append(projects, map[string]any{"id": caseProjectTestID, "type": "project", "attributes": listed})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": projects})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": project})
}

func caseProjectTestJSON(t require.TestingT, document string) map[string]any {
	var value map[string]any
	require.NoError(t, json.Unmarshal([]byte(document), &value))
	return value
}

// takeRequests returns the requests since the last call.
func (c *caseProjectTest) takeRequests() []string {
	requests := c.requests
	c.requests = nil
	return requests
}

func (c *caseProjectTest) dynamic(value tftypes.Value) *tfprotov6.DynamicValue {
	encoded, err := tfprotov6.NewDynamicValue(value.Type(), value)
	require.NoError(c, err)
	return &encoded
}

func (c *caseProjectTest) decode(value *tfprotov6.DynamicValue) tftypes.Value {
	decoded, err := value.Unmarshal(c.schema.Schema.Type().TerraformType(context.Background()))
	require.NoError(c, err)
	return decoded
}

func (c *caseProjectTest) config(document string) tftypes.Value {
	return c.decode(&tfprotov6.DynamicValue{JSON: []byte(document)})
}

func (c *caseProjectTest) none() tftypes.Value {
	return tftypes.NewValue(c.schema.Schema.Type().TerraformType(context.Background()), nil)
}

func (c *caseProjectTest) model(state tftypes.Value) caseManagementProjectResourceModel {
	var model caseManagementProjectResourceModel
	diags := tfsdk.State{Schema: c.schema.Schema, Raw: state}.Get(context.Background(), &model)
	require.False(c, diags.HasError(), "%v", diags)
	return model
}

func (c *caseProjectTest) plan(state, config tftypes.Value) *tfprotov6.PlanResourceChangeResponse {
	// The proposed state holds only the configuration. That is what Terraform before 1.3 sends for the
	// omitted parts of a nested attribute, and the hardest case: every omitted value becomes unknown.
	planned, err := c.server.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName: caseProjectTestType, PriorState: c.dynamic(state), Config: c.dynamic(config), ProposedNewState: c.dynamic(config),
	})
	require.NoError(c, err)
	require.Empty(c, planned.Diagnostics)
	return planned
}

// apply plans and applies. It fails the test where Terraform would report an inconsistent result.
func (c *caseProjectTest) apply(state tftypes.Value, document string) (tftypes.Value, []*tfprotov6.Diagnostic) {
	config := c.config(document)
	planned := c.plan(state, config)
	applied, err := c.server.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName: caseProjectTestType, PriorState: c.dynamic(state), Config: c.dynamic(config), PlannedState: planned.PlannedState,
	})
	require.NoError(c, err)
	result := c.decode(applied.NewState)
	if len(applied.Diagnostics) > 0 {
		return result, applied.Diagnostics
	}
	require.NoError(c, tftypes.Walk(c.decode(planned.PlannedState), func(path *tftypes.AttributePath, want tftypes.Value) (bool, error) {
		if !want.IsKnown() || want.Type().Is(tftypes.Object{}) && !want.IsNull() {
			return want.IsKnown(), nil
		}
		got, _, err := tftypes.WalkAttributePath(result, path)
		require.NoError(c, err)
		require.True(c, want.Equal(got.(tftypes.Value)), "inconsistent result after apply: %s planned %s, got %s", path, want, got)
		return false, nil
	}))
	return result, nil
}

func (c *caseProjectTest) mustApply(state tftypes.Value, document string) tftypes.Value {
	state, diagnostics := c.apply(state, document)
	require.Empty(c, diagnostics)
	return state
}

func (c *caseProjectTest) refresh(state tftypes.Value) tftypes.Value {
	read, err := c.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{TypeName: caseProjectTestType, CurrentState: c.dynamic(state)})
	require.NoError(c, err)
	require.Empty(c, read.Diagnostics)
	return c.decode(read.NewState)
}

func (c *caseProjectTest) destroy(state tftypes.Value) []*tfprotov6.Diagnostic {
	deleted, err := c.server.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName: caseProjectTestType, PriorState: c.dynamic(state), Config: c.dynamic(c.none()), PlannedState: c.dynamic(c.none()),
	})
	require.NoError(c, err)
	return deleted.Diagnostics
}

func TestCaseManagementProjectLifecycle(t *testing.T) {
	c := newCaseProjectTest(t)
	const config = `{"key":"SEC","name":"Security"}`

	state := c.mustApply(c.none(), config)
	require.Equal(t, []string{`POST  {"data":{"attributes":{"key":"SEC","name":"Security"},"type":"project"}}`}, c.takeRequests())
	require.True(t, state.Equal(c.refresh(state)), "a refresh changes nothing")
	require.True(t, state.Equal(c.decode(c.plan(state, c.config(config)).PlannedState)), "the next plan is empty")
	model := c.model(state)
	require.Equal(t, "00000000-0000-0000-0000-000000000001", model.DefaultWorkTypeID.ValueString())
	require.Equal(t, "[]", model.EnabledCustomCaseTypes.String())
	require.True(t, model.Settings.Notification.NotifyOnCaseClosed.ValueBool())
	require.True(t, model.Settings.IntegrationMonitor.Enabled.IsNull(), "a setting that the API does not return is not made up")

	imported, err := c.server.ImportResourceState(context.Background(), &tfprotov6.ImportResourceStateRequest{TypeName: caseProjectTestType, ID: caseProjectTestID})
	require.NoError(t, err)
	require.True(t, state.Equal(c.refresh(c.decode(imported.ImportedResources[0].State))), "import reads every attribute")

	require.NotEmpty(t, c.plan(state, c.config(`{"key":"OPS","name":"Security"}`)).RequiresReplace)
	c.takeRequests()
	renamed := c.mustApply(state, `{"key":"SEC","name":"Renamed","team_uuid":"team-1","default_work_type_id":"type-1"}`)
	require.Equal(t, []string{`PATCH /` + caseProjectTestID + ` {"data":{"attributes":{"default_work_type_id":"type-1","name":"Renamed","team_uuid":"team-1"},"type":"project"}}`}, c.takeRequests())
	require.Equal(t, "team-1", c.model(c.refresh(renamed)).TeamUUID.ValueString(), "the API does not return the team")

	c.fail = http.MethodDelete
	require.NotEmpty(t, c.destroy(renamed))
	c.fail = ""
	require.Empty(t, c.destroy(renamed))
	require.Empty(t, c.destroy(renamed), "a project that is gone counts as deleted")
	require.True(t, c.refresh(renamed).IsNull(), "a project that is gone leaves the state")
}

func TestCaseManagementProjectSettings(t *testing.T) {
	c := newCaseProjectTest(t)
	state := c.mustApply(c.none(), `{"key":"SEC","name":"Security","team_uuid":"team-1","default_work_type_id":"type-1","enabled_custom_case_types":["type-1"],
		"settings":{"auto_close_inactive_cases":{"enabled":true,"max_inactive_time_in_secs":604800},
			"auto_transition_assigned_cases":{"auto_transition_assigned_cases_on_self_assigned":true},
			"notification":{"destinations":[],"notify_on_case_comment":false},
			"integration_monitor":{"enabled":true,"handle":"sec","case_type_id":"type-1","auto_resolve_enabled":false}}}`)
	require.Equal(t, []string{
		`POST  {"data":{"attributes":{"default_work_type_id":"type-1","enabled_custom_case_types":["type-1"],"key":"SEC","name":"Security","team_uuid":"team-1"},"type":"project"}}`,
		`PATCH /` + caseProjectTestID + ` {"data":{"attributes":{"settings":{` +
			`"auto_close_inactive_cases":{"enabled":true,"max_inactive_time_in_secs":604800},` +
			`"auto_transition_assigned_cases":{"auto_transition_assigned_cases_on_self_assigned":true},` +
			`"integration_monitor":{"auto_resolve_enabled":false,"case_type_id":"type-1","enabled":true,"handle":"sec"},` +
			`"notification":{"destinations":[],"enabled":true,"notify_on_case_assignment":true,"notify_on_case_closed":true,"notify_on_case_comment":false,"notify_on_case_comment_mention":true,"notify_on_case_priority_change":true,"notify_on_case_status_change":true,"notify_on_case_unassignment":true}` +
			`}},"type":"project"}}`,
	}, c.takeRequests())
	require.True(t, state.Equal(c.refresh(state)))
	c.takeRequests()

	// Every flag is written to its own field, and read from it.
	for _, flag := range []string{"enabled", "notify_on_case_assignment", "notify_on_case_closed", "notify_on_case_comment", "notify_on_case_comment_mention", "notify_on_case_priority_change", "notify_on_case_status_change", "notify_on_case_unassignment"} {
		c.project["settings"] = caseProjectTestJSON(t, `{`+caseProjectTestNotification+`}`)
		updated := c.mustApply(c.refresh(state), `{"key":"SEC","name":"Security","settings":{"notification":{"`+flag+`":false}}}`)
		notification := c.project["settings"].(map[string]any)["notification"].(map[string]any)
		require.Equal(t, false, notification[flag])
		for other, value := range notification {
			require.True(t, other == flag || value != false, "%s also changed %s", flag, other)
		}
		require.Equal(t, c.model(updated).Settings.Notification, c.model(c.refresh(updated)).Settings.Notification)
	}
}

func TestCaseManagementProjectUpdateKeepsForeignSettings(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprintf("replace=%t", replace), func(t *testing.T) {
			c := newCaseProjectTest(t)
			c.replace = replace
			state := c.mustApply(c.none(), `{"key":"SEC","name":"Security"}`)
			foreign := `"future_setting":{"id":7},
				"integration_incident":{"enabled":true,"incident_type":"i"},
				"integration_jira":{"inbound_creation":{"enabled":true,"work_type_id":"w"},"template_id":"j","new_field":1},
				"integration_on_call":{"enabled":true,"escalation_queries":[{"enabled":true,"id":"q2","query":"b","target":{"team_id":"t"}},{"enabled":true,"id":"q1","query":"a","target":{"user_id":"u"}}]},
				"integration_service_now":{"template_id":"s"}`
			c.project["settings"] = caseProjectTestJSON(t, `{`+foreign+`,"integration_monitor":{"enabled":true,"handle":"sec","new_field":"kept"}}`)
			c.project["columns_config"] = caseProjectTestJSON(t, `{"columns":[{"type":"status"}]}`)
			c.takeRequests()

			c.mustApply(c.refresh(state), `{"key":"SEC","name":"Security","settings":{"integration_monitor":{"enabled":false}}}`)
			requests := c.takeRequests()
			require.Len(t, requests, 3)
			require.Equal(t, "GET /"+caseProjectTestID, requests[1], "the settings are read again right before the update")
			settings, err := json.Marshal(c.project["settings"])
			require.NoError(t, err)
			require.JSONEq(t, `{`+foreign+`,"integration_monitor":{"enabled":false,"handle":"sec","new_field":"kept"}}`, string(settings))
			require.NotContains(t, requests[2], "columns_config")
		})
	}
}

func TestCaseManagementProjectOmittedAndEmpty(t *testing.T) {
	c := newCaseProjectTest(t)
	state := c.mustApply(c.none(), `{"key":"SEC","name":"Security","team_uuid":"team-1","default_work_type_id":"type-1","enabled_custom_case_types":["type-1"],
		"settings":{"auto_close_inactive_cases":{"enabled":true,"max_inactive_time_in_secs":604800},"integration_monitor":{"enabled":true,"handle":"sec"}}}`)
	c.takeRequests()

	for _, omitted := range []string{
		`{"key":"SEC","name":"Security"}`,
		`{"key":"SEC","name":"Security","settings":{}}`,
		`{"key":"SEC","name":"Security","settings":{"auto_close_inactive_cases":{},"integration_monitor":{}}}`,
	} {
		require.True(t, state.Equal(c.decode(c.plan(state, c.config(omitted)).PlannedState)), "omitting an attribute plans no change: %s", omitted)
	}
	state = c.mustApply(state, `{"key":"SEC","name":"Renamed"}`)
	require.Equal(t, []string{`PATCH /` + caseProjectTestID + ` {"data":{"attributes":{"name":"Renamed"},"type":"project"}}`}, c.takeRequests())
	require.True(t, state.Equal(c.refresh(state)))
	c.takeRequests()

	// The API can leave out an empty list.
	c.respond = func(attributes map[string]any) { delete(attributes, "enabled_custom_case_types") }
	state = c.mustApply(state, `{"key":"SEC","name":"Renamed","enabled_custom_case_types":[]}`)
	require.Equal(t, []string{`PATCH /` + caseProjectTestID + ` {"data":{"attributes":{"enabled_custom_case_types":[],"name":"Renamed"},"type":"project"}}`}, c.takeRequests())
	require.True(t, state.Equal(c.refresh(state)))
}

func TestCaseManagementProjectUnknownValues(t *testing.T) {
	c := newCaseProjectTest(t)
	const document = `{"key":"SEC","name":"Security","team_uuid":"t","default_work_type_id":"d","enabled_custom_case_types":["d"],"settings":{"notification":{"destinations":[2]},"integration_monitor":{"handle":"sec"}}}`
	state := c.mustApply(c.none(), document)
	root := tftypes.NewAttributePath()
	settings := root.WithAttributeName("settings")
	for _, unknown := range []*tftypes.AttributePath{
		root.WithAttributeName("key"),
		root.WithAttributeName("team_uuid"),
		root.WithAttributeName("default_work_type_id"),
		root.WithAttributeName("enabled_custom_case_types"),
		settings,
		settings.WithAttributeName("integration_monitor"),
		settings.WithAttributeName("integration_monitor").WithAttributeName("handle"),
		settings.WithAttributeName("notification").WithAttributeName("destinations"),
	} {
		config, err := tftypes.Transform(c.config(document), func(path *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
			if path.Equal(unknown) {
				return tftypes.NewValue(value.Type(), tftypes.UnknownValue), nil
			}
			return value, nil
		})
		require.NoError(t, err)
		validated, err := c.server.ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{TypeName: caseProjectTestType, Config: c.dynamic(config)})
		require.NoError(t, err)
		require.Empty(t, validated.Diagnostics, "%s", unknown)
		for _, prior := range []tftypes.Value{c.none(), state} {
			planned, _, err := tftypes.WalkAttributePath(c.decode(c.plan(prior, config).PlannedState), unknown)
			require.NoError(t, err)
			require.False(t, planned.(tftypes.Value).IsKnown(), "%s stays unknown in the plan", unknown)
		}
	}
}

func TestCaseManagementProjectValuesMissingFromResponse(t *testing.T) {
	c := newCaseProjectTest(t)
	c.respond = func(attributes map[string]any) {
		for name := range attributes {
			if name != "key" && name != "name" {
				delete(attributes, name)
			}
		}
	}
	const config = `{"key":"SEC","name":"Security","default_work_type_id":"d","enabled_custom_case_types":["d"],
		"settings":{"auto_close_inactive_cases":{"enabled":false,"max_inactive_time_in_secs":0},"notification":{"destinations":[2]},"integration_monitor":{"enabled":true,"handle":"","case_type_id":"t"}}}`
	created := c.model(c.mustApply(c.none(), config))
	require.Equal(t, "d", created.DefaultWorkTypeID.ValueString())
	require.Equal(t, `["d"]`, created.EnabledCustomCaseTypes.String())
	require.Equal(t, `[2]`, created.Settings.Notification.Destinations.String())
	require.True(t, created.Settings.Notification.Enabled.IsNull())

	c.respond = nil
	state := c.refresh(c.mustApply(c.none(), config))
	c.respond = func(attributes map[string]any) { delete(attributes, "settings") }
	state = c.mustApply(state, strings.Replace(config, `"Security"`, `"Renamed"`, 1))
	require.True(t, c.model(state).Settings.IntegrationMonitor.Enabled.ValueBool())

	settings := c.model(c.refresh(state)).Settings
	require.Equal(t, types.BoolValue(false), settings.AutoCloseInactiveCases.Enabled, "a setting that is off can be missing")
	require.Equal(t, types.Int64Value(0), settings.AutoCloseInactiveCases.MaxInactiveTimeInSecs)
	require.Equal(t, types.StringValue(""), settings.IntegrationMonitor.Handle)
	require.True(t, settings.IntegrationMonitor.Enabled.IsNull(), "a setting that is on and goes missing is drift")
	require.True(t, settings.IntegrationMonitor.CaseTypeID.IsNull())
}

func TestCaseManagementProjectFailures(t *testing.T) {
	const config = `{"key":"SEC","name":"Security","team_uuid":"team-1","settings":{"notification":{"enabled":false}}}`

	t.Run("create", func(t *testing.T) {
		c := newCaseProjectTest(t)
		c.fail = http.MethodPost
		state, diagnostics := c.apply(c.none(), config)
		require.Len(t, diagnostics, 1)
		require.True(t, state.IsNull())
		require.Len(t, c.takeRequests(), 1)
	})

	t.Run("settings after create", func(t *testing.T) {
		c := newCaseProjectTest(t)
		c.fail = http.MethodPatch
		state, diagnostics := c.apply(c.none(), config)
		require.Len(t, diagnostics, 1)
		require.Contains(t, diagnostics[0].Summary, "was created, but its settings were not applied")
		require.Contains(t, diagnostics[0].Detail, "Forbidden")
		model := c.model(state)
		require.Equal(t, caseProjectTestID, model.ID.ValueString())
		require.Equal(t, "team-1", model.TeamUUID.ValueString())
		require.True(t, model.Settings.Notification.Enabled.ValueBool(), "the state holds the settings in effect")
		require.True(t, state.Equal(c.refresh(state)))

		c.fail = ""
		c.mustApply(state, config)
		require.Equal(t, false, c.project["settings"].(map[string]any)["notification"].(map[string]any)["enabled"], "the next apply finishes the job")
	})

	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		t.Run("update "+method, func(t *testing.T) {
			c := newCaseProjectTest(t)
			before := c.mustApply(c.none(), `{"key":"SEC","name":"Before"}`)
			c.fail = method
			state, diagnostics := c.apply(before, config)
			require.Len(t, diagnostics, 1)
			require.True(t, state.Equal(before))
			require.Equal(t, "Before", c.project["name"])
		})
	}

	// The client cannot change settings that it cannot parse, so sending them back would drop the configured values.
	t.Run("unreadable settings", func(t *testing.T) {
		c := newCaseProjectTest(t)
		c.respond = func(attributes map[string]any) {
			attributes["settings"].(map[string]any)["integration_jira"] = "unexpected"
		}
		state, diagnostics := c.apply(c.none(), config)
		require.Len(t, diagnostics, 1)
		require.Equal(t, caseProjectTestID, c.model(state).ID.ValueString())
		require.Len(t, c.takeRequests(), 1)

		_, diagnostics = c.apply(state, config)
		require.Len(t, diagnostics, 1)
		require.Equal(t, []string{"GET /" + caseProjectTestID}, c.takeRequests())

		read, err := c.server.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{TypeName: caseProjectTestType, CurrentState: c.dynamic(state)})
		require.NoError(t, err)
		require.Len(t, read.Diagnostics, 1)
	})
}

// Showing a different case as drift would plan a replacement, which deletes all the cases of the project.
func TestCaseManagementProjectKeyInDifferentCase(t *testing.T) {
	t.Parallel()
	c := newCaseProjectTest(t)
	c.respond = func(attributes map[string]any) {
		attributes["key"] = strings.ToUpper(attributes["key"].(string))
	}
	const document = `{"name":"Security","key":"sec"}`
	state := c.refresh(c.mustApply(c.none(), document))
	require.Equal(t, "sec", c.model(state).Key.ValueString())
	require.Empty(t, c.plan(state, c.config(document)).RequiresReplace)

	imported, err := c.server.ImportResourceState(context.Background(), &tfprotov6.ImportResourceStateRequest{TypeName: caseProjectTestType, ID: caseProjectTestID})
	require.NoError(t, err)
	state = c.refresh(c.decode(imported.ImportedResources[0].State))
	require.Equal(t, "SEC", c.model(state).Key.ValueString())
	require.Empty(t, c.plan(state, c.config(document)).RequiresReplace)
	state = c.refresh(c.mustApply(state, document))
	require.Equal(t, "sec", c.model(state).Key.ValueString())
}

func TestCaseManagementProjectKeyValidation(t *testing.T) {
	c := newCaseProjectTest(t)
	for key, valid := range map[string]bool{"S": true, "ABCDEFGHIJ": true, "": false, "ABCDEFGHIJK": false, "CASE": false} {
		response, err := c.server.ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
			TypeName: caseProjectTestType, Config: c.dynamic(c.config(fmt.Sprintf(`{"key":%q,"name":"n"}`, key))),
		})
		require.NoError(t, err)
		require.Equal(t, valid, len(response.Diagnostics) == 0, "key %q", key)
	}
}
