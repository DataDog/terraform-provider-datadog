package emit

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/sdkbinding"
)

// Both writes use one PUT, with two parent IDs in the path and an optional
// record ID in the envelope. Resolve the parameters through the real binder.
func settingsResource() *model.Operation {
	op := incidentTypeResourceOperation(true)
	g := op.ResolvedGroup
	g.Create.Method, g.Create.OperationId = "PUT", "PutSettings"
	g.Update = g.Create
	g.Read.OperationId = "GetSettings"
	g.Delete.Method, g.Delete.OperationId = "POST", "ReleaseSettings"
	g.Delete.SuccessCodes = []string{"200", "201"}
	for _, role := range g.Operations() {
		role.Path = "/api/v2/projects/{project_id}/regions/{region_id}/settings"
		role.PathParams = []model.QueryParam{
			{Name: "project_id", Schema: formatted("string", "uuid")},
			{Name: "region_id", Schema: formatted("string", "uuid")},
		}
		role.QueryParams = []model.QueryParam{
			{Name: "creation_source", Schema: stringEnum("SettingsSource", "UI", "TF")},
		}
		_, err := sdkbinding.Bind(role, nil)
		Expect(err).NotTo(HaveOccurred())
	}
	for _, body := range []*model.Schema{op.RequestSchema, g.Read.ResponseSchema} {
		body.Properties["data"].Properties["id"] = formatted("string", "uuid")
		attrs := operationAttributes(body)
		attrs.Properties["rules"] = arrSchema(&model.Schema{
			Kind: model.SchemaKindObject, RefName: "Rule",
			Properties: map[string]*model.Schema{
				"token": prim("string", "Rule token."),
				"schedule": {
					Kind: model.SchemaKindObject, RefName: "Schedule",
					Properties: map[string]*model.Schema{"start": prim("string", "Start time.")},
				},
			},
		})
		attrs.Required = append(attrs.Required, "rules")
	}
	g.Read.ResponseSchema.Properties["data"].Required = []string{"id"}
	operationAttributes(g.Read.ResponseSchema).Properties["claimed"] = prim("boolean", "Managed by this client.")
	return op
}

func settingsOutput(op *model.Operation) (ResourceView, string) {
	GinkgoHelper()
	art, err := model.BuildArtifact(op)
	Expect(err).NotTo(HaveOccurred())
	view, err := BuildResourceView(art)
	Expect(err).NotTo(HaveOccurred())
	return view, string(mustRenderResource(view))
}

var _ = Describe("shared PUT resources", func() {
	It("imports the lookup parents and reads identity and ownership without planning a write", func() {
		view, out := settingsOutput(settingsResource())
		Expect(view.Import.Format).To(Equal("<project_id>:<region_id>"))
		Expect(view.CallerAssignedID).To(BeFalse())
		marker := attrByPath(schemaTree(view), "claimed")
		Expect(marker.Computed).To(BeTrue())
		Expect(marker.Optional || marker.Required).To(BeFalse())
		expectSource(out,
			`parts := strings.Split(request.ID, ":")`,
			`if len(parts) != 2 || parts[0] == "" || parts[1] == ""`,
			`path.Root("project_id"), parts[0]`, `path.Root("region_id"), parts[1]`,
			`r.Api.GetSettings(r.Auth, parsedProjectId, parsedRegionId)`,
			`state.ID = types.StringValue(id.String())`,
			`state.Claimed = types.BoolValue(*claimed)`,
		)
		Expect(out).NotTo(ContainSubstring("ModifyPlan"))
		Expect(out).NotTo(ContainSubstring(`path.Root("id"), parts`))
		Expect(out).NotTo(ContainSubstring(`SetClaimed(`))
		Expect(strings.Count(out, "r.Api.")).To(Equal(4))
	})

	It("sends the prior UUID on Update only, tags mutations only and rejects a pending POST action", func() {
		view, out := settingsOutput(settingsResource())
		Expect(view.Create.Envelope.IDExpr).To(BeEmpty())
		Expect(view.Update.Envelope.IDExpr).To(Equal("parsedBodyId"))
		Expect(strings.Count(out, "bodyData.SetId(")).To(Equal(1))
		Expect(strings.Count(out, "WithCreationSource(")).To(Equal(3))
		Expect(out).NotTo(ContainSubstring(`tfsdk:"creation_source"`))
		expectSource(out,
			`request.State.GetAttribute(ctx, path.Root("id"), &state.ID)`,
			`response.Diagnostics.AddError("Missing resource ID"`,
			`parsedBodyId, err := uuid.Parse(state.ID.ValueString())`, `bodyData.SetId(parsedBodyId)`,
			`*body, *datadogV2.NewPutSettingsOptionalParameters().WithCreationSource(datadogV2.SettingsSource("TF"))`,
			`r.Api.ReleaseSettings(r.Auth, parsedProjectId, parsedRegionId, *datadogV2.NewReleaseSettingsOptionalParameters().WithCreationSource(datadogV2.SettingsSource("TF")))`,
			`if httpResp == nil`, `httpResp.StatusCode != 200 && httpResp.StatusCode != 204`,
			`response.Diagnostics.AddError("Delete not confirmed"`,
		)
		Expect(strings.Count(out, "httpResp.StatusCode == 404")).To(Equal(2))
	})

	It("does not change a POST action with only a completed response", func() {
		op := settingsResource()
		op.ResolvedGroup.Delete.SuccessCodes = []string{"200"}
		_, out := settingsOutput(op)
		Expect(out).NotTo(ContainSubstring("Delete not confirmed"))
	})

	It("avoids positional carryover and preserves empty object lists on both sides", func() {
		view, out := settingsOutput(settingsResource())
		tree := schemaTree(view)
		Expect(attrByPath(tree, "token").PlanModifiers).To(BeEmpty())
		Expect(attrByPath(tree, "schedule").Computed).To(BeFalse())
		Expect(attrByPath(tree, "schedule").Optional).To(BeTrue())
		Expect(attrByPath(tree, "project_id").PlanModifiers).To(ContainElement("stringplanmodifier.RequiresReplace"))
		Expect(strings.Count(out, "rulesElements := make([]datadogV2.Rule, 0, len(state.Rules))")).To(Equal(2))
		expectSource(out, `state.Rules = make([]*`, `0, len(*rules))`)
		// A GET can omit a schedule that occupied this position before a
		// remote reorder. Only refresh should discard the old list.
		Expect(strings.Count(out, "state.Rules = nil")).To(Equal(1))
		Expect(out).To(MatchRegexp(`state\.Rules = nil\s+response\.Diagnostics\.Append\(r\.updateState`))
		Expect(strings.Index(out, "state.Rules = nil")).To(BeNumerically(">", strings.Index(out, "r.Api.GetSettings(")))
		Expect(strings.Index(out, "state.Rules = nil")).To(BeNumerically("<", strings.Index(out, "Resource) Update(")))
	})

	It("rebuilds unordered object sets inside an ordered replacement without correlating by index", func() {
		op := settingsResource()
		for _, body := range []*model.Schema{op.RequestSchema, op.ResolvedGroup.Read.ResponseSchema} {
			rule := operationAttributes(body).Properties["rules"].Items
			rule.Properties["weights"] = &model.Schema{
				Kind: model.SchemaKindArray, UniqueItems: true,
				Items: &model.Schema{
					Kind: model.SchemaKindObject, RefName: "Weight", Required: []string{"value"},
					Properties: map[string]*model.Schema{
						"key":   prim("string", "Key."),
						"value": prim("number", "Weight."),
					},
				},
			}
		}
		readWeights := operationAttributes(op.ResolvedGroup.Read.ResponseSchema).Properties["rules"].Items.Properties["weights"]
		readWeights.Items.Properties["id"] = formatted("string", "uuid")
		label := prim("string", "Label.")
		label.Sensitive = true
		readWeights.Items.Properties["details"] = &model.Schema{
			Kind: model.SchemaKindObject, RefName: "Details",
			Properties: map[string]*model.Schema{
				"name": prim("string", "Name."),
				"tags": arrSchema(prim("string", "Tag.")),
				"history": arrSchema(&model.Schema{
					Kind: model.SchemaKindObject, RefName: "Entry",
					Properties: map[string]*model.Schema{"label": label},
				}),
			},
		}
		view, out := settingsOutput(op)
		Expect(attrByPath(schemaTree(view), "rules").ListBlock).To(BeTrue())
		Expect(attrByPath(schemaTree(view), "weights").SetBlock).To(BeTrue())
		Expect(attrByPath(schemaTree(view), "key").PlanModifiers).To(BeEmpty())
		Expect(attrByPath(schemaTree(view), "details").Sensitive).To(BeTrue())
		expectSource(out,
			`"rules": schema.ListNestedAttribute{`,
			`"weights": schema.SetNestedAttribute{`,
			`planmodifiers.ReplacementSet()`,
			`"details": schema.ObjectAttribute{`,
			`AttributeTypes: map[string]attr.Type{`,
			`types.ListType{ElemType: types.StringType}`,
			`types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{`,
			`"label": types.StringType,`,
			`weightsElements := make([]datadogV2.Weight, 0, len(rulesItem.Weights))`,
			`weightsElement.SetValue(weightsItem.Value.ValueFloat64())`,
			`rulesModel.Weights = make([]*`, `0, len(*weights))`,
			`for _, weightsItem := range *weights`,
			`weightsModel.Id = types.StringValue(id.String())`,
		)
		Expect(out).NotTo(ContainSubstring("weightsExisting"))
		Expect(out).NotTo(ContainSubstring("weightsIndex"))
	})

	It("refuses to lose a request-only field when refreshing an unordered set", func() {
		op := settingsResource()
		for _, body := range []*model.Schema{op.RequestSchema, op.ResolvedGroup.Read.ResponseSchema} {
			operationAttributes(body).Properties["rules"].UniqueItems = true
		}
		delete(operationAttributes(op.ResolvedGroup.Read.ResponseSchema).Properties["rules"].Items.Properties, "token")
		_, err := model.BuildArtifact(op)
		Expect(err).To(MatchError(And(ContainSubstring("rules[].token"), ContainSubstring("request-only"))))
	})

	It("does not change optional list semantics, unrelated source enums or regular DELETE", func() {
		op := settingsResource()
		operationAttributes(op.RequestSchema).Required = []string{"name"}
		op.ResolvedGroup.Delete.Method = "DELETE"
		for _, role := range op.ResolvedGroup.Operations() {
			role.SDKBinding.Optional[0].Schema.Enum = []string{"UI"}
		}
		view, out := settingsOutput(op)
		Expect(view.Import.ParentsOnly).To(BeTrue())
		Expect(attrByPath(schemaTree(view), "token").PlanModifiers).To(ContainElement("stringplanmodifier.UseStateForUnknown"))
		Expect(attrByPath(schemaTree(view), "schedule").Computed).To(BeTrue())
		for _, fragment := range []string{"WithCreationSource(", "Delete not confirmed", "rulesElements := make(", "state.Rules = make("} {
			Expect(out).NotTo(ContainSubstring(fragment))
		}
	})

	It("treats a single terminal Create parent as an input without requiring a body ID", func() {
		op := settingsResource()
		delete(op.RequestSchema.Properties["data"].Properties, "id")
		for _, role := range op.ResolvedGroup.Operations() {
			role.Path = "/api/v2/settings/{project_id}"
			role.PathParams = role.PathParams[:1]
			role.QueryParams[0].Schema = prim("string", "Origin")
			_, err := sdkbinding.Bind(role, nil)
			Expect(err).NotTo(HaveOccurred())
		}
		view, out := settingsOutput(op)
		Expect(view.Import.Parts).To(Equal([]string{"project_id"}))
		expectSource(out, `path.Root("project_id"), parts[0]`)
		Expect(out).NotTo(ContainSubstring("WithCreationSource("))
		Expect(out).NotTo(ContainSubstring("bodyData.SetId("))
	})

	It("retains ID-based import when Read actually needs the resource ID", func() {
		view, out := settingsOutput(incidentTypeResourceOperation(true))
		Expect(view.Import.Parts).To(Equal([]string{"id"}))
		expectSource(out, `resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)`)
	})

	DescribeTable("rejects incompatible contracts", func(change func(*model.Operation), diagnostic string) {
		op := settingsResource()
		change(op)
		art, err := model.BuildArtifact(op)
		if err == nil {
			_, err = BuildResourceView(art)
		}
		Expect(err).To(MatchError(ContainSubstring(diagnostic)))
	},
		Entry("shared POST", func(op *model.Operation) { op.Method = "POST" }, "optional create data.id is unsupported"),
		Entry("different GET path", func(op *model.Operation) { op.ResolvedGroup.Read.Path += "/other" }, "optional create data.id is unsupported"),
		Entry("distinct writes", func(op *model.Operation) {
			update := *op
			update.OperationId = "UpdateSettings"
			op.ResolvedGroup.Update = &update
		}, "optional create data.id is unsupported"),
		Entry("missing identity", func(op *model.Operation) {
			delete(op.ResolvedGroup.Read.ResponseSchema.Properties["data"].Properties, "id")
		}, "Read response data.id"),
		Entry("optional response ID", func(op *model.Operation) { op.ResolvedGroup.Read.ResponseSchema.Properties["data"].Required = nil }, "Read response data.id"),
		Entry("default ID", func(op *model.Operation) { op.RequestSchema.Properties["data"].Properties["id"].HasDefault = true }, "remove its default"),
	)
})
