package planmodifiers

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

type fakePrivate map[string][]byte

func (p fakePrivate) GetKey(_ context.Context, key string) ([]byte, diag.Diagnostics) {
	return p[key], nil
}

func (p fakePrivate) SetKey(_ context.Context, key string, value []byte) diag.Diagnostics {
	p[key] = value
	return nil
}

func TestClearableDecide(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	configured := fakePrivate{ClearableConfiguredKey: []byte(`{"team_id":true,"user_id":false}`)}

	for _, test := range []struct {
		name         string
		attribute    string
		stateRawNull bool
		config       attr.Value
		state        attr.Value
		plan         attr.Value
		private      PrivateStateGetter
		want         clearableAction
	}{
		{
			name: "create keeps framework behavior", attribute: "team_id", stateRawNull: true,
			config: types.StringNull(), state: types.StringNull(), plan: types.StringUnknown(), private: configured,
			want: clearableKeep,
		},
		{
			name: "configured value is kept", attribute: "team_id",
			config: types.StringValue("b"), state: types.StringValue("a"), plan: types.StringValue("b"), private: configured,
			want: clearableKeep,
		},
		{
			name: "unknown configuration is kept", attribute: "team_id",
			config: types.StringUnknown(), state: types.StringValue("a"), plan: types.StringUnknown(), private: configured,
			want: clearableKeep,
		},
		{
			// Terraform proposes the prior value for a null Optional+Computed
			// attribute, so the plan is known and equal to state here.
			name: "removed after being configured plans unknown", attribute: "team_id",
			config: types.StringNull(), state: types.StringValue("a"), plan: types.StringValue("a"), private: configured,
			want: clearableUnknown,
		},
		{
			name: "removed but already null in state is kept", attribute: "team_id",
			config: types.StringNull(), state: types.StringNull(), plan: types.StringNull(), private: configured,
			want: clearableKeep,
		},
		{
			name: "never configured, unrelated change uses state", attribute: "user_id",
			config: types.StringNull(), state: types.StringValue("server"), plan: types.StringUnknown(), private: configured,
			want: clearableUseState,
		},
		{
			name: "never configured, no change is kept", attribute: "user_id",
			config: types.StringNull(), state: types.StringValue("server"), plan: types.StringValue("server"), private: configured,
			want: clearableKeep,
		},
		{
			name: "attribute absent from the record uses state", attribute: "other",
			config: types.StringNull(), state: types.StringValue("server"), plan: types.StringUnknown(), private: configured,
			want: clearableUseState,
		},
		{
			name: "no record (older provider or import) uses state", attribute: "team_id",
			config: types.StringNull(), state: types.StringValue("a"), plan: types.StringUnknown(), private: fakePrivate{},
			want: clearableUseState,
		},
		{
			name: "malformed record is treated as absent", attribute: "team_id",
			config: types.StringNull(), state: types.StringValue("a"), plan: types.StringValue("a"),
			private: fakePrivate{ClearableConfiguredKey: []byte(`[1]`)},
			want:    clearableKeep,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, diags := clearableDecide(ctx, clearableRequest{
				path: path.Root(test.attribute), stateRawNull: test.stateRawNull,
				config: test.config, state: test.state, plan: test.plan, private: test.private,
			})
			require.False(t, diags.HasError(), diags)
			require.Equal(t, test.want, got)
		})
	}
}

func TestSetClearableConfigured(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"team_id": schema.StringAttribute{Optional: true, Computed: true},
		"tags":    schema.MapAttribute{Optional: true, Computed: true, ElementType: types.StringType},
		"quota":   schema.Int64Attribute{Optional: true, Computed: true},
	}}
	objectType := s.Type().TerraformType(ctx)
	config := tfsdk.Config{Schema: s, Raw: tftypes.NewValue(objectType, map[string]tftypes.Value{
		"team_id": tftypes.NewValue(tftypes.String, "t"),
		"tags":    tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{}),
		"quota":   tftypes.NewValue(tftypes.Number, nil),
	})}

	private := fakePrivate{}
	diags := SetClearableConfigured(ctx, private, config, "team_id", "tags", "quota")
	require.False(t, diags.HasError(), diags)

	// An empty map is configured; only null is not.
	got, diags := ClearableConfigured(ctx, private)
	require.False(t, diags.HasError(), diags)
	require.Equal(t, map[string]bool{"team_id": true, "tags": true, "quota": false}, got)
}
