package emit

import (
	"errors"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

// addCollectionEverywhere declares the same collection property on the Create
// and Update request bodies and the Read response, so it is both request
// settable and mapped back into state. Each body gets its own copy, as a
// parsed spec's would.
func addCollectionEverywhere(op *model.Operation, name string, schema *model.Schema) {
	for _, body := range []*model.Schema{
		op.ResolvedGroup.Create.RequestSchema,
		op.ResolvedGroup.Update.RequestSchema,
		op.ResolvedGroup.Read.ResponseSchema,
	} {
		operationAttributes(body).Properties[name] = model.CloneSchema(schema)
	}
}

func formatted(typ, format string) *model.Schema {
	return &model.Schema{Kind: model.SchemaKindPrimitive, Type: typ, Format: format}
}

func uniqueArr(item *model.Schema) *model.Schema {
	return &model.Schema{Kind: model.SchemaKindArray, Items: item, UniqueItems: true}
}

func mapOf(value *model.Schema) *model.Schema {
	return &model.Schema{Kind: model.SchemaKindMap, Items: value}
}

func stringEnum(refName string, values ...string) *model.Schema {
	return &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string", RefName: refName, Enum: values}
}

func integerEnum(refName, format string, values ...string) *model.Schema {
	return &model.Schema{Kind: model.SchemaKindPrimitive, Type: "integer", Format: format, RefName: refName, Enum: values}
}

func collectionWidgetView(props map[string]*model.Schema) (ResourceView, string) {
	GinkgoHelper()
	op := widgetResourceOperation()
	for name, schema := range props {
		addCollectionEverywhere(op, name, schema)
	}
	art, err := model.BuildArtifact(op)
	Expect(err).NotTo(HaveOccurred())
	view, err := BuildResourceView(art)
	Expect(err).NotTo(HaveOccurred())
	src, err := RenderResource(view)
	Expect(err).NotTo(HaveOccurred())
	_, err = format.Source(src)
	Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)
	return view, string(src)
}

func expectSource(out string, wants ...string) {
	GinkgoHelper()
	for _, want := range wants {
		Expect(out).To(ContainSubstring(want), "generated resource missing %q:\n%s", want, out)
	}
}

func listByLHS(lists []ListAssignment, lhs string) ListAssignment {
	GinkgoHelper()
	for _, l := range lists {
		if l.LHS == lhs {
			return l
		}
	}
	Fail("no list assignment for " + lhs)
	return ListAssignment{}
}

var _ = Describe("BuildResourceView formatted, enum and set collections", func() {
	It("converts every supported element format on the request and back into state", func() {
		view, out := collectionWidgetView(map[string]*model.Schema{
			"small_ids":   arrSchema(formatted("integer", "int32")),
			"big_ids":     arrSchema(formatted("integer", "int64")),
			"ratios":      arrSchema(formatted("number", "float")),
			"weights":     arrSchema(formatted("number", "double")),
			"windows":     arrSchema(formatted("string", "date-time")),
			"owner_ids":   arrSchema(formatted("string", "uuid")),
			"contacts":    arrSchema(formatted("string", "email")),
			"plain_tags":  arrSchema(formatted("string", "")),
			"plain_count": arrSchema(formatted("integer", "")),
		})

		By("identity formats decode straight into the SDK's slice")
		for _, field := range []string{"BigIds", "Weights", "Contacts", "PlainTags", "PlainCount"} {
			rf := requestFieldByGoField(view.Create.Envelope.Fields, field)
			Expect(rf.Collection.Element).To(BeNil(), field)
		}
		expectSource(out,
			`bodyAttributes.SetBigIds(bigIdsElements)`,
			`bodyAttributes.SetWeights(weightsElements)`,
			`bodyAttributes.SetContacts(contactsElements)`,
			`bodyAttributes.SetPlainTags(plainTagsElements)`,
			`bodyAttributes.SetPlainCount(plainCountElements)`,
		)

		By("narrower numeric formats cast each element")
		small := requestFieldByGoField(view.Create.Envelope.Fields, "SmallIds")
		Expect(small.Collection.ConvertType).To(Equal("[]int64"))
		Expect(small.Collection.Element.SDKType).To(Equal("int32"))
		Expect(small.Collection.Element.Expr).To(Equal("int32(smallIdsElement)"))
		expectSource(out,
			`smallIdsValues := make([]int32, 0, len(smallIdsElements))`,
			`for _, smallIdsElement := range smallIdsElements {`,
			`smallIdsValue := int32(smallIdsElement)`,
			`smallIdsValues = append(smallIdsValues, smallIdsValue)`,
			`bodyAttributes.SetSmallIds(smallIdsValues)`,
			`ratiosValue := float32(ratiosElement)`,
		)

		By("date-time and uuid elements parse, failing with the element index")
		expectSource(out,
			`windowsValue, err := time.Parse(time.RFC3339, windowsElement)`,
			`response.Diagnostics.AddError("Invalid windows", fmt.Sprintf("element %d: %s", windowsKey, err.Error()))`,
			`ownerIdsValue, err := uuid.Parse(ownerIdsElement)`,
			`bodyAttributes.SetOwnerIds(ownerIdsValues)`,
		)
		Expect(view.UsesTime).To(BeTrue())
		Expect(view.UsesUUID).To(BeTrue())
		Expect(view.UsesFmt).To(BeTrue())

		By("state reads each SDK element back into the framework's native value")
		smallState := listByLHS(view.State.Lists, "state.SmallIds")
		Expect(smallState.Element).NotTo(BeNil())
		Expect(smallState.Element.NativeType).To(Equal("int64"))
		Expect(smallState.Element.Expr).To(Equal("int64(smallIdsElement)"))
		Expect(listByLHS(view.State.Lists, "state.BigIds").Element).To(BeNil())
		Expect(listByLHS(view.State.Lists, "state.PlainTags").Element).To(BeNil())
		expectSource(out,
			`smallIdsElements := make([]int64, 0, len(*smallIds))`,
			`state.SmallIds, collectionDiags = types.ListValueFrom(ctx, types.Int64Type, smallIdsElements)`,
			`ratiosValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(ratiosElement), 'g', -1, 32), 64)`,
			`windowsValue := windowsElement.UTC().Format(time.RFC3339Nano)`,
			`ownerIdsValue := ownerIdsElement.String()`,
			`state.BigIds, collectionDiags = types.ListValueFrom(ctx, types.Int64Type, *bigIds)`,
			`state.PlainTags, collectionDiags = types.ListValueFrom(ctx, types.StringType, *plainTags)`,
			`"strconv"`,
		)
	})

	It("validates enum elements in the schema and converts them through the SDK's validating constructor", func() {
		view, out := collectionWidgetView(map[string]*model.Schema{
			"operations":    arrSchema(stringEnum("WidgetOperation", "read", "write")),
			"operation_set": uniqueArr(stringEnum("WidgetOperation", "read", "write")),
			"by_region":     mapOf(stringEnum("WidgetOperation", "read", "write")),
		})

		operations := attrByPath(schemaTree(view), "operations")
		Expect(operations.Validators).To(Equal([]string{`listvalidator.ValueStringsAre(stringvalidator.OneOf("read", "write"))`}))
		Expect(operations.ValidatorType).To(Equal("List"))
		Expect(attrByPath(schemaTree(view), "operation_set").Validators).To(Equal(
			[]string{`setvalidator.ValueStringsAre(stringvalidator.OneOf("read", "write"))`}))
		Expect(attrByPath(schemaTree(view), "by_region").ValidatorType).To(Equal("Map"))
		Expect(view.ValidatorPackages).To(Equal([]string{"listvalidator", "mapvalidator", "setvalidator"}))
		Expect(view.UsesStringValidators).To(BeTrue())

		rf := requestFieldByGoField(view.Create.Envelope.Fields, "Operations")
		Expect(rf.Collection.Element.SDKType).To(Equal("datadogV2.WidgetOperation"))
		Expect(rf.Collection.Element.ParseCall).To(Equal("datadogV2.NewWidgetOperationFromValue(operationsElement)"))
		Expect(rf.Collection.Element.Deref).To(BeTrue())

		expectSource(out,
			`"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"`,
			`"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"`,
			`"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"`,
			`Validators: []validator.List{`,
			`listvalidator.ValueStringsAre(stringvalidator.OneOf("read", "write")),`,
			`operationsValues := make([]datadogV2.WidgetOperation, 0, len(operationsElements))`,
			`operationsValue, err := datadogV2.NewWidgetOperationFromValue(operationsElement)`,
			`operationsValues = append(operationsValues, *operationsValue)`,
			`byRegionValues := make(map[string]datadogV2.WidgetOperation, len(byRegionElements))`,
			`for byRegionKey, byRegionElement := range byRegionElements {`,
			`response.Diagnostics.AddError("Invalid by_region", fmt.Sprintf("element %q: %s", byRegionKey, err.Error()))`,
			`byRegionValues[byRegionKey] = *byRegionValue`,
			`operationsValue := string(operationsElement)`,
			`byRegionElements[byRegionElementKey] = byRegionValue`,
		)
	})

	It("validates integer enum elements and converts them through the SDK's validating constructor", func() {
		view, out := collectionWidgetView(map[string]*model.Schema{
			"priorities":    arrSchema(integerEnum("WidgetPriority", "int32", "1", "2", "3")),
			"priority_set":  uniqueArr(integerEnum("WidgetPriority", "int32", "1", "2", "3")),
			"window_by_key": mapOf(integerEnum("WidgetWindow", "int64", "60", "3600")),
		})

		By("the schema restricts each configured member to the enum values")
		Expect(attrByPath(schemaTree(view), "priorities").Validators).To(Equal(
			[]string{`listvalidator.ValueInt64sAre(int64validator.OneOf(1, 2, 3))`}))
		Expect(attrByPath(schemaTree(view), "priority_set").Validators).To(Equal(
			[]string{`setvalidator.ValueInt64sAre(int64validator.OneOf(1, 2, 3))`}))
		Expect(attrByPath(schemaTree(view), "window_by_key").Validators).To(Equal(
			[]string{`mapvalidator.ValueInt64sAre(int64validator.OneOf(3600, 60))`}))
		Expect(view.ValidatorPackages).To(Equal([]string{"int64validator", "listvalidator", "mapvalidator", "setvalidator"}))

		By("an int32 enum casts before its constructor; an int64 enum passes the element as is")
		rf := requestFieldByGoField(view.Create.Envelope.Fields, "Priorities")
		Expect(rf.Collection.ConvertType).To(Equal("[]int64"))
		Expect(rf.Collection.Element.SDKType).To(Equal("datadogV2.WidgetPriority"))
		Expect(rf.Collection.Element.ParseCall).To(Equal("datadogV2.NewWidgetPriorityFromValue(int32(prioritiesElement))"))
		Expect(rf.Collection.Element.Deref).To(BeTrue())
		Expect(requestFieldByGoField(view.Create.Envelope.Fields, "WindowByKey").Collection.Element.ParseCall).To(
			Equal("datadogV2.NewWidgetWindowFromValue(windowByKeyElement)"))

		By("state reads each SDK enum back as an int64")
		state := listByLHS(view.State.Lists, "state.Priorities")
		Expect(state.Element).NotTo(BeNil())
		Expect(state.Element.NativeType).To(Equal("int64"))
		Expect(state.Element.Expr).To(Equal("int64(prioritiesElement)"))

		expectSource(out,
			`"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"`,
			`listvalidator.ValueInt64sAre(int64validator.OneOf(1, 2, 3)),`,
			`prioritiesValues := make([]datadogV2.WidgetPriority, 0, len(prioritiesElements))`,
			`prioritiesValue, err := datadogV2.NewWidgetPriorityFromValue(int32(prioritiesElement))`,
			`response.Diagnostics.AddError("Invalid priorities", fmt.Sprintf("element %d: %s", prioritiesKey, err.Error()))`,
			`prioritiesValues = append(prioritiesValues, *prioritiesValue)`,
			`prioritySetValue, err := datadogV2.NewWidgetPriorityFromValue(int32(prioritySetElement))`,
			`windowByKeyValues := make(map[string]datadogV2.WidgetWindow, len(windowByKeyElements))`,
			`windowByKeyValue, err := datadogV2.NewWidgetWindowFromValue(windowByKeyElement)`,
			`prioritiesElements := make([]int64, 0, len(*priorities))`,
			`prioritiesValue := int64(prioritiesElement)`,
			`state.Priorities, collectionDiags = types.ListValueFrom(ctx, types.Int64Type, prioritiesElements)`,
			`windowByKeyValue := int64(windowByKeyElement)`,
		)
		Expect(out).NotTo(ContainSubstring("stringvalidator.OneOf(1"))
	})

	It("emits a uniqueItems array as a set on the schema, request and state sides", func() {
		view, out := collectionWidgetView(map[string]*model.Schema{
			"member_ids": uniqueArr(formatted("integer", "int64")),
			"labels":     uniqueArr(formatted("string", "")),
			"tags":       arrSchema(formatted("string", "")),
		})

		memberIDs := attrByPath(schemaTree(view), "member_ids")
		Expect(memberIDs.TFType).To(Equal("schema.SetAttribute"))
		Expect(memberIDs.ElementType).To(Equal("types.Int64Type"))
		Expect(memberIDs.PlanModifierType).To(Equal("Set"))
		Expect(attrByPath(schemaTree(view), "tags").TFType).To(Equal("schema.ListAttribute"))
		Expect(listByLHS(view.State.Lists, "state.MemberIds").ContainerKind).To(Equal("set"))
		Expect(out).To(MatchRegexp("MemberIds +types\\.Set +`tfsdk:\"member_ids\"`"))

		expectSource(out,
			`"member_ids": schema.SetAttribute{`,
			`setplanmodifier.UseStateForUnknown()`,
			`state.MemberIds.ElementsAs(ctx, &memberIdsElements, false)`,
			`bodyAttributes.SetMemberIds(memberIdsElements)`,
			`state.MemberIds, collectionDiags = types.SetValueFrom(ctx, types.Int64Type, *memberIds)`,
			`state.MemberIds = types.SetNull(types.Int64Type)`,
			`state.Labels, collectionDiags = types.SetValueFrom(ctx, types.StringType, *labels)`,
			`"tags": schema.ListAttribute{`,
		)
	})

	It("converts formatted elements in sets and maps on the request and back into state", func() {
		view, out := collectionWidgetView(map[string]*model.Schema{
			"set_int32": uniqueArr(formatted("integer", "int32")),
			"set_float": uniqueArr(formatted("number", "float")),
			"set_times": uniqueArr(formatted("string", "date-time")),
			"set_uuids": uniqueArr(formatted("string", "uuid")),
			"map_int32": mapOf(formatted("integer", "int32")),
			"map_float": mapOf(formatted("number", "float")),
			"map_times": mapOf(formatted("string", "date-time")),
			"map_uuids": mapOf(formatted("string", "uuid")),
		})

		for _, name := range []string{"set_int32", "set_float", "set_times", "set_uuids"} {
			Expect(attrByPath(schemaTree(view), name).TFType).To(Equal("schema.SetAttribute"), name)
		}
		for _, name := range []string{"map_int32", "map_float", "map_times", "map_uuids"} {
			Expect(attrByPath(schemaTree(view), name).TFType).To(Equal("schema.MapAttribute"), name)
		}

		expectSource(out,
			// Request conversions for sets (index diagnostics use element %d).
			`setInt32Value := int32(setInt32Element)`,
			`setFloatValue := float32(setFloatElement)`,
			`setTimesValue, err := time.Parse(time.RFC3339, setTimesElement)`,
			`response.Diagnostics.AddError("Invalid set_times", fmt.Sprintf("element %d: %s", setTimesKey, err.Error()))`,
			`setUuidsValue, err := uuid.Parse(setUuidsElement)`,
			`response.Diagnostics.AddError("Invalid set_uuids", fmt.Sprintf("element %d: %s", setUuidsKey, err.Error()))`,
			// Request conversions for maps (key diagnostics use element %q).
			`mapInt32Values := make(map[string]int32, len(mapInt32Elements))`,
			`mapInt32Value := int32(mapInt32Element)`,
			`mapInt32Values[mapInt32Key] = mapInt32Value`,
			`mapFloatValues := make(map[string]float32, len(mapFloatElements))`,
			`mapFloatValue := float32(mapFloatElement)`,
			`mapFloatValues[mapFloatKey] = mapFloatValue`,
			`mapTimesValues := make(map[string]time.Time, len(mapTimesElements))`,
			`mapTimesValue, err := time.Parse(time.RFC3339, mapTimesElement)`,
			`response.Diagnostics.AddError("Invalid map_times", fmt.Sprintf("element %q: %s", mapTimesKey, err.Error()))`,
			`mapTimesValues[mapTimesKey] = mapTimesValue`,
			`mapUuidsValues := make(map[string]uuid.UUID, len(mapUuidsElements))`,
			`mapUuidsValue, err := uuid.Parse(mapUuidsElement)`,
			`response.Diagnostics.AddError("Invalid map_uuids", fmt.Sprintf("element %q: %s", mapUuidsKey, err.Error()))`,
			`mapUuidsValues[mapUuidsKey] = mapUuidsValue`,
			// State conversions for sets and maps (including null clearing).
			`state.SetInt32, collectionDiags = types.SetValueFrom(ctx, types.Int64Type, setInt32Elements)`,
			`state.SetInt32 = types.SetNull(types.Int64Type)`,
			`setFloatValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(setFloatElement), 'g', -1, 32), 64)`,
			`state.SetFloat, collectionDiags = types.SetValueFrom(ctx, types.Float64Type, setFloatElements)`,
			`setTimesValue := setTimesElement.UTC().Format(time.RFC3339Nano)`,
			`state.SetTimes, collectionDiags = types.SetValueFrom(ctx, types.StringType, setTimesElements)`,
			`setUuidsValue := setUuidsElement.String()`,
			`state.SetUuids, collectionDiags = types.SetValueFrom(ctx, types.StringType, setUuidsElements)`,
			`mapInt32Elements := make(map[string]int64, len(*mapInt32))`,
			`state.MapInt32, collectionDiags = types.MapValueFrom(ctx, types.Int64Type, mapInt32Elements)`,
			`state.MapInt32 = types.MapNull(types.Int64Type)`,
			`mapFloatValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(mapFloatElement), 'g', -1, 32), 64)`,
			`state.MapFloat, collectionDiags = types.MapValueFrom(ctx, types.Float64Type, mapFloatElements)`,
			`mapTimesValue := mapTimesElement.UTC().Format(time.RFC3339Nano)`,
			`state.MapTimes, collectionDiags = types.MapValueFrom(ctx, types.StringType, mapTimesElements)`,
			`mapUuidsValue := mapUuidsElement.String()`,
			`state.MapUuids, collectionDiags = types.MapValueFrom(ctx, types.StringType, mapUuidsElements)`,
		)
	})

	It("uses each role's own enum RefName across Create, Update and Read on enum collections", func() {
		op := widgetResourceOperation()
		group := op.ResolvedGroup
		for _, side := range []struct {
			body *model.Schema
			enum string
		}{
			{group.Create.RequestSchema, "WidgetOperationCreate"},
			{group.Update.RequestSchema, "WidgetOperationUpdate"},
			{group.Read.ResponseSchema, "WidgetOperationResponse"},
		} {
			props := operationAttributes(side.body).Properties
			props["operations"] = arrSchema(stringEnum(side.enum, "read", "write"))
			props["operation_set"] = uniqueArr(stringEnum(side.enum, "read", "write"))
			props["by_region"] = mapOf(stringEnum(side.enum, "read", "write"))
		}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())

		for _, field := range []string{"Operations", "OperationSet", "ByRegion"} {
			createRF := requestFieldByGoField(view.Create.Envelope.Fields, field)
			Expect(createRF.Collection.Element.SDKType).To(Equal("datadogV2.WidgetOperationCreate"), field)
			Expect(createRF.Collection.Element.ParseCall).To(ContainSubstring("datadogV2.NewWidgetOperationCreateFromValue("), field)

			updateRF := requestFieldByGoField(view.Update.Envelope.Fields, field)
			Expect(updateRF.Collection.Element.SDKType).To(Equal("datadogV2.WidgetOperationUpdate"), field)
			Expect(updateRF.Collection.Element.ParseCall).To(ContainSubstring("datadogV2.NewWidgetOperationUpdateFromValue("), field)
		}

		src, err := RenderResource(view)
		Expect(err).NotTo(HaveOccurred())
		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)
		expectSource(string(src),
			`datadogV2.NewWidgetOperationCreateFromValue(operationsElement)`,
			`datadogV2.NewWidgetOperationCreateFromValue(operationSetElement)`,
			`datadogV2.NewWidgetOperationCreateFromValue(byRegionElement)`,
			`datadogV2.NewWidgetOperationUpdateFromValue(operationsElement)`,
			`datadogV2.NewWidgetOperationUpdateFromValue(operationSetElement)`,
			`datadogV2.NewWidgetOperationUpdateFromValue(byRegionElement)`,
			`operationsValue := string(operationsElement)`,
			`operationSetValue := string(operationSetElement)`,
			`byRegionValue := string(byRegionElement)`,
		)
	})

	It("fails a collection whose element format has no conversion, naming the format and element path", func() {
		for _, element := range []*model.Schema{
			formatted("string", "date"),
			formatted("string", "binary"),
			formatted("integer", "int8"),
		} {
			op := widgetResourceOperation()
			addCollectionEverywhere(op, "stamps", arrSchema(element))
			_, err := model.BuildArtifact(op)
			Expect(err).To(HaveOccurred(), element.Format)
			Expect(err.Error()).To(ContainSubstring(`collection element format "` + element.Format + `"`))
			Expect(err.Error()).To(ContainSubstring("stamps"))
		}
	})

	It("fails an inline enum element, which has no SDK type to convert into", func() {
		op := widgetResourceOperation()
		addCollectionEverywhere(op, "operations", arrSchema(stringEnum("", "read", "write")))
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		_, err = BuildResourceView(art)
		var unsupported *UnsupportedEmitError
		Expect(errors.As(err, &unsupported)).To(BeTrue())
		found := false
		for _, n := range unsupported.Nodes {
			if strings.HasSuffix(n.Path, "operations[]") {
				Expect(n.Reason).To(ContainSubstring("enum element has no named request-side SDK type"))
				found = true
			}
		}
		Expect(found).To(BeTrue(), "%v", unsupported.Nodes)
	})
})

var _ = Describe("BuildDataSourceView formatted, enum and set collections", func() {
	It("converts each SDK element into the framework's native value before encoding in a singular data source", func() {
		op := incidentTypeOperation()
		attributes := op.ResponseSchema.Properties["data"].Properties["attributes"]
		attributes.Properties["owner_ids"] = uniqueArr(formatted("integer", "int32"))
		attributes.Properties["ratios"] = arrSchema(formatted("number", "float"))
		attributes.Properties["member_uuids"] = uniqueArr(formatted("string", "uuid"))
		attributes.Properties["windows"] = arrSchema(formatted("string", "date-time"))
		attributes.Properties["operations"] = arrSchema(stringEnum("IncidentOperation", "read"))
		attributes.Properties["counts"] = mapOf(formatted("integer", "int64"))
		attributes.Properties["map_floats"] = mapOf(formatted("number", "float"))
		attributes.Properties["map_uuids"] = mapOf(formatted("string", "uuid"))
		attributes.Properties["map_enums"] = mapOf(stringEnum("IncidentOperation", "read", "write"))
		attributes.Properties["priorities"] = uniqueArr(integerEnum("IncidentPriority", "int32", "1", "2"))
		attributes.Properties["windows_by_key"] = mapOf(integerEnum("IncidentWindow", "int64", "60", "3600"))
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		view, err := BuildDataSourceView(art)
		Expect(err).NotTo(HaveOccurred())
		Expect(view.UsesTime).To(BeTrue())
		Expect(view.UsesStrconv).To(BeTrue())
		src, err := RenderDataSource(view)
		Expect(err).NotTo(HaveOccurred())
		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)
		expectSource(string(src),
			`"strconv"`,
			`"time"`,
			`"owner_ids": schema.SetAttribute{`,
			`"member_uuids": schema.SetAttribute{`,
			`"map_floats": schema.MapAttribute{`,
			`ownerIdsValue := int64(ownerIdsElement)`,
			`types.SetValueFrom(ctx, types.Int64Type, ownerIdsElements)`,
			`ratiosValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(ratiosElement), 'g', -1, 32), 64)`,
			`types.ListValueFrom(ctx, types.Float64Type, ratiosElements)`,
			`memberUuidsValue := memberUuidsElement.String()`,
			`types.SetValueFrom(ctx, types.StringType, memberUuidsElements)`,
			`windowsValue := windowsElement.UTC().Format(time.RFC3339Nano)`,
			`operationsValue := string(operationsElement)`,
			`types.MapValueFrom(ctx, types.Int64Type, *counts)`,
			`mapFloatsValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(mapFloatsElement), 'g', -1, 32), 64)`,
			`types.MapValueFrom(ctx, types.Float64Type, mapFloatsElements)`,
			`mapUuidsValue := mapUuidsElement.String()`,
			`types.MapValueFrom(ctx, types.StringType, mapUuidsElements)`,
			`mapEnumsValue := string(mapEnumsElement)`,
			`types.MapValueFrom(ctx, types.StringType, mapEnumsElements)`,
			`"priorities": schema.SetAttribute{`,
			`prioritiesValue := int64(prioritiesElement)`,
			`types.SetValueFrom(ctx, types.Int64Type, prioritiesElements)`,
			`windowsByKeyValue := int64(windowsByKeyElement)`,
			`types.MapValueFrom(ctx, types.Int64Type, windowsByKeyElements)`,
		)
	})

	It("converts each SDK element into the framework's native value before encoding in a plural data source", func() {
		op := pluralNestedOperation()
		attributes := op.ResponseSchema.Properties["data"].Items.Properties["attributes"]
		attributes.Properties["ratios"] = arrSchema(formatted("number", "float"))
		attributes.Properties["member_uuids"] = uniqueArr(formatted("string", "uuid"))
		attributes.Properties["owner_ids"] = uniqueArr(formatted("integer", "int32"))
		attributes.Properties["windows"] = arrSchema(formatted("string", "date-time"))
		attributes.Properties["operations"] = arrSchema(stringEnum("WidgetOperation", "read", "write"))
		attributes.Properties["map_floats"] = mapOf(formatted("number", "float"))
		attributes.Properties["map_uuids"] = mapOf(formatted("string", "uuid"))
		attributes.Properties["map_times"] = mapOf(formatted("string", "date-time"))
		attributes.Properties["map_enums"] = mapOf(stringEnum("WidgetOperation", "read", "write"))

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		view, err := BuildDataSourceView(art)
		Expect(err).NotTo(HaveOccurred())
		Expect(view.Cardinality).To(Equal(Plural))
		Expect(view.UsesTime).To(BeTrue())
		Expect(view.UsesStrconv).To(BeTrue())

		src, err := RenderDataSource(view)
		Expect(err).NotTo(HaveOccurred())
		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)
		expectSource(string(src),
			`"strconv"`,
			`"time"`,
			`"member_uuids": schema.SetAttribute{`,
			`"owner_ids": schema.SetAttribute{`,
			`"map_floats": schema.MapAttribute{`,
			`ratiosValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(ratiosElement), 'g', -1, 32), 64)`,
			`types.ListValueFrom(ctx, types.Float64Type, ratiosElements)`,
			`memberUuidsValue := memberUuidsElement.String()`,
			`types.SetValueFrom(ctx, types.StringType, memberUuidsElements)`,
			`r.MemberUuids = types.SetNull(types.StringType)`,
			`ownerIdsValue := int64(ownerIdsElement)`,
			`types.SetValueFrom(ctx, types.Int64Type, ownerIdsElements)`,
			`windowsValue := windowsElement.UTC().Format(time.RFC3339Nano)`,
			`operationsValue := string(operationsElement)`,
			`mapFloatsValue, _ := strconv.ParseFloat(strconv.FormatFloat(float64(mapFloatsElement), 'g', -1, 32), 64)`,
			`types.MapValueFrom(ctx, types.Float64Type, mapFloatsElements)`,
			`r.MapFloats = types.MapNull(types.Float64Type)`,
			`mapUuidsValue := mapUuidsElement.String()`,
			`types.MapValueFrom(ctx, types.StringType, mapUuidsElements)`,
			`mapTimesValue := mapTimesElement.UTC().Format(time.RFC3339Nano)`,
			`types.MapValueFrom(ctx, types.StringType, mapTimesElements)`,
			`mapEnumsValue := string(mapEnumsElement)`,
			`types.MapValueFrom(ctx, types.StringType, mapEnumsElements)`,
		)
	})

	It("scopes required primitive collection temporaries so same-named nested collections do not collide", func() {
		op := widgetResourceOperation()
		enumSchema := stringEnum("WidgetOp", "read", "write")
		for _, body := range []*model.Schema{
			op.ResolvedGroup.Create.RequestSchema,
			op.ResolvedGroup.Update.RequestSchema,
			op.ResolvedGroup.Read.ResponseSchema,
		} {
			attrs := operationAttributes(body)
			attrs.Required = append(attrs.Required, "operations", "settings")
			attrs.Properties["operations"] = arrSchema(model.CloneSchema(enumSchema))
			attrs.Properties["settings"] = &model.Schema{
				Kind:     model.SchemaKindObject,
				RefName:  "WidgetSettings",
				Required: []string{"operations"},
				Properties: map[string]*model.Schema{
					"operations": arrSchema(model.CloneSchema(enumSchema)),
				},
			}
		}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())
		src, err := RenderResource(view)
		Expect(err).NotTo(HaveOccurred())

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "resource.go", src, 0)
		Expect(err).NotTo(HaveOccurred())

		ast.Inspect(file, func(n ast.Node) bool {
			block, ok := n.(*ast.BlockStmt)
			if !ok {
				return true
			}
			seen := map[string]bool{}
			for _, stmt := range block.List {
				decl, ok := stmt.(*ast.DeclStmt)
				if !ok {
					continue
				}
				gen, ok := decl.Decl.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range gen.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, name := range vs.Names {
						Expect(seen[name.Name]).To(BeFalse(), "duplicate variable %q in same Go block scope:\n%s", name.Name, string(src))
						seen[name.Name] = true
					}
				}
			}
			return true
		})
	})

	It("does not emit unused validators import for enum literals containing validators. and disambiguates foo_bar vs foo.bar", func() {
		op := widgetResourceOperation()
		enumSchema := stringEnum("WidgetOp", "ok", "foo.validators.bar")
		for _, body := range []*model.Schema{
			op.ResolvedGroup.Create.RequestSchema,
			op.ResolvedGroup.Update.RequestSchema,
			op.ResolvedGroup.Read.ResponseSchema,
		} {
			attrs := operationAttributes(body)
			// The fixture's uuid field legitimately imports validators for
			// CanonicalUUIDValidator; drop its format to isolate enum literals.
			if externalID, ok := attrs.Properties["external_id"]; ok {
				externalID.Format = ""
			}
			attrs.Required = append(attrs.Required, "foo_bar", "foo")
			attrs.Properties["foo_bar"] = arrSchema(model.CloneSchema(enumSchema))
			attrs.Properties["foo"] = &model.Schema{
				Kind:     model.SchemaKindObject,
				RefName:  "WidgetFoo",
				Required: []string{"bar"},
				Properties: map[string]*model.Schema{
					"bar": arrSchema(model.CloneSchema(enumSchema)),
				},
			}
		}

		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())
		view, err := BuildResourceView(art)
		Expect(err).NotTo(HaveOccurred())
		Expect(view.UsesCustomValidators).To(BeFalse())
		src, err := RenderResource(view)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(src)).NotTo(ContainSubstring("datadog/internal/validators"))
		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred())

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "resource.go", src, 0)
		Expect(err).NotTo(HaveOccurred())
		ast.Inspect(file, func(n ast.Node) bool {
			block, ok := n.(*ast.BlockStmt)
			if !ok {
				return true
			}
			seen := map[string]bool{}
			for _, stmt := range block.List {
				decl, ok := stmt.(*ast.DeclStmt)
				if !ok {
					continue
				}
				gen, ok := decl.Decl.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range gen.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, name := range vs.Names {
						Expect(seen[name.Name]).To(BeFalse(), "duplicate variable %q in same Go block scope", name.Name)
						seen[name.Name] = true
					}
				}
			}
			return true
		})
	})

	It("imports validator packages when a singular data source attribute renders enum collection validators", func() {
		op := incidentTypeOperation()
		attributes := op.ResponseSchema.Properties["data"].Properties["attributes"]
		attributes.Properties["operations"] = arrSchema(stringEnum("IncidentOperation", "read", "write"))
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		var markOptional func(attrs []*model.Attribute) bool
		markOptional = func(attrs []*model.Attribute) bool {
			for _, attr := range attrs {
				if strings.HasSuffix(attr.Path, "operations") {
					attr.Optional = true
					return true
				}
				if markOptional(attr.Children) {
					return true
				}
			}
			return false
		}
		Expect(markOptional(art.Schema.Attributes)).To(BeTrue())

		view, err := BuildDataSourceView(art)
		Expect(err).NotTo(HaveOccurred())
		Expect(view.UsesValidators).To(BeTrue())
		Expect(view.UsesStringValidators).To(BeTrue())
		Expect(view.ValidatorPackages).To(Equal([]string{"listvalidator"}))

		src, err := RenderDataSource(view)
		Expect(err).NotTo(HaveOccurred())
		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)
		expectSource(string(src),
			`"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"`,
			`"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"`,
			`"github.com/hashicorp/terraform-plugin-framework/schema/validator"`,
			`Validators: []validator.List{`,
			`listvalidator.ValueStringsAre(stringvalidator.OneOf("read", "write"))`,
		)
	})
})
