package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestOnCallScheduleMaxRespondersRequestBodies(t *testing.T) {
	ctx := context.Background()
	r := &onCallScheduleResource{}

	for name, tc := range map[string]struct {
		value    types.Int64
		expected *int64
	}{
		"set":     {types.Int64Value(2), int64Ptr(2)},
		"null":    {types.Int64Null(), nil},
		"unknown": {types.Int64Unknown(), nil},
	} {
		t.Run(name, func(t *testing.T) {
			model := &onCallScheduleModel{
				ID:            types.StringValue("schedule-id"),
				Name:          types.StringValue("schedule"),
				TimeZone:      types.StringValue("UTC"),
				Teams:         types.ListNull(types.StringType),
				MaxResponders: tc.value,
			}

			createBody, diags := r.buildOnCallScheduleRequestBody(ctx, model)
			require.False(t, diags.HasError(), diags)
			require.Equal(t, tc.expected, createBody.Data.Attributes.MaxResponders)

			updateBody, diags := r.buildOnCallScheduleUpdateRequestBody(ctx, model, nil)
			require.False(t, diags.HasError(), diags)
			require.Equal(t, tc.expected, updateBody.Data.Attributes.MaxResponders)
		})
	}
}

func TestOnCallScheduleMaxRespondersState(t *testing.T) {
	ctx := context.Background()
	r := &onCallScheduleResource{}

	decode := func(attributes string) *datadogV2.Schedule {
		var resp datadogV2.Schedule
		require.NoError(t, json.Unmarshal([]byte(`{
  "data":{"id":"schedule-id","type":"schedules","attributes":`+attributes+`,"relationships":{"teams":{"data":[]},"layers":{"data":[]}}}
 }`), &resp))
		return &resp
	}

	// Read and import refresh the value from the API response.
	state := r.newState(ctx, decode(`{"name":"schedule","time_zone":"UTC","max_responders":3}`), nil)
	require.Equal(t, types.Int64Value(3), state.MaxResponders)

	// A response without the field must leave a known (null) value, never unknown.
	state = r.newState(ctx, decode(`{"name":"schedule","time_zone":"UTC"}`), nil)
	require.True(t, state.MaxResponders.IsNull())
}

func TestOnCallScheduleMaxRespondersSchema(t *testing.T) {
	ctx := context.Background()
	schemaResp := &resource.SchemaResponse{}
	(&onCallScheduleResource{}).Schema(ctx, resource.SchemaRequest{}, schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError())

	attr, ok := schemaResp.Schema.Attributes["max_responders"].(schema.Int64Attribute)
	require.True(t, ok)
	require.True(t, attr.Optional)
	require.True(t, attr.Computed)
	require.False(t, attr.Required)
	require.NotEmpty(t, attr.Description)

	for value, valid := range map[int64]bool{0: false, 1: true, 2: true, 10: true, 11: false, -1: false} {
		resp := &validator.Int64Response{}
		for _, v := range attr.Validators {
			v.ValidateInt64(ctx, validator.Int64Request{ConfigValue: types.Int64Value(value)}, resp)
		}
		require.Equal(t, !valid, resp.Diagnostics.HasError(), "value %d", value)
	}
}
