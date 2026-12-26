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

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

const (
	reportScheduleTestID     = "11111111-2222-3333-4444-555555555555"
	reportScheduleTestTab    = "66666666-7777-8888-9999-aaaaaaaaaaaa"
	reportScheduleTestRrule  = "DTSTART;TZID=America/New_York:20260601T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO"
	reportScheduleTestCreate = "POST /api/v2/reporting/schedule"
	reportScheduleTestItem   = "/api/v2/reporting/schedule/" + reportScheduleTestID
	reportScheduleTestToggle = "PATCH " + reportScheduleTestItem + "/toggle"
)

// reportScheduleTestAPI is a fake API that holds at most one schedule, behind the real provider server.
type reportScheduleTestAPI struct {
	t        *testing.T
	provider tfprotov6.ProviderServer
	schedule map[string]any                      // attributes, nil when there is no schedule
	fail     map[string]int                      // "METHOD /path" to the error status it returns
	respond  func(schedule, data map[string]any) // changes a response before it is sent
	calls    []string                            // "METHOD /path" of each request
	bodies   []string                            // body of each request that is not a GET
}

func newReportScheduleTestAPI(t *testing.T) *reportScheduleTestAPI {
	t.Helper()
	ctx := context.Background()
	a := &reportScheduleTestAPI{t: t, fail: map[string]int{}}
	server := httptest.NewServer(a)
	t.Cleanup(server.Close)

	p := New()
	a.provider = providerserver.NewProtocol6(p)()
	var schema provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &schema)
	config := tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)}
	for name, value := range map[string]string{"api_url": server.URL, "api_key": "key", "app_key": "key", "validate": "false", "http_client_retry_enabled": "false"} {
		require.Empty(t, config.SetAttribute(ctx, path.Root(name), value))
	}
	response, err := a.provider.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: reportScheduleTestValue(t, config)})
	require.NoError(t, err)
	require.Empty(t, response.Diagnostics)
	return a
}

func (a *reportScheduleTestAPI) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	call := req.Method + " " + req.URL.Path
	a.calls = append(a.calls, call)
	raw, _ := io.ReadAll(req.Body)
	var body struct {
		Data struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	if len(raw) > 0 {
		a.bodies = append(a.bodies, string(raw))
		if err := json.Unmarshal(raw, &body); err != nil {
			a.t.Errorf("invalid request body: %v", err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	status := a.fail[call]
	if status == 0 && a.schedule == nil && call != reportScheduleTestCreate {
		status = http.StatusNotFound
	}
	if status != 0 {
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"errors":[{"title":%q}]}`, http.StatusText(status))
		return
	}
	if call == reportScheduleTestCreate {
		a.schedule = map[string]any{"status": "active", "tab_id": nil, "delivery_format": nil, "next_recurrence": nil}
	}
	maps.Copy(a.schedule, body.Data.Attributes)
	schedule := maps.Clone(a.schedule)
	data := map[string]any{
		"id": reportScheduleTestID, "type": "schedule", "attributes": schedule,
		"relationships": map[string]any{"author": map[string]any{"data": map[string]any{"id": "author", "type": "users"}}},
	}
	if a.respond != nil {
		a.respond(schedule, data)
	}
	if req.Method == http.MethodDelete {
		a.schedule = nil
	}
	if call == reportScheduleTestCreate {
		w.WriteHeader(http.StatusCreated)
	}
	if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
		a.t.Error(err)
	}
}

func reportScheduleTestState(t *testing.T, model *reportScheduleModel) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	var schema resource.SchemaResponse
	NewReportScheduleResource().Schema(ctx, resource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)}
	if model != nil {
		require.Empty(t, state.Set(ctx, model))
	}
	return state
}

func reportScheduleTestValue(t *testing.T, state tfsdk.State) *tfprotov6.DynamicValue {
	t.Helper()
	value, err := tfprotov6.NewDynamicValue(state.Raw.Type(), state.Raw)
	require.NoError(t, err)
	return &value
}

func reportScheduleTestAttribute(t *testing.T, state tfsdk.State, name string) types.String {
	t.Helper()
	var value types.String
	require.Empty(t, state.GetAttribute(context.Background(), path.Root(name), &value))
	return value
}

func (a *reportScheduleTestAPI) decode(value *tfprotov6.DynamicValue) tfsdk.State {
	a.t.Helper()
	state := reportScheduleTestState(a.t, nil)
	if value != nil {
		raw, err := value.Unmarshal(state.Raw.Type())
		require.NoError(a.t, err)
		state.Raw = raw
	}
	return state
}

func reportScheduleTestErrors(diagnostics []*tfprotov6.Diagnostic) string {
	var errors []string
	for _, diagnostic := range diagnostics {
		errors = append(errors, diagnostic.Summary+": "+diagnostic.Detail)
	}
	return strings.Join(errors, "\n")
}

func (a *reportScheduleTestAPI) validate(config tfsdk.State) string {
	a.t.Helper()
	response, err := a.provider.ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
		TypeName: "datadog_report_schedule", Config: reportScheduleTestValue(a.t, config),
	})
	require.NoError(a.t, err)
	return reportScheduleTestErrors(response.Diagnostics)
}

// plan proposes the prior value for each computed attribute that config leaves out, as Terraform does.
func (a *reportScheduleTestAPI) plan(prior, config tfsdk.State) (tfsdk.State, []*tftypes.AttributePath) {
	a.t.Helper()
	ctx := context.Background()
	require.Empty(a.t, a.validate(config))
	proposed := tfsdk.State{Schema: config.Schema, Raw: config.Raw}
	if !prior.Raw.IsNull() {
		for _, name := range []string{"id", "tab_id", "delivery_format", "status"} {
			if reportScheduleTestAttribute(a.t, config, name).IsNull() {
				require.Empty(a.t, proposed.SetAttribute(ctx, path.Root(name), reportScheduleTestAttribute(a.t, prior, name)))
			}
		}
	}
	response, err := a.provider.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName: "datadog_report_schedule", PriorState: reportScheduleTestValue(a.t, prior),
		Config: reportScheduleTestValue(a.t, config), ProposedNewState: reportScheduleTestValue(a.t, proposed),
	})
	require.NoError(a.t, err)
	require.Empty(a.t, reportScheduleTestErrors(response.Diagnostics))
	return a.decode(response.PlannedState), response.RequiresReplace
}

// apply plans and applies config, and rejects a new state that contradicts the plan, as Terraform does.
func (a *reportScheduleTestAPI) apply(prior tfsdk.State, config reportScheduleModel) (tfsdk.State, string) {
	a.t.Helper()
	configState := reportScheduleTestState(a.t, &config)
	planned, _ := a.plan(prior, configState)
	a.calls, a.bodies = nil, nil
	response, err := a.provider.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "datadog_report_schedule", PriorState: reportScheduleTestValue(a.t, prior),
		Config: reportScheduleTestValue(a.t, configState), PlannedState: reportScheduleTestValue(a.t, planned),
	})
	require.NoError(a.t, err)
	state := a.decode(response.NewState)
	if len(response.Diagnostics) == 0 {
		var want, got map[string]tftypes.Value
		require.NoError(a.t, planned.Raw.As(&want))
		require.NoError(a.t, state.Raw.As(&got))
		for name, value := range want {
			require.True(a.t, !value.IsFullyKnown() || value.Equal(got[name]), "%s: planned %s, got %s", name, value, got[name])
		}
	}
	return state, reportScheduleTestErrors(response.Diagnostics)
}

func (a *reportScheduleTestAPI) read(state tfsdk.State) (tfsdk.State, string) {
	a.t.Helper()
	response, err := a.provider.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{
		TypeName: "datadog_report_schedule", CurrentState: reportScheduleTestValue(a.t, state),
	})
	require.NoError(a.t, err)
	return a.decode(response.NewState), reportScheduleTestErrors(response.Diagnostics)
}

func (a *reportScheduleTestAPI) destroy(state tfsdk.State) string {
	a.t.Helper()
	null := reportScheduleTestValue(a.t, reportScheduleTestState(a.t, nil))
	a.calls = nil
	response, err := a.provider.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "datadog_report_schedule", PriorState: reportScheduleTestValue(a.t, state), Config: null, PlannedState: null,
	})
	require.NoError(a.t, err)
	require.Equal(a.t, len(response.Diagnostics) == 0, a.decode(response.NewState).Raw.IsNull())
	return reportScheduleTestErrors(response.Diagnostics)
}

func reportScheduleTestMinimal() reportScheduleModel {
	return reportScheduleModel{
		ResourceID:   types.StringValue("abc-def-ghi"),
		ResourceType: types.StringValue("dashboard"),
		Title:        types.StringValue("Weekly report"),
		Recipients:   []string{"user@example.com"},
		Rrule:        types.StringValue(reportScheduleTestRrule),
		Timezone:     types.StringValue("America/New_York"),
		Timeframe:    types.StringValue("1w"),
	}
}

func reportScheduleTestFull() reportScheduleModel {
	config := reportScheduleTestMinimal()
	config.Description = types.StringValue("Weekly summary")
	config.Recipients = []string{"slack:T01234567.C01234567.alerts", "user@example.com"}
	config.TemplateVariables = []reportScheduleTemplateVariableModel{{Name: types.StringValue("env"), Values: []string{"prod", "staging"}}}
	config.TabID = types.StringValue(reportScheduleTestTab)
	config.DeliveryFormat = types.StringValue("pdf_and_png")
	config.Status = types.StringValue("inactive")
	return config
}

func TestReportScheduleLifecycle(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	none := reportScheduleTestState(t, nil)
	rrule, _ := json.Marshal(reportScheduleTestRrule)

	state, errors := a.apply(none, reportScheduleTestMinimal())
	require.Empty(t, errors)
	require.Equal(t, []string{reportScheduleTestCreate}, a.calls, "a schedule without a status needs no toggle")
	require.JSONEq(t, `{"data":{"type":"schedule","attributes":{
		"resource_id":"abc-def-ghi","resource_type":"dashboard","title":"Weekly report","description":"",
		"recipients":["user@example.com"],"rrule":`+string(rrule)+`,"timezone":"America/New_York","timeframe":"1w",
		"template_variables":[]}}}`, a.bodies[0])
	require.Equal(t, reportScheduleTestID, reportScheduleTestAttribute(t, state, "id").ValueString())
	require.Equal(t, "active", reportScheduleTestAttribute(t, state, "status").ValueString())
	require.True(t, reportScheduleTestAttribute(t, state, "tab_id").IsNull())
	require.True(t, reportScheduleTestAttribute(t, state, "delivery_format").IsNull())

	refreshed, errors := a.read(state)
	require.Empty(t, errors)
	require.True(t, refreshed.Raw.Equal(state.Raw), "a refresh must not change what the create stored")
	minimal := reportScheduleTestMinimal()
	planned, _ := a.plan(state, reportScheduleTestState(t, &minimal))
	require.True(t, planned.Raw.Equal(state.Raw), "an unchanged configuration must plan no change")

	state, errors = a.apply(state, reportScheduleTestFull())
	require.Empty(t, errors)
	require.Equal(t, []string{"PATCH " + reportScheduleTestItem, reportScheduleTestToggle}, a.calls)
	require.JSONEq(t, `{"data":{"type":"schedule","attributes":{
		"title":"Weekly report","description":"Weekly summary",
		"recipients":["slack:T01234567.C01234567.alerts","user@example.com"],
		"rrule":`+string(rrule)+`,"timezone":"America/New_York","timeframe":"1w",
		"template_variables":[{"name":"env","values":["prod","staging"]}],
		"tab_id":"`+reportScheduleTestTab+`","delivery_format":"pdf_and_png"}}}`, a.bodies[0])
	require.JSONEq(t, `{"data":{"type":"schedule","attributes":{"status":"inactive"}}}`, a.bodies[1])

	imported, err := a.provider.ImportResourceState(context.Background(), &tfprotov6.ImportResourceStateRequest{TypeName: "datadog_report_schedule", ID: reportScheduleTestID})
	require.NoError(t, err)
	require.Empty(t, imported.Diagnostics)
	refreshed, errors = a.read(a.decode(imported.ImportedResources[0].State))
	require.Empty(t, errors)
	require.True(t, refreshed.Raw.Equal(state.Raw), "an import must read every attribute")

	require.Empty(t, a.destroy(state))
	require.Equal(t, []string{"DELETE " + reportScheduleTestItem}, a.calls)
}

func TestReportScheduleCreateInactive(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	state, errors := a.apply(reportScheduleTestState(t, nil), reportScheduleTestFull())
	require.Empty(t, errors)
	require.Equal(t, []string{reportScheduleTestCreate, reportScheduleTestToggle}, a.calls)
	require.Contains(t, a.bodies[0], `"tab_id":"`+reportScheduleTestTab+`"`)
	require.Contains(t, a.bodies[0], `"delivery_format":"pdf_and_png"`)
	require.JSONEq(t, `{"data":{"type":"schedule","attributes":{"status":"inactive"}}}`, a.bodies[1])
	require.Equal(t, "inactive", reportScheduleTestAttribute(t, state, "status").ValueString())
	require.Equal(t, "inactive", a.schedule["status"])
}

func TestReportScheduleHalfwayFailures(t *testing.T) {
	none := reportScheduleTestState(t, nil)

	t.Run("create", func(t *testing.T) {
		a := newReportScheduleTestAPI(t)
		a.fail[reportScheduleTestCreate] = http.StatusForbidden
		state, errors := a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "error creating report schedule")
		require.NotContains(t, errors, "was saved")
		require.Equal(t, []string{reportScheduleTestCreate}, a.calls)
		require.True(t, state.Raw.IsNull())
	})

	t.Run("toggle after create", func(t *testing.T) {
		a := newReportScheduleTestAPI(t)
		a.fail[reportScheduleTestToggle] = http.StatusForbidden
		state, errors := a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "report schedule "+reportScheduleTestID+" exists, but setting its status to `inactive` failed")
		require.Contains(t, errors, "Forbidden")
		require.Equal(t, "active", reportScheduleTestAttribute(t, state, "status").ValueString())
		refreshed, errors := a.read(state)
		require.Empty(t, errors)
		require.True(t, refreshed.Raw.Equal(state.Raw), "the state must match the schedule that exists")
	})

	t.Run("unreadable create response", func(t *testing.T) {
		a := newReportScheduleTestAPI(t)
		a.respond = func(schedule, _ map[string]any) { schedule["status"] = "unknown_status" }
		state, errors := a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "the report schedule was saved, but the API response could not be read")
		require.Equal(t, reportScheduleTestID, reportScheduleTestAttribute(t, state, "id").ValueString(), "the schedule exists, so it must stay tracked")

		require.Equal(t, []string{reportScheduleTestCreate, reportScheduleTestToggle}, a.calls, "a schedule that should be inactive must not send reports")
		require.Equal(t, "inactive", a.schedule["status"])

		a.respond = func(_, data map[string]any) { delete(data, "relationships") } // the client then drops the whole response
		state, errors = a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "the report schedule was saved, but the API response could not be read")
		require.Equal(t, reportScheduleTestID, reportScheduleTestAttribute(t, state, "id").ValueString())
		require.Equal(t, "inactive", a.schedule["status"])

		_, errors = a.apply(none, reportScheduleTestMinimal())
		require.Contains(t, errors, "the report schedule was saved, but the API response could not be read")
		require.Equal(t, []string{reportScheduleTestCreate}, a.calls, "a schedule without a status needs no toggle")

		a.fail[reportScheduleTestToggle] = http.StatusForbidden
		_, errors = a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "the report schedule was saved, but the API response could not be read")
		require.Contains(t, errors, "report schedule "+reportScheduleTestID+" exists, but setting its status to `inactive` failed")
		delete(a.fail, reportScheduleTestToggle)

		a.respond = func(_, data map[string]any) { delete(data, "id") }
		state, errors = a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "the report schedule was saved, but the API response could not be read")
		require.True(t, state.Raw.IsNull(), "a schedule cannot be tracked without its ID")

		a.respond = func(_, data map[string]any) { data["id"] = "not-a-uuid" }
		state, errors = a.apply(none, reportScheduleTestFull())
		require.Contains(t, errors, "invalid report schedule ID")
		require.Equal(t, "active", reportScheduleTestAttribute(t, state, "status").ValueString())
	})

	t.Run("unreadable update response", func(t *testing.T) {
		a := newReportScheduleTestAPI(t)
		prior, errors := a.apply(none, reportScheduleTestMinimal())
		require.Empty(t, errors)
		a.respond = func(_, data map[string]any) { delete(data, "id") }
		state, errors := a.apply(prior, reportScheduleTestFull())
		require.Contains(t, errors, "the report schedule was saved, but the API response could not be read")
		require.Equal(t, []string{"PATCH " + reportScheduleTestItem, reportScheduleTestToggle}, a.calls, "the ID is known, so the schedule must be paused")
		require.Equal(t, "inactive", a.schedule["status"])
		require.True(t, state.Raw.Equal(prior.Raw), "the next plan must show the update again")

		a.schedule["status"] = "active"
		a.respond = func(schedule, data map[string]any) { data["id"], schedule["status"] = "not-a-uuid", "unknown_status" }
		state, _ = a.apply(prior, reportScheduleTestFull())
		require.Equal(t, "inactive", a.schedule["status"])
		require.True(t, state.Raw.Equal(prior.Raw), "a response must not change the ID")
	})

	t.Run("patch", func(t *testing.T) {
		a := newReportScheduleTestAPI(t)
		prior, errors := a.apply(none, reportScheduleTestMinimal())
		require.Empty(t, errors)
		a.fail["PATCH "+reportScheduleTestItem] = http.StatusForbidden
		state, errors := a.apply(prior, reportScheduleTestFull())
		require.Contains(t, errors, "error updating report schedule")
		require.NotContains(t, errors, "was saved")
		require.Equal(t, []string{"PATCH " + reportScheduleTestItem}, a.calls, "a failed update must not change the status")
		require.True(t, state.Raw.Equal(prior.Raw))
	})

	for _, status := range []string{"active", "inactive"} {
		t.Run("toggle after patch of an "+status+" schedule", func(t *testing.T) {
			a := newReportScheduleTestAPI(t)
			config := reportScheduleTestFull()
			config.Status = types.StringValue(status)
			prior, errors := a.apply(none, config)
			require.Empty(t, errors)

			a.fail[reportScheduleTestToggle] = http.StatusForbidden
			config.Title = types.StringValue("New title")
			config.Status = types.StringValue(map[string]string{"active": "inactive", "inactive": "active"}[status])
			state, errors := a.apply(prior, config)
			require.Contains(t, errors, "exists, but setting its status to `"+config.Status.ValueString()+"` failed")
			require.Equal(t, "New title", reportScheduleTestAttribute(t, state, "title").ValueString())
			require.Equal(t, status, reportScheduleTestAttribute(t, state, "status").ValueString())
			refreshed, errors := a.read(state)
			require.Empty(t, errors)
			require.True(t, refreshed.Raw.Equal(state.Raw), "the state must match the schedule that exists")
		})
	}
}

func TestReportScheduleRemovedOptionalAttributes(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	prior, errors := a.apply(reportScheduleTestState(t, nil), reportScheduleTestFull())
	require.Empty(t, errors)

	// The API cannot clear these, so removing them keeps their value and plans no change.
	config := reportScheduleTestFull()
	config.TabID, config.DeliveryFormat, config.Status = types.StringNull(), types.StringNull(), types.StringNull()
	planned, _ := a.plan(prior, reportScheduleTestState(t, &config))
	require.True(t, planned.Raw.Equal(prior.Raw))

	// The other optional attributes go back to an empty value.
	config.Description, config.TemplateVariables = types.StringNull(), nil
	planned, _ = a.plan(prior, reportScheduleTestState(t, &config))
	require.Equal(t, "inactive", reportScheduleTestAttribute(t, planned, "status").ValueString(), "the plan must show the status that is kept")
	state, errors := a.apply(prior, config)
	require.Empty(t, errors)
	require.Equal(t, []string{"PATCH " + reportScheduleTestItem}, a.calls)
	require.Contains(t, a.bodies[0], `"description":""`)
	require.Contains(t, a.bodies[0], `"template_variables":[]`)
	require.Contains(t, a.bodies[0], `"tab_id":"`+reportScheduleTestTab+`"`, "an update must keep the tab that the plan shows")
	require.Contains(t, a.bodies[0], `"delivery_format":"pdf_and_png"`)
	refreshed, errors := a.read(state)
	require.Empty(t, errors)
	require.True(t, refreshed.Raw.Equal(state.Raw))

	// The client can only send a tab ID that is a UUID.
	a.schedule["tab_id"] = "overview"
	state, errors = a.read(state)
	require.Empty(t, errors)
	config.Title = types.StringValue("New title")
	_, errors = a.apply(state, config)
	require.Contains(t, errors, "invalid tab_id")
	require.Empty(t, a.calls)
}

func TestReportScheduleNormalizedByAPI(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	a.respond = func(schedule, _ map[string]any) {
		schedule["rrule"], schedule["timeframe"], schedule["tab_id"], schedule["delivery_format"] = "RRULE:FREQ=WEEKLY", nil, nil, nil
	}
	state, errors := a.apply(reportScheduleTestState(t, nil), reportScheduleTestFull())
	require.Empty(t, errors)
	require.Equal(t, reportScheduleTestRrule, reportScheduleTestAttribute(t, state, "rrule").ValueString())

	state, errors = a.read(state)
	require.Empty(t, errors)
	require.Equal(t, "RRULE:FREQ=WEEKLY", reportScheduleTestAttribute(t, state, "rrule").ValueString(), "a refresh must show the stored value")
	for _, name := range []string{"timeframe", "tab_id", "delivery_format"} {
		require.True(t, reportScheduleTestAttribute(t, state, name).IsNull(), name)
	}
}

func TestReportSchedulePlanUnknownValues(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	config := reportScheduleTestFull()
	names := []string{"resource_id", "resource_type", "title", "description", "rrule", "timezone", "timeframe", "tab_id", "delivery_format", "status"}
	state := reportScheduleTestState(t, &config)
	for _, name := range names {
		require.Empty(t, state.SetAttribute(context.Background(), path.Root(name), types.StringUnknown()))
	}
	require.Empty(t, state.SetAttribute(context.Background(), path.Root("recipients"), types.SetUnknown(types.StringType)))
	planned, _ := a.plan(reportScheduleTestState(t, nil), state)
	for _, name := range names {
		require.True(t, reportScheduleTestAttribute(t, planned, name).IsUnknown(), name)
	}
}

func TestReportSchedulePlanReplacement(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	prior, errors := a.apply(reportScheduleTestState(t, nil), reportScheduleTestMinimal())
	require.Empty(t, errors)

	config := reportScheduleTestFull()
	config.Title, config.Rrule = types.StringValue("New title"), types.StringValue("RRULE:FREQ=DAILY")
	config.Timezone, config.Timeframe = types.StringValue("UTC"), types.StringValue("1d")
	_, replace := a.plan(prior, reportScheduleTestState(t, &config))
	require.Empty(t, replace)

	for name, change := range map[string]func(*reportScheduleModel){
		"resource_id":   func(m *reportScheduleModel) { m.ResourceID = types.StringValue("xyz-xyz-xyz") },
		"resource_type": func(m *reportScheduleModel) { m.ResourceType = types.StringValue("integration_dashboard") },
	} {
		config := reportScheduleTestMinimal()
		change(&config)
		_, replace := a.plan(prior, reportScheduleTestState(t, &config))
		require.Len(t, replace, 1, name)
		require.True(t, replace[0].Equal(tftypes.NewAttributePath().WithAttributeName(name)), name)
	}
}

func TestReportScheduleValidation(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	for name, test := range map[string]struct {
		change func(*reportScheduleModel)
		valid  bool
	}{
		"longest title and description": {func(m *reportScheduleModel) {
			m.Title, m.Description = types.StringValue(strings.Repeat("é", 78)), types.StringValue(strings.Repeat("é", 4096))
		}, true},
		"empty title":            {func(m *reportScheduleModel) { m.Title = types.StringValue("") }, false},
		"title too long":         {func(m *reportScheduleModel) { m.Title = types.StringValue(strings.Repeat("a", 79)) }, false},
		"description too long":   {func(m *reportScheduleModel) { m.Description = types.StringValue(strings.Repeat("a", 4097)) }, false},
		"wrong resource type":    {func(m *reportScheduleModel) { m.ResourceType = types.StringValue("notebook") }, false},
		"wrong delivery format":  {func(m *reportScheduleModel) { m.DeliveryFormat = types.StringValue("csv") }, false},
		"wrong status":           {func(m *reportScheduleModel) { m.Status = types.StringValue("paused") }, false},
		"tab ID is not a UUID":   {func(m *reportScheduleModel) { m.TabID = types.StringValue("overview") }, false},
		"tab ID with upper case": {func(m *reportScheduleModel) { m.TabID = types.StringValue(strings.ToUpper(reportScheduleTestTab)) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			config := reportScheduleTestFull()
			test.change(&config)
			errors := a.validate(reportScheduleTestState(t, &config))
			require.Equal(t, test.valid, errors == "", errors)
		})
	}
}

func TestReportScheduleMissingOrFailing(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	state, errors := a.apply(reportScheduleTestState(t, nil), reportScheduleTestFull())
	require.Empty(t, errors)

	a.fail["GET "+reportScheduleTestItem], a.fail["DELETE "+reportScheduleTestItem] = http.StatusForbidden, http.StatusForbidden
	kept, errors := a.read(state)
	require.Contains(t, errors, "error reading report schedule")
	require.True(t, kept.Raw.Equal(state.Raw))
	require.Contains(t, a.destroy(state), "error deleting report schedule")

	a.fail, a.respond = map[string]int{}, func(schedule, _ map[string]any) { schedule["status"] = "unknown_status" }
	kept, errors = a.read(state)
	require.Contains(t, errors, "error reading report schedule")
	require.True(t, kept.Raw.Equal(state.Raw))

	a.schedule = nil // deleted outside Terraform
	gone, errors := a.read(state)
	require.Empty(t, errors)
	require.True(t, gone.Raw.IsNull())
	require.Empty(t, a.destroy(state))
}

func TestReportScheduleImportInvalidID(t *testing.T) {
	a := newReportScheduleTestAPI(t)
	imported, err := a.provider.ImportResourceState(context.Background(), &tfprotov6.ImportResourceStateRequest{TypeName: "datadog_report_schedule", ID: "abc-def-ghi"})
	require.NoError(t, err)
	_, errors := a.read(a.decode(imported.ImportedResources[0].State))
	require.Contains(t, errors, "invalid report schedule ID")
	require.Empty(t, a.calls)
}
