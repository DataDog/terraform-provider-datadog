package emit

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

var _ = Describe("id argument conversion", func() {
	arg := func(goType string, schema *model.Schema) model.SDKArgument {
		return model.SDKArgument{Name: "thing_id", TFName: "id", GoType: goType, Location: "path", Schema: schema}
	}

	It("spells every conversion the model accepts", func() {
		for _, goType := range []string{"string", "uuid.UUID", "int", "int32", "int64", "float32", "float64", "bool"} {
			a := arg(goType, &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string"})
			Expect(model.SupportsIDConversion(a)).To(BeTrue(), goType)
			_, _, _, reason := sdkArgumentExpression("datadogV2", a)
			Expect(reason).To(BeEmpty(), goType)
		}
	})

	It("recovers a string enum through its validating constructor", func() {
		a := arg("ThingType", &model.Schema{Kind: model.SchemaKindPrimitive, Type: "string", Enum: []string{"a"}})
		expr, parsedVar, parseCall, reason := sdkArgumentExpression("datadogV2", a)
		Expect(reason).To(BeEmpty())
		Expect(expr).To(Equal("*" + parsedVar))
		Expect(parseCall).To(Equal("datadogV2.NewThingTypeFromValue(state.ID.ValueString())"))
	})

	It("rejects an enum whose constructor does not take a string, as the model does", func() {
		a := arg("ThingType", &model.Schema{Kind: model.SchemaKindPrimitive, Type: "integer", Enum: []string{"1"}})
		Expect(model.SupportsIDConversion(a)).To(BeFalse())
		_, _, _, reason := sdkArgumentExpression("datadogV2", a)
		Expect(reason).To(ContainSubstring("outside scalar-first support"))
	})

	It("parses narrow numeric ids at their own bit size", func() {
		a := arg("int32", &model.Schema{Kind: model.SchemaKindPrimitive, Type: "integer"})
		expr, parsedVar, parseCall, _ := sdkArgumentExpression("datadogV2", a)
		Expect(expr).To(Equal("int32(" + parsedVar + ")"))
		Expect(parseCall).To(Equal("strconv.ParseInt(state.ID.ValueString(), 10, 32)"))
	})
})
