package fwprovider

import (
	"context"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	runAsUUIDLower = "abcdef00-1111-2222-3333-444444444444"
	runAsUUIDUpper = "ABCDEF00-1111-2222-3333-444444444444"
	runAsUUIDOther = "99999999-1111-2222-3333-444444444444"
)

func TestBuildDowntimeRunAs(t *testing.T) {
	assert.Nil(t, buildDowntimeRunAs(types.StringNull()))
	assert.Nil(t, buildDowntimeRunAs(types.StringUnknown()))

	for _, uuid := range []string{runAsUUIDLower, runAsUUIDUpper} {
		got := buildDowntimeRunAs(types.StringValue(uuid))
		require.Len(t, got, 1)
		assert.Equal(t, []string{"user:" + uuid}, got[0].Principals)
	}
}

func downtimeResponseWithRunAs(runAs []datadogV2.DowntimeRunAsItem) *datadogV2.DowntimeResponse {
	monitorIdentifier := datadogV2.DowntimeMonitorIdentifierIdAsDowntimeMonitorIdentifier(datadogV2.NewDowntimeMonitorIdentifierId(1))
	attributes := datadogV2.DowntimeResponseAttributes{
		Scope:             datadog.PtrString("env:test"),
		MonitorIdentifier: &monitorIdentifier,
		RunAs:             runAs,
	}
	return &datadogV2.DowntimeResponse{
		Data: &datadogV2.DowntimeResponseData{
			Id:         datadog.PtrString("downtime-id"),
			Attributes: &attributes,
		},
	}
}

func TestDowntimeScheduleUpdateStateRunAs(t *testing.T) {
	principal := func(p ...string) []datadogV2.DowntimeRunAsItem {
		return []datadogV2.DowntimeRunAsItem{{Principals: p}}
	}
	cases := []struct {
		name  string
		prior types.String
		api   []datadogV2.DowntimeRunAsItem
		want  types.String
	}{
		{"prior null strips prefix", types.StringNull(), principal("user:" + runAsUUIDLower), types.StringValue(runAsUUIDLower)},
		{"prior unknown strips prefix", types.StringUnknown(), principal("user:" + runAsUUIDLower), types.StringValue(runAsUUIDLower)},
		{"prior upper keeps casing", types.StringValue(runAsUUIDUpper), principal("user:" + runAsUUIDLower), types.StringValue(runAsUUIDUpper)},
		{"prior lower keeps casing", types.StringValue(runAsUUIDLower), principal("user:" + runAsUUIDUpper), types.StringValue(runAsUUIDLower)},
		{"different uuid surfaces drift", types.StringValue(runAsUUIDOther), principal("user:" + runAsUUIDLower), types.StringValue(runAsUUIDLower)},
		{"nil run_as", types.StringValue(runAsUUIDLower), nil, types.StringNull()},
		{"empty run_as", types.StringValue(runAsUUIDLower), []datadogV2.DowntimeRunAsItem{}, types.StringNull()},
		{"empty principals", types.StringValue(runAsUUIDLower), principal(), types.StringNull()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := DowntimeScheduleModel{RunAs: tc.prior}
			(&DowntimeScheduleResource{}).updateState(context.Background(), &state, downtimeResponseWithRunAs(tc.api))
			assert.Equal(t, tc.want, state.RunAs)
		})
	}
}

func TestDowntimeScheduleSchemaRunAs(t *testing.T) {
	resp := &resource.SchemaResponse{}
	NewDowntimeScheduleResource().Schema(context.Background(), resource.SchemaRequest{}, resp)
	require.False(t, resp.Diagnostics.HasError())

	attr, ok := resp.Schema.Attributes["run_as"].(schema.StringAttribute)
	require.True(t, ok)
	assert.True(t, attr.Optional)
	assert.True(t, attr.Computed)
	assert.NotEmpty(t, attr.Description)
}
