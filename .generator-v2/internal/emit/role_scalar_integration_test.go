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
	Revision   *int64
}

func (a *WidgetAttributes) GetRevisionOk() (*int64, bool)       { return a.Revision, a.Revision != nil }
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
	revision := int64(1)
	a.Stored = &WidgetAttributes{
		Revision: &revision,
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
	// Every Update bumps the server-side revision, as real APIs do.
	revision := int64(1)
	if a.Stored.Revision != nil {
		revision = *a.Stored.Revision + 1
	}
	a.Stored.Revision = &revision
	if attrs.Enabled != nil {
		a.Stored.Enabled = attrs.Enabled
	}
	if attrs.Priority != nil {
		a.Stored.Priority = attrs.Priority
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

	"github.com/google/uuid"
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
			"revision":    tftypes.Number,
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
			"revision":    tftypes.NewValue(tftypes.Number, nil),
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

	// proposedNew mirrors Terraform core's ProposedNewState for this flat
	// schema: a top-level Computed attribute left null in configuration keeps
	// its prior value; everything else comes from configuration. Feeding raw
	// configuration instead would hide a removal that only Optional+Computed
	// attributes see, since core never proposes those nulls.
	computed := map[string]bool{}
	for _, a := range schemaResp.ResourceSchemas["widget"].Block.Attributes {
		computed[a.Name] = a.Computed
	}
	nullState, _ := tfprotov6.NewDynamicValue(resType, tftypes.NewValue(resType, nil))
	attrsOf := func(dv *tfprotov6.DynamicValue) map[string]tftypes.Value {
		v, err := dv.Unmarshal(resType)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]tftypes.Value{}
		if !v.IsNull() {
			if err := v.As(&m); err != nil {
				t.Fatal(err)
			}
		}
		return m
	}
	proposedNew := func(prior *tfprotov6.DynamicValue, cfg tfprotov6.DynamicValue) tfprotov6.DynamicValue {
		priorAttrs, cfgAttrs := attrsOf(prior), attrsOf(&cfg)
		if len(priorAttrs) == 0 {
			return cfg
		}
		out := map[string]tftypes.Value{}
		for k, c := range cfgAttrs {
			if c.IsNull() && computed[k] {
				out[k] = priorAttrs[k]
			} else {
				out[k] = c
			}
		}
		dv, err := tfprotov6.NewDynamicValue(resType, tftypes.NewValue(resType, out))
		if err != nil {
			t.Fatal(err)
		}
		return dv
	}
	type applied struct {
		state   *tfprotov6.DynamicValue
		private []byte
	}
	// step plans and applies cfg against prior like core would, returning the
	// new state and private state plus whether the plan differed from prior.
	step := func(name string, prior applied, cfg tfprotov6.DynamicValue) (applied, bool) {
		priorState := prior.state
		if priorState == nil {
			priorState = &nullState
		}
		proposed := proposedNew(priorState, cfg)
		plan, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
			TypeName: "widget", PriorState: priorState, PriorPrivate: prior.private, Config: &cfg, ProposedNewState: &proposed,
		})
		if err != nil || len(plan.Diagnostics) > 0 {
			t.Fatalf("PlanResourceChange(%s) failed: err=%v diags=%#v", name, err, plan.Diagnostics)
		}
		priorVal, _ := priorState.Unmarshal(resType)
		plannedVal, _ := plan.PlannedState.Unmarshal(resType)
		if priorVal.Equal(plannedVal) {
			return prior, false // core skips ApplyResourceChange for a no-op plan
		}
		apply, err := server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
			TypeName: "widget", PriorState: priorState, Config: &cfg, PlannedState: plan.PlannedState, PlannedPrivate: plan.PlannedPrivate,
		})
		if err != nil || len(apply.Diagnostics) > 0 {
			t.Fatalf("ApplyResourceChange(%s) failed: err=%v diags=%#v", name, err, apply.Diagnostics)
		}
		// Terraform core's check: a value known in the plan must be the
		// value apply returns ("Provider produced inconsistent result after
		// apply").
		plannedAttrs, newAttrs := attrsOf(plan.PlannedState), attrsOf(apply.NewState)
		for k, planned := range plannedAttrs {
			if planned.IsFullyKnown() && !planned.Equal(newAttrs[k]) {
				t.Fatalf("ApplyResourceChange(%s): inconsistent result after apply for .%s: planned %s, got %s", name, k, planned, newAttrs[k])
			}
		}
		return applied{apply.NewState, apply.Private}, true
	}
	refresh := func(prior applied) applied {
		read, err := server.ReadResource(ctx, &tfprotov6.ReadResourceRequest{TypeName: "widget", CurrentState: prior.state, Private: prior.private})
		if err != nil || len(read.Diagnostics) > 0 {
			t.Fatalf("ReadResource failed: err=%v diags=%#v", err, read.Diagnostics)
		}
		return applied{read.NewState, read.Private}
	}

	// 2. Post-create init with enabled=false and no scope_id omits scope_id and clear values.
	cfgNoScope := makeRaw(map[string]tftypes.Value{"enabled": tftypes.NewValue(tftypes.Bool, false)})
	if _, changed := step("create", applied{}, cfgNoScope); !changed {
		t.Fatal("expected create plan to differ from null prior state")
	}
	if len(api.Updates) != 1 || api.Updates[0].Data.Attributes.ScopeIdSet {
		t.Fatalf("expected Initialize to omit scope_id and clear values, got %#v", api.Updates)
	}

	// 3. Create with scope_id, quota, labels, rules, then remove only them:
	// the plan must not be empty and Update must clear all four.
	uuidStr := "3f2504e0-4f89-11d3-9a0c-0305e82c3301"
	ruleType := resType.AttributeTypes["rules"].(tftypes.List).ElementType
	cfgFull := makeRaw(map[string]tftypes.Value{
		"enabled":  tftypes.NewValue(tftypes.Bool, false),
		"scope_id": tftypes.NewValue(tftypes.String, uuidStr),
		"quota":    tftypes.NewValue(tftypes.Number, 42),
		"labels":   tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{"env": tftypes.NewValue(tftypes.String, "prod")}),
		"rules":    tftypes.NewValue(tftypes.List{ElementType: ruleType}, []tftypes.Value{tftypes.NewValue(ruleType, map[string]tftypes.Value{"name": tftypes.NewValue(tftypes.String, "r1")})}),
	})
	full, _ := step("create full", applied{}, cfgFull)
	initAttrs := api.Updates[1].Data.Attributes
	if !initAttrs.ScopeIdSet || *initAttrs.ScopeId != uuidStr {
		t.Fatalf("expected Initialize to send scope_id=%q as string, got %#v", uuidStr, initAttrs)
	}
	if _, changed := step("unchanged", refresh(full), cfgFull); changed {
		t.Fatal("expected an empty plan for unchanged configuration")
	}

	cleared, changed := step("remove clearable only", refresh(full), cfgNoScope)
	if !changed {
		t.Fatal("removing only Optional+Computed clearable attributes produced an empty plan")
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

	// 4. With the fields still unset, the next plan is a no-op.
	if _, changed := step("post-clear", refresh(cleared), cfgNoScope); changed {
		t.Fatal("expected an empty plan after clearing")
	}

	// 5. A value the server populated, never configured, survives both a
	// remove-only plan and an unrelated update.
	created, _ := step("create unconfigured", applied{}, cfgNoScope)
	serverScope := uuid.MustParse(uuidStr)
	serverQuota := int64(5)
	api.Stored.ScopeId, api.Stored.Quota = &serverScope, &serverQuota
	populated := refresh(created)
	if _, changed := step("server populated", populated, cfgNoScope); changed {
		t.Fatal("expected an empty plan for server-populated values that were never configured")
	}
	updatesBefore := len(api.Updates)
	cfgHigh := makeRaw(map[string]tftypes.Value{
		"enabled":  tftypes.NewValue(tftypes.Bool, false),
		"priority": tftypes.NewValue(tftypes.String, "high"),
	})
	if _, changed := step("unrelated update", populated, cfgHigh); !changed {
		t.Fatal("expected the priority change to produce a plan")
	}
	if len(api.Updates) != updatesBefore+1 {
		t.Fatalf("expected one update for the priority change, got %d", len(api.Updates)-updatesBefore)
	}
	unrelated := api.Updates[len(api.Updates)-1].Data.Attributes
	if unrelated.ScopeIdSet && *unrelated.ScopeId == "" || unrelated.QuotaSet && *unrelated.Quota == 0 {
		t.Fatalf("unrelated update sent clear values for never-configured attributes: %#v", unrelated)
	}
	if api.Stored.ScopeId == nil || *api.Stored.ScopeId != serverScope || api.Stored.Quota == nil || *api.Stored.Quota != serverQuota {
		t.Fatalf("server-populated values were wiped: scope=%v quota=%v", api.Stored.ScopeId, api.Stored.Quota)
	}

	// 6. State without the private record (created by an older provider, or
	// imported) is never cleared: removal plans no change.
	// Undo step 5's priority change so removal is the only difference.
	low := stub.WIDGETPRIORITY_LOW
	api.Stored.Priority = &low
	legacy := refresh(full)
	legacy.private = nil
	api.Stored.ScopeId, api.Stored.Quota = &serverScope, &serverQuota
	if _, changed := step("legacy remove", legacy, cfgNoScope); changed {
		t.Fatal("expected no clear without the configured record")
	}
}
`
