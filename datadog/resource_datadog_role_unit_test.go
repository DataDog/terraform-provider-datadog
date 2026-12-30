package datadog

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dd "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// fakeRole is one role behind an httptest server. inherited is the API-side value,
// body is the last create or update body (empty when nothing was sent).
type fakeRole struct {
	t         *testing.T
	resource  *schema.Resource
	meta      *ProviderConfiguration
	inherited []string
	body      string
}

func newFakeRole(t *testing.T, inherited ...string) *fakeRole {
	t.Helper()
	t.Cleanup(ResetPermissionsCache())
	f := &fakeRole{t: t, resource: resourceDatadogRole(), inherited: inherited}
	name := "foo"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/permissions" {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		if r.Method != http.MethodGet {
			raw, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			f.body = strings.TrimSpace(string(raw))
			var req struct {
				Data struct {
					Attributes struct {
						Name                    string    `json:"name"`
						ReceivesPermissionsFrom *[]string `json:"receives_permissions_from"`
					} `json:"attributes"`
				} `json:"data"`
			}
			assert.NoError(t, json.Unmarshal(raw, &req))
			name = req.Data.Attributes.Name
			if v := req.Data.Attributes.ReceivesPermissionsFrom; v != nil {
				f.inherited = *v
			}
		}
		attributes := map[string]any{"name": name}
		if len(f.inherited) > 0 {
			attributes["receives_permissions_from"] = f.inherited
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
			"id": "role", "type": "roles", "attributes": attributes,
			"relationships": map[string]any{"permissions": map[string]any{"data": []any{}}},
		}})
	}))
	t.Cleanup(server.Close)
	config := dd.NewConfiguration()
	config.Servers = dd.ServerConfigurations{{URL: server.URL}}
	config.OperationServers = nil
	config.HTTPClient = server.Client()
	f.meta = &ProviderConfiguration{Auth: t.Context(), DatadogApiInstances: &utils.ApiInstances{HttpClient: dd.NewAPIClient(config)}}
	return f
}

// refresh reads the role into the state, or imports it when the state is nil.
func (f *fakeRole) refresh(state *terraform.InstanceState) *terraform.InstanceState {
	f.t.Helper()
	if state == nil {
		state = &terraform.InstanceState{ID: "role"}
	}
	state, diags := f.resource.RefreshWithoutUpgrade(f.t.Context(), state, f.meta)
	require.False(f.t, diags.HasError(), "%v", diags)
	return state
}

// plan returns the diff, or nil when there is nothing to change. A nil inherited means the attribute is omitted.
func (f *fakeRole) plan(state *terraform.InstanceState, name string, inherited []any) *terraform.InstanceDiff {
	f.t.Helper()
	config := map[string]any{"name": name}
	if inherited != nil {
		config["receives_permissions_from"] = inherited
	}
	sdsRuleSetRawConfig(f.t, f.resource, state, config)
	diff, err := f.resource.Diff(f.t.Context(), state, terraform.NewResourceConfigRaw(config), f.meta)
	require.NoError(f.t, err)
	if diff == nil || diff.Empty() {
		return nil
	}
	diff.RawConfig = state.RawConfig
	return diff
}

// apply plans a change, applies it, and checks that the next plan is empty.
func (f *fakeRole) apply(state *terraform.InstanceState, name string, inherited []any) *terraform.InstanceState {
	f.t.Helper()
	if state == nil {
		state = &terraform.InstanceState{}
	}
	f.body = ""
	diff := f.plan(state, name, inherited)
	require.NotNil(f.t, diff, "expected a diff")
	state, diags := f.resource.Apply(f.t.Context(), state, diff, f.meta)
	require.False(f.t, diags.HasError(), "%v", diags)
	require.Nil(f.t, f.plan(state, name, inherited), "perpetual diff")
	return state
}

func (f *fakeRole) stateValue(state *terraform.InstanceState) []any {
	return f.resource.Data(state).Get("receives_permissions_from").(*schema.Set).List()
}

func TestRoleReceivesPermissionsFrom(t *testing.T) {
	const (
		standard = "Datadog Standard Role"
		readOnly = "Datadog Read Only Role"
	)

	t.Run("omitted", func(t *testing.T) {
		f := newFakeRole(t)
		state := f.apply(nil, "foo", nil)
		assert.Equal(t, `{"data":{"attributes":{"name":"foo"},"relationships":{},"type":"roles"}}`, f.body)
		assert.Empty(t, f.stateValue(state))

		// Inheritance set in the UI is neither a diff nor touched by an unrelated update
		f.inherited = []string{standard}
		state = f.refresh(state)
		assert.Equal(t, []any{standard}, f.stateValue(state))
		assert.Nil(t, f.plan(state, "foo", nil))
		state = f.apply(state, "bar", nil)
		assert.Equal(t, `{"data":{"attributes":{"name":"bar"},"id":"role","relationships":{"permissions":{"data":[]}},"type":"roles"}}`, f.body)
		assert.Equal(t, []any{standard}, f.stateValue(state))
	})

	t.Run("set", func(t *testing.T) {
		f := newFakeRole(t)
		state := f.apply(nil, "foo", []any{standard})
		assert.Contains(t, f.body, `"receives_permissions_from":["Datadog Standard Role"]`)
		assert.Equal(t, []any{standard}, f.stateValue(state))

		state = f.apply(state, "foo", []any{readOnly})
		assert.Contains(t, f.body, `"receives_permissions_from":["Datadog Read Only Role"]`)
		assert.Equal(t, []any{readOnly}, f.stateValue(state))

		// Drift is detected and corrected
		f.inherited = nil
		state = f.apply(f.refresh(state), "foo", []any{readOnly})
		assert.Equal(t, []string{readOnly}, f.inherited)

		// A configured value is part of every update, also when only the name changes
		f.apply(state, "bar", []any{readOnly})
		assert.Contains(t, f.body, `"receives_permissions_from":["Datadog Read Only Role"]`)
	})

	t.Run("empty", func(t *testing.T) {
		f := newFakeRole(t)
		state := f.apply(nil, "foo", []any{})
		assert.Contains(t, f.body, `"receives_permissions_from":[]`)

		f.inherited = []string{standard}
		state = f.refresh(state)
		diff := f.plan(state, "foo", []any{})
		require.NotNil(t, diff, "[] must plan the removal of an inherited role")
		assert.Equal(t, "0", diff.Attributes["receives_permissions_from.#"].New)
		state = f.apply(state, "foo", []any{})
		assert.Contains(t, f.body, `"receives_permissions_from":[]`)
		assert.Empty(t, f.inherited)
		assert.Empty(t, f.stateValue(state))
	})

	t.Run("state without the attribute", func(t *testing.T) {
		// Saved by an older provider version and planned without a refresh
		f := newFakeRole(t, standard)
		state := &terraform.InstanceState{ID: "role", Attributes: map[string]string{"id": "role", "name": "foo"}}
		assert.Nil(t, f.plan(state, "foo", nil))
	})

	// Unlike the other cases this goes through the gRPC server, because only the config that it builds
	// can hold a set that is unknown as a whole, for example an output of another resource.
	t.Run("unknown", func(t *testing.T) {
		f := newFakeRole(t)
		provider := &schema.Provider{ResourcesMap: map[string]*schema.Resource{"datadog_role": f.resource}}
		provider.SetMeta(f.meta)
		server := schema.NewGRPCProviderServer(provider)
		typ := f.resource.CoreConfigSchema().ImpliedType()
		encode := func(inherited cty.Value, id cty.Value) *tfprotov5.DynamicValue {
			attributes := map[string]cty.Value{"id": id, "name": cty.StringVal("foo"), "receives_permissions_from": inherited}
			for name, attributeType := range typ.AttributeTypes() {
				if _, ok := attributes[name]; !ok {
					attributes[name] = cty.NullVal(attributeType)
				}
			}
			attributes["permission"] = cty.SetValEmpty(typ.AttributeType("permission").ElementType())
			// Explicitly skipping validation must not skip the unknown value
			attributes["validate"] = cty.False
			raw, err := msgpack.Marshal(cty.ObjectVal(attributes), typ)
			require.NoError(t, err)
			return &tfprotov5.DynamicValue{MsgPack: raw}
		}
		id := cty.StringVal("role")
		unknown := cty.UnknownVal(cty.Set(cty.String))
		for name, prior := range map[string]cty.Value{
			"inherited": cty.SetVal([]cty.Value{cty.StringVal(standard)}),
			"none":      cty.SetValEmpty(cty.String),
		} {
			resp, err := server.PlanResourceChange(t.Context(), &tfprotov5.PlanResourceChangeRequest{
				TypeName:         "datadog_role",
				PriorState:       encode(prior, id),
				ProposedNewState: encode(unknown, id),
				Config:           encode(unknown, cty.NullVal(cty.String)),
			})
			require.NoError(t, err)
			require.Empty(t, resp.Diagnostics)
			planned, err := msgpack.Unmarshal(resp.PlannedState.MsgPack, typ)
			require.NoError(t, err)
			assert.False(t, planned.GetAttr("receives_permissions_from").IsKnown(), "%s: the plan must show the pending change", name)
		}
	})

	t.Run("import", func(t *testing.T) {
		f := newFakeRole(t, standard)
		state := f.refresh(nil)
		assert.Equal(t, []any{standard}, f.stateValue(state))
		assert.Nil(t, f.plan(state, "foo", nil))
		assert.Nil(t, f.plan(state, "foo", []any{standard}))
		assert.NotNil(t, f.plan(state, "foo", []any{}))
	})
}
