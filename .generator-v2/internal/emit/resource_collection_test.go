package emit

import (
	"errors"
	"go/format"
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
			`windowsValue := windowsElement.Format(time.RFC3339Nano)`,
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
	It("converts each SDK element into the framework's native value before encoding", func() {
		op := incidentTypeOperation()
		attributes := op.ResponseSchema.Properties["data"].Properties["attributes"]
		attributes.Properties["owner_ids"] = uniqueArr(formatted("integer", "int32"))
		attributes.Properties["windows"] = arrSchema(formatted("string", "date-time"))
		attributes.Properties["operations"] = arrSchema(stringEnum("IncidentOperation", "read"))
		attributes.Properties["counts"] = mapOf(formatted("integer", "int64"))
		art, err := model.BuildArtifact(op)
		Expect(err).NotTo(HaveOccurred())

		view, err := BuildDataSourceView(art)
		Expect(err).NotTo(HaveOccurred())
		Expect(view.UsesTime).To(BeTrue())
		src, err := RenderDataSource(view)
		Expect(err).NotTo(HaveOccurred())
		_, err = format.Source(src)
		Expect(err).NotTo(HaveOccurred(), "rendered output must already be gofmt-canonical Go:\n%s", src)
		expectSource(string(src),
			`"time"`,
			`"owner_ids": schema.SetAttribute{`,
			`ownerIdsValue := int64(ownerIdsElement)`,
			`types.SetValueFrom(ctx, types.Int64Type, ownerIdsElements)`,
			`windowsValue := windowsElement.Format(time.RFC3339Nano)`,
			`operationsValue := string(operationsElement)`,
			`types.MapValueFrom(ctx, types.Int64Type, *counts)`,
		)
	})
})
