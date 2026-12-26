package fwprovider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/stretchr/testify/require"
)

func TestCaseManagementProjectDataSource(t *testing.T) {
	c := newCaseProjectTest(t)
	state := c.mustApply(c.none(), `{"key":"SEC","name":"Security","enabled_custom_case_types":["type-1"],"settings":{"integration_monitor":{"enabled":true,"handle":"sec"}}}`)
	c.takeRequests()
	want := c.model(state).caseManagementProjectModel

	var schema datasource.SchemaResponse
	NewCaseManagementProjectDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &schema)
	read := func(config string) (caseManagementProjectModel, []*tfprotov6.Diagnostic) {
		response, err := c.server.ReadDataSource(context.Background(), &tfprotov6.ReadDataSourceRequest{
			TypeName: caseProjectTestType, Config: &tfprotov6.DynamicValue{JSON: []byte(config)},
		})
		require.NoError(t, err)
		var got caseManagementProjectModel
		if len(response.Diagnostics) == 0 {
			raw, err := response.State.Unmarshal(schema.Schema.Type().TerraformType(context.Background()))
			require.NoError(t, err)
			require.False(t, tfsdk.State{Schema: schema.Schema, Raw: raw}.Get(context.Background(), &got).HasError())
		}
		return got, response.Diagnostics
	}

	got, diagnostics := read(`{"id":"` + caseProjectTestID + `"}`)
	require.Empty(t, diagnostics)
	require.Equal(t, want, got)
	require.Equal(t, []string{"GET /" + caseProjectTestID}, c.takeRequests())

	c.list = []string{"OPS", "SEC"}
	got, diagnostics = read(`{"key":"SEC"}`)
	require.Empty(t, diagnostics)
	require.Equal(t, want, got)
	require.Equal(t, []string{"GET"}, c.takeRequests())

	got, diagnostics = read(`{"key":"sec"}`)
	require.Empty(t, diagnostics)
	require.Equal(t, "sec", got.Key.ValueString())
	require.Equal(t, want.ID, got.ID)

	for _, test := range []struct{ key, detail string }{
		{"NONE", `found 0 projects with the key "NONE"`},
		{"OPS", `found 2 projects with the key "OPS"`},
	} {
		c.list = []string{"OPS", "SEC", "OPS"}
		_, diagnostics = read(`{"key":"` + test.key + `"}`)
		require.Len(t, diagnostics, 1)
		require.Contains(t, diagnostics[0].Detail, test.detail)
	}

	c.respond = func(attributes map[string]any) {
		attributes["settings"] = map[string]any{"integration_jira": "unexpected"}
	}
	for _, config := range []string{`{"id":"` + caseProjectTestID + `"}`, `{"key":"SEC"}`} {
		_, diagnostics = read(config)
		require.Len(t, diagnostics, 1)
		require.Contains(t, diagnostics[0].Detail, "unparsed")
	}
	c.fail = "GET"
	for _, config := range []string{`{"id":"` + caseProjectTestID + `"}`, `{"key":"SEC"}`} {
		_, diagnostics = read(config)
		require.Len(t, diagnostics, 1)
		require.Contains(t, diagnostics[0].Detail, "Forbidden")
	}

	for config, valid := range map[string]bool{`{"id":"a"}`: true, `{"key":"a"}`: true, `{}`: false, `{"id":"a","key":"a"}`: false} {
		response, err := c.server.ValidateDataResourceConfig(context.Background(), &tfprotov6.ValidateDataResourceConfigRequest{
			TypeName: caseProjectTestType, Config: &tfprotov6.DynamicValue{JSON: []byte(config)},
		})
		require.NoError(t, err)
		require.Equal(t, valid, len(response.Diagnostics) == 0, config)
	}
}
