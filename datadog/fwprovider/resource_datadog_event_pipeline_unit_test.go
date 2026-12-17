package fwprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func testStringList(values ...string) types.List {
	elems := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elems = append(elems, types.StringValue(v))
	}
	return types.ListValueMust(types.StringType, elems)
}

// fullEventPipelineProcessorModels returns one processors entry per processor type, with
// every attribute set to a non-default value.
func fullEventPipelineProcessorModels() map[string]eventPipelineProcessorModel {
	name := types.StringValue("my processor")
	enabled := types.BoolValue(true)
	return map[string]eventPipelineProcessorModel{
		eventPipelineGrokParserAttr: {GrokParser: &eventPipelineGrokParserModel{
			Name:      name,
			IsEnabled: enabled,
			Source:    types.StringValue("msg"),
			Samples:   testStringList("user=john", "user=jane"),
			Grok: &eventPipelineGrokParserRulesModel{
				SupportRules: types.StringValue("word [a-z]+"),
				MatchRules:   types.StringValue("rule user=%{word:user}"),
			},
		}},
		eventPipelineAttributeRemapperAttr: {AttributeRemapper: &eventPipelineAttributeRemapperModel{
			Name:               name,
			IsEnabled:          enabled,
			Sources:            testStringList("db.instance", "database"),
			SourceType:         types.StringValue("tag"),
			Target:             types.StringValue("db"),
			TargetType:         types.StringValue("attribute"),
			TargetFormat:       types.StringValue("string"),
			PreserveSource:     types.BoolValue(true),
			OverrideOnConflict: types.BoolValue(true),
		}},
		eventPipelineCategoryProcessorAttr: {CategoryProcessor: &eventPipelineCategoryProcessorModel{
			Name:      name,
			IsEnabled: enabled,
			Target:    types.StringValue("severity"),
			Categories: []eventPipelineCategoryModel{
				{Name: types.StringValue("high"), Filter: &eventPipelineCategoryFilterModel{Query: types.StringValue("priority:p1")}},
				{Name: types.StringValue("low"), Filter: &eventPipelineCategoryFilterModel{Query: types.StringValue("*")}},
			},
		}},
		eventPipelineAggregationKeyProcessorAttr: {AggregationKeyProcessor: &eventPipelineAggregationKeyProcessorModel{
			Name:              name,
			IsEnabled:         enabled,
			Sources:           testStringList("@check.name", "host"),
			OverwriteExisting: types.BoolValue(true),
		}},
		eventPipelineArithmeticProcessorAttr: {ArithmeticProcessor: &eventPipelineArithmeticProcessorModel{
			Name:             name,
			IsEnabled:        enabled,
			Expression:       types.StringValue("end - start"),
			Target:           types.StringValue("duration"),
			IsReplaceMissing: types.BoolValue(true),
		}},
		eventPipelineDateRemapperAttr: {DateRemapper: &eventPipelineSourcesRemapperModel{
			Name: name, IsEnabled: enabled, Sources: testStringList("timestamp", "date"),
		}},
		eventPipelineLookupProcessorAttr: {LookupProcessor: &eventPipelineLookupProcessorModel{
			Name:          name,
			IsEnabled:     enabled,
			Source:        types.StringValue("env"),
			Target:        types.StringValue("env_name"),
			LookupTable:   testStringList("prod,Production", "stg,Staging"),
			DefaultLookup: types.StringValue("Unknown"),
		}},
		eventPipelineReferenceTableLookupProcessorAttr: {ReferenceTableLookupProcessor: &eventPipelineReferenceTableLookupProcessorModel{
			Name:                  name,
			IsEnabled:             enabled,
			Source:                types.StringValue("host"),
			Target:                types.StringValue("owner"),
			LookupEnrichmentTable: types.StringValue("host_owners"),
		}},
		eventPipelineServiceRemapperAttr: {ServiceRemapper: &eventPipelineSourcesRemapperModel{
			Name: name, IsEnabled: enabled, Sources: testStringList("app"),
		}},
		eventPipelineStatusRemapperAttr: {StatusRemapper: &eventPipelineSourcesRemapperModel{
			Name: name, IsEnabled: enabled, Sources: testStringList("level", "severity"),
		}},
		eventPipelineStringBuilderProcessorAttr: {StringBuilderProcessor: &eventPipelineStringBuilderProcessorModel{
			Name:             name,
			IsEnabled:        enabled,
			Template:         types.StringValue("%{service} on %{host}"),
			Target:           types.StringValue("summary"),
			IsReplaceMissing: types.BoolValue(true),
		}},
	}
}

func roundTripEventPipelineProcessors(t *testing.T, in []eventPipelineProcessorModel) ([]eventPipelineProcessorModel, string) {
	t.Helper()
	ctx := context.Background()

	apiProcessors, diags := expandEventPipelineProcessors(ctx, in)
	if diags.HasError() {
		t.Fatalf("expand: %v", diags)
	}
	body, err := json.Marshal(apiProcessors)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded []datadogV2.EventPipelineProcessor
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out, diags := flattenEventPipelineProcessors(ctx, decoded)
	if diags.HasError() {
		t.Fatalf("flatten: %v (json: %s)", diags, body)
	}
	return out, string(body)
}

func TestEventPipelineProcessorsRoundTrip(t *testing.T) {
	models := fullEventPipelineProcessorModels()
	if len(models) != len(eventPipelineProcessorTypes) {
		t.Fatalf("expected a model for each of the %d processor types, got %d", len(eventPipelineProcessorTypes), len(models))
	}

	for _, processorType := range eventPipelineProcessorTypes {
		t.Run(processorType, func(t *testing.T) {
			in := []eventPipelineProcessorModel{models[processorType]}
			out, body := roundTripEventPipelineProcessors(t, in)
			if !reflect.DeepEqual(in, out) {
				t.Fatalf("round trip mismatch\n  in: %+v\n out: %+v\njson: %s", in, out, body)
			}
		})
	}

	t.Run("all types in order", func(t *testing.T) {
		in := make([]eventPipelineProcessorModel, 0, len(eventPipelineProcessorTypes))
		for _, processorType := range eventPipelineProcessorTypes {
			in = append(in, models[processorType])
		}
		out, body := roundTripEventPipelineProcessors(t, in)
		if !reflect.DeepEqual(in, out) {
			t.Fatalf("round trip mismatch\njson: %s", body)
		}
	})
}

func TestEventPipelineProcessorsLookupVariantWireFormat(t *testing.T) {
	models := fullEventPipelineProcessorModels()
	for _, tc := range []struct {
		processorType string
		wantKey       string
	}{
		{eventPipelineLookupProcessorAttr, `"lookup_table"`},
		{eventPipelineReferenceTableLookupProcessorAttr, `"lookup_enrichment_table"`},
	} {
		_, body := roundTripEventPipelineProcessors(t, []eventPipelineProcessorModel{models[tc.processorType]})
		if !strings.Contains(body, `"type":"lookup-processor"`) || !strings.Contains(body, tc.wantKey) {
			t.Errorf("%s: unexpected JSON %s", tc.processorType, body)
		}
	}
}

func TestEventPipelineProcessorsOptionalNullsAndDefaults(t *testing.T) {
	in := []eventPipelineProcessorModel{
		{GrokParser: &eventPipelineGrokParserModel{
			Name:      types.StringNull(),
			IsEnabled: types.BoolNull(),
			Source:    types.StringNull(),
			Samples:   types.ListNull(types.StringType),
			Grok: &eventPipelineGrokParserRulesModel{
				SupportRules: types.StringNull(),
				MatchRules:   types.StringValue("rule %{word:user}"),
			},
		}},
		{LookupProcessor: &eventPipelineLookupProcessorModel{
			Name:          types.StringNull(),
			IsEnabled:     types.BoolNull(),
			Source:        types.StringValue("env"),
			Target:        types.StringValue("env_name"),
			LookupTable:   testStringList("prod,Production"),
			DefaultLookup: types.StringNull(),
		}},
	}
	out, body := roundTripEventPipelineProcessors(t, in)

	grok := out[0].GrokParser
	if !grok.Name.IsNull() || !grok.Samples.IsNull() {
		t.Errorf("expected null name and samples, got %+v (json: %s)", grok, body)
	}
	if grok.Source.ValueString() != "message" || grok.IsEnabled.ValueBool() || grok.Grok.SupportRules.ValueString() != "" {
		t.Errorf("expected API defaults, got %+v (json: %s)", grok, body)
	}
	lookup := out[1].LookupProcessor
	if !lookup.Name.IsNull() || !lookup.DefaultLookup.IsNull() {
		t.Errorf("expected null name and default_lookup, got %+v (json: %s)", lookup, body)
	}
}

func eventPipelineProcessorElementAttrTypes(t *testing.T) map[string]attr.Type {
	t.Helper()
	objType, ok := eventPipelineProcessorsAttribute().NestedObject.Type().(types.ObjectType)
	if !ok {
		t.Fatalf("unexpected nested object type")
	}
	return objType.AttrTypes
}

// buildEventPipelineProcessorObject builds a processors entry with the given processor types set.
func buildEventPipelineProcessorObject(t *testing.T, processorTypes ...string) types.Object {
	t.Helper()
	ctx := context.Background()
	attrTypes := eventPipelineProcessorElementAttrTypes(t)
	models := fullEventPipelineProcessorModels()

	values := make(map[string]attr.Value, len(attrTypes))
	for name, typ := range attrTypes {
		values[name] = types.ObjectNull(typ.(types.ObjectType).AttrTypes)
	}
	for _, processorType := range processorTypes {
		m := models[processorType]
		var nested interface{}
		switch processorType {
		case eventPipelineGrokParserAttr:
			nested = m.GrokParser
		case eventPipelineAttributeRemapperAttr:
			nested = m.AttributeRemapper
		case eventPipelineStringBuilderProcessorAttr:
			nested = m.StringBuilderProcessor
		default:
			t.Fatalf("unsupported processor type in test helper: %s", processorType)
		}
		v, diags := types.ObjectValueFrom(ctx, attrTypes[processorType].(types.ObjectType).AttrTypes, nested)
		if diags.HasError() {
			t.Fatalf("building %s: %v", processorType, diags)
		}
		values[processorType] = v
	}
	return types.ObjectValueMust(attrTypes, values)
}

func TestEventPipelineExactlyOneProcessorValidator(t *testing.T) {
	for _, tc := range []struct {
		name      string
		types     []string
		wantError string
	}{
		{"one type", []string{eventPipelineGrokParserAttr}, ""},
		{"two types", []string{eventPipelineGrokParserAttr, eventPipelineAttributeRemapperAttr}, "processors entry at index 2 sets 2 processor types (attribute_remapper, grok_parser)"},
		{"no type", nil, "processors entry at index 2 sets no processor type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.ObjectRequest{
				Path:        path.Root("processors").AtListIndex(2),
				ConfigValue: buildEventPipelineProcessorObject(t, tc.types...),
			}
			resp := &validator.ObjectResponse{}
			eventPipelineExactlyOneProcessorValidator{}.ValidateObject(context.Background(), req, resp)

			if tc.wantError == "" {
				if resp.Diagnostics.HasError() {
					t.Fatalf("unexpected error: %v", resp.Diagnostics)
				}
				return
			}
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error")
			}
			detail := resp.Diagnostics.Errors()[0].Detail()
			if !strings.Contains(detail, tc.wantError) || !strings.Contains(detail, "Exactly one of the 11 processor types must be set") {
				t.Fatalf("unexpected error detail: %s", detail)
			}
		})
	}
}

func eventPipelineNestedAttribute(t *testing.T, processorType, attrName string) schema.Attribute {
	t.Helper()
	nested, ok := eventPipelineProcessorsAttribute().NestedObject.Attributes[processorType].(schema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("%s is not a single nested attribute", processorType)
	}
	return nested.Attributes[attrName]
}

func TestEventPipelineAggregationKeySourcesSize(t *testing.T) {
	listAttr := eventPipelineNestedAttribute(t, eventPipelineAggregationKeyProcessorAttr, "sources").(schema.ListAttribute)

	for _, n := range []int{0, 1, 5, 6} {
		t.Run(fmt.Sprintf("%d sources", n), func(t *testing.T) {
			values := make([]string, n)
			for i := range values {
				values[i] = fmt.Sprintf("tag%d", i)
			}
			resp := &validator.ListResponse{}
			for _, v := range listAttr.Validators {
				v.ValidateList(context.Background(), validator.ListRequest{
					Path:        path.Root("sources"),
					ConfigValue: testStringList(values...),
				}, resp)
			}
			wantError := n == 0 || n > 5
			if resp.Diagnostics.HasError() != wantError {
				t.Fatalf("wantError=%v, got %v", wantError, resp.Diagnostics)
			}
		})
	}
}

func TestEventPipelineStringBuilderTemplateLength(t *testing.T) {
	strAttr := eventPipelineNestedAttribute(t, eventPipelineStringBuilderProcessorAttr, "template").(schema.StringAttribute)
	for _, n := range []int{256, 257} {
		resp := &validator.StringResponse{}
		for _, v := range strAttr.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("template"),
				ConfigValue: types.StringValue(strings.Repeat("a", n)),
			}, resp)
		}
		if resp.Diagnostics.HasError() != (n > 256) {
			t.Fatalf("template length %d: unexpected diagnostics %v", n, resp.Diagnostics)
		}
	}
}

// The API returns an omitted category name as "", an omitted category filter as
// {"query":""}, and drops empty samples and processor names. Those must read back as null.
func TestEventPipelineProcessorsAPIEmptyValuesReadAsNull(t *testing.T) {
	body := `[` +
		`{"type":"category-processor","is_enabled":false,"target":"t","categories":[{"name":"","filter":{"query":""}},{"name":"all","filter":{"query":"*"}}]},` +
		`{"type":"grok-parser","is_enabled":false,"source":"message","grok":{"support_rules":"","match_rules":"rule %{word:user}"}}` +
		`]`
	var decoded []datadogV2.EventPipelineProcessor
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out, diags := flattenEventPipelineProcessors(context.Background(), decoded)
	if diags.HasError() {
		t.Fatalf("flatten: %v", diags)
	}

	categories := out[0].CategoryProcessor.Categories
	if !categories[0].Name.IsNull() || categories[0].Filter != nil {
		t.Errorf("expected null name and filter, got %+v", categories[0])
	}
	if categories[1].Name.ValueString() != "all" || categories[1].Filter == nil || categories[1].Filter.Query.ValueString() != "*" {
		t.Errorf("expected name and filter to be kept, got %+v", categories[1])
	}
	if !out[0].CategoryProcessor.Name.IsNull() {
		t.Errorf("expected null processor name, got %v", out[0].CategoryProcessor.Name)
	}
	if !out[1].GrokParser.Samples.IsNull() || !out[1].GrokParser.Name.IsNull() {
		t.Errorf("expected null samples and name, got %+v", out[1].GrokParser)
	}
}

// Empty values are rejected because the API can't tell them apart from omitted ones.
func TestEventPipelineProcessorsRejectEmptyValues(t *testing.T) {
	ctx := context.Background()
	stringErrors := func(a schema.StringAttribute, v string) bool {
		resp := &validator.StringResponse{}
		for _, val := range a.Validators {
			val.ValidateString(ctx, validator.StringRequest{Path: path.Root("x"), ConfigValue: types.StringValue(v)}, resp)
		}
		return resp.Diagnostics.HasError()
	}

	name := eventPipelineNestedAttribute(t, eventPipelineGrokParserAttr, "name").(schema.StringAttribute)
	if !stringErrors(name, "") || stringErrors(name, "parse") {
		t.Error("processor name: expected only the empty string to be rejected")
	}

	categories := eventPipelineNestedAttribute(t, eventPipelineCategoryProcessorAttr, "categories").(schema.ListNestedAttribute)
	categoryName := categories.NestedObject.Attributes["name"].(schema.StringAttribute)
	if !stringErrors(categoryName, "") || stringErrors(categoryName, "high") {
		t.Error("category name: expected only the empty string to be rejected")
	}
	query := categories.NestedObject.Attributes["filter"].(schema.SingleNestedAttribute).Attributes["query"].(schema.StringAttribute)
	if !query.Required || !stringErrors(query, "") || stringErrors(query, "*") {
		t.Error("category filter query: expected a required, non-empty query")
	}

	samples := eventPipelineNestedAttribute(t, eventPipelineGrokParserAttr, "samples").(schema.ListAttribute)
	for _, n := range []int{0, 1, 5, 6} {
		values := make([]string, n)
		for i := range values {
			values[i] = fmt.Sprintf("user=u%d", i)
		}
		resp := &validator.ListResponse{}
		for _, v := range samples.Validators {
			v.ValidateList(ctx, validator.ListRequest{Path: path.Root("samples"), ConfigValue: testStringList(values...)}, resp)
		}
		if want := n == 0 || n > 5; resp.Diagnostics.HasError() != want {
			t.Errorf("%d samples: wantError=%v, got %v", n, want, resp.Diagnostics)
		}
	}
}
