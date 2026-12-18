package dashboardmapping

// field_groups.go
//
// All reusable []FieldSpec variables that mirror OpenAPI components/schemas/ entries.
// Each variable is named after the OpenAPI schema it corresponds to (camelCase).
// A comment on each variable identifies the OpenAPI schema and which widget types use it.
//
// Sections:
//   - Shared Widget Field Groups (OpenAPI: WidgetCustomLink, WidgetTime, etc.)
//   - Query Field Groups (OpenAPI: LogQueryDefinition, etc.)
//   - Formula Field Groups (OpenAPI: WidgetFormula, etc.)
//   - Widget-level Field Groups (per widget type: hostmap, geomap, scatterplot, etc.)
//   - Dashboard Top-Level Field Groups

// ============================================================
// Shared Widget Field Groups (OpenAPI: WidgetCustomLink, etc.)
// ============================================================
// (base groups used by commonWidgetFields)

// widgetCustomLinkFields corresponds to OpenAPI components/schemas/WidgetCustomLink.
// Used by: timeseries, toplist, query_value, change, heatmap, hostmap,
//
//	geomap, scatterplot, service_map, sunburst, table, topology_map,
//	run_workflow (13 widget types).
//
// HCL key: "custom_link" (singular Terraform convention)
// JSON key: "custom_links" (plural, matching OpenAPI)
var widgetCustomLinkFields = []FieldSpec{
	{HCLKey: "label", Type: TypeString, OmitEmpty: true,
		Description: "The label for the custom link URL. Keep the label short and descriptive. Use metrics and tags as variables."},
	{HCLKey: "link", Type: TypeString, OmitEmpty: true,
		Description: "The URL of the custom link. URL must include `http` or `https`. A relative URL must start with `/`."},
	{HCLKey: "is_hidden", Type: TypeBool, OmitEmpty: true,
		Description: "The flag for toggling context menu link visibility."},
	{HCLKey: "override_label", Type: TypeString, OmitEmpty: true,
		Description: "The label ID that refers to a context menu link. Can be `logs`, `hosts`, `traces`, `profiles`, `processes`, `containers`, or `rum`."},
}

// widgetCustomLinkField is the standard custom_link FieldSpec entry used by
// widgets that support custom_links per the OpenAPI spec.
// HCL: "custom_link" (singular) → JSON: "custom_links" (plural)
var widgetCustomLinkField = FieldSpec{
	HCLKey:      "custom_link",
	JSONKey:     "custom_links",
	Type:        TypeBlockList,
	OmitEmpty:   true,
	Children:    widgetCustomLinkFields,
	Description: "A nested block describing a custom link. Multiple `custom_link` blocks are allowed using the structure below.",
}

// HeatgridWidgetFormula is intentionally separate from WidgetFormula: the
// Heatgrid API does not accept table-only formula fields.
var heatgridWidgetFormulaFields = []FieldSpec{
	{HCLKey: "formula_expression", JSONKey: "formula", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Expression built from the queries in this request."},
	{HCLKey: "limit", Type: TypeBlock, OmitEmpty: true,
		Description: "Limit on the formula results.", Children: widgetFormulaLimitFields},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true,
		Description: "Expression alias."},
	{HCLKey: "conditional_formats", Type: TypeBlockList, OmitEmpty: true,
		Description: "Conditional formatting rules stored with the formula; these do not control heatgrid cell colors.",
		Children:    widgetConditionalFormatFields},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Formula style.", Children: widgetFormulaStyleFields},
	{HCLKey: "number_format", Type: TypeBlock, OmitEmpty: true,
		Description: "Formula number format.", Children: widgetNumberFormatFields},
}

// HeatgridWidgetRequest contains only formula/function queries. Its
// response_format is injected by heatgridFormulaRequestConfig.
var heatgridWidgetRequestFields = []FieldSpec{
	{HCLKey: "query", JSONKey: "queries", Type: TypeBlockList, OmitEmpty: false, Required: true, MinItems: 1,
		Description: "Queries returned directly or combined in a formula.",
		Children:    formulaAndFunctionQueryFields},
	{HCLKey: "formula", JSONKey: "formulas", Type: TypeBlockList, OmitEmpty: true,
		Description: "Formula displayed by the heatgrid.",
		Children:    heatgridWidgetFormulaFields},
}

var heatgridSortByValueFields = []FieldSpec{
	{HCLKey: "order", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Sort direction.", ValidValues: []string{"asc", "desc"}},
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Aggregation over the displayed time range.", ValidValues: []string{"avg", "min", "max", "sum"}},
}

var heatgridSortByLabelFields = []FieldSpec{
	{HCLKey: "order", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Sort direction.", ValidValues: []string{"asc", "desc"}},
}

var heatgridSortFields = []FieldSpec{
	{HCLKey: "nesting_display", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Display groups as flat rows.", ValidValues: []string{"flat"}},
	{HCLKey: "sort_by", Type: TypeOneOf, OmitEmpty: false, Required: true,
		Description:   "Sort rows by aggregated value or by group label.",
		Discriminator: &OneOfDiscriminator{JSONKey: "property"},
		Children: []FieldSpec{
			{HCLKey: "value", Type: TypeBlock, OmitEmpty: true,
				Description:   "Sort by aggregated value.",
				Discriminator: &OneOfDiscriminator{Value: "value"},
				Children:      heatgridSortByValueFields},
			{HCLKey: "label", Type: TypeBlock, OmitEmpty: true,
				Description:   "Sort by group label.",
				Discriminator: &OneOfDiscriminator{Value: "label"},
				Children:      heatgridSortByLabelFields},
		}},
}

var heatgridColorStopFields = []FieldSpec{
	{HCLKey: "position", Type: TypeInt, OmitEmpty: true, PreserveZero: true, Required: true,
		Description: "Position in the gradient, from 0 to 100."},
	{HCLKey: "color", Type: TypeJSON, OmitEmpty: false, Required: true,
		Description: "Color as a JSON string or a two-element array of light and dark colors. Use `jsonencode()` to encode."},
}

var heatgridColorBinFields = []FieldSpec{
	{HCLKey: "color", Type: TypeJSON, OmitEmpty: false, Required: true,
		Description: "Color as a JSON string or a two-element array of light and dark colors. Use `jsonencode()` to encode."},
	{HCLKey: "lower_bound", Type: TypeFloat, OmitEmpty: true, PreserveZero: true,
		Description: "Inclusive lower threshold. Omit on the first bin."},
	{HCLKey: "label", Type: TypeString, OmitEmpty: true,
		Description: "Name of the bin shown in the cell tooltip."},
}

// The OpenAPI color oneOf uses both mode and source as discriminators. A flat
// block preserves all four variants without requiring per-variant engine logic.
var heatgridColorConfigFields = []FieldSpec{
	{HCLKey: "mode", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Continuous gradient or discrete thresholds.", ValidValues: []string{"gradient", "discrete"}},
	{HCLKey: "source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Preset palette or custom colors.", ValidValues: []string{"preset", "custom"}},
	{HCLKey: "preset_name", Type: TypeString, OmitEmpty: true,
		Description: "Palette name when source is preset."},
	{HCLKey: "stop", JSONKey: "stops", Type: TypeBlockList, OmitEmpty: true, MinItems: 2, MaxItems: 6,
		Description: "Custom gradient stops in ascending position order.", Children: heatgridColorStopFields},
	{HCLKey: "bin", JSONKey: "bins", Type: TypeBlockList, OmitEmpty: true, MinItems: 2, MaxItems: 6,
		Description: "Custom discrete color bins in ascending lower-bound order.", Children: heatgridColorBinFields},
}

var heatgridLegendFields = []FieldSpec{
	{HCLKey: "show_caption", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to display the legend caption."},
}

var heatgridTextFormatMatchFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Comparison used to match a group label.",
		ValidValues: []string{"is", "is_not", "contains", "does_not_contain", "starts_with", "ends_with"}},
	{HCLKey: "value", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "String to compare with the group label."},
}

var heatgridTextFormatReplaceAllFields = []FieldSpec{
	{HCLKey: "with", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Replacement string for the entire group label."},
}

var heatgridTextFormatReplaceSubstringFields = []FieldSpec{
	{HCLKey: "substring", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Substring to replace."},
	{HCLKey: "with", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Replacement string for the substring."},
}

var heatgridTextFormatRuleFields = []FieldSpec{
	{HCLKey: "match", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Match a group label against a string.", Children: heatgridTextFormatMatchFields},
	{HCLKey: "replace", Type: TypeOneOf, OmitEmpty: true,
		Description:   "Optionally replace all or part of a matching group label.",
		Discriminator: &OneOfDiscriminator{JSONKey: "type"},
		Children: []FieldSpec{
			{HCLKey: "all", Type: TypeBlock, OmitEmpty: true,
				Description:   "Replace the entire matching group label.",
				Discriminator: &OneOfDiscriminator{Value: "all"},
				Children:      heatgridTextFormatReplaceAllFields},
			{HCLKey: "substring", Type: TypeBlock, OmitEmpty: true,
				Description:   "Replace a substring of the matching group label.",
				Discriminator: &OneOfDiscriminator{Value: "substring"},
				Children:      heatgridTextFormatReplaceSubstringFields},
		}},
}

var heatgridLabelColumnFields = []FieldSpec{
	{HCLKey: "width", Type: TypeString, OmitEmpty: true,
		Description: "Width of the group label column. Omit to size automatically.",
		ValidValues: []string{"xs", "s", "m", "l", "xl"}},
	{HCLKey: "text_format", JSONKey: "text_formats", Type: TypeBlockList, OmitEmpty: true,
		Description: "Ordered string replacement rules for the group labels.",
		Children:    heatgridTextFormatRuleFields},
}

// widgetTimeField corresponds to OpenAPI components/schemas/WidgetLegacyLiveSpan
// (the live_span variant of WidgetTime, which is the form used by HCL).
// HCL flattens this to a single "live_span" string field on the widget definition,
// which maps to {"time": {"live_span": "..."}} in JSON via JSONPath.
// Deprecated in favor of the "time" TypeOneOf block; kept for backward compatibility.
// Used by: 21+ widget types.
var widgetTimeField = FieldSpec{
	HCLKey:        "live_span",
	JSONPath:      "time.live_span",
	Type:          TypeString,
	OmitEmpty:     true,
	ConflictsWith: []string{"time"},
	Description:   "The timeframe to use when displaying the widget. Valid values are `1m`, `5m`, `10m`, `15m`, `30m`, `1h`, `4h`, `1d`, `2d`, `1w`, `1mo`, `3mo`, `6mo`, `week_to_date`, `month_to_date`, `1y`, `alert`.",
}

// widgetNewLiveSpanFields corresponds to OpenAPI components/schemas/WidgetNewLiveSpan.
// Represents an arbitrary live time span (e.g. 17 minutes, 6 hours).
var widgetNewLiveSpanFields = []FieldSpec{
	{HCLKey: "value", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "Value of the time span."},
	{HCLKey: "unit", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Unit of the time span.",
		ValidValues: []string{"minute", "hour", "day", "week", "month", "year"}},
}

// widgetNewFixedSpanFields corresponds to OpenAPI components/schemas/WidgetNewFixedSpan.
// Represents a fixed time range with explicit start and end times.
var widgetNewFixedSpanFields = []FieldSpec{
	{HCLKey: "from", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "Start time in seconds since epoch."},
	{HCLKey: "to", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "End time in seconds since epoch."},
}

// widgetTimeOneOfField corresponds to OpenAPI components/schemas/WidgetTime (new variants).
// TypeOneOf covering WidgetNewLiveSpan ("live") and WidgetNewFixedSpan ("fixed").
// The legacy live_span enum is still supported via the flat "live_span" field.
// ConflictsWith "live_span" enforces that exactly one form is used.
var widgetTimeOneOfField = FieldSpec{
	HCLKey:        "time",
	Type:          TypeOneOf,
	OmitEmpty:     true,
	ConflictsWith: []string{"live_span"},
	Description:   "A nested block used to specify a time span for the widget. Use this or `live_span`, not both.",
	Discriminator: &OneOfDiscriminator{JSONKey: "type"},
	Children: []FieldSpec{
		{
			HCLKey:        "live",
			Type:          TypeBlock,
			OmitEmpty:     true,
			Discriminator: &OneOfDiscriminator{Value: "live"},
			Description:   "An arbitrary live time span, such as 17 minutes or 6 hours.",
			Children:      widgetNewLiveSpanFields,
		},
		{
			HCLKey:        "fixed",
			Type:          TypeBlock,
			OmitEmpty:     true,
			Discriminator: &OneOfDiscriminator{Value: "fixed"},
			Description:   "A fixed time range with explicit start and end times.",
			Children:      widgetNewFixedSpanFields,
		},
	},
}

// widgetAxisFields corresponds to OpenAPI components/schemas/WidgetAxis.
// Used by: timeseries (yaxis + right_yaxis), distribution, heatmap, scatterplot.
var widgetAxisFields = []FieldSpec{
	{HCLKey: "label", Type: TypeString, OmitEmpty: true,
		Description: "The label of the axis to display on the graph. Only usable on Scatterplot Widgets."},
	{HCLKey: "min", Type: TypeString, OmitEmpty: true,
		Description: "Specifies the minimum numeric value to show on the axis. Defaults to `auto`."},
	{HCLKey: "max", Type: TypeString, OmitEmpty: true,
		Description: "Specifies the maximum numeric value to show on the axis. Defaults to `auto`."},
	{HCLKey: "scale", Type: TypeString, OmitEmpty: true,
		Description: "Specifies the scale type. Possible values are `linear`, `log`, `sqrt`, and `pow##` (for example `pow2` or `pow0.5`)."},
	// include_zero is always emitted even when false (OmitEmpty: false)
	// confirmed by cassette: "include_zero": false appears in right_yaxis
	{HCLKey: "include_zero", Type: TypeBool, OmitEmpty: false,
		Description: "Set to `true` to include zero."},
}

// widgetMarkerFields corresponds to OpenAPI components/schemas/WidgetMarker.
// Used by: timeseries, distribution, heatmap.
// HCL key: "marker" (singular), JSON key: "markers" (plural).
var widgetMarkerFields = []FieldSpec{
	{HCLKey: "value", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Value to apply. Can be a single value `y = 15` or a range of values `0 < y < 10`. For Distribution widgets with `display_type` set to `percentile`, this should be a numeric percentile value (for example, `90` for P90)."},
	{HCLKey: "display_type", Type: TypeString, OmitEmpty: true,
		Description: "Combination of a severity (`error`, `warning`, `ok`, or `info`) and a line type (`dashed`, `solid`, or `bold`). For Distribution widgets, this can be set to `percentile`. Example: `error dashed`."},
	{HCLKey: "label", Type: TypeString, OmitEmpty: true,
		Description: "Label to display over the marker."},
	{HCLKey: "time", Type: TypeString, OmitEmpty: true,
		Description: "Timestamp for the marker position."},
}

// widgetEventFields corresponds to OpenAPI components/schemas/WidgetEvent.
// Used by: timeseries, heatmap.
// HCL key: "event" (singular), JSON key: "events" (plural).
var widgetEventFields = []FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The event query to use in the widget."},
	{HCLKey: "tags_execution", Type: TypeString, OmitEmpty: true,
		Description: "The execution method for multi-value filters."},
}

// ============================================================
// Query Field Groups (OpenAPI: LogQueryDefinition, etc.)
// ============================================================
// (log/apm/rum/process query groups + standardQueryFields)

// logQueryDefinitionGroupBySortFields corresponds to OpenAPI
// components/schemas/LogQueryDefinitionGroupBySort.
var logQueryDefinitionGroupBySortFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The aggregation method."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Widget sorting methods.",
		ValidValues: []string{"asc", "desc"}},
	{HCLKey: "facet", Type: TypeString, OmitEmpty: true,
		Description: "The facet name."},
}

// logQueryDefinitionGroupByFields corresponds to OpenAPI
// components/schemas/LogQueryDefinitionGroupBy.
var logQueryDefinitionGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false,
		Description: "The facet name."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "The maximum number of items in the group."},
	// HCL key: "sort_query" (disambiguates from other sort fields in HCL)
	// JSON key: "sort" (OpenAPI property name)
	{HCLKey: "sort_query", JSONKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "A list of exactly one element describing the sort query to use.",
		Children:    logQueryDefinitionGroupBySortFields},
}

// logsQueryComputeFields corresponds to OpenAPI components/schemas/LogsQueryCompute.
var logsQueryComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The aggregation method."},
	{HCLKey: "facet", Type: TypeString, OmitEmpty: true,
		Description: "The facet name."},
	{HCLKey: "interval", Type: TypeInt, OmitEmpty: true,
		Description: "Define the time interval in seconds."},
}

// logQueryDefinitionFields corresponds to OpenAPI components/schemas/LogQueryDefinition.
// Used by request fields: log_query, apm_query, rum_query, network_query,
//
//	security_query, audit_query, event_query, profile_metrics_query.
//
// That is: the same FieldSpec is reused for all 8 query-type fields on a request.
// HCL flattens "search.query" to "search_query" via JSONPath.
// HCL uses "compute_query" instead of "compute" (disambiguates from other uses); JSONKey: "compute".
var logQueryDefinitionFields = []FieldSpec{
	{HCLKey: "index", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "A comma separated-list of index names. Use `*` to query all indexes at once. [Multiple Indexes](https://docs.datadoghq.com/logs/indexes/#multiple-indexes)."},
	// search_query (flat HCL) → {"search": {"query": "..."}} (nested JSON) via JSONPath
	{HCLKey: "search_query", JSONPath: "search.query", Type: TypeString, OmitEmpty: false,
		Description: "The search query to use."},
	// HCL "compute_query" → JSON "compute" (renamed to avoid ambiguity in HCL)
	{HCLKey: "compute_query", JSONKey: "compute", Type: TypeBlock, OmitEmpty: true,
		Description: "`compute_query` or `multi_compute` is required. The map keys are listed below.",
		Children:    logsQueryComputeFields},
	// multi_compute → JSON "multi_compute" (same key, list of compute objects)
	{HCLKey: "multi_compute", Type: TypeBlockList, OmitEmpty: true,
		Description: "`compute_query` or `multi_compute` is required. Multiple `multi_compute` blocks are allowed using the structure below.",
		Children:    logsQueryComputeFields},
	// HCL key: "group_by" (same in HCL and JSON — no pluralization applied to this field)
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Multiple `group_by` blocks are allowed using the structure below.",
		Children:    logQueryDefinitionGroupByFields},
}

// processQueryDefinitionFields corresponds to OpenAPI
// components/schemas/ProcessQueryDefinition.
// Used by timeseries and other widgets that support process metrics.
var processQueryDefinitionFields = []FieldSpec{
	{HCLKey: "metric", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Your chosen metric."},
	{HCLKey: "search_by", Type: TypeString, OmitEmpty: true,
		Description: "Your chosen search term."},
	{HCLKey: "filter_by", Type: TypeStringList, OmitEmpty: true,
		Description: "A list of processes."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "The max number of items in the filter list."},
}

// formulaAndFunctionMetricQueryFields corresponds to OpenAPI
// FormulaAndFunctionMetricQueryDefinition.
var formulaAndFunctionMetricQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Default: "metrics",
		Description: "The data source for metrics queries."},
	{HCLKey: "query", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The metrics query definition."},
	{HCLKey: "aggregator", Type: TypeString, OmitEmpty: true,
		Description: "The aggregation methods available for metrics queries.",
		ValidValues: []string{"avg", "min", "max", "sum", "last", "area", "l2norm", "percentile"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of the query for use in formulas."},
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "semantic_mode", Type: TypeString, OmitEmpty: true,
		Description: "Semantic mode for metrics queries. This determines how metrics from different sources are combined or displayed. Valid values are `combined`, `native`."},
}

// formulaAndFunctionEventQueryComputeFields corresponds to the compute block inside
// FormulaAndFunctionEventQueryDefinition.
var formulaAndFunctionEventQueryComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The aggregation methods for event platform queries.",
		ValidValues: []string{"count", "cardinality", "median", "pc75", "pc90", "pc95", "pc98", "pc99", "sum", "min", "max", "avg"}},
	{HCLKey: "interval", Type: TypeInt, OmitEmpty: true,
		Description: "A time interval in milliseconds."},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: true,
		Description: "The measurable attribute to compute."},
}

// formulaAndFunctionEventQueryGroupBySortFields corresponds to the sort block inside
// FormulaAndFunctionEventQueryGroupBy.
var formulaAndFunctionEventQueryGroupBySortFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The aggregation methods for the event platform queries.",
		ValidValues: []string{"count", "cardinality", "median", "pc75", "pc90", "pc95", "pc98", "pc99", "sum", "min", "max", "avg"}},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: true,
		Description: "The metric used for sorting group by results."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: true,
		Description: "Direction of sort.",
		ValidValues: []string{"asc", "desc"}},
}

// formulaAndFunctionEventQueryGroupByFields corresponds to FormulaAndFunctionEventQueryGroupBy.
var formulaAndFunctionEventQueryGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The event facet."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "The number of groups to return."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "The options for sorting group by results.",
		Children:    formulaAndFunctionEventQueryGroupBySortFields},
}

// formulaAndFunctionEventQuerySearchFields corresponds to the search block inside
// FormulaAndFunctionEventQueryDefinition.
var formulaAndFunctionEventQuerySearchFields = []FieldSpec{
	{HCLKey: "query", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The events search string."},
}

// formulaAndFunctionEventQueryFields corresponds to OpenAPI
// FormulaAndFunctionEventQueryDefinition.
var formulaAndFunctionEventQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for event platform-based queries.",
		ValidValues: []string{"logs", "spans", "network", "network_device_flows", "rum", "security_signals", "profiles", "audit", "events", "ci_tests", "ci_pipelines", "incident_analytics", "product_analytics", "on_call_events", "errors", "llm_observability"}},
	{HCLKey: "storage", Type: TypeString, OmitEmpty: true,
		Description: "Option for storage location. Feature in Private Beta."},
	{HCLKey: "search", Type: TypeBlock, OmitEmpty: true,
		Description: "The search options.",
		Children:    formulaAndFunctionEventQuerySearchFields},
	{HCLKey: "indexes", Type: TypeStringList, OmitEmpty: true,
		Description: "An array of index names to query in the stream. Omit or use `[]` to query all indexes at once."},
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "compute", Type: TypeBlockList, OmitEmpty: false, Required: true,
		Description: "The compute options.",
		Children:    formulaAndFunctionEventQueryComputeFields},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Group by options.",
		Children:    formulaAndFunctionEventQueryGroupByFields},
	{HCLKey: "group_by_fields", Type: TypeBlock, OmitEmpty: true,
		Description: "Alternative group-by configuration that groups by multiple event facet fields. Use this or `group_by`, not both.",
		Children: []FieldSpec{
			{HCLKey: "fields", Type: TypeStringList, OmitEmpty: false, Required: true,
				Description: "List of event facets to group by."},
			{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
				Description: "The number of groups to return."},
			{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
				Description: "The options for sorting group by results.",
				Children:    formulaAndFunctionEventQueryGroupBySortFields},
		}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of query for use in formulas."},
}

// formulaAndFunctionProcessQueryFields corresponds to OpenAPI
// FormulaAndFunctionProcessQueryDefinition.
var formulaAndFunctionProcessQueryFields = []FieldSpec{
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for process queries.",
		ValidValues: []string{"process", "container"}},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The process metric name."},
	{HCLKey: "text_filter", Type: TypeString, OmitEmpty: true,
		Description: "The text to use as a filter."},
	{HCLKey: "tag_filters", Type: TypeStringList, OmitEmpty: true,
		Description: "An array of tags to filter by."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "The number of hits to return."},
	{HCLKey: "sort", Type: TypeString, OmitEmpty: false, Default: "desc",
		Description: "The direction of the sort.",
		ValidValues: []string{"asc", "desc"}},
	{HCLKey: "aggregator", Type: TypeString, OmitEmpty: true,
		Description: "The aggregation methods available for metrics queries.",
		ValidValues: []string{"avg", "min", "max", "sum", "last", "area", "l2norm", "percentile"}},
	{HCLKey: "is_normalized_cpu", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to normalize the CPU percentages."},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of query for use in formulas."},
}

// formulaAndFunctionApmDependencyStatsQueryFields corresponds to OpenAPI
// FormulaAndFunctionApmDependencyStatsQueryDefinition.
var formulaAndFunctionApmDependencyStatsQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for APM Dependency Stats queries.",
		ValidValues: []string{"apm_dependency_stats"}},
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "env", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM environment."},
	{HCLKey: "stat", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM statistic.",
		ValidValues: []string{"avg_duration", "avg_root_duration", "avg_spans_per_trace", "error_rate", "pct_exec_time", "pct_of_traces", "total_traces_count"}},
	{HCLKey: "operation_name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of operation on service."},
	{HCLKey: "resource_name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM resource."},
	{HCLKey: "service", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM service."},
	{HCLKey: "primary_tag_name", Type: TypeString, OmitEmpty: true,
		Description: "The name of the second primary tag used within APM; required when `primary_tag_value` is specified. See https://docs.datadoghq.com/tracing/guide/setting_primary_tags_to_scope/#add-a-second-primary-tag-in-datadog."},
	{HCLKey: "primary_tag_value", Type: TypeString, OmitEmpty: true,
		Description: "Filter APM data by the second primary tag. `primary_tag_name` must also be specified."},
	{HCLKey: "is_upstream", Type: TypeBool, OmitEmpty: true,
		Description: "Determines whether stats for upstream or downstream dependencies should be queried."},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of query for use in formulas."},
}

// formulaAndFunctionApmResourceStatsQueryFields corresponds to OpenAPI
// FormulaAndFunctionApmResourceStatsQueryDefinition.
var formulaAndFunctionApmResourceStatsQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for APM Resource Stats queries.",
		ValidValues: []string{"apm_resource_stats"}},
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "env", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM environment."},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of query for use in formulas."},
	{HCLKey: "stat", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM statistic.",
		ValidValues: []string{"errors", "error_rate", "hits", "latency_avg", "latency_distribution", "latency_max", "latency_p50", "latency_p75", "latency_p90", "latency_p95", "latency_p99"}},
	{HCLKey: "operation_name", Type: TypeString, OmitEmpty: true,
		Description: "Name of operation on service."},
	{HCLKey: "resource_name", Type: TypeString, OmitEmpty: true,
		Description: "APM resource."},
	{HCLKey: "service", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM service."},
	{HCLKey: "primary_tag_name", Type: TypeString, OmitEmpty: true,
		Description: "The name of the second primary tag used within APM; required when `primary_tag_value` is specified. See https://docs.datadoghq.com/tracing/guide/setting_primary_tags_to_scope/#add-a-second-primary-tag-in-datadog."},
	{HCLKey: "primary_tag_value", Type: TypeString, OmitEmpty: true,
		Description: "Filter APM data by the second primary tag. `primary_tag_name` must also be specified."},
	{HCLKey: "group_by", Type: TypeStringList, OmitEmpty: true,
		Description: "Array of fields to group results by."},
}

// formulaAndFunctionApmMetricsQueryFields corresponds to OpenAPI
// FormulaAndFunctionApmMetricsQueryDefinition.
var formulaAndFunctionApmMetricsQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for APM metrics queries.",
		ValidValues: []string{"apm_metrics"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of this query to use in formulas."},
	{HCLKey: "stat", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "APM metric stat name.",
		ValidValues: []string{"errors", "error_rate", "errors_per_second", "latency_avg", "latency_max", "latency_p50", "latency_p75", "latency_p90", "latency_p95", "latency_p99", "latency_p999", "latency_distribution", "hits", "hits_per_second", "total_time", "apdex"}},
	{HCLKey: "service", Type: TypeString, OmitEmpty: true,
		Description: "APM service name."},
	{HCLKey: "peer_tags", Type: TypeStringList, OmitEmpty: true,
		Description: "Tags to query for a specific downstream entity, such as `peer.service` or `peer.db_instance`."},
	{HCLKey: "resource_hash", Type: TypeString, OmitEmpty: true,
		Description: "The hash of a specific resource to filter by."},
	{HCLKey: "resource_name", Type: TypeString, OmitEmpty: true,
		Description: "The full name of a specific resource to filter by."},
	{HCLKey: "operation_name", Type: TypeString, OmitEmpty: true,
		Description: "Name of the operation on the service. If omitted, the primary operation name is used."},
	{HCLKey: "operation_mode", Type: TypeString, OmitEmpty: true,
		Description: "Optional operation mode used to aggregate across operation names."},
	{HCLKey: "query_filter", Type: TypeString, OmitEmpty: true,
		Description: "Additional filters for the query using metrics query syntax."},
	{HCLKey: "group_by", Type: TypeStringList, OmitEmpty: true,
		Description: "Optional fields to group the query results by."},
	{HCLKey: "span_kind", Type: TypeString, OmitEmpty: true,
		Description: "The relationship between the span, its parents, and its children in a trace.",
		ValidValues: []string{"consumer", "server", "client", "producer", "internal"}},
}

// formulaAndFunctionSLOQueryFields corresponds to OpenAPI
// FormulaAndFunctionSLOQueryDefinition.
var formulaAndFunctionSLOQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for SLO queries.",
		ValidValues: []string{"slo"}},
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "slo_id", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "ID of an SLO to query measures."},
	{HCLKey: "measure", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "SLO measures queries.",
		ValidValues: []string{"good_events", "bad_events", "good_minutes", "bad_minutes", "slo_status", "error_budget_remaining", "burn_rate", "error_budget_burndown"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "The name of query for use in formulas."},
	{HCLKey: "group_mode", Type: TypeString, OmitEmpty: false, Default: "overall",
		Description: "Group mode to query measures.",
		ValidValues: []string{"overall", "components"}},
	{HCLKey: "slo_query_type", Type: TypeString, OmitEmpty: false, Default: "metric",
		Description: "type of the SLO to query.",
		ValidValues: []string{"metric", "monitor", "time_slice"}},
	{HCLKey: "additional_query_filters", Type: TypeString, OmitEmpty: true,
		Description: "Additional filters applied to the SLO query."},
}

// formulaAndFunctionCloudCostQueryFields corresponds to OpenAPI
// FormulaAndFunctionCloudCostQueryDefinition.
var formulaAndFunctionCloudCostQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for cloud cost queries.",
		ValidValues: []string{"cloud_cost"}},
	{HCLKey: "cross_org_uuids", Type: TypeStringList, OmitEmpty: true, MaxItems: 1,
		Description: "The source organization UUID for cross organization queries. Feature in Private Beta."},
	{HCLKey: "query", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Query for Cloud Cost data."},
	{HCLKey: "aggregator", Type: TypeString, OmitEmpty: true,
		Description: "The aggregation methods available for cloud cost queries.",
		ValidValues: []string{"avg", "min", "max", "sum", "last", "area", "l2norm", "percentile"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of the query for use in formulas."},
}

// productAnalyticsEventQuerySearchFields corresponds to OpenAPI
// ProductAnalyticsEventQuerySearch.
var productAnalyticsEventQuerySearchFields = []FieldSpec{
	{HCLKey: "query", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Product Analytics event search query used to filter views or actions."},
}

// productAnalyticsEventQueryFields corresponds to OpenAPI ProductAnalyticsEventQuery.
var productAnalyticsEventQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for the Product Analytics event query.",
		ValidValues: []string{"product_analytics"}},
	{HCLKey: "search", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Search configuration for the Product Analytics event query.",
		Children:    productAnalyticsEventQuerySearchFields},
}

// calendarIntervalFields corresponds to OpenAPI CalendarInterval.
var calendarIntervalFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of calendar interval.",
		ValidValues: []string{"day", "week", "month", "year", "quarter", "minute", "hour"}},
	{HCLKey: "alignment", Type: TypeString, OmitEmpty: true,
		Description: "Alignment of the calendar interval."},
	{HCLKey: "timezone", Type: TypeString, OmitEmpty: true,
		Description: "Timezone for the calendar interval."},
	{HCLKey: "quantity", Type: TypeInt, OmitEmpty: true,
		Description: "Quantity of the calendar interval."},
}

// productAnalyticsExtendedComputeFields corresponds to OpenAPI
// ProductAnalyticsExtendedCompute.
var productAnalyticsExtendedComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Aggregation method for the Product Analytics Extended query.",
		ValidValues: []string{"count", "cardinality", "median", "pc75", "pc90", "pc95", "pc98", "pc99", "sum", "min", "max", "avg"}},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: true,
		Description: "Measurable attribute to compute."},
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "Name of the compute for use in formulas."},
	{HCLKey: "interval", Type: TypeInt, OmitEmpty: true,
		Description: "Fixed-width time bucket interval in milliseconds. Mutually exclusive with `rollup`."},
	{HCLKey: "rollup", Type: TypeBlock, OmitEmpty: true,
		Description: "Calendar-aligned time bucket. Mutually exclusive with `interval`.",
		Children:    calendarIntervalFields},
}

// productAnalyticsExtendedGroupByFields corresponds to OpenAPI
// ProductAnalyticsExtendedGroupBy.
var productAnalyticsExtendedGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Facet name to group by."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "Maximum number of groups to return."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "Options for sorting group by results.",
		Children:    formulaAndFunctionEventQueryGroupBySortFields},
	{HCLKey: "should_exclude_missing", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to exclude events missing the group-by facet."},
}

// formulaAndFunctionProductAnalyticsExtendedQueryFields corresponds to OpenAPI
// FormulaAndFunctionProductAnalyticsExtendedQueryDefinition.
var formulaAndFunctionProductAnalyticsExtendedQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for Product Analytics Extended queries.",
		ValidValues: []string{"product_analytics_extended"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of the query for use in formulas."},
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Base Product Analytics event query.",
		Children:    productAnalyticsEventQueryFields},
	{HCLKey: "compute", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Compute configuration for the Product Analytics Extended query.",
		Children:    productAnalyticsExtendedComputeFields},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Group by configuration for the Product Analytics Extended query.",
		Children:    productAnalyticsExtendedGroupByFields},
	{HCLKey: "audience_filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Product Analytics audience filters.",
		Children:    productAnalyticsAudienceFiltersFields},
	{HCLKey: "indexes", Type: TypeStringList, OmitEmpty: true,
		Description: "Event indexes to query. Use `*` to query all indexes."},
}

// userJourneySearchTargetFields corresponds to OpenAPI UserJourneySearchTarget.
var userJourneySearchTargetFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Target type."},
	{HCLKey: "start", Type: TypeString, OmitEmpty: true,
		Description: "Start node of the target range."},
	{HCLKey: "end", Type: TypeString, OmitEmpty: true,
		Description: "End node of the target range."},
	{HCLKey: "value", Type: TypeString, OmitEmpty: true,
		Description: "Target node value."},
}

// userJourneySearchGraphFilterFields corresponds to OpenAPI
// UserJourneySearchGraphFilter.
var userJourneySearchGraphFilterFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "Graph filter name."},
	{HCLKey: "operator", Type: TypeString, OmitEmpty: true,
		Description: "Graph filter operator."},
	{HCLKey: "value", Type: TypeInt, OmitEmpty: true,
		Description: "Graph filter value."},
	{HCLKey: "target", Type: TypeBlock, OmitEmpty: true,
		Description: "Target for the graph filter.",
		Children:    userJourneySearchTargetFields},
}

// userJourneySearchFiltersFields corresponds to OpenAPI UserJourneySearchFilters.
var userJourneySearchFiltersFields = []FieldSpec{
	{HCLKey: "string_filter", Type: TypeString, OmitEmpty: true,
		Description: "String filter for the user journey search."},
	{HCLKey: "graph_filter", JSONKey: "graph_filters", Type: TypeBlockList, OmitEmpty: true,
		Description: "Graph filters for the user journey search.",
		Children:    userJourneySearchGraphFilterFields},
	{HCLKey: "audience_filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Product Analytics audience filters.",
		Children:    productAnalyticsAudienceFiltersFields},
}

// userJourneyJoinKeysFields corresponds to OpenAPI UserJourneyJoinKeys.
var userJourneyJoinKeysFields = []FieldSpec{
	{HCLKey: "primary", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Primary join key."},
	{HCLKey: "secondary", Type: TypeStringList, OmitEmpty: true,
		Description: "Secondary join keys."},
}

// userJourneySearchFields corresponds to OpenAPI UserJourneySearch.
var userJourneySearchFields = []FieldSpec{
	{HCLKey: "node_objects", Type: TypeJSON, OmitEmpty: false, Required: true,
		Description: "JSON object mapping journey node names to Product Analytics base queries."},
	{HCLKey: "expression", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Expression describing the journey between nodes."},
	{HCLKey: "step_aliases", Type: TypeJSON, OmitEmpty: true,
		Description: "JSON object mapping journey step names to display aliases."},
	{HCLKey: "join_keys", Type: TypeBlock, OmitEmpty: true,
		Description: "Join keys for the user journey query.",
		Children:    userJourneyJoinKeysFields},
	{HCLKey: "filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Filters for the user journey search.",
		Children:    userJourneySearchFiltersFields},
}

// userJourneyFormulaComputeFields corresponds to OpenAPI UserJourneyFormulaCompute.
var userJourneyFormulaComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Aggregation method for the User Journey query.",
		ValidValues: []string{"count", "cardinality", "median", "pc75", "pc90", "pc95", "pc98", "pc99", "sum", "min", "max", "avg"}},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: true,
		Description: "Metric for the User Journey computation.",
		ValidValues: []string{"__dd.conversion", "__dd.conversion_rate", "__dd.time_to_convert"}},
	{HCLKey: "interval", Type: TypeInt, OmitEmpty: true,
		Description: "Time bucket interval in milliseconds for timeseries queries."},
	{HCLKey: "target", Type: TypeBlock, OmitEmpty: true,
		Description: "Journey target to compute.",
		Children:    userJourneySearchTargetFields},
}

// userJourneyFormulaGroupByFields corresponds to OpenAPI UserJourneyFormulaGroupBy.
var userJourneyFormulaGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Facet name to group by."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "Maximum number of groups to return."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "Options for sorting group by results.",
		Children:    formulaAndFunctionEventQueryGroupBySortFields},
	{HCLKey: "should_exclude_missing", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to exclude events missing the group-by facet."},
	{HCLKey: "target", Type: TypeBlock, OmitEmpty: true,
		Description: "Journey target to group.",
		Children:    userJourneySearchTargetFields},
}

// formulaAndFunctionUserJourneyQueryFields corresponds to OpenAPI
// FormulaAndFunctionUserJourneyQueryDefinition.
var formulaAndFunctionUserJourneyQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for User Journey queries.",
		ValidValues: []string{"product_analytics_journey"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of the query for use in formulas."},
	{HCLKey: "search", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "User journey search configuration.",
		Children:    userJourneySearchFields},
	{HCLKey: "compute", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Compute configuration for the User Journey query.",
		Children:    userJourneyFormulaComputeFields},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Group by configuration for the User Journey query.",
		Children:    userJourneyFormulaGroupByFields},
}

// retentionFiltersFields corresponds to OpenAPI RetentionFilters.
var retentionFiltersFields = []FieldSpec{
	{HCLKey: "string_filter", Type: TypeString, OmitEmpty: true,
		Description: "String filter for the retention query."},
	{HCLKey: "audience_filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Product Analytics audience filters.",
		Children:    productAnalyticsAudienceFiltersFields},
}

// retentionCohortCriteriaTimeIntervalFields corresponds to OpenAPI
// RetentionCohortCriteriaTimeInterval.
var retentionCohortCriteriaTimeIntervalFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of cohort time interval.",
		ValidValues: []string{"calendar"}},
	{HCLKey: "value", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Calendar interval used to build the cohort.",
		Children:    calendarIntervalFields},
}

// retentionCohortCriteriaFields corresponds to OpenAPI RetentionCohortCriteria.
var retentionCohortCriteriaFields = []FieldSpec{
	{HCLKey: "base_query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Base Product Analytics event query for cohort membership.",
		Children:    productAnalyticsEventQueryFields},
	{HCLKey: "time_interval", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Time interval used to build the cohort.",
		Children:    retentionCohortCriteriaTimeIntervalFields},
}

// retentionReturnCriteriaTimeIntervalFields corresponds to OpenAPI
// RetentionReturnCriteriaTimeInterval.
var retentionReturnCriteriaTimeIntervalFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of return interval.",
		ValidValues: []string{"fixed"}},
	{HCLKey: "value", Type: TypeFloat, OmitEmpty: false, Required: true,
		Description: "Value of the return interval."},
	{HCLKey: "unit", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Unit of the return interval.",
		ValidValues: []string{"day", "week", "month"}},
}

// retentionReturnCriteriaFields corresponds to OpenAPI RetentionReturnCriteria.
var retentionReturnCriteriaFields = []FieldSpec{
	{HCLKey: "base_query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Base Product Analytics event query for return activity.",
		Children:    productAnalyticsEventQueryFields},
	{HCLKey: "time_interval", Type: TypeBlock, OmitEmpty: true,
		Description: "Time interval for the return criteria.",
		Children:    retentionReturnCriteriaTimeIntervalFields},
}

// retentionSearchFields corresponds to OpenAPI RetentionSearch.
var retentionSearchFields = []FieldSpec{
	{HCLKey: "cohort_criteria", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Criteria used to construct the retention cohort.",
		Children:    retentionCohortCriteriaFields},
	{HCLKey: "retention_entity", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Entity tracked for retention.",
		ValidValues: []string{"@usr.id", "@account.id"}},
	{HCLKey: "return_condition", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Condition for counting an entity as returned.",
		ValidValues: []string{"conversion_on", "conversion_on_or_after"}},
	{HCLKey: "return_criteria", Type: TypeBlock, OmitEmpty: true,
		Description: "Criteria used to identify return activity.",
		Children:    retentionReturnCriteriaFields},
	{HCLKey: "filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Filters for the retention search.",
		Children:    retentionFiltersFields},
}

// retentionComputeFields corresponds to OpenAPI RetentionCompute.
var retentionComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Aggregation for the retention query, including standard event aggregations and `pcNN` percentiles."},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Metric for the retention computation.",
		ValidValues: []string{"__dd.retention", "__dd.retention_rate"}},
}

// retentionGroupBySortFields corresponds to OpenAPI RetentionGroupBySort.
var retentionGroupBySortFields = []FieldSpec{
	{HCLKey: "order", Type: TypeString, OmitEmpty: true,
		Description: "Sort order for retention group by results.",
		ValidValues: []string{"asc", "desc"}},
}

// retentionGroupByFields corresponds to OpenAPI RetentionGroupBy.
var retentionGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Facet to group by."},
	{HCLKey: "should_exclude_missing", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to exclude missing values."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "Sort configuration for retention group by results.",
		Children:    retentionGroupBySortFields},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "Maximum number of groups."},
	{HCLKey: "target", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Target for the retention group by.",
		ValidValues: []string{"cohort", "return_period"}},
	{HCLKey: "source", Type: TypeString, OmitEmpty: true,
		Description: "Source field for the retention group by."},
}

// formulaAndFunctionRetentionQueryFields corresponds to OpenAPI
// FormulaAndFunctionRetentionQueryDefinition.
var formulaAndFunctionRetentionQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for retention queries.",
		ValidValues: []string{"product_analytics_retention"}},
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of the query for use in formulas."},
	{HCLKey: "search", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Search configuration for the retention query.",
		Children:    retentionSearchFields},
	{HCLKey: "compute", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Compute configuration for the retention query.",
		Children:    retentionComputeFields},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Group by configuration for the retention query.",
		Children:    retentionGroupByFields},
}

// retentionQueryFields corresponds to OpenAPI RetentionQuery and is shared by
// the Cohort and Retention Curve widgets.
var retentionQueryFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "Name of the retention query."},
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for retention queries.",
		ValidValues: []string{"product_analytics_retention"}},
	{HCLKey: "search", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Search configuration for the retention query.",
		Children:    retentionSearchFields},
	{HCLKey: "compute", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Compute configuration for the retention query.",
		Children:    retentionComputeFields},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Group by configuration for the retention query.",
		Children:    retentionGroupByFields},
	{HCLKey: "filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Filters for the retention query.",
		Children:    retentionFiltersFields},
}

// retentionGridRequestFields corresponds to OpenAPI RetentionGridRequest.
var retentionGridRequestFields = []FieldSpec{
	{HCLKey: "request_type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Request type for the retention grid widget.",
		ValidValues: []string{"retention_grid"}},
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Retention query displayed by the cohort grid.",
		Children:    retentionQueryFields},
}

// retentionCurveStyleFields corresponds to OpenAPI RetentionCurveStyle.
var retentionCurveStyleFields = []FieldSpec{
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "Color palette for the retention curve."},
}

// retentionCurveWidgetRequestFields corresponds to OpenAPI
// RetentionCurveWidgetRequest.
var retentionCurveWidgetRequestFields = []FieldSpec{
	{HCLKey: "request_type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Request type for the retention curve widget.",
		ValidValues: []string{"retention_curve"}},
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Retention query displayed by the retention curve.",
		Children:    retentionQueryFields},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Style configuration for the retention curve.",
		Children:    retentionCurveStyleFields},
}

// productAnalyticsFunnelGroupBySortFields corresponds to OpenAPI
// ProductAnalyticsFunnelGroupBySort.
var productAnalyticsFunnelGroupBySortFields = []FieldSpec{
	{HCLKey: "metric", Type: TypeString, OmitEmpty: true,
		Description: "Metric to sort by."},
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Aggregation used to sort the funnel groups."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: true,
		Description: "Sort order for funnel groups.",
		ValidValues: []string{"asc", "desc"}},
}

// productAnalyticsFunnelGroupByFields corresponds to OpenAPI
// ProductAnalyticsFunnelGroupBy.
var productAnalyticsFunnelGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Facet to group the user journey funnel by."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "Maximum number of groups."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "Sort configuration for the funnel groups.",
		Children:    productAnalyticsFunnelGroupBySortFields},
	{HCLKey: "should_exclude_missing", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to exclude missing values."},
	{HCLKey: "target", Type: TypeBlock, OmitEmpty: true,
		Description: "Journey target to group.",
		Children:    userJourneySearchTargetFields},
}

// productAnalyticsFunnelComputeFields corresponds to OpenAPI
// ProductAnalyticsFunnelCompute.
var productAnalyticsFunnelComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Aggregation type for the user journey funnel computation.",
		ValidValues: []string{"cardinality", "count"}},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Metric for the user journey funnel computation.",
		ValidValues: []string{"__dd.conversion", "__dd.conversion_rate"}},
}

// productAnalyticsFunnelQueryFields corresponds to OpenAPI
// ProductAnalyticsFunnelQuery.
var productAnalyticsFunnelQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for Product Analytics funnel queries.",
		ValidValues: []string{"product_analytics_journey"}},
	{HCLKey: "search", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "User journey search configuration.",
		Children:    userJourneySearchFields},
	{HCLKey: "subquery_id", Type: TypeString, OmitEmpty: true,
		Description: "Subquery identifier."},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Group by configuration for the user journey funnel.",
		Children:    productAnalyticsFunnelGroupByFields},
	{HCLKey: "compute", Type: TypeBlock, OmitEmpty: true,
		Description: "Compute configuration for the user journey funnel.",
		Children:    productAnalyticsFunnelComputeFields},
}

// funnelComparisonCustomTimeframeFields corresponds to OpenAPI
// FunnelComparisonCustomTimeframe.
var funnelComparisonCustomTimeframeFields = []FieldSpec{
	{HCLKey: "from", Type: TypeFloat, OmitEmpty: false, Required: true,
		Description: "Start of the custom comparison timeframe."},
	{HCLKey: "to", Type: TypeFloat, OmitEmpty: false, Required: true,
		Description: "End of the custom comparison timeframe."},
}

// funnelComparisonDurationFields corresponds to OpenAPI FunnelComparisonDuration.
var funnelComparisonDurationFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of comparison duration.",
		ValidValues: []string{"previous_timeframe", "custom_timeframe", "previous_day", "previous_week", "previous_month"}},
	{HCLKey: "custom_timeframe", Type: TypeBlock, OmitEmpty: true,
		Description: "Custom comparison timeframe.",
		Children:    funnelComparisonCustomTimeframeFields},
}

// productAnalyticsFunnelRequestFields corresponds to OpenAPI
// ProductAnalyticsFunnelRequest.
var productAnalyticsFunnelRequestFields = []FieldSpec{
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "User journey query displayed by the funnel.",
		Children:    productAnalyticsFunnelQueryFields},
	{HCLKey: "request_type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Request type for the Product Analytics funnel.",
		ValidValues: []string{"user_journey_funnel"}},
	{HCLKey: "comparison_time", Type: TypeBlock, OmitEmpty: true,
		Description: "Comparison time configuration for the funnel.",
		Children:    funnelComparisonDurationFields},
	{HCLKey: "comparison_segments", Type: TypeStringList, OmitEmpty: true, MinItems: 1,
		Description: "Segments to compare in the funnel."},
}

// formulaAndFunctionQueryFields corresponds to the elements within a "query" TypeBlockList.
// Each element is a oneOf FormulaAndFunction query type — exactly one sub-block should be set.
// HCL: query { metric_query { ... } } or query { event_query { ... } } etc.
var formulaAndFunctionQueryFields = []FieldSpec{
	{HCLKey: "metric_query", Type: TypeBlock, OmitEmpty: true,
		Description: "A timeseries formula and functions metrics query.",
		Children:    formulaAndFunctionMetricQueryFields},
	{HCLKey: "event_query", Type: TypeBlock, OmitEmpty: true,
		Description: "A timeseries formula and functions events query.",
		Children:    formulaAndFunctionEventQueryFields},
	{HCLKey: "process_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The process query using formulas and functions.",
		Children:    formulaAndFunctionProcessQueryFields},
	{HCLKey: "apm_dependency_stats_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The APM Dependency Stats query using formulas and functions.",
		Children:    formulaAndFunctionApmDependencyStatsQueryFields},
	{HCLKey: "apm_resource_stats_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The APM Resource Stats query using formulas and functions.",
		Children:    formulaAndFunctionApmResourceStatsQueryFields},
	{HCLKey: "apm_metrics_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The APM metrics query using formulas and functions.",
		Children:    formulaAndFunctionApmMetricsQueryFields},
	{HCLKey: "slo_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The SLO query using formulas and functions.",
		Children:    formulaAndFunctionSLOQueryFields},
	{HCLKey: "cloud_cost_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The Cloud Cost query using formulas and functions.",
		Children:    formulaAndFunctionCloudCostQueryFields},
	{HCLKey: "product_analytics_extended_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The Product Analytics Extended query using formulas and functions.",
		Children:    formulaAndFunctionProductAnalyticsExtendedQueryFields},
	{HCLKey: "user_journey_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The User Journey query using formulas and functions.",
		Children:    formulaAndFunctionUserJourneyQueryFields},
	{HCLKey: "retention_query", Type: TypeBlock, OmitEmpty: true,
		Description: "The retention query using formulas and functions.",
		Children:    formulaAndFunctionRetentionQueryFields},
}

// standardQueryFields are the legacy query-source fields present on most request types.
// Used by: change, distribution, heatmap, query_value, toplist, sunburst requests.
var standardQueryFields = []FieldSpec{
	{HCLKey: "log_query", Type: TypeBlock, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The query to use for this widget.",
		Children:    logQueryDefinitionFields},
	{HCLKey: "apm_query", Type: TypeBlock, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The query to use for this widget.",
		Children:    logQueryDefinitionFields},
	{HCLKey: "rum_query", Type: TypeBlock, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The query to use for this widget.",
		Children:    logQueryDefinitionFields},
	{HCLKey: "security_query", Type: TypeBlock, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The query to use for this widget.",
		Children:    logQueryDefinitionFields},
	{HCLKey: "process_query", Type: TypeBlock, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The process query to use in the widget. The structure of this block is described below.",
		Children:    processQueryDefinitionFields},
	// FormulaAndFunction query/formula fields
	{HCLKey: "query", Type: TypeBlockList, OmitEmpty: true,
		Description: "A list of queries to use in the widget.",
		Children:    formulaAndFunctionQueryFields},
	{HCLKey: "formula", Type: TypeBlockList, OmitEmpty: true,
		Description: "A list of formulas to use in the widget.",
		Children:    widgetFormulaFields},
}

// ============================================================
// Formula Field Groups (OpenAPI: WidgetFormula, etc.)
// ============================================================
// (widgetFormulaFields and its sub-groups, widgetConditionalFormatFields)

// widgetFormulaLimitFields corresponds to OpenAPI components/schemas/WidgetFormulaLimit.
// Used inside widgetFormulaFields as the "limit" block.
var widgetFormulaLimitFields = []FieldSpec{
	{HCLKey: "count", Type: TypeInt, OmitEmpty: true,
		Description: "The number of results to return."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: true, Default: "desc",
		Description: "The direction of the sort.",
		ValidValues: []string{"asc", "desc"}},
}

// widgetFormulaStyleFields corresponds to OpenAPI components/schemas/WidgetFormulaStyle.
// Styling options for a single formula (per-formula palette and palette_index).
// Distinct from request-level style (which has palette, line_type, line_width for timeseries).
var widgetFormulaStyleFields = []FieldSpec{
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "The color palette used to display the formula. A guide to the available color palettes can be found at https://docs.datadoghq.com/dashboards/guide/widget_colors."},
	{HCLKey: "palette_index", Type: TypeInt, OmitEmpty: true, PreserveZero: true,
		Description: "Index specifying which color to use within the palette."},
}

// widgetFormulaCellDisplayModeOptionsFields corresponds to OpenAPI
// components/schemas/WidgetFormulaCellDisplayModeOptions.
// Only meaningful when cell_display_mode == "trend".
var widgetFormulaCellDisplayModeOptionsFields = []FieldSpec{
	{HCLKey: "trend_type", Type: TypeString, OmitEmpty: true,
		Description: "The type of trend line to display. Valid values are `area`, `line`, and `bars`.",
		ValidValues: []string{"area", "line", "bars"}},
	{HCLKey: "y_scale", Type: TypeString, OmitEmpty: true,
		Description: "The scale of the y-axis. Valid values are `shared` and `independent`.",
		ValidValues: []string{"shared", "independent"}},
}

// numberFormatUnitCanonicalFields corresponds to the canonical sub-block of
// WidgetNumberFormatUnit.
var numberFormatUnitCanonicalFields = []FieldSpec{
	{HCLKey: "per_unit_name", Type: TypeString, OmitEmpty: true,
		Description: "per unit name. If you want to represent megabytes/s, you set 'unit_name' = 'megabyte' and 'per_unit_name = 'second'"},
	{HCLKey: "unit_name", Type: TypeString, OmitEmpty: true,
		Description: "Unit name. It should be in singular form ('megabyte' and not 'megabytes')"},
}

// numberFormatUnitCustomFields corresponds to the custom sub-block of
// WidgetNumberFormatUnit.
var numberFormatUnitCustomFields = []FieldSpec{
	{HCLKey: "label", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Unit label"},
}

// numberFormatUnitScaleFields corresponds to the unit_scale block inside WidgetNumberFormat.
var numberFormatUnitScaleFields = []FieldSpec{
	{HCLKey: "unit_name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of the unit."},
}

// widgetNumberFormatFields corresponds to OpenAPI WidgetNumberFormat.
// Used inside widgetFormulaFields as the "number_format" block.
//
// The "unit" field is a TypeOneOf corresponding to OpenAPI NumberFormatUnit.
// The JSON discriminator is "type": "canonical_unit" or "custom_unit_label".
// HCL: unit { canonical { ... } } or unit { custom { ... } } — unchanged from before.
var widgetNumberFormatFields = []FieldSpec{
	{
		HCLKey:        "unit",
		Type:          TypeOneOf,
		OmitEmpty:     false,
		Required:      true,
		Description:   "Unit of the number format.",
		Discriminator: &OneOfDiscriminator{JSONKey: "type"},
		Children: []FieldSpec{
			{
				HCLKey:        "canonical",
				Type:          TypeBlock,
				OmitEmpty:     true,
				Description:   "Canonical Units",
				Discriminator: &OneOfDiscriminator{Value: "canonical_unit"},
				Children:      numberFormatUnitCanonicalFields,
			},
			{
				HCLKey:        "custom",
				Type:          TypeBlock,
				OmitEmpty:     true,
				Description:   "Use custom (non canonical metrics)",
				Discriminator: &OneOfDiscriminator{Value: "custom_unit_label"},
				Children:      numberFormatUnitCustomFields,
			},
		},
	},
	// The API requires unit_scale.type, and canonical_unit is its only valid value.
	{HCLKey: "unit_scale", Type: TypeBlock, OmitEmpty: true,
		Description:   "The definition of `NumberFormatUnitScale` object.",
		Discriminator: &OneOfDiscriminator{JSONKey: "type", Value: "canonical_unit"},
		Children:      numberFormatUnitScaleFields},
}

// widgetFormulaFields corresponds to OpenAPI components/schemas/WidgetFormula.
// Used by all formula-capable widgets for the per-formula FieldSpec mapping.
// Applied via BuildEngineJSON/FlattenEngineJSON in the per-formula loops of
// buildFormulaQueryRequestJSON and buildScalarFormulaQueryRequestJSON.
//
// Note: "style" here is the per-formula style (palette, palette_index), distinct from
// the request-level style block (palette, line_type, line_width on timeseries). The
// two styles live at different JSON levels and do not conflict.
var widgetFormulaFields = []FieldSpec{
	// formula_expression (HCL) → formula (JSON)
	{HCLKey: "formula_expression", JSONKey: "formula", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "A string expression built from queries, formulas, and functions."},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true,
		Description: "An expression alias."},
	{HCLKey: "limit", Type: TypeBlock, OmitEmpty: true,
		Description: "The options for limiting results returned.",
		Children:    widgetFormulaLimitFields},
	{HCLKey: "cell_display_mode", Type: TypeString, OmitEmpty: true,
		Description: "A list of display modes for each table cell. Valid values are `number`, `bar`, and `trend`.",
		ValidValues: []string{"number", "bar", "trend"}},
	{HCLKey: "cell_display_mode_options", Type: TypeBlock, OmitEmpty: true,
		Description: "Options for the cell display mode. Only used when `cell_display_mode` is set to `trend`.",
		Children:    widgetFormulaCellDisplayModeOptionsFields},
	{HCLKey: "conditional_formats", Type: TypeBlockList, OmitEmpty: true,
		Description: "Conditional formats allow you to set the color of your widget content or background depending on the rule applied to your data. Multiple `conditional_formats` blocks are allowed using the structure below.",
		Children:    widgetConditionalFormatFields},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Styling options for widget formulas.",
		Children:    widgetFormulaStyleFields},
	{HCLKey: "number_format", Type: TypeBlock, OmitEmpty: true,
		Description: "Number formatting options for the formula.",
		Children:    widgetNumberFormatFields},
}

// widgetConditionalFormatFields corresponds to OpenAPI WidgetConditionalFormat.
// Used by: query_value, toplist requests and formula fields.
var widgetConditionalFormatFields = []FieldSpec{
	{HCLKey: "comparator", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The comparator to use.",
		ValidValues: []string{"=", ">", ">=", "<", "<="}},
	{HCLKey: "value", Type: TypeFloat, OmitEmpty: false, Required: true,
		Description: "A value for the comparator."},
	{HCLKey: "palette", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The color palette to apply.",
		ValidValues: []string{"blue", "custom_bg", "custom_image", "custom_text", "gray_on_white", "grey", "green", "orange", "red", "red_on_white", "white_on_gray", "white_on_green", "green_on_white", "white_on_red", "white_on_yellow", "yellow_on_white", "black_on_light_yellow", "black_on_light_green", "black_on_light_red"}},
	{HCLKey: "custom_bg_color", Type: TypeString, OmitEmpty: true,
		Description: "The color palette to apply to the background, same values available as palette."},
	{HCLKey: "custom_fg_color", Type: TypeString, OmitEmpty: true,
		Description: "The color palette to apply to the foreground, same values available as palette."},
	{HCLKey: "image_url", Type: TypeString, OmitEmpty: true,
		Description: "Displays an image as the background."},
	// Emitted even when false (cassette-verified)
	{HCLKey: "hide_value", Type: TypeBool, OmitEmpty: false,
		Description: "Setting this to True hides values."},
	{HCLKey: "timeframe", Type: TypeString, OmitEmpty: true,
		Description: "Defines the displayed timeframe."},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: true,
		Description: "The metric from the request to correlate with this conditional format."},
}

// ============================================================
// Widget-level Field Groups (per widget type)
// ============================================================
// (hostmap, geomap, scatterplot, sunburst, toplist, distribution axes,
//
//	timeseries background, query table, list stream, slo, split graph, powerpack groups)

// widgetRequestStyleFields corresponds to OpenAPI WidgetStyle.
// Used by: distribution, heatmap, sunburst, toplist (request-level style).
var widgetRequestStyleFields = []FieldSpec{
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "A color palette to apply to the widget. The available options are available at: https://docs.datadoghq.com/dashboards/widgets/timeseries/#appearance."},
	{HCLKey: "order_by", Type: TypeString, OmitEmpty: true,
		Description: "How to order series.",
		ValidValues: []string{"tags", "values"}},
}

// hostmapRequestFillSizeFields corresponds to OpenAPI HostMapRequest.
// Used by: hostmap fill and size sub-blocks.
var hostmapRequestFillSizeFields = append([]FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The metric query to use for this widget."},
}, standardQueryFields...)

// hostmapInfrastructureGroupByFields corresponds to OpenAPI HostMapWidgetGroupBy.
var hostmapInfrastructureGroupByFields = []FieldSpec{
	{HCLKey: "column", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Column name from the entity table, such as `cloud_provider`, `tags`, or `labels`."},
	{HCLKey: "key", Type: TypeString, OmitEmpty: true,
		Description: "Key within the column for nested attribute types, such as `service` within `tags`."},
}

// hostmapInfrastructureStyleFields corresponds to OpenAPI HostMapWidgetInfrastructureStyle.
var hostmapInfrastructureStyleFields = []FieldSpec{
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "Color palette name or alias."},
	{HCLKey: "palette_flip", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to invert the color palette."},
	{HCLKey: "fill_min", Type: TypeFloat, OmitEmpty: true, PreserveZero: true,
		Description: "Minimum value for the fill color scale. Omit to use automatic scaling."},
	{HCLKey: "fill_max", Type: TypeFloat, OmitEmpty: true, PreserveZero: true,
		Description: "Maximum value for the fill color scale. Omit to use automatic scaling."},
}

// hostmapInfrastructureFormulaFields corresponds to OpenAPI HostMapWidgetFormula.
var hostmapInfrastructureFormulaFields = []FieldSpec{
	{HCLKey: "formula_expression", JSONKey: "formula", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "String expression built from queries, formulas, and functions."},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true,
		Description: "Expression alias."},
	{HCLKey: "number_format", Type: TypeBlock, OmitEmpty: true,
		Description: "Number formatting options for the formula.",
		Children:    widgetNumberFormatFields},
	{HCLKey: "dimension", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Visual dimension driven by the formula.",
		ValidValues: []string{"node", "fill", "size"}},
}

// hostmapInfrastructureEnrichmentFields corresponds to OpenAPI HostMapWidgetScalarRequest.
// query and formula are SchemaOnly because their polymorphic JSON is handled by the
// hostmap infrastructure request post-processing hooks.
var hostmapInfrastructureEnrichmentFields = []FieldSpec{
	{HCLKey: "response_format", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Response format for the scalar formula request.",
		ValidValues: []string{"scalar"}},
	{HCLKey: "query", JSONKey: "queries", Type: TypeBlockList, OmitEmpty: false, Required: true, SchemaOnly: true,
		Description: "Queries that can be returned directly or used in formulas.",
		Children:    formulaAndFunctionQueryFields},
	{HCLKey: "formula", JSONKey: "formulas", Type: TypeBlockList, OmitEmpty: false, Required: true, SchemaOnly: true,
		Description: "Formulas that operate on queries and drive visual dimensions.",
		Children:    hostmapInfrastructureFormulaFields},
}

// hostmapInfrastructureLeafFields corresponds to OpenAPI
// HostMapWidgetInfrastructureRequestLeaf.
var hostmapInfrastructureLeafFields = []FieldSpec{
	{HCLKey: "request_type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Identifies an infrastructure-backed host map request.",
		ValidValues: []string{"infrastructure_hostmap"}},
	{HCLKey: "node_type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Infrastructure entity type to visualize.",
		ValidValues: []string{"host", "container", "pod", "cluster"}},
	{HCLKey: "filter", Type: TypeString, OmitEmpty: true,
		Description: "Filter string for the entity set in tag format, such as `env:prod`."},
	{HCLKey: "group_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "Ordered grouping hierarchy for infrastructure entities.",
		Children:    hostmapInfrastructureGroupByFields},
	{HCLKey: "enrichment", JSONKey: "enrichments", Type: TypeBlockList, OmitEmpty: false, Required: true, SchemaOnly: true,
		Description: "Metric or event queries joined to the entity set.",
		Children:    hostmapInfrastructureEnrichmentFields},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Style configuration for the infrastructure host map.",
		Children:    hostmapInfrastructureStyleFields},
	{HCLKey: "conditional_formats", Type: TypeBlockList, OmitEmpty: true,
		Description: "Conditional formatting rules applied to fill values.",
		Children:    widgetConditionalFormatFields},
	{HCLKey: "no_group_hosts", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to hide entities that have no group assignment."},
	{HCLKey: "no_metric_hosts", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to hide entities that have no enrichment data."},
}

// datasetListQuerySortFieldFields corresponds to OpenAPI DatasetListQuerySortField.
var datasetListQuerySortFieldFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of the field to sort on."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Sort direction for the field.",
		ValidValues: []string{"asc", "desc"}},
}

// datasetListQuerySortFields corresponds to OpenAPI DatasetListQuerySort.
var datasetListQuerySortFields = []FieldSpec{
	{HCLKey: "field", JSONKey: "fields", Type: TypeBlockList, OmitEmpty: false, Required: true,
		Description: "List of fields to sort the dataset rows by, applied in order.",
		Children:    datasetListQuerySortFieldFields},
}

// datasetListQueryFields corresponds to OpenAPI DatasetListQuery.
var datasetListQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Identifies this as a published-dataset list query.",
		ValidValues: []string{"dataset"}},
	{HCLKey: "dataset_provider", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Product page that published the dataset.",
		ValidValues: []string{"ddsql_query"}},
	{HCLKey: "dataset_id", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "ID of the published dataset to query."},
	{HCLKey: "filter", Type: TypeString, OmitEmpty: true,
		Description: "Filter applied to the dataset rows using events-style search syntax."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "Maximum number of rows to return from the dataset query."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "Sort configuration for the dataset query.",
		Children:    datasetListQuerySortFields},
}

// hostmapProjectionDimensionMappingFields corresponds to OpenAPI
// HostMapWidgetProjectionDimensionMapping.
var hostmapProjectionDimensionMappingFields = []FieldSpec{
	{HCLKey: "column", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Source column name from the dataset."},
	{HCLKey: "dimension", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Visual dimension driven by the dataset column.",
		ValidValues: []string{"node", "fill", "size", "group"}},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true,
		Description: "Alias used to label the column instead of its name."},
	{HCLKey: "number_format", Type: TypeBlock, OmitEmpty: true,
		Description: "Number formatting options for the projected column.",
		Children:    widgetNumberFormatFields},
}

// hostmapProjectionFields corresponds to OpenAPI HostMapWidgetProjection.
var hostmapProjectionFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of the host map projection.",
		ValidValues: []string{"hostmap"}},
	{HCLKey: "dimension", JSONKey: "dimensions", Type: TypeBlockList, OmitEmpty: false, Required: true,
		Description: "Column-to-dimension mappings for the host map projection.",
		Children:    hostmapProjectionDimensionMappingFields},
}

// hostmapStyleFields corresponds to the inline style block on HostMapWidgetDefinition.
var hostmapStyleFields = []FieldSpec{
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "A color palette to apply to the widget. The available options are available at: https://docs.datadoghq.com/dashboards/widgets/timeseries/#appearance."},
	{HCLKey: "palette_flip", Type: TypeBool, OmitEmpty: true,
		Description: "A Boolean indicating whether to flip the palette tones."},
	{HCLKey: "fill_min", Type: TypeString, OmitEmpty: true,
		Description: "The min value to use to color the map."},
	{HCLKey: "fill_max", Type: TypeString, OmitEmpty: true,
		Description: "The max value to use to color the map."},
}

// geomapStyleFields corresponds to the style block on GeomapWidgetDefinition.
var geomapStyleFields = []FieldSpec{
	// Both required — emitted even when false
	{HCLKey: "palette", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The color palette to apply to the widget."},
	{HCLKey: "palette_flip", Type: TypeBool, OmitEmpty: false, Required: true,
		Description: "A Boolean indicating whether to flip the palette tones."},
}

// sunburstLegendInlineFields corresponds to OpenAPI SunburstWidgetLegendInlineAutomatic.
// Kept named (3 fields); sunburstLegendTableFields (1 field) inlined into sunburstWidgetSpec.
// geomapViewFields (1 field) inlined into geomapWidgetSpec.
var sunburstLegendInlineFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The type of legend (inline or automatic)."},
	// Emitted even when false (cassette-verified)
	{HCLKey: "hide_value", Type: TypeBool, OmitEmpty: false,
		Description: "Whether to hide the values of the groups."},
	{HCLKey: "hide_percent", Type: TypeBool, OmitEmpty: false,
		Description: "Whether to hide the percentages of the groups."},
}

// timeseriesBackgroundFields corresponds to OpenAPI TimeseriesBackground.
// Used by: query_value timeseries_background block.
var timeseriesBackgroundFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Whether the Timeseries is made using an area or bars.",
		ValidValues: []string{"area", "bars"}},
	{HCLKey: "yaxis", Type: TypeBlock, OmitEmpty: true,
		Description: "A nested block describing the Y-Axis Controls. Exactly one nested block is allowed using the structure below.",
		Children:    widgetAxisFields},
}

// comparisonCustomTimeframeFields corresponds to OpenAPI ComparisonCustomTimeframe.
var comparisonCustomTimeframeFields = []FieldSpec{
	{HCLKey: "from", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "Start time in milliseconds since epoch."},
	{HCLKey: "to", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "End time in milliseconds since epoch."},
}

// comparisonDurationFields corresponds to OpenAPI ComparisonDuration.
var comparisonDurationFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The comparison window type.",
		ValidValues: []string{"previous_timeframe", "custom_timeframe", "previous_day", "previous_week", "previous_month"}},
	{HCLKey: "custom_timeframe", Type: TypeBlock, OmitEmpty: true,
		Description: "Fixed time range to compare against when `type` is `custom_timeframe`.",
		Children:    comparisonCustomTimeframeFields},
}

// queryValueWidgetComparisonFields corresponds to OpenAPI QueryValueWidgetComparison.
var queryValueWidgetComparisonFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Default: "absolute",
		Description: "How the delta is expressed.",
		ValidValues: []string{"absolute", "relative", "both"}},
	{HCLKey: "directionality", Type: TypeString, OmitEmpty: false, Default: "neutral",
		Description: "Which direction of change is considered an improvement.",
		ValidValues: []string{"increase_better", "decrease_better", "neutral"}},
	{HCLKey: "duration", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "The comparison period.",
		Children:    comparisonDurationFields},
}

// queryValueWidgetComparisonField is shared by schema generation and
// formula-request post-processing.
var queryValueWidgetComparisonField = FieldSpec{
	HCLKey:      "comparison",
	Type:        TypeBlock,
	OmitEmpty:   true,
	Description: "A change indicator that compares the current value to a historical period.",
	Children:    queryValueWidgetComparisonFields,
}

// scatterplotXYRequestFields corresponds to OpenAPI ScatterPlotRequest.
// Used by: scatterplot x and y sub-blocks.
var scatterplotXYRequestFields = append([]FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: true,
		Deprecated:  "Use queries and formulas instead.",
		Description: "The metric query to use for this widget."},
	{HCLKey: "aggregator", Type: TypeString, OmitEmpty: true,
		Description: "Aggregator used for the request.",
		ValidValues: []string{"avg", "min", "max", "sum", "last", "area", "l2norm", "percentile"}},
}, standardQueryFields...)

// scatterplotFormulaFields corresponds to OpenAPI ScatterplotWidgetFormula.
// Used in the scatterplot_table sub-block (different from widgetFormulaFields).
var scatterplotFormulaFields = []FieldSpec{
	{HCLKey: "formula_expression", JSONKey: "formula", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "A string expression built from queries, formulas, and functions."},
	{HCLKey: "dimension", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Dimension of the Scatterplot.",
		ValidValues: []string{"x", "y", "radius", "color"}},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true,
		Description: "An expression alias."},
}

// scatterplotTableRequestFields corresponds to OpenAPI ScatterplotTableRequest.
// Used by: scatterplot scatterplot_table sub-block.
var scatterplotTableRequestFields = []FieldSpec{
	{HCLKey: "query", Type: TypeBlockList, OmitEmpty: true,
		Description: "A list of queries to use in the widget.",
		Children:    formulaAndFunctionQueryFields},
	{HCLKey: "formula", Type: TypeBlockList, OmitEmpty: true,
		Description: "A list of formulas to use in the widget.",
		Children:    scatterplotFormulaFields},
}

// toplistWidgetDisplayStackedFields corresponds to OpenAPI ToplistWidgetStacked.
// The "legend" field controls legend display behavior for stacked top lists.
var toplistWidgetDisplayStackedFields = []FieldSpec{
	{HCLKey: "legend", Type: TypeString, OmitEmpty: true,
		Description: "Legend behavior for the stacked top list. Valid values are `automatic`, `inline`, `none`.",
		ValidValues: []string{"automatic", "inline", "none"}},
}

// toplistWidgetDisplayFlatFields corresponds to OpenAPI ToplistWidgetFlat.
// Flat display has no additional fields beyond the discriminator.
var toplistWidgetDisplayFlatFields = []FieldSpec{}

// toplistWidgetStyleFields corresponds to OpenAPI ToplistWidgetStyle.
// The "display" field is a TypeOneOf corresponding to OpenAPI ToplistWidgetDisplay,
// which is a oneOf of ToplistWidgetStacked ("stacked") and ToplistWidgetFlat ("flat").
// HCL: display { stacked { legend = "automatic" } } or display { flat {} }
var toplistWidgetStyleFields = []FieldSpec{
	{
		HCLKey:        "display",
		Type:          TypeOneOf,
		OmitEmpty:     true,
		Description:   "The display mode for the top list widget. Use `stacked` or `flat` sub-block.",
		Discriminator: &OneOfDiscriminator{JSONKey: "type"},
		Children: []FieldSpec{
			{
				HCLKey:      "type",
				Type:        TypeString,
				OmitEmpty:   true,
				Description: "Legacy display type for the widget.",
				Deprecated:  "Use the `stacked` or `flat` block instead.",
				ValidValues: []string{"stacked", "flat"},
			},
			{
				HCLKey:        "stacked",
				Type:          TypeBlock,
				OmitEmpty:     true,
				Computed:      true,
				Description:   "Stacked display for the top list widget.",
				Discriminator: &OneOfDiscriminator{Value: "stacked"},
				Children:      toplistWidgetDisplayStackedFields,
			},
			{
				HCLKey:        "flat",
				Type:          TypeBlock,
				OmitEmpty:     true,
				Computed:      true,
				Description:   "Flat display for the top list widget.",
				Discriminator: &OneOfDiscriminator{Value: "flat"},
				Children:      toplistWidgetDisplayFlatFields,
			},
		},
	},
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "The color palette for the widget."},
	{HCLKey: "scaling", Type: TypeString, OmitEmpty: true,
		Description: "The scaling mode for the widget."},
}

// topologyQueryFields corresponds to the inline query block on
// TopologyRequestServiceMap / TopologyRequestDataStreams. The API models one
// query variant per data source (TopologyQueryServiceMap,
// TopologyQueryDataStreams); both variants share the same JSON shape, so a
// single field group covers them, with data_source selecting the variant.
var topologyQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		ValidValues: []string{"service_map", "data_streams"},
		Description: "The data source for the Topology request."},
	{HCLKey: "service", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Name of the service. Leave this empty and use `query_string` instead."},
	{HCLKey: "filters", Type: TypeStringList, OmitEmpty: false, Required: true,
		Description: "Your environment and primary tag (or `*` if enabled for your account)."},
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: true,
		Description: "A search string for filtering services. When set, this replaces the `service` field."},
}

// apmStatsQueryColumnFields corresponds to column entries inside
// ApmStatsQueryDefinition.columns.
var apmStatsQueryColumnFields = []FieldSpec{
	{
		HCLKey:      "name",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The column name.",
	},
	{
		HCLKey:      "alias",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "A user-assigned alias for the column.",
	},
	{
		HCLKey:      "order",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "Widget sorting methods.",
		ValidValues: []string{"asc", "desc"},
	},
	{
		HCLKey:      "cell_display_mode",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "A list of display modes for each table cell.",
		ValidValues: []string{"number", "bar", "trend"},
	},
}

// apmStatsQueryFields corresponds to OpenAPI
// components/schemas/ApmStatsQueryDefinition.
// Used by query_table apm_stats_query requests.
var apmStatsQueryFields = []FieldSpec{
	{
		HCLKey:      "service",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The service name.",
	},
	{
		HCLKey:      "name",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The operation name associated with the service.",
	},
	{
		HCLKey:      "env",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The environment name.",
	},
	{
		HCLKey:      "primary_tag",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The organization's host group name and value.",
	},
	{
		HCLKey:      "row_type",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The level of detail for the request.",
		ValidValues: []string{"service", "resource", "span"},
	},
	{
		HCLKey:      "resource",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "The resource name.",
	},
	{
		HCLKey:      "columns",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		Description: "Column properties used by the front end for display.",
		Children:    apmStatsQueryColumnFields,
	},
}

// tableWidgetTextFormatMatchFields corresponds to TableWidgetTextFormatMatch.
var tableWidgetTextFormatMatchFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Match or compare option.",
		ValidValues: []string{"is", "is_not", "contains", "does_not_contain", "starts_with", "ends_with"}},
	{HCLKey: "value", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Table Widget Match String."},
}

// tableWidgetTextFormatReplaceFields corresponds to TableWidgetTextFormatReplace.
var tableWidgetTextFormatReplaceFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Table widget text format replace all type.",
		ValidValues: []string{"all", "substring"}},
	{HCLKey: "with", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Table Widget Match String."},
	{HCLKey: "substring", Type: TypeString, OmitEmpty: true,
		Description: "Text that will be replaced. Must be used with type `substring`."},
}

// tableWidgetTextFormatRuleFields corresponds to a single text_format rule block
// inside the text_formats list.
var tableWidgetTextFormatRuleFields = []FieldSpec{
	{HCLKey: "match", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Match rule for the table widget text format.",
		Children:    tableWidgetTextFormatMatchFields},
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "The color palette to apply.",
		ValidValues: []string{"white_on_red", "white_on_yellow", "white_on_green", "black_on_light_red", "black_on_light_yellow", "black_on_light_green", "red_on_white", "yellow_on_white", "green_on_white", "custom_bg", "custom_text"}},
	{HCLKey: "replace", Type: TypeBlock, OmitEmpty: true,
		Description: "Match rule for the table widget text format.",
		Children:    tableWidgetTextFormatReplaceFields},
	{HCLKey: "custom_bg_color", Type: TypeString, OmitEmpty: true,
		Description: "The custom color palette to apply to the background."},
	{HCLKey: "custom_fg_color", Type: TypeString, OmitEmpty: true,
		Description: "The custom color palette to apply to the foreground text."},
}

// tableWidgetTextFormatsFields is the outer text_formats block containing text_format rules.
// text_formats is a list, each element of which is a list of text_format rules.
var tableWidgetTextFormatsFields = []FieldSpec{
	{HCLKey: "text_format", Type: TypeBlockList, OmitEmpty: true,
		Description: "The text format to apply to the items in a table widget column.",
		Children:    tableWidgetTextFormatRuleFields},
}

// queryTableRequestExtraFields are request-level fields shared by both old-style
// and formula-style query_table requests: conditional_formats, limit, order,
// and cell_display_mode.
var queryTableRequestExtraFields = []FieldSpec{
	{
		HCLKey:      "conditional_formats",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		Description: "Conditional formats allow you to set the color of your widget content or background, depending on the rule applied to your data. Multiple `conditional_formats` blocks are allowed using the structure below.",
		Children:    widgetConditionalFormatFields,
	},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true, Description: "For metric queries, the number of lines to show in the table. Only one request should have this property."},
	{
		HCLKey:      "order",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "The sort order for the rows.",
		ValidValues: []string{"asc", "desc"},
	},
	{
		HCLKey:      "cell_display_mode",
		Type:        TypeStringList,
		OmitEmpty:   true,
		Description: "A list of display modes for each table cell. Valid values are `number`, `bar`.",
	},
}

// queryTableOldRequestFields corresponds to OpenAPI
// components/schemas/TableWidgetRequest for the old-style (non-formula) requests.
// Includes: q, apm_query, log_query, rum_query, security_query, apm_stats_query,
// process_query, aggregator, alias, plus the shared queryTableRequestExtraFields.
// Formula requests use queryTableRequestExtraFields via FormulaRequestConfig.ExtraFields.
var queryTableOldRequestFields = append(append([]FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The metric query to use for this widget."},
	{HCLKey: "apm_query", Type: TypeBlock, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The query to use for this widget.", Children: logQueryDefinitionFields},
	{HCLKey: "log_query", Type: TypeBlock, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The query to use for this widget.", Children: logQueryDefinitionFields},
	{HCLKey: "process_query", Type: TypeBlock, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The process query to use in the widget. The structure of this block is described below.", Children: processQueryDefinitionFields},
	{HCLKey: "rum_query", Type: TypeBlock, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The query to use for this widget.", Children: logQueryDefinitionFields},
	{HCLKey: "security_query", Type: TypeBlock, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The query to use for this widget.", Children: logQueryDefinitionFields},
	{HCLKey: "apm_stats_query", Type: TypeBlock, OmitEmpty: true, Deprecated: "Use queries and formulas instead.", Description: "The APM stats query for table and distribution widgets.", Children: apmStatsQueryFields},
	{
		HCLKey:      "aggregator",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "The aggregator to use for time aggregation.",
		ValidValues: []string{"avg", "min", "max", "sum", "last", "area", "l2norm", "percentile"},
	},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true, Description: "The alias for the column name (defaults to metric name)."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "The controls for sorting the widget request.",
		Children:    widgetSortByFields},
}, queryTableRequestExtraFields...), []FieldSpec{
	// text_formats: each element is a list of text_format blocks
	{HCLKey: "text_formats", Type: TypeBlockList, OmitEmpty: true,
		Description: "Text formats define how to format text in table widget content. Multiple `text_formats` blocks are allowed using the structure below. This resource is in beta and is subject to change.",
		Children:    tableWidgetTextFormatsFields},
	// FormulaAndFunction query/formula fields
	{HCLKey: "query", Type: TypeBlockList, OmitEmpty: true,
		Description: "A list of queries to use in the widget.",
		Children:    formulaAndFunctionQueryFields},
	{HCLKey: "formula", Type: TypeBlockList, OmitEmpty: true,
		Description: "A list of formulas to use in the widget.",
		Children:    widgetFormulaFields},
}...)

// listStreamColumnFields corresponds to OpenAPI
// components/schemas/ListStreamColumn.
var listStreamColumnFields = []FieldSpec{
	{HCLKey: "field", Type: TypeString, OmitEmpty: false, Description: "Widget column field."},
	{
		HCLKey:      "width",
		Type:        TypeString,
		OmitEmpty:   false,
		Description: "Widget column width.",
		ValidValues: []string{"auto", "compact", "full"},
	},
}

// listStreamGroupByFields corresponds to the group_by block inside
// ListStreamQuery.
var listStreamGroupByFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true, Description: "Facet name"},
}

// legacyNoOpDescriptionField keeps configs written for the legacy
// datadog_dashboard resource valid. That schema exposed a `description` on these
// sort and request blocks, but never sent it to the API.
var legacyNoOpDescriptionField = FieldSpec{
	HCLKey:        "description",
	Type:          TypeString,
	OmitEmpty:     true,
	SchemaOnly:    true,
	IgnoreChanges: true,
	Description:   "This field has no effect and is not sent to the Datadog API.",
	Deprecated:    "This field has no effect and will be removed in a future release.",
}

// listStreamSortFields corresponds to the sort block inside ListStreamQuery.
var listStreamSortFields = []FieldSpec{
	legacyNoOpDescriptionField,
	{HCLKey: "column", Type: TypeString, OmitEmpty: false, Required: true, Description: "The facet path for the column."},
	{
		HCLKey:      "order",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "Widget sorting methods.",
		ValidValues: []string{"asc", "desc"},
	},
}

// listStreamQueryFields corresponds to OpenAPI
// components/schemas/ListStreamQuery.
var listStreamQueryFields = []FieldSpec{
	{
		HCLKey:      "data_source",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "Source from which to query items to display in the stream.",
		ValidValues: []string{
			"logs_stream", "audit_stream", "ci_pipeline_stream", "ci_test_stream",
			"rum_issue_stream", "apm_issue_stream", "trace_stream", "logs_issue_stream",
			"logs_pattern_stream", "logs_transaction_stream", "event_stream", "rum_stream",
			"llm_observability_stream", "issue_stream", "security_runtime_stream",
			"security_signals_stream", "incidents_stream", "case_stream",
		},
	},
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: false, Description: "Widget query."},
	{
		HCLKey:      "event_size",
		Type:        TypeString,
		OmitEmpty:   true,
		Description: "Size of events displayed in widget. Required if `data_source` is `event_stream`.",
		ValidValues: []string{"s", "l"},
	},
	{HCLKey: "clustering_pattern_field_path", Type: TypeString, OmitEmpty: true, Description: "Specifies the field for logs pattern clustering. Can only be used with `logs_pattern_stream`."},
	{HCLKey: "storage", Type: TypeString, OmitEmpty: true, Description: "Storage location (private beta)."},
	// indexes: OmitEmpty — only present when set in HCL
	{HCLKey: "indexes", Type: TypeStringList, OmitEmpty: true, Description: "List of indexes."},
	// group_by: TypeBlockList
	{
		HCLKey:      "group_by",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		Description: "Group by configuration for the List Stream widget. Group by can only be used with `logs_pattern_stream` (up to 4 items) or `logs_transaction_stream` (one group by item is required) list stream source.",
		Children:    listStreamGroupByFields,
	},
	// sort: TypeBlock (MaxItems:1)
	{
		HCLKey:      "sort",
		Type:        TypeBlock,
		OmitEmpty:   true,
		Description: "The facet and order to sort the data, for example: `{\"column\": \"time\", \"order\": \"desc\"}`.",
		Children:    listStreamSortFields,
	},
}

// listStreamRequestFields corresponds to OpenAPI
// components/schemas/ListStreamWidgetRequest.
var listStreamRequestFields = []FieldSpec{
	legacyNoOpDescriptionField,
	// columns: HCL plural → JSON plural (same key)
	{
		HCLKey:      "columns",
		Type:        TypeBlockList,
		OmitEmpty:   false,
		Required:    true,
		Description: "Widget columns.",
		Children:    listStreamColumnFields,
	},
	// response_format is required
	{
		HCLKey:      "response_format",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "Widget response format.",
		ValidValues: []string{"event_list"},
	},
	// query: TypeBlock (MaxItems:1)
	{
		HCLKey:      "query",
		Type:        TypeBlock,
		OmitEmpty:   false,
		Required:    true,
		Description: "Updated list stream widget.",
		Children:    listStreamQueryFields,
	},
}

// sloListSortFields corresponds to the sort block inside SLOListWidgetQuery.
var sloListSortFields = []FieldSpec{
	legacyNoOpDescriptionField,
	{HCLKey: "column", Type: TypeString, OmitEmpty: false, Required: true, Description: "The facet path for the column."},
	{
		HCLKey:      "order",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "Widget sorting methods.",
		ValidValues: []string{"asc", "desc"},
	},
}

// sloListQueryFields corresponds to OpenAPI
// components/schemas/SLOListWidgetQuery.
var sloListQueryFields = []FieldSpec{
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: false, Required: true, Description: "Widget query."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true, Default: 100, Description: "Maximum number of results to display in the table."},
	// sort: TypeBlockList (can be multiple)
	{
		HCLKey:      "sort",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		Description: "The facet and order to sort the data, for example: `{\"column\": \"status.sli\", \"order\": \"desc\"}`.",
		Children:    sloListSortFields,
	},
}

// sloListRequestFields corresponds to OpenAPI
// components/schemas/SLOListWidgetRequest.
var sloListRequestFields = []FieldSpec{
	legacyNoOpDescriptionField,
	{
		HCLKey:      "request_type",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The request type for the SLO List request.",
		ValidValues: []string{"slo_list"},
	},
	// query: TypeBlock (MaxItems:1)
	{
		HCLKey:      "query",
		Type:        TypeBlock,
		OmitEmpty:   false,
		Required:    true,
		Description: "Updated SLO List widget.",
		Children:    sloListQueryFields,
	},
}

// splitDimensionFields corresponds to OpenAPI
// components/schemas/SplitDimension.
var splitDimensionFields = []FieldSpec{
	{
		HCLKey:      "one_graph_per",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "The system interprets this attribute differently depending on the data source of the query being split. For metrics, it's a tag. For the events platform, it's an attribute or tag.",
	},
}

// splitSortComputeFields corresponds to OpenAPI
// components/schemas/SplitConfigSortCompute.
var splitSortComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: true, Description: "How to aggregate the sort metric for the purposes of ordering."},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: false, Required: true, Description: "The metric to use for sorting graphs."},
}

// splitSortFields corresponds to OpenAPI
// components/schemas/SplitSort.
var splitSortFields = []FieldSpec{
	{
		HCLKey:      "order",
		Type:        TypeString,
		OmitEmpty:   false,
		Required:    true,
		Description: "Widget sorting methods.",
		ValidValues: []string{"asc", "desc"},
	},
	// compute: optional single-element block
	{
		HCLKey:      "compute",
		Type:        TypeBlock,
		OmitEmpty:   true,
		Description: "Defines the metric and aggregation used as the sort value",
		Children:    splitSortComputeFields,
	},
}

// splitVectorEntryFields corresponds to the split_vector entry items.
var splitVectorEntryFields = []FieldSpec{
	{HCLKey: "tag_key", Type: TypeString, OmitEmpty: false, Required: true},
	{HCLKey: "tag_values", Type: TypeStringList, OmitEmpty: false, Required: true},
}

// staticSplitsEntryFields corresponds to the static_splits item
// (a single block with split_vector list).
var staticSplitsEntryFields = []FieldSpec{
	{
		HCLKey:      "split_vector",
		Type:        TypeBlockList,
		OmitEmpty:   false,
		Required:    true,
		Description: "The split graph list contains a graph for each value of the split dimension.",
		Children:    splitVectorEntryFields,
	},
}

// splitConfigFields corresponds to OpenAPI
// components/schemas/SplitConfig.
// Note: static_splits is NOT included here because it maps to a 2D JSON array
// that requires custom handling. See buildSplitConfigStaticSplitsJSON.
var splitConfigFields = []FieldSpec{
	// split_dimensions: HCL plural → JSON plural
	{
		HCLKey:      "split_dimensions",
		Type:        TypeBlockList,
		OmitEmpty:   false,
		Required:    true,
		Description: "The property by which the graph splits",
		Children:    splitDimensionFields,
	},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true, Description: "Maximum number of graphs to display in the widget."},
	// sort: TypeBlock (MaxItems:1, Required in HCL)
	{
		HCLKey:      "sort",
		Type:        TypeBlock,
		OmitEmpty:   false,
		Required:    true,
		Description: "Controls the order in which graphs appear in the split.",
		Children:    splitSortFields,
	},
	// static_splits: JSON serialization handled by custom code (buildSplitConfigStaticSplitsJSON)
	// but the FieldSpec entry is needed for schema generation.
	{
		HCLKey:      "static_splits",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		SchemaOnly:  true,
		Description: "Manual selection of tags making split graph widget static.",
		Children:    staticSplitsEntryFields,
	},
}

// powerpackTVarContentFields corresponds to OpenAPI
// components/schemas/PowerpackTemplateVariableContents.
var powerpackTVarContentFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true, Description: "The name of the variable."},
	{HCLKey: "prefix", Type: TypeString, OmitEmpty: true, Description: "The tag prefix associated with the variable. Only tags with this prefix appear in the variable dropdown."},
	{HCLKey: "values", Type: TypeStringList, OmitEmpty: false, Required: true, Description: "One or many template variable values within the saved view, which will be unioned together using `OR` if more than one is specified."},
}

// powerpackTemplateVariableFields corresponds to the template_variables block
// inside PowerpackWidgetDefinition. Contains controlled_externally and
// controlled_by_powerpack sub-blocks, each a list of tvar content objects.
var powerpackTemplateVariableFields = []FieldSpec{
	{
		HCLKey:      "controlled_externally",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		Description: "Template variables controlled by the external resource, such as the dashboard this powerpack is on.",
		Children:    powerpackTVarContentFields,
	},
	{
		HCLKey:      "controlled_by_powerpack",
		Type:        TypeBlockList,
		OmitEmpty:   true,
		Description: "Template variables controlled at the powerpack level.",
		Children:    powerpackTVarContentFields,
	},
}

// ============================================================
// Widget Sort Fields (OpenAPI: WidgetSortBy / WidgetSortOrderBy)
// ============================================================

// widgetFormulaSortFields corresponds to OpenAPI components/schemas/WidgetFormulaSort.
// Sort a toplist/bar_chart/etc. by a specific formula result (identified by index).
var widgetFormulaSortFields = []FieldSpec{
	{HCLKey: "index", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "The index of the formula to sort by."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Widget sorting direction.",
		ValidValues: []string{"asc", "desc"}},
}

// widgetGroupSortFields corresponds to OpenAPI components/schemas/WidgetGroupSort.
// Sort by a group (tag value).
var widgetGroupSortFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The name of the group tag to sort by."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Widget sorting direction.",
		ValidValues: []string{"asc", "desc"}},
}

// widgetSortByFields corresponds to OpenAPI components/schemas/WidgetSortBy.
// The sort block on toplist (and other) widget requests.
// order_by is SchemaOnly so the generic engine skips JSON building; the sort block
// itself is also SchemaOnly on the request — custom build/flatten handles it.
var widgetSortByFields = []FieldSpec{
	{HCLKey: "count", Type: TypeInt, OmitEmpty: true,
		Description: "The number of items to limit the widget to."},
	{HCLKey: "order_by", Type: TypeBlockList, OmitEmpty: true,
		Description: "The list of items to sort the widget by.",
		Children: []FieldSpec{
			{HCLKey: "formula_sort", Type: TypeBlock, OmitEmpty: true,
				Description: "Sort by a formula value.",
				Children:    widgetFormulaSortFields},
			{HCLKey: "group_sort", Type: TypeBlock, OmitEmpty: true,
				Description: "Sort by a group (tag) value.",
				Children:    widgetGroupSortFields},
		}},
}

// ============================================================
// Funnel Widget Fields (OpenAPI: FunnelWidgetDefinition)
// ============================================================

// funnelStepFields corresponds to OpenAPI components/schemas/FunnelStep.
var funnelStepFields = []FieldSpec{
	{HCLKey: "facet", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The facet of the step."},
	{HCLKey: "value", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The value of the step."},
}

// funnelQueryFields corresponds to OpenAPI components/schemas/FunnelQuery.
var funnelQueryFields = []FieldSpec{
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The widget query."},
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for funnel queries.",
		ValidValues: []string{"rum"}},
	{HCLKey: "step", JSONKey: "steps", Type: TypeBlockList, OmitEmpty: false,
		Description: "The funnel steps. Multiple `step` blocks are allowed.",
		Children:    funnelStepFields},
}

// funnelWidgetRequestFields corresponds to OpenAPI components/schemas/FunnelWidgetRequest.
// request_type is always "funnel" and is injected in the build post-process hook.
var funnelWidgetRequestFields = []FieldSpec{
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "The query for the funnel widget request.",
		Children:    funnelQueryFields},
}

// ============================================================
// Bar Chart Widget Field Groups (OpenAPI: BarChartWidgetStyle, BarChartWidgetDisplay)
// ============================================================

// barChartWidgetStyleFields corresponds to OpenAPI BarChartWidgetStyle.
var barChartWidgetStyleFields = []FieldSpec{
	{HCLKey: "display", Type: TypeOneOf, OmitEmpty: true,
		Description:   "Bar chart display options.",
		Discriminator: &OneOfDiscriminator{JSONKey: "type"},
		Children: []FieldSpec{
			{HCLKey: "flat", Type: TypeBlock, OmitEmpty: true,
				Description:   "Flat display mode with no stacking.",
				Discriminator: &OneOfDiscriminator{Value: "flat"},
				Children:      []FieldSpec{}},
			{HCLKey: "stacked", Type: TypeBlock, OmitEmpty: true,
				Description:   "Stacked display mode.",
				Discriminator: &OneOfDiscriminator{Value: "stacked"},
				Children: []FieldSpec{
					{HCLKey: "legend", Type: TypeString, OmitEmpty: true,
						Description: "Legend display behavior for stacked bars.",
						ValidValues: []string{"automatic", "inline", "none"}},
				}},
		}},
	{HCLKey: "scaling", Type: TypeString, OmitEmpty: true,
		Description: "Scaling definition for the bar chart.",
		ValidValues: []string{"absolute", "relative"}},
	{HCLKey: "palette", Type: TypeString, OmitEmpty: true,
		Description: "Color palette for the bar chart."},
}

// barChartWidgetRequestFields are the request fields for BarChartWidgetRequest.
// Bar chart is formula-capable; formula/query fields are handled by the FormulaRequestConfig.
var barChartWidgetRequestFields = append([]FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: true,
		Deprecated:    "Use queries and formulas instead.",
		ConflictsWith: []string{"query", "formula"},
		Description:   "The metric query to use for this widget."},
	{HCLKey: "conditional_formats", Type: TypeBlockList, OmitEmpty: true,
		Description: "Conditional formats allow you to set the color of your widget content or background, depending on a rule applied to your data.",
		Children:    widgetConditionalFormatFields},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Define request for the widget's style.",
		Children:    widgetRequestStyleFields},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "The controls for sorting the widget. Only applicable for formula-style requests.",
		Children:    widgetSortByFields},
}, standardQueryFields...)

// ============================================================
// Sankey Widget Field Groups (OpenAPI: SankeyWidgetDefinition)
// ============================================================

// productAnalyticsAudienceUserSubqueryFields corresponds to OpenAPI
// ProductAnalyticsAudienceUserSubquery.
var productAnalyticsAudienceUserSubqueryFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "The name of the user subquery."},
	{HCLKey: "query", Type: TypeString, OmitEmpty: true,
		Description: "The query string for the user subquery."},
}

// productAnalyticsAudienceSegmentSubqueryFields corresponds to OpenAPI
// ProductAnalyticsAudienceSegmentSubquery.
var productAnalyticsAudienceSegmentSubqueryFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "The name of the segment subquery."},
	{HCLKey: "segment_id", Type: TypeString, OmitEmpty: true,
		Description: "The unique identifier of the segment."},
}

// productAnalyticsAudienceAccountSubqueryFields corresponds to OpenAPI
// ProductAnalyticsAudienceAccountSubquery.
var productAnalyticsAudienceAccountSubqueryFields = []FieldSpec{
	{HCLKey: "name", Type: TypeString, OmitEmpty: true,
		Description: "The name of the account subquery."},
	{HCLKey: "query", Type: TypeString, OmitEmpty: true,
		Description: "The query string for the account subquery."},
}

// productAnalyticsAudienceFiltersFields corresponds to OpenAPI
// ProductAnalyticsAudienceFilters.
var productAnalyticsAudienceFiltersFields = []FieldSpec{
	{HCLKey: "user", JSONKey: "users", Type: TypeBlockList, OmitEmpty: true,
		Description: "Product Analytics audience user subqueries.",
		Children:    productAnalyticsAudienceUserSubqueryFields},
	{HCLKey: "segment", JSONKey: "segments", Type: TypeBlockList, OmitEmpty: true,
		Description: "Product Analytics audience segment subqueries.",
		Children:    productAnalyticsAudienceSegmentSubqueryFields},
	{HCLKey: "account", JSONKey: "accounts", Type: TypeBlockList, OmitEmpty: true,
		Description: "Product Analytics audience account subqueries.",
		Children:    productAnalyticsAudienceAccountSubqueryFields},
	{HCLKey: "filter_condition", Type: TypeString, OmitEmpty: true,
		Description: "An optional filter condition applied to the audience subquery."},
}

// productAnalyticsAudienceOccurrenceFilterFields corresponds to OpenAPI
// ProductAnalyticsAudienceOccurrenceFilter.
var productAnalyticsAudienceOccurrenceFilterFields = []FieldSpec{
	{HCLKey: "operator", Type: TypeString, OmitEmpty: true,
		Description: "The comparison operator used for the occurrence filter."},
	{HCLKey: "value", Type: TypeString, OmitEmpty: true,
		Description: "The threshold value to compare occurrence counts against."},
}

// sankeyJoinKeysFields corresponds to OpenAPI SankeyJoinKeys.
var sankeyJoinKeysFields = []FieldSpec{
	{HCLKey: "primary", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Primary join key."},
	{HCLKey: "secondary", Type: TypeStringList, OmitEmpty: true,
		Description: "Secondary join keys."},
}

// sankeyRumQueryFields corresponds to OpenAPI SankeyRumQuery.
var sankeyRumQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for the Sankey RUM query.",
		ValidValues: []string{"rum", "product_analytics"}},
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The search query string."},
	{HCLKey: "mode", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The mode for the Sankey RUM query.",
		ValidValues: []string{"source", "target"}},
	{HCLKey: "source", Type: TypeString, OmitEmpty: true,
		Description: "Source field."},
	{HCLKey: "target", Type: TypeString, OmitEmpty: true,
		Description: "Target field."},
	{HCLKey: "entries_per_step", Type: TypeInt, OmitEmpty: true,
		Description: "Entries per step."},
	{HCLKey: "number_of_steps", Type: TypeInt, OmitEmpty: true,
		Description: "Number of steps."},
	{HCLKey: "subquery_id", Type: TypeString, OmitEmpty: true,
		Description: "Subquery ID."},
	{HCLKey: "audience_filters", Type: TypeBlock, OmitEmpty: true,
		Description: "Product Analytics and RUM audience filters.",
		Children:    productAnalyticsAudienceFiltersFields},
	{HCLKey: "occurrence", JSONKey: "occurrences", Type: TypeBlock, OmitEmpty: true,
		Description: "Filter applied to occurrence counts when building a Product Analytics audience.",
		Children:    productAnalyticsAudienceOccurrenceFilterFields},
	{HCLKey: "join_keys", Type: TypeBlock, OmitEmpty: true,
		Description: "Join keys for the Sankey query.",
		Children:    sankeyJoinKeysFields},
}

// sankeyNetworkQueryComputeFields corresponds to OpenAPI SankeyNetworkQueryCompute.
var sankeyNetworkQueryComputeFields = []FieldSpec{
	{HCLKey: "aggregation", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The aggregation method."},
	{HCLKey: "metric", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The metric to aggregate."},
}

// sankeyNetworkQuerySortFields corresponds to OpenAPI SankeyNetworkQuerySort.
var sankeyNetworkQuerySortFields = []FieldSpec{
	{HCLKey: "field", Type: TypeString, OmitEmpty: true,
		Description: "Field to sort by."},
	{HCLKey: "order", Type: TypeString, OmitEmpty: true,
		Description: "Sort direction.",
		ValidValues: []string{"asc", "desc"}},
}

// sankeyNetworkQueryFields corresponds to OpenAPI SankeyNetworkQuery.
var sankeyNetworkQueryFields = []FieldSpec{
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The data source for the Sankey network query.",
		ValidValues: []string{"network_device_flows", "network"}},
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The search query string."},
	{HCLKey: "mode", Type: TypeString, OmitEmpty: true,
		Description: "The mode for the Sankey network query.",
		ValidValues: []string{"target"}},
	{HCLKey: "group_by", Type: TypeStringList, OmitEmpty: false, Required: true,
		Description: "Fields to group by."},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: false, Required: true,
		Description: "Maximum number of results."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true,
		Description: "Sort configuration.",
		Children:    sankeyNetworkQuerySortFields},
	{HCLKey: "compute", Type: TypeBlock, OmitEmpty: true,
		Description: "Compute aggregation configuration.",
		Children:    sankeyNetworkQueryComputeFields},
	{HCLKey: "should_exclude_missing", Type: TypeBool, OmitEmpty: true,
		Description: "Whether to exclude missing values."},
}

// sankeyRumRequestFields are the children of the rum_request variant.
var sankeyRumRequestFields = []FieldSpec{
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "The query for the Sankey RUM request.",
		Children:    sankeyRumQueryFields},
}

// sankeyNetworkRequestFields are the children of the network_request variant.
var sankeyNetworkRequestFields = []FieldSpec{
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "The query for the Sankey network request.",
		Children:    sankeyNetworkQueryFields},
}

// ============================================================
// Wildcard Widget Field Groups (OpenAPI: WildcardWidgetDefinition)
// ============================================================

// wildcardWidgetSpecificationFields corresponds to OpenAPI WildcardWidgetSpecification.
var wildcardWidgetSpecificationFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The type of specification (Vega or Vega-Lite).",
		ValidValues: []string{"vega", "vega-lite"}},
	// contents is an arbitrary JSON object — stored as a JSON string in HCL via jsonencode().
	// TypeJSON handles the string ↔ object conversion automatically.
	{HCLKey: "contents", Type: TypeJSON, OmitEmpty: false, Required: true,
		Description: "The Vega or Vega-Lite specification as a JSON string. Use `jsonencode()` to encode the specification."},
}

// wildcardTreemapRequestFields are the children of the `treemap_request`
// variant — a scalar formula request (the `TreeMapWidgetRequest` shape from
// the OpenAPI spec). Mirrors the existing scalarFormulaRequestConfig
// expectations: q (deprecated), formula/query plurals, style, sort.
var wildcardTreemapRequestFields = append([]FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: true,
		Deprecated:    "Use queries and formulas instead.",
		ConflictsWith: []string{"query", "formula"},
		Description:   "The metric query to use for this widget."},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Define request for the widget's style.",
		Children:    widgetRequestStyleFields},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "The controls for sorting the widget.",
		Children:    widgetSortByFields},
}, standardQueryFields...)

// wildcardTimeseriesRequestFields are the children of the
// `timeseries_request` variant — same as treemap plus the timeseries-specific
// `display_type` field.
var wildcardTimeseriesRequestFields = append([]FieldSpec{
	{HCLKey: "q", Type: TypeString, OmitEmpty: true,
		Deprecated:    "Use queries and formulas instead.",
		ConflictsWith: []string{"query", "formula"},
		Description:   "The metric query to use for this widget."},
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Define request for the widget's style.",
		Children:    widgetRequestStyleFields},
	{HCLKey: "display_type", Type: TypeString, OmitEmpty: true,
		Description: "How the data points are displayed on the graph."},
	{HCLKey: "sort", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "The controls for sorting the widget.",
		Children:    widgetSortByFields},
}, standardQueryFields...)

// wildcardListStreamRequestFields are the children of the
// `liststream_request` variant — `ListStreamWidgetRequest` shape.
var wildcardListStreamRequestFields = []FieldSpec{
	{HCLKey: "columns", Type: TypeBlockList, OmitEmpty: false, Required: true,
		Description: "Widget columns for the list stream request.",
		Children:    listStreamColumnFields},
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "List stream query for the widget request.",
		Children:    listStreamQueryFields},
}

// wildcardHistogramRequestFields are the children of the
// `histogram_request` variant — `DistributionWidgetRequest` in histogram mode.
// The singular `query` block is exposed as `histogram_query`; build/flatten
// dispatch handled in post-processing.
var wildcardHistogramRequestFields = []FieldSpec{
	{HCLKey: "style", Type: TypeBlock, OmitEmpty: true,
		Description: "Define request for the widget's style.",
		Children:    widgetRequestStyleFields},
	{HCLKey: "histogram_query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Singular query block for the histogram request.",
		Children:    distributionHistogramQueryFields},
}

// wildcardWidgetRequestFields are the four sibling variant blocks for the
// Wildcard widget request, mirroring the OpenAPI WildcardWidgetRequest
// `oneOf` of TreeMap / Timeseries / ListStream / Distribution. Each
// variant is SchemaOnly because build/flatten is handled in post-processing —
// the post-processor inspects which variant block is populated and emits
// the corresponding JSON shape.
var wildcardWidgetRequestFields = []FieldSpec{
	{HCLKey: "treemap_request", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "Scalar-formula request (response_format=scalar). Set exactly one of treemap_request / timeseries_request / liststream_request / histogram_request.",
		Children:    wildcardTreemapRequestFields},
	{HCLKey: "timeseries_request", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "Timeseries-formula request (response_format=timeseries).",
		Children:    wildcardTimeseriesRequestFields},
	{HCLKey: "liststream_request", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "List stream request (response_format=event_list).",
		Children:    wildcardListStreamRequestFields},
	{HCLKey: "histogram_request", Type: TypeBlock, OmitEmpty: true, SchemaOnly: true,
		Description: "Histogram-mode distribution request (request_type=histogram).",
		Children:    wildcardHistogramRequestFields},
}

// ============================================================
// Point Plot Widget Field Groups
// ============================================================

// dataProjectionQueryFields corresponds to OpenAPI DataProjectionQuery.
// Used by: point_plot (potentially also scatterplot data projection requests in the future).
var dataProjectionQueryFields = []FieldSpec{
	{HCLKey: "query_string", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The query string to filter events."},
	{HCLKey: "data_source", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Data source for the query (for example, `logs`)."},
	{HCLKey: "indexes", Type: TypeStringList, OmitEmpty: true,
		Description: "List of indexes to query."},
	{HCLKey: "storage", Type: TypeString, OmitEmpty: true,
		Description: "Storage location for the query."},
}

// pointPlotProjectionDimensionFields corresponds to OpenAPI PointPlotProjectionDimension.
var pointPlotProjectionDimensionFields = []FieldSpec{
	{HCLKey: "column", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Source column name from the dataset."},
	{HCLKey: "dimension", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Dimension of the point plot.",
		ValidValues: []string{"group", "time", "y", "radius"}},
	{HCLKey: "alias", Type: TypeString, OmitEmpty: true,
		Description: "Alias for the column."},
}

// pointPlotProjectionFields corresponds to OpenAPI PointPlotProjection.
var pointPlotProjectionFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of the projection. Must be `point_plot`.",
		ValidValues: []string{"point_plot"}},
	// HCL: "dimension" (singular) → JSON: "dimensions" (plural)
	{HCLKey: "dimension", JSONKey: "dimensions", Type: TypeBlockList, OmitEmpty: false, Required: true,
		Description: "List of dimension mappings for the projection.",
		Children:    pointPlotProjectionDimensionFields},
	{HCLKey: "extra_columns", Type: TypeStringList, OmitEmpty: true,
		Description: "Additional columns to include in the projection."},
}

// pointPlotWidgetLegendFields corresponds to OpenAPI PointPlotWidgetLegend.
var pointPlotWidgetLegendFields = []FieldSpec{
	{HCLKey: "type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "Type of legend to show for the point plot widget.",
		ValidValues: []string{"automatic", "none"}},
}

// pointPlotWidgetRequestFields corresponds to OpenAPI PointPlotWidgetRequest.
var pointPlotWidgetRequestFields = []FieldSpec{
	{HCLKey: "request_type", Type: TypeString, OmitEmpty: false, Required: true,
		Description: "The type of data request. Must be `data_projection`.",
		ValidValues: []string{"data_projection"}},
	{HCLKey: "query", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Query configuration for the point plot request.",
		Children:    dataProjectionQueryFields},
	{HCLKey: "projection", Type: TypeBlock, OmitEmpty: false, Required: true,
		Description: "Projection configuration for the point plot request.",
		Children:    pointPlotProjectionFields},
	{HCLKey: "limit", Type: TypeInt, OmitEmpty: true,
		Description: "Maximum number of data points to return."},
}

// ============================================================
// Common Widget Fields
// ============================================================

// CommonWidgetFields are the FieldSpecs shared by most widget definition types.
// They are merged automatically into every WidgetSpec by the engine.
//
// Widget time is supported in two ways (mutually exclusive via ConflictsWith):
//   - live_span: legacy flat string field, e.g. live_span = "5m"
//   - time: TypeOneOf block with "live" and "fixed" variants for new-style spans
var CommonWidgetFields = []FieldSpec{
	// Inline properties on widget definitions (no OpenAPI $ref, common by convention)
	{HCLKey: "title", Type: TypeString, OmitEmpty: true,
		Description: "The title of the widget."},
	{HCLKey: "title_size", Type: TypeString, OmitEmpty: true,
		Description: "The size of the widget's title (defaults to 16)."},
	{HCLKey: "title_align", Type: TypeString, OmitEmpty: true,
		Description: "The alignment of the widget's title.",
		ValidValues: []string{"center", "left", "right"}},
	{HCLKey: "description", Type: TypeString, OmitEmpty: true,
		Description: "The description of the widget."},
	// WidgetTime new-style (TypeOneOf): time { live { value=4, unit="hour" } } or time { fixed { from=X, to=Y } }
	// Must come BEFORE live_span so the TypeOneOf sets result["time"] before the JSONPath field merges into it.
	widgetTimeOneOfField,
	// WidgetTime legacy: live_span (HCL) → {"time": {"live_span": "..."}} (JSON)
	widgetTimeField,
	// WidgetTime: hide_incomplete_cost_data (HCL) → {"time": {"hide_incomplete_cost_data": true}} (JSON)
	// Applies to all WidgetTime variants; the setAtJSONPath helper merges into the existing time object.
	{HCLKey: "hide_incomplete_cost_data", JSONPath: "time.hide_incomplete_cost_data", Type: TypeBool, OmitEmpty: true,
		Computed:    true,
		Description: "Hide any portion of the widget's timeframe that is incomplete due to cost data not being available."},
}

// ============================================================
// Dashboard Top-Level Field Groups
// ============================================================
// (moved to field_groups_dashboard.go: dashboardTemplateVariableFields,
//  dashboardTemplateVariablePresetValueFields, dashboardTemplateVariablePresetFields)

// DashboardTopLevelFields are the top-level fields of the Dashboard object.
// Exported for use in resource_datadog_dashboard.go SchemaFunc.
// Descriptions and valid values are sourced from OpenAPI components/schemas/Dashboard.
var DashboardTopLevelFields = []FieldSpec{
	{HCLKey: "title", Type: TypeString, Required: true, OmitEmpty: false,
		Description: "The title of the dashboard."},

	// DashboardLayoutType enum: ordered | free (OpenAPI DashboardLayoutType)
	{HCLKey: "layout_type", Type: TypeString, Required: true, OmitEmpty: false,
		ForceNew:    true,
		ValidValues: []string{"ordered", "free"},
		Description: "The layout type of the dashboard."},

	// DashboardReflowType enum: auto | fixed (OpenAPI DashboardReflowType)
	{HCLKey: "reflow_type", Type: TypeString, OmitEmpty: true,
		ValidValues: []string{"auto", "fixed"},
		Description: "The reflow type of a new dashboard layout. Set this only when layout type is `ordered`. If set to `fixed`, the dashboard expects all widgets to have a layout, and if it's set to `auto`, widgets should not have layouts."},

	// OmitEmpty: true — description is only emitted when explicitly set.
	// Cassettes recorded without description have no "description" key.
	{HCLKey: "description", Type: TypeString, OmitEmpty: true,
		Description: "The description of the dashboard."},

	// url: Computed+Optional. Value is assigned by API and cannot be updated.
	// SchemaOnly: managed in flatten direction only, not serialized to JSON.
	{HCLKey: "url", Type: TypeString, Computed: true, OmitEmpty: true, SchemaOnly: true,
		Description: "The URL of the dashboard."},

	{HCLKey: "restricted_roles", Type: TypeStringList, UseSet: true, OmitEmpty: true,
		ConflictsWith: []string{"is_read_only"},
		Description:   "A list of role identifiers. Only the author and users associated with at least one of these roles can edit this dashboard."},

	// template_variable (HCL singular) → template_variables (JSON plural)
	{HCLKey: "template_variable", JSONKey: "template_variables",
		Type: TypeBlockList, OmitEmpty: false,
		Description: "The list of template variables for this dashboard.",
		Children:    dashboardTemplateVariableFields},

	// template_variable_preset (HCL singular) → template_variable_presets (JSON plural)
	{HCLKey: "template_variable_preset", JSONKey: "template_variable_presets",
		Type: TypeBlockList, OmitEmpty: false,
		Description: "The list of selectable template variable presets for this dashboard.",
		Children:    dashboardTemplateVariablePresetFields},

	// tab (HCL singular) → tabs (JSON plural)
	// SchemaOnly: custom build/flatten handles @N widget reference resolution.
	{HCLKey: "tab", JSONKey: "tabs",
		Type: TypeBlockList, OmitEmpty: true, SchemaOnly: true,
		Description: "List of tabs for organizing widgets.",
		Children:    dashboardTabFields},

	// NullOnClear: removing the block sends JSON null to the API, clearing the server-side value.
	DashboardDefaultTimeframeField(),

	// notify_list: always send [], never omit (OmitEmpty: false)
	{HCLKey: "notify_list", Type: TypeStringList, UseSet: true, OmitEmpty: false,
		Description: "The list of handles for the users to notify when changes are made to this dashboard."},

	// SchemaOnly: managed as side effects via updateDashboardLists, not serialized to JSON.
	{HCLKey: "dashboard_lists", Type: TypeIntList, UseSet: true, OmitEmpty: false, SchemaOnly: true,
		Description: "A list of dashboard lists this dashboard belongs to. This attribute should not be set if managing the corresponding dashboard lists using Terraform as it causes inconsistent behavior."},

	// dashboard_lists_removed: computed only via CustomizeDiff, never sent in JSON
	// SchemaOnly: managed as side effects via updateDashboardLists, not serialized to JSON.
	{HCLKey: "dashboard_lists_removed", Type: TypeIntList, UseSet: true, Computed: true, SchemaOnly: true,
		Description: "A list of dashboard lists this dashboard should be removed from. Internal only."},

	{HCLKey: "is_read_only", Type: TypeBool, Default: false, OmitEmpty: true,
		ConflictsWith: []string{"restricted_roles"},
		Deprecated:    "This field is deprecated and non-functional. Use `restricted_roles` instead to define which roles are required to edit the dashboard.",
		Description:   "Whether this dashboard is read-only."},

	// tags: always send [], never omit
	{HCLKey: "tags", Type: TypeStringList, MaxItems: 5, OmitEmpty: false,
		Description: "A list of tags assigned to the Dashboard. Only team names of the form `team:<name>` are supported."},
}
