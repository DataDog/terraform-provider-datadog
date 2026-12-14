package emit

import (
	"errors"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

func roleScalarWidgetOperation() *model.Operation {
	op := widgetResourceOperation()

	createAttrs := operationAttributes(op.ResolvedGroup.Create.RequestSchema)
	updateAttrs := operationAttributes(op.ResolvedGroup.Update.RequestSchema)
	readAttrs := operationAttributes(op.ResolvedGroup.Read.ResponseSchema)

	// Scope ID: format: uuid on Create and Read, plain string with clear "" on Update.
	createAttrs.Properties["scope_id"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "string", Format: "uuid", Description: "UUID scope.",
	}
	updateAttrs.Properties["scope_id"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "string", Description: "String scope; empty string clears.",
		ClearValue: &model.ClearValueSpec{Kind: model.ClearValueString, String: ""},
	}
	readAttrs.Properties["scope_id"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "string", Format: "uuid", Description: "UUID scope.",
	}

	// Update-only field triggers post-create initialization.
	updateAttrs.Properties["enabled"] = prim("boolean", "Whether enabled.")
	readAttrs.Properties["enabled"] = prim("boolean", "Whether enabled.")

	// Clearable integer, map, and object list on Update.
	createAttrs.Properties["quota"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "integer", Format: "int64", Description: "Quota.",
	}
	updateAttrs.Properties["quota"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "integer", Format: "int64", Description: "Quota; 0 clears.",
		ClearValue: &model.ClearValueSpec{Kind: model.ClearValueInt, Int: 0},
	}
	readAttrs.Properties["quota"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "integer", Format: "int64", Description: "Quota.",
	}

	createAttrs.Properties["labels"] = &model.Schema{Kind: model.SchemaKindMap, Items: prim("string", "Label.")}
	updateAttrs.Properties["labels"] = &model.Schema{
		Kind: model.SchemaKindMap, Items: prim("string", "Label."), Description: "Labels; {} clears.",
		ClearValue: &model.ClearValueSpec{Kind: model.ClearValueEmptyMap},
	}
	readAttrs.Properties["labels"] = &model.Schema{Kind: model.SchemaKindMap, Items: prim("string", "Label.")}

	ruleElem := &model.Schema{
		Kind: model.SchemaKindObject, RefName: "WidgetRule",
		Properties: map[string]*model.Schema{"name": prim("string", "Rule name.")},
		Required:   []string{"name"},
	}
	createAttrs.Properties["rules"] = &model.Schema{Kind: model.SchemaKindArray, Items: ruleElem}
	updateAttrs.Properties["rules"] = &model.Schema{
		Kind: model.SchemaKindArray, Items: ruleElem,
		ClearValue: &model.ClearValueSpec{Kind: model.ClearValueEmptyArray},
	}
	readAttrs.Properties["rules"] = &model.Schema{Kind: model.SchemaKindArray, Items: ruleElem}

	// Response-only revision the server bumps on every Update: Computed with
	// no plan modifier, so a clear-only plan must mark it unknown.
	readAttrs.Properties["revision"] = &model.Schema{
		Kind: model.SchemaKindPrimitive, Type: "integer", Format: "int64", Description: "Revision.",
	}

	return op
}

var _ = Describe("BuildResourceView per-operation scalar conversion and clear values", func() {
	It("uses each operation's own scalar format, validates UUIDs, and emits Update-only clear values", func() {
		art, err := model.BuildArtifact(roleScalarWidgetOperation())
		Expect(err).NotTo(HaveOccurred())

		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		Expect(view.UsesCustomValidators).To(BeTrue())
		Expect(view.UsesCustomPlanModifiers).To(BeTrue())
		Expect(view.Update.HasClearValues).To(BeTrue())
		Expect(view.Initialize).NotTo(BeNil())
		Expect(view.Initialize.Call.HasClearValues).To(BeFalse())

		scopeAttr := attrByPath(schemaTree(view), "scope_id")
		Expect(scopeAttr.TFType).To(Equal("schema.StringAttribute"))
		Expect(scopeAttr.Validators).To(ContainElement("validators.CanonicalUUIDValidator()"))
		Expect(scopeAttr.Description).To(HaveSuffix(clearableRemovalNote))
		Expect(scopeAttr.PlanModifiers).To(ContainElement("planmodifiers.ClearableString"))
		Expect(scopeAttr.PlanModifiers).NotTo(ContainElement("stringplanmodifier.UseStateForUnknown"))

		source := string(mustRenderResource(view))
		updateStart := strings.Index(source, "func (r *datadogWidgetResource) Update(")
		Expect(updateStart).To(BeNumerically(">", 0))
		updateBody := source[updateStart:]

		// Create parses scope_id as UUID.
		Expect(source).To(ContainSubstring(`scopeIdParsed, err := uuid.Parse(state.ScopeId.ValueString())`))
		Expect(source).To(ContainSubstring(`bodyAttributes.SetScopeId(scopeIdParsed)`))

		// Update and post-create initialization pass scope_id as string without uuid.Parse.
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetScopeId(state.ScopeId.ValueString())`))

		// Every clearable field here is Optional+Computed, so its clear is
		// gated on the private-state record that configuration set it.
		Expect(view.ClearTrackedAttributes).To(Equal([]string{"labels", "quota", "rules", "scope_id"}))
		createBody := source[strings.Index(source, "func (r *datadogWidgetResource) Create("):strings.Index(source, "func (r *datadogWidgetResource) Read(")]
		updateOnly := updateBody[:strings.Index(updateBody, "func (r *datadogWidgetResource) Delete(")]
		record := `planmodifiers.SetClearableConfigured(ctx, response.Private, request.Config, "labels", "quota", "rules", "scope_id")`
		Expect(createBody).To(ContainSubstring(record))
		Expect(updateOnly).To(ContainSubstring(record))
		// Update reads the record before overwriting it (request and response
		// share one private-state value).
		readAt := strings.Index(updateOnly, `planmodifiers.ClearableConfigured(ctx, request.Private)`)
		Expect(readAt).To(BeNumerically(">", 0))
		Expect(readAt).To(BeNumerically("<", strings.Index(updateOnly, record)))
		Expect(createBody).NotTo(ContainSubstring(`clearConfigured[`))

		// A resource-level ModifyPlan marks Computed values (revision) unknown
		// for a clear-only plan, which the Framework skips on its own.
		Expect(source).To(ContainSubstring(`_ resource.ResourceWithModifyPlan  = &datadogWidgetResource{}`))
		Expect(source).To(ContainSubstring(`planmodifiers.MarkComputedUnknownOnClear(ctx, request, response, "labels", "quota", "rules", "scope_id")`))
		Expect(attrByPath(schemaTree(view), "revision").PlanModifiers).To(BeEmpty())

		// Update decodes prior state and emits clear branches for removed fields.
		Expect(updateBody).To(ContainSubstring(`var prior resourceDatadogWidget_Model`))
		Expect(updateBody).To(ContainSubstring(`} else if clearConfigured["scope_id"] && !prior.ScopeId.IsNull() && !prior.ScopeId.IsUnknown() {`))
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetScopeId("")`))
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetQuota(0)`))
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetLabels(map[string]string{})`))
		Expect(updateBody).To(ContainSubstring(`} else if clearConfigured["rules"] && prior.Rules != nil {`))
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetRules([]datadogV2.WidgetRule{})`))
	})

	It("fails the artifact instead of dropping an unusable clear value", func() {
		for _, tc := range []struct {
			name, path string
			mutate     func(update *model.Schema)
			reason     string
			// everyRole applies mutate to Create and Read too, for a change
			// (like a format) the roles must agree on to merge.
			everyRole bool
		}{
			{
				name: "invalid marker", path: "scope_id",
				mutate: func(update *model.Schema) {
					update.Properties["scope_id"].ClearValue = &model.ClearValueSpec{
						Kind: model.ClearValueInvalid, Invalid: "x-terraform-clear-value null is not supported",
					}
				},
				reason: "x-terraform-clear-value null is not supported",
			},
			{
				name: "empty object on a list", path: "rules",
				mutate: func(update *model.Schema) {
					update.Properties["rules"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueEmptyMap}
				},
				reason: "x-terraform-clear-value empty_map cannot be sent for a schema.ListNestedAttribute attribute",
			},
			{
				name: "empty array on a map", path: "labels",
				mutate: func(update *model.Schema) {
					update.Properties["labels"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueEmptyArray}
				},
				reason: "x-terraform-clear-value empty_array cannot be sent for a schema.MapAttribute attribute",
			},
			{
				name: "empty string on an Update uuid", path: "scope_id",
				mutate: func(update *model.Schema) { update.Properties["scope_id"].Format = "uuid" },
				reason: `x-terraform-clear-value string cannot be sent for a schema.StringAttribute attribute whose Update request format is "uuid"`,
			},
			{
				name: "string on an integer", path: "quota",
				mutate: func(update *model.Schema) {
					update.Properties["quota"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueString}
				},
				reason: "x-terraform-clear-value string cannot be sent for a schema.Int64Attribute attribute",
			},
			{
				name: "fraction on an integer", path: "quota",
				mutate: func(update *model.Schema) {
					update.Properties["quota"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueFloat, Float: 0.5}
				},
				reason: "x-terraform-clear-value float cannot be sent for a schema.Int64Attribute attribute",
			},
			{
				name: "bool on a string", path: "scope_id",
				mutate: func(update *model.Schema) {
					update.Properties["scope_id"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueBool}
				},
				reason: "x-terraform-clear-value bool cannot be sent for a schema.StringAttribute attribute",
			},
			{
				name: "int32 overflow", path: "quota",
				mutate: func(update *model.Schema) {
					update.Properties["quota"].Format = "int32"
					update.Properties["quota"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueInt, Int: 1 << 40}
				},
				reason:    "x-terraform-clear-value int cannot be sent for a schema.Int64Attribute attribute: 1099511627776 overflows its int32 Update request format",
				everyRole: true,
			},
		} {
			op := roleScalarWidgetOperation()
			tc.mutate(operationAttributes(op.ResolvedGroup.Update.RequestSchema))
			if tc.everyRole {
				tc.mutate(operationAttributes(op.ResolvedGroup.Create.RequestSchema))
				tc.mutate(operationAttributes(op.ResolvedGroup.Read.ResponseSchema))
			}
			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred(), tc.name)
			_, err = BuildResourceView(art)
			var unsupported *UnsupportedEmitError
			Expect(errors.As(err, &unsupported)).To(BeTrue(), tc.name)
			Expect(unsupported.Nodes).To(ContainElement(SatisfyAll(
				HaveField("Path", HaveSuffix(tc.path)),
				HaveField("Reason", tc.reason),
			)), tc.name)
		}
	})

	It("rejects a clear value on an object attribute instead of emitting an undefined plan modifier", func() {
		op := roleScalarWidgetOperation()
		settings := func() *model.Schema {
			return &model.Schema{
				Kind: model.SchemaKindObject, RefName: "WidgetSettings",
				Properties: map[string]*model.Schema{"mode": prim("string", "Mode.")},
			}
		}
		operationAttributes(op.ResolvedGroup.Create.RequestSchema).Properties["settings"] = settings()
		update := settings()
		update.ClearValue = &model.ClearValueSpec{Kind: model.ClearValueEmptyMap}
		operationAttributes(op.ResolvedGroup.Update.RequestSchema).Properties["settings"] = update
		operationAttributes(op.ResolvedGroup.Read.ResponseSchema).Properties["settings"] = settings()

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		_, err = BuildResourceView(art)
		var unsupported *UnsupportedEmitError
		Expect(errors.As(err, &unsupported)).To(BeTrue())
		Expect(unsupported.Nodes).To(ContainElement(SatisfyAll(
			HaveField("Path", HaveSuffix("settings")),
			HaveField("Reason", MatchRegexp(`^x-terraform-clear-value is not supported on a schema\.SingleNested(Attribute|Block) attribute$`)),
		)))
	})

	It("renders float, whole-number and bool clear values for their Update setters", func() {
		op := roleScalarWidgetOperation()
		for _, body := range []*model.Schema{
			op.ResolvedGroup.Create.RequestSchema,
			op.ResolvedGroup.Update.RequestSchema,
			op.ResolvedGroup.Read.ResponseSchema,
		} {
			attrs := operationAttributes(body)
			attrs.Properties["ratio"] = &model.Schema{Kind: model.SchemaKindPrimitive, Type: "number", Format: "float", Description: "Ratio."}
			attrs.Properties["weight"] = &model.Schema{Kind: model.SchemaKindPrimitive, Type: "number", Format: "double", Description: "Weight."}
			attrs.Properties["paused"] = prim("boolean", "Paused.")
		}
		update := operationAttributes(op.ResolvedGroup.Update.RequestSchema)
		update.Properties["ratio"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueInt, Int: 0}
		update.Properties["weight"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueFloat, Float: 0.5}
		update.Properties["paused"].ClearValue = &model.ClearValueSpec{Kind: model.ClearValueBool, Bool: false}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())
		source := string(mustRenderResource(view))
		updateBody := source[strings.Index(source, "func (r *datadogWidgetResource) Update("):]
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetRatio(float32(0))`))
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetWeight(0.5)`))
		Expect(updateBody).To(ContainSubstring(`bodyAttributes.SetPaused(false)`))
		Expect(attrByPath(schemaTree(view), "paused").PlanModifiers).To(ContainElement("planmodifiers.ClearableBool"))
	})

	It("does not gate an Optional-only clear on the configured record", func() {
		op := roleScalarWidgetOperation()
		// quota absent from the Read response makes it Optional, not Computed:
		// a value in state can then only have come from configuration.
		delete(operationAttributes(op.ResolvedGroup.Read.ResponseSchema).Properties, "quota")
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		Expect(attrByPath(schemaTree(view), "quota").PlanModifiers).To(BeEmpty())
		Expect(attrByPath(schemaTree(view), "quota").Description).NotTo(ContainSubstring(clearableRemovalNote))
		Expect(view.ClearTrackedAttributes).To(Equal([]string{"labels", "rules", "scope_id"}))
		source := string(mustRenderResource(view))
		Expect(source).To(ContainSubstring(`planmodifiers.MarkComputedUnknownOnClear(ctx, request, response, "labels", "rules", "scope_id")`))
		Expect(source).To(ContainSubstring(`} else if !prior.Quota.IsNull() && !prior.Quota.IsUnknown() {`))
		Expect(source).To(ContainSubstring(`} else if clearConfigured["scope_id"] && `))
	})
})
