package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/validators"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV1"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var logCustomPipelineMutex = sync.Mutex{}

const (
	tfArithmeticProcessor           = "arithmetic_processor"
	tfArrayMapProcessor             = "array_map_processor"
	tfArrayProcessor                = "array_processor"
	tfAttributeRemapperProcessor    = "attribute_remapper"
	tfCategoryProcessor             = "category_processor"
	tfDateRemapperProcessor         = "date_remapper"
	tfDecoderProcessor              = "decoder_processor"
	tfExcludeAttributeProcessor     = "exclude_attribute_processor"
	tfGeoIPParserProcessor          = "geo_ip_parser"
	tfGrokParserProcessor           = "grok_parser"
	tfLookupProcessor               = "lookup_processor"
	tfReferenceTableLookupProcessor = "reference_table_lookup_processor"
	tfMessageRemapperProcessor      = "message_remapper"
	tfNestedPipelineProcessor       = "pipeline"
	tfSchemaProcessor               = "schema_processor"
	tfServiceRemapperProcessor      = "service_remapper"
	tfStatusRemapperProcessor       = "status_remapper"
	tfStringBuilderProcessor        = "string_builder_processor"
	tfTraceIDRemapperProcessor      = "trace_id_remapper"
	tfURLParserProcessor            = "url_parser"
	tfUserAgentParserProcessor      = "user_agent_parser"
	tfSpanIdRemapperProcessor       = "span_id_remapper"
	// This type string is used to differentiate between LookupProcessor and ReferenceTableLookupProcessor, due to them sharing a `type` in the API.
	ddReferenceTableLookupProcessor = "reference-table-" + string(datadogV1.LOGSLOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR)
	tfSchemaRemapper                = "schema_remapper"
	tfSchemaCategoryMapper          = "schema_category_mapper"
)

var tfProcessorTypes = map[string]string{
	tfArithmeticProcessor:           string(datadogV1.LOGSARITHMETICPROCESSORTYPE_ARITHMETIC_PROCESSOR),
	tfArrayMapProcessor:             string(datadogV1.LOGSARRAYMAPPROCESSORTYPE_ARRAY_MAP_PROCESSOR),
	tfArrayProcessor:                string(datadogV1.LOGSARRAYPROCESSORTYPE_ARRAY_PROCESSOR),
	tfAttributeRemapperProcessor:    string(datadogV1.LOGSATTRIBUTEREMAPPERTYPE_ATTRIBUTE_REMAPPER),
	tfCategoryProcessor:             string(datadogV1.LOGSCATEGORYPROCESSORTYPE_CATEGORY_PROCESSOR),
	tfDateRemapperProcessor:         string(datadogV1.LOGSDATEREMAPPERTYPE_DATE_REMAPPER),
	tfDecoderProcessor:              string(datadogV1.LOGSDECODERPROCESSORTYPE_DECODER_PROCESSOR),
	tfExcludeAttributeProcessor:     string(datadogV1.LOGSEXCLUDEATTRIBUTEPROCESSORTYPE_EXCLUDE_ATTRIBUTE),
	tfGeoIPParserProcessor:          string(datadogV1.LOGSGEOIPPARSERTYPE_GEO_IP_PARSER),
	tfGrokParserProcessor:           string(datadogV1.LOGSGROKPARSERTYPE_GROK_PARSER),
	tfLookupProcessor:               string(datadogV1.LOGSLOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR),
	tfReferenceTableLookupProcessor: ddReferenceTableLookupProcessor,
	tfMessageRemapperProcessor:      string(datadogV1.LOGSMESSAGEREMAPPERTYPE_MESSAGE_REMAPPER),
	tfNestedPipelineProcessor:       string(datadogV1.LOGSPIPELINEPROCESSORTYPE_PIPELINE),
	tfSchemaProcessor:               string(datadogV1.LOGSSCHEMAPROCESSORTYPE_SCHEMA_PROCESSOR),
	tfServiceRemapperProcessor:      string(datadogV1.LOGSSERVICEREMAPPERTYPE_SERVICE_REMAPPER),
	tfStatusRemapperProcessor:       string(datadogV1.LOGSSTATUSREMAPPERTYPE_STATUS_REMAPPER),
	tfStringBuilderProcessor:        string(datadogV1.LOGSSTRINGBUILDERPROCESSORTYPE_STRING_BUILDER_PROCESSOR),
	tfTraceIDRemapperProcessor:      string(datadogV1.LOGSTRACEREMAPPERTYPE_TRACE_ID_REMAPPER),
	tfURLParserProcessor:            string(datadogV1.LOGSURLPARSERTYPE_URL_PARSER),
	tfUserAgentParserProcessor:      string(datadogV1.LOGSUSERAGENTPARSERTYPE_USER_AGENT_PARSER),
	tfSpanIdRemapperProcessor:       string(datadogV1.LOGSSPANREMAPPERTYPE_SPAN_ID_REMAPPER),
}

var tfMapperTypes = map[string]string{
	tfSchemaRemapper:       string(datadogV1.LOGSSCHEMAREMAPPERTYPE_SCHEMA_REMAPPER),
	tfSchemaCategoryMapper: string(datadogV1.LOGSSCHEMACATEGORYMAPPERTYPE_SCHEMA_CATEGORY_MAPPER),
}

var tfProcessors = map[string]*schema.Schema{
	tfArithmeticProcessor:           arithmeticProcessor,
	tfArrayMapProcessor:             arrayMapProcessor,
	tfArrayProcessor:                arrayProcessor,
	tfAttributeRemapperProcessor:    attributeRemapper,
	tfCategoryProcessor:             categoryProcessor,
	tfDateRemapperProcessor:         dateRemapper,
	tfDecoderProcessor:              decoderProcessor,
	tfExcludeAttributeProcessor:     excludeAttributeProcessor,
	tfGeoIPParserProcessor:          geoIPParser,
	tfGrokParserProcessor:           grokParser,
	tfLookupProcessor:               lookupProcessor,
	tfReferenceTableLookupProcessor: referenceTableLookupProcessor,
	tfMessageRemapperProcessor:      messageRemapper,
	tfSchemaProcessor:               schemaProcessor,
	tfServiceRemapperProcessor:      serviceRemapper,
	tfStatusRemapperProcessor:       statusRemmaper,
	tfStringBuilderProcessor:        stringBuilderProcessor,
	tfTraceIDRemapperProcessor:      traceIDRemapper,
	tfURLParserProcessor:            urlParser,
	tfUserAgentParserProcessor:      userAgentParser,
	tfSpanIdRemapperProcessor:       SpanIdRemapper,
}

var ddProcessorTypes = map[string]string{
	string(datadogV1.LOGSARITHMETICPROCESSORTYPE_ARITHMETIC_PROCESSOR):        tfArithmeticProcessor,
	string(datadogV1.LOGSARRAYMAPPROCESSORTYPE_ARRAY_MAP_PROCESSOR):           tfArrayMapProcessor,
	string(datadogV1.LOGSARRAYPROCESSORTYPE_ARRAY_PROCESSOR):                  tfArrayProcessor,
	string(datadogV1.LOGSATTRIBUTEREMAPPERTYPE_ATTRIBUTE_REMAPPER):            tfAttributeRemapperProcessor,
	string(datadogV1.LOGSCATEGORYPROCESSORTYPE_CATEGORY_PROCESSOR):            tfCategoryProcessor,
	string(datadogV1.LOGSDATEREMAPPERTYPE_DATE_REMAPPER):                      tfDateRemapperProcessor,
	string(datadogV1.LOGSDECODERPROCESSORTYPE_DECODER_PROCESSOR):              tfDecoderProcessor,
	string(datadogV1.LOGSEXCLUDEATTRIBUTEPROCESSORTYPE_EXCLUDE_ATTRIBUTE):     tfExcludeAttributeProcessor,
	string(datadogV1.LOGSGEOIPPARSERTYPE_GEO_IP_PARSER):                       tfGeoIPParserProcessor,
	string(datadogV1.LOGSGROKPARSERTYPE_GROK_PARSER):                          tfGrokParserProcessor,
	string(datadogV1.LOGSLOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR):                tfLookupProcessor,
	ddReferenceTableLookupProcessor:                                           tfReferenceTableLookupProcessor,
	string(datadogV1.LOGSMESSAGEREMAPPERTYPE_MESSAGE_REMAPPER):                tfMessageRemapperProcessor,
	string(datadogV1.LOGSPIPELINEPROCESSORTYPE_PIPELINE):                      tfNestedPipelineProcessor,
	string(datadogV1.LOGSSCHEMAPROCESSORTYPE_SCHEMA_PROCESSOR):                tfSchemaProcessor,
	string(datadogV1.LOGSSERVICEREMAPPERTYPE_SERVICE_REMAPPER):                tfServiceRemapperProcessor,
	string(datadogV1.LOGSSTATUSREMAPPERTYPE_STATUS_REMAPPER):                  tfStatusRemapperProcessor,
	string(datadogV1.LOGSSTRINGBUILDERPROCESSORTYPE_STRING_BUILDER_PROCESSOR): tfStringBuilderProcessor,
	string(datadogV1.LOGSTRACEREMAPPERTYPE_TRACE_ID_REMAPPER):                 tfTraceIDRemapperProcessor,
	string(datadogV1.LOGSURLPARSERTYPE_URL_PARSER):                            tfURLParserProcessor,
	string(datadogV1.LOGSUSERAGENTPARSERTYPE_USER_AGENT_PARSER):               tfUserAgentParserProcessor,
	string(datadogV1.LOGSSPANREMAPPERTYPE_SPAN_ID_REMAPPER):                   tfSpanIdRemapperProcessor,
}

var arithmeticProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Arithmetic Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#arithmetic-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name": {
				Description: "Your pipeline name.",
				Type:        schema.TypeString,
				Optional:    true,
			},
			"is_enabled": {
				Description: "Boolean value to enable your pipeline.",
				Type:        schema.TypeBool,
				Optional:    true,
			},
			"expression": {
				Description: "Arithmetic operation between one or more log attributes.",
				Type:        schema.TypeString,
				Required:    true,
			},
			"target": {
				Description: "Name of the attribute that contains the result of the arithmetic operation.",
				Type:        schema.TypeString,
				Required:    true,
			},
			"is_replace_missing": {
				Description: "If true, it replaces all missing attributes of expression by 0, false skips the operation if an attribute is missing.",
				Type:        schema.TypeBool,
				Optional:    true,
			},
		},
	},
}

var arrayProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Array Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#array-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name": {
				Description: "Your processor name.",
				Type:        schema.TypeString,
				Optional:    true,
			},
			"is_enabled": {
				Description: "Boolean value to enable your processor.",
				Type:        schema.TypeBool,
				Optional:    true,
			},
			"operation": {
				Description: "Operation to perform on the array.",
				Type:        schema.TypeList,
				Required:    true,
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"append": {
							Description: "Operation that appends a value to a target array attribute.",
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"source": {
										Description: "Attribute path containing the value to append.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"target": {
										Description: "Attribute path of the array to append to.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"preserve_source": {
										Description: "Remove or preserve the remapped source element.",
										Type:        schema.TypeBool,
										Optional:    true,
										Default:     true,
									},
								},
							},
						},
						"length": {
							Description: "Operation that computes the length of a source array and stores the result in a target attribute.",
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"source": {
										Description: "Attribute path of the array to compute the length of.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"target": {
										Description: "Attribute that receives the computed length.",
										Type:        schema.TypeString,
										Required:    true,
									},
								},
							},
						},
						"select": {
							Description: "Operation that finds an object in a source array using a filter, and then extracts a value from that found object and puts that value into the target attribute.",
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"source": {
										Description: "Attribute path of the array to search into.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"target": {
										Description: "Attribute that receives the extracted value.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"filter": {
										Description: "Filter expression (e.g. key1:value1 OR key2:value2) used to find the matching element.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"value_to_extract": {
										Description: "Attribute key from the matching object that should be extracted.",
										Type:        schema.TypeString,
										Required:    true,
									},
								},
							},
						},
						"key_value": {
							Description: "Operation that extracts key-value pairs from a source array and stores the result in the target attribute.",
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"source": {
										Description: "Attribute path of the array to extract key-value pairs from.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"key_to_extract": {
										Description: "Key of the attribute in each array element that holds the name to use for the extracted attribute.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"value_to_extract": {
										Description: "Key of the attribute in each array element that holds the value to use for the extracted attribute.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"target": {
										Description: "Attribute that receives the extracted key-value pairs. If not specified, the extracted attributes are added at the root level of the log.",
										Type:        schema.TypeString,
										Optional:    true,
									},
									"override_on_conflict": {
										Description: "Whether to override the target element if it's already set.",
										Type:        schema.TypeBool,
										Optional:    true,
										Default:     false,
									},
								},
							},
						},
					},
				},
			},
		},
	},
}

var attributeRemapper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Attribute Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":        {Description: "Name of the processor", Type: schema.TypeString, Optional: true},
			"is_enabled":  {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"sources":     {Description: "List of source attributes or tags.", Type: schema.TypeList, Required: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"source_type": {Description: "Defines where the sources are from (log `attribute` or `tag`).", Type: schema.TypeString, Required: true},
			"target":      {Description: "Final attribute or tag name to remap the sources.", Type: schema.TypeString, Required: true},
			"target_type": {Description: "Defines if the target is a log `attribute` or `tag`.", Type: schema.TypeString, Required: true},
			"target_format": {
				Description:  "If the `target_type` of the remapper is `attribute`, try to cast the value to a new specific type. If the cast is not possible, the original type is kept. `string`, `integer`, or `double` are the possible types. If the `target_type` is `tag`, this parameter may not be specified.",
				Type:         schema.TypeString,
				Optional:     true,
				ValidateFunc: validation.StringInSlice([]string{"auto", "string", "integer", "double"}, false),
			},
			"preserve_source":      {Description: "Remove or preserve the remapped source element.", Type: schema.TypeBool, Optional: true},
			"override_on_conflict": {Description: "Override the target element if already set.", Type: schema.TypeBool, Optional: true},
		},
	},
}

var categoryProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Category Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#category-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "Name of the category", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"target":     {Description: "Name of the target attribute whose value is defined by the matching category.", Type: schema.TypeString, Required: true},
			"category": {Description: "List of filters to match or exclude a log with their corresponding name to assign a custom value to the log.", Type: schema.TypeList, Required: true, Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"filter": {
						Type:     schema.TypeList,
						Required: true,
						MaxItems: 1,
						Elem:     getFilterSchema(),
					},
					"name": {Type: schema.TypeString, Required: true},
				},
			}},
		},
	},
}

var dateRemapper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Date Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#log-date-remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: sourceRemapper,
	},
}

var arrayMapProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Array-Map Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/log_configuration/processors/?tab=ui#array-map-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "Name of the processor.", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled.", Type: schema.TypeBool, Optional: true},
			"source":     {Description: "Attribute path of the source array.", Type: schema.TypeString, Required: true},
			"target":     {Description: "Attribute path of the output array.", Type: schema.TypeString, Required: true},
			"preserve_source": {
				Description: "Remove or preserve the source array after processing.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
			},
			"processors": {
				Type:        schema.TypeList,
				Required:    true,
				Description: "Sub-processors applied to each element. Allowed types: attribute_remapper, string_builder_processor, arithmetic_processor, category_processor.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						tfAttributeRemapperProcessor: {
							Type: schema.TypeList, MaxItems: 1, Optional: true,
							Description: "Array-map attribute remapper sub-processor.",
							Elem: &schema.Resource{Schema: map[string]*schema.Schema{
								"name":                 {Type: schema.TypeString, Optional: true, Description: "Name of the sub-processor."},
								"sources":              {Type: schema.TypeList, Required: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "List of source attributes."},
								"target":               {Type: schema.TypeString, Required: true, Description: "Target attribute path."},
								"preserve_source":      {Type: schema.TypeBool, Optional: true, Default: false, Description: "Remove or preserve the remapped source element."},
								"override_on_conflict": {Type: schema.TypeBool, Optional: true, Description: "Override the target element if already set."},
								"target_format":        {Type: schema.TypeString, Optional: true, Description: "If the target type is an attribute, cast the value to a new type (auto, string, integer, double).", ValidateFunc: validation.StringInSlice([]string{"auto", "string", "integer", "double"}, false)},
							}},
						},
						tfArithmeticProcessor: {
							Type: schema.TypeList, MaxItems: 1, Optional: true,
							Description: "Array-map arithmetic sub-processor.",
							Elem: &schema.Resource{Schema: map[string]*schema.Schema{
								"name":               {Type: schema.TypeString, Optional: true, Description: "Name of the sub-processor."},
								"expression":         {Type: schema.TypeString, Required: true, Description: "Arithmetic formula."},
								"target":             {Type: schema.TypeString, Required: true, Description: "Target attribute path for the result."},
								"is_replace_missing": {Type: schema.TypeBool, Optional: true, Description: "Replace missing attributes with `0`."},
							}},
						},
						tfStringBuilderProcessor: {
							Type: schema.TypeList, MaxItems: 1, Optional: true,
							Description: "Array-map string builder sub-processor.",
							Elem: &schema.Resource{Schema: map[string]*schema.Schema{
								"name":               {Type: schema.TypeString, Optional: true, Description: "Name of the sub-processor."},
								"template":           {Type: schema.TypeString, Required: true, Description: "Formula with one or more attributes and raw text."},
								"target":             {Type: schema.TypeString, Required: true, Description: "Target attribute path for the result."},
								"is_replace_missing": {Type: schema.TypeBool, Optional: true, Description: "Replace missing attributes with an empty string."},
							}},
						},
						tfCategoryProcessor: {
							Type: schema.TypeList, MaxItems: 1, Optional: true,
							Description: "Array-map category sub-processor.",
							Elem: &schema.Resource{Schema: map[string]*schema.Schema{
								"name":   {Type: schema.TypeString, Optional: true, Description: "Name of the sub-processor."},
								"target": {Type: schema.TypeString, Required: true, Description: "Target attribute path for the category value."},
								"category": {
									Type: schema.TypeList, Required: true,
									Description: "List of filters to match or exclude a log.",
									Elem: &schema.Resource{Schema: map[string]*schema.Schema{
										"name":   {Type: schema.TypeString, Required: true, Description: "Name of the category."},
										"filter": {Type: schema.TypeList, Required: true, MaxItems: 1, Elem: getFilterSchema()},
									}},
								},
							}},
						},
					},
				},
			},
		},
	},
}

var decoderProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Decoder Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/log_configuration/processors/?tab=ui#decoder-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":                    {Description: "Name of the processor.", Type: schema.TypeString, Optional: true},
			"is_enabled":              {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"source":                  {Description: "Encoded message", Type: schema.TypeString, Required: true},
			"target":                  {Description: "Decoded message", Type: schema.TypeString, Required: true},
			"binary_to_text_encoding": {Description: "Encoding type: base64 or base16", Type: schema.TypeString, Required: true},
			"input_representation":    {Description: "Input representation: utf-8 or integer", Type: schema.TypeString, Required: true},
		},
	},
}

var excludeAttributeProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Exclude Attribute Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/log_configuration/processors/?tab=ui#exclude-attribute-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":                 {Description: "Name of the processor.", Type: schema.TypeString, Optional: true},
			"is_enabled":           {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"attribute_to_exclude": {Description: "Name of the log attribute to remove from the log event.", Type: schema.TypeString, Required: true},
		},
	},
}

var geoIPParser = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Date GeoIP Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#geoip-parser)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "Name of the processor.", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"sources":    {Description: "List of source attributes.", Type: schema.TypeList, Required: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"target":     {Description: "Name of the parent attribute that contains all the extracted details from the sources.", Type: schema.TypeString, Required: true},
		},
	},
}

var grokParser = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Grok Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#grok-parser)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "Name of the processor", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"source":     {Description: "Name of the log attribute to parse.", Type: schema.TypeString, Required: true},
			"samples": {
				Description: "List of sample logs for this parser. It can save up to 5 samples. Each sample takes up to 5000 characters.",
				Type:        schema.TypeList,
				Optional:    true,
				Elem: &schema.Schema{
					Type:             schema.TypeString,
					ValidateDiagFunc: validators.ValidateNonEmptyStrings,
				},
			},
			"grok": {
				Type:     schema.TypeList,
				MaxItems: 1,
				Required: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"support_rules": {Description: "Support rules for your grok parser.", Type: schema.TypeString, Required: true},
						"match_rules":   {Description: "Match rules for your grok parser.", Type: schema.TypeString, Required: true},
					},
				},
			},
		},
	},
}

var lookupProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Lookup Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#lookup-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "Name of the processor", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"source":     {Description: "Name of the source attribute used to do the lookup.", Type: schema.TypeString, Required: true},
			"target":     {Description: "Name of the attribute that contains the result of the lookup.", Type: schema.TypeString, Required: true},
			"lookup_table": {
				Description: "List of entries of the lookup table using `key,value` format.",
				Type:        schema.TypeList,
				Required:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
			},
			"default_lookup": {Description: "Default lookup value to use if there is no entry in the lookup table for the value of the source attribute.", Type: schema.TypeString, Optional: true},
		},
	},
}

var referenceTableLookupProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Reference Table Lookup Processor. Reference Tables are in public beta. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#lookup-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":                    {Description: "Name of the processor", Type: schema.TypeString, Optional: true},
			"is_enabled":              {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"source":                  {Description: "Name of the source attribute used to do the lookup.", Type: schema.TypeString, Required: true},
			"target":                  {Description: "Name of the attribute that contains the result of the lookup.", Type: schema.TypeString, Required: true},
			"lookup_enrichment_table": {Description: "Name of the Reference Table for the source attribute and their associated target attribute values.", Type: schema.TypeString, Required: true},
		},
	},
}

var messageRemapper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Message Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#log-message-remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: sourceRemapper,
	},
}

var schemaProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Schema Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#schema-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "The name of the processor.", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"mappers": {
				Description: "Array of mappers for the schema processor.",
				Type:        schema.TypeList,
				Required:    true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						tfSchemaRemapper: {
							Description: "Mapper that maps source log fields to their correct fields.",
							Type:        schema.TypeList,
							Optional:    true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"name": {
										Description: "Name of the logs schema remapper.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"sources": {
										Description: "Array of source attributes.",
										Type:        schema.TypeList,
										Required:    true,
										Elem: &schema.Schema{
											Type: schema.TypeString,
										},
									},
									"target": {
										Description: "Target field to map log source field to",
										Type:        schema.TypeString,
										Required:    true,
									},
									"target_format": {
										Description:  "If the `target_type` of the remapper is `attribute`, try to cast the value to a new specific type. If the cast is not possible, the original type is kept. `string`, `integer`, or `double` are the possible types. If the `target_type` is `tag`, this parameter may not be specified.",
										Type:         schema.TypeString,
										Optional:     true,
										ValidateFunc: validation.StringInSlice([]string{"auto", "string", "integer", "double"}, false),
									},
									"preserve_source": {
										Description: "Remove or preserve the remapped source element.",
										Type:        schema.TypeBool,
										Optional:    true,
									},
									"override_on_conflict": {
										Description: "Override or not the target element if already set.",
										Type:        schema.TypeBool,
										Optional:    true,
									},
								},
							},
						},
						tfSchemaCategoryMapper: {
							Type:        schema.TypeList,
							Description: "Mapper that categorizes log events into enum fields. In the case of OCSF, they can be used to map sibling fields which are composed of an ID and a name.",
							Optional:    true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"name": {
										Description: "Name of the logs schema category mapper.",
										Type:        schema.TypeString,
										Required:    true,
									},
									"categories": {
										Description: "Object describing the logs filter with corresponding category ID.",
										Type:        schema.TypeList,
										Required:    true,
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												"filter": {
													Type:     schema.TypeList,
													Required: true,
													MaxItems: 1,
													Elem:     getFilterSchema(),
												},
												"id": {
													Description: "ID to inject into the category.",
													Type:        schema.TypeInt,
													Required:    true,
												},
												"name": {
													Description: "Value to assign to target schema field.",
													Type:        schema.TypeString,
													Required:    true,
												},
											},
										},
									},
									"targets": {
										Description: "Name of the target attributes which value is defined by the matching.",
										Type:        schema.TypeList,
										MaxItems:    1,
										Required:    true,
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												"name": {
													Description: "Name of the field to map log attributes to.",
													Type:        schema.TypeString,
													Optional:    true,
												},
												"id": {
													Description: "ID of the field to map log attributes to",
													Type:        schema.TypeString,
													Optional:    true,
												},
											},
										},
									},
									"fallback": {
										Description: "Used to override hardcoded category values with a value pulled from a source attribute on the log.",
										Type:        schema.TypeList,
										Optional:    true,
										MaxItems:    1,
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												"values": {
													Description: "Values that define when the fallback is used.",
													Type:        schema.TypeMap,
													Optional:    true,
													Elem: &schema.Schema{
														Type: schema.TypeString,
													},
												},
												"sources": {
													Description: "Fallback sources used to populate value of field.",
													Type:        schema.TypeMap,
													Optional:    true,
													Elem: &schema.Schema{
														Type: schema.TypeString,
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			"schema": {
				Description: "Configuration of the schema data to use.",
				Type:        schema.TypeList,
				Required:    true,
				MaxItems:    1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"schema_type": {
							Description: "Type of schema to use.",
							Type:        schema.TypeString,
							Required:    true,
						},
						"version": {
							Description: "Version of the schema to use.",
							Type:        schema.TypeString,
							Required:    true,
						},
						"class_name": {
							Description: "Class name of the schema to use.",
							Type:        schema.TypeString,
							Required:    true,
						},
						"class_uid": {
							Description: "Class UID of the schema to use.",
							Type:        schema.TypeInt,
							Required:    true,
						},
						"extensions": {
							Description: "Optional list of extensions to modify the schema.",
							Type:        schema.TypeList,
							Optional:    true,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
						"profiles": {
							Description: "Optional list of profiles to modify the schema.",
							Type:        schema.TypeList,
							Optional:    true,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
					},
				},
			},
		},
	},
}

var serviceRemapper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Service Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#service-remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: sourceRemapper,
	},
}

var statusRemmaper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Status Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#log-status-remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: sourceRemapper,
	},
}

var stringBuilderProcessor = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "String Builder Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#string-builder-processor)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":               {Description: "The name of the processor.", Type: schema.TypeString, Optional: true},
			"is_enabled":         {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"template":           {Description: "The formula with one or more attributes and raw text.", Type: schema.TypeString, Required: true},
			"target":             {Description: "The name of the attribute that contains the result of the template.", Type: schema.TypeString, Required: true},
			"is_replace_missing": {Description: "If it replaces all missing attributes of template by an empty string.", Type: schema.TypeBool, Optional: true},
		},
	},
}

var traceIDRemapper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Trace ID Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#trace-remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: sourceRemapper,
	},
}

var sourceRemapper = map[string]*schema.Schema{
	"name":       {Description: "Name of the processor.", Type: schema.TypeString, Optional: true},
	"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
	"sources":    {Description: "List of source attributes.", Type: schema.TypeList, Required: true, Elem: &schema.Schema{Type: schema.TypeString}},
}

var urlParser = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "URL Parser Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#url-parser)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":                     {Description: "Name of the processor", Type: schema.TypeString, Optional: true},
			"is_enabled":               {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"sources":                  {Description: "List of source attributes.", Type: schema.TypeList, Required: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"target":                   {Description: "Name of the parent attribute that contains all the extracted details from the sources.", Type: schema.TypeString, Required: true},
			"normalize_ending_slashes": {Description: "Normalize the ending slashes or not.", Type: schema.TypeBool, Optional: true},
		},
	},
}

var userAgentParser = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "User-Agent Parser Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/processing/processors/?tab=ui#user-agent-parser)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: map[string]*schema.Schema{
			"name":       {Description: "Name of the processor", Type: schema.TypeString, Optional: true},
			"is_enabled": {Description: "If the processor is enabled or not.", Type: schema.TypeBool, Optional: true},
			"sources":    {Description: "List of source attributes.", Type: schema.TypeList, Required: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"target":     {Description: "Name of the parent attribute that contains all the extracted details from the sources.", Type: schema.TypeString, Required: true},
			"is_encoded": {Description: "If the source attribute is URL encoded or not.", Type: schema.TypeBool, Optional: true},
		},
	},
}

var SpanIdRemapper = &schema.Schema{
	Type:        schema.TypeList,
	MaxItems:    1,
	Description: "Span ID Remapper Processor. More information can be found in the [official docs](https://docs.datadoghq.com/logs/log_configuration/processors/?tab=ui#span-remapper)",
	Optional:    true,
	Elem: &schema.Resource{
		Schema: sourceRemapper,
	},
}

func resourceDatadogLogsCustomPipeline() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceDatadogLogsPipelineCreate,
		UpdateContext: resourceDatadogLogsPipelineUpdate,
		ReadContext:   resourceDatadogLogsPipelineRead,
		DeleteContext: resourceDatadogLogsPipelineDelete,
		CustomizeDiff: tagDiff,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Description: "Provides a Datadog [Logs Pipeline API](https://docs.datadoghq.com/api/latest/logs-pipelines/) resource, which is used to create and manage Datadog logs custom pipelines. Each `datadog_logs_custom_pipeline` resource defines a complete pipeline. The order of the pipelines is maintained in a different resource: `datadog_logs_pipeline_order`. When creating a new pipeline, you need to **explicitly** add this pipeline to the `datadog_logs_pipeline_order` resource to track the pipeline. Similarly, when a pipeline needs to be destroyed, remove its references from the `datadog_logs_pipeline_order` resource.",
		SchemaFunc: func() map[string]*schema.Schema {
			return getPipelineSchema(false)
		},
	}
}

func resourceDatadogLogsPipelineCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	logCustomPipelineMutex.Lock()
	defer logCustomPipelineMutex.Unlock()

	ddPipeline, err := buildDatadogPipeline(d)
	if err != nil {
		return diag.FromErr(err)
	}
	createdPipeline, httpResponse, err := apiInstances.GetLogsPipelinesApiV1().CreateLogsPipeline(auth, *ddPipeline)
	if err != nil {
		return utils.TranslateClientErrorDiag(err, httpResponse, "failed to create logs pipeline using Datadog API")
	}
	if err := utils.CheckForUnparsed(createdPipeline); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(*createdPipeline.Id)
	return updateLogsCustomPipelineState(d, &createdPipeline)
}

func updateLogsCustomPipelineState(d *schema.ResourceData, pipeline *datadogV1.LogsPipeline) diag.Diagnostics {
	if err := d.Set("name", pipeline.GetName()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("is_enabled", pipeline.GetIsEnabled()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("tags", pipeline.GetTags()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("description", pipeline.GetDescription()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("filter", buildTerraformFilter(pipeline.Filter)); err != nil {
		return diag.FromErr(err)
	}
	tfProcessors, err := buildTerraformProcessors(pipeline.GetProcessors())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("processor", tfProcessors); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceDatadogLogsPipelineRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	ddPipeline, httpresp, err := apiInstances.GetLogsPipelinesApiV1().GetLogsPipeline(auth, d.Id())
	if err != nil {
		if httpresp != nil && httpresp.StatusCode == 400 {
			d.SetId("")
			return nil
		}
		return utils.TranslateClientErrorDiag(err, httpresp, "failed to get logs pipeline using Datadog API")
	}
	if err := utils.CheckForUnparsed(ddPipeline); err != nil {
		return diag.FromErr(err)
	}
	return updateLogsCustomPipelineState(d, &ddPipeline)
}

func resourceDatadogLogsPipelineUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	logCustomPipelineMutex.Lock()
	defer logCustomPipelineMutex.Unlock()

	ddPipeline, err := buildDatadogPipeline(d)
	if err != nil {
		return diag.FromErr(err)
	}
	updatedPipeline, httpResponse, err := apiInstances.GetLogsPipelinesApiV1().UpdateLogsPipeline(auth, d.Id(), *ddPipeline)
	if err != nil {
		return utils.TranslateClientErrorDiag(err, httpResponse, "error updating logs pipeline")
	}
	if err := utils.CheckForUnparsed(updatedPipeline); err != nil {
		return diag.FromErr(err)
	}
	return updateLogsCustomPipelineState(d, &updatedPipeline)
}

func resourceDatadogLogsPipelineDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	providerConf := meta.(*ProviderConfiguration)
	apiInstances := providerConf.DatadogApiInstances
	auth := providerConf.Auth

	logCustomPipelineMutex.Lock()
	defer logCustomPipelineMutex.Unlock()

	if httpResponse, err := apiInstances.GetLogsPipelinesApiV1().DeleteLogsPipeline(auth, d.Id()); err != nil {
		// API returns 400 when the specific pipeline id doesn't exist through DELETE request.
		if strings.Contains(err.Error(), "400 Bad Request") {
			return nil
		}
		return utils.TranslateClientErrorDiag(err, httpResponse, "error deleting logs pipeline")
	}
	return nil
}

func buildTerraformProcessors(ddProcessors []datadogV1.LogsProcessor) ([]map[string]interface{}, error) {
	tfProcessors := make([]map[string]interface{}, len(ddProcessors))
	for i, ddProcessor := range ddProcessors {
		tfProcessor, err := buildTerraformProcessor(ddProcessor)
		if err != nil {
			return nil, err
		}
		tfProcessors[i] = tfProcessor
	}

	return tfProcessors, nil
}

func buildTerraformProcessor(ddProcessor datadogV1.LogsProcessor) (map[string]interface{}, error) {
	tfProcessor := make(map[string]interface{})
	var processorType string
	var err error
	if ddProcessor.LogsArithmeticProcessor != nil {
		tfProcessor = buildTerraformArithmeticProcessor(ddProcessor.LogsArithmeticProcessor)
		processorType = string(datadogV1.LOGSARITHMETICPROCESSORTYPE_ARITHMETIC_PROCESSOR)
	} else if ddProcessor.LogsArrayMapProcessor != nil {
		tfProcessor = buildTerraformArrayMapProcessor(ddProcessor.LogsArrayMapProcessor)
		processorType = string(datadogV1.LOGSARRAYMAPPROCESSORTYPE_ARRAY_MAP_PROCESSOR)
	} else if ddProcessor.LogsArrayProcessor != nil {
		tfProcessor = buildTerraformArrayProcessor(ddProcessor.LogsArrayProcessor)
		processorType = string(datadogV1.LOGSARRAYPROCESSORTYPE_ARRAY_PROCESSOR)
	} else if ddProcessor.LogsAttributeRemapper != nil {
		tfProcessor = buildTerraformAttributeRemapper(ddProcessor.LogsAttributeRemapper)
		processorType = string(datadogV1.LOGSATTRIBUTEREMAPPERTYPE_ATTRIBUTE_REMAPPER)
	} else if ddProcessor.LogsCategoryProcessor != nil {
		tfProcessor = buildTerraformCategoryProcessor(ddProcessor.LogsCategoryProcessor)
		processorType = string(datadogV1.LOGSCATEGORYPROCESSORTYPE_CATEGORY_PROCESSOR)
	} else if ddProcessor.LogsDateRemapper != nil {
		tfProcessor = buildTerraformDateRemapper(ddProcessor.LogsDateRemapper)
		processorType = string(datadogV1.LOGSDATEREMAPPERTYPE_DATE_REMAPPER)
	} else if ddProcessor.LogsDecoderProcessor != nil {
		tfProcessor = buildTerraformDecoderProcessor(ddProcessor.LogsDecoderProcessor)
		processorType = string(datadogV1.LOGSDECODERPROCESSORTYPE_DECODER_PROCESSOR)
	} else if ddProcessor.LogsExcludeAttributeProcessor != nil {
		tfProcessor = buildTerraformExcludeAttributeProcessor(ddProcessor.LogsExcludeAttributeProcessor)
		processorType = string(datadogV1.LOGSEXCLUDEATTRIBUTEPROCESSORTYPE_EXCLUDE_ATTRIBUTE)
	} else if ddProcessor.LogsMessageRemapper != nil {
		tfProcessor = buildTerraformMessageRemapper(ddProcessor.LogsMessageRemapper)
		processorType = string(datadogV1.LOGSMESSAGEREMAPPERTYPE_MESSAGE_REMAPPER)
	} else if ddProcessor.LogsServiceRemapper != nil {
		tfProcessor = buildTerraformServiceRemapper(ddProcessor.LogsServiceRemapper)
		processorType = string(datadogV1.LOGSSERVICEREMAPPERTYPE_SERVICE_REMAPPER)
	} else if ddProcessor.LogsStatusRemapper != nil {
		tfProcessor = buildTerraformStatusRemapper(ddProcessor.LogsStatusRemapper)
		processorType = string(datadogV1.LOGSSTATUSREMAPPERTYPE_STATUS_REMAPPER)
	} else if ddProcessor.LogsTraceRemapper != nil {
		tfProcessor = buildTerraformTraceRemapper(ddProcessor.LogsTraceRemapper)
		processorType = string(datadogV1.LOGSTRACEREMAPPERTYPE_TRACE_ID_REMAPPER)
	} else if ddProcessor.LogsGeoIPParser != nil {
		tfProcessor = buildTerraformGeoIPParser(ddProcessor.LogsGeoIPParser)
		processorType = string(datadogV1.LOGSGEOIPPARSERTYPE_GEO_IP_PARSER)
	} else if ddProcessor.LogsGrokParser != nil {
		tfProcessor = buildTerraformGrokParser(ddProcessor.LogsGrokParser)
		processorType = string(datadogV1.LOGSGROKPARSERTYPE_GROK_PARSER)
	} else if ddProcessor.LogsLookupProcessor != nil {
		tfProcessor = buildTerraformLookupProcessor(ddProcessor.LogsLookupProcessor)
		processorType = string(datadogV1.LOGSLOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR)
	} else if ddProcessor.ReferenceTableLogsLookupProcessor != nil {
		tfProcessor = buildTerraformReferenceTableLookupProcessor(ddProcessor.ReferenceTableLogsLookupProcessor)
		processorType = ddReferenceTableLookupProcessor
	} else if ddProcessor.LogsPipelineProcessor != nil {
		tfProcessor, err = buildTerraformNestedPipeline(ddProcessor.LogsPipelineProcessor)
		processorType = string(datadogV1.LOGSPIPELINEPROCESSORTYPE_PIPELINE)
	} else if ddProcessor.LogsSchemaProcessor != nil {
		tfProcessor = buildTerraformSchemaProcessor(ddProcessor.LogsSchemaProcessor)
		processorType = string(datadogV1.LOGSSCHEMAPROCESSORTYPE_SCHEMA_PROCESSOR)
	} else if ddProcessor.LogsStringBuilderProcessor != nil {
		tfProcessor = buildTerraformStringBuilderProcessor(ddProcessor.LogsStringBuilderProcessor)
		processorType = string(datadogV1.LOGSSTRINGBUILDERPROCESSORTYPE_STRING_BUILDER_PROCESSOR)
	} else if ddProcessor.LogsURLParser != nil {
		tfProcessor = buildTerraformURLParser(ddProcessor.LogsURLParser)
		processorType = string(datadogV1.LOGSURLPARSERTYPE_URL_PARSER)
	} else if ddProcessor.LogsUserAgentParser != nil {
		tfProcessor = buildTerraformUserAgentParser(ddProcessor.LogsUserAgentParser)
		processorType = string(datadogV1.LOGSUSERAGENTPARSERTYPE_USER_AGENT_PARSER)
	} else if ddProcessor.LogsSpanRemapper != nil {
		tfProcessor = buildTerraformSpanRemapper(ddProcessor.LogsSpanRemapper)
		processorType = string(datadogV1.LOGSSPANREMAPPERTYPE_SPAN_ID_REMAPPER)
	} else {
		err = fmt.Errorf("failed to support datadogV1 processor type, %s", ddProcessor.GetActualInstance())
	}
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		ddProcessorTypes[processorType]: []map[string]interface{}{tfProcessor},
	}, nil
}

func buildTerraformUserAgentParser(ddUserAgent *datadogV1.LogsUserAgentParser) map[string]interface{} {
	return map[string]interface{}{
		"sources":    ddUserAgent.Sources,
		"target":     ddUserAgent.GetTarget(),
		"is_encoded": ddUserAgent.GetIsEncoded(),
		"name":       ddUserAgent.GetName(),
		"is_enabled": ddUserAgent.GetIsEnabled(),
	}
}

func buildTerraformURLParser(ddURL *datadogV1.LogsURLParser) map[string]interface{} {
	return map[string]interface{}{
		"sources":                  ddURL.Sources,
		"target":                   ddURL.GetTarget(),
		"normalize_ending_slashes": ddURL.GetNormalizeEndingSlashes(),
		"name":                     ddURL.GetName(),
		"is_enabled":               ddURL.GetIsEnabled(),
	}
}

func buildTerraformLookupProcessor(ddLookup *datadogV1.LogsLookupProcessor) map[string]interface{} {
	tfProcessor := map[string]interface{}{
		"source":       ddLookup.GetSource(),
		"target":       ddLookup.GetTarget(),
		"lookup_table": ddLookup.GetLookupTable(),
		"name":         ddLookup.GetName(),
		"is_enabled":   ddLookup.GetIsEnabled(),
	}

	if ddLookup.HasDefaultLookup() {
		tfProcessor["default_lookup"] = ddLookup.GetDefaultLookup()
	}

	return tfProcessor
}

func buildTerraformReferenceTableLookupProcessor(ddLookup *datadogV1.ReferenceTableLogsLookupProcessor) map[string]interface{} {
	return map[string]interface{}{
		"source":                  ddLookup.GetSource(),
		"target":                  ddLookup.GetTarget(),
		"lookup_enrichment_table": ddLookup.GetLookupEnrichmentTable(),
		"name":                    ddLookup.GetName(),
		"is_enabled":              ddLookup.GetIsEnabled(),
	}
}

func buildTerraformNestedPipeline(ddNested *datadogV1.LogsPipelineProcessor) (map[string]interface{}, error) {
	tfProcessors, err := buildTerraformProcessors(ddNested.GetProcessors())
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"filter":      buildTerraformFilter(ddNested.Filter),
		"processor":   tfProcessors,
		"name":        ddNested.GetName(),
		"is_enabled":  ddNested.GetIsEnabled(),
		"tags":        ddNested.GetTags(),
		"description": ddNested.GetDescription(),
	}, nil
}

func buildTerraformStringBuilderProcessor(ddStringBuilder *datadogV1.LogsStringBuilderProcessor) map[string]interface{} {
	return map[string]interface{}{
		"template":           ddStringBuilder.GetTemplate(),
		"target":             ddStringBuilder.GetTarget(),
		"is_replace_missing": ddStringBuilder.GetIsReplaceMissing(),
		"name":               ddStringBuilder.GetName(),
		"is_enabled":         ddStringBuilder.GetIsEnabled(),
	}
}

func buildTerraformGeoIPParser(ddGeoIPParser *datadogV1.LogsGeoIPParser) map[string]interface{} {
	return map[string]interface{}{
		"sources":    ddGeoIPParser.GetSources(),
		"target":     ddGeoIPParser.GetTarget(),
		"name":       ddGeoIPParser.GetName(),
		"is_enabled": ddGeoIPParser.GetIsEnabled(),
	}
}

func buildTerraformGrokParser(ddGrok *datadogV1.LogsGrokParser) map[string]interface{} {
	return map[string]interface{}{
		"samples":    ddGrok.GetSamples(),
		"source":     ddGrok.GetSource(),
		"grok":       buildTerraformGrokRule(&ddGrok.Grok),
		"name":       ddGrok.GetName(),
		"is_enabled": ddGrok.GetIsEnabled(),
	}
}

func buildTerraformGrokRule(ddGrokRule *datadogV1.LogsGrokParserRules) []map[string]interface{} {
	tfGrokRule := map[string]interface{}{
		"support_rules": ddGrokRule.GetSupportRules(),
		"match_rules":   ddGrokRule.GetMatchRules(),
	}
	return []map[string]interface{}{tfGrokRule}
}

func buildTerraformMessageRemapper(remapper *datadogV1.LogsMessageRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":    remapper.GetSources(),
		"name":       remapper.GetName(),
		"is_enabled": remapper.GetIsEnabled(),
	}
}

func buildTerraformDateRemapper(remapper *datadogV1.LogsDateRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":    remapper.GetSources(),
		"name":       remapper.GetName(),
		"is_enabled": remapper.GetIsEnabled(),
	}
}

func buildTerraformSchemaProcessor(ddSchemaProcessor *datadogV1.LogsSchemaProcessor) map[string]interface{} {
	tfProcessor := map[string]interface{}{
		"name":       ddSchemaProcessor.GetName(),
		"is_enabled": ddSchemaProcessor.GetIsEnabled(),
		"schema":     []map[string]interface{}{buildTerraformSchemaData(ddSchemaProcessor.GetSchema())},
	}

	// Handle the mapper field
	// Group all remappers and category mappers into separate lists
	mappers := ddSchemaProcessor.GetMappers()
	tfRemappers := make([]map[string]interface{}, 0)
	tfCategoryMappers := make([]map[string]interface{}, 0)

	for i := 0; i < len(mappers); i++ {
		if schemaRemapper := mappers[i].LogsSchemaRemapper; schemaRemapper != nil {
			remapperData := map[string]interface{}{
				"name":                 schemaRemapper.GetName(),
				"sources":              schemaRemapper.GetSources(),
				"target":               schemaRemapper.GetTarget(),
				"target_format":        schemaRemapper.GetTargetFormat(),
				"preserve_source":      schemaRemapper.GetPreserveSource(),
				"override_on_conflict": schemaRemapper.GetOverrideOnConflict(),
			}
			tfRemappers = append(tfRemappers, remapperData)
		} else if schemaCategoryMapper := mappers[i].LogsSchemaCategoryMapper; schemaCategoryMapper != nil {
			categoryMapperData := map[string]interface{}{
				"name":       schemaCategoryMapper.GetName(),
				"categories": buildTerraformSchemaCategories(schemaCategoryMapper.GetCategories()),
				"targets":    []map[string]interface{}{buildTerraformSchemaTargets(schemaCategoryMapper.GetTargets())},
			}

			// Only add fallback if it has values or sources
			fallback := schemaCategoryMapper.GetFallback()
			if len(fallback.GetValues()) > 0 || len(fallback.GetSources()) > 0 {
				categoryMapperData["fallback"] = []map[string]interface{}{buildTerraformSchemaFallback(fallback)}
			}

			tfCategoryMappers = append(tfCategoryMappers, categoryMapperData)
		}
	}

	// Create a single mappers block containing both lists
	tfMapper := make(map[string]interface{})
	if len(tfRemappers) > 0 {
		tfMapper[tfSchemaRemapper] = tfRemappers
	}
	if len(tfCategoryMappers) > 0 {
		tfMapper[tfSchemaCategoryMapper] = tfCategoryMappers
	}

	tfProcessor["mappers"] = []map[string]interface{}{tfMapper}
	return tfProcessor
}

func buildTerraformSchemaData(ddSchemaData datadogV1.LogsSchemaData) map[string]interface{} {
	return map[string]interface{}{
		"schema_type": ddSchemaData.GetSchemaType(),
		"version":     ddSchemaData.GetVersion(),
		"class_name":  ddSchemaData.GetClassName(),
		"class_uid":   ddSchemaData.GetClassUid(),
		"profiles":    ddSchemaData.GetProfiles(),
	}
}

func buildTerraformSchemaCategories(ddSchemaCategories []datadogV1.LogsSchemaCategoryMapperCategory) []map[string]interface{} {
	tfCategories := make([]map[string]interface{}, len(ddSchemaCategories))
	for i, ddSchemaCategory := range ddSchemaCategories {
		tfCategories[i] = map[string]interface{}{
			"name":   ddSchemaCategory.GetName(),
			"filter": buildTerraformFilter(&ddSchemaCategory.Filter),
			"id":     ddSchemaCategory.GetId(),
		}
	}
	return tfCategories
}

func buildTerraformSchemaTargets(ddSchemaTargets datadogV1.LogsSchemaCategoryMapperTargets) map[string]interface{} {
	return map[string]interface{}{
		"name": ddSchemaTargets.GetName(),
		"id":   ddSchemaTargets.GetId(),
	}
}

func buildTerraformSchemaFallback(ddSchemaFallback datadogV1.LogsSchemaCategoryMapperFallback) map[string]interface{} {
	// Convert sources map to JSON-encoded strings
	tfSourcesMap := make(map[string]interface{})
	for fieldName, sourceAttrs := range ddSchemaFallback.GetSources() {
		// Encode the source attributes array as JSON
		if jsonBytes, err := json.Marshal(sourceAttrs); err == nil {
			tfSourcesMap[fieldName] = string(jsonBytes)
		}
	}

	return map[string]interface{}{
		"values":  ddSchemaFallback.GetValues(),
		"sources": tfSourcesMap,
	}
}

func buildTerraformServiceRemapper(remapper *datadogV1.LogsServiceRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":    remapper.GetSources(),
		"name":       remapper.GetName(),
		"is_enabled": remapper.GetIsEnabled(),
	}
}

func buildTerraformStatusRemapper(remapper *datadogV1.LogsStatusRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":    remapper.GetSources(),
		"name":       remapper.GetName(),
		"is_enabled": remapper.GetIsEnabled(),
	}
}

func buildTerraformTraceRemapper(remapper *datadogV1.LogsTraceRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":    remapper.GetSources(),
		"name":       remapper.GetName(),
		"is_enabled": remapper.GetIsEnabled(),
	}
}

func buildTerraformCategoryProcessor(ddCategory *datadogV1.LogsCategoryProcessor) map[string]interface{} {
	return map[string]interface{}{
		"target":     ddCategory.GetTarget(),
		"category":   buildTerraformCategories(ddCategory.Categories),
		"name":       ddCategory.GetName(),
		"is_enabled": ddCategory.GetIsEnabled(),
	}
}

func buildTerraformCategories(ddCategories []datadogV1.LogsCategoryProcessorCategory) []map[string]interface{} {
	tfCategories := make([]map[string]interface{}, len(ddCategories))
	for i, ddCategory := range ddCategories {
		tfCategories[i] = map[string]interface{}{
			"name":   ddCategory.GetName(),
			"filter": buildTerraformFilter(ddCategory.Filter),
		}
	}
	return tfCategories
}

func buildTerraformAttributeRemapper(ddAttribute *datadogV1.LogsAttributeRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":              ddAttribute.Sources,
		"source_type":          ddAttribute.GetSourceType(),
		"target":               ddAttribute.GetTarget(),
		"target_type":          ddAttribute.GetTargetType(),
		"target_format":        ddAttribute.GetTargetFormat(),
		"preserve_source":      ddAttribute.GetPreserveSource(),
		"override_on_conflict": ddAttribute.GetOverrideOnConflict(),
		"name":                 ddAttribute.GetName(),
		"is_enabled":           ddAttribute.GetIsEnabled(),
	}
}

func buildTerraformArithmeticProcessor(ddArithmetic *datadogV1.LogsArithmeticProcessor) map[string]interface{} {

	return map[string]interface{}{
		"target":             ddArithmetic.GetTarget(),
		"is_replace_missing": ddArithmetic.GetIsReplaceMissing(),
		"expression":         ddArithmetic.GetExpression(),
		"name":               ddArithmetic.GetName(),
		"is_enabled":         ddArithmetic.GetIsEnabled(),
	}
}

func buildTerraformArrayProcessor(ddArray *datadogV1.LogsArrayProcessor) map[string]interface{} {
	tfProcessor := map[string]interface{}{
		"name":       ddArray.GetName(),
		"is_enabled": ddArray.GetIsEnabled(),
	}

	// Handle the operation field
	operation := ddArray.GetOperation()
	tfOperation := make(map[string]interface{})
	operationList := []map[string]interface{}{tfOperation}

	if appendOp := operation.LogsArrayProcessorOperationAppend; appendOp != nil {
		tfAppend := map[string]interface{}{
			"source":          appendOp.GetSource(),
			"target":          appendOp.GetTarget(),
			"preserve_source": appendOp.GetPreserveSource(),
		}
		tfOperation["append"] = []map[string]interface{}{tfAppend}
	} else if lengthOp := operation.LogsArrayProcessorOperationLength; lengthOp != nil {
		tfLength := map[string]interface{}{
			"source": lengthOp.GetSource(),
			"target": lengthOp.GetTarget(),
		}
		tfOperation["length"] = []map[string]interface{}{tfLength}
	} else if selectOp := operation.LogsArrayProcessorOperationSelect; selectOp != nil {
		tfSelect := map[string]interface{}{
			"source":           selectOp.GetSource(),
			"target":           selectOp.GetTarget(),
			"filter":           selectOp.GetFilter(),
			"value_to_extract": selectOp.GetValueToExtract(),
		}
		tfOperation["select"] = []map[string]interface{}{tfSelect}
	} else if keyValueOp := operation.LogsArrayProcessorOperationExtractKeyValue; keyValueOp != nil {
		tfKeyValue := map[string]interface{}{
			"source":               keyValueOp.GetSource(),
			"key_to_extract":       keyValueOp.GetKeyToExtract(),
			"value_to_extract":     keyValueOp.GetValueToExtract(),
			"target":               keyValueOp.GetTarget(),
			"override_on_conflict": keyValueOp.GetOverrideOnConflict(),
		}
		tfOperation["key_value"] = []map[string]interface{}{tfKeyValue}
	}

	tfProcessor["operation"] = operationList
	return tfProcessor
}

func buildTerraformDecoderProcessor(ddDecoder *datadogV1.LogsDecoderProcessor) map[string]interface{} {
	return map[string]interface{}{
		"name":                    ddDecoder.GetName(),
		"is_enabled":              ddDecoder.GetIsEnabled(),
		"source":                  ddDecoder.GetSource(),
		"target":                  ddDecoder.GetTarget(),
		"binary_to_text_encoding": ddDecoder.GetBinaryToTextEncoding(),
		"input_representation":    ddDecoder.GetInputRepresentation(),
	}
}

func buildTerraformExcludeAttributeProcessor(ddExcludeAttribute *datadogV1.LogsExcludeAttributeProcessor) map[string]interface{} {
	return map[string]interface{}{
		"name":                 ddExcludeAttribute.GetName(),
		"is_enabled":           ddExcludeAttribute.GetIsEnabled(),
		"attribute_to_exclude": ddExcludeAttribute.GetAttributeToExclude(),
	}
}

func buildTerraformArrayMapProcessor(ddProc *datadogV1.LogsArrayMapProcessor) map[string]interface{} {
	tfProc := map[string]interface{}{
		"name":            ddProc.GetName(),
		"is_enabled":      ddProc.GetIsEnabled(),
		"source":          ddProc.GetSource(),
		"target":          ddProc.GetTarget(),
		"preserve_source": ddProc.GetPreserveSource(),
	}
	tfSubs := make([]interface{}, 0, len(ddProc.GetProcessors()))
	for _, sub := range ddProc.GetProcessors() {
		tfSub := map[string]interface{}{}
		if r := sub.LogsArrayMapAttributeRemapper; r != nil {
			m := map[string]interface{}{
				"name":                 r.GetName(),
				"sources":              r.GetSources(),
				"target":               r.GetTarget(),
				"preserve_source":      r.GetPreserveSource(),
				"override_on_conflict": r.GetOverrideOnConflict(),
			}
			if tf, ok := r.GetTargetFormatOk(); ok {
				m["target_format"] = string(*tf)
			}
			tfSub[tfAttributeRemapperProcessor] = []map[string]interface{}{m}
		} else if r := sub.LogsArrayMapArithmeticSubProcessor; r != nil {
			tfSub[tfArithmeticProcessor] = []map[string]interface{}{{
				"name":               r.GetName(),
				"expression":         r.GetExpression(),
				"target":             r.GetTarget(),
				"is_replace_missing": r.GetIsReplaceMissing(),
			}}
		} else if r := sub.LogsArrayMapStringBuilderSubProcessor; r != nil {
			tfSub[tfStringBuilderProcessor] = []map[string]interface{}{{
				"name":               r.GetName(),
				"template":           r.GetTemplate(),
				"target":             r.GetTarget(),
				"is_replace_missing": r.GetIsReplaceMissing(),
			}}
		} else if r := sub.LogsArrayMapCategorySubProcessor; r != nil {
			cats := make([]map[string]interface{}, 0, len(r.GetCategories()))
			for _, c := range r.GetCategories() {
				cats = append(cats, map[string]interface{}{
					"name":   c.GetName(),
					"filter": []map[string]interface{}{{"query": c.Filter.GetQuery()}},
				})
			}
			tfSub[tfCategoryProcessor] = []map[string]interface{}{{
				"name":     r.GetName(),
				"target":   r.GetTarget(),
				"category": cats,
			}}
		}
		tfSubs = append(tfSubs, tfSub)
	}
	tfProc["processors"] = tfSubs
	return tfProc
}

func buildDatadogArrayMapProcessor(tfProc map[string]interface{}) *datadogV1.LogsArrayMapProcessor {
	ddProc := datadogV1.NewLogsArrayMapProcessorWithDefaults()
	if v, ok := tfProc["name"].(string); ok {
		ddProc.SetName(v)
	}
	if v, ok := tfProc["is_enabled"].(bool); ok {
		ddProc.SetIsEnabled(v)
	}
	if v, ok := tfProc["source"].(string); ok {
		ddProc.SetSource(v)
	}
	if v, ok := tfProc["target"].(string); ok {
		ddProc.SetTarget(v)
	}
	if v, ok := tfProc["preserve_source"].(bool); ok {
		ddProc.SetPreserveSource(v)
	}
	if tfSubs, ok := tfProc["processors"].([]interface{}); ok {
		ddSubs := make([]datadogV1.LogsArrayMapSubProcessor, 0, len(tfSubs))
		for _, rawSub := range tfSubs {
			subMap := rawSub.(map[string]interface{})
			if details, ok := subMap[tfAttributeRemapperProcessor].([]interface{}); ok && len(details) > 0 {
				d := details[0].(map[string]interface{})
				r := datadogV1.NewLogsArrayMapAttributeRemapperWithDefaults()
				r.SetSources(buildDatadogSources(d))
				if v, ok := d["target"].(string); ok {
					r.SetTarget(v)
				}
				if v, ok := d["name"].(string); ok {
					r.SetName(v)
				}
				if v, ok := d["preserve_source"].(bool); ok {
					r.SetPreserveSource(v)
				}
				if v, ok := d["override_on_conflict"].(bool); ok {
					r.SetOverrideOnConflict(v)
				}
				if v, ok := d["target_format"].(string); ok && v != "" {
					r.SetTargetFormat(datadogV1.TargetFormatType(v))
				}
				ddSubs = append(ddSubs, datadogV1.LogsArrayMapAttributeRemapperAsLogsArrayMapSubProcessor(r))
			} else if details, ok := subMap[tfArithmeticProcessor].([]interface{}); ok && len(details) > 0 {
				d := details[0].(map[string]interface{})
				r := datadogV1.NewLogsArrayMapArithmeticSubProcessorWithDefaults()
				if v, ok := d["expression"].(string); ok {
					r.SetExpression(v)
				}
				if v, ok := d["target"].(string); ok {
					r.SetTarget(v)
				}
				if v, ok := d["name"].(string); ok {
					r.SetName(v)
				}
				if v, ok := d["is_replace_missing"].(bool); ok {
					r.SetIsReplaceMissing(v)
				}
				ddSubs = append(ddSubs, datadogV1.LogsArrayMapArithmeticSubProcessorAsLogsArrayMapSubProcessor(r))
			} else if details, ok := subMap[tfStringBuilderProcessor].([]interface{}); ok && len(details) > 0 {
				d := details[0].(map[string]interface{})
				r := datadogV1.NewLogsArrayMapStringBuilderSubProcessorWithDefaults()
				if v, ok := d["template"].(string); ok {
					r.SetTemplate(v)
				}
				if v, ok := d["target"].(string); ok {
					r.SetTarget(v)
				}
				if v, ok := d["name"].(string); ok {
					r.SetName(v)
				}
				if v, ok := d["is_replace_missing"].(bool); ok {
					r.SetIsReplaceMissing(v)
				}
				ddSubs = append(ddSubs, datadogV1.LogsArrayMapStringBuilderSubProcessorAsLogsArrayMapSubProcessor(r))
			} else if details, ok := subMap[tfCategoryProcessor].([]interface{}); ok && len(details) > 0 {
				d := details[0].(map[string]interface{})
				r := datadogV1.NewLogsArrayMapCategorySubProcessorWithDefaults()
				if v, ok := d["target"].(string); ok {
					r.SetTarget(v)
				}
				if v, ok := d["name"].(string); ok {
					r.SetName(v)
				}
				if cats, ok := d["category"].([]interface{}); ok {
					ddCats := make([]datadogV1.LogsCategoryProcessorCategory, 0, len(cats))
					for _, rawCat := range cats {
						cat := rawCat.(map[string]interface{})
						ddCat := datadogV1.LogsCategoryProcessorCategory{}
						if n, ok := cat["name"].(string); ok {
							ddCat.SetName(n)
						}
						if filters, ok := cat["filter"].([]interface{}); ok && len(filters) > 0 {
							f := filters[0].(map[string]interface{})
							ddCat.SetFilter(*buildDatadogFilter(f))
						}
						ddCats = append(ddCats, ddCat)
					}
					r.SetCategories(ddCats)
				}
				ddSubs = append(ddSubs, datadogV1.LogsArrayMapCategorySubProcessorAsLogsArrayMapSubProcessor(r))
			}
		}
		ddProc.SetProcessors(ddSubs)
	}
	return ddProc
}

func buildTerraformSpanRemapper(ddSpanRemapper *datadogV1.LogsSpanRemapper) map[string]interface{} {
	return map[string]interface{}{
		"sources":    ddSpanRemapper.GetSources(),
		"name":       ddSpanRemapper.GetName(),
		"is_enabled": ddSpanRemapper.GetIsEnabled(),
	}
}

func buildTerraformFilter(ddFilter *datadogV1.LogsFilter) []map[string]interface{} {
	tfFilter := map[string]interface{}{
		"query": ddFilter.GetQuery(),
	}
	return []map[string]interface{}{tfFilter}
}

func buildDatadogPipeline(d *schema.ResourceData) (*datadogV1.LogsPipeline, error) {
	var ddPipeline datadogV1.LogsPipeline
	ddPipeline.SetName(d.Get("name").(string))
	ddPipeline.SetIsEnabled(d.Get("is_enabled").(bool))
	tagsSet := d.Get("tags").(*schema.Set).List()
	tags := []string{}
	for _, tag := range tagsSet {
		tags = append(tags, tag.(string))
	}
	ddPipeline.SetTags(tags)
	ddPipeline.SetDescription(d.Get("description").(string))
	if tfFilter := d.Get("filter").([]interface{}); len(tfFilter) > 0 {
		filter, ok := tfFilter[0].(map[string]interface{})
		if !ok {
			filter = make(map[string]interface{})
		}
		ddPipeline.SetFilter(*buildDatadogFilter(filter))
	}
	ddProcessors, err := buildDatadogProcessors(d.Get("processor").([]interface{}))
	if err != nil {
		return nil, err
	}
	ddPipeline.SetProcessors(*ddProcessors)
	return &ddPipeline, nil
}

func buildDatadogProcessors(tfProcessors []interface{}) (*[]datadogV1.LogsProcessor, error) {
	ddProcessors := make([]datadogV1.LogsProcessor, len(tfProcessors))
	for i, tfProcessor := range tfProcessors {
		for tfProcessorType, ddProcessorType := range tfProcessorTypes {
			tfProcessorMap := tfProcessor.(map[string]interface{})
			if tfProcessorDetails, exists := tfProcessorMap[tfProcessorType].([]interface{}); exists && len(tfProcessorDetails) > 0 {
				ddProcessor, err := buildDatadogProcessor(ddProcessorType, tfProcessorDetails[0].(map[string]interface{}))
				if err != nil {
					return nil, err
				}
				ddProcessors[i] = *ddProcessor
				break
			}
		}
	}
	return &ddProcessors, nil
}

func buildDatadogProcessor(ddProcessorType string, tfProcessor map[string]interface{}) (*datadogV1.LogsProcessor, error) {
	var ddProcessor = datadogV1.LogsProcessor{}
	var err error
	switch ddProcessorType {
	case string(datadogV1.LOGSARITHMETICPROCESSORTYPE_ARITHMETIC_PROCESSOR):
		ddProcessor = datadogV1.LogsArithmeticProcessorAsLogsProcessor(buildDatadogArithmeticProcessor(tfProcessor))
	case string(datadogV1.LOGSARRAYMAPPROCESSORTYPE_ARRAY_MAP_PROCESSOR):
		ddProcessor = datadogV1.LogsArrayMapProcessorAsLogsProcessor(buildDatadogArrayMapProcessor(tfProcessor))
	case string(datadogV1.LOGSARRAYPROCESSORTYPE_ARRAY_PROCESSOR):
		ddArrayProcessor, err := buildDatadogArrayProcessor(tfProcessor)
		if err != nil {
			return &ddProcessor, err
		}
		ddProcessor = datadogV1.LogsArrayProcessorAsLogsProcessor(ddArrayProcessor)
	case string(datadogV1.LOGSATTRIBUTEREMAPPERTYPE_ATTRIBUTE_REMAPPER):
		ddProcessor = datadogV1.LogsAttributeRemapperAsLogsProcessor(buildDatadogAttributeRemapper(tfProcessor))
	case string(datadogV1.LOGSCATEGORYPROCESSORTYPE_CATEGORY_PROCESSOR):
		ddProcessor = datadogV1.LogsCategoryProcessorAsLogsProcessor(buildDatadogCategoryProcessor(tfProcessor))
	case string(datadogV1.LOGSDATEREMAPPERTYPE_DATE_REMAPPER):
		ddProcessor = datadogV1.LogsDateRemapperAsLogsProcessor(buildDatadogDateRemapperProcessor(tfProcessor))
	case string(datadogV1.LOGSDECODERPROCESSORTYPE_DECODER_PROCESSOR):
		ddProcessor = datadogV1.LogsDecoderProcessorAsLogsProcessor(buildDatadogDecoderProcessor(tfProcessor))
	case string(datadogV1.LOGSEXCLUDEATTRIBUTEPROCESSORTYPE_EXCLUDE_ATTRIBUTE):
		ddProcessor = datadogV1.LogsExcludeAttributeProcessorAsLogsProcessor(buildDatadogExcludeAttributeProcessor(tfProcessor))
	case string(datadogV1.LOGSSCHEMAPROCESSORTYPE_SCHEMA_PROCESSOR):
		ddProcessor = datadogV1.LogsSchemaProcessorAsLogsProcessor(buildDatadogSchemaProcessor(tfProcessor))
	case string(datadogV1.LOGSMESSAGEREMAPPERTYPE_MESSAGE_REMAPPER):
		ddProcessor = datadogV1.LogsMessageRemapperAsLogsProcessor(buildDatadogMessageRemapper(tfProcessor))
	case string(datadogV1.LOGSSERVICEREMAPPERTYPE_SERVICE_REMAPPER):
		ddProcessor = datadogV1.LogsServiceRemapperAsLogsProcessor(buildDatadogServiceRemapper(tfProcessor))
	case string(datadogV1.LOGSSTATUSREMAPPERTYPE_STATUS_REMAPPER):
		ddProcessor = datadogV1.LogsStatusRemapperAsLogsProcessor(buildDatadogStatusRemapper(tfProcessor))
	case string(datadogV1.LOGSTRACEREMAPPERTYPE_TRACE_ID_REMAPPER):
		ddProcessor = datadogV1.LogsTraceRemapperAsLogsProcessor(buildDatadogTraceRemapper(tfProcessor))
	case string(datadogV1.LOGSGEOIPPARSERTYPE_GEO_IP_PARSER):
		ddProcessor = datadogV1.LogsGeoIPParserAsLogsProcessor(buildDatadogGeoIPParser(tfProcessor))
	case string(datadogV1.LOGSGROKPARSERTYPE_GROK_PARSER):
		ddProcessor = datadogV1.LogsGrokParserAsLogsProcessor(buildDatadogGrokParser(tfProcessor))
	case string(datadogV1.LOGSLOOKUPPROCESSORTYPE_LOOKUP_PROCESSOR):
		ddProcessor = datadogV1.LogsLookupProcessorAsLogsProcessor(buildDatadogLookupProcessor(tfProcessor))
	case ddReferenceTableLookupProcessor:
		ddProcessor = datadogV1.ReferenceTableLogsLookupProcessorAsLogsProcessor(buildDatadogReferenceTableLookupProcessor(tfProcessor))
	case string(datadogV1.LOGSPIPELINEPROCESSORTYPE_PIPELINE):
		ddNestedPipeline, err := buildDatadogNestedPipeline(tfProcessor)
		if err != nil {
			return &ddProcessor, err
		}
		ddProcessor = datadogV1.LogsPipelineProcessorAsLogsProcessor(ddNestedPipeline)
	case string(datadogV1.LOGSSTRINGBUILDERPROCESSORTYPE_STRING_BUILDER_PROCESSOR):
		ddProcessor = datadogV1.LogsStringBuilderProcessorAsLogsProcessor(buildDatadogStringBuilderProcessor(tfProcessor))
	case string(datadogV1.LOGSURLPARSERTYPE_URL_PARSER):
		ddProcessor = datadogV1.LogsURLParserAsLogsProcessor(buildDatadogURLParser(tfProcessor))
	case string(datadogV1.LOGSUSERAGENTPARSERTYPE_USER_AGENT_PARSER):
		ddProcessor = datadogV1.LogsUserAgentParserAsLogsProcessor(buildDatadogUserAgentParser(tfProcessor))
	case string(datadogV1.LOGSSPANREMAPPERTYPE_SPAN_ID_REMAPPER):
		ddProcessor = datadogV1.LogsSpanRemapperAsLogsProcessor(buildDatadogSpanRemapper(tfProcessor))
	default:
		err = fmt.Errorf("failed to recoginize processor type: %s", ddProcessorType)
	}

	return &ddProcessor, err
}

func buildDatadogSpanRemapper(tfProcessor map[string]interface{}) *datadogV1.LogsSpanRemapper {
	ddSpanRemapper := datadogV1.NewLogsSpanRemapperWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddSpanRemapper.Sources = ddSources
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddSpanRemapper.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddSpanRemapper.SetIsEnabled(tfIsEnabled)
	}
	return ddSpanRemapper
}

func buildDatadogURLParser(tfProcessor map[string]interface{}) *datadogV1.LogsURLParser {
	ddURLParser := datadogV1.NewLogsURLParserWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddURLParser.Sources = ddSources
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddURLParser.SetTarget(tfTarget)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddURLParser.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddURLParser.SetIsEnabled(tfIsEnabled)
	}
	if tfNormalizeEndingSlashes, exists := tfProcessor["normalize_ending_slashes"].(bool); exists {
		ddURLParser.SetNormalizeEndingSlashes(tfNormalizeEndingSlashes)
	}
	return ddURLParser
}

func buildDatadogUserAgentParser(tfProcessor map[string]interface{}) *datadogV1.LogsUserAgentParser {
	ddUserAgentParser := datadogV1.NewLogsUserAgentParserWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddUserAgentParser.Sources = ddSources
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddUserAgentParser.SetTarget(tfTarget)
	}
	if tfIsEncoded, exists := tfProcessor["is_encoded"].(bool); exists {
		ddUserAgentParser.SetIsEncoded(tfIsEncoded)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddUserAgentParser.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddUserAgentParser.SetIsEnabled(tfIsEnabled)
	}
	return ddUserAgentParser
}

func buildDatadogLookupProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsLookupProcessor {
	ddLookupProcessor := datadogV1.NewLogsLookupProcessorWithDefaults()
	if tfSource, exists := tfProcessor["source"].(string); exists {
		ddLookupProcessor.SetSource(tfSource)
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddLookupProcessor.SetTarget(tfTarget)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddLookupProcessor.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddLookupProcessor.SetIsEnabled(tfIsEnabled)
	}
	if tfLookupTable, exists := tfProcessor["lookup_table"].([]interface{}); exists && len(tfLookupTable) > 0 {
		ddLookupTable := make([]string, len(tfLookupTable))
		for i, tfLookupLine := range tfLookupTable {
			ddLookupTable[i] = tfLookupLine.(string)
		}
		ddLookupProcessor.SetLookupTable(ddLookupTable)
	}
	if tfDefaultLookup, exists := tfProcessor["default_lookup"].(string); exists && len(tfDefaultLookup) > 0 {
		ddLookupProcessor.SetDefaultLookup(tfDefaultLookup)
	}
	return ddLookupProcessor
}

func buildDatadogReferenceTableLookupProcessor(tfProcessor map[string]interface{}) *datadogV1.ReferenceTableLogsLookupProcessor {
	ddLookupProcessor := datadogV1.NewReferenceTableLogsLookupProcessorWithDefaults()
	if tfSource, exists := tfProcessor["source"].(string); exists {
		ddLookupProcessor.SetSource(tfSource)
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddLookupProcessor.SetTarget(tfTarget)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddLookupProcessor.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddLookupProcessor.SetIsEnabled(tfIsEnabled)
	}
	if tfReferenceTable, exists := tfProcessor["lookup_enrichment_table"].(string); exists {
		ddLookupProcessor.SetLookupEnrichmentTable(tfReferenceTable)
	}
	return ddLookupProcessor
}

func buildDatadogNestedPipeline(tfProcessor map[string]interface{}) (*datadogV1.LogsPipelineProcessor, error) {
	ddNestedPipeline := datadogV1.NewLogsPipelineProcessorWithDefaults()
	if tfFilter, exist := tfProcessor["filter"].([]interface{}); exist && len(tfFilter) > 0 {
		filter, ok := tfFilter[0].(map[string]interface{})
		if !ok {
			filter = make(map[string]interface{})
		}
		ddNestedPipeline.SetFilter(*buildDatadogFilter(filter))
	}
	if tfProcessors, exists := tfProcessor["processor"].([]interface{}); exists && len(tfProcessors) > 0 {
		ddProcessors, err := buildDatadogProcessors(tfProcessors)
		if err != nil {
			return ddNestedPipeline, err
		}
		ddNestedPipeline.Processors = *ddProcessors
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddNestedPipeline.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddNestedPipeline.SetIsEnabled(tfIsEnabled)
	}
	if tfTags, exists := tfProcessor["tags"].(*schema.Set); exists {
		tagsSet := tfTags.List()
		tags := []string{}
		for _, tag := range tagsSet {
			tags = append(tags, tag.(string))
		}
		ddNestedPipeline.SetTags(tags)
	}
	if tfDescription, exists := tfProcessor["description"].(string); exists {
		ddNestedPipeline.SetDescription(tfDescription)
	}
	return ddNestedPipeline, nil
}

func buildDatadogStringBuilderProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsStringBuilderProcessor {
	ddStringBuilder := datadogV1.NewLogsStringBuilderProcessorWithDefaults()
	if tfTemplate, exists := tfProcessor["template"].(string); exists {
		ddStringBuilder.SetTemplate(tfTemplate)
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddStringBuilder.SetTarget(tfTarget)
	}
	if tfReplaceMissing, exists := tfProcessor["is_replace_missing"].(bool); exists {
		ddStringBuilder.SetIsReplaceMissing(tfReplaceMissing)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddStringBuilder.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddStringBuilder.SetIsEnabled(tfIsEnabled)
	}
	return ddStringBuilder
}

func buildDatadogGeoIPParser(tfProcessor map[string]interface{}) *datadogV1.LogsGeoIPParser {
	ddGeoIPParser := datadogV1.NewLogsGeoIPParserWithDefaults()
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddGeoIPParser.SetTarget(tfTarget)
	}
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddGeoIPParser.SetSources(ddSources)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddGeoIPParser.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddGeoIPParser.SetIsEnabled(tfIsEnabled)
	}
	return ddGeoIPParser
}

func buildDatadogGrokParser(tfProcessor map[string]interface{}) *datadogV1.LogsGrokParser {
	ddGrokParser := datadogV1.NewLogsGrokParserWithDefaults()
	if tfSource, exists := tfProcessor["source"].(string); exists {
		ddGrokParser.SetSource(tfSource)
	}
	if tfSamples, exists := tfProcessor["samples"].([]interface{}); exists && len(tfSamples) > 0 {
		ddSamples := make([]string, len(tfSamples))
		for i, tfSample := range tfSamples {
			if tfSampleValue, ok := tfSample.(string); ok {
				ddSamples[i] = tfSampleValue
			}
		}
		ddGrokParser.SetSamples(ddSamples)
	}
	if tfGrok, exists := tfProcessor["grok"].([]interface{}); exists && len(tfGrok) > 0 {
		ddGrok := datadogV1.LogsGrokParserRules{}
		tfGrokRule := tfGrok[0].(map[string]interface{})
		if tfSupportRule, exist := tfGrokRule["support_rules"].(string); exist {
			ddGrok.SetSupportRules(tfSupportRule)
		}
		if tfMatchRule, exist := tfGrokRule["match_rules"].(string); exist {
			ddGrok.SetMatchRules(tfMatchRule)
		}
		ddGrokParser.SetGrok(ddGrok)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddGrokParser.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddGrokParser.SetIsEnabled(tfIsEnabled)
	}
	return ddGrokParser
}

func buildDatadogMessageRemapper(tfProcessor map[string]interface{}) *datadogV1.LogsMessageRemapper {
	ddRemapper := datadogV1.NewLogsMessageRemapperWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddRemapper.SetSources(ddSources)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddRemapper.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddRemapper.SetIsEnabled(tfIsEnabled)
	}
	return ddRemapper
}

func buildDatadogServiceRemapper(tfProcessor map[string]interface{}) *datadogV1.LogsServiceRemapper {
	ddRemapper := datadogV1.NewLogsServiceRemapperWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddRemapper.Sources = ddSources
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddRemapper.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddRemapper.SetIsEnabled(tfIsEnabled)
	}
	return ddRemapper
}

func buildDatadogStatusRemapper(tfProcessor map[string]interface{}) *datadogV1.LogsStatusRemapper {
	ddRemapper := datadogV1.NewLogsStatusRemapperWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddRemapper.Sources = ddSources
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddRemapper.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddRemapper.SetIsEnabled(tfIsEnabled)
	}
	return ddRemapper
}

func buildDatadogTraceRemapper(tfProcessor map[string]interface{}) *datadogV1.LogsTraceRemapper {
	ddRemapper := datadogV1.NewLogsTraceRemapperWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddRemapper.Sources = ddSources
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddRemapper.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddRemapper.SetIsEnabled(tfIsEnabled)
	}
	return ddRemapper
}

func buildDatadogCategoryProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsCategoryProcessor {
	ddCategory := datadogV1.NewLogsCategoryProcessorWithDefaults()
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddCategory.SetTarget(tfTarget)
	}
	if tfCategories, exists := tfProcessor["category"].([]interface{}); exists {
		ddCategories := make([]datadogV1.LogsCategoryProcessorCategory, len(tfCategories))
		for i, tfC := range tfCategories {
			tfCategory := tfC.(map[string]interface{})
			ddCategory := datadogV1.LogsCategoryProcessorCategory{}
			if tfName, exist := tfCategory["name"].(string); exist {
				ddCategory.SetName(tfName)
			}
			if tfFilter, exist := tfCategory["filter"].([]interface{}); exist && len(tfFilter) > 0 {
				filter, ok := tfFilter[0].(map[string]interface{})
				if !ok {
					filter = make(map[string]interface{})
				}
				ddCategory.SetFilter(*buildDatadogFilter(filter))
			}

			ddCategories[i] = ddCategory
		}
		ddCategory.SetCategories(ddCategories)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddCategory.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddCategory.SetIsEnabled(tfIsEnabled)
	}
	return ddCategory
}

func buildDatadogAttributeRemapper(tfProcessor map[string]interface{}) *datadogV1.LogsAttributeRemapper {
	ddAttribute := datadogV1.NewLogsAttributeRemapperWithDefaults()

	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddAttribute.Sources = ddSources
	}
	if tfSourceType, exists := tfProcessor["source_type"].(string); exists {
		ddAttribute.SetSourceType(tfSourceType)
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddAttribute.SetTarget(tfTarget)
	}
	if tfTargetType, exists := tfProcessor["target_type"].(string); exists {
		ddAttribute.SetTargetType(tfTargetType)
	}
	if tfTargetFormat, exists := tfProcessor["target_format"].(string); exists && (tfTargetFormat != "") {
		ddAttribute.SetTargetFormat(datadogV1.TargetFormatType(tfTargetFormat))
	}
	if tfPreserveSource, exists := tfProcessor["preserve_source"].(bool); exists {
		ddAttribute.SetPreserveSource(tfPreserveSource)
	}
	if tfOverrideOnConflict, exists := tfProcessor["override_on_conflict"].(bool); exists {
		ddAttribute.SetOverrideOnConflict(tfOverrideOnConflict)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddAttribute.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddAttribute.SetIsEnabled(tfIsEnabled)
	}
	return ddAttribute
}

func buildDatadogSources(tfProcessor map[string]interface{}) []string {
	if tfSources, exists := tfProcessor["sources"].([]interface{}); exists && len(tfSources) > 0 {
		ddSources := make([]string, len(tfSources))
		for i, tfSource := range tfSources {
			ddSources[i] = tfSource.(string)
		}
		return ddSources
	}
	return nil
}

func buildDatadogTargets(tfMapper map[string]interface{}) *datadogV1.LogsSchemaCategoryMapperTargets {
	if tfTargetsList, exists := tfMapper["targets"].([]interface{}); exists && len(tfTargetsList) > 0 {
		tfTargets := tfTargetsList[0].(map[string]interface{})
		ddTargets := datadogV1.NewLogsSchemaCategoryMapperTargets()

		if tfName, exists := tfTargets["name"].(string); exists {
			ddTargets.SetName(tfName)
		}
		if tfId, exists := tfTargets["id"].(string); exists {
			ddTargets.SetId(tfId)
		}
		return ddTargets
	}
	return nil
}

func buildDatadogArithmeticProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsArithmeticProcessor {
	ddArithmetic := datadogV1.NewLogsArithmeticProcessorWithDefaults()
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddArithmetic.SetTarget(tfTarget)
	}
	if tfExpression, exists := tfProcessor["expression"].(string); exists {
		ddArithmetic.SetExpression(tfExpression)
	}
	if tfIsReplaceMissing, exists := tfProcessor["is_replace_missing"].(bool); exists {
		ddArithmetic.SetIsReplaceMissing(tfIsReplaceMissing)
	}
	if tfName, exists := tfProcessor["name"].(string); exists {
		ddArithmetic.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddArithmetic.SetIsEnabled(tfIsEnabled)
	}
	return ddArithmetic
}

func buildDatadogArrayProcessor(tfProcessor map[string]interface{}) (*datadogV1.LogsArrayProcessor, error) {
	ddArray := datadogV1.NewLogsArrayProcessorWithDefaults()
	ddArray.SetType(datadogV1.LOGSARRAYPROCESSORTYPE_ARRAY_PROCESSOR)

	if tfName, exists := tfProcessor["name"].(string); exists {
		ddArray.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddArray.SetIsEnabled(tfIsEnabled)
	}

	// Handle operation field
	if tfOperations, exists := tfProcessor["operation"].([]interface{}); exists && len(tfOperations) > 0 {
		tfOperation := tfOperations[0].(map[string]interface{})
		operation := datadogV1.LogsArrayProcessorOperation{}

		// Check for append operation
		if tfAppends, exists := tfOperation["append"].([]interface{}); exists && len(tfAppends) > 0 {
			tfAppend := tfAppends[0].(map[string]interface{})
			appendOp := datadogV1.NewLogsArrayProcessorOperationAppendWithDefaults()
			appendOp.SetType(datadogV1.LOGSARRAYPROCESSOROPERATIONAPPENDTYPE_APPEND)

			if source, exists := tfAppend["source"].(string); exists {
				appendOp.SetSource(source)
			}
			if target, exists := tfAppend["target"].(string); exists {
				appendOp.SetTarget(target)
			}
			if preserveSource, exists := tfAppend["preserve_source"].(bool); exists {
				appendOp.SetPreserveSource(preserveSource)
			}

			operation.LogsArrayProcessorOperationAppend = appendOp
		} else if tfLengths, exists := tfOperation["length"].([]interface{}); exists && len(tfLengths) > 0 {
			// Check for length operation
			tfLength := tfLengths[0].(map[string]interface{})
			lengthOp := datadogV1.NewLogsArrayProcessorOperationLengthWithDefaults()
			lengthOp.SetType(datadogV1.LOGSARRAYPROCESSOROPERATIONLENGTHTYPE_LENGTH)

			if source, exists := tfLength["source"].(string); exists {
				lengthOp.SetSource(source)
			}
			if target, exists := tfLength["target"].(string); exists {
				lengthOp.SetTarget(target)
			}

			operation.LogsArrayProcessorOperationLength = lengthOp
		} else if tfSelects, exists := tfOperation["select"].([]interface{}); exists && len(tfSelects) > 0 {
			// Check for select operation
			tfSelect := tfSelects[0].(map[string]interface{})
			selectOp := datadogV1.NewLogsArrayProcessorOperationSelectWithDefaults()
			selectOp.SetType(datadogV1.LOGSARRAYPROCESSOROPERATIONSELECTTYPE_SELECT)

			if source, exists := tfSelect["source"].(string); exists {
				selectOp.SetSource(source)
			}
			if target, exists := tfSelect["target"].(string); exists {
				selectOp.SetTarget(target)
			}
			if filter, exists := tfSelect["filter"].(string); exists {
				selectOp.SetFilter(filter)
			}
			if valueToExtract, exists := tfSelect["value_to_extract"].(string); exists {
				selectOp.SetValueToExtract(valueToExtract)
			}

			operation.LogsArrayProcessorOperationSelect = selectOp
		} else if tfKeyValues, exists := tfOperation["key_value"].([]interface{}); exists && len(tfKeyValues) > 0 {
			// Check for key_value operation
			tfKeyValue := tfKeyValues[0].(map[string]interface{})
			keyValueOp := datadogV1.NewLogsArrayProcessorOperationExtractKeyValueWithDefaults()
			keyValueOp.SetType(datadogV1.LOGSARRAYPROCESSOROPERATIONEXTRACTKEYVALUETYPE_KEY_VALUE)

			if source, exists := tfKeyValue["source"].(string); exists {
				keyValueOp.SetSource(source)
			}
			if keyToExtract, exists := tfKeyValue["key_to_extract"].(string); exists {
				keyValueOp.SetKeyToExtract(keyToExtract)
			}
			if valueToExtract, exists := tfKeyValue["value_to_extract"].(string); exists {
				keyValueOp.SetValueToExtract(valueToExtract)
			}
			if target, exists := tfKeyValue["target"].(string); exists && target != "" {
				keyValueOp.SetTarget(target)
			}
			if overrideOnConflict, exists := tfKeyValue["override_on_conflict"].(bool); exists {
				keyValueOp.SetOverrideOnConflict(overrideOnConflict)
			}

			operation.LogsArrayProcessorOperationExtractKeyValue = keyValueOp
		} else {
			return nil, fmt.Errorf("array processor must have exactly one operation type: append, length, select, or key_value")
		}

		ddArray.SetOperation(operation)
	}

	return ddArray, nil
}

func buildDatadogDecoderProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsDecoderProcessor {
	ddDecoder := datadogV1.NewLogsDecoderProcessorWithDefaults()

	if tfName, exists := tfProcessor["name"].(string); exists {
		ddDecoder.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddDecoder.SetIsEnabled(tfIsEnabled)
	}
	if tfTarget, exists := tfProcessor["target"].(string); exists {
		ddDecoder.SetTarget(tfTarget)
	}
	if tfSource, exists := tfProcessor["source"].(string); exists {
		ddDecoder.SetSource(tfSource)
	}
	if tfBinaryToTextEncoding, exists := tfProcessor["binary_to_text_encoding"].(string); exists {
		ddDecoder.SetBinaryToTextEncoding(datadogV1.LogsDecoderProcessorBinaryToTextEncoding(tfBinaryToTextEncoding))
	}
	if tfInputRepresentation, exists := tfProcessor["input_representation"].(string); exists {
		ddDecoder.SetInputRepresentation(datadogV1.LogsDecoderProcessorInputRepresentation(tfInputRepresentation))
	}
	return ddDecoder
}

func buildDatadogExcludeAttributeProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsExcludeAttributeProcessor {
	ddExcludeAttribute := datadogV1.NewLogsExcludeAttributeProcessorWithDefaults()

	if tfName, exists := tfProcessor["name"].(string); exists {
		ddExcludeAttribute.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddExcludeAttribute.SetIsEnabled(tfIsEnabled)
	}
	if tfAttributeToExclude, exists := tfProcessor["attribute_to_exclude"].(string); exists {
		ddExcludeAttribute.SetAttributeToExclude(tfAttributeToExclude)
	}
	return ddExcludeAttribute
}

func buildDatadogDateRemapperProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsDateRemapper {
	ddDate := datadogV1.NewLogsDateRemapperWithDefaults()
	if ddSources := buildDatadogSources(tfProcessor); ddSources != nil {
		ddDate.SetSources(ddSources)
	}

	if tfName, exists := tfProcessor["name"].(string); exists {
		ddDate.SetName(tfName)
	}
	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddDate.SetIsEnabled(tfIsEnabled)
	}
	return ddDate
}

func buildDatadogSchemaProcessor(tfProcessor map[string]interface{}) *datadogV1.LogsSchemaProcessor {
	ddSchemaProcessor := datadogV1.NewLogsSchemaProcessorWithDefaults()
	ddSchemaProcessor.SetType(datadogV1.LOGSSCHEMAPROCESSORTYPE_SCHEMA_PROCESSOR)

	if tfName, exists := tfProcessor["name"].(string); exists {
		ddSchemaProcessor.SetName(tfName)
	}

	if tfIsEnabled, exists := tfProcessor["is_enabled"].(bool); exists {
		ddSchemaProcessor.SetIsEnabled(tfIsEnabled)
	}

	if tfMappers, exists := tfProcessor["mappers"].([]interface{}); exists && len(tfMappers) > 0 {
		// Expect a single mappers block containing lists of each mapper type
		tfMapper := tfMappers[0].(map[string]interface{})
		ddMappers := make([]datadogV1.LogsSchemaMapper, 0)

		// Process all schema_remapper items
		if tfSchemaRemapperList, exists := tfMapper[tfSchemaRemapper].([]interface{}); exists {
			for _, tfRemapper := range tfSchemaRemapperList {
				schemaRemapperMap := tfRemapper.(map[string]interface{})
				schemaRemapper := datadogV1.NewLogsSchemaRemapperWithDefaults()
				schemaRemapper.SetType(datadogV1.LOGSSCHEMAREMAPPERTYPE_SCHEMA_REMAPPER)

				if name, exists := schemaRemapperMap["name"].(string); exists {
					schemaRemapper.SetName(name)
				}
				if ddSources := buildDatadogSources(schemaRemapperMap); ddSources != nil {
					schemaRemapper.SetSources(ddSources)
				}
				if target, exists := schemaRemapperMap["target"].(string); exists {
					schemaRemapper.SetTarget(target)
				}
				if targetFormat, exists := schemaRemapperMap["target_format"].(string); exists && (targetFormat != "") {
					schemaRemapper.SetTargetFormat(datadogV1.TargetFormatType(targetFormat))
				}
				if preserveSource, exists := schemaRemapperMap["preserve_source"].(bool); exists {
					schemaRemapper.SetPreserveSource(preserveSource)
				}
				if overrideOnConflict, exists := schemaRemapperMap["override_on_conflict"].(bool); exists {
					schemaRemapper.SetOverrideOnConflict(overrideOnConflict)
				}
				ddMappers = append(ddMappers, datadogV1.LogsSchemaMapper{LogsSchemaRemapper: schemaRemapper})
			}
		}

		// Process all schema_category_mapper items
		if tfSchemaCategoryMapperList, exists := tfMapper[tfSchemaCategoryMapper].([]interface{}); exists {
			for _, tfCategoryMapper := range tfSchemaCategoryMapperList {
				schemaCategoryMapperMap := tfCategoryMapper.(map[string]interface{})
				schemaCategoryMapper := datadogV1.NewLogsSchemaCategoryMapperWithDefaults()
				schemaCategoryMapper.SetType(datadogV1.LOGSSCHEMACATEGORYMAPPERTYPE_SCHEMA_CATEGORY_MAPPER)

				if name, exists := schemaCategoryMapperMap["name"].(string); exists {
					schemaCategoryMapper.SetName(name)
				}
				if tfCategories, exists := schemaCategoryMapperMap["categories"].([]interface{}); exists {
					ddCategories := make([]datadogV1.LogsSchemaCategoryMapperCategory, len(tfCategories))
					for i, tfC := range tfCategories {
						tfCategory := tfC.(map[string]interface{})
						ddCategory := datadogV1.NewLogsSchemaCategoryMapperCategoryWithDefaults()

						if tfName, exists := tfCategory["name"].(string); exists {
							ddCategory.SetName(tfName)
						}
						if tfFilter, exists := tfCategory["filter"].([]interface{}); exists && len(tfFilter) > 0 {
							filter, ok := tfFilter[0].(map[string]interface{})
							if !ok {
								filter = make(map[string]interface{})
							}
							ddCategory.SetFilter(*buildDatadogFilter(filter))
						}
						if tfId, exists := tfCategory["id"].(int); exists {
							ddCategory.SetId(int64(tfId))
						}

						ddCategories[i] = *ddCategory
					}

					schemaCategoryMapper.SetCategories(ddCategories)
				}
				if ddTargets := buildDatadogTargets(schemaCategoryMapperMap); ddTargets != nil {
					schemaCategoryMapper.SetTargets(*ddTargets)
				}
				if ddFallback := buildDatadogFallback(schemaCategoryMapperMap); ddFallback != nil {
					schemaCategoryMapper.SetFallback(*ddFallback)
				}
				ddMappers = append(ddMappers, datadogV1.LogsSchemaMapper{LogsSchemaCategoryMapper: schemaCategoryMapper})
			}
		}

		ddSchemaProcessor.SetMappers(ddMappers)
	}

	if tfSchemaList, exists := tfProcessor["schema"].([]interface{}); exists && len(tfSchemaList) > 0 {
		tfSchema := tfSchemaList[0].(map[string]interface{})
		ddSchemaProcessor.SetSchema(*buildDatadogSchemaData(tfSchema))
	}

	return ddSchemaProcessor
}

func buildDatadogFilter(tfFilter map[string]interface{}) *datadogV1.LogsFilter {
	ddFilter := datadogV1.LogsFilter{}
	var query string
	if tfQuery, exists := tfFilter["query"].(string); exists {
		query = tfQuery
	}
	ddFilter.SetQuery(query)
	return &ddFilter
}

func buildDatadogFallback(tfMapper map[string]interface{}) *datadogV1.LogsSchemaCategoryMapperFallback {
	if tfFallbackList, exists := tfMapper["fallback"].([]interface{}); exists && len(tfFallbackList) > 0 {
		tfFallback := tfFallbackList[0].(map[string]interface{})
		ddFallback := datadogV1.NewLogsSchemaCategoryMapperFallback()

		if tfValues, exists := tfFallback["values"].(map[string]interface{}); exists {
			ddValues := make(map[string]string, len(tfValues))
			for key, value := range tfValues {
				if strValue, ok := value.(string); ok {
					ddValues[key] = strValue
				}
			}
			ddFallback.SetValues(ddValues)
		}

		if tfSourcesMap, exists := tfFallback["sources"].(map[string]interface{}); exists {
			ddSources := make(map[string][]string)
			for fieldName, value := range tfSourcesMap {
				// Decode JSON-encoded array of source attributes
				if jsonStr, ok := value.(string); ok {
					var sourceAttrs []string
					if err := json.Unmarshal([]byte(jsonStr), &sourceAttrs); err == nil {
						ddSources[fieldName] = sourceAttrs
					}
				}
			}
			ddFallback.SetSources(ddSources)
		}
		return ddFallback
	}
	return nil
}

func buildDatadogSchemaData(tfSchema map[string]interface{}) *datadogV1.LogsSchemaData {
	ddSchemaData := datadogV1.NewLogsSchemaDataWithDefaults()

	if tfSchemaType, exists := tfSchema["schema_type"].(string); exists {
		ddSchemaData.SetSchemaType(tfSchemaType)
	}
	if tfVersion, exists := tfSchema["version"].(string); exists {
		ddSchemaData.SetVersion(tfVersion)
	}
	if tfClassName, exists := tfSchema["class_name"].(string); exists {
		ddSchemaData.SetClassName(tfClassName)
	}
	if tfClassUid, exists := tfSchema["class_uid"].(int); exists {
		ddSchemaData.SetClassUid(int64(tfClassUid))
	}
	if tfProfiles, exists := tfSchema["profiles"].([]interface{}); exists {
		ddProfiles := make([]string, len(tfProfiles))
		for i, profile := range tfProfiles {
			if strProf, ok := profile.(string); ok {
				ddProfiles[i] = strProf
			}
		}
		ddSchemaData.SetProfiles(ddProfiles)
	}
	return ddSchemaData
}

func getPipelineSchema(isNested bool) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name":        {Type: schema.TypeString, Required: true},
		"is_enabled":  {Type: schema.TypeBool, Optional: true},
		"tags":        {Type: schema.TypeSet, Optional: true, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
		"description": {Type: schema.TypeString, Optional: true},
		"filter": {
			Type:     schema.TypeList,
			Required: true,
			Elem:     getFilterSchema(),
		},
		"processor": {
			Type:     schema.TypeList,
			Optional: true,
			Elem: &schema.Resource{
				Schema: getProcessorSchema(isNested),
			},
		},
	}
}

func getProcessorSchema(isNested bool) map[string]*schema.Schema {
	var processorsSchema = make(map[string]*schema.Schema)
	if !isNested {
		processorsSchema[tfNestedPipelineProcessor] = &schema.Schema{
			Type:     schema.TypeList,
			MaxItems: 1,
			Optional: true,
			Elem: &schema.Resource{
				Schema: getPipelineSchema(!isNested),
			},
		}
	}
	for tfProcessorType, processor := range tfProcessors {
		processorsSchema[tfProcessorType] = processor
	}
	return processorsSchema
}

func getFilterSchema() *schema.Resource {
	return &schema.Resource{
		Schema: map[string]*schema.Schema{
			"query": {
				Description: "Filter criteria of the category.",
				Type:        schema.TypeString,
				Required:    true,
			},
		},
	}
}
