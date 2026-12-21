package emit

import (
	"errors"
	"go/ast"
	"go/format"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/parser"
)

var _ = Describe("BuildResourceView", func() {
	It("renders typed scalar defaults and deterministic resource imports", func() {
		op := incidentTypeResourceOperation(true)
		createAttrs := op.ResolvedGroup.Create.RequestSchema.Properties["data"].Properties["attributes"]
		updateAttrs := op.ResolvedGroup.Update.RequestSchema.Properties["data"].Properties["attributes"]
		readAttrs := op.ResolvedGroup.Read.ResponseSchema.Properties["data"].Properties["attributes"]
		cases := []struct {
			field, oapiType, pkg, literal, setter string
			value                                 *model.ScalarDefault
		}{
			{"default_string", "string", "stringdefault", `stringdefault.StaticString("incident")`,
				"SetDefaultString", model.NewStringDefault("incident")},
			{"default_bool", "boolean", "booldefault", "booldefault.StaticBool(false)",
				"SetDefaultBool", model.NewBoolDefault(false)},
			{"default_integer", "integer", "int64default", "int64default.StaticInt64(0)",
				"SetDefaultInteger", model.NewInt64Default(0)},
			{"default_number", "number", "float64default", "float64default.StaticFloat64(0)",
				"SetDefaultNumber", model.NewFloat64Default(0)},
		}
		for _, tc := range cases {
			for _, target := range []*model.Schema{createAttrs, updateAttrs} {
				field := prim(tc.oapiType, "A defaulted value.")
				field.HasDefault = true
				field.Default = model.SchemaDefault{Value: tc.value}
				target.Properties[tc.field] = field
			}
			readAttrs.Properties[tc.field] = prim(tc.oapiType, "A defaulted value.")
			createAttrs.Required = append(createAttrs.Required, tc.field)
		}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())
		source := string(mustRenderResource(view))

		for _, tc := range cases {
			Expect(source).To(ContainSubstring(tc.literal))
			Expect(strings.Count(source, `resource/schema/`+tc.pkg+`"`)).To(Equal(1), tc.pkg)
			Expect(strings.Count(source, tc.setter+"(")).To(Equal(2), tc.setter)
		}
	})

	It("fails rather than rendering an empty schema when the merge has not run", func() {
		op := incidentTypeResourceOperation(true)
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		art.Schema = nil

		_, err = BuildResourceView(art)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("has no schema"))
	})

	It("resolves the CRUD lifecycle, schema and request fields for a resource with an Update role", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(true))
		Expect(err).NotTo(HaveOccurred())

		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		Expect(view.TypeName).To(Equal("incident_type"))
		Expect(view.GoName).To(Equal("datadogIncidentType"))
		Expect(view.SDKPackage).To(Equal("datadogV2"))
		Expect(view.APIStruct).To(Equal("IncidentsApi"))
		Expect(view.UpdateUnsupported).To(BeFalse())

		Expect(view.Create).To(Equal(CRUDCallView{
			Method: "CreateIncidentType", GoRequestType: "IncidentTypeCreateRequest", GoResponseType: "IncidentTypeResponse",
			Envelope: &RequestEnvelopeView{
				SDKPackage: "datadogV2", Fields: view.Create.Envelope.Fields,
				DataVar: "bodyData", DataType: "IncidentTypeCreateData",
				TypeExpr:       `datadogV2.IncidentTypeType("incident_types")`,
				AttributesType: "IncidentTypeAttributes",
			},
			NormalizeUnknowns: []UnknownNormalizationView{
				{Kind: "value", Expr: "state.Description", NullExpr: "types.StringNull()"},
				{Kind: "value", Expr: "state.LastSeen", NullExpr: "types.StringNull()"},
				{Kind: "value", Expr: "state.ResolutionPlaybook", NullExpr: "types.StringNull()"},
			},
		}))
		Expect(view.Read).To(Equal(CRUDCallView{
			Method: "GetIncidentType", GoResponseType: "IncidentTypeResponse",
			Arguments: []SDKArgumentView{{Expression: "state.ID.ValueString()", TFName: "id", GoType: "string"}},
		}))
		By("Update builds its own envelope: a PATCH's data and attributes components are distinct types from Create's")
		Expect(view.Update).To(Equal(CRUDCallView{
			Method: "UpdateIncidentType", GoRequestType: "IncidentTypeUpdateRequest", GoResponseType: "IncidentTypeResponse",
			Arguments: []SDKArgumentView{{Expression: "state.ID.ValueString()", TFName: "id", GoType: "string"}},
			Envelope: &RequestEnvelopeView{
				SDKPackage: "datadogV2", Fields: view.Update.Envelope.Fields,
				DataVar: "bodyData", DataType: "IncidentTypeUpdateData",
				TypeExpr:       `datadogV2.IncidentTypeType("incident_types")`,
				IDExpr:         "state.ID.ValueString()",
				AttributesType: "IncidentTypeUpdateAttributes",
			},
			NormalizeUnknowns: []UnknownNormalizationView{
				{Kind: "value", Expr: "state.Description", NullExpr: "types.StringNull()"},
				{Kind: "value", Expr: "state.LastSeen", NullExpr: "types.StringNull()"},
				{Kind: "value", Expr: "state.ResolutionPlaybook", NullExpr: "types.StringNull()"},
			},
		}))
		Expect(view.Delete).To(Equal(CRUDCallView{
			Method:    "DeleteIncidentType",
			Arguments: []SDKArgumentView{{Expression: "state.ID.ValueString()", TFName: "id", GoType: "string"}},
		}))

		By("required in Create, present in Update and the response -> Required, request-settable")
		Expect(attrByPath(schemaTree(view), "name")).To(Equal(AttrView{
			TFName: "name", TFType: "schema.StringAttribute", ValueType: "types.StringType", Description: "Name of the incident type.", Required: true,
		}))

		By("optional, present in the response -> Optional+Computed with UseStateForUnknown")
		Expect(attrByPath(schemaTree(view), "description")).To(Equal(AttrView{
			TFName: "description", TFType: "schema.StringAttribute", ValueType: "types.StringType", Description: "Description of the incident type.",
			Optional: true, Computed: true,
			PlanModifiers: []string{"stringplanmodifier.UseStateForUnknown"}, PlanModifierType: "String",
		}))

		By("Create-only, absent from the response -> Optional with replacement on change")
		Expect(attrByPath(schemaTree(view), "internal_note")).To(Equal(AttrView{
			TFName: "internal_note", TFType: "schema.StringAttribute", ValueType: "types.StringType", Description: "Internal note.", Optional: true,
			PlanModifiers: []string{"stringplanmodifier.RequiresReplace"}, PlanModifierType: "String",
		}))

		By("response-only -> Computed only, not request-settable")
		Expect(attrByPath(schemaTree(view), "last_seen")).To(Equal(AttrView{
			TFName: "last_seen", TFType: "schema.StringAttribute", ValueType: "types.StringType", Description: "Last time this incident type was seen.", Computed: true,
		}))

		const attrsTarget = "bodyAttributes"
		Expect(view.Create.Envelope.Fields).To(ConsistOf(
			RequestFieldView{GoField: "Name", Target: attrsTarget, ValueExpr: "state.Name.ValueString()", Required: true},
			RequestFieldView{
				GoField: "Description", Target: attrsTarget, ValueExpr: "state.Description.ValueString()",
				NullCheck: "!state.Description.IsNull() && !state.Description.IsUnknown()",
			},
			RequestFieldView{
				GoField: "InternalNote", Target: attrsTarget, ValueExpr: "state.InternalNote.ValueString()",
				NullCheck: "!state.InternalNote.IsNull() && !state.InternalNote.IsUnknown()",
			},
			RequestFieldView{
				GoField: "ResolutionPlaybook", Target: attrsTarget, ValueExpr: "state.ResolutionPlaybook.ValueString()",
				NullCheck: "!state.ResolutionPlaybook.IsNull() && !state.ResolutionPlaybook.IsUnknown()",
			},
		))

		By("the Update body sets only what it declares: internal_note is Create-only, and IncidentTypeUpdateAttributes has no SetInternalNote to call (T134)")
		By("while resolution_playbook, which both bodies declare under a camelCase property name, is matched across the snake_case attribute tree and kept")
		Expect(view.Update.Envelope.Fields).To(ConsistOf(
			RequestFieldView{GoField: "Name", Target: attrsTarget, ValueExpr: "state.Name.ValueString()", Required: true},
			RequestFieldView{
				GoField: "Description", Target: attrsTarget, ValueExpr: "state.Description.ValueString()",
				NullCheck: "!state.Description.IsNull() && !state.Description.IsUnknown()",
			},
			RequestFieldView{
				GoField: "ResolutionPlaybook", Target: attrsTarget, ValueExpr: "state.ResolutionPlaybook.ValueString()",
				NullCheck: "!state.ResolutionPlaybook.IsNull() && !state.ResolutionPlaybook.IsUnknown()",
			},
		))
		By("dropping it from the request is not a diagnostic — a create-only field is the ordinary shape of a PATCH body")
		Expect(view.Dropped).NotTo(ContainElement(HaveField("Message", ContainSubstring("internal_note"))))

		Expect(view.State.ParamType).To(Equal("*datadogV2.IncidentTypeResponse"))
		Expect(view.StateResponseExpr).To(Equal("&resp"))
		By("the write-only field never gets a response assignment — its accessor does not exist on the response type")
		for _, a := range view.State.Assignments {
			Expect(a.LHS).NotTo(Equal("state.InternalNote"))
		}
		Expect(view.State.Assignments).To(ContainElement(HaveField("LHS", "state.LastSeen")))
	})

	It("sends the JSON:API type discriminator explicitly when the spec determines it", func() {
		op := incidentTypeResourceOperation(true)
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		By("both roles convert the value through the type property's own component")
		Expect(view.Create.Envelope.TypeExpr).To(Equal(`datadogV2.IncidentTypeType("incident_types")`))
		Expect(view.Update.Envelope.TypeExpr).To(Equal(`datadogV2.IncidentTypeType("incident_types")`))

		src, err := RenderResource(view)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(src)).To(ContainSubstring(`bodyData.SetType(datadogV2.IncidentTypeType("incident_types"))`))
	})

	It("leaves the discriminator to the SDK when the value is ambiguous but defaulted", func() {
		By("a two-member enum does not say which value a request carries, so only a spec default can settle it")
		op := incidentTypeResourceOperation(true)
		for _, role := range []*model.Operation{op.ResolvedGroup.Create, op.ResolvedGroup.Update} {
			typeProperty := role.RequestSchema.Properties["data"].Properties["type"]
			typeProperty.Enum = []string{"incident_types", "incident_type"}
			typeProperty.HasDefault = true
		}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())
		Expect(view.Create.Envelope.TypeExpr).To(BeEmpty())
		Expect(string(mustRenderResource(view))).NotTo(ContainSubstring("bodyData.SetType("))
	})

	DescribeTable("fails the artifact when neither the spec nor the SDK determines the discriminator",
		func(mutate func(*model.Schema), wantMessage string) {
			op := incidentTypeResourceOperation(true)
			mutate(op.ResolvedGroup.Create.RequestSchema.Properties["data"].Properties["type"])

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())

			_, err = BuildResourceView(art)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(wantMessage))
		},
		Entry("several allowed values and no default",
			func(s *model.Schema) { s.Enum = []string{"incident_types", "incident_type"} },
			`allows "incident_types" or "incident_type" and declares no default, so the spec does not say which value a request carries`),
		Entry("no allowed values and no default",
			func(s *model.Schema) { s.Enum = nil },
			"constrains no values and declares no default"),
		Entry("an inline type property has no component name to convert through",
			func(s *model.Schema) { s.RefName = "" },
			`the property is inline, so it has no SDK component name to convert the value through`),
		Entry("a default the SDK skips because the property is readOnly",
			func(s *model.Schema) { s.Enum = nil; s.HasDefault = true; s.ReadOnly = true },
			"constrains no values and declares no default"),
	)

	DescribeTable("resolves the update body's data.id from its own type, not the path parameter's",
		func(pathGoType, pathFormat, bodyFormat string, wantExpr string, wantRendered, wantAbsent []string) {
			op := incidentTypeResourceOperation(true)
			for _, role := range []*model.Operation{op.ResolvedGroup.Read, op.ResolvedGroup.Update, op.ResolvedGroup.Delete} {
				role.SDKBinding.Required[0].GoType = pathGoType
				schema := prim("string", "The incident type ID.")
				if pathGoType == "int64" {
					schema = prim("integer", "The incident type ID.")
				}
				schema.Format = pathFormat
				role.SDKBinding.Required[0].Schema = schema
			}
			bodyID := op.ResolvedGroup.Update.RequestSchema.Properties["data"].Properties["id"]
			bodyID.Format = bodyFormat

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			view, err := BuildResourceView(art)
			Expect(err).NotTo(HaveOccurred())

			Expect(view.Update.Envelope.IDExpr).To(Equal(wantExpr))
			Expect(view.Update.Envelope.DataVar).To(Equal("bodyData"))

			src := string(mustRenderResource(view))
			for _, want := range wantRendered {
				Expect(src).To(ContainSubstring(want))
			}
			for _, absent := range wantAbsent {
				Expect(src).NotTo(ContainSubstring(absent))
			}
		},
		Entry("both plain strings: the attribute is sent verbatim",
			"string", "", "", "state.ID.ValueString()",
			[]string{"bodyData.SetId(state.ID.ValueString())"},
			[]string{"parsedBodyId"}),
		Entry("both uuid: the path argument's local is reused, so the string is parsed once",
			"uuid.UUID", "uuid", "uuid", "parsedId",
			[]string{"parsedId, err := uuid.Parse(state.ID.ValueString())", "bodyData.SetId(parsedId)"},
			[]string{"parsedBodyId"}),
		Entry("int64 path, string body: the path local is the wrong type, so the attribute is used",
			"int64", "", "", "state.ID.ValueString()",
			[]string{"parsedId, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)", "bodyData.SetId(state.ID.ValueString())"},
			[]string{"bodyData.SetId(parsedId)"}),
		Entry("string path, uuid body: the body parses independently, under its own name",
			"string", "", "uuid", "parsedBodyId",
			[]string{"parsedBodyId, err := uuid.Parse(state.ID.ValueString())", "bodyData.SetId(parsedBodyId)"},
			[]string{"parsedId,"}),
	)

	It("calls no setter when the update body declares no id", func() {
		By("the SDK generates SetId only for a declared property, so calling it would not compile")
		op := incidentTypeResourceOperation(true)
		delete(op.ResolvedGroup.Update.RequestSchema.Properties["data"].Properties, "id")

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		Expect(view.Update.Envelope.IDExpr).To(BeEmpty())
		Expect(string(mustRenderResource(view))).NotTo(ContainSubstring("SetId("))
	})

	Context("a sub-resource whose path names a parent", func() {
		// The team_id shape: every lifecycle call takes it, no body carries it.
		subResource := func() *model.Operation {
			op := incidentTypeResourceOperation(true)
			parent := model.SDKArgument{
				Name: "team_id", GoName: "teamId", GoType: "string", Location: "path",
				Description: "The team's identifier.", Schema: prim("string", "The team's identifier."),
			}
			for _, role := range []*model.Operation{
				op.ResolvedGroup.Create, op.ResolvedGroup.Read,
				op.ResolvedGroup.Update, op.ResolvedGroup.Delete,
			} {
				role.Path = "/api/v2/team/{team_id}/incident-types"
				var existing []model.SDKArgument
				if role.SDKBinding != nil {
					existing = role.SDKBinding.Required
				}
				// A collection POST names only the parent; the other three also
				// name the record.
				if role.Method != "POST" {
					role.Path += "/{incident_type_id}"
				}
				role.SDKBinding = &model.SDKOperationBinding{
					Required: append([]model.SDKArgument{parent}, existing...),
				}
			}
			return op
		}

		It("surfaces the parent as a required force-new attribute the calls can read", func() {
			art, err := model.BuildArtifact(subResource())
			Expect(err).NotTo(HaveOccurred())
			view, err := BuildResourceView(art)
			Expect(err).NotTo(HaveOccurred())

			By("re-parenting a child is a replace, not an update")
			Expect(attrByPath(schemaTree(view), "team_id")).To(Equal(AttrView{
				TFName: "team_id", TFType: "schema.StringAttribute",
				Description: "The team's identifier.", Required: true,
				PlanModifiers: []string{"stringplanmodifier.RequiresReplace"}, PlanModifierType: "String",
			}))

			By("the model declares the field every lifecycle call reads")
			Expect(view.Models[0].Fields).To(ContainElement(
				ModelFieldView{GoField: "TeamId", GoType: "types.String", TFName: "team_id", Comment: "SDK call parameters"}))

			By("and it stays out of the body: no setter exists for it, and no getter reads it back")
			for _, field := range view.Create.Envelope.Fields {
				Expect(field.GoField).NotTo(Equal("TeamId"))
			}
			for _, assignment := range view.State.Assignments {
				Expect(assignment.LHS).NotTo(Equal("state.TeamId"))
			}
		})

		It("splits a composite id on import", func() {
			art, err := model.BuildArtifact(subResource())
			Expect(err).NotTo(HaveOccurred())
			view, err := BuildResourceView(art)
			Expect(err).NotTo(HaveOccurred())

			Expect(view.Import.Parts).To(Equal([]string{"team_id", "id"}))
			Expect(view.Import.Format).To(Equal("<team_id>:<id>"))
			src := string(mustRenderResource(view))
			Expect(src).To(ContainSubstring(`parts := strings.SplitN(request.ID, ":", 2)`))
			Expect(src).To(ContainSubstring(`expected "<team_id>:<id>"`))
			Expect(src).To(ContainSubstring(`path.Root("team_id"), parts[0]`))
			Expect(src).To(ContainSubstring(`path.Root("id"), parts[1]`))
			By("passthrough is only right for a resource whose whole identity is id")
			Expect(src).NotTo(ContainSubstring("ImportStatePassthroughID"))
		})

		It("drops a body attribute the parent path parameter already claims", func() {
			By("team/{team_id}/links takes team_id in the path and echoes it back readOnly; only the path copy is an input")
			op := subResource()
			for _, role := range []*model.Operation{op.ResolvedGroup.Create, op.ResolvedGroup.Read, op.ResolvedGroup.Update} {
				if role.RequestSchema != nil {
					role.RequestSchema.Properties["data"].Properties["attributes"].
						Properties["team_id"] = prim("string", "ID of the team.")
				}
				if role.ResponseSchema != nil {
					role.ResponseSchema.Properties["data"].Properties["attributes"].
						Properties["team_id"] = prim("string", "ID of the team.")
				}
			}

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			view, err := BuildResourceView(art)
			Expect(err).NotTo(HaveOccurred())

			By("exactly one team_id survives, and it is the required path parameter")
			var teamIDFields int
			for _, field := range view.Models[0].Fields {
				if field.TFName == "team_id" {
					teamIDFields++
				}
			}
			Expect(teamIDFields).To(Equal(1))
			Expect(attrByPath(schemaTree(view), "team_id").Required).To(BeTrue())
			By("named at its real schema location, like every other reserved-name drop")
			Expect(view.Dropped).To(ContainElement(HaveField("Message",
				ContainSubstring(`dropped "resource.data.attributes.team_id": the same name is a path parameter`))))
		})

		It("fails when the roles disagree about the parent's type", func() {
			op := subResource()
			op.ResolvedGroup.Delete.SDKBinding.Required[0].Schema = prim("integer", "The team's identifier.")

			_, err := model.BuildArtifact(op)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("conflicting Terraform types"))
		})
	})

	It("uses id passthrough when the resource has no parent path parameter", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(true))
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		Expect(view.Import.Parts).To(Equal([]string{"id"}))
		Expect(view.Import.Composite()).To(BeFalse())
		src := string(mustRenderResource(view))
		Expect(src).To(ContainSubstring("resource.ImportStatePassthroughID(ctx, path.Root(\"id\"), request, response)"))
		Expect(src).NotTo(ContainSubstring(`"strings"`))
	})

	It("fails the artifact when a request envelope level names no SDK component", func() {
		By("an inline data member leaves nothing to construct, and so nothing to set the JSON:API type discriminator on")
		op := incidentTypeResourceOperation(true)
		op.ResolvedGroup.Create.RequestSchema.Properties["data"].RefName = ""

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		_, err = BuildResourceView(art)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(`Create request body for resource "incident_type" leaves its JSON:API "data" member inline`))

		By("and an inline attributes member, when the body has attributes to set")
		op = incidentTypeResourceOperation(true)
		op.ResolvedGroup.Update.RequestSchema.Properties["data"].Properties["attributes"].RefName = ""

		art, err = model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		_, err = BuildResourceView(art)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Update request body for resource \"incident_type\" has settable attributes but leaves data.attributes inline"))
	})

	It("degrades to the forced-replacement stub when the group resolves no Update role", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(false))
		Expect(err).NotTo(HaveOccurred())

		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		Expect(view.UpdateUnsupported).To(BeTrue())
		Expect(view.Update).To(Equal(CRUDCallView{}))
		Expect(view.StateResponseExpr).To(Equal("&resp"))
		Expect(strings.Count(string(mustRenderResource(view)), "r.updateState(ctx, &state, &resp)")).To(Equal(2))

		By("every request-settable attribute now also carries RequiresReplace()")
		Expect(attrByPath(schemaTree(view), "internal_note").PlanModifiers).To(Equal(
			[]string{"stringplanmodifier.RequiresReplace"}))
		Expect(attrByPath(schemaTree(view), "description").PlanModifiers).To(Equal(
			[]string{"stringplanmodifier.UseStateForUnknown", "stringplanmodifier.RequiresReplace"}))
	})

	It("fails the artifact on a request-settable nested object rather than silently dropping it", func() {
		op := incidentTypeResourceOperation(true)
		attributes := op.RequestSchema.Properties["data"].Properties["attributes"]
		attributes.Properties["settings"] = &model.Schema{
			Kind: model.SchemaKindObject,
			Properties: map[string]*model.Schema{
				"enabled": {Kind: model.SchemaKindPrimitive, Type: "boolean"},
			},
		}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		_, err = BuildResourceView(art)
		Expect(err).To(HaveOccurred())
		var unsupported *UnsupportedEmitError
		Expect(errors.As(err, &unsupported)).To(BeTrue())
		Expect(unsupported.Nodes).To(ContainElement(HaveField("Path", ContainSubstring("settings"))))
	})

	DescribeTable("maps a shared data object when lifecycle response wrappers differ",
		func(createType, updateType string, withUpdate bool) {
			op := incidentTypeResourceOperation(withUpdate)
			readSchema := op.ResolvedGroup.Read.ResponseSchema
			op.ResolvedGroup.Create.ResponseRefName = createType
			op.ResolvedGroup.Create.ResponseSchema = &model.Schema{
				Kind: model.SchemaKindObject, Required: []string{"data"}, Properties: readSchema.Properties,
			}
			if withUpdate {
				op.ResolvedGroup.Update.ResponseRefName = updateType
				op.ResolvedGroup.Update.ResponseSchema = readSchema
			}

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			view, err := BuildResourceView(art)
			Expect(err).NotTo(HaveOccurred())
			Expect(view.State.ParamName).To(Equal("data"))
			Expect(view.State.ParamType).To(Equal("datadogV2.IncidentTypeData"))
			Expect(view.StateResponseExpr).To(Equal("resp.GetData()"))
			calls := 2
			if withUpdate {
				calls++
			}
			source := string(mustRenderResource(view))
			Expect(strings.Count(source, "r.updateState(ctx, &state, resp.GetData())")).To(Equal(calls))
			Expect(source).To(ContainSubstring("data datadogV2.IncidentTypeData) diag.Diagnostics"))
			Expect(source).To(ContainSubstring("data.GetIdOk()"))
			Expect(source).To(ContainSubstring("attributes := data.GetAttributes()"))
			Expect(source).NotTo(ContainSubstring("resp.Data"))
		},
		Entry("Create wrapper differs", "CreateIncidentTypeResponse", "IncidentTypeResponse", true),
		Entry("Update wrapper differs", "IncidentTypeResponse", "UpdateIncidentTypeResponse", true),
		Entry("all wrappers differ", "CreateIncidentTypeResponse", "UpdateIncidentTypeResponse", true),
		Entry("resource has no Update", "CreateIncidentTypeResponse", "", false),
	)

	DescribeTable("rejects response wrappers without the same named data object",
		func(change func(*model.Schema)) {
			op := incidentTypeResourceOperation(true)
			data := *op.ResolvedGroup.Read.ResponseSchema.Properties["data"]
			change(&data)
			op.ResolvedGroup.Create.ResponseRefName = "CreateIncidentTypeResponse"
			op.ResolvedGroup.Create.ResponseSchema = &model.Schema{
				Kind: model.SchemaKindObject, Properties: map[string]*model.Schema{"data": &data},
			}
			op.ResolvedGroup.Update.ResponseSchema = op.ResolvedGroup.Read.ResponseSchema
			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			_, err = BuildResourceView(art)
			Expect(err).To(MatchError(`emit: resource "incident_type": Create response type "CreateIncidentTypeResponse" does not share Read's named data object "IncidentTypeData"`))
		},
		Entry("another data component", func(s *model.Schema) { s.RefName = "OtherData" }),
		Entry("inline data", func(s *model.Schema) { s.RefName = "" }),
		Entry("array data", func(s *model.Schema) { s.Kind = model.SchemaKindArray }),
	)

	It("identifies Read's inline data when only Update has a different response wrapper", func() {
		op := incidentTypeResourceOperation(true)
		op.ResolvedGroup.Read.ResponseSchema.Properties["data"].RefName = ""
		op.ResolvedGroup.Update.ResponseRefName = "UpdateIncidentTypeResponse"

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		_, err = BuildResourceView(art)
		Expect(err).To(MatchError(`emit: resource "incident_type": Read response type "IncidentTypeResponse" has no named data object — distinct response wrappers require one`))
	})

	DescribeTable("validates every write role's data object once wrappers differ",
		func(roleName string, matchingWrapper bool) {
			op := incidentTypeResourceOperation(true)
			role, other := op.ResolvedGroup.Create, op.ResolvedGroup.Update
			if roleName == "Update" {
				role, other = other, role
			}
			if matchingWrapper {
				other.ResponseRefName = "OtherIncidentTypeResponse"
			} else {
				role.ResponseRefName = roleName + "IncidentTypeResponse"
			}
			data := *role.ResponseSchema.Properties["data"]
			data.RefName = "OtherData"
			role.ResponseSchema = &model.Schema{
				Kind: model.SchemaKindObject, Properties: map[string]*model.Schema{"data": &data},
			}

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			_, err = BuildResourceView(art)
			Expect(err).To(MatchError(`emit: resource "incident_type": ` + roleName + ` response type "` + role.ResponseRefName + `" does not share Read's named data object "IncidentTypeData"`))
		},
		Entry("Update has a distinct wrapper", "Update", false),
		Entry("Create matches Read's wrapper", "Create", true),
		Entry("Update matches Read's wrapper", "Update", true),
	)

	DescribeTable("rejects bodyless write responses before selecting a mapper",
		func(roleName string, otherWrapperDiffers bool) {
			op := incidentTypeResourceOperation(true)
			role, other := op.ResolvedGroup.Create, op.ResolvedGroup.Update
			if roleName == "Update" {
				role, other = other, role
			}
			role.ResponseRefName = ""
			role.ResponseSchema = nil
			if otherWrapperDiffers {
				other.ResponseRefName = "OtherIncidentTypeResponse"
			}

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			_, err = BuildResourceView(art)
			Expect(err).To(MatchError(`emit: resource "incident_type": ` + roleName + ` returns no response body — updateState requires one`))
		},
		Entry("bodyless Create, matching Read and Update wrappers", "Create", false),
		Entry("bodyless Create, distinct Read and Update wrappers", "Create", true),
		Entry("bodyless Update, matching Read and Create wrappers", "Update", false),
		Entry("bodyless Update, distinct Read and Create wrappers", "Update", true),
	)

	DescribeTable("rejects unnamed write response bodies",
		func(roleName string) {
			op := incidentTypeResourceOperation(true)
			role := op.ResolvedGroup.Create
			if roleName == "Update" {
				role = op.ResolvedGroup.Update
			}
			role.ResponseRefName = ""

			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			_, err = BuildResourceView(art)
			Expect(err).To(MatchError(`emit: resource "incident_type": ` + roleName + ` has no named response type — updateState needs one`))
		},
		Entry("inline Create", "Create"),
		Entry("inline Update", "Update"),
	)

	DescribeTable("rejects an unnamed Read response before rendering state or CRUD calls",
		func(bodylessRole string) {
			op := incidentTypeResourceOperation(true)
			op.ResolvedGroup.Read.ResponseRefName = ""
			if bodylessRole == "Create" {
				op.ResolvedGroup.Create.ResponseRefName = ""
				op.ResolvedGroup.Create.ResponseSchema = nil
			} else if bodylessRole == "Update" {
				op.ResolvedGroup.Create.ResponseRefName = ""
				op.ResolvedGroup.Update.ResponseRefName = ""
				op.ResolvedGroup.Update.ResponseSchema = nil
			}
			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			_, err = BuildResourceView(art)
			Expect(err).To(MatchError(ContainSubstring("Read has no named response type")))
		},
		Entry("inline Read alone", ""),
		Entry("inline Read and bodyless Create", "Create"),
		Entry("inline Read and bodyless Update", "Update"),
	)

	It("normalizes computed unknowns recursively without touching configured siblings", func() {
		attributes := []*model.Attribute{
			{
				Path: "response.settings", TfType: "schema.SingleNestedAttribute",
				Children: []*model.Attribute{
					{Path: "response.settings.tags", GoType: "types.String", Computed: true},
					{Path: "response.settings.url", GoType: "types.String", Required: true},
				},
			},
			{
				Path: "response.items", TfType: "schema.ListNestedAttribute",
				Children: []*model.Attribute{
					{Path: "response.items.status", GoType: "types.String", Computed: true},
				},
			},
		}

		Expect(buildUnknownNormalizations(attributes, "state")).To(Equal([]UnknownNormalizationView{
			{
				Kind: "object", Expr: "state.Settings",
				Children: []UnknownNormalizationView{
					{Kind: "value", Expr: "state.Settings.Tags", NullExpr: "types.StringNull()"},
				},
			},
			{
				Kind: "list_object", Expr: "state.Items", ItemVar: "itemsItem",
				Children: []UnknownNormalizationView{
					{Kind: "value", Expr: "itemsItem.Status", NullExpr: "types.StringNull()"},
				},
			},
		}))
	})
})

var _ = Describe("RenderResource", func() {
	DescribeTable("matches parsed Delete response bodies to SDK return values",
		func(operationID, responseType string, hasBody bool) {
			spec, err := parser.LoadSpec(filepath.Join("../testdata/parser", "delete_response_bodies.yaml"))
			Expect(err).NotTo(HaveOccurred())
			var parsed *model.Operation
			for _, candidate := range spec.Operations {
				if candidate.OperationId == operationID {
					parsed = candidate
					break
				}
			}
			Expect(parsed).NotTo(BeNil())
			Expect(parsed.ResponseRefName).To(Equal(responseType))
			Expect(parsed.ResponseSchema != nil).To(Equal(hasBody))

			op := incidentTypeResourceOperation(true)
			op.ResolvedGroup.Delete.ResponseRefName = parsed.ResponseRefName
			op.ResolvedGroup.Delete.ResponseSchema = parsed.ResponseSchema
			art, err := model.BuildArtifact(op)
			Expect(err).NotTo(HaveOccurred())
			Expect(art.Lifecycle.Delete.HasResponseBody).To(Equal(hasBody))
			view, err := BuildResourceView(art)
			Expect(err).NotTo(HaveOccurred())
			Expect(view.Delete.HasResponseBody).To(Equal(hasBody))

			out := string(mustRenderResource(view))
			fset := token.NewFileSet()
			file, err := goparser.ParseFile(fset, "resource.go", out, 0)
			Expect(err).NotTo(HaveOccurred())
			var deleteMethod string
			for _, decl := range file.Decls {
				method, ok := decl.(*ast.FuncDecl)
				if ok && method.Recv != nil && method.Name.Name == "Delete" {
					deleteMethod = out[fset.Position(method.Pos()).Offset:fset.Position(method.End()).Offset]
					break
				}
			}
			Expect(deleteMethod).NotTo(BeEmpty(), "missing Delete method")
			assignment := "httpResp, err"
			if hasBody {
				assignment = "_, " + assignment
			}
			Expect(deleteMethod).To(ContainSubstring("\n\t" + assignment + " := r.Api.DeleteIncidentType(r.Auth, state.ID.ValueString())"))
			Expect(deleteMethod).To(ContainSubstring("httpResp != nil && httpResp.StatusCode == 404"))
			Expect(deleteMethod).To(ContainSubstring(`utils.FrameworkErrorDiag(err, "error deleting incident_type")`))
			Expect(deleteMethod).NotTo(ContainSubstring("updateState("))
		},
		Entry("bodyless", "DeleteNoBody", "", false),
		Entry("named body", "DeleteNamed", "DeletionResponse", true),
		Entry("inline object", "DeleteInline", "", true),
		Entry("array", "DeleteArray", "", true),
		Entry("allOf", "DeleteAllOf", "", true),
		Entry("oneOf", "DeleteOneOf", "", true),
		Entry("text/plain", "DeletePlainText", "", true),
		Entry("vendor JSON", "DeleteVendorJSON", "DeletionResponse", true),
	)

	It("renders gofmt-canonical, syntactically valid Go for a full-CRUD resource", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(true))
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		src, err := RenderResource(view)
		Expect(err).NotTo(HaveOccurred())

		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)

		out := string(src)
		createStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Create(`)
		readStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Read(`)
		Expect(createStart).To(BeNumerically(">=", 0))
		Expect(readStart).To(BeNumerically(">", createStart))
		createMethod := out[createStart:readStart]
		By("decoding ordinary request fields from an unknown-capable plan value while write-only values are retrieved separately from configuration")
		Expect(createMethod).To(ContainSubstring("var plan types.Object"))
		Expect(createMethod).To(ContainSubstring("response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)"))
		Expect(createMethod).To(ContainSubstring("response.Diagnostics.Append(plan.As(ctx, &state, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)"))
		Expect(createMethod).NotTo(ContainSubstring("response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)"))
		Expect(createMethod).NotTo(ContainSubstring("response.Diagnostics.Append(request.Config.Get(ctx, &state)...)"))
		Expect(createMethod).To(ContainSubstring(`if state.Description.IsUnknown() {
		state.Description = types.StringNull()
	}`))
		By("Create builds the envelope innermost-first, so the data component's own constructor sets the JSON:API type discriminator (T138)")
		for _, want := range []string{
			"bodyAttributes := datadogV2.NewIncidentTypeAttributesWithDefaults()",
			"bodyData := datadogV2.NewIncidentTypeCreateDataWithDefaults()",
			"bodyData.SetAttributes(*bodyAttributes)",
			"body := datadogV2.NewIncidentTypeCreateRequestWithDefaults()",
			"body.SetData(*bodyData)",
		} {
			Expect(out).To(ContainSubstring(want))
		}
		By("and never reaches through the wrapper, which would leave that discriminator empty")
		Expect(out).NotTo(ContainSubstring("body.Data.Attributes."))
		Expect(out).To(ContainSubstring(`bodyAttributes.SetName(state.Name.ValueString())`))
		Expect(out).To(ContainSubstring(`if !state.Description.IsNull() && !state.Description.IsUnknown() {`))
		Expect(out).To(ContainSubstring(`resp, _, err := r.Api.CreateIncidentType(r.Auth, *body)`))

		Expect(out).To(ContainSubstring(`func (r *datadogIncidentTypeResource) Read(`))
		Expect(out).To(ContainSubstring(`r.Api.GetIncidentType(r.Auth, state.ID.ValueString())`))
		Expect(out).To(ContainSubstring(`response.State.RemoveResource(ctx)`))

		Expect(out).To(ContainSubstring(`func (r *datadogIncidentTypeResource) Update(`))
		for _, want := range []string{
			"bodyAttributes := datadogV2.NewIncidentTypeUpdateAttributesWithDefaults()",
			"bodyData := datadogV2.NewIncidentTypeUpdateDataWithDefaults()",
			"body := datadogV2.NewIncidentTypeUpdateRequestWithDefaults()",
		} {
			Expect(out).To(ContainSubstring(want))
		}
		Expect(out).To(ContainSubstring(`bodyData.SetId(state.ID.ValueString())`))
		Expect(out).To(ContainSubstring(`r.Api.UpdateIncidentType(r.Auth, state.ID.ValueString(), *body)`))

		By("Update sets only the fields its own request type declares — IncidentTypeUpdateAttributes has no SetInternalNote, so emitting one would not compile (T134)")
		Expect(out).To(ContainSubstring(`bodyAttributes.SetInternalNote(state.InternalNote.ValueString())`))
		Expect(strings.Count(out, "SetInternalNote(")).To(Equal(1), "the create-only field must be set by Create alone")
		updateOnward := out[strings.Index(out, `func (r *datadogIncidentTypeResource) Update(`):]
		Expect(updateOnward).NotTo(ContainSubstring("SetInternalNote("))
		By("while a field both bodies declare is still set by both")
		Expect(updateOnward).To(ContainSubstring(`bodyAttributes.SetName(state.Name.ValueString())`))

		Expect(out).To(ContainSubstring(`func (r *datadogIncidentTypeResource) Delete(`))
		Expect(out).To(ContainSubstring(`r.Api.DeleteIncidentType(r.Auth, state.ID.ValueString())`))

		Expect(out).To(ContainSubstring(`resource.ImportStatePassthroughID(ctx, path.Root("id"), request, response)`))
		Expect(out).To(ContainSubstring(`"id": utils.ResourceIDAttribute(),`))
		Expect(strings.Count(out, "r.updateState(ctx, &state, &resp)")).To(Equal(3))
	})

	It("seeds Update from the planned model and reserves configuration reads for write-only handlers", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(true))
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		out := string(mustRenderResource(view))
		updateStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Update(`)
		deleteStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Delete(`)
		Expect(updateStart).To(BeNumerically(">=", 0))
		Expect(deleteStart).To(BeNumerically(">", updateStart))
		updateMethod := out[updateStart:deleteStart]

		Expect(updateMethod).To(ContainSubstring(`response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)`))
		Expect(updateMethod).To(ContainSubstring(
			`response.Diagnostics.Append(plan.As(ctx, &state, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)`))
		Expect(updateMethod).NotTo(ContainSubstring(`response.Diagnostics.Append(request.Plan.Get(ctx, &state)...)`))
		Expect(updateMethod).NotTo(ContainSubstring(`request.Config.Get(ctx, &state)`),
			"only dedicated write-only handlers may retrieve values through request.Config")
		Expect(updateMethod).NotTo(ContainSubstring(`request.State.GetAttribute(ctx, path.Root("id"), &state.ID)`),
			"the planned model already carries the resource ID and prior Optional+Computed values")
	})

	It("preserves a planned Optional+Computed value when a sparse Update response omits it", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(true))
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		out := string(mustRenderResource(view))
		By("carrying the prior description into the plan instead of making it unknown")
		descriptionSchema := out[strings.Index(out, `"description": schema.StringAttribute{`):]
		descriptionSchema = descriptionSchema[:strings.Index(descriptionSchema, "\n\t\t\t},")]
		Expect(descriptionSchema).To(MatchRegexp(`Optional:\s+true`))
		Expect(descriptionSchema).To(MatchRegexp(`Computed:\s+true`))
		Expect(descriptionSchema).To(ContainSubstring("stringplanmodifier.UseStateForUnknown()"))

		By("seeding Update with that planned value")
		updateStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Update(`)
		deleteStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Delete(`)
		Expect(updateStart).To(BeNumerically(">=", 0))
		Expect(deleteStart).To(BeNumerically(">", updateStart))
		Expect(out[updateStart:deleteStart]).To(ContainSubstring(
			`response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)`))
		Expect(out[updateStart:deleteStart]).To(ContainSubstring(
			`response.Diagnostics.Append(plan.As(ctx, &state, basetypes.ObjectAsOptions{UnhandledUnknownAsEmpty: true})...)`))

		By("overlaying description only when the API actually returned it")
		updateStateStart := strings.Index(out, `func (r *datadogIncidentTypeResource) updateState(`)
		Expect(updateStateStart).To(BeNumerically(">=", 0))
		updateState := out[updateStateStart:]
		guardedAssignment := `if description, ok := attributes.GetDescriptionOk(); ok && description != nil {
		state.Description = types.StringValue(*description)
	}`
		Expect(updateState).To(ContainSubstring(guardedAssignment))
		Expect(strings.Count(updateState, `state.Description =`)).To(Equal(1),
			"an optional+computed attribute keeps its planned value on an explicit null; any other assignment would erase it")
	})

	It("maps explicit null scalar responses to Terraform null in updateState and normalizes unknowns on Update", func() {
		op := incidentTypeResourceOperation(true)
		createAttrs := op.ResolvedGroup.Create.RequestSchema.Properties["data"].Properties["attributes"]
		updateAttrs := op.ResolvedGroup.Update.RequestSchema.Properties["data"].Properties["attributes"]
		readAttrs := op.ResolvedGroup.Read.ResponseSchema.Properties["data"].Properties["attributes"]

		// Computed nullable scalar response field (like monitor_id on ai_gateway_budget).
		monitorID := prim("integer", "Backing monitor ID.")
		monitorID.Format = "int64"
		monitorID.ReadOnly = true
		readAttrs.Properties["monitor_id"] = monitorID

		// Request-only control field (like apply_to_current_period on ai_gateway_budget).
		applyNow := prim("boolean", "Apply immediately.")
		applyNow.HasDefault = true
		applyNow.Default = model.SchemaDefault{Value: model.NewBoolDefault(false)}
		updateAttrs.Properties["apply_to_current_period"] = applyNow
		createAttrs.Properties["apply_to_current_period"] = applyNow

		// Nested SingleNestedAttribute and ListNestedAttribute with scalar response fields.
		nestedObj := &model.Schema{
			Kind: model.SchemaKindObject, RefName: "IncidentTypeDetails",
			Properties: map[string]*model.Schema{
				"summary": prim("string", "Summary."),
			},
		}
		nestedList := &model.Schema{
			Kind: model.SchemaKindArray,
			Items: &model.Schema{
				Kind: model.SchemaKindObject, RefName: "IncidentTypeTag",
				Properties: map[string]*model.Schema{
					"value": prim("string", "Tag value."),
				},
			},
		}
		readAttrs.Properties["details"] = nestedObj
		readAttrs.Properties["tags"] = nestedList

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		out := string(mustRenderResource(view))

		By("wiring NormalizeUnknowns into Update for computed scalar and nested fields")
		updateStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Update(`)
		deleteStart := strings.Index(out, `func (r *datadogIncidentTypeResource) Delete(`)
		Expect(updateStart).To(BeNumerically(">=", 0))
		Expect(deleteStart).To(BeNumerically(">", updateStart))
		updateMethod := out[updateStart:deleteStart]
		Expect(updateMethod).To(ContainSubstring(`if state.MonitorId.IsUnknown() {
		state.MonitorId = types.Int64Null()
	}`))
		Expect(updateMethod).To(ContainSubstring(`if state.Details != nil {
		if state.Details.Summary.IsUnknown() {
			state.Details.Summary = types.StringNull()
		}
	}`))
		Expect(updateMethod).To(ContainSubstring(`for _, tagsItem := range state.Tags {
		if tagsItem != nil {
			if tagsItem.Value.IsUnknown() {
				tagsItem.Value = types.StringNull()
			}
		}
	}`))

		By("mapping explicit null scalar responses to Terraform null in updateState while leaving request-only fields untouched")
		updateStateStart := strings.Index(out, `func (r *datadogIncidentTypeResource) updateState(`)
		Expect(updateStateStart).To(BeNumerically(">=", 0))
		updateState := out[updateStateStart:]
		Expect(updateState).To(ContainSubstring(`if monitorId, ok := attributes.GetMonitorIdOk(); ok && monitorId != nil {
		state.MonitorId = types.Int64Value(int64(*monitorId))
	} else if ok {
		state.MonitorId = types.Int64Null()
	}`))
		Expect(updateState).To(ContainSubstring(`if summary, ok := details.GetSummaryOk(); ok && summary != nil {
			detailsModel.Summary = types.StringValue(*summary)
		} else if ok {
			detailsModel.Summary = types.StringNull()
		}`))
		Expect(updateState).To(ContainSubstring(`if value, ok := tagsItem.GetValueOk(); ok && value != nil {
				tagsModel.Value = types.StringValue(*value)
			} else if ok {
				tagsModel.Value = types.StringNull()
			}`))
		Expect(updateState).NotTo(ContainSubstring(`ApplyToCurrentPeriod`))

		By("keeping planned values for required, optional+computed and id attributes on an explicit null")
		Expect(updateState).NotTo(ContainSubstring(`state.ID = types.StringNull()`),
			"an explicit null id must not erase the resource identity")
		Expect(updateState).NotTo(ContainSubstring(`state.Name = types.StringNull()`),
			"a required attribute holds a known planned value Terraform requires after apply")
		Expect(updateState).NotTo(ContainSubstring(`state.Description = types.StringNull()`),
			"an optional+computed attribute holds a configured or UseStateForUnknown value Terraform requires after apply")
	})

	It("stubs Update with an error rather than a request builder when the group resolves no Update role", func() {
		art, err := model.BuildArtifact(incidentTypeResourceOperation(false))
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		src, err := RenderResource(view)
		Expect(err).NotTo(HaveOccurred())

		out := string(src)
		Expect(out).To(ContainSubstring(`response.Diagnostics.AddError("Update should not be called", "Updating this resource should replace it.")`))
		Expect(out).NotTo(ContainSubstring(`NewIncidentTypeUpdateRequestWithDefaults`))
	})
})

// incidentTypeResourceOperation is the incident_type Create operation of a
// full-CRUD resource group, JSON:API-shaped like the real spec: "name" is
// required by Create only, "description" is optional and present in the
// response (server-defaultable), "internal_note" is Create-only (write-only),
// and "last_seen" is response-only. withUpdate selects whether the group
// resolves an Update role.
func incidentTypeResourceOperation(withUpdate bool) *model.Operation {
	attrs := func(required []string, description, internalNote, lastSeen bool, attrsRefName string) *model.Schema {
		props := map[string]*model.Schema{
			"name": prim("string", "Name of the incident type."),
			// camelCase on purpose, as much of the real v2 spec is: the request
			// schema keeps this spelling while the attribute tree snake_cases
			// it, and roleChild has to match across that (T134).
			"resolutionPlaybook": prim("string", "Link to the resolution playbook."),
		}
		if description {
			props["description"] = prim("string", "Description of the incident type.")
		}
		if internalNote {
			props["internal_note"] = prim("string", "Internal note.")
		}
		if lastSeen {
			props["last_seen"] = prim("string", "Last time this incident type was seen.")
		}
		s := obj(props)
		s.Required = required
		s.RefName = attrsRefName
		return s
	}
	// The envelope levels carry their own component names, as a real spec's do:
	// the SDK generates a model per $ref, and T138's request mapper constructs
	// each level from that model's own New<Type>WithDefaults().
	// A real JSON:API envelope carries the "type" discriminator beside
	// "attributes", constrained to a single value by its own component — which
	// is what lets the request mapper send it (T143). withID selects whether
	// data also names the record: a PATCH body and a response do, a POST body
	// does not, and that is what decides whether SetId is called at all (T140).
	body := func(a *model.Schema, dataRefName string, withID bool) *model.Schema {
		discriminator := prim("string", "Incident type resource type.")
		discriminator.RefName = "IncidentTypeType"
		discriminator.Enum = []string{"incident_types"}
		members := map[string]*model.Schema{"attributes": a, "type": discriminator}
		if withID {
			members["id"] = prim("string", "The incident type ID.")
		}
		data := obj(members)
		data.RefName = dataRefName
		return obj(map[string]*model.Schema{"data": data})
	}

	// idBinding resolves the terminal "{incident_type_id}" path segment as the
	// aliased "id" argument, the same shape a real parsed SDKOperationBinding
	// would carry for a by-id path.
	idBinding := func() *model.SDKOperationBinding {
		return &model.SDKOperationBinding{Required: []model.SDKArgument{
			{Name: "incident_type_id", GoName: "incidentTypeId", GoType: "string", Location: "path", Schema: prim("string", "The incident type ID.")},
		}}
	}

	create := &model.Operation{
		Path: "/api/v2/incidents/config/types", Method: "POST",
		OperationId: "CreateIncidentType", Tag: "Incidents",
		RequestRefName: "IncidentTypeCreateRequest", ResponseRefName: "IncidentTypeResponse",
		RequestSchema: body(attrs([]string{"name"}, true, true, false, "IncidentTypeAttributes"), "IncidentTypeCreateData", false),
	}
	read := &model.Operation{
		Path: "/api/v2/incidents/config/types/{incident_type_id}", Method: "GET",
		OperationId: "GetIncidentType", Tag: "Incidents",
		ResponseRefName: "IncidentTypeResponse",
		ResponseSchema:  body(attrs(nil, true, false, true, "IncidentTypeAttributes"), "IncidentTypeData", true),
		SDKBinding:      idBinding(),
	}
	create.ResponseSchema = read.ResponseSchema
	del := &model.Operation{
		Path: "/api/v2/incidents/config/types/{incident_type_id}", Method: "DELETE",
		OperationId: "DeleteIncidentType", Tag: "Incidents",
		SDKBinding: idBinding(),
	}
	create.Tracking = &model.TrackingFieldMetadata{
		ArtifactKind:  model.ArtifactKindResource,
		ArtifactName:  "incident_type",
		TfDescription: "Provides a Datadog incident type resource.",
		IdStrategy:    model.IdStrategyDataID,
	}
	create.ResolvedGroup = &model.ResolvedGroup{Create: create, Read: read, Delete: del}
	if withUpdate {
		update := &model.Operation{
			Path: "/api/v2/incidents/config/types/{incident_type_id}", Method: "PATCH",
			OperationId: "UpdateIncidentType", Tag: "Incidents",
			RequestRefName: "IncidentTypeUpdateRequest", ResponseRefName: "IncidentTypeResponse",
			RequestSchema:  body(attrs(nil, true, false, false, "IncidentTypeUpdateAttributes"), "IncidentTypeUpdateData", true),
			ResponseSchema: read.ResponseSchema,
			SDKBinding:     idBinding(),
		}
		create.ResolvedGroup.Update = update
	}
	return create
}

// schemaTree flattens a ResourceView's rendered schema attributes for
// attrByPath, which descends AttrView.Attributes/Blocks by TFName.
func schemaTree(v ResourceView) *AttributeTreeLike {
	attrs := append([]AttrView{}, v.Schema.Attributes...)
	attrs = append(attrs, v.Schema.Blocks...)
	return &AttributeTreeLike{Attributes: attrs}
}

// AttributeTreeLike adapts a []AttrView so attrByPath (an *AttributeTree
// helper defined in the model package's schema_test.go) is not needed here —
// this package renders AttrView, not model.Attribute, so it defines its own
// tiny path-lookup instead of depending on a test helper from another package.
type AttributeTreeLike struct {
	Attributes []AttrView
}

func attrByPath(tree *AttributeTreeLike, tfName string) AttrView {
	GinkgoHelper()
	var find func(attrs []AttrView) (AttrView, bool)
	find = func(attrs []AttrView) (AttrView, bool) {
		for _, a := range attrs {
			if a.TFName == tfName {
				return a, true
			}
			if got, ok := find(a.Attributes); ok {
				return got, true
			}
			if got, ok := find(a.Blocks); ok {
				return got, true
			}
		}
		return AttrView{}, false
	}
	got, ok := find(tree.Attributes)
	Expect(ok).To(BeTrue(), "no attribute named %q", tfName)
	return got
}

// mustRenderResource renders a view, failing the spec rather than returning an
// error, for assertions whose subject is the rendered text.
func mustRenderResource(view ResourceView) []byte {
	src, err := RenderResource(view)
	Expect(err).NotTo(HaveOccurred())
	return src
}
