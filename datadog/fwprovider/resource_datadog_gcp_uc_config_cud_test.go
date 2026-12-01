package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCudObject(projectID, datasetID, tableID string) types.Object {
	return types.ObjectValueMust(gcpCudMetadataConfigAttrTypes, map[string]attr.Value{
		"project_id": types.StringValue(projectID),
		"dataset_id": types.StringValue(datasetID),
		"table_id":   types.StringValue(tableID),
	})
}

func testCudConfig() *datadogV2.GCPCudMetadataConfig {
	return datadogV2.NewGCPCudMetadataConfig("cud_dataset", "cud-project", "cud_subscriptions_export")
}

func strPtr(s string) *string { return &s }

var (
	testCudNull    = types.ObjectNull(gcpCudMetadataConfigAttrTypes)
	testCudUnknown = types.ObjectUnknown(gcpCudMetadataConfigAttrTypes)
	testCudSet     = testCudObject("cud-project", "cud_dataset", "cud_subscriptions_export")
)

func TestGcpUcConfigCudSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	NewGcpUcConfigResource().Schema(context.Background(), resource.SchemaRequest{}, resp)

	cud, ok := resp.Schema.Attributes["cud_metadata_config"].(schema.SingleNestedAttribute)
	require.True(t, ok, "cud_metadata_config must be a SingleNestedAttribute")
	assert.True(t, cud.Optional)
	assert.False(t, cud.Computed, "Computed would keep a removed config in state instead of turning the export off")
	assert.Empty(t, cud.PlanModifiers, "in-place update: no RequiresReplace")
	assert.Contains(t, cud.Description, "US1-FED and US2-FED")
	for _, name := range []string{"project_id", "dataset_id", "table_id"} {
		nested, ok := cud.Attributes[name].(schema.StringAttribute)
		require.True(t, ok, name)
		assert.True(t, nested.Required, name)
	}

	for _, name := range []string{"cud_metadata_state", "cud_metadata_status_updated_at"} {
		a, ok := resp.Schema.Attributes[name].(schema.StringAttribute)
		require.True(t, ok, name)
		assert.True(t, a.Computed, name)
		assert.Empty(t, a.PlanModifiers, name)
	}
	codes, ok := resp.Schema.Attributes["cud_metadata_error_codes"].(schema.ListAttribute)
	require.True(t, ok)
	assert.True(t, codes.Computed)
	assert.Equal(t, types.Int64Type, codes.ElementType)
}

func TestGcpCudMetadataConfigFromObject(t *testing.T) {
	ctx := context.Background()
	for name, obj := range map[string]types.Object{"null": testCudNull, "unknown": testCudUnknown} {
		cfg, diags := gcpCudMetadataConfigFromObject(ctx, obj)
		assert.False(t, diags.HasError(), name)
		assert.Nil(t, cfg, name)
	}

	cfg, diags := gcpCudMetadataConfigFromObject(ctx, testCudSet)
	require.False(t, diags.HasError())
	assert.Equal(t, testCudConfig(), cfg)
}

func TestGcpUcConfigPostBodyCud(t *testing.T) {
	ctx := context.Background()
	r := &gcpUcConfigResource{}
	base := gcpUcConfigModel{
		BillingAccountId:  types.StringValue("012345-6789AB-CDEF01"),
		BucketName:        types.StringValue("bucket"),
		ExportDatasetName: types.StringValue("dataset"),
		ExportProjectName: types.StringValue("project"),
		ServiceAccount:    types.StringValue("sa@project.iam.gserviceaccount.com"),
	}

	// No CUD declared: the body must not carry cud_metadata_config (existing cassettes still match).
	without := base
	without.CudMetadataConfig = testCudNull
	body, diags := r.buildGcpUcConfigRequestBody(ctx, &without)
	require.False(t, diags.HasError())
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "cud_metadata_config")
	assert.Contains(t, string(raw), `"setup_method":"terraform"`)

	with := base
	with.CudMetadataConfig = testCudSet
	body, diags = r.buildGcpUcConfigRequestBody(ctx, &with)
	require.False(t, diags.HasError())
	raw, err = json.Marshal(body)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"cud_metadata_config":{"dataset_id":"cud_dataset","project_id":"cud-project","table_id":"cud_subscriptions_export"}`)
}

func TestBuildGcpCudMetadataPatch(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		plan, prior types.Object
		want        string // JSON of the full PATCH body, "" for no PATCH
	}{
		"set on an untracked account": {
			plan: testCudSet, prior: testCudNull,
			want: `{"data":{"attributes":{"cud_metadata_config":{"dataset_id":"cud_dataset","project_id":"cud-project","table_id":"cud_subscriptions_export"},"is_enabled":true},"type":"gcp_uc_config_patch_request"}}`,
		},
		"change a tracked config": {
			plan: testCudSet, prior: testCudObject("old-project", "old_dataset", "cud_subscriptions_export"),
			want: `{"data":{"attributes":{"cud_metadata_config":{"dataset_id":"cud_dataset","project_id":"cud-project","table_id":"cud_subscriptions_export"},"is_enabled":true},"type":"gcp_uc_config_patch_request"}}`,
		},
		"remove a tracked config turns the export off": {
			plan: testCudNull, prior: testCudSet,
			want: `{"data":{"attributes":{"cud_metadata_config":{},"is_enabled":true},"type":"gcp_uc_config_patch_request"}}`,
		},
		"nothing declared, nothing tracked": {
			plan: testCudNull, prior: testCudNull,
		},
		"unknown plan": {
			plan: testCudUnknown, prior: testCudSet,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			patch, diags := buildGcpCudMetadataPatch(ctx, tc.plan, tc.prior)
			require.False(t, diags.HasError())
			if tc.want == "" {
				assert.Nil(t, patch)
				return
			}
			require.NotNil(t, patch)
			raw, err := json.Marshal(buildGcpUcConfigPatchRequest(patch))
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(raw))
		})
	}
}

func TestGcpCudMetadataConfigObject(t *testing.T) {
	cases := map[string]struct {
		cfg      *datadogV2.GCPCudMetadataConfig
		cudState *string
		want     types.Object
	}{
		"no config":           {cfg: nil, cudState: nil, want: testCudNull},
		"no config, state ok": {cfg: nil, cudState: strPtr("ok"), want: testCudNull},
		"missing":             {cfg: testCudConfig(), cudState: strPtr("missing"), want: testCudNull},
		"opted_out":           {cfg: testCudConfig(), cudState: strPtr("opted_out"), want: testCudNull},
		"pending":             {cfg: testCudConfig(), cudState: strPtr("pending"), want: testCudSet},
		"ok":                  {cfg: testCudConfig(), cudState: strPtr("ok"), want: testCudSet},
		"error":               {cfg: testCudConfig(), cudState: strPtr("error"), want: testCudSet},
		"config, no state":    {cfg: testCudConfig(), cudState: nil, want: testCudSet},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.True(t, tc.want.Equal(gcpCudMetadataConfigObject(tc.cfg, tc.cudState)))
		})
	}
}

func TestGcpCudMetadataConfigForRead(t *testing.T) {
	uiSet := testCudObject("ui-project", "ui_dataset", "cud_subscriptions_export")
	uiCfg := datadogV2.NewGCPCudMetadataConfig("ui_dataset", "ui-project", "cud_subscriptions_export")
	cases := map[string]struct {
		prior    types.Object
		adopt    bool
		cfg      *datadogV2.GCPCudMetadataConfig
		cudState *string
		want     types.Object
	}{
		"untracked: UI-set config stays out of state": {prior: testCudNull, cfg: uiCfg, cudState: strPtr("ok"), want: testCudNull},
		"tracked: UI edit shows as drift":             {prior: testCudSet, cfg: uiCfg, cudState: strPtr("ok"), want: uiSet},
		"tracked: turned off outside Terraform":       {prior: testCudSet, cfg: uiCfg, cudState: strPtr("opted_out"), want: testCudNull},
		"tracked: removed outside Terraform":          {prior: testCudSet, want: testCudNull},
		"import adopts the config":                    {prior: testCudNull, adopt: true, cfg: uiCfg, cudState: strPtr("pending"), want: uiSet},
		"import without a config":                     {prior: testCudNull, adopt: true, want: testCudNull},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := gcpCudMetadataConfigForRead(tc.prior, tc.adopt, tc.cfg, tc.cudState)
			assert.True(t, tc.want.Equal(got), "got %s", got)
		})
	}
}

func TestGcpCudMetadataErrorCodesList(t *testing.T) {
	assert.True(t, gcpCudMetadataErrorCodesList(nil).IsNull())

	empty := gcpCudMetadataErrorCodesList([]int32{})
	assert.False(t, empty.IsNull())
	assert.Empty(t, empty.Elements())

	got := gcpCudMetadataErrorCodesList([]int32{3, 7})
	want := types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Value(3), types.Int64Value(7)})
	assert.True(t, want.Equal(got), "got %s", got)
}
