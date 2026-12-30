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
		eventPipelineVrlProcessorAttr: {VrlProcessor: &eventPipelineVrlProcessorModel{
			Name:      name,
			IsEnabled: enabled,
			Script:    types.StringValue(".title = upcase(string!(.title))\n"),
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
			if !strings.Contains(detail, tc.wantError) || !strings.Contains(detail, "Exactly one of the 12 processor types must be set") {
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

// The API returns an omitted category filter as {"query":""}, and drops empty samples and
// processor names. Those must read back as null.
func TestEventPipelineProcessorsAPIEmptyValuesReadAsNull(t *testing.T) {
	body := `[` +
		`{"type":"category-processor","is_enabled":false,"target":"t","categories":[{"name":"low","filter":{"query":""}},{"name":"all","filter":{"query":"*"}}]},` +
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
	if categories[0].Name.ValueString() != "low" || categories[0].Filter != nil {
		t.Errorf("expected name to be kept and a null filter, got %+v", categories[0])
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
	// The API rejects a category without a name and a category processor without categories.
	categoryName := categories.NestedObject.Attributes["name"].(schema.StringAttribute)
	if !categoryName.Required || !stringErrors(categoryName, "") || stringErrors(categoryName, "high") {
		t.Error("category name: expected a required, non-empty name")
	}
	categoriesErrors := func(n int) bool {
		elemType := categories.NestedObject.Type().(types.ObjectType)
		elems := make([]attr.Value, n)
		for i := range elems {
			elems[i] = types.ObjectNull(elemType.AttrTypes)
		}
		resp := &validator.ListResponse{}
		for _, v := range categories.Validators {
			v.ValidateList(ctx, validator.ListRequest{Path: path.Root("categories"), ConfigValue: types.ListValueMust(elemType, elems)}, resp)
		}
		return resp.Diagnostics.HasError()
	}
	if !categoriesErrors(0) || categoriesErrors(1) {
		t.Error("categories: expected an empty list to be rejected")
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

func TestEventPipelineVrlScriptValidators(t *testing.T) {
	strAttr := eventPipelineNestedAttribute(t, eventPipelineVrlProcessorAttr, "script").(schema.StringAttribute)
	for _, tc := range []struct {
		name      string
		script    string
		wantError bool
	}{
		{"one char", ".", false},
		{"surrounded by blanks", " \n\t. \n", false},
		{"max bytes", strings.Repeat("a", 9997), false},
		{"max bytes multibyte", strings.Repeat("é", 4998), false},
		{"over max bytes", strings.Repeat("a", 9998), true},
		{"over max bytes multibyte", strings.Repeat("é", 4999), true},
		{"empty", "", true},
		{"blank", " \n\t\r", true},
		{"control chars only", "\x00\x1f", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			for _, v := range strAttr.Validators {
				v.ValidateString(context.Background(), validator.StringRequest{
					Path:        path.Root("script"),
					ConfigValue: types.StringValue(tc.script),
				}, resp)
			}
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("wantError=%v, got %v", tc.wantError, resp.Diagnostics)
			}
		})
	}
}

func TestEventPipelineVrlProcessorWireFormat(t *testing.T) {
	models := fullEventPipelineProcessorModels()
	_, body := roundTripEventPipelineProcessors(t, []eventPipelineProcessorModel{models[eventPipelineVrlProcessorAttr]})
	want := `[{"is_enabled":true,"name":"my processor","script":".title = upcase(string!(.title))\n","type":"vrl-processor"}]`
	if body != want {
		t.Fatalf("unexpected wire format\n got: %s\nwant: %s", body, want)
	}
}

func fullEventPipelineModel() eventPipelineModel {
	models := fullEventPipelineProcessorModels()
	processors := make([]eventPipelineProcessorModel, 0, len(eventPipelineProcessorTypes))
	for _, processorType := range eventPipelineProcessorTypes {
		processors = append(processors, models[processorType])
	}
	return eventPipelineModel{
		ID:          types.StringValue("abc-123"),
		Name:        types.StringValue("my pipeline"),
		IsEnabled:   types.BoolValue(true),
		Description: types.StringValue("my description"),
		Tags:        types.SetValueMust(types.StringType, []attr.Value{types.StringValue("team:a"), types.StringValue("env:prod")}),
		Filter:      &eventPipelineFilterModel{Query: types.StringValue("source:nagios")},
		Processors:  processors,
		IsReadOnly:  types.BoolUnknown(),
	}
}

func marshalEventPipelineAttributes(t *testing.T, body interface{}) map[string]interface{} {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded struct {
		Data struct {
			ID         string                 `json:"id"`
			Type       string                 `json:"type"`
			Attributes map[string]interface{} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Data.Type != "event_pipeline" {
		t.Fatalf("unexpected type in %s", raw)
	}
	decoded.Data.Attributes["_id"] = decoded.Data.ID
	return decoded.Data.Attributes
}

func checkFullEventPipelineAttributes(t *testing.T, attributes map[string]interface{}) {
	t.Helper()
	if attributes["name"] != "my pipeline" || attributes["is_enabled"] != true || attributes["description"] != "my description" {
		t.Errorf("unexpected scalar attributes: %v", attributes)
	}
	if filter, _ := attributes["filter"].(map[string]interface{}); filter["query"] != "source:nagios" {
		t.Errorf("unexpected filter: %v", attributes["filter"])
	}
	if tags, _ := attributes["tags"].([]interface{}); len(tags) != 2 {
		t.Errorf("unexpected tags: %v", attributes["tags"])
	}
	processors, _ := attributes["processors"].([]interface{})
	if len(processors) != len(eventPipelineProcessorTypes) {
		t.Fatalf("expected %d processors, got %v", len(eventPipelineProcessorTypes), attributes["processors"])
	}
	if first, _ := processors[0].(map[string]interface{}); first["type"] != "grok-parser" {
		t.Errorf("processors out of order: %v", processors[0])
	}
}

func TestEventPipelineBuildCreateRequest(t *testing.T) {
	ctx := context.Background()
	m := fullEventPipelineModel()
	body, diags := buildEventPipelineCreateRequest(ctx, &m)
	if diags.HasError() {
		t.Fatalf("build: %v", diags)
	}
	attributes := marshalEventPipelineAttributes(t, body)
	checkFullEventPipelineAttributes(t, attributes)
	if attributes["_id"] != "" {
		t.Errorf("create request must not carry an id, got %v", attributes["_id"])
	}

	t.Run("omitted optional attributes", func(t *testing.T) {
		m := eventPipelineModel{
			Name:        types.StringValue("minimal"),
			IsEnabled:   types.BoolValue(false),
			Description: types.StringNull(),
			Tags:        types.SetNull(types.StringType),
		}
		body, diags := buildEventPipelineCreateRequest(ctx, &m)
		if diags.HasError() {
			t.Fatalf("build: %v", diags)
		}
		attributes := marshalEventPipelineAttributes(t, body)
		delete(attributes, "_id")
		want := map[string]interface{}{"name": "minimal", "is_enabled": false}
		if !reflect.DeepEqual(attributes, want) {
			t.Errorf("got %v, want %v", attributes, want)
		}
	})
}

func TestEventPipelineBuildUpdateRequest(t *testing.T) {
	ctx := context.Background()
	m := fullEventPipelineModel()
	body, diags := buildEventPipelineUpdateRequest(ctx, &m)
	if diags.HasError() {
		t.Fatalf("build: %v", diags)
	}
	attributes := marshalEventPipelineAttributes(t, body)
	checkFullEventPipelineAttributes(t, attributes)
	if attributes["_id"] != "abc-123" {
		t.Errorf("unexpected id %v", attributes["_id"])
	}

	t.Run("explicit empty values are sent", func(t *testing.T) {
		m := eventPipelineModel{
			ID:          types.StringValue("abc-123"),
			Name:        types.StringValue("empty"),
			IsEnabled:   types.BoolValue(false),
			Description: types.StringValue(""),
			Tags:        types.SetValueMust(types.StringType, []attr.Value{}),
			Processors:  []eventPipelineProcessorModel{},
		}
		body, diags := buildEventPipelineUpdateRequest(ctx, &m)
		if diags.HasError() {
			t.Fatalf("build: %v", diags)
		}
		attributes := marshalEventPipelineAttributes(t, body)
		if attributes["description"] != "" {
			t.Errorf("expected empty description, got %v", attributes)
		}
		for _, key := range []string{"tags", "processors"} {
			if v, ok := attributes[key].([]interface{}); !ok || len(v) != 0 {
				t.Errorf("expected empty %s, got %v", key, attributes[key])
			}
		}
	})
}

func eventPipelineResponseFromRequest(t *testing.T, body datadogV2.EventPipelineCreateRequest, id string, isReadOnly bool) datadogV2.EventPipelineResponse {
	t.Helper()
	a := body.Data.Attributes
	filter := datadogV2.EventPipelineFilter{}
	if a.Filter != nil {
		filter = *a.Filter
	}
	attributes := datadogV2.NewEventPipelineAttributes(a.GetDescription(), filter, a.GetIsEnabled(), isReadOnly, a.Name, a.Processors, a.Tags)
	resp := datadogV2.NewEventPipelineResponse(*datadogV2.NewEventPipelineData(*attributes, id, datadogV2.EVENTPIPELINETYPE_EVENT_PIPELINE))
	// Round-trip through JSON so the response looks like one decoded from the API.
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded datadogV2.EventPipelineResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return decoded
}

func TestEventPipelineSetStateFromResponse(t *testing.T) {
	ctx := context.Background()
	plan := fullEventPipelineModel()
	body, diags := buildEventPipelineCreateRequest(ctx, &plan)
	if diags.HasError() {
		t.Fatalf("build: %v", diags)
	}
	resp := eventPipelineResponseFromRequest(t, body, "new-id", true)

	state := plan
	if diags := setEventPipelineState(ctx, &state, resp); diags.HasError() {
		t.Fatalf("set state: %v", diags)
	}
	want := fullEventPipelineModel()
	want.ID = types.StringValue("new-id")
	want.IsReadOnly = types.BoolValue(true)
	if !reflect.DeepEqual(state, want) {
		t.Fatalf("state mismatch\n got: %+v\nwant: %+v", state, want)
	}

	// Import: the prior state only holds the id, and the mapping must give the same result.
	imported := eventPipelineModel{ID: types.StringValue("new-id"), Tags: types.SetNull(types.StringType)}
	if diags := setEventPipelineState(ctx, &imported, resp); diags.HasError() {
		t.Fatalf("set state: %v", diags)
	}
	if !reflect.DeepEqual(imported, want) {
		t.Fatalf("imported state mismatch\n got: %+v\nwant: %+v", imported, want)
	}
}

func emptyEventPipelineResponse(t *testing.T) datadogV2.EventPipelineResponse {
	t.Helper()
	var resp datadogV2.EventPipelineResponse
	raw := `{"data":{"id":"p1","type":"event_pipeline","attributes":{"name":"p","is_enabled":false,"is_read_only":false,` +
		`"description":"","filter":{},"tags":[],"processors":[]}}}`
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp
}

func TestEventPipelineSetStateNullVersusEmpty(t *testing.T) {
	ctx := context.Background()
	resp := emptyEventPipelineResponse(t)

	t.Run("omitted attributes stay null", func(t *testing.T) {
		m := eventPipelineModel{
			ID:          types.StringValue("p1"),
			Description: types.StringNull(),
			Tags:        types.SetNull(types.StringType),
		}
		if diags := setEventPipelineState(ctx, &m, resp); diags.HasError() {
			t.Fatalf("set state: %v", diags)
		}
		if !m.Description.IsNull() || !m.Tags.IsNull() || m.Filter != nil || m.Processors != nil {
			t.Fatalf("expected null optional attributes, got %+v", m)
		}
	})

	t.Run("explicit empty values are kept", func(t *testing.T) {
		m := eventPipelineModel{
			ID:          types.StringValue("p1"),
			Description: types.StringValue(""),
			Tags:        types.SetValueMust(types.StringType, []attr.Value{}),
			Filter:      &eventPipelineFilterModel{Query: types.StringValue("")},
			Processors:  []eventPipelineProcessorModel{},
		}
		if diags := setEventPipelineState(ctx, &m, resp); diags.HasError() {
			t.Fatalf("set state: %v", diags)
		}
		if m.Description.IsNull() || m.Description.ValueString() != "" {
			t.Errorf("expected empty description, got %v", m.Description)
		}
		if m.Tags.IsNull() || len(m.Tags.Elements()) != 0 {
			t.Errorf("expected empty tags, got %v", m.Tags)
		}
		if m.Filter == nil || m.Filter.Query.ValueString() != "" {
			t.Errorf("expected empty filter query, got %+v", m.Filter)
		}
		if m.Processors == nil || len(m.Processors) != 0 {
			t.Errorf("expected empty processors, got %+v", m.Processors)
		}
	})
}

func TestEventPipelineOptionalHelpers(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		v     string
		prior types.String
		want  types.String
	}{
		{"empty, prior null", "", types.StringNull(), types.StringNull()},
		{"empty, prior empty", "", types.StringValue(""), types.StringValue("")},
		{"empty, prior set", "", types.StringValue("old"), types.StringValue("")},
		{"set, prior null", "new", types.StringNull(), types.StringValue("new")},
	} {
		if got := eventPipelineOptionalString(tc.v, tc.prior); !got.Equal(tc.want) {
			t.Errorf("string %s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	emptySet := types.SetValueMust(types.StringType, []attr.Value{})
	oneTag := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("a")})
	for _, tc := range []struct {
		name  string
		v     []string
		prior types.Set
		want  types.Set
	}{
		{"nil, prior null", nil, types.SetNull(types.StringType), types.SetNull(types.StringType)},
		{"empty, prior null", []string{}, types.SetNull(types.StringType), types.SetNull(types.StringType)},
		{"empty, prior empty", []string{}, emptySet, emptySet},
		{"empty, prior set", []string{}, oneTag, emptySet},
		{"set, prior null", []string{"a"}, types.SetNull(types.StringType), oneTag},
	} {
		got, diags := eventPipelineOptionalStringSet(ctx, tc.v, tc.prior)
		if diags.HasError() || !got.Equal(tc.want) {
			t.Errorf("set %s: got %v (%v), want %v", tc.name, got, diags, tc.want)
		}
	}

	query := "source:nagios"
	if got := eventPipelineOptionalFilter(datadogV2.EventPipelineFilter{}, nil); got != nil {
		t.Errorf("filter: expected nil, got %+v", got)
	}
	if got := eventPipelineOptionalFilter(datadogV2.EventPipelineFilter{Query: &query}, nil); got == nil || got.Query.ValueString() != query {
		t.Errorf("filter: expected %q, got %+v", query, got)
	}

	if got := eventPipelineOptionalProcessors([]eventPipelineProcessorModel{}, nil); got != nil {
		t.Errorf("processors: expected nil, got %+v", got)
	}
	if got := eventPipelineOptionalProcessors(nil, []eventPipelineProcessorModel{}); got == nil || len(got) != 0 {
		t.Errorf("processors: expected empty, got %+v", got)
	}
}

func TestEventPipelineUnsupportedProcessor(t *testing.T) {
	ctx := context.Background()
	var resp datadogV2.EventPipelineResponse
	raw := `{"data":{"id":"p1","type":"event_pipeline","attributes":{"name":"p","is_enabled":true,"is_read_only":false,` +
		`"description":"","filter":{"query":"*"},"tags":[],"processors":[` +
		`{"type":"date-remapper","sources":["timestamp"]},{"type":"pipeline","name":"nested","filter":{"query":"*"},"processors":[]}]}}}`
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	m := eventPipelineModel{ID: types.StringValue("p1"), Tags: types.SetNull(types.StringType)}
	diags := setEventPipelineState(ctx, &m, resp)
	if len(diags.Errors()) != 1 {
		t.Fatalf("expected one error, got %v", diags)
	}
	detail := diags.Errors()[0].Detail()
	if !strings.Contains(detail, `Event pipeline "p1"`) || !strings.Contains(detail, `index 1 (type "pipeline")`) {
		t.Fatalf("unexpected error detail: %s", detail)
	}
}
