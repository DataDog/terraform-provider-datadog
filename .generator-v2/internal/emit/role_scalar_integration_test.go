//go:build integration

package emit

import (
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/providermod"
)

var _ = ginkgo.Describe("generated role-scalar conversions and Update clear values", func() {
	ginkgo.It("compiles and runs Protocol 6 validation, post-create initialization, and Optional+Computed Update clearing", func() {
		art, err := model.BuildArtifact(roleScalarWidgetOperation())
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		view, err := BuildResourceView(art)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		view.APIAccessor = ""
		view.APIConstructor = "NewRoleScalarWidgetsApi"
		resSrc, err := RenderResource(view)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		_, err = format.Source(resSrc)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		root, err := providermod.Root("")
		gomega.Expect(err).NotTo(gomega.HaveOccurred())

		tmpDir := ginkgo.GinkgoT().TempDir()
		const sdkImport = `"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"`
		const stubImport = `"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider/zz_tfgen_rolescalar_stub"`
		text := string(resSrc)
		gomega.Expect(strings.Count(text, sdkImport)).To(gomega.Equal(1))
		rewritten := []byte(strings.Replace(text, sdkImport, stubImport, 1))

		writeTemp := func(name string, data []byte) string {
			p := filepath.Join(tmpDir, name)
			gomega.Expect(os.WriteFile(p, data, 0o644)).To(gomega.Succeed())
			return p
		}

		overlayBytes, err := json.Marshal(struct {
			Replace map[string]string
		}{
			Replace: map[string]string{
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_rolescalar_stub", "sdk_stub.go"): writeTemp("sdk_stub.go", []byte(roleScalarSDKStubSource)),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_rolescalar_resource.go"):         writeTemp("resource.go", rewritten),
				filepath.Join(root, "datadog", "fwprovider", "zz_tfgen_rolescalar_lifecycle_test.go"):   writeTemp("lifecycle_test.go", []byte(roleScalarLifecycleTestSource)),
			},
		})
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		overlayPath := writeTemp("overlay.json", overlayBytes)

		cmd := exec.Command("go", "test", "-vet=off", "-overlay", overlayPath, "-run", "^TestRoleScalarProtocol6", "-count=1", "./datadog/fwprovider")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOPROXY=off")
		out, err := cmd.CombinedOutput()
		gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(out))
	})
})

const roleScalarSDKStubSource = `package datadogV2

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type WidgetType string

const WIDGETTYPE_WIDGET WidgetType = "widget"

type WidgetPriority string

const (
	WIDGETPRIORITY_LOW  WidgetPriority = "low"
	WIDGETPRIORITY_HIGH WidgetPriority = "high"
)

type WidgetRule struct {
	Name string
}

func NewWidgetRuleWithDefaults() *WidgetRule { return &WidgetRule{} }
func (r *WidgetRule) SetName(v string)         { r.Name = v }
func (r *WidgetRule) GetName() string          { return r.Name }
func (r *WidgetRule) GetNameOk() (*string, bool) { return &r.Name, true }

type WidgetLimits struct {
	Max *int32
}

func NewWidgetLimitsWithDefaults() *WidgetLimits { return &WidgetLimits{} }
func NewWidgetLimitsRequestWithDefaults() *WidgetLimits { return &WidgetLimits{} }
func (l *WidgetLimits) SetMax(v int32)           { l.Max = &v }
func (l *WidgetLimits) GetMaxOk() (*int32, bool) { return l.Max, l.Max != nil }

type WidgetSettings struct {
	Url    *string
	Limits *WidgetLimits
}

func NewWidgetSettingsWithDefaults() *WidgetSettings { return &WidgetSettings{} }
func NewWidgetSettingsCreateRequestWithDefaults() *WidgetSettings { return &WidgetSettings{} }
func NewWidgetSettingsUpdateRequestWithDefaults() *WidgetSettings { return &WidgetSettings{} }
func (s *WidgetSettings) SetUrl(v string)             { s.Url = &v }
func (s *WidgetSettings) GetUrlOk() (*string, bool)   { return s.Url, s.Url != nil }
func (s *WidgetSettings) SetLimits(v WidgetLimits)    { s.Limits = &v }
func (s *WidgetSettings) GetLimitsOk() (*WidgetLimits, bool) {
	return s.Limits, s.Limits != nil
}

type WidgetCreateAttributes struct {
	ScopeId    *uuid.UUID
	Quota      *int64
	Labels     map[string]string
	Rules      []WidgetRule
	Priority   WidgetPriority
	ExpiresAt  *time.Time
	ExternalId *uuid.UUID
	Retries    *int32
	Settings   *WidgetSettings
}

func NewWidgetCreateAttributesWithDefaults() *WidgetCreateAttributes { return &WidgetCreateAttributes{} }
func (a *WidgetCreateAttributes) SetScopeId(v uuid.UUID)          { a.ScopeId = &v }
func (a *WidgetCreateAttributes) SetQuota(v int64)                { a.Quota = &v }
func (a *WidgetCreateAttributes) SetLabels(v map[string]string)   { a.Labels = v }
func (a *WidgetCreateAttributes) SetRules(v []WidgetRule)         { a.Rules = v }
func (a *WidgetCreateAttributes) SetPriority(v WidgetPriority)    { a.Priority = v }
func (a *WidgetCreateAttributes) SetExpiresAt(v time.Time)        { a.ExpiresAt = &v }
func (a *WidgetCreateAttributes) SetExternalId(v uuid.UUID)       { a.ExternalId = &v }
func (a *WidgetCreateAttributes) SetRetries(v int32)              { a.Retries = &v }
func (a *WidgetCreateAttributes) SetSettings(v WidgetSettings)    { a.Settings = &v }

type WidgetUpdateAttributes struct {
	ScopeId    *string
	ScopeIdSet bool
	Quota      *int64
	QuotaSet   bool
	Labels     map[string]string
	LabelsSet  bool
	Rules      []WidgetRule
	RulesSet   bool
	Enabled    *bool
	Priority   *WidgetPriority
	ExpiresAt  *time.Time
	ExternalId *uuid.UUID
	Retries    *int32
	Settings   *WidgetSettings
}

func NewWidgetUpdateAttributesWithDefaults() *WidgetUpdateAttributes { return &WidgetUpdateAttributes{} }
func (a *WidgetUpdateAttributes) SetScopeId(v string)             { a.ScopeId = &v; a.ScopeIdSet = true }
func (a *WidgetUpdateAttributes) SetQuota(v int64)                { a.Quota = &v; a.QuotaSet = true }
func (a *WidgetUpdateAttributes) SetLabels(v map[string]string)   { a.Labels = v; a.LabelsSet = true }
func (a *WidgetUpdateAttributes) SetRules(v []WidgetRule)         { a.Rules = v; a.RulesSet = true }
func (a *WidgetUpdateAttributes) SetEnabled(v bool)               { a.Enabled = &v }
func (a *WidgetUpdateAttributes) SetPriority(v WidgetPriority)    { a.Priority = &v }
func (a *WidgetUpdateAttributes) SetExpiresAt(v time.Time)        { a.ExpiresAt = &v }
func (a *WidgetUpdateAttributes) SetExternalId(v uuid.UUID)       { a.ExternalId = &v }
func (a *WidgetUpdateAttributes) SetRetries(v int32)              { a.Retries = &v }
func (a *WidgetUpdateAttributes) SetSettings(v WidgetSettings)    { a.Settings = &v }

type WidgetCreateData struct {
	Type       WidgetType
	Attributes *WidgetCreateAttributes
}

func NewWidgetCreateDataWithDefaults() *WidgetCreateData { return &WidgetCreateData{} }
func (d *WidgetCreateData) SetType(v WidgetType)                  { d.Type = v }
func (d *WidgetCreateData) SetAttributes(v WidgetCreateAttributes) { d.Attributes = &v }

type WidgetCreateRequest struct{ Data *WidgetCreateData }

func NewWidgetCreateRequestWithDefaults() *WidgetCreateRequest { return &WidgetCreateRequest{} }
func (r *WidgetCreateRequest) SetData(v WidgetCreateData)     { r.Data = &v }

type WidgetUpdateData struct {
	Id         string
	Type       WidgetType
	Attributes *WidgetUpdateAttributes
}

func NewWidgetUpdateDataWithDefaults() *WidgetUpdateData { return &WidgetUpdateData{} }
func (d *WidgetUpdateData) SetId(v string)                        { d.Id = v }
func (d *WidgetUpdateData) SetType(v WidgetType)                  { d.Type = v }
func (d *WidgetUpdateData) SetAttributes(v WidgetUpdateAttributes) { d.Attributes = &v }

type WidgetUpdateRequest struct{ Data *WidgetUpdateData }

func NewWidgetUpdateRequestWithDefaults() *WidgetUpdateRequest { return &WidgetUpdateRequest{} }
func (r *WidgetUpdateRequest) SetData(v WidgetUpdateData)     { r.Data = &v }

type WidgetAttributes struct {
	ScopeId    *uuid.UUID
	Quota      *int64
	Labels     map[string]string
	Rules      []WidgetRule
	Enabled    *bool
	Priority   *WidgetPriority
	ExpiresAt  *time.Time
	ExternalId *uuid.UUID
	Retries    *int32
	Settings   *WidgetSettings
}

func (a *WidgetAttributes) GetScopeIdOk() (*uuid.UUID, bool)   { return a.ScopeId, a.ScopeId != nil }
func (a *WidgetAttributes) GetQuotaOk() (*int64, bool)         { return a.Quota, a.Quota != nil }
func (a *WidgetAttributes) GetLabelsOk() (*map[string]string, bool) {
	if a.Labels == nil {
		return nil, false
	}
	return &a.Labels, true
}
func (a *WidgetAttributes) GetRulesOk() (*[]WidgetRule, bool) {
	if a.Rules == nil {
		return nil, false
	}
	return &a.Rules, true
}
func (a *WidgetAttributes) GetEnabledOk() (*bool, bool)            { return a.Enabled, a.Enabled != nil }
func (a *WidgetAttributes) GetPriorityOk() (*WidgetPriority, bool) { return a.Priority, a.Priority != nil }
func (a *WidgetAttributes) GetExpiresAtOk() (*time.Time, bool)     { return a.ExpiresAt, a.ExpiresAt != nil }
func (a *WidgetAttributes) GetExternalIdOk() (*uuid.UUID, bool)    { return a.ExternalId, a.ExternalId != nil }
func (a *WidgetAttributes) GetRetriesOk() (*int32, bool)           { return a.Retries, a.Retries != nil }
func (a *WidgetAttributes) GetSettingsOk() (*WidgetSettings, bool) { return a.Settings, a.Settings != nil }

type WidgetData struct {
	Id         *string
	Attributes *WidgetAttributes
}

func (d *WidgetData) GetIdOk() (*string, bool)                   { return d.Id, d.Id != nil }
func (d *WidgetData) GetAttributes() WidgetAttributes           { return *d.Attributes }
func (d *WidgetData) GetAttributesOk() (*WidgetAttributes, bool) { return d.Attributes, d.Attributes != nil }

type WidgetResponse struct{ Data *WidgetData }

func (r *WidgetResponse) GetDataOk() (*WidgetData, bool) { return r.Data, r.Data != nil }

type WidgetsApi = RoleScalarWidgetsApi

type RoleScalarWidgetsApi struct {
	LastCreate *WidgetCreateRequest
	Updates    []*WidgetUpdateRequest
	Stored     *WidgetAttributes
}

var sharedRoleScalarAPI = &RoleScalarWidgetsApi{}

func NewRoleScalarWidgetsApi(_ interface{}) *RoleScalarWidgetsApi {
	return sharedRoleScalarAPI
}

func (a *RoleScalarWidgetsApi) CreateWidget(_ context.Context, body WidgetCreateRequest) (WidgetResponse, *http.Response, error) {
	a.LastCreate = &body
	id := "w-1"
	enabled := true
	a.Stored = &WidgetAttributes{
		ScopeId:  body.Data.Attributes.ScopeId,
		Quota:    body.Data.Attributes.Quota,
		Labels:   body.Data.Attributes.Labels,
		Rules:    body.Data.Attributes.Rules,
		Enabled:  &enabled,
		Priority: &body.Data.Attributes.Priority,
	}
	return WidgetResponse{Data: &WidgetData{Id: &id, Attributes: a.Stored}}, &http.Response{StatusCode: 200}, nil
}

func (a *RoleScalarWidgetsApi) GetWidget(_ context.Context, id string) (WidgetResponse, *http.Response, error) {
	return WidgetResponse{Data: &WidgetData{Id: &id, Attributes: a.Stored}}, &http.Response{StatusCode: 200}, nil
}

func (a *RoleScalarWidgetsApi) UpdateWidget(_ context.Context, id string, body WidgetUpdateRequest) (WidgetResponse, *http.Response, error) {
	a.Updates = append(a.Updates, &body)
	attrs := body.Data.Attributes
	if attrs.Enabled != nil {
		a.Stored.Enabled = attrs.Enabled
	}
	if attrs.ScopeIdSet {
		if *attrs.ScopeId == "" {
			a.Stored.ScopeId = nil
		} else {
			u := uuid.MustParse(*attrs.ScopeId)
			a.Stored.ScopeId = &u
		}
	}
	if attrs.QuotaSet {
		if *attrs.Quota == 0 {
			a.Stored.Quota = nil
		} else {
			a.Stored.Quota = attrs.Quota
		}
	}
	if attrs.LabelsSet {
		if len(attrs.Labels) == 0 {
			a.Stored.Labels = nil
		} else {
			a.Stored.Labels = attrs.Labels
		}
	}
	if attrs.RulesSet {
		if len(attrs.Rules) == 0 {
			a.Stored.Rules = nil
		} else {
			a.Stored.Rules = attrs.Rules
		}
	}
	return WidgetResponse{Data: &WidgetData{Id: &id, Attributes: a.Stored}}, &http.Response{StatusCode: 200}, nil
}

func (a *RoleScalarWidgetsApi) DeleteWidget(_ context.Context, _ string) (*http.Response, error) {
	return &http.Response{StatusCode: 204}, nil
}
`

const roleScalarLifecycleTestSource = `package fwprovider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	stub "github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider/zz_tfgen_rolescalar_stub"
)

type roleScalarTestProvider struct {
	res *datadogWidgetResource
}

func (p *roleScalarTestProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName = "test"
}
func (p *roleScalarTestProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {}
func (p *roleScalarTestProvider) Configure(_ context.Context, _ provider.ConfigureRequest, r *provider.ConfigureResponse) {
	r.ResourceData = &FrameworkProvider{DatadogApiInstances: &utils.ApiInstances{}}
}
func (p *roleScalarTestProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{NewDatadogWidgetResource}
}
func (p *roleScalarTestProvider) DataSources(context.Context) []func() datasource.DataSource { return nil }

func TestRoleScalarProtocol6Lifecycle(t *testing.T) {
	ctx := context.Background()
	api := stub.NewRoleScalarWidgetsApi(nil)
	server := providerserver.NewProtocol6(&roleScalarTestProvider{})()
	if cfgResp, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{}); err != nil || len(cfgResp.Diagnostics) > 0 {
		t.Fatalf("ConfigureProvider failed: err=%v diags=%#v", err, cfgResp.Diagnostics)
	}

	schemaResp, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil || len(schemaResp.Diagnostics) > 0 {
		t.Fatalf("GetProviderSchema failed: err=%v diags=%#v", err, schemaResp.Diagnostics)
	}
	resType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"id":          tftypes.String,
			"enabled":     tftypes.Bool,
			"expires_at":  tftypes.String,
			"external_id": tftypes.String,
			"labels":      tftypes.Map{ElementType: tftypes.String},
			"priority":    tftypes.String,
			"quota":       tftypes.Number,
			"retries":     tftypes.Number,
			"rules": tftypes.List{ElementType: tftypes.Object{
				AttributeTypes: map[string]tftypes.Type{"name": tftypes.String},
			}},
			"scope_id": tftypes.String,
			"settings": tftypes.Object{
				AttributeTypes: map[string]tftypes.Type{
					"limits": tftypes.Object{AttributeTypes: map[string]tftypes.Type{"max": tftypes.Number}},
					"url":    tftypes.String,
				},
			},
		},
	}

	makeRaw := func(vals map[string]tftypes.Value) tfprotov6.DynamicValue {
		base := map[string]tftypes.Value{
			"id":          tftypes.NewValue(tftypes.String, nil),
			"enabled":     tftypes.NewValue(tftypes.Bool, nil),
			"expires_at":  tftypes.NewValue(tftypes.String, nil),
			"external_id": tftypes.NewValue(tftypes.String, nil),
			"labels":      tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
			"priority":    tftypes.NewValue(tftypes.String, "low"),
			"quota":       tftypes.NewValue(tftypes.Number, nil),
			"retries":     tftypes.NewValue(tftypes.Number, nil),
			"rules":       tftypes.NewValue(tftypes.List{ElementType: resType.AttributeTypes["rules"].(tftypes.List).ElementType}, nil),
			"scope_id":    tftypes.NewValue(tftypes.String, nil),
			"settings":    tftypes.NewValue(resType.AttributeTypes["settings"], nil),
		}
		for k, v := range vals {
			base[k] = v
		}
		dv, err := tfprotov6.NewDynamicValue(resType, tftypes.NewValue(resType, base))
		if err != nil {
			t.Fatal(err)
		}
		return dv
	}

	// 1. ValidateResourceConfig rejects uppercase and invalid UUIDs.
	for _, bad := range []string{"not-a-uuid", "3F2504E0-4F89-11D3-9A0C-0305E82C3301"} {
		cfg := makeRaw(map[string]tftypes.Value{"scope_id": tftypes.NewValue(tftypes.String, bad)})
		vr, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{TypeName: "widget", Config: &cfg})
		if err != nil {
			t.Fatal(err)
		}
		if len(vr.Diagnostics) == 0 {
			t.Fatalf("expected validation error for scope_id=%q", bad)
		}
	}

	// 2. Post-create init with enabled=false and no scope_id omits scope_id and clear values.
	nullState, _ := tfprotov6.NewDynamicValue(resType, tftypes.NewValue(resType, nil))
	cfgNoScope := makeRaw(map[string]tftypes.Value{"enabled": tftypes.NewValue(tftypes.Bool, false)})
	plan1, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName: "widget", PriorState: &nullState, Config: &cfgNoScope, ProposedNewState: &cfgNoScope,
	})
	if err != nil || len(plan1.Diagnostics) > 0 {
		t.Fatalf("PlanResourceChange(create) failed: err=%v diags=%#v", err, plan1.Diagnostics)
	}
	apply1, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "widget", PriorState: &nullState, Config: &cfgNoScope, PlannedState: plan1.PlannedState,
	})
	if err != nil || len(apply1.Diagnostics) > 0 {
		t.Fatalf("ApplyResourceChange(create) failed: err=%v diags=%#v", err, apply1.Diagnostics)
	}
	if len(api.Updates) != 1 || api.Updates[0].Data.Attributes.ScopeIdSet {
		t.Fatalf("expected Initialize to omit scope_id and clear values, got %#v", api.Updates)
	}

	// 3. Create with scope_id, quota, labels, rules, then remove them -> Update clears all four!
	uuidStr := "3f2504e0-4f89-11d3-9a0c-0305e82c3301"
	ruleType := resType.AttributeTypes["rules"].(tftypes.List).ElementType
	cfgFull := makeRaw(map[string]tftypes.Value{
		"enabled":  tftypes.NewValue(tftypes.Bool, false),
		"scope_id": tftypes.NewValue(tftypes.String, uuidStr),
		"quota":    tftypes.NewValue(tftypes.Number, 42),
		"labels":   tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{"env": tftypes.NewValue(tftypes.String, "prod")}),
		"rules":    tftypes.NewValue(tftypes.List{ElementType: ruleType}, []tftypes.Value{tftypes.NewValue(ruleType, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "r1")})}),
	})
	plan2, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName: "widget", PriorState: &nullState, Config: &cfgFull, ProposedNewState: &cfgFull,
	})
	if err != nil || len(plan2.Diagnostics) > 0 {
		t.Fatalf("PlanResourceChange(create full) failed: err=%v diags=%#v", err, plan2.Diagnostics)
	}
	apply2, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "widget", PriorState: &nullState, Config: &cfgFull, PlannedState: plan2.PlannedState,
	})
	if err != nil || len(apply2.Diagnostics) > 0 {
		t.Fatalf("ApplyResourceChange(create full) failed: err=%v diags=%#v", err, apply2.Diagnostics)
	}
	initAttrs := api.Updates[1].Data.Attributes
	if !initAttrs.ScopeIdSet || *initAttrs.ScopeId != uuidStr {
		t.Fatalf("expected Initialize to send scope_id=%q as string, got %#v", uuidStr, initAttrs)
	}

	// Now remove all four Optional+Computed clearable fields from config!
	plan3, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName: "widget", PriorState: apply2.NewState, Config: &cfgNoScope, ProposedNewState: &cfgNoScope,
	})
	if err != nil || len(plan3.Diagnostics) > 0 {
		t.Fatalf("PlanResourceChange(clear) failed: err=%v diags=%#v", err, plan3.Diagnostics)
	}
	apply3, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: "widget", PriorState: apply2.NewState, Config: &cfgNoScope, PlannedState: plan3.PlannedState,
	})
	if err != nil || len(apply3.Diagnostics) > 0 {
		t.Fatalf("ApplyResourceChange(clear) failed: err=%v diags=%#v", err, apply3.Diagnostics)
	}
	if len(api.Updates) != 3 {
		t.Fatalf("expected 3rd update call for clearing, got %d updates", len(api.Updates))
	}
	clearAttrs := api.Updates[2].Data.Attributes
	if !clearAttrs.ScopeIdSet || *clearAttrs.ScopeId != "" {
		t.Fatalf("expected ScopeId cleared to \"\", got %#v", clearAttrs)
	}
	if !clearAttrs.QuotaSet || *clearAttrs.Quota != 0 {
		t.Fatalf("expected Quota cleared to 0, got %#v", clearAttrs)
	}
	if !clearAttrs.LabelsSet || len(clearAttrs.Labels) != 0 {
		t.Fatalf("expected Labels cleared to {}, got %#v", clearAttrs)
	}
	if !clearAttrs.RulesSet || len(clearAttrs.Rules) != 0 {
		t.Fatalf("expected Rules cleared to [], got %#v", clearAttrs)
	}

	// 4. Subsequent PlanResourceChange with fields still unset must be a no-op (Plan == PriorState)!
	plan4, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
		TypeName: "widget", PriorState: apply3.NewState, Config: &cfgNoScope, ProposedNewState: &cfgNoScope,
	})
	if err != nil || len(plan4.Diagnostics) > 0 {
		t.Fatalf("PlanResourceChange(post-clear) failed: err=%v diags=%#v", err, plan4.Diagnostics)
	}
	priorVal, _ := apply3.NewState.Unmarshal(resType)
	plannedVal, _ := plan4.PlannedState.Unmarshal(resType)
	if !priorVal.Equal(plannedVal) {
		t.Fatalf("expected no-op plan after clearing, prior=%#v planned=%#v", priorVal, plannedVal)
	}
}
`
