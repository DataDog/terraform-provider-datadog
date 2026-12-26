package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/go-cty/cty"
	ctyjson "github.com/hashicorp/go-cty/cty/json"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const (
	logsArchiveTestID      = "archive-id"
	logsArchiveTestPath    = "/api/v2/logs/config/archives"
	logsArchiveTestReaders = logsArchiveTestPath + "/" + logsArchiveTestID + "/readers"
)

func listRolesCall() string             { return "GET " + logsArchiveTestReaders }
func addRoleCall(role string) string    { return roleCall(http.MethodPost, role) }
func removeRoleCall(role string) string { return roleCall(http.MethodDelete, role) }
func roleCall(method, role string) string {
	return fmt.Sprintf(`%s %s {"data":{"id":%q,"type":"roles"}}`, method, logsArchiveTestReaders, role)
}

// fakeLogsArchiveAPI is a Logs Archives API with one archive. It records every request in order.
type fakeLogsArchiveAPI struct {
	archive json.RawMessage // attributes of the archive, as last sent by the provider
	roles   []string
	calls   []string
	respond map[string]func(w http.ResponseWriter) // replaces the response to a recorded call
}

func (f *fakeLogsArchiveAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	call := r.Method + " " + r.URL.Path
	if r.URL.Path == logsArchiveTestReaders && len(body) > 0 {
		call += " " + strings.TrimSpace(string(body))
	}
	f.calls = append(f.calls, call)

	w.Header().Set("Content-Type", "application/json")
	if respond, ok := f.respond[call]; ok {
		respond(w)
		return
	}

	var request struct {
		Data struct {
			ID         string          `json:"id"`
			Attributes json.RawMessage `json:"attributes"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &request)
	switch {
	case r.URL.Path == logsArchiveTestReaders && r.Method == http.MethodGet:
		roles := []string{}
		for _, role := range f.roles {
			roles = append(roles, fmt.Sprintf(`{"id":%q,"type":"roles"}`, role))
		}
		fmt.Fprintf(w, `{"data":[%s]}`, strings.Join(roles, ","))
	case r.URL.Path == logsArchiveTestReaders && r.Method == http.MethodPost:
		f.roles = append(f.roles, request.Data.ID)
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == logsArchiveTestReaders && r.Method == http.MethodDelete:
		f.roles = slices.DeleteFunc(f.roles, func(role string) bool { return role == request.Data.ID })
		w.WriteHeader(http.StatusNoContent)
	default:
		if len(request.Data.Attributes) > 0 {
			f.archive = request.Data.Attributes
		}
		fmt.Fprintf(w, `{"data":{"id":%q,"type":"archives","attributes":%s}}`, logsArchiveTestID, f.archive)
	}
}

func failWith(status int) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		fmt.Fprint(w, `{"errors":["rejected"]}`)
	}
}

func respondWith(body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { fmt.Fprint(w, body) }
}

// logsArchiveTerraform drives the resource over the plugin protocol, because the SDK changes what a resource
// function stored (for example, it replaces a set with the planned one) before Terraform sees it.
type logsArchiveTerraform struct {
	t      *testing.T
	api    *fakeLogsArchiveAPI
	server tfprotov5.ProviderServer
	ty     cty.Type
	state  cty.Value
}

func newLogsArchiveTerraform(t *testing.T) *logsArchiveTerraform {
	api := &fakeLogsArchiveAPI{respond: map[string]func(http.ResponseWriter){}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)

	config := datadog.NewConfiguration()
	config.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()

	r := resourceDatadogLogsArchive()
	provider := &schema.Provider{ResourcesMap: map[string]*schema.Resource{"datadog_logs_archive": r}}
	provider.SetMeta(&ProviderConfiguration{
		DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(config)},
		Auth:                context.Background(),
	})
	ty := r.CoreConfigSchema().ImpliedType()
	return &logsArchiveTerraform{t: t, api: api, server: schema.NewGRPCProviderServer(provider), ty: ty, state: cty.NullVal(ty)}
}

// config returns a configuration. roles is the JSON value of restricted_roles; null means that it is omitted.
func (tf *logsArchiveTerraform) config(name, roles string) cty.Value {
	value, err := ctyjson.Unmarshal([]byte(fmt.Sprintf(`{
		"name": %q,
		"query": "service:foo",
		"s3_archive": [],
		"azure_archive": [],
		"gcs_archive": [{"bucket": "bucket", "client_email": "foo@example.com"}],
		"restricted_roles": %s
	}`, name, roles)), tf.ty)
	require.NoError(tf.t, err)
	return value
}

func (tf *logsArchiveTerraform) encode(value cty.Value) *tfprotov5.DynamicValue {
	encoded, err := msgpack.Marshal(value, tf.ty)
	require.NoError(tf.t, err)
	return &tfprotov5.DynamicValue{MsgPack: encoded}
}

func (tf *logsArchiveTerraform) decode(value *tfprotov5.DynamicValue) cty.Value {
	decoded, err := msgpack.Unmarshal(value.MsgPack, tf.ty)
	require.NoError(tf.t, err)
	return decoded
}

func diagnosticsText(diags []*tfprotov5.Diagnostic) string {
	text := ""
	for _, d := range diags {
		text += d.Summary + d.Detail
	}
	return text
}

func (tf *logsArchiveTerraform) refresh() string {
	resp, err := tf.server.ReadResource(context.Background(), &tfprotov5.ReadResourceRequest{
		TypeName: "datadog_logs_archive", CurrentState: tf.encode(tf.state),
	})
	require.NoError(tf.t, err)
	if len(resp.Diagnostics) == 0 {
		tf.state = tf.decode(resp.NewState)
	}
	return diagnosticsText(resp.Diagnostics)
}

func (tf *logsArchiveTerraform) plan(config cty.Value) *tfprotov5.PlanResourceChangeResponse {
	proposed := config.AsValueMap()
	if !tf.state.IsNull() {
		proposed["id"] = tf.state.GetAttr("id")
	}
	resp, err := tf.server.PlanResourceChange(context.Background(), &tfprotov5.PlanResourceChangeRequest{
		TypeName: "datadog_logs_archive", PriorState: tf.encode(tf.state), Config: tf.encode(config),
		ProposedNewState: tf.encode(cty.ObjectVal(proposed)),
	})
	require.NoError(tf.t, err)
	require.Empty(tf.t, diagnosticsText(resp.Diagnostics))
	return resp
}

// apply plans and applies without a refresh. Like Terraform, it keeps the prior state when a failed apply returns none.
func (tf *logsArchiveTerraform) apply(config cty.Value) string {
	planned := tf.plan(config)
	resp, err := tf.server.ApplyResourceChange(context.Background(), &tfprotov5.ApplyResourceChangeRequest{
		TypeName: "datadog_logs_archive", PriorState: tf.encode(tf.state), Config: tf.encode(config),
		PlannedState: planned.PlannedState, PlannedPrivate: planned.PlannedPrivate,
	})
	require.NoError(tf.t, err)
	if state := tf.decode(resp.NewState); !state.IsNull() || len(resp.Diagnostics) == 0 {
		tf.state = state
	}
	return diagnosticsText(resp.Diagnostics)
}

func (tf *logsArchiveTerraform) importArchive() string {
	resp, err := tf.server.ImportResourceState(context.Background(), &tfprotov5.ImportResourceStateRequest{
		TypeName: "datadog_logs_archive", ID: logsArchiveTestID,
	})
	require.NoError(tf.t, err)
	if len(resp.Diagnostics) > 0 {
		return diagnosticsText(resp.Diagnostics)
	}
	tf.state = tf.decode(resp.ImportedResources[0].State)
	return tf.refresh()
}

func (tf *logsArchiveTerraform) hasDiff(config cty.Value) bool {
	return !tf.decode(tf.plan(config).PlannedState).RawEquals(tf.state)
}

func restrictedRoles(state cty.Value) []string {
	roles := []string{}
	if set := state.GetAttr("restricted_roles"); !set.IsNull() {
		for _, role := range set.AsValueSlice() {
			roles = append(roles, role.AsString())
		}
	}
	return roles
}

// takeCalls returns the requests sent since the last call.
func (tf *logsArchiveTerraform) takeCalls() []string {
	calls := tf.api.calls
	tf.api.calls = nil
	return calls
}

// newLogsArchiveWithRoles returns an archive that was created with the given restricted_roles.
func newLogsArchiveWithRoles(t *testing.T, roles string) *logsArchiveTerraform {
	tf := newLogsArchiveTerraform(t)
	require.Empty(t, tf.apply(tf.config("foo", roles)))
	tf.takeCalls()
	return tf
}

func TestLogsArchiveRestrictedRolesCreate(t *testing.T) {
	tf := newLogsArchiveTerraform(t)
	config := tf.config("foo", `["role-a","role-b"]`)
	require.Empty(t, tf.apply(config))

	calls := tf.takeCalls()
	require.Len(t, calls, 4)
	require.Equal(t, []string{"POST " + logsArchiveTestPath, listRolesCall()}, calls[:2])
	require.ElementsMatch(t, []string{addRoleCall("role-a"), addRoleCall("role-b")}, calls[2:])
	require.ElementsMatch(t, []string{"role-a", "role-b"}, restrictedRoles(tf.state))

	require.Empty(t, tf.refresh())
	require.False(t, tf.hasDiff(config))
}

func TestLogsArchiveRestrictedRolesCreateFailure(t *testing.T) {
	for name, failed := range map[string]string{"list": listRolesCall(), "add": addRoleCall("role-a")} {
		t.Run(name, func(t *testing.T) {
			tf := newLogsArchiveTerraform(t)
			tf.api.respond[failed] = failWith(http.StatusForbidden)

			message := tf.apply(tf.config("foo", `["role-a"]`))
			require.Contains(t, message, "logs archive archive-id was created, but it is not fully restricted yet")
			require.Contains(t, message, "403 Forbidden")
			require.False(t, tf.state.IsNull(), "the archive must stay tracked")
			require.Equal(t, logsArchiveTestID, tf.state.GetAttr("id").AsString())

			// The SDK stores the planned roles after a create, so the next refresh has to correct them.
			tf.api.respond = nil
			require.Empty(t, tf.refresh())
			require.Empty(t, restrictedRoles(tf.state))
		})
	}
}

func TestLogsArchiveRestrictedRolesOmitted(t *testing.T) {
	for _, roles := range []string{"null", "[]"} {
		t.Run(roles, func(t *testing.T) {
			tf := newLogsArchiveTerraform(t)
			require.Empty(t, tf.apply(tf.config("foo", roles)))
			tf.api.roles = []string{"role-from-the-ui"}
			require.Empty(t, tf.refresh())
			require.False(t, tf.hasDiff(tf.config("foo", roles)))
			require.Empty(t, tf.apply(tf.config("bar", roles)))
			require.Empty(t, tf.refresh())

			archive := logsArchiveTestPath + "/" + logsArchiveTestID
			require.Equal(t, []string{"POST " + logsArchiveTestPath, "GET " + archive, "PUT " + archive, "GET " + archive}, tf.takeCalls())
			require.Equal(t, []string{"role-from-the-ui"}, tf.api.roles)
		})
	}
}

func TestLogsArchiveRestrictedRolesSwapAddsBeforeRemoving(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, `["role-a"]`)
	require.Empty(t, tf.apply(tf.config("foo", `["role-b"]`)))
	require.Equal(t, []string{
		"PUT " + logsArchiveTestPath + "/" + logsArchiveTestID,
		listRolesCall(), addRoleCall("role-b"), removeRoleCall("role-a"),
	}, tf.takeCalls())
	require.Equal(t, []string{"role-b"}, restrictedRoles(tf.state))
}

func TestLogsArchiveRestrictedRolesFailedAddRemovesNothing(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, `["role-a"]`)
	tf.api.respond[addRoleCall("role-b")] = failWith(http.StatusForbidden)
	config := tf.config("foo", `["role-b"]`)

	message := tf.apply(config)
	require.Contains(t, message, "the restricted roles of logs archive archive-id are not fully updated yet")
	require.Contains(t, message, "role-b")
	require.NotContains(t, tf.takeCalls(), removeRoleCall("role-a"))
	require.Equal(t, []string{"role-a"}, tf.api.roles)
	require.Equal(t, []string{"role-a"}, restrictedRoles(tf.state))

	tf.api.respond = nil
	require.Empty(t, tf.apply(config))
	require.Equal(t, []string{"role-b"}, tf.api.roles)
}

func TestLogsArchiveRestrictedRolesUpdateUsesCurrentRoles(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, `["role-a"]`)
	// An earlier attempt added role-b, and role-a was swapped for role-c in the UI.
	tf.api.roles = []string{"role-b", "role-c"}
	require.Empty(t, tf.apply(tf.config("foo", `["role-b","role-d"]`)))
	require.Equal(t, []string{listRolesCall(), addRoleCall("role-d"), removeRoleCall("role-c")}, tf.takeCalls()[1:])
	require.ElementsMatch(t, []string{"role-b", "role-d"}, tf.api.roles)
}

func TestLogsArchiveRestrictedRolesRemoved(t *testing.T) {
	for _, roles := range []string{"null", "[]"} {
		t.Run(roles, func(t *testing.T) {
			tf := newLogsArchiveWithRoles(t, `["role-a"]`)
			require.Empty(t, tf.apply(tf.config("foo", roles)))
			require.Equal(t, []string{listRolesCall(), removeRoleCall("role-a")}, tf.takeCalls()[1:])
			require.Empty(t, restrictedRoles(tf.state))

			// From here on the roles belong to the UI again.
			tf.api.roles = []string{"role-from-the-ui"}
			require.Empty(t, tf.refresh())
			require.False(t, tf.hasDiff(tf.config("foo", roles)))
			require.NotContains(t, tf.takeCalls(), listRolesCall())
		})
	}
}

// An empty restricted_roles in state stops reads from looking at the roles, so a failed removal must not store it.
func TestLogsArchiveRestrictedRolesFailedRemovalKeepsRolesInState(t *testing.T) {
	for name, failed := range map[string]string{
		"update": "PUT " + logsArchiveTestPath + "/" + logsArchiveTestID,
		"list":   listRolesCall(),
		"remove": removeRoleCall("role-a"),
	} {
		for _, roles := range []string{"null", "[]"} {
			t.Run(name+" "+roles, func(t *testing.T) {
				tf := newLogsArchiveWithRoles(t, `["role-a"]`)
				tf.api.respond[failed] = failWith(http.StatusInternalServerError)
				config := tf.config("foo", roles)
				require.NotEmpty(t, tf.apply(config))
				require.Equal(t, []string{"role-a"}, restrictedRoles(tf.state))

				tf.api.respond = nil
				require.Empty(t, tf.refresh())
				require.True(t, tf.hasDiff(config))
				require.Empty(t, tf.apply(config))
				require.Empty(t, tf.api.roles)
			})
		}
	}
}

// Reads ignore the roles of an archive that has none in state, so roles added before a failure must not be forgotten.
func TestLogsArchiveRestrictedRolesPartialFirstRestriction(t *testing.T) {
	for name, failed := range map[string]string{
		"add role-a": addRoleCall("role-a"), // one of these two fails after the other role was added
		"add role-b": addRoleCall("role-b"),
		"remove":     removeRoleCall("role-from-the-ui"),
		"list":       listRolesCall(),
		"update":     "PUT " + logsArchiveTestPath + "/" + logsArchiveTestID,
	} {
		t.Run(name, func(t *testing.T) {
			tf := newLogsArchiveWithRoles(t, "null")
			before := []string{"role-from-the-ui"}
			tf.api.roles = slices.Clone(before)
			tf.api.respond[failed] = failWith(http.StatusForbidden)
			require.NotEmpty(t, tf.apply(tf.config("foo", `["role-a","role-b"]`)))

			tf.api.respond = nil
			require.Empty(t, tf.refresh())
			if slices.Equal(tf.api.roles, before) {
				require.Empty(t, restrictedRoles(tf.state), "nothing was added, so the roles stay unmanaged")
				return
			}
			require.ElementsMatch(t, tf.api.roles, restrictedRoles(tf.state))
			require.Empty(t, tf.apply(tf.config("foo", "null")))
			require.Empty(t, tf.api.roles)
		})
	}
}

func TestLogsArchiveRestrictedRolesFirstRestrictionWithUnusableResponse(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, "null")
	tf.api.respond["PUT "+logsArchiveTestPath+"/"+logsArchiveTestID] = respondWith(
		`{"data":{"id":"archive-id","type":"archives","attributes":{"name":"foo","query":"service:foo","destination":null}}}`)
	require.Contains(t, tf.apply(tf.config("foo", `["role-a"]`)), "failed to get archive definition")
	require.Equal(t, []string{"role-a"}, tf.api.roles)
	require.Equal(t, []string{"role-a"}, restrictedRoles(tf.state))
}

func TestLogsArchiveRestrictedRolesReadDrift(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, `["role-a"]`)
	config := tf.config("foo", `["role-a"]`)
	for _, roles := range [][]string{{"role-a", "role-from-the-ui"}, {"role-from-the-ui"}, {}} {
		tf.api.roles = roles
		require.Empty(t, tf.refresh())
		require.ElementsMatch(t, roles, restrictedRoles(tf.state))
		require.True(t, tf.hasDiff(config))
	}
	require.Empty(t, tf.apply(config))
	require.Equal(t, []string{"role-a"}, tf.api.roles)
}

func TestLogsArchiveRestrictedRolesReadErrors(t *testing.T) {
	for name, respond := range map[string]func(http.ResponseWriter){
		"forbidden":       failWith(http.StatusForbidden),
		"unparsable body": respondWith(`{"data":"not a list"}`),
	} {
		t.Run(name, func(t *testing.T) {
			tf := newLogsArchiveWithRoles(t, `["role-a"]`)
			tf.api.respond[listRolesCall()] = respond
			require.NotEmpty(t, tf.refresh())
			require.Equal(t, []string{"role-a"}, restrictedRoles(tf.state))
		})
	}
}

func TestLogsArchiveRestrictedRolesReadMissingArchive(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, `["role-a"]`)
	tf.api.respond["GET "+logsArchiveTestPath+"/"+logsArchiveTestID] = respondWith(`{}`)
	require.Empty(t, tf.refresh())
	require.True(t, tf.state.IsNull())
	require.Len(t, tf.takeCalls(), 1)
}

func TestLogsArchiveRestrictedRolesImport(t *testing.T) {
	tf := newLogsArchiveWithRoles(t, "null")
	tf.api.roles = []string{"role-a"}
	require.Empty(t, tf.importArchive())
	require.Equal(t, []string{"role-a"}, restrictedRoles(tf.state))

	// A configuration without the attribute must show that it removes the roles.
	planned := tf.decode(tf.plan(tf.config("foo", "null")).PlannedState)
	require.Empty(t, restrictedRoles(planned))
	require.True(t, tf.hasDiff(tf.config("foo", "null")))
}

func TestLogsArchiveRestrictedRolesImportErrors(t *testing.T) {
	t.Run("forbidden leaves the roles unmanaged", func(t *testing.T) {
		tf := newLogsArchiveWithRoles(t, "null")
		tf.api.roles = []string{"role-a"}
		tf.api.respond[listRolesCall()] = failWith(http.StatusForbidden)
		require.Empty(t, tf.importArchive())
		require.Equal(t, "foo", tf.state.GetAttr("name").AsString())
		require.True(t, tf.state.GetAttr("restricted_roles").IsNull())
		require.Empty(t, tf.apply(tf.config("bar", "null")))
		require.Equal(t, []string{"role-a"}, tf.api.roles)
	})
	t.Run("other errors fail the import", func(t *testing.T) {
		tf := newLogsArchiveWithRoles(t, "null")
		tf.api.respond[listRolesCall()] = failWith(http.StatusInternalServerError)
		require.Contains(t, tf.importArchive(), "500 Internal Server Error")
	})
}
