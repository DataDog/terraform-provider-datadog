package fwprovider

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Terraform attribute names of the event pipeline processor types, in documentation order.
const (
	eventPipelineGrokParserAttr                    = "grok_parser"
	eventPipelineAttributeRemapperAttr             = "attribute_remapper"
	eventPipelineCategoryProcessorAttr             = "category_processor"
	eventPipelineAggregationKeyProcessorAttr       = "aggregation_key_processor"
	eventPipelineArithmeticProcessorAttr           = "arithmetic_processor"
	eventPipelineDateRemapperAttr                  = "date_remapper"
	eventPipelineLookupProcessorAttr               = "lookup_processor"
	eventPipelineReferenceTableLookupProcessorAttr = "reference_table_lookup_processor"
	eventPipelineServiceRemapperAttr               = "service_remapper"
	eventPipelineStatusRemapperAttr                = "status_remapper"
	eventPipelineStringBuilderProcessorAttr        = "string_builder_processor"
	eventPipelineVrlProcessorAttr                  = "vrl_processor"
)

var eventPipelineProcessorTypes = []string{
	eventPipelineGrokParserAttr,
	eventPipelineAttributeRemapperAttr,
	eventPipelineCategoryProcessorAttr,
	eventPipelineAggregationKeyProcessorAttr,
	eventPipelineArithmeticProcessorAttr,
	eventPipelineDateRemapperAttr,
	eventPipelineLookupProcessorAttr,
	eventPipelineReferenceTableLookupProcessorAttr,
	eventPipelineServiceRemapperAttr,
	eventPipelineStatusRemapperAttr,
	eventPipelineStringBuilderProcessorAttr,
	eventPipelineVrlProcessorAttr,
}

// Defaults defined by the API specification. They are mirrored in the schema so that
// omitting the attribute does not produce a perpetual diff.
const (
	eventPipelineDefaultGrokSource    = "message"
	eventPipelineDefaultRemapperField = "attribute"
	// The API's limit on a VRL script, in bytes.
	eventPipelineMaxVrlScriptBytes = 9997
)

// eventPipelineNonBlankRegexp matches a string with at least one character above U+0020, the
// API's definition of a non-blank VRL script.
var eventPipelineNonBlankRegexp = regexp.MustCompile(`[^\x00-\x20]`)

// Models

type eventPipelineProcessorModel struct {
	GrokParser                    *eventPipelineGrokParserModel                    `tfsdk:"grok_parser"`
	AttributeRemapper             *eventPipelineAttributeRemapperModel             `tfsdk:"attribute_remapper"`
	CategoryProcessor             *eventPipelineCategoryProcessorModel             `tfsdk:"category_processor"`
	AggregationKeyProcessor       *eventPipelineAggregationKeyProcessorModel       `tfsdk:"aggregation_key_processor"`
	ArithmeticProcessor           *eventPipelineArithmeticProcessorModel           `tfsdk:"arithmetic_processor"`
	DateRemapper                  *eventPipelineSourcesRemapperModel               `tfsdk:"date_remapper"`
	LookupProcessor               *eventPipelineLookupProcessorModel               `tfsdk:"lookup_processor"`
	ReferenceTableLookupProcessor *eventPipelineReferenceTableLookupProcessorModel `tfsdk:"reference_table_lookup_processor"`
	ServiceRemapper               *eventPipelineSourcesRemapperModel               `tfsdk:"service_remapper"`
	StatusRemapper                *eventPipelineSourcesRemapperModel               `tfsdk:"status_remapper"`
	StringBuilderProcessor        *eventPipelineStringBuilderProcessorModel        `tfsdk:"string_builder_processor"`
	VrlProcessor                  *eventPipelineVrlProcessorModel                  `tfsdk:"vrl_processor"`
}

type eventPipelineGrokParserModel struct {
	Name      types.String                       `tfsdk:"name"`
	IsEnabled types.Bool                         `tfsdk:"is_enabled"`
	Source    types.String                       `tfsdk:"source"`
	Samples   types.List                         `tfsdk:"samples"`
	Grok      *eventPipelineGrokParserRulesModel `tfsdk:"grok"`
}

type eventPipelineGrokParserRulesModel struct {
	SupportRules types.String `tfsdk:"support_rules"`
	MatchRules   types.String `tfsdk:"match_rules"`
}

type eventPipelineAttributeRemapperModel struct {
	Name               types.String `tfsdk:"name"`
	IsEnabled          types.Bool   `tfsdk:"is_enabled"`
	Sources            types.List   `tfsdk:"sources"`
	SourceType         types.String `tfsdk:"source_type"`
	Target             types.String `tfsdk:"target"`
	TargetType         types.String `tfsdk:"target_type"`
	TargetFormat       types.String `tfsdk:"target_format"`
	PreserveSource     types.Bool   `tfsdk:"preserve_source"`
	OverrideOnConflict types.Bool   `tfsdk:"override_on_conflict"`
}

type eventPipelineCategoryProcessorModel struct {
	Name       types.String                 `tfsdk:"name"`
	IsEnabled  types.Bool                   `tfsdk:"is_enabled"`
	Target     types.String                 `tfsdk:"target"`
	Categories []eventPipelineCategoryModel `tfsdk:"categories"`
}

type eventPipelineCategoryModel struct {
	Name   types.String                      `tfsdk:"name"`
	Filter *eventPipelineCategoryFilterModel `tfsdk:"filter"`
}

type eventPipelineCategoryFilterModel struct {
	Query types.String `tfsdk:"query"`
}

type eventPipelineAggregationKeyProcessorModel struct {
	Name              types.String `tfsdk:"name"`
	IsEnabled         types.Bool   `tfsdk:"is_enabled"`
	Sources           types.List   `tfsdk:"sources"`
	OverwriteExisting types.Bool   `tfsdk:"overwrite_existing"`
}

type eventPipelineArithmeticProcessorModel struct {
	Name             types.String `tfsdk:"name"`
	IsEnabled        types.Bool   `tfsdk:"is_enabled"`
	Expression       types.String `tfsdk:"expression"`
	Target           types.String `tfsdk:"target"`
	IsReplaceMissing types.Bool   `tfsdk:"is_replace_missing"`
}

// eventPipelineSourcesRemapperModel is shared by the date, service and status remappers.
type eventPipelineSourcesRemapperModel struct {
	Name      types.String `tfsdk:"name"`
	IsEnabled types.Bool   `tfsdk:"is_enabled"`
	Sources   types.List   `tfsdk:"sources"`
}

type eventPipelineLookupProcessorModel struct {
	Name          types.String `tfsdk:"name"`
	IsEnabled     types.Bool   `tfsdk:"is_enabled"`
	Source        types.String `tfsdk:"source"`
	Target        types.String `tfsdk:"target"`
	LookupTable   types.List   `tfsdk:"lookup_table"`
	DefaultLookup types.String `tfsdk:"default_lookup"`
}

type eventPipelineReferenceTableLookupProcessorModel struct {
	Name                  types.String `tfsdk:"name"`
	IsEnabled             types.Bool   `tfsdk:"is_enabled"`
	Source                types.String `tfsdk:"source"`
	Target                types.String `tfsdk:"target"`
	LookupEnrichmentTable types.String `tfsdk:"lookup_enrichment_table"`
}

type eventPipelineStringBuilderProcessorModel struct {
	Name             types.String `tfsdk:"name"`
	IsEnabled        types.Bool   `tfsdk:"is_enabled"`
	Template         types.String `tfsdk:"template"`
	Target           types.String `tfsdk:"target"`
	IsReplaceMissing types.Bool   `tfsdk:"is_replace_missing"`
}

type eventPipelineVrlProcessorModel struct {
	Name      types.String `tfsdk:"name"`
	IsEnabled types.Bool   `tfsdk:"is_enabled"`
	Script    types.String `tfsdk:"script"`
}

// Schema

func eventPipelineProcessorsAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Description: "The ordered list of processors applied to events that match the pipeline filter. " +
			"Each entry must set exactly one processor type. Omit it for a pipeline without processors; an empty list isn't accepted.",
		Optional: true,
		Validators: []validator.List{
			listvalidator.SizeAtLeast(1),
		},
		NestedObject: schema.NestedAttributeObject{
			Validators: []validator.Object{eventPipelineExactlyOneProcessorValidator{}},
			Attributes: map[string]schema.Attribute{
				eventPipelineGrokParserAttr: schema.SingleNestedAttribute{
					Description: "Grok parser, which extracts attributes from a semi-structured text attribute using grok rules.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"source": schema.StringAttribute{
							Description: "Name of the event attribute to parse.",
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(eventPipelineDefaultGrokSource),
						},
						"samples": schema.ListAttribute{
							Description: "List of sample events used to test the grok parser. At most 5 samples. Omit it for no samples; an empty list isn't accepted.",
							ElementType: types.StringType,
							Optional:    true,
							Validators:  []validator.List{listvalidator.SizeBetween(1, 5)},
						},
						"grok": schema.SingleNestedAttribute{
							Description: "The grok rules of the parser.",
							Required:    true,
							Attributes: map[string]schema.Attribute{
								"support_rules": schema.StringAttribute{
									Description: "Support rules for the grok parser, separated by a new line.",
									Optional:    true,
									Computed:    true,
									Default:     stringdefault.StaticString(""),
								},
								"match_rules": schema.StringAttribute{
									Description: "Match rules for the grok parser, separated by a new line.",
									Required:    true,
								},
							},
						},
					},
				},
				eventPipelineAttributeRemapperAttr: schema.SingleNestedAttribute{
					Description: "Attribute remapper, which remaps one or more source attributes or tags to a target attribute or tag.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"sources": schema.ListAttribute{
							Description: "List of source attributes or tags.",
							ElementType: types.StringType,
							Required:    true,
						},
						"source_type": schema.StringAttribute{
							Description: "Defines whether the sources are event `attribute`s or `tag`s.",
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(eventPipelineDefaultRemapperField),
						},
						"target": schema.StringAttribute{
							Description: "Final attribute or tag name to remap the sources to.",
							Required:    true,
						},
						"target_type": schema.StringAttribute{
							Description: "Defines whether the target is an event `attribute` or `tag`.",
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(eventPipelineDefaultRemapperField),
						},
						"target_format": schema.StringAttribute{
							Description: "If the `target_type` is `attribute`, try to cast the value to this type. If the cast is not possible, the original type is kept. " +
								"Must not be set when `target_type` is `tag`.",
							Optional: true,
							Validators: []validator.String{
								stringvalidator.OneOf(eventPipelineAttributeRemapperTargetFormats()...),
							},
						},
						"preserve_source": schema.BoolAttribute{
							Description: "Whether to preserve the remapped source element instead of removing it.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
						"override_on_conflict": schema.BoolAttribute{
							Description: "Whether to override the target element if it is already set.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
					},
				},
				eventPipelineCategoryProcessorAttr: schema.SingleNestedAttribute{
					Description: "Category processor, which assigns a value to the target attribute based on the first category whose filter matches the event.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"target": schema.StringAttribute{
							Description: "Name of the target attribute whose value is defined by the matching category.",
							Required:    true,
						},
						"categories": schema.ListNestedAttribute{
							Description: "List of categories, each with a filter and the value to assign to events that match it.",
							Required:    true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"name": schema.StringAttribute{
										Description: "Value to assign to the target attribute when the category filter matches. Omit it for no value; an empty string isn't accepted.",
										Optional:    true,
										Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
									},
									"filter": schema.SingleNestedAttribute{
										Description: "Filter that selects the events that belong to the category. Omit it for no filter; the API stores an omitted filter as an empty query.",
										Optional:    true,
										Attributes: map[string]schema.Attribute{
											"query": schema.StringAttribute{
												Description: "The event search query that selects the events that belong to the category. An empty query isn't accepted; omit `filter` instead.",
												Required:    true,
												Validators:  []validator.String{stringvalidator.LengthBetween(1, 5000)},
											},
										},
									},
								},
							},
						},
					},
				},
				eventPipelineAggregationKeyProcessorAttr: schema.SingleNestedAttribute{
					Description: "Aggregation key processor, which computes the event aggregation key from the values of event attributes and tags.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"sources": schema.ListAttribute{
							Description: "Event attributes and tags whose values are hashed into the aggregation key. " +
								"Prefix a value with `@` to use an event attribute (for example `@check.name`); any other value is a tag key (for example `host`). " +
								"Between 1 and 5 sources.",
							ElementType: types.StringType,
							Required:    true,
							Validators:  []validator.List{listvalidator.SizeBetween(1, 5)},
						},
						"overwrite_existing": schema.BoolAttribute{
							Description: "Whether to replace an aggregation key the event already has. If `false`, events that already have an aggregation key are left unchanged.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
					},
				},
				eventPipelineArithmeticProcessorAttr: schema.SingleNestedAttribute{
					Description: "Arithmetic processor, which stores the result of a formula over event attributes in a target attribute.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"expression": schema.StringAttribute{
							Description: "Arithmetic operation between one or more event attributes.",
							Required:    true,
						},
						"target": schema.StringAttribute{
							Description: "Name of the attribute that contains the result of the arithmetic operation.",
							Required:    true,
						},
						"is_replace_missing": schema.BoolAttribute{
							Description: "If `true`, replaces all missing attributes in `expression` with `0`. If `false`, skips the operation when an attribute is missing.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
					},
				},
				eventPipelineDateRemapperAttr: eventPipelineSourcesRemapperAttribute(
					"Date remapper, which defines the event timestamp from one of the source attributes.",
					"List of source attributes, in order of precedence.",
				),
				eventPipelineLookupProcessorAttr: schema.SingleNestedAttribute{
					Description: "Lookup processor, which maps the value of a source attribute to a target attribute using a static mapping table.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"source": schema.StringAttribute{
							Description: "Source attribute used to perform the lookup.",
							Required:    true,
						},
						"target": schema.StringAttribute{
							Description: "Name of the attribute that contains the corresponding value in the mapping table, or `default_lookup` if the value is not found.",
							Required:    true,
						},
						"lookup_table": schema.ListAttribute{
							Description: "Mapping table of source values and their associated target values, formatted as `[\"source_key1,target_value1\", \"source_key2,target_value2\"]`.",
							ElementType: types.StringType,
							Required:    true,
						},
						"default_lookup": schema.StringAttribute{
							Description: "Value to set the target attribute to if the source value is not found in the mapping table.",
							Optional:    true,
						},
					},
				},
				eventPipelineReferenceTableLookupProcessorAttr: schema.SingleNestedAttribute{
					Description: "Reference table lookup processor, which maps the value of a source attribute to a target attribute using a Reference Table.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"source": schema.StringAttribute{
							Description: "Source attribute used to perform the lookup.",
							Required:    true,
						},
						"target": schema.StringAttribute{
							Description: "Name of the attribute that contains the corresponding value from the Reference Table.",
							Required:    true,
						},
						"lookup_enrichment_table": schema.StringAttribute{
							Description: "Name of the Reference Table that maps source values to target values.",
							Required:    true,
						},
					},
				},
				eventPipelineServiceRemapperAttr: eventPipelineSourcesRemapperAttribute(
					"Service remapper, which defines the event service from one of the source attributes.",
					"List of source attributes, in order of precedence.",
				),
				eventPipelineStatusRemapperAttr: eventPipelineSourcesRemapperAttribute(
					"Status remapper, which defines the event status from one of the source attributes.",
					"List of source attributes, in order of precedence.",
				),
				eventPipelineStringBuilderProcessorAttr: schema.SingleNestedAttribute{
					Description: "String builder processor, which stores the result of a template over event attributes and raw text in a target attribute.",
					Optional:    true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"template": schema.StringAttribute{
							Description: "A formula with one or more attributes and raw text. At most 256 characters.",
							Required:    true,
							Validators:  []validator.String{stringvalidator.LengthAtMost(256)},
						},
						"target": schema.StringAttribute{
							Description: "Name of the attribute that contains the result of the template.",
							Required:    true,
						},
						"is_replace_missing": schema.BoolAttribute{
							Description: "If `true`, replaces all missing attributes in `template` with an empty string. If `false`, skips the operation when an attribute is missing.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
					},
				},
				eventPipelineVrlProcessorAttr: schema.SingleNestedAttribute{
					Description: "VRL processor, which transforms events with a [Vector Remap Language (VRL)](https://vector.dev/docs/reference/vrl/) program. " +
						"Available only to organizations that have it enabled; for other organizations, the API rejects pipelines that contain it. " +
						"The script is compiled when the pipeline is saved, and the API rejects scripts that don't compile or that write to or delete reserved event fields.",
					Optional: true,
					Attributes: map[string]schema.Attribute{
						"name":       eventPipelineProcessorNameAttribute(),
						"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
						"script": schema.StringAttribute{
							Description: "The VRL program to run against each matching event. At most 9997 bytes.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtMost(eventPipelineMaxVrlScriptBytes),
								stringvalidator.RegexMatches(eventPipelineNonBlankRegexp, "must contain a non-blank character"),
							},
						},
					},
				},
			},
		},
	}
}

func eventPipelineProcessorNameAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Description: "Name of the processor. Omit it for no name; an empty string isn't accepted.",
		Optional:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
	}
}

func eventPipelineProcessorIsEnabledAttribute() schema.BoolAttribute {
	return schema.BoolAttribute{
		Description: "Whether the processor is enabled.",
		Optional:    true,
		Computed:    true,
		Default:     booldefault.StaticBool(false),
	}
}

func eventPipelineSourcesRemapperAttribute(description, sourcesDescription string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: description,
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			"name":       eventPipelineProcessorNameAttribute(),
			"is_enabled": eventPipelineProcessorIsEnabledAttribute(),
			"sources": schema.ListAttribute{
				Description: sourcesDescription,
				ElementType: types.StringType,
				Required:    true,
			},
		},
	}
}

func eventPipelineAttributeRemapperTargetFormats() []string {
	var f datadogV2.EventPipelineAttributeRemapperTargetFormat
	allowed := f.GetAllowedValues()
	formats := make([]string, 0, len(allowed))
	for _, v := range allowed {
		formats = append(formats, string(v))
	}
	return formats
}

// Validator

var _ validator.Object = eventPipelineExactlyOneProcessorValidator{}

// eventPipelineExactlyOneProcessorValidator validates that a processors entry sets exactly
// one processor type.
type eventPipelineExactlyOneProcessorValidator struct{}

func (v eventPipelineExactlyOneProcessorValidator) Description(_ context.Context) string {
	return "exactly one of " + strings.Join(eventPipelineProcessorTypes, ", ") + " must be set"
}

func (v eventPipelineExactlyOneProcessorValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v eventPipelineExactlyOneProcessorValidator) ValidateObject(ctx context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var set []string
	hasUnknown := false
	for name, attr := range req.ConfigValue.Attributes() {
		if attr.IsUnknown() {
			hasUnknown = true
			continue
		}
		if !attr.IsNull() {
			set = append(set, name)
		}
	}
	sort.Strings(set)

	entry := "processors entry"
	if step, _ := req.Path.Steps().LastStep(); step != nil {
		if idx, ok := step.(path.PathStepElementKeyInt); ok {
			entry = fmt.Sprintf("processors entry at index %d", int64(idx))
		}
	}
	allowed := strings.Join(eventPipelineProcessorTypes, ", ")

	switch {
	case len(set) == 0 && !hasUnknown:
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Missing event pipeline processor type",
			fmt.Sprintf("The %s sets no processor type. Exactly one of the %d processor types must be set: %s.",
				entry, len(eventPipelineProcessorTypes), allowed),
		)
	case len(set) > 1:
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Multiple event pipeline processor types",
			fmt.Sprintf("The %s sets %d processor types (%s). Exactly one of the %d processor types must be set: %s.",
				entry, len(set), strings.Join(set, ", "), len(eventPipelineProcessorTypes), allowed),
		)
	}
}

// Expand: Terraform model -> API

func expandEventPipelineProcessors(ctx context.Context, models []eventPipelineProcessorModel) ([]datadogV2.EventPipelineProcessor, diag.Diagnostics) {
	var diags diag.Diagnostics
	processors := make([]datadogV2.EventPipelineProcessor, 0, len(models))
	for i, m := range models {
		p, d := expandEventPipelineProcessor(ctx, m)
		diags.Append(d...)
		if d.HasError() {
			continue
		}
		if p == nil {
			diags.AddError("Invalid event pipeline processor",
				fmt.Sprintf("The processors entry at index %d sets no processor type.", i))
			continue
		}
		processors = append(processors, *p)
	}
	return processors, diags
}

func expandEventPipelineProcessor(ctx context.Context, m eventPipelineProcessorModel) (*datadogV2.EventPipelineProcessor, diag.Diagnostics) {
	var diags diag.Diagnostics
	var p datadogV2.EventPipelineProcessor

	switch {
	case m.GrokParser != nil:
		src := m.GrokParser
		rules := datadogV2.EventPipelineGrokParserRules{}
		if src.Grok != nil {
			rules.MatchRules = src.Grok.MatchRules.ValueString()
			rules.SupportRules = eventPipelineStringPointer(src.Grok.SupportRules)
		}
		source := eventPipelineDefaultGrokSource
		if v := eventPipelineStringPointer(src.Source); v != nil {
			source = *v
		}
		out := datadogV2.NewEventPipelineGrokParser(rules, source, datadogV2.EVENTPIPELINEGROKPARSERTYPE_GROK_PARSER)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		out.Samples = expandEventPipelineStringList(ctx, src.Samples, &diags)
		p = datadogV2.EventPipelineGrokParserAsEventPipelineProcessor(out)

	case m.AttributeRemapper != nil:
		src := m.AttributeRemapper
		out := datadogV2.NewEventPipelineAttributeRemapper(
			eventPipelineRequiredStringList(ctx, src.Sources, &diags),
			src.Target.ValueString(),
			datadogV2.EVENTPIPELINEATTRIBUTEREMAPPERTYPE_ATTRIBUTE_REMAPPER,
		)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		out.SourceType = eventPipelineStringPointer(src.SourceType)
		out.TargetType = eventPipelineStringPointer(src.TargetType)
		if v := eventPipelineStringPointer(src.TargetFormat); v != nil {
			format := datadogV2.EventPipelineAttributeRemapperTargetFormat(*v)
			out.TargetFormat = &format
		}
		out.PreserveSource = eventPipelineBoolPointer(src.PreserveSource)
		out.OverrideOnConflict = eventPipelineBoolPointer(src.OverrideOnConflict)
		p = datadogV2.EventPipelineAttributeRemapperAsEventPipelineProcessor(out)

	case m.CategoryProcessor != nil:
		src := m.CategoryProcessor
		categories := make([]datadogV2.EventPipelineCategoryProcessorCategory, 0, len(src.Categories))
		for _, c := range src.Categories {
			category := datadogV2.NewEventPipelineCategoryProcessorCategory()
			category.Name = eventPipelineStringPointer(c.Name)
			if c.Filter != nil {
				category.Filter = &datadogV2.EventPipelineFilter{Query: eventPipelineStringPointer(c.Filter.Query)}
			}
			categories = append(categories, *category)
		}
		out := datadogV2.NewEventPipelineCategoryProcessor(categories, src.Target.ValueString(), datadogV2.EVENTPIPELINECATEGORYPROCESSORTYPE_CATEGORY_PROCESSOR)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		p = datadogV2.EventPipelineCategoryProcessorAsEventPipelineProcessor(out)

	case m.AggregationKeyProcessor != nil:
		src := m.AggregationKeyProcessor
		out := datadogV2.NewEventPipelineAggregationKeyProcessor(
			eventPipelineRequiredStringList(ctx, src.Sources, &diags),
			datadogV2.EVENTPIPELINEAGGREGATIONKEYPROCESSORTYPE_AGGREGATION_KEY_PROCESSOR,
		)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		out.OverwriteExisting = eventPipelineBoolPointer(src.OverwriteExisting)
		p = datadogV2.EventPipelineAggregationKeyProcessorAsEventPipelineProcessor(out)

	case m.ArithmeticProcessor != nil:
		src := m.ArithmeticProcessor
		out := datadogV2.NewEventPipelineArithmeticProcessor(src.Expression.ValueString(), src.Target.ValueString(), datadogV2.EVENTPIPELINEARITHMETICPROCESSORTYPE_ARITHMETIC_PROCESSOR)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		out.IsReplaceMissing = eventPipelineBoolPointer(src.IsReplaceMissing)
		p = datadogV2.EventPipelineArithmeticProcessorAsEventPipelineProcessor(out)

	case m.DateRemapper != nil:
		src := m.DateRemapper
		out := datadogV2.NewEventPipelineDateRemapper(eventPipelineRequiredStringList(ctx, src.Sources, &diags), datadogV2.EVENTPIPELINEDATEREMAPPERTYPE_DATE_REMAPPER)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		p = datadogV2.EventPipelineDateRemapperAsEventPipelineProcessor(out)

	case m.LookupProcessor != nil:
		src := m.LookupProcessor
		out := datadogV2.NewEventPipelineLookupProcessor(
			eventPipelineRequiredStringList(ctx, src.LookupTable, &diags),
			src.Source.ValueString(),
			src.Target.ValueString(),
			datadogV2.EVENTPIPELINELOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR,
		)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		out.DefaultLookup = eventPipelineStringPointer(src.DefaultLookup)
		p = datadogV2.EventPipelineLookupProcessorAsEventPipelineProcessor(out)

	case m.ReferenceTableLookupProcessor != nil:
		src := m.ReferenceTableLookupProcessor
		out := datadogV2.NewEventPipelineReferenceTableLookupProcessor(
			src.LookupEnrichmentTable.ValueString(),
			src.Source.ValueString(),
			src.Target.ValueString(),
			datadogV2.EVENTPIPELINELOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR,
		)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		p = datadogV2.EventPipelineReferenceTableLookupProcessorAsEventPipelineProcessor(out)

	case m.ServiceRemapper != nil:
		src := m.ServiceRemapper
		out := datadogV2.NewEventPipelineServiceRemapper(eventPipelineRequiredStringList(ctx, src.Sources, &diags), datadogV2.EVENTPIPELINESERVICEREMAPPERTYPE_SERVICE_REMAPPER)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		p = datadogV2.EventPipelineServiceRemapperAsEventPipelineProcessor(out)

	case m.StatusRemapper != nil:
		src := m.StatusRemapper
		out := datadogV2.NewEventPipelineStatusRemapper(eventPipelineRequiredStringList(ctx, src.Sources, &diags), datadogV2.EVENTPIPELINESTATUSREMAPPERTYPE_STATUS_REMAPPER)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		p = datadogV2.EventPipelineStatusRemapperAsEventPipelineProcessor(out)

	case m.StringBuilderProcessor != nil:
		src := m.StringBuilderProcessor
		out := datadogV2.NewEventPipelineStringBuilderProcessor(src.Target.ValueString(), src.Template.ValueString(), datadogV2.EVENTPIPELINESTRINGBUILDERPROCESSORTYPE_STRING_BUILDER_PROCESSOR)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		out.IsReplaceMissing = eventPipelineBoolPointer(src.IsReplaceMissing)
		p = datadogV2.EventPipelineStringBuilderProcessorAsEventPipelineProcessor(out)

	case m.VrlProcessor != nil:
		src := m.VrlProcessor
		out := datadogV2.NewEventPipelineVrlProcessor(src.Script.ValueString(), datadogV2.EVENTPIPELINEVRLPROCESSORTYPE_VRL_PROCESSOR)
		out.Name = eventPipelineStringPointer(src.Name)
		out.IsEnabled = eventPipelineBoolPointer(src.IsEnabled)
		p = datadogV2.EventPipelineVrlProcessorAsEventPipelineProcessor(out)

	default:
		return nil, diags
	}
	return &p, diags
}

// Flatten: API -> Terraform model

func flattenEventPipelineProcessors(ctx context.Context, processors []datadogV2.EventPipelineProcessor) ([]eventPipelineProcessorModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	if processors == nil {
		return nil, diags
	}
	models := make([]eventPipelineProcessorModel, 0, len(processors))
	for i, p := range processors {
		m, d := flattenEventPipelineProcessor(ctx, p)
		diags.Append(d...)
		if m == nil {
			diags.AddError("Unsupported event pipeline processor",
				fmt.Sprintf("The processor at index %d is not supported by this provider version (nested pipelines are not supported). Raw value: %v", i, p.UnparsedObject))
			continue
		}
		models = append(models, *m)
	}
	return models, diags
}

func flattenEventPipelineProcessor(ctx context.Context, p datadogV2.EventPipelineProcessor) (*eventPipelineProcessorModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	m := eventPipelineProcessorModel{}

	switch {
	case p.EventPipelineGrokParser != nil:
		src := p.EventPipelineGrokParser
		m.GrokParser = &eventPipelineGrokParserModel{
			Name:      types.StringPointerValue(src.Name),
			IsEnabled: eventPipelineBoolOrDefault(src.IsEnabled, false),
			Source:    types.StringValue(src.Source),
			Samples:   flattenEventPipelineOptionalStringList(ctx, src.Samples, &diags),
			Grok: &eventPipelineGrokParserRulesModel{
				MatchRules:   types.StringValue(src.Grok.MatchRules),
				SupportRules: eventPipelineStringOrDefault(src.Grok.SupportRules, ""),
			},
		}

	case p.EventPipelineAttributeRemapper != nil:
		src := p.EventPipelineAttributeRemapper
		targetFormat := types.StringNull()
		if src.TargetFormat != nil {
			targetFormat = types.StringValue(string(*src.TargetFormat))
		}
		m.AttributeRemapper = &eventPipelineAttributeRemapperModel{
			Name:               types.StringPointerValue(src.Name),
			IsEnabled:          eventPipelineBoolOrDefault(src.IsEnabled, false),
			Sources:            flattenEventPipelineRequiredStringList(ctx, src.Sources, &diags),
			SourceType:         eventPipelineStringOrDefault(src.SourceType, eventPipelineDefaultRemapperField),
			Target:             types.StringValue(src.Target),
			TargetType:         eventPipelineStringOrDefault(src.TargetType, eventPipelineDefaultRemapperField),
			TargetFormat:       targetFormat,
			PreserveSource:     eventPipelineBoolOrDefault(src.PreserveSource, false),
			OverrideOnConflict: eventPipelineBoolOrDefault(src.OverrideOnConflict, false),
		}

	case p.EventPipelineCategoryProcessor != nil:
		src := p.EventPipelineCategoryProcessor
		categories := make([]eventPipelineCategoryModel, 0, len(src.Categories))
		for _, c := range src.Categories {
			// The API returns an omitted category name as "" and an omitted filter as
			// {"query":""}. The schema rejects both empty values, so empty means omitted.
			category := eventPipelineCategoryModel{Name: types.StringNull()}
			if c.GetName() != "" {
				category.Name = types.StringValue(c.GetName())
			}
			if query := c.Filter.GetQuery(); query != "" {
				category.Filter = &eventPipelineCategoryFilterModel{Query: types.StringValue(query)}
			}
			categories = append(categories, category)
		}
		m.CategoryProcessor = &eventPipelineCategoryProcessorModel{
			Name:       types.StringPointerValue(src.Name),
			IsEnabled:  eventPipelineBoolOrDefault(src.IsEnabled, false),
			Target:     types.StringValue(src.Target),
			Categories: categories,
		}

	case p.EventPipelineAggregationKeyProcessor != nil:
		src := p.EventPipelineAggregationKeyProcessor
		m.AggregationKeyProcessor = &eventPipelineAggregationKeyProcessorModel{
			Name:              types.StringPointerValue(src.Name),
			IsEnabled:         eventPipelineBoolOrDefault(src.IsEnabled, false),
			Sources:           flattenEventPipelineRequiredStringList(ctx, src.Sources, &diags),
			OverwriteExisting: eventPipelineBoolOrDefault(src.OverwriteExisting, false),
		}

	case p.EventPipelineArithmeticProcessor != nil:
		src := p.EventPipelineArithmeticProcessor
		m.ArithmeticProcessor = &eventPipelineArithmeticProcessorModel{
			Name:             types.StringPointerValue(src.Name),
			IsEnabled:        eventPipelineBoolOrDefault(src.IsEnabled, false),
			Expression:       types.StringValue(src.Expression),
			Target:           types.StringValue(src.Target),
			IsReplaceMissing: eventPipelineBoolOrDefault(src.IsReplaceMissing, false),
		}

	case p.EventPipelineDateRemapper != nil:
		src := p.EventPipelineDateRemapper
		m.DateRemapper = flattenEventPipelineSourcesRemapper(ctx, src.Name, src.IsEnabled, src.Sources, &diags)

	case p.EventPipelineLookupProcessor != nil:
		src := p.EventPipelineLookupProcessor
		m.LookupProcessor = &eventPipelineLookupProcessorModel{
			Name:          types.StringPointerValue(src.Name),
			IsEnabled:     eventPipelineBoolOrDefault(src.IsEnabled, false),
			Source:        types.StringValue(src.Source),
			Target:        types.StringValue(src.Target),
			LookupTable:   flattenEventPipelineRequiredStringList(ctx, src.LookupTable, &diags),
			DefaultLookup: types.StringPointerValue(src.DefaultLookup),
		}

	case p.EventPipelineReferenceTableLookupProcessor != nil:
		src := p.EventPipelineReferenceTableLookupProcessor
		m.ReferenceTableLookupProcessor = &eventPipelineReferenceTableLookupProcessorModel{
			Name:                  types.StringPointerValue(src.Name),
			IsEnabled:             eventPipelineBoolOrDefault(src.IsEnabled, false),
			Source:                types.StringValue(src.Source),
			Target:                types.StringValue(src.Target),
			LookupEnrichmentTable: types.StringValue(src.LookupEnrichmentTable),
		}

	case p.EventPipelineServiceRemapper != nil:
		src := p.EventPipelineServiceRemapper
		m.ServiceRemapper = flattenEventPipelineSourcesRemapper(ctx, src.Name, src.IsEnabled, src.Sources, &diags)

	case p.EventPipelineStatusRemapper != nil:
		src := p.EventPipelineStatusRemapper
		m.StatusRemapper = flattenEventPipelineSourcesRemapper(ctx, src.Name, src.IsEnabled, src.Sources, &diags)

	case p.EventPipelineStringBuilderProcessor != nil:
		src := p.EventPipelineStringBuilderProcessor
		m.StringBuilderProcessor = &eventPipelineStringBuilderProcessorModel{
			Name:             types.StringPointerValue(src.Name),
			IsEnabled:        eventPipelineBoolOrDefault(src.IsEnabled, false),
			Template:         types.StringValue(src.Template),
			Target:           types.StringValue(src.Target),
			IsReplaceMissing: eventPipelineBoolOrDefault(src.IsReplaceMissing, false),
		}

	case p.EventPipelineVrlProcessor != nil:
		src := p.EventPipelineVrlProcessor
		m.VrlProcessor = &eventPipelineVrlProcessorModel{
			Name:      types.StringPointerValue(src.Name),
			IsEnabled: eventPipelineBoolOrDefault(src.IsEnabled, false),
			Script:    types.StringValue(src.Script),
		}

	default:
		return nil, diags
	}
	return &m, diags
}

func flattenEventPipelineSourcesRemapper(ctx context.Context, name *string, isEnabled *bool, sources []string, diags *diag.Diagnostics) *eventPipelineSourcesRemapperModel {
	return &eventPipelineSourcesRemapperModel{
		Name:      types.StringPointerValue(name),
		IsEnabled: eventPipelineBoolOrDefault(isEnabled, false),
		Sources:   flattenEventPipelineRequiredStringList(ctx, sources, diags),
	}
}

// Value helpers

func eventPipelineStringPointer(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueStringPointer()
}

func eventPipelineBoolPointer(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueBoolPointer()
}

func eventPipelineStringOrDefault(v *string, def string) types.String {
	if v == nil {
		return types.StringValue(def)
	}
	return types.StringValue(*v)
}

func eventPipelineBoolOrDefault(v *bool, def bool) types.Bool {
	if v == nil {
		return types.BoolValue(def)
	}
	return types.BoolValue(*v)
}

// expandEventPipelineStringList returns nil for a null or unknown list.
func expandEventPipelineStringList(ctx context.Context, l types.List, diags *diag.Diagnostics) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return out
}

// eventPipelineRequiredStringList is like expandEventPipelineStringList but never returns nil,
// so that required list fields are always sent to the API.
func eventPipelineRequiredStringList(ctx context.Context, l types.List, diags *diag.Diagnostics) []string {
	out := expandEventPipelineStringList(ctx, l, diags)
	if out == nil {
		out = []string{}
	}
	return out
}

// flattenEventPipelineOptionalStringList returns a null list when the API omits the field.
func flattenEventPipelineOptionalStringList(ctx context.Context, s []string, diags *diag.Diagnostics) types.List {
	if s == nil {
		return types.ListNull(types.StringType)
	}
	return flattenEventPipelineRequiredStringList(ctx, s, diags)
}

func flattenEventPipelineRequiredStringList(ctx context.Context, s []string, diags *diag.Diagnostics) types.List {
	if s == nil {
		s = []string{}
	}
	l, d := types.ListValueFrom(ctx, types.StringType, s)
	diags.Append(d...)
	return l
}
