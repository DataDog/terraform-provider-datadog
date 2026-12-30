package fwprovider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const (
	identityProviderTestSAMLID     = "00000000-0000-0000-0000-000000000001"
	identityProviderTestGoogleID   = "00000000-0000-0000-0000-000000000002"
	identityProviderTestStandardID = "00000000-0000-0000-0000-000000000003"

	identityProviderTestListRequest = "GET /api/v2/identity_providers"
	identityProviderTestForbidden   = `{"errors":[{"status":"403","title":"Forbidden"}]}`
)

func identityProviderTestData(id, method string, enabled bool) string {
	return fmt.Sprintf(`{"id":%q,"type":"identity_providers","attributes":{"authentication_method":%q,"enabled":%t}}`, id, method, enabled)
}

var identityProviderTestList = fmt.Sprintf(`{"data":[%s,%s,%s]}`,
	identityProviderTestData(identityProviderTestSAMLID, "SAML", false),
	identityProviderTestData(identityProviderTestGoogleID, "google_oidc", false),
	identityProviderTestData(identityProviderTestStandardID, "standard", true))

func identityProviderTestPatchRequest(id string, enabled bool) string {
	return fmt.Sprintf(`PATCH /api/v2/identity_providers/%s {"data":{"attributes":{"enabled":%t},"id":%q,"type":"identity_providers"}}`, id, enabled, id)
}

type identityProviderTestReply struct {
	status int
	body   string
}

// identityProviderTestResource returns a resource whose API answers each HTTP method with the
// given reply, and the list of the requests that the API received.
func identityProviderTestResource(t *testing.T, replies map[string]identityProviderTestReply) (*identityProviderResource, *[]string) {
	t.Helper()
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		requests = append(requests, strings.TrimSpace(fmt.Sprintf("%s %s %s", req.Method, req.URL.Path, body)))
		reply := replies[req.Method]
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.status)
		fmt.Fprint(w, reply.body)
	}))
	t.Cleanup(server.Close)
	cfg := datadog.NewConfiguration()
	cfg.Servers = datadog.ServerConfigurations{{URL: server.URL}}
	r := &identityProviderResource{}
	r.Configure(context.Background(), resource.ConfigureRequest{ProviderData: &FrameworkProvider{
		Auth:                context.Background(),
		DatadogApiInstances: &utils.ApiInstances{HttpClient: datadog.NewAPIClient(cfg)},
	}}, &resource.ConfigureResponse{})
	return r, &requests
}

func identityProviderTestSchema() schema.Schema {
	var response resource.SchemaResponse
	(&identityProviderResource{}).Schema(context.Background(), resource.SchemaRequest{}, &response)
	return response.Schema
}

func identityProviderTestEmptyState() tfsdk.State {
	s := identityProviderTestSchema()
	return tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
}

func identityProviderTestState(t *testing.T, model identityProviderModel) tfsdk.State {
	t.Helper()
	state := identityProviderTestEmptyState()
	require.False(t, state.Set(context.Background(), &model).HasError())
	return state
}

func identityProviderTestSAML(enabled bool) identityProviderModel {
	return identityProviderModel{
		ID:                   types.StringValue(identityProviderTestSAMLID),
		AuthenticationMethod: types.StringValue("SAML"),
		Enabled:              types.BoolValue(enabled),
	}
}

func requireIdentityProviderModel(t *testing.T, want identityProviderModel, state tfsdk.State) {
	t.Helper()
	var got identityProviderModel
	require.False(t, state.Get(context.Background(), &got).HasError())
	require.Equal(t, want, got)
}

func requireIdentityProviderError(t *testing.T, diags diag.Diagnostics, contains ...string) {
	t.Helper()
	require.Equal(t, 1, diags.ErrorsCount(), "%v", diags)
	message := diags.Errors()[0].Summary() + ": " + diags.Errors()[0].Detail()
	for _, s := range contains {
		require.Contains(t, message, s)
	}
}

func TestIdentityProviderCreate(t *testing.T) {
	t.Parallel()
	list := identityProviderTestReply{http.StatusOK, identityProviderTestList}
	patched := func(enabled bool) identityProviderTestReply {
		return identityProviderTestReply{http.StatusOK, fmt.Sprintf(`{"data":%s}`, identityProviderTestData(identityProviderTestSAMLID, "SAML", enabled))}
	}
	for name, test := range map[string]struct {
		method       string
		enabled      bool
		list         identityProviderTestReply
		patch        identityProviderTestReply
		wantRequests []string
		wantError    []string
	}{
		"enable": {
			method: "SAML", enabled: true, list: list, patch: patched(true),
			wantRequests: []string{identityProviderTestListRequest, identityProviderTestPatchRequest(identityProviderTestSAMLID, true)},
		},
		"disable": {
			method: "SAML", enabled: false, list: list, patch: patched(false),
			wantRequests: []string{identityProviderTestListRequest, identityProviderTestPatchRequest(identityProviderTestSAMLID, false)},
		},
		"no match": {
			method: "saml", enabled: true, list: list,
			wantRequests: []string{identityProviderTestListRequest},
			wantError:    []string{`"saml"`, "SAML, google_oidc, standard"},
		},
		"several matches": {
			method: "SAML", enabled: true,
			list: identityProviderTestReply{http.StatusOK, fmt.Sprintf(`{"data":[%s,%s]}`,
				identityProviderTestData(identityProviderTestSAMLID, "SAML", false),
				identityProviderTestData(identityProviderTestGoogleID, "SAML", false))},
			wantRequests: []string{identityProviderTestListRequest},
			wantError:    []string{"several", identityProviderTestSAMLID, identityProviderTestGoogleID},
		},
		"list is forbidden": {
			method: "SAML", enabled: true, list: identityProviderTestReply{http.StatusForbidden, identityProviderTestForbidden},
			wantRequests: []string{identityProviderTestListRequest},
			wantError:    []string{"error retrieving identity providers", "403"},
		},
		"list is malformed": {
			method: "SAML", enabled: true, list: identityProviderTestReply{http.StatusOK, `{"data":[{"id":"x","type":"unknown","attributes":{"authentication_method":"SAML","enabled":true}}]}`},
			wantRequests: []string{identityProviderTestListRequest},
			wantError:    []string{"unparsedObject"},
		},
		"update is forbidden": {
			method: "SAML", enabled: true, list: list, patch: identityProviderTestReply{http.StatusForbidden, identityProviderTestForbidden},
			wantRequests: []string{identityProviderTestListRequest, identityProviderTestPatchRequest(identityProviderTestSAMLID, true)},
			wantError:    []string{"error updating identity provider", "403"},
		},
		"update response is malformed": {
			method: "SAML", enabled: true, list: list, patch: identityProviderTestReply{http.StatusOK, `{"data":{"id":"x","type":"unknown","attributes":{"authentication_method":"SAML","enabled":true}}}`},
			wantRequests: []string{identityProviderTestListRequest, identityProviderTestPatchRequest(identityProviderTestSAMLID, true)},
			wantError:    []string{"unparsedObject"},
		},
		"update is ignored by the API": {
			method: "SAML", enabled: true, list: list, patch: patched(false),
			wantRequests: []string{identityProviderTestListRequest, identityProviderTestPatchRequest(identityProviderTestSAMLID, true)},
			wantError:    []string{`"SAML"`, "enabled = false"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, requests := identityProviderTestResource(t, map[string]identityProviderTestReply{"GET": test.list, "PATCH": test.patch})
			plan := identityProviderTestState(t, identityProviderModel{
				ID:                   types.StringUnknown(),
				AuthenticationMethod: types.StringValue(test.method),
				Enabled:              types.BoolValue(test.enabled),
			})
			response := resource.CreateResponse{State: identityProviderTestEmptyState()}
			r.Create(context.Background(), resource.CreateRequest{Plan: tfsdk.Plan(plan)}, &response)

			require.Equal(t, test.wantRequests, *requests)
			if test.wantError != nil {
				requireIdentityProviderError(t, response.Diagnostics, test.wantError...)
				require.True(t, response.State.Raw.IsNull())
				return
			}
			require.Empty(t, response.Diagnostics)
			requireIdentityProviderModel(t, identityProviderTestSAML(test.enabled), response.State)
		})
	}
}

func TestIdentityProviderRead(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		id          string
		reply       identityProviderTestReply
		wantRemoved bool
		wantError   string
	}{
		"finds it by ID and reports drift": {id: identityProviderTestSAMLID, reply: identityProviderTestReply{http.StatusOK, identityProviderTestList}},
		"gone":                             {id: "00000000-0000-0000-0000-000000000009", reply: identityProviderTestReply{http.StatusOK, identityProviderTestList}, wantRemoved: true},
		"forbidden":                        {id: identityProviderTestSAMLID, reply: identityProviderTestReply{http.StatusForbidden, identityProviderTestForbidden}, wantError: "403"},
		"malformed":                        {id: identityProviderTestSAMLID, reply: identityProviderTestReply{http.StatusOK, `{"data":[{"id":"x","type":"unknown","attributes":{"authentication_method":"SAML","enabled":true}}]}`}, wantError: "unparsedObject"},
	} {
		t.Run(name, func(t *testing.T) {
			r, requests := identityProviderTestResource(t, map[string]identityProviderTestReply{"GET": test.reply})
			prior := identityProviderTestSAML(true)
			prior.ID = types.StringValue(test.id)
			state := identityProviderTestState(t, prior)
			response := resource.ReadResponse{State: state}
			r.Read(context.Background(), resource.ReadRequest{State: state}, &response)

			require.Equal(t, []string{identityProviderTestListRequest}, *requests)
			switch {
			case test.wantError != "":
				requireIdentityProviderError(t, response.Diagnostics, test.wantError)
				requireIdentityProviderModel(t, prior, response.State)
			case test.wantRemoved:
				require.Empty(t, response.Diagnostics)
				require.True(t, response.State.Raw.IsNull())
			default:
				require.Empty(t, response.Diagnostics)
				requireIdentityProviderModel(t, identityProviderTestSAML(false), response.State)
			}
		})
	}
}

func TestIdentityProviderUpdate(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		reply     identityProviderTestReply
		wantError bool
	}{
		"updated":   {reply: identityProviderTestReply{http.StatusOK, fmt.Sprintf(`{"data":%s}`, identityProviderTestData(identityProviderTestSAMLID, "SAML", false))}},
		"forbidden": {reply: identityProviderTestReply{http.StatusForbidden, identityProviderTestForbidden}, wantError: true},
	} {
		t.Run(name, func(t *testing.T) {
			r, requests := identityProviderTestResource(t, map[string]identityProviderTestReply{"PATCH": test.reply})
			state := identityProviderTestState(t, identityProviderTestSAML(true))
			plan := identityProviderTestState(t, identityProviderTestSAML(false))
			response := resource.UpdateResponse{State: state}
			r.Update(context.Background(), resource.UpdateRequest{State: state, Plan: tfsdk.Plan(plan)}, &response)

			require.Equal(t, []string{identityProviderTestPatchRequest(identityProviderTestSAMLID, false)}, *requests)
			if test.wantError {
				requireIdentityProviderError(t, response.Diagnostics, "error updating identity provider")
				requireIdentityProviderModel(t, identityProviderTestSAML(true), response.State)
				return
			}
			require.Empty(t, response.Diagnostics)
			requireIdentityProviderModel(t, identityProviderTestSAML(false), response.State)
		})
	}
}

func TestIdentityProviderDeleteSendsNoRequest(t *testing.T) {
	t.Parallel()
	r, requests := identityProviderTestResource(t, nil)
	state := identityProviderTestState(t, identityProviderTestSAML(true))
	response := resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &response)

	require.Empty(t, *requests)
	require.False(t, response.Diagnostics.HasError(), "%v", response.Diagnostics)
	require.Equal(t, 1, response.Diagnostics.WarningsCount())
}

func TestIdentityProviderImport(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		importID  string
		wantID    string
		wantError []string
	}{
		"by authentication method": {importID: "google_oidc", wantID: identityProviderTestGoogleID},
		"unknown method":           {importID: "okta", wantError: []string{`"okta"`, "SAML, google_oidc, standard"}},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := identityProviderTestResource(t, map[string]identityProviderTestReply{"GET": {http.StatusOK, identityProviderTestList}})
			response := resource.ImportStateResponse{State: identityProviderTestEmptyState()}
			r.ImportState(context.Background(), resource.ImportStateRequest{ID: test.importID}, &response)

			if test.wantError != nil {
				requireIdentityProviderError(t, response.Diagnostics, test.wantError...)
				return
			}
			require.Empty(t, response.Diagnostics)
			var id types.String
			require.False(t, response.State.GetAttribute(context.Background(), path.Root("id"), &id).HasError())
			require.Equal(t, test.wantID, id.ValueString())
		})
	}
}

// Without a replacement, an update would switch the previous login method instead of the new one.
func TestIdentityProviderAuthenticationMethodForcesReplacement(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	modifiers := identityProviderTestSchema().Attributes["authentication_method"].(schema.StringAttribute).PlanModifiers
	state := identityProviderTestState(t, identityProviderTestSAML(true))
	planned := identityProviderTestSAML(true)
	planned.AuthenticationMethod = types.StringValue("standard")
	request := planmodifier.StringRequest{
		Plan:       tfsdk.Plan(identityProviderTestState(t, planned)),
		State:      state,
		PlanValue:  types.StringValue("standard"),
		StateValue: types.StringValue("SAML"),
	}
	replace := false
	for _, modifier := range modifiers {
		response := planmodifier.StringResponse{PlanValue: request.PlanValue}
		modifier.PlanModifyString(ctx, request, &response)
		replace = replace || response.RequiresReplace
	}
	require.True(t, replace)
}
