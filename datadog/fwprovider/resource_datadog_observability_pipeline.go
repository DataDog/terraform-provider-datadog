package fwprovider

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkPath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider/observability_pipeline"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

var (
	_ resource.ResourceWithConfigure   = &observabilityPipelineResource{}
	_ resource.ResourceWithImportState = &observabilityPipelineResource{}
)

// observabilityPipelineRetryOnConflictTimeout bounds how long create/update/delete
// keep retrying when the API answers 409 Conflict. Concurrent pipeline writes in the
// same org (e.g. Terraform's default parallelism) can transiently conflict on the
// org-wide Remote Config version, and a retry after a short backoff succeeds.
const observabilityPipelineRetryOnConflictTimeout = 2 * time.Minute

// observabilityPipelineRetryOnConflict runs call, retrying with backoff while it fails with HTTP 409.
// Any other error, or a nil response, is returned immediately.
func observabilityPipelineRetryOnConflict(ctx context.Context, call func() (*http.Response, error)) error {
	return retry.RetryContext(ctx, observabilityPipelineRetryOnConflictTimeout, func() *retry.RetryError {
		httpResp, err := call()
		if err == nil {
			return nil
		}
		if httpResp != nil && httpResp.StatusCode == http.StatusConflict {
			log.Printf("[DEBUG] observability pipeline API returned 409 Conflict, retrying: %v", err)
			return retry.RetryableError(err)
		}
		return retry.NonRetryableError(err)
	})
}

type observabilityPipelineResource struct {
	Api  *datadogV2.ObservabilityPipelinesApi
	Auth context.Context
}

// Note on nested block design:
// SingleNestedBlocks are not allowed in this resource schema. Instead, we use ListNestedBlock
// with size validation: listvalidator.SizeAtMost(1) and listvalidator.IsRequired()(for required blocks).
// We do this to make the TF schema more robust, future-proof and
// eliminate potential breaking changes related to required/optional blocks and fields.
// See hashicorp/terraform-provider-aws#35813 as an example of the same approach.

type observabilityPipelineModel struct {
	ID     types.String  `tfsdk:"id"`
	Name   types.String  `tfsdk:"name"`
	Config []configModel `tfsdk:"config"`
}

type configModel struct {
	UIMetadata            types.String            `tfsdk:"ui_metadata"`
	PipelineType          types.String            `tfsdk:"pipeline_type"`
	UseLegacySearchSyntax types.Bool              `tfsdk:"use_legacy_search_syntax"`
	AnomalyDetection      []anomalyDetectionModel `tfsdk:"anomaly_detection"`
	Sources               []*sourceModel          `tfsdk:"source"`
	ProcessorGroups       []*processorGroupModel  `tfsdk:"processor_group"`
	Destinations          []*destinationModel     `tfsdk:"destination"`
}

type anomalyDetectionModel struct {
	Enabled types.Bool `tfsdk:"enabled"`
}

type destinationModel struct {
	Id     types.String `tfsdk:"id"`
	Inputs types.List   `tfsdk:"inputs"`

	DatadogLogsDestination            []*datadogLogsDestinationModel                                   `tfsdk:"datadog_logs"`
	GoogleCloudStorageDestination     []*gcsDestinationModel                                           `tfsdk:"google_cloud_storage"`
	GooglePubSubDestination           []*googlePubSubDestinationModel                                  `tfsdk:"google_pubsub"`
	SplunkHecDestination              []*observability_pipeline.SplunkHECDestinationModel              `tfsdk:"splunk_hec"`
	SumoLogicDestination              []*sumoLogicDestinationModel                                     `tfsdk:"sumo_logic"`
	RsyslogDestination                []*rsyslogDestinationModel                                       `tfsdk:"rsyslog"`
	SyslogNgDestination               []*syslogNgDestinationModel                                      `tfsdk:"syslog_ng"`
	ElasticsearchDestination          []*elasticsearchDestinationModel                                 `tfsdk:"elasticsearch"`
	AzureStorageDestination           []*azureStorageDestinationModel                                  `tfsdk:"azure_storage"`
	AzureDataExplorerDestination      []*observability_pipeline.AzureDataExplorerDestinationModel      `tfsdk:"azure_data_explorer"`
	MicrosoftSentinelDestination      []*microsoftSentinelDestinationModel                             `tfsdk:"microsoft_sentinel"`
	GoogleSecopsDestination           []*googleSecopsDestinationModel                                  `tfsdk:"google_secops"`
	NewRelicDestination               []*newRelicDestinationModel                                      `tfsdk:"new_relic"`
	SentinelOneDestination            []*sentinelOneDestinationModel                                   `tfsdk:"sentinel_one"`
	OpenSearchDestination             []*opensearchDestinationModel                                    `tfsdk:"opensearch"`
	AmazonOpenSearchDestination       []*amazonOpenSearchDestinationModel                              `tfsdk:"amazon_opensearch"`
	SocketDestination                 []*observability_pipeline.SocketDestinationModel                 `tfsdk:"socket"`
	AmazonS3Destination               []*observability_pipeline.AmazonS3DestinationModel               `tfsdk:"amazon_s3"`
	AmazonS3GenericDestination        []*observability_pipeline.AmazonS3GenericDestinationModel        `tfsdk:"amazon_s3_generic"`
	AmazonSecurityLakeDestination     []*observability_pipeline.AmazonSecurityLakeDestinationModel     `tfsdk:"amazon_security_lake"`
	CrowdStrikeNextGenSiemDestination []*observability_pipeline.CrowdStrikeNextGenSiemDestinationModel `tfsdk:"crowdstrike_next_gen_siem"`
	DatabricksZerobusDestination      []*observability_pipeline.DatabricksZerobusDestinationModel      `tfsdk:"databricks_zerobus"`
	SplunkHecMetricsDestination       []*observability_pipeline.SplunkHECMetricsDestinationModel       `tfsdk:"splunk_hec_metrics"`
	OpentelemetryDestination          []*observability_pipeline.OpentelemetryDestinationModel          `tfsdk:"opentelemetry"`
	DatadogTracesDestination          []*observability_pipeline.DatadogTracesDestinationModel          `tfsdk:"datadog_traces"`
	ClickhouseDestination             []*observability_pipeline.ClickhouseDestinationModel             `tfsdk:"clickhouse"`
	DatadogMetricsDestination         []*datadogMetricsDestinationModel                                `tfsdk:"datadog_metrics"`
	HttpClientDestination             []*httpClientDestinationModel                                    `tfsdk:"http_client"`
	CloudPremDestination              []*observability_pipeline.CloudPremDestinationModel              `tfsdk:"cloud_prem"`
	KafkaDestination                  []*observability_pipeline.KafkaDestinationModel                  `tfsdk:"kafka"`
	PrometheusRemoteWriteDestination  []*observability_pipeline.PrometheusRemoteWriteDestinationModel  `tfsdk:"prometheus_remote_write"`
}

type datadogMetricsDestinationModel struct {
	Buffer []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type httpClientDestinationModel struct {
	Encoding     types.String                                `tfsdk:"encoding"`
	TokenKey     types.String                                `tfsdk:"token_key"`
	PasswordKey  types.String                                `tfsdk:"password_key"`
	UriKey       types.String                                `tfsdk:"uri_key"`
	UsernameKey  types.String                                `tfsdk:"username_key"`
	CustomKey    types.String                                `tfsdk:"custom_key"`
	Compression  []httpClientDestinationCompressionModel     `tfsdk:"compression"`
	AuthStrategy types.String                                `tfsdk:"auth_strategy"`
	Tls          []observability_pipeline.ClientTlsModel     `tfsdk:"tls"`
	Buffer       []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type httpClientDestinationCompressionModel struct {
	Algorithm types.String `tfsdk:"algorithm"`
}

type sourceModel struct {
	Id                          types.String                                               `tfsdk:"id"`
	DatadogAgentSource          []*datadogAgentSourceModel                                 `tfsdk:"datadog_agent"`
	KafkaSource                 []*kafkaSourceModel                                        `tfsdk:"kafka"`
	RsyslogSource               []*rsyslogSourceModel                                      `tfsdk:"rsyslog"`
	SyslogNgSource              []*syslogNgSourceModel                                     `tfsdk:"syslog_ng"`
	SumoLogicSource             []*sumoLogicSourceModel                                    `tfsdk:"sumo_logic"`
	FluentdSource               []*fluentdSourceModel                                      `tfsdk:"fluentd"`
	FluentBitSource             []*fluentBitSourceModel                                    `tfsdk:"fluent_bit"`
	HttpServerSource            []*httpServerSourceModel                                   `tfsdk:"http_server"`
	AmazonS3Source              []*amazonS3SourceModel                                     `tfsdk:"amazon_s3"`
	SplunkHecSource             []*splunkHecSourceModel                                    `tfsdk:"splunk_hec"`
	SplunkTcpSource             []*splunkTcpSourceModel                                    `tfsdk:"splunk_tcp"`
	AmazonDataFirehoseSource    []*amazonDataFirehoseSourceModel                           `tfsdk:"amazon_data_firehose"`
	HttpClientSource            []*httpClientSourceModel                                   `tfsdk:"http_client"`
	GooglePubSubSource          []*googlePubSubSourceModel                                 `tfsdk:"google_pubsub"`
	LogstashSource              []*logstashSourceModel                                     `tfsdk:"logstash"`
	SocketSource                []*observability_pipeline.SocketSourceModel                `tfsdk:"socket"`
	OpentelemetrySource         []*observability_pipeline.OpentelemetrySourceModel         `tfsdk:"opentelemetry"`
	WebsocketSource             []*observability_pipeline.WebsocketSourceModel             `tfsdk:"websocket"`
	PrometheusRemoteWriteSource []*observability_pipeline.PrometheusRemoteWriteSourceModel `tfsdk:"prometheus_remote_write"`
	CrowdStrikeFdrSource        []*observability_pipeline.CrowdStrikeFdrSourceModel        `tfsdk:"crowdstrike_fdr"`
	DatabaseSource              []*observability_pipeline.DatabaseSourceModel              `tfsdk:"database"`
}

type logstashSourceModel struct {
	AddressKey types.String                                `tfsdk:"address_key"`
	Tls        []observability_pipeline.MtlsServerTlsModel `tfsdk:"tls"`
}

type datadogAgentSourceModel struct {
	AddressKey types.String                      `tfsdk:"address_key"`
	Tls        []observability_pipeline.TlsModel `tfsdk:"tls"`
}

type kafkaSourceModel struct {
	BootstrapServersKey types.String                      `tfsdk:"bootstrap_servers_key"`
	GroupId             types.String                      `tfsdk:"group_id"`
	Topics              []types.String                    `tfsdk:"topics"`
	LibrdkafkaOptions   []librdkafkaOptionModel           `tfsdk:"librdkafka_option"`
	Sasl                []kafkaSourceSaslModel            `tfsdk:"sasl"`
	Tls                 []observability_pipeline.TlsModel `tfsdk:"tls"`
}

type librdkafkaOptionModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type kafkaSourceSaslModel struct {
	Mechanism   types.String `tfsdk:"mechanism"`
	UsernameKey types.String `tfsdk:"username_key"`
	PasswordKey types.String `tfsdk:"password_key"`
}

type amazonS3SourceModel struct {
	Region      types.String                          `tfsdk:"region"`      // AWS region where the S3 bucket resides
	Compression types.String                          `tfsdk:"compression"` // Compression format for objects retrieved from S3
	UrlKey      types.String                          `tfsdk:"url_key"`     // Name of env var or secret for URL
	Auth        []observability_pipeline.AwsAuthModel `tfsdk:"auth"`        // AWS authentication credentials
	Tls         []observability_pipeline.TlsModel     `tfsdk:"tls"`         // TLS encryption configuration
}

type processorGroupModel struct {
	Id          types.String `tfsdk:"id"`
	Enabled     types.Bool   `tfsdk:"enabled"`
	DisplayName types.String `tfsdk:"display_name"`
	Include     types.String `tfsdk:"include"`
	Inputs      types.List   `tfsdk:"inputs"`

	Processors []*processorModel `tfsdk:"processor"`
}

type processorModel struct {
	Id          types.String `tfsdk:"id"`
	Enabled     types.Bool   `tfsdk:"enabled"`
	Include     types.String `tfsdk:"include"`
	DisplayName types.String `tfsdk:"display_name"`

	FilterProcessor                []*filterProcessorModel                                       `tfsdk:"filter"`
	ParseJsonProcessor             []*parseJsonProcessorModel                                    `tfsdk:"parse_json"`
	AddFieldsProcessor             []*addFieldsProcessor                                         `tfsdk:"add_fields"`
	RenameFieldsProcessor          []*renameFieldsProcessorModel                                 `tfsdk:"rename_fields"`
	RemoveFieldsProcessor          []*removeFieldsProcessorModel                                 `tfsdk:"remove_fields"`
	QuotaProcessor                 []*quotaProcessorModel                                        `tfsdk:"quota"`
	GenerateMetricsProcessor       []*generateMetricsProcessorModel                              `tfsdk:"generate_datadog_metrics"`
	ParseGrokProcessor             []*observability_pipeline.ParseGrokProcessorModel             `tfsdk:"parse_grok"`
	SampleProcessor                []*sampleProcessorModel                                       `tfsdk:"sample"`
	SensitiveDataScannerProcessor  []*sensitiveDataScannerProcessorModel                         `tfsdk:"sensitive_data_scanner"`
	DedupeProcessor                []*dedupeProcessorModel                                       `tfsdk:"dedupe"`
	ReduceProcessor                []*reduceProcessorModel                                       `tfsdk:"reduce"`
	ThrottleProcessor              []*throttleProcessorModel                                     `tfsdk:"throttle"`
	AddEnvVarsProcessor            []*addEnvVarsProcessorModel                                   `tfsdk:"add_env_vars"`
	EnrichmentTableProcessor       []*enrichmentTableProcessorModel                              `tfsdk:"enrichment_table"`
	OcsfMapperProcessor            []*ocsfMapperProcessorModel                                   `tfsdk:"ocsf_mapper"`
	DatadogTagsProcessor           []*observability_pipeline.DatadogTagsProcessorModel           `tfsdk:"datadog_tags"`
	CustomProcessor                []*observability_pipeline.CustomProcessorModel                `tfsdk:"custom_processor"`
	AddHostnameProcessor           []*addHostnameProcessorModel                                  `tfsdk:"add_hostname"`
	ParseXMLProcessor              []*parseXMLProcessorModel                                     `tfsdk:"parse_xml"`
	SplitArrayProcessor            []*splitArrayProcessorModel                                   `tfsdk:"split_array"`
	MetricTagsProcessor            []*metricTagsProcessorModel                                   `tfsdk:"metric_tags"`
	GenerateMetricsV2Processor     []*generateMetricsV2ProcessorModel                            `tfsdk:"generate_metrics"`
	AddMetricTagsProcessor         []*observability_pipeline.AddMetricTagsProcessorModel         `tfsdk:"add_metric_tags"`
	AggregateProcessor             []*observability_pipeline.AggregateProcessorModel             `tfsdk:"aggregate"`
	RenameMetricTagsProcessor      []*observability_pipeline.RenameMetricTagsProcessorModel      `tfsdk:"rename_metric_tags"`
	TagCardinalityLimitProcessor   []*observability_pipeline.TagCardinalityLimitProcessorModel   `tfsdk:"tag_cardinality_limit"`
	MetricEnrichmentTableProcessor []*observability_pipeline.MetricEnrichmentTableProcessorModel `tfsdk:"metric_enrichment_table"`
	SpikeProtectionProcessor       []*observability_pipeline.SpikeProtectionProcessorModel       `tfsdk:"spike_protection"`
}

type metricTagsProcessorModel struct {
	Rules []metricTagsProcessorRuleModel `tfsdk:"rule"`
}

type metricTagsProcessorRuleModel struct {
	Include types.String   `tfsdk:"include"`
	Mode    types.String   `tfsdk:"mode"`
	Action  types.String   `tfsdk:"action"`
	Keys    []types.String `tfsdk:"keys"`
}

type ocsfMapperProcessorModel struct {
	Mapping       []ocsfMappingModel `tfsdk:"mapping"`
	KeepUnmatched types.Bool         `tfsdk:"keep_unmatched"`
}

type ocsfMappingModel struct {
	Include        types.String             `tfsdk:"include"`
	LibraryMapping types.String             `tfsdk:"library_mapping"`
	CustomMapping  []ocsfMappingCustomModel `tfsdk:"custom_mapping"`
}

type ocsfMappingCustomModel struct {
	Version  types.Int64                          `tfsdk:"version"`
	Metadata []ocsfMappingCustomMetadataModel     `tfsdk:"metadata"`
	Mapping  []ocsfMappingCustomFieldMappingModel `tfsdk:"mapping"`
}

type ocsfMappingCustomMetadataModel struct {
	Class    types.String   `tfsdk:"class"`
	Version  types.String   `tfsdk:"version"`
	Profiles []types.String `tfsdk:"profiles"`
}

type ocsfMappingCustomFieldMappingModel struct {
	Dest    types.String                   `tfsdk:"dest"`
	Source  types.String                   `tfsdk:"source"`
	Sources []types.String                 `tfsdk:"sources"`
	Value   types.String                   `tfsdk:"value"`
	Default types.String                   `tfsdk:"default"`
	Lookup  []ocsfMappingCustomLookupModel `tfsdk:"lookup"`
}

type ocsfMappingCustomLookupModel struct {
	Default types.String                             `tfsdk:"default"`
	Table   []ocsfMappingCustomLookupTableEntryModel `tfsdk:"table"`
}

type ocsfMappingCustomLookupTableEntryModel struct {
	Contains     types.String `tfsdk:"contains"`
	Equals       types.String `tfsdk:"equals"`
	EqualsSource types.String `tfsdk:"equals_source"`
	Matches      types.String `tfsdk:"matches"`
	NotMatches   types.String `tfsdk:"not_matches"`
	Value        types.String `tfsdk:"value"`
}

type enrichmentTableProcessorModel struct {
	Target         types.String                    `tfsdk:"target"`
	File           []enrichmentFileModel           `tfsdk:"file"`
	GeoIp          []enrichmentGeoIpModel          `tfsdk:"geoip"`
	ReferenceTable []enrichmentReferenceTableModel `tfsdk:"reference_table"`
}

type enrichmentFileModel struct {
	Path     types.String        `tfsdk:"path"`
	Encoding []fileEncodingModel `tfsdk:"encoding"`
	Key      []fileKeyItemModel  `tfsdk:"key"`
}

type fileEncodingModel struct {
	Type            types.String `tfsdk:"type"`
	Delimiter       types.String `tfsdk:"delimiter"`
	IncludesHeaders types.Bool   `tfsdk:"includes_headers"`
}

type fileKeyItemModel struct {
	Column     types.String            `tfsdk:"column"`
	Comparison types.String            `tfsdk:"comparison"`
	Field      []fileKeyItemFieldModel `tfsdk:"field"`
}

type fileKeyItemFieldModel struct {
	StringPath types.String `tfsdk:"string_path"`
	Event      types.String `tfsdk:"event"`
	Vrl        types.String `tfsdk:"vrl"`
	Secret     types.String `tfsdk:"secret"`
}

type enrichmentGeoIpModel struct {
	KeyField types.String `tfsdk:"key_field"`
	Locale   types.String `tfsdk:"locale"`
	Path     types.String `tfsdk:"path"`
}

type enrichmentReferenceTableModel struct {
	AppKeyKey types.String `tfsdk:"app_key_key"`
	KeyField  types.String `tfsdk:"key_field"`
	TableId   types.String `tfsdk:"table_id"`
	Columns   types.List   `tfsdk:"columns"`
}

type addEnvVarsProcessorModel struct {
	Variables []envVarMappingModel `tfsdk:"variable"`
}

type envVarMappingModel struct {
	Field types.String `tfsdk:"field"`
	Name  types.String `tfsdk:"name"`
}

type throttleProcessorModel struct {
	Threshold types.Int64    `tfsdk:"threshold"`
	Window    types.Float64  `tfsdk:"window"`
	GroupBy   []types.String `tfsdk:"group_by"`
}

type reduceProcessorModel struct {
	GroupBy         []types.String       `tfsdk:"group_by"`
	MergeStrategies []mergeStrategyModel `tfsdk:"merge_strategy"`
}

type mergeStrategyModel struct {
	Path     types.String `tfsdk:"path"`
	Strategy types.String `tfsdk:"strategy"`
}

type dedupeProcessorModel struct {
	Fields []types.String `tfsdk:"fields"`
	Mode   types.String   `tfsdk:"mode"`
}

type filterProcessorModel struct {
}

type parseJsonProcessorModel struct {
	Field types.String `tfsdk:"field"`
}

type addFieldsProcessor struct {
	Fields []fieldValue `tfsdk:"field"`
}

type renameFieldsProcessorModel struct {
	Fields []renameFieldItemModel `tfsdk:"field"`
}

type renameFieldItemModel struct {
	Source         types.String `tfsdk:"source"`
	Destination    types.String `tfsdk:"destination"`
	PreserveSource types.Bool   `tfsdk:"preserve_source"`
}

type removeFieldsProcessorModel struct {
	Fields types.List `tfsdk:"fields"`
}

type quotaProcessorModel struct {
	Name                        types.String         `tfsdk:"name"`
	DropEvents                  types.Bool           `tfsdk:"drop_events"`
	Limit                       []quotaLimitModel    `tfsdk:"limit"`
	PartitionFields             []types.String       `tfsdk:"partition_fields"`
	IgnoreWhenMissingPartitions types.Bool           `tfsdk:"ignore_when_missing_partitions"`
	Overrides                   []quotaOverrideModel `tfsdk:"override"`
	OverflowAction              types.String         `tfsdk:"overflow_action"`
	TooManyBucketsAction        types.String         `tfsdk:"too_many_buckets_action"`
}

type quotaLimitModel struct {
	Enforce types.String `tfsdk:"enforce"` // "bytes" or "events"
	Limit   types.Int64  `tfsdk:"limit"`
}

type quotaOverrideModel struct {
	Fields []fieldValue      `tfsdk:"field"`
	Limit  []quotaLimitModel `tfsdk:"limit"`
}

type fieldValue struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type amazonOpenSearchDestinationModel struct {
	BulkIndex      types.String                                `tfsdk:"bulk_index"`
	EndpointUrlKey types.String                                `tfsdk:"endpoint_url_key"`
	Auth           []amazonOpenSearchAuthModel                 `tfsdk:"auth"`
	DataStream     []opensearchDestinationDataStreamModel      `tfsdk:"data_stream"`
	Buffer         []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type amazonOpenSearchAuthModel struct {
	Strategy    types.String `tfsdk:"strategy"`
	AwsRegion   types.String `tfsdk:"aws_region"`
	AssumeRole  types.String `tfsdk:"assume_role"`
	ExternalId  types.String `tfsdk:"external_id"`
	SessionName types.String `tfsdk:"session_name"`
	UsernameKey types.String `tfsdk:"username_key"`
	PasswordKey types.String `tfsdk:"password_key"`
}

type opensearchDestinationModel struct {
	BulkIndex      types.String                                `tfsdk:"bulk_index"`
	EndpointUrlKey types.String                                `tfsdk:"endpoint_url_key"`
	Auth           []opensearchDestinationAuthModel            `tfsdk:"auth"`
	DataStream     []opensearchDestinationDataStreamModel      `tfsdk:"data_stream"`
	Buffer         []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type opensearchDestinationAuthModel struct {
	Strategy    types.String `tfsdk:"strategy"`
	UsernameKey types.String `tfsdk:"username_key"`
	PasswordKey types.String `tfsdk:"password_key"`
}

type opensearchDestinationDataStreamModel struct {
	Dtype     types.String `tfsdk:"dtype"`
	Dataset   types.String `tfsdk:"dataset"`
	Namespace types.String `tfsdk:"namespace"`
}

type sentinelOneDestinationModel struct {
	TokenKey types.String                                `tfsdk:"token_key"`
	Region   types.String                                `tfsdk:"region"`
	Buffer   []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type newRelicDestinationModel struct {
	AccountIdKey  types.String                                `tfsdk:"account_id_key"`
	LicenseKeyKey types.String                                `tfsdk:"license_key_key"`
	Region        types.String                                `tfsdk:"region"`
	Buffer        []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type googleSecopsDestinationModel struct {
	Auth           []gcpAuthModel                              `tfsdk:"auth"`
	CustomerId     types.String                                `tfsdk:"customer_id"`
	Encoding       types.String                                `tfsdk:"encoding"`
	EndpointUrlKey types.String                                `tfsdk:"endpoint_url_key"`
	LogType        types.String                                `tfsdk:"log_type"`
	Buffer         []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type googlePubSubDestinationModel struct {
	Project        types.String                                `tfsdk:"project"`
	Topic          types.String                                `tfsdk:"topic"`
	EndpointUrlKey types.String                                `tfsdk:"endpoint_url_key"`
	Auth           []gcpAuthModel                              `tfsdk:"auth"`
	Encoding       types.String                                `tfsdk:"encoding"`
	Tls            []observability_pipeline.TlsModel           `tfsdk:"tls"`
	Buffer         []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type datadogLogsDestinationModel struct {
	Routes []datadogLogsDestinationRouteModel          `tfsdk:"routes"`
	Buffer []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type datadogLogsDestinationRouteModel struct {
	RouteId   types.String                                `tfsdk:"route_id"`
	Name      types.String                                `tfsdk:"name"`
	Include   types.String                                `tfsdk:"include"`
	Site      types.String                                `tfsdk:"site"`
	ApiKeyKey types.String                                `tfsdk:"api_key_key"`
	Buffer    []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type sampleProcessorModel struct {
	Percentage types.Float64  `tfsdk:"percentage"`
	GroupBy    []types.String `tfsdk:"group_by"`
}

type fluentdSourceModel struct {
	AddressKey types.String                                `tfsdk:"address_key"`
	Tls        []observability_pipeline.MtlsServerTlsModel `tfsdk:"tls"`
}

type fluentBitSourceModel struct {
	AddressKey types.String                                `tfsdk:"address_key"`
	Tls        []observability_pipeline.MtlsServerTlsModel `tfsdk:"tls"`
}

type httpServerSourceModel struct {
	AddressKey   types.String                                                  `tfsdk:"address_key"`
	AuthStrategy types.String                                                  `tfsdk:"auth_strategy"`
	Decoding     types.String                                                  `tfsdk:"decoding"`
	PasswordKey  types.String                                                  `tfsdk:"password_key"`
	UsernameKey  types.String                                                  `tfsdk:"username_key"`
	ValidTokens  []httpServerValidTokenModel                                   `tfsdk:"valid_token"`
	Tls          []observability_pipeline.MtlsServerTlsWithClientIdentityModel `tfsdk:"tls"`
}

type httpServerValidTokenModel struct {
	TokenKey    types.String                           `tfsdk:"token_key"`
	Enabled     types.Bool                             `tfsdk:"enabled"`
	FieldToAdd  []validTokenFieldToAddModel            `tfsdk:"field_to_add"`
	PathToToken []httpServerValidTokenPathToTokenModel `tfsdk:"path_to_token"`
}

type httpServerValidTokenPathToTokenModel struct {
	Location types.String `tfsdk:"location"`
	Header   types.String `tfsdk:"header"`
}

type splunkHecSourceModel struct {
	AddressKey    types.String                                                  `tfsdk:"address_key"`
	StoreHecToken types.Bool                                                    `tfsdk:"store_hec_token"`
	ValidTokens   []splunkHecValidTokenModel                                    `tfsdk:"valid_token"`
	Tls           []observability_pipeline.MtlsServerTlsWithClientIdentityModel `tfsdk:"tls"`
}

type splunkHecValidTokenModel struct {
	TokenKey   types.String                `tfsdk:"token_key"`
	Enabled    types.Bool                  `tfsdk:"enabled"`
	FieldToAdd []validTokenFieldToAddModel `tfsdk:"field_to_add"`
}

type validTokenFieldToAddModel struct {
	Key   types.String `tfsdk:"key"`
	Value types.String `tfsdk:"value"`
}

type generateMetricsProcessorModel struct {
	Metrics []generatedMetricModel `tfsdk:"metric"`
}

type generateMetricsV2ProcessorModel struct {
	EnabledMetricAggregation types.Bool             `tfsdk:"enabled_metric_aggregation"`
	Metrics                  []generatedMetricModel `tfsdk:"metric"`
}

type generatedMetricModel struct {
	Name       types.String           `tfsdk:"name"`
	Include    types.String           `tfsdk:"include"`
	MetricType types.String           `tfsdk:"metric_type"`
	GroupBy    types.List             `tfsdk:"group_by"`
	Value      []generatedMetricValue `tfsdk:"value"`
}

type generatedMetricValue struct {
	Strategy types.String `tfsdk:"strategy"`
	Field    types.String `tfsdk:"field"`
}

type splunkTcpSourceModel struct {
	AddressKey                types.String                                                  `tfsdk:"address_key"`
	MaxConnectionDurationSecs types.Int64                                                   `tfsdk:"max_connection_duration_secs"`
	Tls                       []observability_pipeline.MtlsServerTlsWithClientIdentityModel `tfsdk:"tls"`
}

type gcsDestinationModel struct {
	Bucket       types.String                                     `tfsdk:"bucket"`
	KeyPrefix    types.String                                     `tfsdk:"key_prefix"`
	StorageClass types.String                                     `tfsdk:"storage_class"`
	Acl          types.String                                     `tfsdk:"acl"`
	Auth         []gcpAuthModel                                   `tfsdk:"auth"`
	Metadata     []metadataEntry                                  `tfsdk:"metadata"`
	Buffer       []observability_pipeline.BufferOptionsModel      `tfsdk:"buffer"`
	Compression  []observability_pipeline.ArchiveCompressionModel `tfsdk:"compression"`
}

type metadataEntry struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type sumoLogicDestinationModel struct {
	Encoding             types.String                                `tfsdk:"encoding"`
	EndpointUrlKey       types.String                                `tfsdk:"endpoint_url_key"`
	HeaderHostName       types.String                                `tfsdk:"header_host_name"`
	HeaderSourceName     types.String                                `tfsdk:"header_source_name"`
	HeaderSourceCategory types.String                                `tfsdk:"header_source_category"`
	HeaderCustomFields   []headerCustomFieldModel                    `tfsdk:"header_custom_field"`
	Buffer               []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type headerCustomFieldModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

type rsyslogSourceModel struct {
	AddressKey types.String                                `tfsdk:"address_key"`
	Mode       types.String                                `tfsdk:"mode"`
	Tls        []observability_pipeline.MtlsServerTlsModel `tfsdk:"tls"`
}

type syslogNgSourceModel struct {
	AddressKey types.String                                `tfsdk:"address_key"`
	Mode       types.String                                `tfsdk:"mode"`
	Tls        []observability_pipeline.MtlsServerTlsModel `tfsdk:"tls"`
}

type rsyslogDestinationModel struct {
	EndpointUrlKey types.String                                `tfsdk:"endpoint_url_key"`
	Keepalive      types.Int64                                 `tfsdk:"keepalive"`
	Tls            []observability_pipeline.TlsModel           `tfsdk:"tls"`
	Buffer         []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type syslogNgDestinationModel struct {
	EndpointUrlKey types.String                                `tfsdk:"endpoint_url_key"`
	Keepalive      types.Int64                                 `tfsdk:"keepalive"`
	Tls            []observability_pipeline.ClientTlsModel     `tfsdk:"tls"`
	Buffer         []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type elasticsearchDestinationModel struct {
	ApiVersion          types.String                                `tfsdk:"api_version"`
	BulkIndex           types.String                                `tfsdk:"bulk_index"`
	EndpointUrlKey      types.String                                `tfsdk:"endpoint_url_key"`
	IdKey               types.String                                `tfsdk:"id_key"`
	Pipeline            types.String                                `tfsdk:"pipeline"`
	RequestRetryPartial types.Bool                                  `tfsdk:"request_retry_partial"`
	Auth                []elasticsearchDestinationAuthModel         `tfsdk:"auth"`
	DataStream          []elasticsearchDestinationDataStreamModel   `tfsdk:"data_stream"`
	Compression         []elasticsearchDestinationCompressionModel  `tfsdk:"compression"`
	Tls                 []observability_pipeline.TlsModel           `tfsdk:"tls"`
	Buffer              []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type elasticsearchDestinationAuthModel struct {
	Strategy    types.String `tfsdk:"strategy"`
	UsernameKey types.String `tfsdk:"username_key"`
	PasswordKey types.String `tfsdk:"password_key"`
}

type elasticsearchDestinationDataStreamModel struct {
	Dtype       types.String `tfsdk:"dtype"`
	Dataset     types.String `tfsdk:"dataset"`
	Namespace   types.String `tfsdk:"namespace"`
	AutoRouting types.Bool   `tfsdk:"auto_routing"`
	SyncFields  types.Bool   `tfsdk:"sync_fields"`
}

type elasticsearchDestinationCompressionModel struct {
	Algorithm types.String `tfsdk:"algorithm"`
	Level     types.Int64  `tfsdk:"level"`
}

type azureStorageDestinationModel struct {
	ContainerName       types.String                                     `tfsdk:"container_name"`
	BlobPrefix          types.String                                     `tfsdk:"blob_prefix"`
	ConnectionStringKey types.String                                     `tfsdk:"connection_string_key"`
	Buffer              []observability_pipeline.BufferOptionsModel      `tfsdk:"buffer"`
	Compression         []observability_pipeline.ArchiveCompressionModel `tfsdk:"compression"`
}

type microsoftSentinelDestinationModel struct {
	ClientId        types.String                                `tfsdk:"client_id"`
	TenantId        types.String                                `tfsdk:"tenant_id"`
	DcrImmutableId  types.String                                `tfsdk:"dcr_immutable_id"`
	ClientSecretKey types.String                                `tfsdk:"client_secret_key"`
	DceUriKey       types.String                                `tfsdk:"dce_uri_key"`
	Table           types.String                                `tfsdk:"table"`
	Buffer          []observability_pipeline.BufferOptionsModel `tfsdk:"buffer"`
}

type sensitiveDataScannerProcessorModel struct {
	Rules []sensitiveDataScannerProcessorRule `tfsdk:"rule"`
}

type sensitiveDataScannerProcessorRule struct {
	Name           types.String                                  `tfsdk:"name"`
	Tags           []types.String                                `tfsdk:"tags"`
	KeywordOptions []sensitiveDataScannerProcessorKeywordOptions `tfsdk:"keyword_options"` // it's not a list in the API thus the plural name
	Pattern        []sensitiveDataScannerProcessorPattern        `tfsdk:"pattern"`
	Scope          []sensitiveDataScannerProcessorScope          `tfsdk:"scope"`
	OnMatch        []sensitiveDataScannerProcessorAction         `tfsdk:"on_match"`
}

// Nested structs (extracted per your preference)
type sensitiveDataScannerProcessorKeywordOptions struct {
	Keywords  []types.String `tfsdk:"keywords"`
	Proximity types.Int64    `tfsdk:"proximity"`
}

type sensitiveDataScannerProcessorPattern struct {
	Custom  []sensitiveDataScannerCustomPattern  `tfsdk:"custom"`
	Library []sensitiveDataScannerLibraryPattern `tfsdk:"library"`
}

type sensitiveDataScannerCustomPattern struct {
	Rule        types.String `tfsdk:"rule"`
	Description types.String `tfsdk:"description"`
}

type sensitiveDataScannerLibraryPattern struct {
	Id                     types.String `tfsdk:"id"`
	UseRecommendedKeywords types.Bool   `tfsdk:"use_recommended_keywords"`
	Description            types.String `tfsdk:"description"`
}

type sensitiveDataScannerProcessorScope struct {
	Include []sensitiveDataScannerScopeOptions `tfsdk:"include"`
	Exclude []sensitiveDataScannerScopeOptions `tfsdk:"exclude"`
	All     *bool                              `tfsdk:"all"`
}

type sensitiveDataScannerScopeOptions struct {
	Fields []types.String `tfsdk:"fields"`
}

type sensitiveDataScannerProcessorAction struct {
	Redact        []sensitiveDataScannerRedactAction        `tfsdk:"redact"`
	Hash          []sensitiveDataScannerHashAction          `tfsdk:"hash"`
	PartialRedact []sensitiveDataScannerPartialRedactAction `tfsdk:"partial_redact"`
}

type sensitiveDataScannerRedactAction struct {
	Replace types.String `tfsdk:"replace"`
}

type sensitiveDataScannerHashAction struct {
	// no fields; schema allows empty options
}

type sensitiveDataScannerPartialRedactAction struct {
	Characters types.Int64  `tfsdk:"characters"`
	Direction  types.String `tfsdk:"direction"` // "first" | "last"
}

type sumoLogicSourceModel struct {
	AddressKey types.String `tfsdk:"address_key"`
}

type addHostnameProcessorModel struct {
	// No additional fields beyond common processor fields
}

type parseXMLProcessorModel struct {
	Field            types.String `tfsdk:"field"`
	IncludeAttr      types.Bool   `tfsdk:"include_attr"`
	AlwaysUseTextKey types.Bool   `tfsdk:"always_use_text_key"`
	ParseNumber      types.Bool   `tfsdk:"parse_number"`
	ParseBool        types.Bool   `tfsdk:"parse_bool"`
	ParseNull        types.Bool   `tfsdk:"parse_null"`
	AttrPrefix       types.String `tfsdk:"attr_prefix"`
	TextKey          types.String `tfsdk:"text_key"`
}

type splitArrayProcessorModel struct {
	Arrays []splitArrayConfigModel `tfsdk:"array"`
}

type splitArrayConfigModel struct {
	Include types.String `tfsdk:"include"`
	Field   types.String `tfsdk:"field"`
}

type amazonDataFirehoseSourceModel struct {
	AddressKey types.String                          `tfsdk:"address_key"`
	Auth       []observability_pipeline.AwsAuthModel `tfsdk:"auth"`
	Tls        []observability_pipeline.TlsModel     `tfsdk:"tls"`
}

type httpClientSourceModel struct {
	Decoding       types.String                            `tfsdk:"decoding"`
	EndpointUrlKey types.String                            `tfsdk:"endpoint_url_key"`
	ScrapeInterval types.Int64                             `tfsdk:"scrape_interval_secs"`
	ScrapeTimeout  types.Int64                             `tfsdk:"scrape_timeout_secs"`
	AuthStrategy   types.String                            `tfsdk:"auth_strategy"`
	TokenKey       types.String                            `tfsdk:"token_key"`
	PasswordKey    types.String                            `tfsdk:"password_key"`
	UsernameKey    types.String                            `tfsdk:"username_key"`
	CustomKey      types.String                            `tfsdk:"custom_key"`
	Tls            []observability_pipeline.ClientTlsModel `tfsdk:"tls"`
}

type googlePubSubSourceModel struct {
	Project      types.String                      `tfsdk:"project"`
	Subscription types.String                      `tfsdk:"subscription"`
	Decoding     types.String                      `tfsdk:"decoding"`
	Auth         []gcpAuthModel                    `tfsdk:"auth"`
	Tls          []observability_pipeline.TlsModel `tfsdk:"tls"`
}

type gcpAuthModel struct {
	CredentialsFile types.String `tfsdk:"credentials_file"`
}

func NewObservabilitPipelineResource() resource.Resource {
	return &observabilityPipelineResource{}
}

func (r *observabilityPipelineResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	providerData, _ := request.ProviderData.(*FrameworkProvider)
	r.Api = providerData.DatadogApiInstances.GetObsPipelinesV2()
	r.Auth = providerData.Auth
}

func (r *observabilityPipelineResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = "observability_pipeline"
}

func (r *observabilityPipelineResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Provides a Datadog Observability Pipeline resource. Observability Pipelines allows you to collect and process logs within your own infrastructure, and then route them to downstream integrations. \n\n" +
			"Datadog recommends using the `-parallelism=1` option to apply this resource.",
		Attributes: map[string]schema.Attribute{
			"id": utils.ResourceIDAttribute(),
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The pipeline name.",
			},
		},
		Blocks: map[string]schema.Block{
			"config": schema.ListNestedBlock{
				Description: "Configuration for the pipeline.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"ui_metadata": schema.StringAttribute{
							Optional:      true,
							Computed:      true,
							Description:   "Optional base64-encoded metadata used for UI rendering. Treat this value as opaque and do not edit it manually. Metadata returned by the API is preserved in state and sent unchanged during subsequent updates when this attribute is not configured.",
							PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
						},
						"pipeline_type": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Description: "The type of data being ingested. Defaults to `logs` if not specified.",
							Validators: []validator.String{
								stringvalidator.OneOf("logs", "metrics", "traces"),
							},
						},
						"use_legacy_search_syntax": schema.BoolAttribute{
							Optional: true,
							Computed: true,
							Description: "Set to `true` to continue using the legacy search syntax while migrating filter queries. " +
								"After migrating all queries to the new syntax, set to `false`. " +
								"The legacy syntax is deprecated and will eventually be removed. " +
								"Requires Observability Pipelines Worker 2.11 or later. " +
								"Only applies to `logs` pipelines. This field is ignored for `metrics` pipelines. " +
								"See https://docs.datadoghq.com/observability_pipelines/guide/upgrade_your_filter_queries_to_the_new_search_syntax/ for more information.",
						},
					},
					Blocks: map[string]schema.Block{
						"anomaly_detection": schema.ListNestedBlock{
							Description: "Anomaly detection settings for the pipeline. " +
								"Only applies to `logs` pipelines.",
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									"enabled": schema.BoolAttribute{
										Required:    true,
										Description: "Whether anomaly detection is enabled for the pipeline.",
									},
								},
							},
							Validators: []validator.List{
								listvalidator.SizeAtMost(1),
							},
						},
						"source": schema.ListNestedBlock{
							Description: "List of sources.",
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									"id": schema.StringAttribute{
										Required:    true,
										Description: "The unique identifier for this source.",
									},
								},
								Blocks: map[string]schema.Block{
									"datadog_agent": schema.ListNestedBlock{
										Description: "The `datadog_agent` source collects logs from the Datadog Agent.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address for the Datadog Agent source.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.TlsSchema(),
											},
										},
									},
									"kafka": schema.ListNestedBlock{
										Description: "The `kafka` source ingests data from Apache Kafka topics.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"bootstrap_servers_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Kafka bootstrap servers connection string.",
												},
												"group_id": schema.StringAttribute{
													Required:    true,
													Description: "The Kafka consumer group ID.",
												},
												"topics": schema.ListAttribute{
													Required:    true,
													Description: "A list of Kafka topic names to subscribe to. The source ingests messages from each topic specified.",
													ElementType: types.StringType,
													Validators: []validator.List{
														listvalidator.SizeAtLeast(1),
													},
												},
											},
											Blocks: map[string]schema.Block{
												"librdkafka_option": schema.ListNestedBlock{
													Description: "Advanced librdkafka client configuration options.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"name": schema.StringAttribute{
																Required:    true,
																Description: "The name of the librdkafka option.",
															},
															"value": schema.StringAttribute{
																Required:    true,
																Description: "The value of the librdkafka option.",
															},
														},
													},
												},
												"sasl": schema.ListNestedBlock{
													Description: "SASL authentication settings.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"mechanism": schema.StringAttribute{
																Required:    true,
																Description: "SASL mechanism to use (e.g., PLAIN, SCRAM-SHA-256, SCRAM-SHA-512).",
																Validators: []validator.String{
																	stringvalidator.OneOf("PLAIN", "SCRAM-SHA-256", "SCRAM-SHA-512"),
																},
															},
															"username_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the SASL username.",
															},
															"password_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the SASL password.",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
												},
												"tls": observability_pipeline.TlsSchema(),
											},
										},
									},
									"fluentd": schema.ListNestedBlock{
										Description: "The `fluentd` source ingests logs from a Fluentd-compatible service.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsSchema(),
											},
										},
									},
									"fluent_bit": schema.ListNestedBlock{
										Description: "The `fluent_bit` source ingests logs from Fluent Bit.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsSchema(),
											},
										},
									},
									"http_server": schema.ListNestedBlock{
										Description: "The `http_server` source collects logs over HTTP POST from external services.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
												"auth_strategy": schema.StringAttribute{
													Required:    true,
													Description: "HTTP authentication method.",
													Validators: []validator.String{
														stringvalidator.OneOf("none", "plain"),
													},
												},
												"decoding": decodingSchema(),
												"password_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the password.",
												},
												"username_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the username.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsWithClientIdentitySchema(),
												"valid_token": schema.ListNestedBlock{
													Description: "A token accepted for authenticating incoming HTTP requests. Cannot be combined with the `plain` auth strategy.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1000),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"token_key": schema.StringAttribute{
																Required:    true,
																Description: "Name of the environment variable or secret that holds the expected token value.",
															},
															"enabled": schema.BoolAttribute{
																Optional:    true,
																Computed:    true,
																Description: "Whether this token is currently accepted. Defaults to `true`.",
															},
														},
														Blocks: map[string]schema.Block{
															"field_to_add":  validTokenFieldToAddSchema(),
															"path_to_token": httpServerValidTokenPathToTokenSchema(),
														},
													},
												},
											},
										},
									},
									"amazon_s3": schema.ListNestedBlock{
										Description: "The `amazon_s3` source ingests logs from an Amazon S3 bucket. It supports AWS authentication, TLS encryption, and configurable compression.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"region": schema.StringAttribute{
													Required:    true,
													Description: "AWS region where the S3 bucket resides.",
												},
												"compression": schema.StringAttribute{
													Optional:    true,
													Description: "Compression format for objects retrieved from the S3 bucket. Use `auto` to detect compression from the object's Content-Encoding header or file extension.",
													Validators: []validator.String{
														stringvalidator.OneOf("auto", "none", "gzip", "zstd"),
													},
												},
												"url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the S3 bucket URL.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": observability_pipeline.AwsAuthSchema(),
												"tls":  observability_pipeline.TlsSchema(),
											},
										},
									},
									"splunk_hec": schema.ListNestedBlock{
										Description: "The `splunk_hec` source implements the Splunk HTTP Event Collector (HEC) API.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address for the HEC API.",
												},
												"store_hec_token": schema.BoolAttribute{
													Optional:    true,
													Description: "When `true`, the Splunk HEC token from the incoming request is stored in the event, allowing downstream components to forward it to other Splunk HEC destinations.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsWithClientIdentitySchema(),
												"valid_token": schema.ListNestedBlock{
													Description: "A HEC token accepted for authenticating incoming Splunk HEC requests.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1000),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"token_key": schema.StringAttribute{
																Required:    true,
																Description: "Name of the environment variable or secret that holds the expected HEC token value.",
															},
															"enabled": schema.BoolAttribute{
																Optional:    true,
																Computed:    true,
																Description: "Whether this token is currently accepted. Defaults to `true`.",
															},
														},
														Blocks: map[string]schema.Block{
															"field_to_add": validTokenFieldToAddSchema(),
														},
													},
												},
											},
										},
									},
									"splunk_tcp": schema.ListNestedBlock{
										Description: "The `splunk_tcp` source receives logs from a Splunk Universal Forwarder over TCP. TLS is supported for secure transmission.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address for the Splunk TCP receiver.",
												},
												"max_connection_duration_secs": schema.Int64Attribute{
													Optional:    true,
													Description: "Maximum duration, in seconds, that a connection can remain open before it is closed. When unset, connections can remain open indefinitely.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsWithClientIdentitySchema(),
											},
										},
									},
									"rsyslog": schema.ListNestedBlock{
										Description: "The `rsyslog` source listens for logs over TCP or UDP from an `rsyslog` server using the syslog protocol.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
												"mode": schema.StringAttribute{
													Optional:    true,
													Description: "Protocol used by the syslog source to receive messages.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsSchema(),
											},
										},
									},
									"syslog_ng": schema.ListNestedBlock{
										Description: "The `syslog_ng` source listens for logs over TCP or UDP from a `syslog-ng` server using the syslog protocol.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
												"mode": schema.StringAttribute{
													Optional:    true,
													Description: "Protocol used by the syslog source to receive messages.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsSchema(),
											},
										},
									},
									"sumo_logic": schema.ListNestedBlock{
										Description: "The `sumo_logic` source receives logs from Sumo Logic collectors.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
											},
										},
									},
									"amazon_data_firehose": schema.ListNestedBlock{
										Description: "The `amazon_data_firehose` source ingests logs from AWS Data Firehose.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": observability_pipeline.AwsAuthSchema(),
												"tls":  observability_pipeline.TlsSchema(),
											},
										},
									},
									"http_client": schema.ListNestedBlock{
										Description: "The `http_client` source scrapes logs from HTTP endpoints at regular intervals.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"decoding": schema.StringAttribute{
													Required:    true,
													Description: "The decoding format used to interpret incoming logs.",
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the HTTP endpoint URL.",
												},
												"scrape_interval_secs": schema.Int64Attribute{
													Optional:    true,
													Description: "The interval (in seconds) between HTTP scrape requests.",
												},
												"scrape_timeout_secs": schema.Int64Attribute{
													Optional:    true,
													Description: "The timeout (in seconds) for each scrape request.",
												},
												"auth_strategy": schema.StringAttribute{
													Optional:    true,
													Description: "Optional authentication strategy for HTTP requests.",
													Validators: []validator.String{
														stringvalidator.OneOf("none", "basic", "bearer", "custom"),
													},
												},
												"token_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the authentication token.",
												},
												"password_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the password.",
												},
												"username_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the username.",
												},
												"custom_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds a custom header value (used with custom auth strategies).",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.ClientTlsSchema(),
											},
										},
									},
									"google_pubsub": schema.ListNestedBlock{
										Description: "The `google_pubsub` source ingests logs from a Google Cloud Pub/Sub subscription.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"project": schema.StringAttribute{
													Required:    true,
													Description: "The Google Cloud project ID that owns the Pub/Sub subscription.",
												},
												"subscription": schema.StringAttribute{
													Required:    true,
													Description: "The Pub/Sub subscription name from which messages are consumed.",
												},
												"decoding": schema.StringAttribute{
													Required:    true,
													Description: "The decoding format used to interpret incoming logs.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": gcpAuthSchema(),
												"tls":  observability_pipeline.TlsSchema(),
											},
										},
									},
									"logstash": schema.ListNestedBlock{
										Description: "The `logstash` source ingests logs from a Logstash forwarder.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"address_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the listen address.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls": observability_pipeline.MtlsServerTlsSchema(),
											},
										},
									},
									"socket":                  observability_pipeline.SocketSourceSchema(),
									"opentelemetry":           observability_pipeline.OpentelemetrySourceSchema(),
									"websocket":               observability_pipeline.WebsocketSourceSchema(),
									"prometheus_remote_write": observability_pipeline.PrometheusRemoteWriteSourceSchema(),
									"crowdstrike_fdr":         observability_pipeline.CrowdStrikeFdrSourceSchema(),
									"database":                observability_pipeline.DatabaseSourceSchema(),
								},
							},
						},
						"processor_group": schema.ListNestedBlock{
							Description: "A processor group containing common configuration and nested processors.",
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									"id": schema.StringAttribute{
										Required:    true,
										Description: "The unique ID of the processor group.",
									},
									"enabled": schema.BoolAttribute{
										Required:    true,
										Description: "Whether this processor group is enabled.",
									},
									"include": schema.StringAttribute{
										Required:    true,
										Description: "A Datadog search query used to determine which logs this processor group targets.",
									},
									"inputs": schema.ListAttribute{
										Required:    true,
										ElementType: types.StringType,
										Description: "A list of component IDs whose output is used as the input for this processor group.",
									},
									"display_name": schema.StringAttribute{
										Optional:    true,
										Description: "A human-friendly name of the processor group.",
									},
								},
								Blocks: map[string]schema.Block{
									"processor": schema.ListNestedBlock{
										Description: "The processor contained in this group.",
										NestedObject: schema.NestedBlockObject{
											Validators: []validator.Object{
												observability_pipeline.ExactlyOneProcessorValidator{},
											},
											Attributes: map[string]schema.Attribute{
												"id": schema.StringAttribute{
													Required:    true,
													Description: "The unique identifier for this processor.",
												},
												"enabled": schema.BoolAttribute{
													Required:    true,
													Description: "Whether this processor is enabled.",
												},
												"include": schema.StringAttribute{
													Required:    true,
													Description: "A Datadog search query used to determine which logs this processor targets.",
												},
												"display_name": schema.StringAttribute{
													Optional:    true,
													Description: "A human-friendly name for this processor.",
												},
											},
											Blocks: map[string]schema.Block{
												"filter": schema.ListNestedBlock{
													Description: "The `filter` processor allows conditional processing of logs based on a Datadog search query. Logs that match the `include` query are passed through; others are discarded.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
													},
												},
												"parse_json": schema.ListNestedBlock{
													Description: "The `parse_json` processor extracts JSON from a specified field and flattens it into the event. This is useful when logs contain embedded JSON as a string.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"field": schema.StringAttribute{
																Required:    true,
																Description: "The field to parse.",
															},
														},
													},
												},
												"parse_xml": schema.ListNestedBlock{
													Description: "The `parse_xml` processor parses XML from a specified field and extracts it into the event.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"field": schema.StringAttribute{
																Required:    true,
																Description: "The path to the log field on which you want to parse XML.",
															},
															"include_attr": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to include XML attributes in the parsed output.",
															},
															"always_use_text_key": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to always store text inside an object using the text key even when no attributes exist.",
															},
															"parse_number": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to parse numeric values from strings.",
															},
															"parse_bool": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to parse boolean values from strings.",
															},
															"parse_null": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to parse null values.",
															},
															"attr_prefix": schema.StringAttribute{
																Optional:    true,
																Description: "The prefix to use for XML attributes in the parsed output. If the field is left empty, the original attribute key is used.",
															},
															"text_key": schema.StringAttribute{
																Optional:    true,
																Description: "The key name to use for the text node when XML attributes are appended.",
															},
														},
													},
												},
												"add_fields": schema.ListNestedBlock{
													Description: "The `add_fields` processor adds static key-value fields to logs.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
														Blocks: map[string]schema.Block{
															"field": schema.ListNestedBlock{
																Validators: []validator.List{
																	listvalidator.IsRequired(),
																},
																Description: "A list of static fields (key-value pairs) that is added to each log event processed by this component.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"name": schema.StringAttribute{
																			Required:    true,
																			Description: "The field name to add.",
																		},
																		"value": schema.StringAttribute{
																			Required:    true,
																			Description: "The value to assign to the field.",
																		},
																	},
																},
															},
														},
													},
												},
												"add_hostname": schema.ListNestedBlock{
													Description: "The `add_hostname` processor adds the hostname to log events.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
													},
												},
												"rename_fields": schema.ListNestedBlock{
													Description: "The `rename_fields` processor changes field names.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
														Blocks: map[string]schema.Block{
															"field": schema.ListNestedBlock{
																Validators: []validator.List{
																	// this is the only way to make the list of fields required in Terraform
																	listvalidator.IsRequired(),
																},
																Description: "List of fields to rename.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"source": schema.StringAttribute{
																			Required:    true,
																			Description: "Source field to rename.",
																		},
																		"destination": schema.StringAttribute{
																			Required:    true,
																			Description: "Destination field name.",
																		},
																		"preserve_source": schema.BoolAttribute{
																			Required:    true,
																			Description: "Whether to keep the original field.",
																		},
																	},
																},
															},
														},
													},
												},
												"remove_fields": schema.ListNestedBlock{
													Description: "The `remove_fields` processor deletes specified fields from logs.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"fields": schema.ListAttribute{
																Required:    true,
																Description: "List of fields to remove from the events.",
																ElementType: types.StringType,
																Validators: []validator.List{
																	listvalidator.SizeAtLeast(1),
																},
															},
														},
													},
												},
												"quota": schema.ListNestedBlock{
													Description: "The `quota` processor measures logging traffic for logs that match a specified filter. When the configured daily quota is met, the processor can drop or alert.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"name": schema.StringAttribute{
																Required:    true,
																Description: "The name of the quota.",
															},
															"drop_events": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to drop events exceeding the limit.",
															},
															"ignore_when_missing_partitions": schema.BoolAttribute{
																Optional:    true,
																Description: "Whether to ignore when partition fields are missing.",
															},
															"partition_fields": schema.ListAttribute{
																Optional:    true,
																ElementType: types.StringType,
																Description: "List of partition fields.",
															},
															"overflow_action": schema.StringAttribute{
																Optional:    true,
																Description: "The action to take when the quota is exceeded: `drop`, `no_action`, or `overflow_routing`. When `overflow_routing` is used, there must be a destination whose `inputs` reference this processor with the `<processor-id>.overflow_events` suffix to route the overflowing events. Only the following destination types support overflow inputs: `amazon_s3_generic`, `amazon_s3`, `google_cloud_storage`, and `azure_storage`.",
															},
															"too_many_buckets_action": schema.StringAttribute{
																Optional:    true,
																Description: "The action to take when the max number of buckets is exceeded: `drop`, `no_action`, or `overflow_routing`.",
															},
														},
														Blocks: map[string]schema.Block{
															"limit": schema.ListNestedBlock{
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"enforce": schema.StringAttribute{
																			Required:    true,
																			Description: "Whether to enforce by 'bytes' or 'events'.",
																			Validators: []validator.String{
																				stringvalidator.OneOf("bytes", "events"),
																			},
																		},
																		"limit": schema.Int64Attribute{
																			Required:    true,
																			Description: "The daily quota limit.",
																		},
																	},
																},
																Validators: []validator.List{
																	listvalidator.IsRequired(),
																	listvalidator.SizeAtMost(1),
																},
															},
															"override": schema.ListNestedBlock{
																Description: "The overrides for field-specific quotas.",
																NestedObject: schema.NestedBlockObject{
																	Blocks: map[string]schema.Block{
																		"limit": schema.ListNestedBlock{
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"enforce": schema.StringAttribute{
																						Required:    true,
																						Description: "Whether to enforce by 'bytes' or 'events'.",
																						Validators: []validator.String{
																							stringvalidator.OneOf("bytes", "events"),
																						},
																					},
																					"limit": schema.Int64Attribute{
																						Required:    true,
																						Description: "The daily quota limit.",
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
																			},
																		},
																		"field": schema.ListNestedBlock{
																			Description: "Fields that trigger this override.",
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"name": schema.StringAttribute{
																						Description: "The field name.",
																						Required:    true,
																					},
																					"value": schema.StringAttribute{
																						Description: "The field value.",
																						Required:    true,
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
												"sensitive_data_scanner": schema.ListNestedBlock{
													Description: "The `sensitive_data_scanner` processor detects and optionally redacts sensitive data in log events.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
														Blocks: map[string]schema.Block{
															"rule": schema.ListNestedBlock{
																Description: "A list of rules for identifying and acting on sensitive data patterns.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"name": schema.StringAttribute{
																			Required:    true,
																			Description: "A name identifying the rule.",
																		},
																		"tags": schema.ListAttribute{
																			Optional:    true,
																			ElementType: types.StringType,
																			Description: "Tags assigned to this rule for filtering and classification.",
																		},
																	},
																	Blocks: map[string]schema.Block{
																		"keyword_options": schema.ListNestedBlock{
																			Description: "Keyword-based proximity matching for sensitive data.",
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"keywords": schema.ListAttribute{
																						Optional:    true,
																						ElementType: types.StringType,
																						Description: "A list of keywords to match near the sensitive pattern.",
																					},
																					"proximity": schema.Int64Attribute{
																						Optional:    true,
																						Description: "Maximum number of tokens between a keyword and a sensitive value match.",
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.SizeAtMost(1),
																			},
																		},
																		"pattern": schema.ListNestedBlock{
																			Description: "Pattern detection configuration for identifying sensitive data using either a custom regex or a library reference.",
																			NestedObject: schema.NestedBlockObject{
																				Blocks: map[string]schema.Block{
																					"custom": schema.ListNestedBlock{
																						Description: "Pattern detection using a custom regular expression. Exactly one of `custom` or `library` must be specified.",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"rule": schema.StringAttribute{
																									Optional:    true,
																									Description: "A regular expression used to detect sensitive values. Must be a valid regex.",
																								},
																								"description": schema.StringAttribute{
																									Optional:    true,
																									Description: "Human-readable description providing context about a sensitive data scanner rule.",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																							listvalidator.ExactlyOneOf(frameworkPath.MatchRelative().AtParent().AtName("library")),
																						},
																					},
																					"library": schema.ListNestedBlock{
																						Description:         "Pattern detection using a predefined pattern from the sensitive data scanner pattern library.",
																						MarkdownDescription: "Pattern detection using a predefined pattern from the Sensitive Data Scanner library. For Terraform setup (standard pattern data source and library rules), see the [Sensitive Data Scanner processor documentation](https://docs.datadoghq.com/observability_pipelines/processors/sensitive_data_scanner/?tab=libraryrules#set-up-the-processor-using-terraform).",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"id": schema.StringAttribute{
																									Optional:    true,
																									Description: "Identifier for a predefined pattern from the sensitive data scanner pattern library.",
																								},
																								"use_recommended_keywords": schema.BoolAttribute{
																									Optional:    true,
																									Description: "Whether to augment the pattern with recommended keywords (optional).",
																								},
																								"description": schema.StringAttribute{
																									Optional:    true,
																									Description: "Human-readable description providing context about a sensitive data scanner rule.",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																						},
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
																			},
																		},
																		"scope": schema.ListNestedBlock{
																			Description: "Field-level targeting options that determine where the scanner should operate.",
																			NestedObject: schema.NestedBlockObject{
																				Blocks: map[string]schema.Block{
																					"include": schema.ListNestedBlock{
																						Description: "Explicitly include these fields for scanning. Exactly one of `include`, `exclude`, or `all` must be specified.",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"fields": schema.ListAttribute{
																									Optional:    true,
																									ElementType: types.StringType,
																									Description: "The fields to include in scanning.",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																							listvalidator.ExactlyOneOf(
																								frameworkPath.MatchRelative().AtParent().AtName("exclude"),
																								frameworkPath.MatchRelative().AtParent().AtName("all"),
																							),
																						},
																					},
																					"exclude": schema.ListNestedBlock{
																						Description: "Explicitly exclude these fields from scanning.",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"fields": schema.ListAttribute{
																									Optional:    true,
																									ElementType: types.StringType,
																									Description: "The fields to exclude from scanning.",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																						},
																					},
																				},
																				Attributes: map[string]schema.Attribute{
																					"all": schema.BoolAttribute{
																						Optional:    true,
																						Description: "Scan all fields.",
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
																			},
																		},
																		"on_match": schema.ListNestedBlock{
																			Description: "The action to take when a sensitive value is found.",
																			NestedObject: schema.NestedBlockObject{
																				Blocks: map[string]schema.Block{
																					"redact": schema.ListNestedBlock{
																						Description: "Redacts the matched value. Exactly one of `redact`, `hash`, or `partial_redact` must be specified.",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"replace": schema.StringAttribute{
																									Optional:    true,
																									Description: "Replacement string for redacted values (e.g., `***`).",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																							listvalidator.ExactlyOneOf(
																								frameworkPath.MatchRelative().AtParent().AtName("hash"),
																								frameworkPath.MatchRelative().AtParent().AtName("partial_redact"),
																							),
																						},
																					},
																					"hash": schema.ListNestedBlock{
																						Description: "Hashes the matched value.",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{}, // empty options
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																						},
																					},
																					"partial_redact": schema.ListNestedBlock{
																						Description: "Redacts part of the matched value (e.g., keep last 4 characters).",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"characters": schema.Int64Attribute{
																									Optional:    true,
																									Description: "Number of characters to keep.",
																								},
																								"direction": schema.StringAttribute{
																									Optional:    true,
																									Description: "Direction from which to keep characters: `first` or `last`.",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																						},
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
																			},
																		},
																	},
																},
															},
														},
													},
												},
												"generate_datadog_metrics": schema.ListNestedBlock{
													Description:        "The `generate_datadog_metrics` processor creates custom metrics from logs. Metrics can be counters, gauges, or distributions and optionally grouped by log fields.\n\n**Deprecated:** This processor is deprecated, you should now use the `generate_metrics` processor.",
													DeprecationMessage: "This processor is deprecated, use `generate_metrics` instead.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Blocks: map[string]schema.Block{
															"metric": schema.ListNestedBlock{
																Description: "Configuration for generating individual metrics.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"name": schema.StringAttribute{
																			Required:    true,
																			Description: "Name of the custom metric to be created.",
																		},
																		"include": schema.StringAttribute{
																			Required:    true,
																			Description: "Datadog filter query to match logs for metric generation.",
																		},
																		"metric_type": schema.StringAttribute{
																			Required:    true,
																			Description: "Type of metric to create.",
																		},
																		"group_by": schema.ListAttribute{
																			Optional:    true,
																			ElementType: types.StringType,
																			Description: "Optional fields used to group the metric series.",
																		},
																	},
																	Blocks: map[string]schema.Block{
																		"value": schema.ListNestedBlock{
																			Description: "Specifies how the value of the generated metric is computed.",
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"strategy": schema.StringAttribute{
																						Required:    true,
																						Description: "Metric value strategy: `increment_by_one` or `increment_by_field`.",
																					},
																					"field": schema.StringAttribute{
																						Optional:    true,
																						Description: "Name of the log field containing the numeric value to increment the metric by (used only for `increment_by_field`).",
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
																			},
																		},
																	},
																},
															},
														},
													},
												},
												"parse_grok": observability_pipeline.ParseGrokProcessorSchema(),
												"sample": schema.ListNestedBlock{
													Description: "The `sample` processor allows probabilistic sampling of logs at a fixed rate.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"percentage": schema.Float64Attribute{
																Required:    true,
																Description: "The percentage of logs to sample.",
															},
															"group_by": schema.ListAttribute{
																Optional:    true,
																ElementType: types.StringType,
																Description: "Optional list of fields to group events by. Each group is sampled independently.",
															},
														},
													},
												},
												"dedupe": schema.ListNestedBlock{
													Description: "The `dedupe` processor removes duplicate fields in log events.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"fields": schema.ListAttribute{
																Required:    true,
																ElementType: types.StringType,
																Description: "A list of log field paths to check for duplicates.",
																Validators: []validator.List{
																	listvalidator.SizeAtLeast(1),
																},
															},
															"mode": schema.StringAttribute{
																Required:    true,
																Description: "The deduplication mode to apply to the fields.",
															},
														},
													},
												},
												"reduce": schema.ListNestedBlock{
													Description: "The `reduce` processor aggregates and merges logs based on matching keys and merge strategies.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"group_by": schema.ListAttribute{
																Required:    true,
																ElementType: types.StringType,
																Description: "A list of fields used to group log events for merging.",
															},
														},
														Blocks: map[string]schema.Block{
															"merge_strategy": schema.ListNestedBlock{
																Description: "List of merge strategies defining how values from grouped events should be combined.",
																Validators: []validator.List{
																	listvalidator.IsRequired(),
																	listvalidator.SizeAtLeast(1),
																},
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"path": schema.StringAttribute{
																			Required:    true,
																			Description: "The field path in the log event.",
																		},
																		"strategy": schema.StringAttribute{
																			Required:    true,
																			Description: "The merge strategy to apply.",
																		},
																	},
																},
															},
														},
													},
												},
												"split_array": schema.ListNestedBlock{
													Description: "The `split_array` processor splits array fields into separate events based on configured rules.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
														Blocks: map[string]schema.Block{
															"array": schema.ListNestedBlock{
																Description: "A list of array split configurations.",
																Validators: []validator.List{
																	listvalidator.IsRequired(),
																	listvalidator.SizeAtMost(15),
																},
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"include": schema.StringAttribute{
																			Required:    true,
																			Description: "A Datadog search query used to determine which logs this array split operation targets.",
																		},
																		"field": schema.StringAttribute{
																			Required:    true,
																			Description: "The path to the array field to split.",
																		},
																	},
																},
															},
														},
													},
												},
												"throttle": schema.ListNestedBlock{
													Description: "The `throttle` processor limits the number of events that pass through over a given time window.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"threshold": schema.Int64Attribute{
																Required:    true,
																Description: "The number of events to allow before throttling is applied.",
															},
															"window": schema.Float64Attribute{
																Required:    true,
																Description: "The time window in seconds over which the threshold applies.",
															},
															"group_by": schema.ListAttribute{
																Optional:    true,
																ElementType: types.StringType,
																Description: "Optional list of fields used to group events before applying throttling.",
															},
														},
													},
												},
												"add_env_vars": schema.ListNestedBlock{
													Description: "The `add_env_vars` processor adds environment variable values to log events.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
														Blocks: map[string]schema.Block{
															"variable": schema.ListNestedBlock{
																Description: "A list of environment variable mappings to apply to log fields.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"field": schema.StringAttribute{
																			Required:    true,
																			Description: "The target field in the log event.",
																		},
																		"name": schema.StringAttribute{
																			Required:    true,
																			Description: "The name of the environment variable to read.",
																		},
																	},
																},
															},
														},
													},
												},
												"enrichment_table": schema.ListNestedBlock{
													Description: "The `enrichment_table` processor enriches logs using a static CSV file or GeoIP database.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"target": schema.StringAttribute{
																Required:    true,
																Description: "Path where enrichment results should be stored in the log.",
															},
														},
														Blocks: map[string]schema.Block{
															"file": schema.ListNestedBlock{
																Description: "Defines a static enrichment table loaded from a CSV file.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"path": schema.StringAttribute{
																			Optional:    true,
																			Description: "Path to the CSV file.",
																		},
																	},
																	Blocks: map[string]schema.Block{
																		"encoding": schema.ListNestedBlock{
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"type": schema.StringAttribute{
																						Required:    true,
																						Description: "File encoding format.",
																					},
																					"delimiter": schema.StringAttribute{
																						Required:    true,
																						Description: "The `encoding` `delimiter`.",
																					},
																					"includes_headers": schema.BoolAttribute{
																						Optional:    true,
																						Description: "The `encoding` `includes_headers`.",
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
																			},
																		},
																		"key": schema.ListNestedBlock{
																			Description: "Key fields used to look up enrichment values.",
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"column": schema.StringAttribute{
																						Optional:    true,
																						Description: "The `items` `column`.",
																					},
																					"comparison": schema.StringAttribute{
																						Optional:    true,
																						Description: "The comparison method (e.g. equals).",
																					},
																				},
																				Blocks: map[string]schema.Block{
																					"field": schema.ListNestedBlock{
																						Description: "Specifies the source of the key value for enrichment table lookups. Set exactly one of `string_path`, `event`, `vrl`, or `secret`.",
																						NestedObject: schema.NestedBlockObject{
																							Attributes: map[string]schema.Attribute{
																								"string_path": schema.StringAttribute{
																									Optional:    true,
																									Description: "A plain field path in the log event (for example, `log.user.id`).",
																								},
																								"event": schema.StringAttribute{
																									Optional:    true,
																									Description: "The path to the field in the log event to use as the lookup key.",
																								},
																								"vrl": schema.StringAttribute{
																									Optional:    true,
																									Description: "A VRL expression that returns the value to use as the lookup key.",
																								},
																								"secret": schema.StringAttribute{
																									Optional:    true,
																									Description: "The name of the secret containing the lookup key value.",
																								},
																							},
																						},
																						Validators: []validator.List{
																							listvalidator.SizeAtMost(1),
																						},
																					},
																				},
																			},
																		},
																	},
																},
																Validators: []validator.List{
																	listvalidator.SizeAtMost(1),
																},
															},
															"geoip": schema.ListNestedBlock{
																Description: "Uses a GeoIP database to enrich logs based on an IP field.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"key_field": schema.StringAttribute{
																			Optional:    true,
																			Description: "Path to the IP field in the log.",
																		},
																		"locale": schema.StringAttribute{
																			Optional:    true,
																			Description: "Locale used to resolve geographical names.",
																		},
																		"path": schema.StringAttribute{
																			Optional:    true,
																			Description: "Path to the GeoIP database file.",
																		},
																	},
																},
																Validators: []validator.List{
																	listvalidator.SizeAtMost(1),
																},
															},
															"reference_table": schema.ListNestedBlock{
																Description: "Uses a Datadog reference table to enrich logs.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"app_key_key": schema.StringAttribute{
																			Optional:    true,
																			Description: "Name of the environment variable or secret that holds the Datadog application key for the reference table.",
																		},
																		"key_field": schema.StringAttribute{
																			Required:    true,
																			Description: "Path to the field in the log event to match against the reference table.",
																		},
																		"table_id": schema.StringAttribute{
																			Required:    true,
																			Description: "The unique identifier of the reference table.",
																		},
																		"columns": schema.ListAttribute{
																			Optional:    true,
																			ElementType: types.StringType,
																			Description: "List of column names to include from the reference table. If not provided, all columns are included.",
																		},
																	},
																},
																Validators: []validator.List{
																	listvalidator.SizeAtMost(1),
																},
															},
														},
													},
												},
												"ocsf_mapper":             observability_pipeline.OcsfMapperProcessorSchema(),
												"datadog_tags":            observability_pipeline.DatadogTagsProcessorSchema(),
												"custom_processor":        observability_pipeline.CustomProcessorSchema(),
												"add_metric_tags":         observability_pipeline.AddMetricTagsProcessorSchema(),
												"aggregate":               observability_pipeline.AggregateProcessorSchema(),
												"rename_metric_tags":      observability_pipeline.RenameMetricTagsProcessorSchema(),
												"tag_cardinality_limit":   observability_pipeline.TagCardinalityLimitProcessorSchema(),
												"spike_protection":        observability_pipeline.SpikeProtectionProcessorSchema(),
												"metric_enrichment_table": observability_pipeline.MetricEnrichmentTableProcessorSchema(),
												"metric_tags": schema.ListNestedBlock{
													Description: "The `metric_tags` processor filters metrics based on their tags using Datadog tag key patterns.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{},
														Blocks: map[string]schema.Block{
															"rule": schema.ListNestedBlock{
																Description: "A list of rules for filtering metric tags.",
																Validators: []validator.List{
																	listvalidator.IsRequired(),
																	listvalidator.SizeAtMost(100),
																},
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"include": schema.StringAttribute{
																			Required:    true,
																			Description: "A Datadog search query used to determine which metrics this rule targets.",
																		},
																		"mode": schema.StringAttribute{
																			Required:    true,
																			Description: "The processing mode for tag filtering.",
																			Validators: []validator.String{
																				stringvalidator.OneOf("filter"),
																			},
																		},
																		"action": schema.StringAttribute{
																			Required:    true,
																			Description: "The action to take on tags with matching keys.",
																			Validators: []validator.String{
																				stringvalidator.OneOf("include", "exclude"),
																			},
																		},
																		"keys": schema.ListAttribute{
																			ElementType: types.StringType,
																			Required:    true,
																			Description: "A list of tag keys to include or exclude.",
																			Validators: []validator.List{
																				listvalidator.SizeAtLeast(1),
																			},
																		},
																	},
																},
															},
														},
													},
												},
												"generate_metrics": schema.ListNestedBlock{
													Description: "The `generate_metrics` processor creates custom metrics from logs. Metrics can be counters, gauges, or distributions and optionally grouped by log fields. There must be a destination whose `inputs` reference this processor with the `<processor-id>.metrics` suffix to route the generated metrics. All destination types normally supported for `metrics` pipelines are also supported as metrics destinations in `logs` pipelines.",
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"enabled_metric_aggregation": schema.BoolAttribute{
																Optional:    true,
																Description: "[Recommended] Indicates whether generated metrics are automatically aggregated and enriched with the `worker_uuid` tag before being sent to the metric destination.",
															},
														},
														Blocks: map[string]schema.Block{
															"metric": schema.ListNestedBlock{
																Description: "Configuration for generating individual metrics.",
																NestedObject: schema.NestedBlockObject{
																	Attributes: map[string]schema.Attribute{
																		"name": schema.StringAttribute{
																			Required:    true,
																			Description: "Name of the custom metric to be created.",
																		},
																		"include": schema.StringAttribute{
																			Required:    true,
																			Description: "Datadog filter query to match logs for metric generation.",
																		},
																		"metric_type": schema.StringAttribute{
																			Required:    true,
																			Description: "Type of metric to create.",
																		},
																		"group_by": schema.ListAttribute{
																			Optional:    true,
																			ElementType: types.StringType,
																			Description: "Optional fields used to group the metric series.",
																		},
																	},
																	Blocks: map[string]schema.Block{
																		"value": schema.ListNestedBlock{
																			Description: "Specifies how the value of the generated metric is computed.",
																			NestedObject: schema.NestedBlockObject{
																				Attributes: map[string]schema.Attribute{
																					"strategy": schema.StringAttribute{
																						Required:    true,
																						Description: "Metric value strategy: `increment_by_one` or `increment_by_field`.",
																					},
																					"field": schema.StringAttribute{
																						Optional:    true,
																						Description: "Name of the log field containing the numeric value to increment the metric by (used only for `increment_by_field`).",
																					},
																				},
																			},
																			Validators: []validator.List{
																				listvalidator.IsRequired(),
																				listvalidator.SizeAtMost(1),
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
								},
							},
						},
						"destination": schema.ListNestedBlock{
							Description: "List of destinations.",
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									"id": schema.StringAttribute{
										Required:    true,
										Description: "The unique identifier for this destination.",
									},
									"inputs": schema.ListAttribute{
										Required:    true,
										Description: "A list of component IDs whose output is used as the `input` for this component.",
										ElementType: types.StringType,
									},
								},
								Blocks: map[string]schema.Block{
									"datadog_logs": schema.ListNestedBlock{
										Description: "The `datadog_logs` destination forwards logs to Datadog Log Management.",
										NestedObject: schema.NestedBlockObject{
											Blocks: map[string]schema.Block{
												"buffer": observability_pipeline.BufferOptionsSchema(),
												"routes": schema.ListNestedBlock{
													Description: "A list of routing rules that forward matching logs to Datadog using dedicated API keys.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"route_id": schema.StringAttribute{
																Required:    true,
																Description: "Unique identifier for this route within the destination.",
															},
															"name": schema.StringAttribute{
																Optional:    true,
																Description: "A human-readable name for this route.",
															},
															"include": schema.StringAttribute{
																Required:    true,
																Description: "A Datadog search query that determines which logs are forwarded using this route.",
															},
															"site": schema.StringAttribute{
																Required:    true,
																Description: "Datadog site where matching logs are sent (for example, `us1`).",
															},
															"api_key_key": schema.StringAttribute{
																Required:    true,
																Description: "Name of the environment variable or secret that stores the Datadog API key used by this route.",
															},
														},
														Blocks: map[string]schema.Block{
															"buffer": observability_pipeline.BufferOptionsSchema(),
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(100),
													},
												},
											},
										},
									},
									"datadog_metrics": schema.ListNestedBlock{
										Description: "The `datadog_metrics` destination forwards metrics to Datadog.",
										NestedObject: schema.NestedBlockObject{
											Blocks: map[string]schema.Block{
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"http_client": schema.ListNestedBlock{
										Description: "The `http_client` destination sends data to an HTTP endpoint.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"encoding": schema.StringAttribute{
													Required:    true,
													Description: "Encoding format for events.",
													Validators: []validator.String{
														stringvalidator.OneOf("json"),
													},
												},
												"token_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the authentication token.",
												},
												"password_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the password.",
												},
												"uri_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the request URI.",
												},
												"username_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the username.",
												},
												"custom_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the custom authentication header value. Used with the `custom` auth strategy.",
												},
												"auth_strategy": schema.StringAttribute{
													Optional:    true,
													Description: "HTTP authentication strategy.",
													Validators: []validator.String{
														stringvalidator.OneOf("none", "basic", "bearer", "custom"),
													},
												},
											},
											Blocks: map[string]schema.Block{
												"compression": schema.ListNestedBlock{
													Description: "Compression configuration for HTTP requests.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"algorithm": schema.StringAttribute{
																Required:    true,
																Description: "Compression algorithm.",
																Validators: []validator.String{
																	stringvalidator.OneOf("gzip"),
																},
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
												},
												"tls":    observability_pipeline.ClientTlsSchema(),
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"google_cloud_storage": schema.ListNestedBlock{
										Description: "The `google_cloud_storage` destination stores logs in a Google Cloud Storage (GCS) bucket.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"bucket": schema.StringAttribute{
													Required:    true,
													Description: "Name of the GCS bucket.",
												},
												"key_prefix": schema.StringAttribute{
													Optional:    true,
													Description: "Optional prefix for object keys within the GCS bucket.",
												},
												"storage_class": schema.StringAttribute{
													Required:    true,
													Description: "Storage class used for objects stored in GCS.",
												},
												"acl": schema.StringAttribute{
													Optional:    true,
													Description: "Access control list setting for objects written to the bucket.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": gcpAuthSchema(),
												"metadata": schema.ListNestedBlock{
													Description: "Custom metadata key-value pairs added to each object.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"name": schema.StringAttribute{
																Required:    true,
																Description: "The metadata key.",
															},
															"value": schema.StringAttribute{
																Required:    true,
																Description: "The metadata value.",
															},
														},
													},
												},
												"buffer":      observability_pipeline.BufferOptionsSchema(),
												"compression": observability_pipeline.ArchiveCompressionSchema(),
											},
										},
									},
									"google_pubsub": schema.ListNestedBlock{
										Description: "The `google_pubsub` destination publishes logs to a Google Cloud Pub/Sub topic.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"project": schema.StringAttribute{
													Required:    true,
													Description: "The Google Cloud project ID that owns the Pub/Sub topic.",
												},
												"topic": schema.StringAttribute{
													Required:    true,
													Description: "The Pub/Sub topic name to publish logs to.",
												},
												"encoding": schema.StringAttribute{
													Required:    true,
													Description: "Encoding format for log events. Valid values: `json`, `raw_message`.",
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Google Cloud Pub/Sub endpoint URL.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth":   gcpAuthSchema(),
												"tls":    observability_pipeline.TlsSchema(),
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"splunk_hec": observability_pipeline.SplunkHECDestinationSchema(),
									"sumo_logic": schema.ListNestedBlock{
										Description: "The `sumo_logic` destination forwards logs to Sumo Logic.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"encoding": schema.StringAttribute{
													Optional:    true,
													Description: "The output encoding format.",
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Sumo Logic endpoint URL.",
												},
												"header_host_name": schema.StringAttribute{
													Optional:    true,
													Description: "Optional override for the host name header.",
												},
												"header_source_name": schema.StringAttribute{
													Optional:    true,
													Description: "Optional override for the source name header.",
												},
												"header_source_category": schema.StringAttribute{
													Optional:    true,
													Description: "Optional override for the source category header.",
												},
											},
											Blocks: map[string]schema.Block{
												"header_custom_field": schema.ListNestedBlock{
													Description: "A list of custom headers to include in the request to Sumo Logic.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"name": schema.StringAttribute{
																Optional:    true,
																Description: "The header field name.",
															},
															"value": schema.StringAttribute{
																Optional:    true,
																Description: "The header field value.",
															},
														},
													},
												},
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"rsyslog": schema.ListNestedBlock{
										Description: "The `rsyslog` destination forwards logs to an external `rsyslog` server over TCP or UDP using the syslog protocol.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the rsyslog endpoint URL.",
												},
												"keepalive": schema.Int64Attribute{
													Optional:    true,
													Description: "Optional socket keepalive duration in milliseconds.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls":    observability_pipeline.TlsSchema(),
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"syslog_ng": schema.ListNestedBlock{
										Description: "The `syslog_ng` destination forwards logs to an external `syslog-ng` server over TCP or UDP using the syslog protocol.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the syslog-ng endpoint URL.",
												},
												"keepalive": schema.Int64Attribute{
													Optional:    true,
													Description: "Optional socket keepalive duration in milliseconds.",
												},
											},
											Blocks: map[string]schema.Block{
												"tls":    observability_pipeline.ClientTlsSchema(),
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"elasticsearch": schema.ListNestedBlock{
										Description: "The `elasticsearch` destination writes logs or metrics to an Elasticsearch cluster.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"api_version": schema.StringAttribute{
													Optional:    true,
													Description: "The Elasticsearch API version to use. Set to `auto` to auto-detect.",
													Validators: []validator.String{
														stringvalidator.OneOf("auto", "v6", "v7", "v8"),
													},
												},
												"bulk_index": schema.StringAttribute{
													Optional:    true,
													Description: "The name of the index to write events to in Elasticsearch.",
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Elasticsearch endpoint URL.",
												},
												"id_key": schema.StringAttribute{
													Optional:    true,
													Description: "The name of the field used as the document ID in Elasticsearch.",
												},
												"pipeline": schema.StringAttribute{
													Optional:    true,
													Description: "The name of an Elasticsearch ingest pipeline to apply to events before indexing.",
												},
												"request_retry_partial": schema.BoolAttribute{
													Optional:    true,
													Description: "When `true`, retries failed partial bulk requests when some events in a batch fail while others succeed.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": schema.ListNestedBlock{
													Description: "Authentication settings for the Elasticsearch destination.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"strategy": schema.StringAttribute{
																Required:    true,
																Description: "The authentication strategy to use.",
																Validators: []validator.String{
																	stringvalidator.OneOf("basic", "aws"),
																},
															},
															"username_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the Elasticsearch username (used when `strategy` is `basic`).",
															},
															"password_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the Elasticsearch password (used when `strategy` is `basic`).",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
												},
												"data_stream": schema.ListNestedBlock{
													Description: "Configuration options for writing to Elasticsearch Data Streams instead of a fixed index.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"dtype": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream type. This determines how events are categorized within the data stream.",
															},
															"dataset": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream dataset. This groups events by their source or application.",
															},
															"namespace": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream namespace. This separates events into different environments or domains.",
															},
															"auto_routing": schema.BoolAttribute{
																Optional:    true,
																Description: "When `true`, automatically routes events to the appropriate data stream based on the event content.",
															},
															"sync_fields": schema.BoolAttribute{
																Optional:    true,
																Description: "When `true`, synchronizes data stream fields with the Elasticsearch index mapping.",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
														listvalidator.ConflictsWith(frameworkPath.MatchRelative().AtParent().AtName("bulk_index")),
													},
												},
												"compression": schema.ListNestedBlock{
													Description: "Compression configuration for the Elasticsearch destination.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"algorithm": schema.StringAttribute{
																Required:    true,
																Description: "The compression algorithm applied when sending data to Elasticsearch.",
																Validators: []validator.String{
																	stringvalidator.OneOf("none", "gzip", "zlib", "zstd", "snappy"),
																},
															},
															"level": schema.Int64Attribute{
																Optional:    true,
																Description: "The compression level. Only applicable for `gzip`, `zlib`, and `zstd` algorithms.",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
												},
												"tls":    observability_pipeline.TlsSchema(),
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"opensearch": schema.ListNestedBlock{
										Description: "The `opensearch` destination writes logs to an OpenSearch cluster.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"bulk_index": schema.StringAttribute{
													Optional:    true,
													Description: "The index or datastream to write logs to.",
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the OpenSearch endpoint URL.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": schema.ListNestedBlock{
													Description: "Authentication settings for the OpenSearch destination.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"strategy": schema.StringAttribute{
																Required:    true,
																Description: "The authentication strategy to use.",
																Validators: []validator.String{
																	stringvalidator.OneOf("basic", "aws"),
																},
															},
															"username_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the OpenSearch username (used when `strategy` is `basic`).",
															},
															"password_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the OpenSearch password (used when `strategy` is `basic`).",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
												},
												"data_stream": schema.ListNestedBlock{
													Description: "Configuration options for writing to OpenSearch Data Streams instead of a fixed index.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"dtype": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream type for your logs. This determines how logs are categorized within the data stream.",
															},
															"dataset": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream dataset for your logs. This groups logs by their source or application.",
															},
															"namespace": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream namespace for your logs. This separates logs into different environments or domains.",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
														listvalidator.ConflictsWith(frameworkPath.MatchRelative().AtParent().AtName("bulk_index")),
													},
												},
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"amazon_opensearch": schema.ListNestedBlock{
										Description: "The `amazon_opensearch` destination writes logs to Amazon OpenSearch.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"bulk_index": schema.StringAttribute{
													Optional:    true,
													Description: "The index or datastream to write logs to.",
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Amazon OpenSearch endpoint URL.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth": schema.ListNestedBlock{
													Description: "Authentication settings for the Amazon OpenSearch destination.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"strategy": schema.StringAttribute{
																Required:    true,
																Description: "The authentication strategy to use (e.g. aws or basic).",
															},
															"aws_region": schema.StringAttribute{
																Optional:    true,
																Description: "AWS region override (if applicable).",
															},
															"assume_role": schema.StringAttribute{
																Optional:    true,
																Description: "ARN of the role to assume.",
															},
															"external_id": schema.StringAttribute{
																Optional:    true,
																Description: "External ID for assumed role.",
															},
															"session_name": schema.StringAttribute{
																Optional:    true,
																Description: "Session name for assumed role.",
															},
															"username_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the Amazon OpenSearch username (used when `strategy` is `basic`).",
															},
															"password_key": schema.StringAttribute{
																Optional:    true,
																Description: "Name of the environment variable or secret that holds the Amazon OpenSearch password (used when `strategy` is `basic`).",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
													},
												},
												"data_stream": schema.ListNestedBlock{
													Description: "Configuration options for writing to Amazon OpenSearch Data Streams instead of a fixed index.",
													NestedObject: schema.NestedBlockObject{
														Attributes: map[string]schema.Attribute{
															"dtype": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream type for your logs. This determines how logs are categorized within the data stream.",
															},
															"dataset": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream dataset for your logs. This groups logs by their source or application.",
															},
															"namespace": schema.StringAttribute{
																Optional:    true,
																Description: "The data stream namespace for your logs. This separates logs into different environments or domains.",
															},
														},
													},
													Validators: []validator.List{
														listvalidator.SizeAtMost(1),
														listvalidator.ConflictsWith(frameworkPath.MatchRelative().AtParent().AtName("bulk_index")),
													},
												},
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"azure_storage": schema.ListNestedBlock{
										Description: "The `azure_storage` destination forwards logs to an Azure Blob Storage container.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"container_name": schema.StringAttribute{
													Required:    true,
													Description: "The name of the Azure Blob Storage container to store logs in.",
												},
												"blob_prefix": schema.StringAttribute{
													Optional:    true,
													Description: "Optional prefix for blobs written to the container.",
												},
												"connection_string_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Azure Storage connection string.",
												},
											},
											Blocks: map[string]schema.Block{
												"buffer":      observability_pipeline.BufferOptionsSchema(),
												"compression": observability_pipeline.ArchiveCompressionSchema(),
											},
										},
									},
									"microsoft_sentinel": schema.ListNestedBlock{
										Description: "The `microsoft_sentinel` destination forwards logs to Microsoft Sentinel.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"client_id": schema.StringAttribute{
													Required:    true,
													Description: "Azure AD client ID used for authentication.",
												},
												"tenant_id": schema.StringAttribute{
													Required:    true,
													Description: "Azure AD tenant ID.",
												},
												"dcr_immutable_id": schema.StringAttribute{
													Required:    true,
													Description: "The immutable ID of the Data Collection Rule (DCR).",
												},
												"client_secret_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Azure AD client secret.",
												},
												"dce_uri_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Data Collection Endpoint (DCE) URI.",
												},
												"table": schema.StringAttribute{
													Required:    true,
													Description: "The name of the Log Analytics table where logs will be sent.",
												},
											},
											Blocks: map[string]schema.Block{
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"google_secops": schema.ListNestedBlock{
										Description: "The `google_chronicle` destination sends logs to Google SecOps.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"customer_id": schema.StringAttribute{
													Required:    true,
													Description: "The Google SecOps customer ID.",
												},
												"encoding": schema.StringAttribute{
													Required:    true,
													Description: "The encoding format for the logs sent to Google SecOps.",
													Validators: []validator.String{
														stringvalidator.OneOf("json", "raw_message"),
													},
												},
												"endpoint_url_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the Google Chronicle endpoint URL.",
												},
												"log_type": schema.StringAttribute{
													Required:    true,
													Description: "The log type metadata associated with the Google SecOps destination.",
												},
											},
											Blocks: map[string]schema.Block{
												"auth":   gcpAuthSchema(),
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"new_relic": schema.ListNestedBlock{
										Description: "The `new_relic` destination sends logs to the New Relic platform.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"account_id_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the New Relic account ID.",
												},
												"license_key_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the New Relic license key.",
												},
												"region": schema.StringAttribute{
													Required:    true,
													Description: "The New Relic region.",
												},
											},
											Blocks: map[string]schema.Block{
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"sentinel_one": schema.ListNestedBlock{
										Description: "The `sentinel_one` destination sends logs to SentinelOne.",
										NestedObject: schema.NestedBlockObject{
											Attributes: map[string]schema.Attribute{
												"token_key": schema.StringAttribute{
													Optional:    true,
													Description: "Name of the environment variable or secret that holds the SentinelOne API token.",
												},
												"region": schema.StringAttribute{
													Required:    true,
													Description: "The SentinelOne region to send logs to.",
												},
											},
											Blocks: map[string]schema.Block{
												"buffer": observability_pipeline.BufferOptionsSchema(),
											},
										},
									},
									"socket":                    observability_pipeline.SocketDestinationSchema(),
									"amazon_s3":                 observability_pipeline.AmazonS3DestinationSchema(),
									"amazon_s3_generic":         observability_pipeline.AmazonS3GenericDestinationSchema(),
									"amazon_security_lake":      observability_pipeline.AmazonSecurityLakeDestinationSchema(),
									"azure_data_explorer":       observability_pipeline.AzureDataExplorerDestinationSchema(),
									"crowdstrike_next_gen_siem": observability_pipeline.CrowdStrikeNextGenSiemDestinationSchema(),
									"databricks_zerobus":        observability_pipeline.DatabricksZerobusDestinationSchema(),
									"splunk_hec_metrics":        observability_pipeline.SplunkHECMetricsDestinationSchema(),
									"opentelemetry":             observability_pipeline.OpentelemetryDestinationSchema(),
									"datadog_traces":            observability_pipeline.DatadogTracesDestinationSchema(),
									"clickhouse":                observability_pipeline.ClickhouseDestinationSchema(),
									"cloud_prem":                observability_pipeline.CloudPremDestinationSchema(),
									"kafka":                     observability_pipeline.KafkaDestinationSchema(),
									"prometheus_remote_write":   observability_pipeline.PrometheusRemoteWriteDestinationSchema(),
								},
							},
						},
					},
				},
				Validators: []validator.List{
					listvalidator.IsRequired(),
					listvalidator.SizeAtMost(1),
				},
			},
		},
	}
}

func gcpAuthSchema() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "Google Cloud credentials used to authenticate with Google Cloud services.",
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"credentials_file": schema.StringAttribute{
					Required:    true,
					Description: "Path to the Google Cloud service account key file.",
				},
			},
		},
		Validators: []validator.List{
			listvalidator.SizeAtMost(1),
		},
	}
}

func expandGcpAuth(auth []gcpAuthModel) *datadogV2.ObservabilityPipelineGcpAuth {
	if len(auth) == 0 {
		return nil
	}

	return &datadogV2.ObservabilityPipelineGcpAuth{
		CredentialsFile: auth[0].CredentialsFile.ValueString(),
	}
}

func flattenGcpAuth(auth *datadogV2.ObservabilityPipelineGcpAuth) []gcpAuthModel {
	if auth == nil {
		return nil
	}

	return []gcpAuthModel{
		{
			CredentialsFile: types.StringValue(auth.CredentialsFile),
		},
	}
}

func (r *observabilityPipelineResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, frameworkPath.Root("id"), request, response)
}

func (r *observabilityPipelineResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var state observabilityPipelineModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...) // Read config from plan
	if resp.Diagnostics.HasError() {
		return
	}

	body, diags := expandPipeline(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := datadogV2.NewObservabilityPipelineSpecWithDefaults()
	createReq.Data = *datadogV2.NewObservabilityPipelineSpecDataWithDefaults()
	createReq.Data.Attributes = body.Data.Attributes

	// Used for debugging purposes in the TF tests to display the payload sent to the Public API
	if os.Getenv("TF_LOG") == "DEBUG" {
		reqBytes, _ := json.MarshalIndent(createReq, "", "  ")
		log.Printf("[DEBUG] Creating pipeline with request: %s", string(reqBytes))
	}

	var result datadogV2.ObservabilityPipeline
	err := observabilityPipelineRetryOnConflict(ctx, func() (*http.Response, error) {
		var httpResp *http.Response
		var callErr error
		result, httpResp, callErr = r.Api.CreatePipeline(r.Auth, *createReq)
		return httpResp, callErr
	})
	if err != nil {
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error creating Pipeline"))
		return
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		resp.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	flattenPipeline(ctx, &state, &result)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...) // Save to state
	resp.Diagnostics.Append(pipelineUIMetadataResponseDiags(body.Data.Attributes.GetConfig(), result.Data.Attributes.GetConfig())...)
}

func (r *observabilityPipelineResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state observabilityPipelineModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...) // Load current state
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	result, httpResp, err := r.Api.GetPipeline(r.Auth, id)
	if err != nil {
		if httpResp != nil && httpResp.StatusCode == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error retrieving Pipeline"))
		return
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		resp.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	flattenPipeline(ctx, &state, &result)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...) // Save to state
}

func (r *observabilityPipelineResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state observabilityPipelineModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...) // Read config from plan
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	body, diags := expandPipeline(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Used for debugging purposes in the TF tests to display the payload sent to the Public API
	if os.Getenv("TF_LOG") == "DEBUG" {
		reqBytes, _ := json.MarshalIndent(body, "", "  ")
		log.Printf("[DEBUG] Updating pipeline %s with request: %s", id, string(reqBytes))
	}

	var result datadogV2.ObservabilityPipeline
	err := observabilityPipelineRetryOnConflict(ctx, func() (*http.Response, error) {
		var httpResp *http.Response
		var callErr error
		result, httpResp, callErr = r.Api.UpdatePipeline(r.Auth, id, *body)
		return httpResp, callErr
	})
	if err != nil {
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error updating Pipeline"))
		return
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		resp.Diagnostics.AddError("response contains unparsedObject", err.Error())
		return
	}

	flattenPipeline(ctx, &state, &result)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...) // Save to state
	resp.Diagnostics.Append(pipelineUIMetadataResponseDiags(body.Data.Attributes.GetConfig(), result.Data.Attributes.GetConfig())...)
}

func (r *observabilityPipelineResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state observabilityPipelineModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...) // Load current state
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	err := observabilityPipelineRetryOnConflict(ctx, func() (*http.Response, error) {
		httpResp, callErr := r.Api.DeletePipeline(r.Auth, id)
		if callErr != nil && httpResp != nil && httpResp.StatusCode == http.StatusNotFound {
			// Already gone (possibly removed by an earlier attempt that conflicted late).
			return httpResp, nil
		}
		return httpResp, callErr
	})
	if err != nil {
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(err, "error deleting Pipeline"))
		return
	}
}

// --- Expansion - converting TF state to API model ---
func expandPipeline(ctx context.Context, state *observabilityPipelineModel) (*datadogV2.ObservabilityPipeline, diag.Diagnostics) {
	diags := diag.Diagnostics{}

	req := datadogV2.NewObservabilityPipelineWithDefaults()
	data := datadogV2.NewObservabilityPipelineDataWithDefaults()
	attrs := datadogV2.NewObservabilityPipelineDataAttributesWithDefaults()

	if !state.Name.IsNull() {
		attrs.SetName(state.Name.ValueString())
	}

	config := datadogV2.NewObservabilityPipelineConfigWithDefaults()

	if len(state.Config) > 0 && !state.Config[0].UIMetadata.IsNull() && !state.Config[0].UIMetadata.IsUnknown() {
		config.SetUiMetadata(state.Config[0].UIMetadata.ValueString())
	}

	// Always set pipeline_type, defaulting to "logs" if not specified
	pipelineType := "logs"
	if len(state.Config) > 0 && !state.Config[0].PipelineType.IsNull() && !state.Config[0].PipelineType.IsUnknown() {
		pipelineType = state.Config[0].PipelineType.ValueString()
	}
	config.SetPipelineType(datadogV2.ObservabilityPipelineConfigPipelineType(pipelineType))

	if len(state.Config) > 0 && !state.Config[0].UseLegacySearchSyntax.IsNull() && !state.Config[0].UseLegacySearchSyntax.IsUnknown() {
		config.SetUseLegacySearchSyntax(state.Config[0].UseLegacySearchSyntax.ValueBool())
	}

	if len(state.Config) > 0 && len(state.Config[0].AnomalyDetection) > 0 {
		ad := datadogV2.NewObservabilityPipelineAnomalyDetectionWithDefaults()
		ad.SetEnabled(state.Config[0].AnomalyDetection[0].Enabled.ValueBool())
		config.SetAnomalyDetection(*ad)
	}

	// Sources
	for _, sourceBlock := range state.Config[0].Sources {
		sourceId := sourceBlock.Id.ValueString()
		for _, s := range sourceBlock.DatadogAgentSource {
			config.Sources = append(config.Sources, expandDatadogAgentSource(s, sourceId))
		}
		for _, k := range sourceBlock.KafkaSource {
			config.Sources = append(config.Sources, expandKafkaSource(k, sourceId))
		}
		for _, f := range sourceBlock.FluentdSource {
			config.Sources = append(config.Sources, expandFluentdSource(f, sourceId))
		}
		for _, f := range sourceBlock.FluentBitSource {
			config.Sources = append(config.Sources, expandFluentBitSource(f, sourceId))
		}
		for _, s := range sourceBlock.HttpServerSource {
			config.Sources = append(config.Sources, expandHttpServerSource(s, sourceId))
		}
		for _, s := range sourceBlock.SplunkHecSource {
			config.Sources = append(config.Sources, expandSplunkHecSource(s, sourceId))
		}
		for _, s := range sourceBlock.SplunkTcpSource {
			config.Sources = append(config.Sources, expandSplunkTcpSource(s, sourceId))
		}
		for _, s := range sourceBlock.AmazonS3Source {
			config.Sources = append(config.Sources, expandAmazonS3Source(s, sourceId))
		}
		for _, s := range sourceBlock.RsyslogSource {
			config.Sources = append(config.Sources, expandRsyslogSource(s, sourceId))
		}
		for _, s := range sourceBlock.SyslogNgSource {
			config.Sources = append(config.Sources, expandSyslogNgSource(s, sourceId))
		}
		for _, s := range sourceBlock.SumoLogicSource {
			config.Sources = append(config.Sources, expandSumoLogicSource(s, sourceId))
		}
		for _, a := range sourceBlock.AmazonDataFirehoseSource {
			config.Sources = append(config.Sources, expandAmazonDataFirehoseSource(a, sourceId))
		}
		for _, h := range sourceBlock.HttpClientSource {
			config.Sources = append(config.Sources, expandHttpClientSource(h, sourceId))
		}
		for _, g := range sourceBlock.GooglePubSubSource {
			config.Sources = append(config.Sources, expandGooglePubSubSource(g, sourceId))
		}
		for _, l := range sourceBlock.LogstashSource {
			config.Sources = append(config.Sources, expandLogstashSource(l, sourceId))
		}
		for _, s := range sourceBlock.SocketSource {
			item, d := observability_pipeline.ExpandSocketSource(s, sourceId)
			diags.Append(d...)
			if d.HasError() {
				return nil, diags
			}
			config.Sources = append(config.Sources, item)
		}
		for _, o := range sourceBlock.OpentelemetrySource {
			config.Sources = append(config.Sources, observability_pipeline.ExpandOpentelemetrySource(o, sourceId))
		}
		for _, w := range sourceBlock.WebsocketSource {
			item, wsDiags := observability_pipeline.ExpandWebsocketSource(w, sourceId)
			diags.Append(wsDiags...)
			if wsDiags.HasError() {
				return nil, diags
			}
			config.Sources = append(config.Sources, item)
		}
		for _, p := range sourceBlock.PrometheusRemoteWriteSource {
			config.Sources = append(config.Sources, observability_pipeline.ExpandPrometheusRemoteWriteSource(p, sourceId))
		}
		for _, c := range sourceBlock.CrowdStrikeFdrSource {
			config.Sources = append(config.Sources, observability_pipeline.ExpandCrowdStrikeFdrSource(c, sourceId))
		}
		for _, d := range sourceBlock.DatabaseSource {
			config.Sources = append(config.Sources, observability_pipeline.ExpandDatabaseSource(d, sourceId))
		}
	}

	// Processors - iterate through processor groups
	for _, group := range state.Config[0].ProcessorGroups {
		processorGroup := expandProcessorGroup(ctx, group)
		config.ProcessorGroups = append(config.ProcessorGroups, processorGroup)
	}

	// Destinations
	for _, dest := range state.Config[0].Destinations {
		for _, d := range dest.DatadogLogsDestination {
			config.Destinations = append(config.Destinations, expandDatadogLogsDestination(ctx, dest, d))
		}
		for _, d := range dest.DatadogMetricsDestination {
			config.Destinations = append(config.Destinations, expandDatadogMetricsDestination(ctx, dest, d))
		}
		for _, d := range dest.HttpClientDestination {
			config.Destinations = append(config.Destinations, expandHttpClientDestination(ctx, dest, d))
		}
		for _, d := range dest.SplunkHecDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandSplunkHECDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.GoogleCloudStorageDestination {
			config.Destinations = append(config.Destinations, expandGoogleCloudStorageDestination(ctx, dest, d))
		}
		for _, d := range dest.GooglePubSubDestination {
			config.Destinations = append(config.Destinations, expandGooglePubSubDestination(ctx, dest, d))
		}
		for _, d := range dest.SumoLogicDestination {
			config.Destinations = append(config.Destinations, expandSumoLogicDestination(ctx, dest, d))
		}
		for _, d := range dest.RsyslogDestination {
			config.Destinations = append(config.Destinations, expandRsyslogDestination(ctx, dest, d))
		}
		for _, d := range dest.SyslogNgDestination {
			config.Destinations = append(config.Destinations, expandSyslogNgDestination(ctx, dest, d))
		}
		for _, d := range dest.ElasticsearchDestination {
			config.Destinations = append(config.Destinations, expandElasticsearchDestination(ctx, dest, d))
		}
		for _, d := range dest.AzureStorageDestination {
			config.Destinations = append(config.Destinations, expandAzureStorageDestination(ctx, dest, d))
		}
		for _, d := range dest.MicrosoftSentinelDestination {
			config.Destinations = append(config.Destinations, expandMicrosoftSentinelDestination(ctx, dest, d))
		}
		for _, d := range dest.GoogleSecopsDestination {
			config.Destinations = append(config.Destinations, expandGoogleSecopsDestination(ctx, dest, d))
		}
		for _, d := range dest.NewRelicDestination {
			config.Destinations = append(config.Destinations, expandNewRelicDestination(ctx, dest, d))
		}
		for _, d := range dest.SentinelOneDestination {
			config.Destinations = append(config.Destinations, expandSentinelOneDestination(ctx, dest, d))
		}
		for _, d := range dest.OpenSearchDestination {
			config.Destinations = append(config.Destinations, expandOpenSearchDestination(ctx, dest, d))
		}
		for _, d := range dest.AmazonOpenSearchDestination {
			config.Destinations = append(config.Destinations, expandAmazonOpenSearchDestination(ctx, dest, d))
		}
		for _, d := range dest.SocketDestination {
			item, socketDiags := observability_pipeline.ExpandSocketDestination(ctx, dest.Id.ValueString(), dest.Inputs, d)
			diags.Append(socketDiags...)
			if socketDiags.HasError() {
				return nil, diags
			}
			config.Destinations = append(config.Destinations, item)
		}
		for _, d := range dest.AmazonS3Destination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandAmazonS3Destination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.AmazonS3GenericDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandAmazonS3GenericDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.AmazonSecurityLakeDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandObservabilityPipelinesAmazonSecurityLakeDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.AzureDataExplorerDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandAzureDataExplorerDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.CrowdStrikeNextGenSiemDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandCrowdStrikeNextGenSiemDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.DatabricksZerobusDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandDatabricksZerobusDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.SplunkHecMetricsDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandSplunkHECMetricsDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.OpentelemetryDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandOpentelemetryDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.DatadogTracesDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandDatadogTracesDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.ClickhouseDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandClickhouseDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.CloudPremDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandCloudPremDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.KafkaDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandKafkaDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
		for _, d := range dest.PrometheusRemoteWriteDestination {
			config.Destinations = append(config.Destinations, observability_pipeline.ExpandPrometheusRemoteWriteDestination(ctx, dest.Id.ValueString(), dest.Inputs, d))
		}
	}

	attrs.SetConfig(*config)
	data.SetAttributes(*attrs)
	req.SetData(*data)
	return req, diags
}

func pipelineUIMetadataResponseDiags(request, response datadogV2.ObservabilityPipelineConfig) diag.Diagnostics {
	expected, configured := request.GetUiMetadataOk()
	if !configured {
		return nil
	}
	actual, present := response.GetUiMetadataOk()
	if present && *actual == *expected {
		return nil
	}
	return diag.Diagnostics{diag.NewAttributeErrorDiagnostic(
		frameworkPath.Root("config").AtListIndex(0).AtName("ui_metadata"),
		"UI metadata was not accepted",
		"The Datadog API did not return the requested ui_metadata value. Pipeline changes may already have been applied. You can safely omit ui_metadata to use the value returned by the API.",
	)}
}

// --- Flattening - converting API model to TF state ---
func flattenPipeline(ctx context.Context, state *observabilityPipelineModel, resp *datadogV2.ObservabilityPipeline) {
	state.ID = types.StringValue(resp.Data.GetId())
	attrs := resp.Data.GetAttributes()
	state.Name = types.StringValue(attrs.GetName())

	cfg := attrs.GetConfig()
	outCfg := configModel{UIMetadata: types.StringNull()}
	if metadata, ok := cfg.GetUiMetadataOk(); ok {
		outCfg.UIMetadata = types.StringValue(*metadata)
	}

	if pt, ok := cfg.GetPipelineTypeOk(); ok {
		outCfg.PipelineType = types.StringValue(string(*pt))
	} else {
		// API doesn't return pipeline_type when it's "logs" (the default)
		// Set it explicitly to avoid state drift
		outCfg.PipelineType = types.StringValue("logs")
	}

	useLegacySearchSyntax := types.BoolNull()
	if v, ok := cfg.GetUseLegacySearchSyntaxOk(); ok {
		useLegacySearchSyntax = types.BoolValue(*v)
	}
	outCfg.UseLegacySearchSyntax = useLegacySearchSyntax

	if ad, ok := cfg.GetAnomalyDetectionOk(); ok {
		outCfg.AnomalyDetection = []anomalyDetectionModel{{
			Enabled: types.BoolValue(ad.GetEnabled()),
		}}
	}

	for _, src := range cfg.GetSources() {
		sourceBlock := &sourceModel{}

		if a := flattenDatadogAgentSource(src.ObservabilityPipelineDatadogAgentSource); a != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineDatadogAgentSource.GetId())
			sourceBlock.DatadogAgentSource = append(sourceBlock.DatadogAgentSource, a)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if k := flattenKafkaSource(src.ObservabilityPipelineKafkaSource); k != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineKafkaSource.GetId())
			sourceBlock.KafkaSource = append(sourceBlock.KafkaSource, k)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if f := flattenFluentdSource(src.ObservabilityPipelineFluentdSource); f != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineFluentdSource.GetId())
			sourceBlock.FluentdSource = append(sourceBlock.FluentdSource, f)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if f := flattenFluentBitSource(src.ObservabilityPipelineFluentBitSource); f != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineFluentBitSource.GetId())
			sourceBlock.FluentBitSource = append(sourceBlock.FluentBitSource, f)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s := flattenHttpServerSource(src.ObservabilityPipelineHttpServerSource); s != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineHttpServerSource.GetId())
			sourceBlock.HttpServerSource = append(sourceBlock.HttpServerSource, s)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s := flattenSplunkHecSource(src.ObservabilityPipelineSplunkHecSource); s != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineSplunkHecSource.GetId())
			sourceBlock.SplunkHecSource = append(sourceBlock.SplunkHecSource, s)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s := flattenSplunkTcpSource(src.ObservabilityPipelineSplunkTcpSource); s != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineSplunkTcpSource.GetId())
			sourceBlock.SplunkTcpSource = append(sourceBlock.SplunkTcpSource, s)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s3 := flattenAmazonS3Source(src.ObservabilityPipelineAmazonS3Source); s3 != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineAmazonS3Source.GetId())
			sourceBlock.AmazonS3Source = append(sourceBlock.AmazonS3Source, s3)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if r := flattenRsyslogSource(src.ObservabilityPipelineRsyslogSource); r != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineRsyslogSource.GetId())
			sourceBlock.RsyslogSource = append(sourceBlock.RsyslogSource, r)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s := flattenSyslogNgSource(src.ObservabilityPipelineSyslogNgSource); s != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineSyslogNgSource.GetId())
			sourceBlock.SyslogNgSource = append(sourceBlock.SyslogNgSource, s)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s := flattenSumoLogicSource(src.ObservabilityPipelineSumoLogicSource); s != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineSumoLogicSource.GetId())
			sourceBlock.SumoLogicSource = append(sourceBlock.SumoLogicSource, s)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if f := flattenAmazonDataFirehoseSource(src.ObservabilityPipelineAmazonDataFirehoseSource); f != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineAmazonDataFirehoseSource.GetId())
			sourceBlock.AmazonDataFirehoseSource = append(sourceBlock.AmazonDataFirehoseSource, f)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if h := flattenHttpClientSource(src.ObservabilityPipelineHttpClientSource); h != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineHttpClientSource.GetId())
			sourceBlock.HttpClientSource = append(sourceBlock.HttpClientSource, h)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if g := flattenGooglePubSubSource(src.ObservabilityPipelineGooglePubSubSource); g != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineGooglePubSubSource.GetId())
			sourceBlock.GooglePubSubSource = append(sourceBlock.GooglePubSubSource, g)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if l := flattenLogstashSource(src.ObservabilityPipelineLogstashSource); l != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineLogstashSource.GetId())
			sourceBlock.LogstashSource = append(sourceBlock.LogstashSource, l)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if s := observability_pipeline.FlattenSocketSource(src.ObservabilityPipelineSocketSource); s != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineSocketSource.GetId())
			sourceBlock.SocketSource = append(sourceBlock.SocketSource, s)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if o := observability_pipeline.FlattenOpentelemetrySource(src.ObservabilityPipelineOpentelemetrySource); o != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineOpentelemetrySource.GetId())
			sourceBlock.OpentelemetrySource = append(sourceBlock.OpentelemetrySource, o)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if w := observability_pipeline.FlattenWebsocketSource(src.ObservabilityPipelineWebsocketSource); w != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineWebsocketSource.GetId())
			sourceBlock.WebsocketSource = append(sourceBlock.WebsocketSource, w)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if p := observability_pipeline.FlattenPrometheusRemoteWriteSource(src.ObservabilityPipelinePrometheusRemoteWriteSource); p != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelinePrometheusRemoteWriteSource.GetId())
			sourceBlock.PrometheusRemoteWriteSource = append(sourceBlock.PrometheusRemoteWriteSource, p)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if c := observability_pipeline.FlattenCrowdStrikeFdrSource(src.ObservabilityPipelineCrowdStrikeFdrSource); c != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineCrowdStrikeFdrSource.GetId())
			sourceBlock.CrowdStrikeFdrSource = append(sourceBlock.CrowdStrikeFdrSource, c)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		} else if d := observability_pipeline.FlattenDatabaseSource(src.ObservabilityPipelineDatabaseSource); d != nil {
			sourceBlock.Id = types.StringValue(src.ObservabilityPipelineDatabaseSource.GetId())
			sourceBlock.DatabaseSource = append(sourceBlock.DatabaseSource, d)
			outCfg.Sources = append(outCfg.Sources, sourceBlock)
		}
	}

	// Process processor groups - each group may contain one or more processors
	for _, group := range cfg.GetProcessorGroups() {
		flattenedGroup := flattenProcessorGroup(ctx, &group)
		if flattenedGroup != nil {
			outCfg.ProcessorGroups = append(outCfg.ProcessorGroups, flattenedGroup)
		}
	}

	for _, d := range cfg.GetDestinations() {
		destBlock := &destinationModel{}

		if logs := flattenDatadogLogsDestination(ctx, d.ObservabilityPipelineDatadogLogsDestination); logs != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineDatadogLogsDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineDatadogLogsDestination.GetInputs())
			destBlock.DatadogLogsDestination = append(destBlock.DatadogLogsDestination, logs)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if metrics := flattenDatadogMetricsDestination(ctx, d.ObservabilityPipelineDatadogMetricsDestination); metrics != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineDatadogMetricsDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineDatadogMetricsDestination.GetInputs())
			destBlock.DatadogMetricsDestination = append(destBlock.DatadogMetricsDestination, metrics)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if httpClient := flattenHttpClientDestination(ctx, d.ObservabilityPipelineHttpClientDestination); httpClient != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineHttpClientDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineHttpClientDestination.GetInputs())
			destBlock.HttpClientDestination = append(destBlock.HttpClientDestination, httpClient)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if chronicle := flattenGoogleSecopsDestination(ctx, d.ObservabilityPipelineGoogleChronicleDestination); chronicle != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineGoogleChronicleDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineGoogleChronicleDestination.GetInputs())
			destBlock.GoogleSecopsDestination = append(destBlock.GoogleSecopsDestination, chronicle)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if newrelic := flattenNewRelicDestination(ctx, d.ObservabilityPipelineNewRelicDestination); newrelic != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineNewRelicDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineNewRelicDestination.GetInputs())
			destBlock.NewRelicDestination = append(destBlock.NewRelicDestination, newrelic)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if sentinelone := flattenSentinelOneDestination(ctx, d.ObservabilityPipelineSentinelOneDestination); sentinelone != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineSentinelOneDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineSentinelOneDestination.GetInputs())
			destBlock.SentinelOneDestination = append(destBlock.SentinelOneDestination, sentinelone)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if hec := observability_pipeline.FlattenSplunkHECDestination(ctx, d.ObservabilityPipelineSplunkHecDestination); hec != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineSplunkHecDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineSplunkHecDestination.GetInputs())
			destBlock.SplunkHecDestination = append(destBlock.SplunkHecDestination, hec)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if gcs := flattenGoogleCloudStorageDestination(ctx, d.ObservabilityPipelineGoogleCloudStorageDestination); gcs != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineGoogleCloudStorageDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineGoogleCloudStorageDestination.GetInputs())
			destBlock.GoogleCloudStorageDestination = append(destBlock.GoogleCloudStorageDestination, gcs)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if pubsub := flattenGooglePubSubDestination(ctx, d.ObservabilityPipelineGooglePubSubDestination); pubsub != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineGooglePubSubDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineGooglePubSubDestination.GetInputs())
			destBlock.GooglePubSubDestination = append(destBlock.GooglePubSubDestination, pubsub)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if s := flattenSumoLogicDestination(ctx, d.ObservabilityPipelineSumoLogicDestination); s != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineSumoLogicDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineSumoLogicDestination.GetInputs())
			destBlock.SumoLogicDestination = append(destBlock.SumoLogicDestination, s)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if r := flattenRsyslogDestination(ctx, d.ObservabilityPipelineRsyslogDestination); r != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineRsyslogDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineRsyslogDestination.GetInputs())
			destBlock.RsyslogDestination = append(destBlock.RsyslogDestination, r)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if s := flattenSyslogNgDestination(ctx, d.ObservabilityPipelineSyslogNgDestination); s != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineSyslogNgDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineSyslogNgDestination.GetInputs())
			destBlock.SyslogNgDestination = append(destBlock.SyslogNgDestination, s)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if e := flattenElasticsearchDestination(ctx, d.ObservabilityPipelineElasticsearchDestination); e != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineElasticsearchDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineElasticsearchDestination.GetInputs())
			destBlock.ElasticsearchDestination = append(destBlock.ElasticsearchDestination, e)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if a := flattenAzureStorageDestination(ctx, d.AzureStorageDestination); a != nil {
			destBlock.Id = types.StringValue(d.AzureStorageDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.AzureStorageDestination.GetInputs())
			destBlock.AzureStorageDestination = append(destBlock.AzureStorageDestination, a)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if m := flattenMicrosoftSentinelDestination(ctx, d.MicrosoftSentinelDestination); m != nil {
			destBlock.Id = types.StringValue(d.MicrosoftSentinelDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.MicrosoftSentinelDestination.GetInputs())
			destBlock.MicrosoftSentinelDestination = append(destBlock.MicrosoftSentinelDestination, m)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if opensearch := flattenOpenSearchDestination(ctx, d.ObservabilityPipelineOpenSearchDestination); opensearch != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineOpenSearchDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineOpenSearchDestination.GetInputs())
			destBlock.OpenSearchDestination = append(destBlock.OpenSearchDestination, opensearch)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if amazonopensearch := flattenAmazonOpenSearchDestination(d.ObservabilityPipelineAmazonOpenSearchDestination); amazonopensearch != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineAmazonOpenSearchDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineAmazonOpenSearchDestination.GetInputs())
			destBlock.AmazonOpenSearchDestination = append(destBlock.AmazonOpenSearchDestination, amazonopensearch)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if socket := observability_pipeline.FlattenSocketDestination(ctx, d.ObservabilityPipelineSocketDestination); socket != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineSocketDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineSocketDestination.GetInputs())
			destBlock.SocketDestination = append(destBlock.SocketDestination, socket)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if s3 := observability_pipeline.FlattenAmazonS3Destination(ctx, d.ObservabilityPipelineAmazonS3Destination); s3 != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineAmazonS3Destination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineAmazonS3Destination.GetInputs())
			destBlock.AmazonS3Destination = append(destBlock.AmazonS3Destination, s3)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if s3g := observability_pipeline.FlattenAmazonS3GenericDestination(d.ObservabilityPipelineAmazonS3GenericDestination); s3g != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineAmazonS3GenericDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineAmazonS3GenericDestination.GetInputs())
			destBlock.AmazonS3GenericDestination = append(destBlock.AmazonS3GenericDestination, s3g)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if securitylake := observability_pipeline.FlattenObservabilityPipelinesAmazonSecurityLakeDestination(ctx, d.ObservabilityPipelineAmazonSecurityLakeDestination); securitylake != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineAmazonSecurityLakeDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineAmazonSecurityLakeDestination.GetInputs())
			destBlock.AmazonSecurityLakeDestination = append(destBlock.AmazonSecurityLakeDestination, securitylake)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if adx := observability_pipeline.FlattenAzureDataExplorerDestination(ctx, d.ObservabilityPipelineAzureDataExplorerDestination); adx != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineAzureDataExplorerDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineAzureDataExplorerDestination.GetInputs())
			destBlock.AzureDataExplorerDestination = append(destBlock.AzureDataExplorerDestination, adx)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if crowdstrike := observability_pipeline.FlattenCrowdStrikeNextGenSiemDestination(ctx, d.ObservabilityPipelineCrowdStrikeNextGenSiemDestination); crowdstrike != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineCrowdStrikeNextGenSiemDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineCrowdStrikeNextGenSiemDestination.GetInputs())
			destBlock.CrowdStrikeNextGenSiemDestination = append(destBlock.CrowdStrikeNextGenSiemDestination, crowdstrike)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if databricks := observability_pipeline.FlattenDatabricksZerobusDestination(ctx, d.ObservabilityPipelineDatabricksZerobusDestination); databricks != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineDatabricksZerobusDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineDatabricksZerobusDestination.GetInputs())
			destBlock.DatabricksZerobusDestination = append(destBlock.DatabricksZerobusDestination, databricks)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if splunkMetrics := observability_pipeline.FlattenSplunkHECMetricsDestination(d.ObservabilityPipelineSplunkHecMetricsDestination); splunkMetrics != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineSplunkHecMetricsDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineSplunkHecMetricsDestination.GetInputs())
			destBlock.SplunkHecMetricsDestination = append(destBlock.SplunkHecMetricsDestination, splunkMetrics)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if otel := observability_pipeline.FlattenOpentelemetryDestination(d.ObservabilityPipelineOpentelemetryDestination); otel != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineOpentelemetryDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineOpentelemetryDestination.GetInputs())
			destBlock.OpentelemetryDestination = append(destBlock.OpentelemetryDestination, otel)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if ddTraces := observability_pipeline.FlattenDatadogTracesDestination(d.ObservabilityPipelineDatadogTracesDestination); ddTraces != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineDatadogTracesDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineDatadogTracesDestination.GetInputs())
			destBlock.DatadogTracesDestination = append(destBlock.DatadogTracesDestination, ddTraces)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if clickhouse := observability_pipeline.FlattenClickhouseDestination(ctx, d.ObservabilityPipelineClickhouseDestination); clickhouse != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineClickhouseDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineClickhouseDestination.GetInputs())
			destBlock.ClickhouseDestination = append(destBlock.ClickhouseDestination, clickhouse)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if cloudprem := observability_pipeline.FlattenCloudPremDestination(ctx, d.ObservabilityPipelineCloudPremDestination); cloudprem != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineCloudPremDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineCloudPremDestination.GetInputs())
			destBlock.CloudPremDestination = append(destBlock.CloudPremDestination, cloudprem)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if kafka := observability_pipeline.FlattenKafkaDestination(ctx, d.ObservabilityPipelineKafkaDestination); kafka != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelineKafkaDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelineKafkaDestination.GetInputs())
			destBlock.KafkaDestination = append(destBlock.KafkaDestination, kafka)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		} else if promRW := observability_pipeline.FlattenPrometheusRemoteWriteDestination(d.ObservabilityPipelinePrometheusRemoteWriteDestination); promRW != nil {
			destBlock.Id = types.StringValue(d.ObservabilityPipelinePrometheusRemoteWriteDestination.GetId())
			destBlock.Inputs, _ = types.ListValueFrom(ctx, types.StringType, d.ObservabilityPipelinePrometheusRemoteWriteDestination.GetInputs())
			destBlock.PrometheusRemoteWriteDestination = append(destBlock.PrometheusRemoteWriteDestination, promRW)
			outCfg.Destinations = append(outCfg.Destinations, destBlock)
		}
	}

	state.Config = []configModel{outCfg}
}

// ---------- Sources ----------

func flattenDatadogAgentSource(src *datadogV2.ObservabilityPipelineDatadogAgentSource) *datadogAgentSourceModel {
	if src == nil {
		return nil
	}
	out := &datadogAgentSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}
	return out
}

func expandDatadogAgentSource(src *datadogAgentSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	agent := datadogV2.NewObservabilityPipelineDatadogAgentSourceWithDefaults()
	agent.SetId(id)
	if !src.AddressKey.IsNull() {
		agent.SetAddressKey(src.AddressKey.ValueString())
	}
	agent.Tls = observability_pipeline.ExpandTls(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineDatadogAgentSource: agent,
	}
}

func flattenKafkaSource(src *datadogV2.ObservabilityPipelineKafkaSource) *kafkaSourceModel {
	if src == nil {
		return nil
	}
	out := &kafkaSourceModel{
		GroupId: types.StringValue(src.GetGroupId()),
	}
	if v, ok := src.GetBootstrapServersKeyOk(); ok {
		out.BootstrapServersKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}

	// Topics is required by the API (always present, even if empty)
	// Initialize as empty slice to preserve [] vs null distinction
	topics := []types.String{}
	for _, topic := range src.GetTopics() {
		topics = append(topics, types.StringValue(topic))
	}
	out.Topics = topics
	if sasl, ok := src.GetSaslOk(); ok {
		saslModel := kafkaSourceSaslModel{
			Mechanism: types.StringValue(string(sasl.GetMechanism())),
		}
		if v, ok := sasl.GetUsernameKeyOk(); ok {
			saslModel.UsernameKey = types.StringValue(*v)
		}
		if v, ok := sasl.GetPasswordKeyOk(); ok {
			saslModel.PasswordKey = types.StringValue(*v)
		}
		out.Sasl = []kafkaSourceSaslModel{saslModel}
	}
	for _, opt := range src.GetLibrdkafkaOptions() {
		out.LibrdkafkaOptions = append(out.LibrdkafkaOptions, librdkafkaOptionModel{
			Name:  types.StringValue(opt.Name),
			Value: types.StringValue(opt.Value),
		})
	}
	return out
}

func expandKafkaSource(src *kafkaSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	source := datadogV2.NewObservabilityPipelineKafkaSourceWithDefaults()
	source.SetId(id)
	if !src.BootstrapServersKey.IsNull() {
		source.SetBootstrapServersKey(src.BootstrapServersKey.ValueString())
	}
	source.SetGroupId(src.GroupId.ValueString())
	// Initialize as empty slice, not nil, to ensure it serializes as [] not null
	topics := []string{}
	for _, t := range src.Topics {
		topics = append(topics, t.ValueString())
	}
	source.SetTopics(topics)

	source.Tls = observability_pipeline.ExpandTls(src.Tls)

	if len(src.Sasl) > 0 {
		sasl := src.Sasl[0]
		mechanism, _ := datadogV2.NewObservabilityPipelineKafkaSaslMechanismFromValue(sasl.Mechanism.ValueString())
		if mechanism != nil {
			saslConfig := datadogV2.ObservabilityPipelineKafkaSasl{}
			saslConfig.SetMechanism(*mechanism)
			if !sasl.UsernameKey.IsNull() {
				saslConfig.SetUsernameKey(sasl.UsernameKey.ValueString())
			}
			if !sasl.PasswordKey.IsNull() {
				saslConfig.SetPasswordKey(sasl.PasswordKey.ValueString())
			}
			source.SetSasl(saslConfig)
		}
	}

	if len(src.LibrdkafkaOptions) > 0 {
		opts := []datadogV2.ObservabilityPipelineKafkaLibrdkafkaOption{}
		for _, opt := range src.LibrdkafkaOptions {
			opts = append(opts, datadogV2.ObservabilityPipelineKafkaLibrdkafkaOption{
				Name:  opt.Name.ValueString(),
				Value: opt.Value.ValueString(),
			})
		}
		source.SetLibrdkafkaOptions(opts)
	}

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineKafkaSource: source,
	}
}

// ---------- Processors ----------

// createProcessorModel creates a processorModel with common fields populated
// This function could be removed once we move `processorModel` to `processor_common.go`
// and split all processor types into their own files.
func createProcessorModel(proc observability_pipeline.BaseProcessor) *processorModel {
	displayName, _ := proc.GetDisplayNameOk()
	return &processorModel{
		Id:          types.StringValue(proc.GetId()),
		Enabled:     types.BoolValue(proc.GetEnabled()),
		Include:     types.StringValue(proc.GetInclude()),
		DisplayName: types.StringPointerValue(displayName),
	}
}

func flattenFilterProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineFilterProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	// Filter processor has no processor-specific fields, only common fields
	model.FilterProcessor = append(model.FilterProcessor, &filterProcessorModel{})
	return model
}

// flattenProcessorGroup converts a processor group from API model to Terraform model
func flattenProcessorGroup(ctx context.Context, group *datadogV2.ObservabilityPipelineConfigProcessorGroup) *processorGroupModel {
	if group == nil {
		return nil
	}

	inputs, _ := types.ListValueFrom(ctx, types.StringType, group.GetInputs())

	var processorsList []*processorModel
	processors := group.GetProcessors()
	for _, p := range processors {
		var procModel *processorModel

		if p.ObservabilityPipelineFilterProcessor != nil {
			procModel = flattenFilterProcessor(ctx, p.ObservabilityPipelineFilterProcessor)
		} else if p.ObservabilityPipelineParseJSONProcessor != nil {
			procModel = flattenParseJsonProcessor(ctx, p.ObservabilityPipelineParseJSONProcessor)
		} else if p.ObservabilityPipelineAddFieldsProcessor != nil {
			procModel = flattenAddFieldsProcessor(ctx, p.ObservabilityPipelineAddFieldsProcessor)
		} else if p.ObservabilityPipelineRenameFieldsProcessor != nil {
			procModel = flattenRenameFieldsProcessor(ctx, p.ObservabilityPipelineRenameFieldsProcessor)
		} else if p.ObservabilityPipelineRemoveFieldsProcessor != nil {
			procModel = flattenRemoveFieldsProcessor(ctx, p.ObservabilityPipelineRemoveFieldsProcessor)
		} else if p.ObservabilityPipelineQuotaProcessor != nil {
			procModel = flattenQuotaProcessor(ctx, p.ObservabilityPipelineQuotaProcessor)
		} else if p.ObservabilityPipelineSensitiveDataScannerProcessor != nil {
			procModel = flattenSensitiveDataScannerProcessor(ctx, p.ObservabilityPipelineSensitiveDataScannerProcessor)
		} else if p.ObservabilityPipelineGenerateMetricsProcessor != nil {
			procModel = flattenGenerateDatadogMetricsProcessor(ctx, p.ObservabilityPipelineGenerateMetricsProcessor)
		} else if p.ObservabilityPipelineParseGrokProcessor != nil {
			procModel = flattenParseGrokProcessor(ctx, p.ObservabilityPipelineParseGrokProcessor)
		} else if p.ObservabilityPipelineSampleProcessor != nil {
			procModel = flattenSampleProcessor(ctx, p.ObservabilityPipelineSampleProcessor)
		} else if p.ObservabilityPipelineDedupeProcessor != nil {
			procModel = flattenDedupeProcessor(ctx, p.ObservabilityPipelineDedupeProcessor)
		} else if p.ObservabilityPipelineReduceProcessor != nil {
			procModel = flattenReduceProcessor(ctx, p.ObservabilityPipelineReduceProcessor)
		} else if p.ObservabilityPipelineThrottleProcessor != nil {
			procModel = flattenThrottleProcessor(ctx, p.ObservabilityPipelineThrottleProcessor)
		} else if p.ObservabilityPipelineAddEnvVarsProcessor != nil {
			procModel = flattenAddEnvVarsProcessor(ctx, p.ObservabilityPipelineAddEnvVarsProcessor)
		} else if p.ObservabilityPipelineEnrichmentTableProcessor != nil {
			procModel = flattenEnrichmentTableProcessor(ctx, p.ObservabilityPipelineEnrichmentTableProcessor)
		} else if p.ObservabilityPipelineOcsfMapperProcessor != nil {
			procModel = flattenOcsfMapperProcessor(ctx, p.ObservabilityPipelineOcsfMapperProcessor)
		} else if p.ObservabilityPipelineDatadogTagsProcessor != nil {
			procModel = flattenDatadogTagsProcessor(ctx, p.ObservabilityPipelineDatadogTagsProcessor)
		} else if p.ObservabilityPipelineCustomProcessor != nil {
			procModel = flattenCustomProcessor(ctx, p.ObservabilityPipelineCustomProcessor)
		} else if p.ObservabilityPipelineAddHostnameProcessor != nil {
			procModel = flattenAddHostnameProcessor(ctx, p.ObservabilityPipelineAddHostnameProcessor)
		} else if p.ObservabilityPipelineParseXMLProcessor != nil {
			procModel = flattenParseXMLProcessor(ctx, p.ObservabilityPipelineParseXMLProcessor)
		} else if p.ObservabilityPipelineSplitArrayProcessor != nil {
			procModel = flattenSplitArrayProcessor(ctx, p.ObservabilityPipelineSplitArrayProcessor)
		} else if p.ObservabilityPipelineMetricTagsProcessor != nil {
			procModel = flattenMetricTagsProcessor(ctx, p.ObservabilityPipelineMetricTagsProcessor)
		} else if p.ObservabilityPipelineGenerateMetricsV2Processor != nil {
			procModel = flattenGenerateMetricsV2Processor(ctx, p.ObservabilityPipelineGenerateMetricsV2Processor)
		} else if p.ObservabilityPipelineAddMetricTagsProcessor != nil {
			procModel = flattenAddMetricTagsProcessor(ctx, p.ObservabilityPipelineAddMetricTagsProcessor)
		} else if p.ObservabilityPipelineAggregateProcessor != nil {
			procModel = flattenAggregateProcessor(ctx, p.ObservabilityPipelineAggregateProcessor)
		} else if p.ObservabilityPipelineRenameMetricTagsProcessor != nil {
			procModel = flattenRenameMetricTagsProcessor(ctx, p.ObservabilityPipelineRenameMetricTagsProcessor)
		} else if p.ObservabilityPipelineTagCardinalityLimitProcessor != nil {
			procModel = flattenTagCardinalityLimitProcessor(ctx, p.ObservabilityPipelineTagCardinalityLimitProcessor)
		} else if p.ObservabilityPipelineMetricEnrichmentTableProcessor != nil {
			procModel = flattenMetricEnrichmentTableProcessor(ctx, p.ObservabilityPipelineMetricEnrichmentTableProcessor)
		} else if p.ObservabilityPipelineSpikeProtectionProcessor != nil {
			procModel = flattenSpikeProtectionProcessor(ctx, p.ObservabilityPipelineSpikeProtectionProcessor)
		}

		if procModel != nil {
			processorsList = append(processorsList, procModel)
		}
	}

	out := &processorGroupModel{
		Id:         types.StringValue(group.GetId()),
		Enabled:    types.BoolValue(group.GetEnabled()),
		Include:    types.StringValue(group.GetInclude()),
		Inputs:     inputs,
		Processors: processorsList,
	}
	if group.DisplayName != nil {
		out.DisplayName = types.StringValue(group.GetDisplayName())
	}
	return out
}

// expandProcessorGroup converts a processor group from Terraform model to API model
func expandProcessorGroup(ctx context.Context, group *processorGroupModel) datadogV2.ObservabilityPipelineConfigProcessorGroup {
	apiGroup := datadogV2.NewObservabilityPipelineConfigProcessorGroupWithDefaults()

	// Set group-level fields
	apiGroup.SetId(group.Id.ValueString())
	apiGroup.SetEnabled(group.Enabled.ValueBool())
	apiGroup.SetInclude(group.Include.ValueString())
	if !group.DisplayName.IsNull() {
		apiGroup.SetDisplayName(group.DisplayName.ValueString())
	}
	var inputs []string
	group.Inputs.ElementsAs(ctx, &inputs, false)
	apiGroup.SetInputs(inputs)

	// Process the nested processors and get all items
	var processorItems []datadogV2.ObservabilityPipelineConfigProcessorItem
	for _, processor := range group.Processors {
		items := expandProcessorTypes(ctx, processor)
		processorItems = append(processorItems, items...)
	}
	if len(processorItems) > 0 {
		apiGroup.SetProcessors(processorItems)
	}

	return *apiGroup
}

// expandProcessorTypes converts the processor types model to a list of processor items
// Uses the processor-level id, enabled, include, and display_name for all processors in the group
func expandProcessorTypes(ctx context.Context, processor *processorModel) []datadogV2.ObservabilityPipelineConfigProcessorItem {
	var items []datadogV2.ObservabilityPipelineConfigProcessorItem

	// Create common fields struct to pass to all expand functions
	var displayName *string
	if !processor.DisplayName.IsNull() {
		dn := processor.DisplayName.ValueString()
		displayName = &dn
	}
	common := observability_pipeline.BaseProcessorFields{
		Id:          processor.Id.ValueString(),
		Enabled:     processor.Enabled.ValueBool(),
		Include:     processor.Include.ValueString(),
		DisplayName: displayName,
	}

	// Check each processor type and expand if present
	for _, p := range processor.FilterProcessor {
		items = append(items, expandFilterProcessorItem(ctx, common, p))
	}
	for _, p := range processor.ParseJsonProcessor {
		items = append(items, expandParseJsonProcessorItem(ctx, common, p))
	}
	for _, p := range processor.AddFieldsProcessor {
		items = append(items, expandAddFieldsProcessorItem(ctx, common, p))
	}
	for _, p := range processor.RenameFieldsProcessor {
		items = append(items, expandRenameFieldsProcessorItem(ctx, common, p))
	}
	for _, p := range processor.RemoveFieldsProcessor {
		items = append(items, expandRemoveFieldsProcessorItem(ctx, common, p))
	}
	for _, p := range processor.QuotaProcessor {
		items = append(items, expandQuotaProcessorItem(ctx, common, p))
	}
	for _, p := range processor.DedupeProcessor {
		items = append(items, expandDedupeProcessorItem(ctx, common, p))
	}
	for _, p := range processor.ReduceProcessor {
		items = append(items, expandReduceProcessorItem(ctx, common, p))
	}
	for _, p := range processor.ThrottleProcessor {
		items = append(items, expandThrottleProcessorItem(ctx, common, p))
	}
	for _, p := range processor.AddEnvVarsProcessor {
		items = append(items, expandAddEnvVarsProcessorItem(ctx, common, p))
	}
	for _, p := range processor.EnrichmentTableProcessor {
		items = append(items, expandEnrichmentTableProcessorItem(ctx, common, p))
	}
	for _, p := range processor.OcsfMapperProcessor {
		items = append(items, expandOcsfMapperProcessorItem(ctx, common, p))
	}
	for _, p := range processor.ParseGrokProcessor {
		items = append(items, observability_pipeline.ExpandParseGrokProcessor(common, p))
	}
	for _, p := range processor.SampleProcessor {
		items = append(items, expandSampleProcessorItem(ctx, common, p))
	}
	for _, p := range processor.GenerateMetricsProcessor {
		items = append(items, expandGenerateMetricsProcessorItem(ctx, common, p))
	}
	for _, p := range processor.SensitiveDataScannerProcessor {
		items = append(items, expandSensitiveDataScannerProcessorItem(ctx, common, p))
	}
	for _, p := range processor.CustomProcessor {
		items = append(items, observability_pipeline.ExpandCustomProcessor(common, p))
	}
	for _, p := range processor.DatadogTagsProcessor {
		items = append(items, observability_pipeline.ExpandDatadogTagsProcessor(common, p))
	}
	for _, p := range processor.AddHostnameProcessor {
		items = append(items, expandAddHostnameProcessorItem(ctx, common, p))
	}
	for _, p := range processor.ParseXMLProcessor {
		items = append(items, expandParseXMLProcessorItem(ctx, common, p))
	}
	for _, p := range processor.SplitArrayProcessor {
		items = append(items, expandSplitArrayProcessorItem(ctx, common, p))
	}
	for _, p := range processor.MetricTagsProcessor {
		items = append(items, expandMetricTagsProcessorItem(ctx, common, p))
	}
	for _, p := range processor.GenerateMetricsV2Processor {
		items = append(items, expandGenerateMetricsV2ProcessorItem(ctx, common, p))
	}
	for _, p := range processor.AddMetricTagsProcessor {
		items = append(items, observability_pipeline.ExpandAddMetricTagsProcessor(common, p))
	}
	for _, p := range processor.AggregateProcessor {
		items = append(items, observability_pipeline.ExpandAggregateProcessor(common, p))
	}
	for _, p := range processor.RenameMetricTagsProcessor {
		items = append(items, observability_pipeline.ExpandRenameMetricTagsProcessor(common, p))
	}
	for _, p := range processor.TagCardinalityLimitProcessor {
		items = append(items, observability_pipeline.ExpandTagCardinalityLimitProcessor(common, p))
	}
	for _, p := range processor.MetricEnrichmentTableProcessor {
		items = append(items, observability_pipeline.ExpandMetricEnrichmentTableProcessor(common, p))
	}
	for _, p := range processor.SpikeProtectionProcessor {
		items = append(items, observability_pipeline.ExpandSpikeProtectionProcessor(common, p))
	}

	return items
}

func expandFilterProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *filterProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineFilterProcessorWithDefaults()
	common.ApplyTo(proc)

	return datadogV2.ObservabilityPipelineFilterProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func flattenParseJsonProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineParseJSONProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	model.ParseJsonProcessor = append(model.ParseJsonProcessor, &parseJsonProcessorModel{
		Field: types.StringValue(src.Field),
	})
	return model
}

func expandParseJsonProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *parseJsonProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineParseJSONProcessorWithDefaults()
	common.ApplyTo(proc)
	proc.SetField(src.Field.ValueString())

	return datadogV2.ObservabilityPipelineParseJSONProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func flattenAddFieldsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineAddFieldsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	addFields := &addFieldsProcessor{}
	for _, f := range src.Fields {
		addFields.Fields = append(addFields.Fields, fieldValue{
			Name:  types.StringValue(f.Name),
			Value: types.StringValue(f.Value),
		})
	}
	model.AddFieldsProcessor = append(model.AddFieldsProcessor, addFields)
	return model
}

func flattenRenameFieldsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineRenameFieldsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	renameFields := &renameFieldsProcessorModel{}
	for _, f := range src.Fields {
		renameFields.Fields = append(renameFields.Fields, renameFieldItemModel{
			Source:         types.StringValue(f.Source),
			Destination:    types.StringValue(f.Destination),
			PreserveSource: types.BoolValue(f.PreserveSource),
		})
	}
	model.RenameFieldsProcessor = append(model.RenameFieldsProcessor, renameFields)
	return model
}

func flattenRemoveFieldsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineRemoveFieldsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	// Use nil slice for optional fields - only populate if non-empty to preserve null in state
	var fields []types.String
	for _, f := range src.Fields {
		fields = append(fields, types.StringValue(f))
	}
	fieldList, _ := types.ListValueFrom(ctx, types.StringType, fields)
	model.RemoveFieldsProcessor = append(model.RemoveFieldsProcessor, &removeFieldsProcessorModel{
		Fields: fieldList,
	})
	return model
}

func flattenQuotaProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineQuotaProcessor) *processorModel {
	if src == nil {
		return nil
	}

	model := createProcessorModel(src)

	limit := src.GetLimit()
	// PartitionFields is optional - only populate if present to distinguish null from []
	var partitionFields []types.String
	if pf, ok := src.GetPartitionFieldsOk(); ok {
		partitionFields = []types.String{}
		for _, p := range *pf {
			partitionFields = append(partitionFields, types.StringValue(p))
		}
	}

	quota := &quotaProcessorModel{
		Name: types.StringValue(src.GetName()),
		Limit: []quotaLimitModel{
			{
				Enforce: types.StringValue(string(limit.GetEnforce())),
				Limit:   types.Int64Value(limit.GetLimit()),
			},
		},
		PartitionFields: partitionFields,
	}

	if dropEvents, ok := src.GetDropEventsOk(); ok && dropEvents != nil {
		quota.DropEvents = types.BoolPointerValue(dropEvents)
	}

	if ignoreMissing, ok := src.GetIgnoreWhenMissingPartitionsOk(); ok {
		quota.IgnoreWhenMissingPartitions = types.BoolPointerValue(ignoreMissing)
	}

	if overflowAction, ok := src.GetOverflowActionOk(); ok {
		quota.OverflowAction = types.StringValue(string(*overflowAction))
	}

	if tooManyBucketsAction, ok := src.GetTooManyBucketsActionOk(); ok {
		quota.TooManyBucketsAction = types.StringValue(string(*tooManyBucketsAction))
	}

	for _, o := range src.GetOverrides() {
		override := quotaOverrideModel{
			Limit: []quotaLimitModel{
				{
					Enforce: types.StringValue(string(o.Limit.GetEnforce())),
					Limit:   types.Int64Value(o.Limit.GetLimit()),
				},
			},
		}
		for _, f := range o.GetFields() {
			override.Fields = append(override.Fields, fieldValue{
				Name:  types.StringValue(f.Name),
				Value: types.StringValue(f.Value),
			})
		}
		quota.Overrides = append(quota.Overrides, override)
	}

	model.QuotaProcessor = append(model.QuotaProcessor, quota)
	return model
}

func flattenSensitiveDataScannerProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineSensitiveDataScannerProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	scanner := &sensitiveDataScannerProcessorModel{}
	for _, rule := range src.GetRules() {
		r := sensitiveDataScannerProcessorRule{
			Name: types.StringValue(rule.GetName()),
		}
		// Tags is optional - only populate if present to distinguish null from []
		if tags, ok := rule.GetTagsOk(); ok {
			tagsList := []types.String{}
			for _, t := range *tags {
				tagsList = append(tagsList, types.StringValue(t))
			}
			r.Tags = tagsList
		}

		if ko := rule.KeywordOptions; ko != nil {
			// Keywords is required by the API (always present, even if empty)
			// Initialize as empty slice to preserve [] vs null distinction
			keywords := []types.String{}
			for _, k := range ko.GetKeywords() {
				keywords = append(keywords, types.StringValue(k))
			}
			r.KeywordOptions = []sensitiveDataScannerProcessorKeywordOptions{
				{
					Keywords:  keywords,
					Proximity: types.Int64Value(ko.GetProximity()),
				},
			}
		}

		// Flatten Pattern
		if pattern, ok := rule.GetPatternOk(); ok {
			outPattern := sensitiveDataScannerProcessorPattern{}
			if pattern.ObservabilityPipelineSensitiveDataScannerProcessorCustomPattern != nil {
				options := pattern.ObservabilityPipelineSensitiveDataScannerProcessorCustomPattern.GetOptions()
				outPattern.Custom = []sensitiveDataScannerCustomPattern{
					{
						Rule: types.StringValue(options.GetRule()),
					},
				}
				if desc, ok := options.GetDescriptionOk(); ok {
					outPattern.Custom[0].Description = types.StringPointerValue(desc)
				}
			}
			if pattern.ObservabilityPipelineSensitiveDataScannerProcessorLibraryPattern != nil {
				options := pattern.ObservabilityPipelineSensitiveDataScannerProcessorLibraryPattern.GetOptions()
				outPattern.Library = []sensitiveDataScannerLibraryPattern{
					{
						Id: types.StringValue(options.GetId()),
					},
				}
				if desc, ok := options.GetDescriptionOk(); ok {
					outPattern.Library[0].Description = types.StringPointerValue(desc)
				}
				if useKw, ok := options.GetUseRecommendedKeywordsOk(); ok {
					outPattern.Library[0].UseRecommendedKeywords = types.BoolPointerValue(useKw)
				}
			}
			r.Pattern = append(r.Pattern, outPattern)
		}
		// Flatten Scope
		scope := rule.GetScope()
		outScope := sensitiveDataScannerProcessorScope{}
		if scope.ObservabilityPipelineSensitiveDataScannerProcessorScopeInclude != nil {
			options := scope.ObservabilityPipelineSensitiveDataScannerProcessorScopeInclude.GetOptions()
			// Fields is required by the API (always present, even if empty)
			// Initialize as empty slice to preserve [] vs null distinction
			fields := []types.String{}
			for _, f := range options.GetFields() {
				fields = append(fields, types.StringValue(f))
			}
			outScope.Include = []sensitiveDataScannerScopeOptions{
				{
					Fields: fields,
				},
			}
		}
		if scope.ObservabilityPipelineSensitiveDataScannerProcessorScopeExclude != nil {
			options := scope.ObservabilityPipelineSensitiveDataScannerProcessorScopeExclude.GetOptions()
			// Fields is required by the API (always present, even if empty)
			// Initialize as empty slice to preserve [] vs null distinction
			fields := []types.String{}
			for _, f := range options.GetFields() {
				fields = append(fields, types.StringValue(f))
			}
			outScope.Exclude = []sensitiveDataScannerScopeOptions{
				{
					Fields: fields,
				},
			}
		}
		if scope.ObservabilityPipelineSensitiveDataScannerProcessorScopeAll != nil {
			all := true
			outScope.All = &all
		}
		r.Scope = append(r.Scope, outScope)

		// Flatten OnMatch
		onMatch := rule.GetOnMatch()
		outOnMatch := sensitiveDataScannerProcessorAction{}
		if onMatch.ObservabilityPipelineSensitiveDataScannerProcessorActionRedact != nil {
			options := onMatch.ObservabilityPipelineSensitiveDataScannerProcessorActionRedact.GetOptions()
			outOnMatch.Redact = []sensitiveDataScannerRedactAction{
				{
					Replace: types.StringValue(options.GetReplace()),
				},
			}
		}
		if onMatch.ObservabilityPipelineSensitiveDataScannerProcessorActionHash != nil {
			outOnMatch.Hash = []sensitiveDataScannerHashAction{
				{},
			}
		}
		if onMatch.ObservabilityPipelineSensitiveDataScannerProcessorActionPartialRedact != nil {
			options := onMatch.ObservabilityPipelineSensitiveDataScannerProcessorActionPartialRedact.GetOptions()
			outOnMatch.PartialRedact = []sensitiveDataScannerPartialRedactAction{
				{
					Characters: types.Int64Value(options.GetCharacters()),
					Direction:  types.StringValue(string(options.GetDirection())),
				},
			}
		}
		r.OnMatch = append(r.OnMatch, outOnMatch)

		scanner.Rules = append(scanner.Rules, r)
	}
	model.SensitiveDataScannerProcessor = append(model.SensitiveDataScannerProcessor, scanner)
	return model
}

func flattenGenerateDatadogMetricsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineGenerateMetricsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	genMetrics := &generateMetricsProcessorModel{}
	for _, metric := range src.GetMetrics() {
		groupByList, _ := types.ListValueFrom(ctx, types.StringType, metric.GetGroupBy())
		m := generatedMetricModel{
			Name:       types.StringValue(metric.GetName()),
			Include:    types.StringValue(metric.GetInclude()),
			MetricType: types.StringValue(string(metric.GetMetricType())),
			GroupBy:    groupByList,
		}
		// Handle value
		if metric.Value.ObservabilityPipelineGeneratedMetricIncrementByOne != nil {
			m.Value = []generatedMetricValue{
				{
					Strategy: types.StringValue("increment_by_one"),
				},
			}
		} else if metric.Value.ObservabilityPipelineGeneratedMetricIncrementByField != nil {
			m.Value = []generatedMetricValue{
				{
					Strategy: types.StringValue("increment_by_field"),
					Field:    types.StringValue(metric.Value.ObservabilityPipelineGeneratedMetricIncrementByField.GetField()),
				},
			}
		}
		genMetrics.Metrics = append(genMetrics.Metrics, m)
	}
	model.GenerateMetricsProcessor = append(model.GenerateMetricsProcessor, genMetrics)
	return model
}

func flattenParseGrokProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineParseGrokProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenParseGrokProcessor(src); f != nil {
		model.ParseGrokProcessor = append(model.ParseGrokProcessor, f)
	}
	return model
}

func flattenSampleProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineSampleProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	sample := &sampleProcessorModel{}
	if percentage, ok := src.GetPercentageOk(); ok {
		sample.Percentage = types.Float64PointerValue(percentage)
	}
	// Use nil slice for optional fields - only populate if non-empty to preserve null in state
	var groupBy []types.String
	for _, g := range src.GetGroupBy() {
		groupBy = append(groupBy, types.StringValue(g))
	}
	sample.GroupBy = groupBy
	model.SampleProcessor = append(model.SampleProcessor, sample)
	return model
}

func flattenDedupeProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineDedupeProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	// Fields is required by the API (always present, even if empty)
	// Initialize as empty slice to preserve [] vs null distinction
	fields := []types.String{}
	for _, f := range src.GetFields() {
		fields = append(fields, types.StringValue(f))
	}
	model.DedupeProcessor = append(model.DedupeProcessor, &dedupeProcessorModel{
		Fields: fields,
		Mode:   types.StringValue(string(src.GetMode())),
	})
	return model
}

func flattenReduceProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineReduceProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	// GroupBy is required by the API (always present, even if empty)
	// Initialize as empty slice to preserve [] vs null distinction
	groupBy := []types.String{}
	for _, g := range src.GetGroupBy() {
		groupBy = append(groupBy, types.StringValue(g))
	}

	reduce := &reduceProcessorModel{
		GroupBy: groupBy,
	}
	for _, strategy := range src.GetMergeStrategies() {
		reduce.MergeStrategies = append(reduce.MergeStrategies, mergeStrategyModel{
			Path:     types.StringValue(strategy.GetPath()),
			Strategy: types.StringValue(string(strategy.GetStrategy())),
		})
	}
	model.ReduceProcessor = append(model.ReduceProcessor, reduce)
	return model
}

func flattenThrottleProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineThrottleProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	// Use nil slice for optional fields - only populate if non-empty to preserve null in state
	var groupBy []types.String
	for _, g := range src.GetGroupBy() {
		groupBy = append(groupBy, types.StringValue(g))
	}
	model.ThrottleProcessor = append(model.ThrottleProcessor, &throttleProcessorModel{
		Threshold: types.Int64Value(src.GetThreshold()),
		Window:    types.Float64Value(src.GetWindow()),
		GroupBy:   groupBy,
	})
	return model
}

func flattenAddEnvVarsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineAddEnvVarsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	envVars := &addEnvVarsProcessorModel{}
	for _, v := range src.GetVariables() {
		envVars.Variables = append(envVars.Variables, envVarMappingModel{
			Field: types.StringValue(v.GetField()),
			Name:  types.StringValue(v.GetName()),
		})
	}
	model.AddEnvVarsProcessor = append(model.AddEnvVarsProcessor, envVars)
	return model
}

func flattenEnrichmentTableProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineEnrichmentTableProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	enrichment := &enrichmentTableProcessorModel{
		Target: types.StringValue(src.GetTarget()),
	}
	if src.File != nil {
		enrichment.File = []enrichmentFileModel{
			{
				Path: types.StringValue(src.File.GetPath()),
				Encoding: []fileEncodingModel{
					{
						Type:            types.StringValue(string(src.File.Encoding.GetType())),
						Delimiter:       types.StringValue(src.File.Encoding.GetDelimiter()),
						IncludesHeaders: types.BoolValue(src.File.Encoding.GetIncludesHeaders()),
					},
				},
			},
		}
		for _, k := range src.File.GetKey() {
			var fieldModels []fileKeyItemFieldModel
			kField := k.GetField()
			switch v := kField.GetActualInstance().(type) {
			case *string:
				fieldModels = []fileKeyItemFieldModel{{StringPath: types.StringValue(*v)}}
			case *datadogV2.ObservabilityPipelineEnrichmentTableFieldEventLookup:
				fieldModels = []fileKeyItemFieldModel{{Event: types.StringValue(v.Event)}}
			case *datadogV2.ObservabilityPipelineEnrichmentTableFieldVrlLookup:
				fieldModels = []fileKeyItemFieldModel{{Vrl: types.StringValue(v.Vrl)}}
			case *datadogV2.ObservabilityPipelineEnrichmentTableFieldSecretLookup:
				fieldModels = []fileKeyItemFieldModel{{Secret: types.StringValue(v.Secret)}}
			}
			enrichment.File[0].Key = append(enrichment.File[0].Key, fileKeyItemModel{
				Column:     types.StringValue(k.GetColumn()),
				Comparison: types.StringValue(string(k.GetComparison())),
				Field:      fieldModels,
			})
		}
	}
	if src.Geoip != nil {
		enrichment.GeoIp = []enrichmentGeoIpModel{
			{
				KeyField: types.StringValue(src.Geoip.GetKeyField()),
				Locale:   types.StringValue(src.Geoip.GetLocale()),
				Path:     types.StringValue(src.Geoip.GetPath()),
			},
		}
	}
	if src.ReferenceTable != nil {
		refTableModel := enrichmentReferenceTableModel{
			KeyField: types.StringValue(src.ReferenceTable.GetKeyField()),
			TableId:  types.StringValue(src.ReferenceTable.GetTableId()),
		}
		if v, ok := src.ReferenceTable.GetAppKeyKeyOk(); ok {
			refTableModel.AppKeyKey = types.StringValue(*v)
		}
		if len(src.ReferenceTable.GetColumns()) > 0 {
			columnsList, _ := types.ListValueFrom(ctx, types.StringType, src.ReferenceTable.GetColumns())
			refTableModel.Columns = columnsList
		} else {
			refTableModel.Columns = types.ListNull(types.StringType)
		}
		enrichment.ReferenceTable = []enrichmentReferenceTableModel{refTableModel}
	}
	model.EnrichmentTableProcessor = append(model.EnrichmentTableProcessor, enrichment)
	return model
}

func flattenOcsfMapperProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineOcsfMapperProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	ocsf := &ocsfMapperProcessorModel{}
	if val, ok := src.GetKeepUnmatchedOk(); ok {
		ocsf.KeepUnmatched = types.BoolPointerValue(val)
	}
	for _, mapping := range src.GetMappings() {
		m := ocsfMappingModel{
			Include: types.StringValue(mapping.GetInclude()),
		}
		if mapping.Mapping.ObservabilityPipelineOcsfMappingLibrary != nil {
			m.LibraryMapping = types.StringValue(string(*mapping.Mapping.ObservabilityPipelineOcsfMappingLibrary))
		}
		if mapping.Mapping.ObservabilityPipelineOcsfMappingCustom != nil {
			m.CustomMapping = []ocsfMappingCustomModel{flattenOcsfMappingCustom(mapping.Mapping.ObservabilityPipelineOcsfMappingCustom)}
		}
		ocsf.Mapping = append(ocsf.Mapping, m)
	}
	model.OcsfMapperProcessor = append(model.OcsfMapperProcessor, ocsf)
	return model
}

func flattenOcsfMappingCustom(src *datadogV2.ObservabilityPipelineOcsfMappingCustom) ocsfMappingCustomModel {
	out := ocsfMappingCustomModel{}
	if src == nil {
		return out
	}
	out.Version = types.Int64Value(src.GetVersion())
	meta := src.GetMetadata()
	profiles := make([]types.String, 0, len(meta.GetProfiles()))
	for _, p := range meta.GetProfiles() {
		profiles = append(profiles, types.StringValue(p))
	}
	out.Metadata = []ocsfMappingCustomMetadataModel{{
		Class:    types.StringValue(meta.GetClass()),
		Version:  types.StringValue(meta.GetVersion()),
		Profiles: profiles,
	}}
	for _, fm := range src.GetMapping() {
		out.Mapping = append(out.Mapping, flattenOcsfMappingCustomFieldMapping(&fm))
	}
	return out
}

func flattenOcsfMappingCustomFieldMapping(src *datadogV2.ObservabilityPipelineOcsfMappingCustomFieldMapping) ocsfMappingCustomFieldMappingModel {
	out := ocsfMappingCustomFieldMappingModel{}
	if src == nil {
		return out
	}
	out.Dest = types.StringValue(src.GetDest())
	if v, ok := src.GetSourceOk(); ok && v != nil {
		if s, ok := (*v).(string); ok {
			out.Source = types.StringValue(s)
		}
	}
	if v, ok := src.GetSourcesOk(); ok && v != nil {
		if sl, ok := (*v).([]interface{}); ok {
			sources := make([]types.String, 0, len(sl))
			for _, s := range sl {
				if str, ok := s.(string); ok {
					sources = append(sources, types.StringValue(str))
				}
			}
			out.Sources = sources
		}
	}
	if v, ok := src.GetValueOk(); ok && v != nil {
		if s, ok := (*v).(string); ok {
			out.Value = types.StringValue(s)
		}
	}
	if v, ok := src.GetDefaultOk(); ok && v != nil {
		if s, ok := (*v).(string); ok {
			out.Default = types.StringValue(s)
		}
	}
	if lookup, ok := src.GetLookupOk(); ok && lookup != nil {
		out.Lookup = []ocsfMappingCustomLookupModel{flattenOcsfMappingCustomLookup(lookup)}
	}
	return out
}

func flattenOcsfMappingCustomLookup(src *datadogV2.ObservabilityPipelineOcsfMappingCustomLookup) ocsfMappingCustomLookupModel {
	out := ocsfMappingCustomLookupModel{}
	if src == nil {
		return out
	}
	if v, ok := src.GetDefaultOk(); ok && v != nil {
		if s, ok := (*v).(string); ok {
			out.Default = types.StringValue(s)
		}
	}
	for _, e := range src.GetTable() {
		out.Table = append(out.Table, flattenOcsfMappingCustomLookupTableEntry(&e))
	}
	return out
}

func flattenOcsfMappingCustomLookupTableEntry(src *datadogV2.ObservabilityPipelineOcsfMappingCustomLookupTableEntry) ocsfMappingCustomLookupTableEntryModel {
	out := ocsfMappingCustomLookupTableEntryModel{}
	if src == nil {
		return out
	}
	if v, ok := src.GetContainsOk(); ok && v != nil {
		out.Contains = types.StringValue(*v)
	}
	if v, ok := src.GetEqualsOk(); ok && v != nil {
		if s, ok := (*v).(string); ok {
			out.Equals = types.StringValue(s)
		}
	}
	if v, ok := src.GetEqualsSourceOk(); ok && v != nil {
		out.EqualsSource = types.StringValue(*v)
	}
	if v, ok := src.GetMatchesOk(); ok && v != nil {
		out.Matches = types.StringValue(*v)
	}
	if v, ok := src.GetNotMatchesOk(); ok && v != nil {
		out.NotMatches = types.StringValue(*v)
	}
	if v, ok := src.GetValueOk(); ok && v != nil {
		if s, ok := (*v).(string); ok {
			out.Value = types.StringValue(s)
		}
	}
	return out
}

func flattenDatadogTagsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineDatadogTagsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenDatadogTagsProcessor(src); f != nil {
		model.DatadogTagsProcessor = append(model.DatadogTagsProcessor, f)
	}
	return model
}

func flattenAddMetricTagsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineAddMetricTagsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenAddMetricTagsProcessor(src); f != nil {
		model.AddMetricTagsProcessor = append(model.AddMetricTagsProcessor, f)
	}
	return model
}

func flattenAggregateProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineAggregateProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenAggregateProcessor(src); f != nil {
		model.AggregateProcessor = append(model.AggregateProcessor, f)
	}
	return model
}

func flattenRenameMetricTagsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineRenameMetricTagsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenRenameMetricTagsProcessor(src); f != nil {
		model.RenameMetricTagsProcessor = append(model.RenameMetricTagsProcessor, f)
	}
	return model
}

func flattenTagCardinalityLimitProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineTagCardinalityLimitProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenTagCardinalityLimitProcessor(src); f != nil {
		model.TagCardinalityLimitProcessor = append(model.TagCardinalityLimitProcessor, f)
	}
	return model
}

func flattenSpikeProtectionProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineSpikeProtectionProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenSpikeProtectionProcessor(src); f != nil {
		model.SpikeProtectionProcessor = append(model.SpikeProtectionProcessor, f)
	}
	return model
}

func flattenMetricEnrichmentTableProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineMetricEnrichmentTableProcessor) *processorModel {
	base, f := observability_pipeline.FlattenMetricEnrichmentTableProcessor(src)
	if base == nil {
		return nil
	}
	model := createProcessorModel(base)
	model.MetricEnrichmentTableProcessor = append(model.MetricEnrichmentTableProcessor, f)
	return model
}

func flattenCustomProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineCustomProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	if f := observability_pipeline.FlattenCustomProcessor(src); f != nil {
		model.CustomProcessor = append(model.CustomProcessor, f)
	}
	return model
}

func expandAddFieldsProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *addFieldsProcessor) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineAddFieldsProcessorWithDefaults()
	common.ApplyTo(proc)

	var fields []datadogV2.ObservabilityPipelineFieldValue
	for _, f := range src.Fields {
		fields = append(fields, datadogV2.ObservabilityPipelineFieldValue{
			Name:  f.Name.ValueString(),
			Value: f.Value.ValueString(),
		})
	}
	proc.SetFields(fields)

	return datadogV2.ObservabilityPipelineAddFieldsProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandRenameFieldsProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *renameFieldsProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineRenameFieldsProcessorWithDefaults()
	common.ApplyTo(proc)

	var fields []datadogV2.ObservabilityPipelineRenameFieldsProcessorField
	for _, f := range src.Fields {
		fields = append(fields, datadogV2.ObservabilityPipelineRenameFieldsProcessorField{
			Source:         f.Source.ValueString(),
			Destination:    f.Destination.ValueString(),
			PreserveSource: f.PreserveSource.ValueBool(),
		})
	}
	proc.SetFields(fields)

	return datadogV2.ObservabilityPipelineRenameFieldsProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandRemoveFieldsProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *removeFieldsProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineRemoveFieldsProcessorWithDefaults()
	common.ApplyTo(proc)

	var fields []string
	src.Fields.ElementsAs(ctx, &fields, false)
	proc.SetFields(fields)

	return datadogV2.ObservabilityPipelineRemoveFieldsProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandQuotaProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *quotaProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineQuotaProcessorWithDefaults()
	common.ApplyTo(proc)
	proc.SetName(src.Name.ValueString())

	if !src.DropEvents.IsNull() {
		proc.SetDropEvents(src.DropEvents.ValueBool())
	}

	if !src.IgnoreWhenMissingPartitions.IsNull() {
		proc.SetIgnoreWhenMissingPartitions(src.IgnoreWhenMissingPartitions.ValueBool())
	}

	// Only set partition_fields if user specified them in config (to distinguish null from [])
	if src.PartitionFields != nil {
		partitions := []string{}
		for _, p := range src.PartitionFields {
			partitions = append(partitions, p.ValueString())
		}
		proc.SetPartitionFields(partitions)
	}

	if len(src.Limit) > 0 {
		proc.SetLimit(datadogV2.ObservabilityPipelineQuotaProcessorLimit{
			Enforce: datadogV2.ObservabilityPipelineQuotaProcessorLimitEnforceType(src.Limit[0].Enforce.ValueString()),
			Limit:   src.Limit[0].Limit.ValueInt64(),
		})
	}

	if !src.OverflowAction.IsNull() {
		proc.SetOverflowAction(datadogV2.ObservabilityPipelineQuotaProcessorOverflowAction(src.OverflowAction.ValueString()))
	}

	if !src.TooManyBucketsAction.IsNull() {
		proc.SetTooManyBucketsAction(datadogV2.ObservabilityPipelineQuotaProcessorOverflowAction(src.TooManyBucketsAction.ValueString()))
	}

	var overrides []datadogV2.ObservabilityPipelineQuotaProcessorOverride
	for _, o := range src.Overrides {
		override := datadogV2.ObservabilityPipelineQuotaProcessorOverride{
			Limit: datadogV2.ObservabilityPipelineQuotaProcessorLimit{
				Enforce: datadogV2.ObservabilityPipelineQuotaProcessorLimitEnforceType(o.Limit[0].Enforce.ValueString()),
				Limit:   o.Limit[0].Limit.ValueInt64(),
			},
		}
		var fields []datadogV2.ObservabilityPipelineFieldValue
		for _, f := range o.Fields {
			fields = append(fields, datadogV2.ObservabilityPipelineFieldValue{
				Name:  f.Name.ValueString(),
				Value: f.Value.ValueString(),
			})
		}
		override.SetFields(fields)
		overrides = append(overrides, override)
	}
	proc.SetOverrides(overrides)

	return datadogV2.ObservabilityPipelineQuotaProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandDedupeProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *dedupeProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineDedupeProcessorWithDefaults()
	common.ApplyTo(proc)

	// Initialize as empty slice, not nil, to ensure it serializes as [] not null
	fields := []string{}
	for _, f := range src.Fields {
		fields = append(fields, f.ValueString())
	}
	proc.SetFields(fields)
	proc.SetMode(datadogV2.ObservabilityPipelineDedupeProcessorMode(src.Mode.ValueString()))

	return datadogV2.ObservabilityPipelineDedupeProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandReduceProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *reduceProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineReduceProcessorWithDefaults()
	common.ApplyTo(proc)

	// Initialize as empty slice, not nil, to ensure it serializes as [] not null
	groupBy := []string{}
	for _, g := range src.GroupBy {
		groupBy = append(groupBy, g.ValueString())
	}
	proc.SetGroupBy(groupBy)

	var strategies []datadogV2.ObservabilityPipelineReduceProcessorMergeStrategy
	for _, s := range src.MergeStrategies {
		strategies = append(strategies, datadogV2.ObservabilityPipelineReduceProcessorMergeStrategy{
			Path:     s.Path.ValueString(),
			Strategy: datadogV2.ObservabilityPipelineReduceProcessorMergeStrategyStrategy(s.Strategy.ValueString()),
		})
	}
	proc.SetMergeStrategies(strategies)

	return datadogV2.ObservabilityPipelineReduceProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandThrottleProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *throttleProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineThrottleProcessorWithDefaults()
	common.ApplyTo(proc)
	proc.SetThreshold(src.Threshold.ValueInt64())
	proc.SetWindow(src.Window.ValueFloat64())

	// Initialize as empty slice, not nil, to ensure it serializes as [] not null
	groupBy := []string{}
	for _, g := range src.GroupBy {
		groupBy = append(groupBy, g.ValueString())
	}
	if len(groupBy) > 0 {
		proc.SetGroupBy(groupBy)
	}

	return datadogV2.ObservabilityPipelineThrottleProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandAddEnvVarsProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *addEnvVarsProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineAddEnvVarsProcessorWithDefaults()
	common.ApplyTo(proc)

	var vars []datadogV2.ObservabilityPipelineAddEnvVarsProcessorVariable
	for _, v := range src.Variables {
		vars = append(vars, datadogV2.ObservabilityPipelineAddEnvVarsProcessorVariable{
			Field: v.Field.ValueString(),
			Name:  v.Name.ValueString(),
		})
	}
	proc.SetVariables(vars)

	return datadogV2.ObservabilityPipelineAddEnvVarsProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandEnrichmentTableProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *enrichmentTableProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineEnrichmentTableProcessorWithDefaults()
	common.ApplyTo(proc)
	proc.SetTarget(src.Target.ValueString())

	if len(src.File) > 0 {
		file := datadogV2.ObservabilityPipelineEnrichmentTableFile{
			Path: src.File[0].Path.ValueString(),
		}

		file.Encoding = datadogV2.ObservabilityPipelineEnrichmentTableFileEncoding{
			Type:            datadogV2.ObservabilityPipelineEnrichmentTableFileEncodingType(src.File[0].Encoding[0].Type.ValueString()),
			Delimiter:       src.File[0].Encoding[0].Delimiter.ValueString(),
			IncludesHeaders: src.File[0].Encoding[0].IncludesHeaders.ValueBool(),
		}

		// Set empty schema list - required by API
		file.Schema = []datadogV2.ObservabilityPipelineEnrichmentTableFileSchemaItems{}

		for _, k := range src.File[0].Key {
			var apiField datadogV2.ObservabilityPipelineEnrichmentTableFileKeyItemField
			if len(k.Field) > 0 {
				f := k.Field[0]
				switch {
				case !f.StringPath.IsNull() && f.StringPath.ValueString() != "":
					v := f.StringPath.ValueString()
					apiField = datadogV2.ObservabilityPipelineEnrichmentTableFieldStringPathAsObservabilityPipelineEnrichmentTableFileKeyItemField(&v)
				case !f.Event.IsNull() && f.Event.ValueString() != "":
					apiField = datadogV2.ObservabilityPipelineEnrichmentTableFieldEventLookupAsObservabilityPipelineEnrichmentTableFileKeyItemField(
						&datadogV2.ObservabilityPipelineEnrichmentTableFieldEventLookup{Event: f.Event.ValueString()},
					)
				case !f.Vrl.IsNull() && f.Vrl.ValueString() != "":
					apiField = datadogV2.ObservabilityPipelineEnrichmentTableFieldVrlLookupAsObservabilityPipelineEnrichmentTableFileKeyItemField(
						&datadogV2.ObservabilityPipelineEnrichmentTableFieldVrlLookup{Vrl: f.Vrl.ValueString()},
					)
				case !f.Secret.IsNull() && f.Secret.ValueString() != "":
					apiField = datadogV2.ObservabilityPipelineEnrichmentTableFieldSecretLookupAsObservabilityPipelineEnrichmentTableFileKeyItemField(
						&datadogV2.ObservabilityPipelineEnrichmentTableFieldSecretLookup{Secret: f.Secret.ValueString()},
					)
				}
			}
			file.Key = append(file.Key, datadogV2.ObservabilityPipelineEnrichmentTableFileKeyItems{
				Column:     k.Column.ValueString(),
				Comparison: datadogV2.ObservabilityPipelineEnrichmentTableFileKeyItemsComparison(k.Comparison.ValueString()),
				Field:      apiField,
			})
		}

		proc.SetFile(file)
	}

	if len(src.GeoIp) > 0 {
		geoip := datadogV2.ObservabilityPipelineEnrichmentTableGeoIp{
			KeyField: src.GeoIp[0].KeyField.ValueString(),
			Locale:   src.GeoIp[0].Locale.ValueString(),
			Path:     src.GeoIp[0].Path.ValueString(),
		}
		proc.SetGeoip(geoip)
	}

	if len(src.ReferenceTable) > 0 {
		refTable := datadogV2.ObservabilityPipelineEnrichmentTableReferenceTable{
			KeyField: src.ReferenceTable[0].KeyField.ValueString(),
			TableId:  src.ReferenceTable[0].TableId.ValueString(),
		}
		if !src.ReferenceTable[0].AppKeyKey.IsNull() {
			refTable.SetAppKeyKey(src.ReferenceTable[0].AppKeyKey.ValueString())
		}
		if !src.ReferenceTable[0].Columns.IsNull() && !src.ReferenceTable[0].Columns.IsUnknown() {
			var columns []string
			src.ReferenceTable[0].Columns.ElementsAs(ctx, &columns, false)
			refTable.Columns = columns
		}
		proc.ReferenceTable = &refTable
	}

	return datadogV2.ObservabilityPipelineEnrichmentTableProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandOcsfMapperProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *ocsfMapperProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineOcsfMapperProcessorWithDefaults()
	common.ApplyTo(proc)

	var mappings []datadogV2.ObservabilityPipelineOcsfMapperProcessorMapping
	for _, m := range src.Mapping {
		var mapping datadogV2.ObservabilityPipelineOcsfMapperProcessorMappingMapping
		if len(m.CustomMapping) > 0 {
			custom := expandOcsfMappingCustom(&m.CustomMapping[0])
			mapping = datadogV2.ObservabilityPipelineOcsfMappingCustomAsObservabilityPipelineOcsfMapperProcessorMappingMapping(custom)
		} else {
			libMapping := datadogV2.ObservabilityPipelineOcsfMappingLibrary(m.LibraryMapping.ValueString())
			mapping = datadogV2.ObservabilityPipelineOcsfMappingLibraryAsObservabilityPipelineOcsfMapperProcessorMappingMapping(&libMapping)
		}
		mappings = append(mappings, datadogV2.ObservabilityPipelineOcsfMapperProcessorMapping{
			Include: m.Include.ValueString(),
			Mapping: mapping,
		})
	}
	proc.SetMappings(mappings)

	if !src.KeepUnmatched.IsNull() && !src.KeepUnmatched.IsUnknown() {
		proc.SetKeepUnmatched(src.KeepUnmatched.ValueBool())
	}

	return datadogV2.ObservabilityPipelineOcsfMapperProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandOcsfMappingCustom(src *ocsfMappingCustomModel) *datadogV2.ObservabilityPipelineOcsfMappingCustom {
	if src == nil {
		return nil
	}
	out := datadogV2.NewObservabilityPipelineOcsfMappingCustomWithDefaults()
	out.SetVersion(src.Version.ValueInt64())

	if len(src.Metadata) > 0 {
		meta := datadogV2.NewObservabilityPipelineOcsfMappingCustomMetadataWithDefaults()
		meta.SetClass(src.Metadata[0].Class.ValueString())
		meta.SetVersion(src.Metadata[0].Version.ValueString())
		if len(src.Metadata[0].Profiles) > 0 {
			profiles := make([]string, 0, len(src.Metadata[0].Profiles))
			for _, p := range src.Metadata[0].Profiles {
				profiles = append(profiles, p.ValueString())
			}
			meta.SetProfiles(profiles)
		}
		out.SetMetadata(*meta)
	}

	var fieldMappings []datadogV2.ObservabilityPipelineOcsfMappingCustomFieldMapping
	for _, fm := range src.Mapping {
		fieldMappings = append(fieldMappings, *expandOcsfMappingCustomFieldMapping(&fm))
	}
	out.SetMapping(fieldMappings)

	return out
}

func expandOcsfMappingCustomFieldMapping(src *ocsfMappingCustomFieldMappingModel) *datadogV2.ObservabilityPipelineOcsfMappingCustomFieldMapping {
	if src == nil {
		return nil
	}
	out := datadogV2.NewObservabilityPipelineOcsfMappingCustomFieldMappingWithDefaults()
	out.SetDest(src.Dest.ValueString())

	if !src.Source.IsNull() && !src.Source.IsUnknown() {
		out.SetSource(src.Source.ValueString())
	}
	if len(src.Sources) > 0 {
		sources := make([]interface{}, 0, len(src.Sources))
		for _, s := range src.Sources {
			sources = append(sources, s.ValueString())
		}
		out.SetSources(sources)
	}
	if !src.Value.IsNull() && !src.Value.IsUnknown() {
		out.SetValue(src.Value.ValueString())
	}
	if !src.Default.IsNull() && !src.Default.IsUnknown() {
		out.SetDefault(src.Default.ValueString())
	}
	if len(src.Lookup) > 0 {
		out.SetLookup(*expandOcsfMappingCustomLookup(&src.Lookup[0]))
	}
	return out
}

func expandOcsfMappingCustomLookup(src *ocsfMappingCustomLookupModel) *datadogV2.ObservabilityPipelineOcsfMappingCustomLookup {
	if src == nil {
		return nil
	}
	out := datadogV2.NewObservabilityPipelineOcsfMappingCustomLookupWithDefaults()
	if !src.Default.IsNull() && !src.Default.IsUnknown() {
		out.SetDefault(src.Default.ValueString())
	}
	if len(src.Table) > 0 {
		var table []datadogV2.ObservabilityPipelineOcsfMappingCustomLookupTableEntry
		for _, e := range src.Table {
			table = append(table, *expandOcsfMappingCustomLookupTableEntry(&e))
		}
		out.SetTable(table)
	}
	return out
}

func expandOcsfMappingCustomLookupTableEntry(src *ocsfMappingCustomLookupTableEntryModel) *datadogV2.ObservabilityPipelineOcsfMappingCustomLookupTableEntry {
	if src == nil {
		return nil
	}
	out := datadogV2.NewObservabilityPipelineOcsfMappingCustomLookupTableEntryWithDefaults()
	if !src.Contains.IsNull() && !src.Contains.IsUnknown() {
		out.SetContains(src.Contains.ValueString())
	}
	if !src.Equals.IsNull() && !src.Equals.IsUnknown() {
		out.SetEquals(src.Equals.ValueString())
	}
	if !src.EqualsSource.IsNull() && !src.EqualsSource.IsUnknown() {
		out.SetEqualsSource(src.EqualsSource.ValueString())
	}
	if !src.Matches.IsNull() && !src.Matches.IsUnknown() {
		out.SetMatches(src.Matches.ValueString())
	}
	if !src.NotMatches.IsNull() && !src.NotMatches.IsUnknown() {
		out.SetNotMatches(src.NotMatches.ValueString())
	}
	if !src.Value.IsNull() && !src.Value.IsUnknown() {
		out.SetValue(src.Value.ValueString())
	}
	return out
}

func expandSampleProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *sampleProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineSampleProcessorWithDefaults()
	common.ApplyTo(proc)

	if !src.Percentage.IsNull() {
		proc.SetPercentage(src.Percentage.ValueFloat64())
	}

	// Only set group_by if there are values
	var groupBy []string
	for _, g := range src.GroupBy {
		groupBy = append(groupBy, g.ValueString())
	}
	if len(groupBy) > 0 {
		proc.SetGroupBy(groupBy)
	}

	return datadogV2.ObservabilityPipelineSampleProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandGenerateMetricsProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *generateMetricsProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineGenerateMetricsProcessorWithDefaults()
	common.ApplyTo(proc)

	var metrics []datadogV2.ObservabilityPipelineGeneratedMetric
	for _, m := range src.Metrics {
		// Initialize as empty slice, not nil, to ensure it serializes as [] not null
		groupBy := []string{}
		m.GroupBy.ElementsAs(ctx, &groupBy, false)

		val := datadogV2.ObservabilityPipelineMetricValue{}
		if len(m.Value) > 0 {
			switch m.Value[0].Strategy.ValueString() {
			case "increment_by_one":
				val.ObservabilityPipelineGeneratedMetricIncrementByOne = &datadogV2.ObservabilityPipelineGeneratedMetricIncrementByOne{
					Strategy: "increment_by_one",
				}
			case "increment_by_field":
				val.ObservabilityPipelineGeneratedMetricIncrementByField = &datadogV2.ObservabilityPipelineGeneratedMetricIncrementByField{
					Strategy: "increment_by_field",
					Field:    m.Value[0].Field.ValueString(),
				}
			}
		}

		metrics = append(metrics, datadogV2.ObservabilityPipelineGeneratedMetric{
			Name:       m.Name.ValueString(),
			Include:    m.Include.ValueString(),
			MetricType: datadogV2.ObservabilityPipelineGeneratedMetricMetricType(m.MetricType.ValueString()),
			Value:      val,
			GroupBy:    groupBy,
		})
	}
	proc.SetMetrics(metrics)

	return datadogV2.ObservabilityPipelineGenerateMetricsProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandSensitiveDataScannerProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *sensitiveDataScannerProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorWithDefaults()
	common.ApplyTo(proc)

	var rules []datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorRule
	for _, r := range src.Rules {
		rule := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorRuleWithDefaults()

		if !r.Name.IsNull() {
			rule.SetName(r.Name.ValueString())
		}

		// Only set tags if user specified them in config (to distinguish null from [])
		if r.Tags != nil {
			tags := []string{}
			for _, t := range r.Tags {
				tags = append(tags, t.ValueString())
			}
			rule.SetTags(tags)
		}

		if r.KeywordOptions != nil {
			ko := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorKeywordOptionsWithDefaults()
			// Initialize as empty slice, not nil, to ensure it serializes as [] not null
			keywords := []string{}
			for _, k := range r.KeywordOptions[0].Keywords {
				keywords = append(keywords, k.ValueString())
			}
			ko.SetKeywords(keywords)
			if !r.KeywordOptions[0].Proximity.IsNull() {
				ko.SetProximity(r.KeywordOptions[0].Proximity.ValueInt64())
			}
			rule.SetKeywordOptions(*ko)
		}

		// Expand Pattern
		if len(r.Pattern) > 0 {
			tfPattern := r.Pattern[0]
			if len(tfPattern.Custom) > 0 {
				options := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorCustomPatternOptionsWithDefaults()
				options.SetRule(tfPattern.Custom[0].Rule.ValueString())
				if !tfPattern.Custom[0].Description.IsNull() {
					options.SetDescription(tfPattern.Custom[0].Description.ValueString())
				}
				customPattern := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorCustomPattern(
					*options,
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORCUSTOMPATTERNTYPE_CUSTOM,
				)
				pattern := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorCustomPatternAsObservabilityPipelineSensitiveDataScannerProcessorPattern(customPattern)
				rule.SetPattern(pattern)
			} else if len(tfPattern.Library) > 0 {
				options := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorLibraryPatternOptionsWithDefaults()
				options.SetId(tfPattern.Library[0].Id.ValueString())
				if !tfPattern.Library[0].Description.IsNull() {
					options.SetDescription(tfPattern.Library[0].Description.ValueString())
				}
				if !tfPattern.Library[0].UseRecommendedKeywords.IsNull() {
					options.SetUseRecommendedKeywords(tfPattern.Library[0].UseRecommendedKeywords.ValueBool())
				}
				libraryPattern := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorLibraryPattern(
					*options,
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORLIBRARYPATTERNTYPE_LIBRARY,
				)
				pattern := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorLibraryPatternAsObservabilityPipelineSensitiveDataScannerProcessorPattern(libraryPattern)
				rule.SetPattern(pattern)
			}
		}

		// Expand Scope
		if len(r.Scope) > 0 {
			tfScope := r.Scope[0]
			if tfScope.Include != nil {
				// Initialize as empty slice, not nil, to ensure it serializes as [] not null
				fields := []string{}
				for _, f := range tfScope.Include[0].Fields {
					fields = append(fields, f.ValueString())
				}
				options := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorScopeOptionsWithDefaults()
				options.SetFields(fields)
				scopeInclude := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorScopeInclude(
					*options,
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORSCOPEINCLUDETARGET_INCLUDE,
				)
				scope := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorScopeIncludeAsObservabilityPipelineSensitiveDataScannerProcessorScope(scopeInclude)
				rule.SetScope(scope)
			} else if len(tfScope.Exclude) > 0 {
				// Initialize as empty slice, not nil, to ensure it serializes as [] not null
				fields := []string{}
				for _, f := range tfScope.Exclude[0].Fields {
					fields = append(fields, f.ValueString())
				}
				options := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorScopeOptionsWithDefaults()
				options.SetFields(fields)
				scopeExclude := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorScopeExclude(
					*options,
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORSCOPEEXCLUDETARGET_EXCLUDE,
				)
				scope := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorScopeExcludeAsObservabilityPipelineSensitiveDataScannerProcessorScope(scopeExclude)
				rule.SetScope(scope)
			} else if tfScope.All != nil && *tfScope.All {
				scopeAll := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorScopeAll(
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORSCOPEALLTARGET_ALL,
				)
				scope := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorScopeAllAsObservabilityPipelineSensitiveDataScannerProcessorScope(scopeAll)
				rule.SetScope(scope)
			}
		}

		// Expand OnMatch
		if len(r.OnMatch) > 0 {
			tfOnMatch := r.OnMatch[0]
			if len(tfOnMatch.Redact) > 0 {
				options := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorActionRedactOptionsWithDefaults()
				options.SetReplace(tfOnMatch.Redact[0].Replace.ValueString())
				actionRedact := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorActionRedact(
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORACTIONREDACTACTION_REDACT,
					*options,
				)
				action := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorActionRedactAsObservabilityPipelineSensitiveDataScannerProcessorAction(actionRedact)
				rule.SetOnMatch(action)
			} else if tfOnMatch.Hash != nil {
				actionHash := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorActionHash(
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORACTIONHASHACTION_HASH,
				)
				action := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorActionHashAsObservabilityPipelineSensitiveDataScannerProcessorAction(actionHash)
				rule.SetOnMatch(action)
			} else if len(tfOnMatch.PartialRedact) > 0 {
				options := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorActionPartialRedactOptionsWithDefaults()
				options.SetCharacters(tfOnMatch.PartialRedact[0].Characters.ValueInt64())
				options.SetDirection(datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorActionPartialRedactOptionsDirection(tfOnMatch.PartialRedact[0].Direction.ValueString()))
				actionPartialRedact := datadogV2.NewObservabilityPipelineSensitiveDataScannerProcessorActionPartialRedact(
					datadogV2.OBSERVABILITYPIPELINESENSITIVEDATASCANNERPROCESSORACTIONPARTIALREDACTACTION_PARTIAL_REDACT,
					*options,
				)
				action := datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorActionPartialRedactAsObservabilityPipelineSensitiveDataScannerProcessorAction(actionPartialRedact)
				rule.SetOnMatch(action)
			}
		}

		rules = append(rules, *rule)
	}
	proc.SetRules(rules)

	return datadogV2.ObservabilityPipelineSensitiveDataScannerProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandAddHostnameProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *addHostnameProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineAddHostnameProcessorWithDefaults()
	common.ApplyTo(proc)

	return datadogV2.ObservabilityPipelineAddHostnameProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandParseXMLProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *parseXMLProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineParseXMLProcessorWithDefaults()
	common.ApplyTo(proc)

	proc.SetField(src.Field.ValueString())

	if !src.IncludeAttr.IsNull() {
		proc.SetIncludeAttr(src.IncludeAttr.ValueBool())
	}
	if !src.AlwaysUseTextKey.IsNull() {
		proc.SetAlwaysUseTextKey(src.AlwaysUseTextKey.ValueBool())
	}
	if !src.ParseNumber.IsNull() {
		proc.SetParseNumber(src.ParseNumber.ValueBool())
	}
	if !src.ParseBool.IsNull() {
		proc.SetParseBool(src.ParseBool.ValueBool())
	}
	if !src.ParseNull.IsNull() {
		proc.SetParseNull(src.ParseNull.ValueBool())
	}
	if !src.AttrPrefix.IsNull() {
		proc.SetAttrPrefix(src.AttrPrefix.ValueString())
	}
	if !src.TextKey.IsNull() {
		proc.SetTextKey(src.TextKey.ValueString())
	}

	return datadogV2.ObservabilityPipelineParseXMLProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func expandSplitArrayProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *splitArrayProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineSplitArrayProcessorWithDefaults()
	common.ApplyTo(proc)

	var arrays []datadogV2.ObservabilityPipelineSplitArrayProcessorArrayConfig
	for _, arr := range src.Arrays {
		arrays = append(arrays, datadogV2.ObservabilityPipelineSplitArrayProcessorArrayConfig{
			Include: arr.Include.ValueString(),
			Field:   arr.Field.ValueString(),
		})
	}
	proc.SetArrays(arrays)

	return datadogV2.ObservabilityPipelineSplitArrayProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func flattenAddHostnameProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineAddHostnameProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	model.AddHostnameProcessor = append(model.AddHostnameProcessor, &addHostnameProcessorModel{})
	return model
}

func flattenParseXMLProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineParseXMLProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	parseXML := &parseXMLProcessorModel{
		Field: types.StringValue(src.GetField()),
	}

	if val, ok := src.GetIncludeAttrOk(); ok {
		parseXML.IncludeAttr = types.BoolValue(*val)
	}
	if val, ok := src.GetAlwaysUseTextKeyOk(); ok {
		parseXML.AlwaysUseTextKey = types.BoolValue(*val)
	}
	if val, ok := src.GetParseNumberOk(); ok {
		parseXML.ParseNumber = types.BoolValue(*val)
	}
	if val, ok := src.GetParseBoolOk(); ok {
		parseXML.ParseBool = types.BoolValue(*val)
	}
	if val, ok := src.GetParseNullOk(); ok {
		parseXML.ParseNull = types.BoolValue(*val)
	}
	if val, ok := src.GetAttrPrefixOk(); ok {
		parseXML.AttrPrefix = types.StringValue(*val)
	}
	if val, ok := src.GetTextKeyOk(); ok {
		parseXML.TextKey = types.StringValue(*val)
	}

	model.ParseXMLProcessor = append(model.ParseXMLProcessor, parseXML)
	return model
}

func flattenSplitArrayProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineSplitArrayProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	splitArray := &splitArrayProcessorModel{}

	for _, arr := range src.GetArrays() {
		splitArray.Arrays = append(splitArray.Arrays, splitArrayConfigModel{
			Include: types.StringValue(arr.GetInclude()),
			Field:   types.StringValue(arr.GetField()),
		})
	}

	model.SplitArrayProcessor = append(model.SplitArrayProcessor, splitArray)
	return model
}
func flattenMetricTagsProcessor(ctx context.Context, src *datadogV2.ObservabilityPipelineMetricTagsProcessor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	metricTags := &metricTagsProcessorModel{}
	for _, rule := range src.GetRules() {
		var keys []types.String
		for _, k := range rule.GetKeys() {
			keys = append(keys, types.StringValue(k))
		}
		metricTags.Rules = append(metricTags.Rules, metricTagsProcessorRuleModel{
			Include: types.StringValue(rule.GetInclude()),
			Mode:    types.StringValue(string(rule.GetMode())),
			Action:  types.StringValue(string(rule.GetAction())),
			Keys:    keys,
		})
	}
	model.MetricTagsProcessor = append(model.MetricTagsProcessor, metricTags)
	return model
}

func expandMetricTagsProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *metricTagsProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineMetricTagsProcessorWithDefaults()
	common.ApplyTo(proc)

	var rules []datadogV2.ObservabilityPipelineMetricTagsProcessorRule
	for _, r := range src.Rules {
		rule := datadogV2.ObservabilityPipelineMetricTagsProcessorRule{
			Include: r.Include.ValueString(),
			Mode:    datadogV2.ObservabilityPipelineMetricTagsProcessorRuleMode(r.Mode.ValueString()),
			Action:  datadogV2.ObservabilityPipelineMetricTagsProcessorRuleAction(r.Action.ValueString()),
		}
		var keys []string
		for _, k := range r.Keys {
			keys = append(keys, k.ValueString())
		}
		rule.SetKeys(keys)
		rules = append(rules, rule)
	}
	proc.SetRules(rules)

	return datadogV2.ObservabilityPipelineMetricTagsProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

func flattenGenerateMetricsV2Processor(ctx context.Context, src *datadogV2.ObservabilityPipelineGenerateMetricsV2Processor) *processorModel {
	if src == nil {
		return nil
	}
	model := createProcessorModel(src)
	genMetrics := &generateMetricsV2ProcessorModel{
		EnabledMetricAggregation: types.BoolNull(),
	}
	if enabled, ok := src.GetEnabledMetricAggregationOk(); ok {
		genMetrics.EnabledMetricAggregation = types.BoolValue(*enabled)
	}
	for _, metric := range src.GetMetrics() {
		groupByList, _ := types.ListValueFrom(ctx, types.StringType, metric.GetGroupBy())
		m := generatedMetricModel{
			Name:       types.StringValue(metric.GetName()),
			Include:    types.StringValue(metric.GetInclude()),
			MetricType: types.StringValue(string(metric.GetMetricType())),
			GroupBy:    groupByList,
		}
		if metric.Value.ObservabilityPipelineGeneratedMetricIncrementByOne != nil {
			m.Value = []generatedMetricValue{
				{Strategy: types.StringValue("increment_by_one")},
			}
		} else if metric.Value.ObservabilityPipelineGeneratedMetricIncrementByField != nil {
			m.Value = []generatedMetricValue{
				{
					Strategy: types.StringValue("increment_by_field"),
					Field:    types.StringValue(metric.Value.ObservabilityPipelineGeneratedMetricIncrementByField.GetField()),
				},
			}
		}
		genMetrics.Metrics = append(genMetrics.Metrics, m)
	}
	model.GenerateMetricsV2Processor = append(model.GenerateMetricsV2Processor, genMetrics)
	return model
}

func expandGenerateMetricsV2ProcessorItem(ctx context.Context, common observability_pipeline.BaseProcessorFields, src *generateMetricsV2ProcessorModel) datadogV2.ObservabilityPipelineConfigProcessorItem {
	proc := datadogV2.NewObservabilityPipelineGenerateMetricsV2ProcessorWithDefaults()
	common.ApplyTo(proc)
	if !src.EnabledMetricAggregation.IsNull() && !src.EnabledMetricAggregation.IsUnknown() {
		proc.SetEnabledMetricAggregation(src.EnabledMetricAggregation.ValueBool())
	}

	var metrics []datadogV2.ObservabilityPipelineGeneratedMetric
	for _, m := range src.Metrics {
		groupBy := []string{}
		m.GroupBy.ElementsAs(ctx, &groupBy, false)

		val := datadogV2.ObservabilityPipelineMetricValue{}
		if len(m.Value) > 0 {
			switch m.Value[0].Strategy.ValueString() {
			case "increment_by_one":
				val.ObservabilityPipelineGeneratedMetricIncrementByOne = &datadogV2.ObservabilityPipelineGeneratedMetricIncrementByOne{
					Strategy: "increment_by_one",
				}
			case "increment_by_field":
				val.ObservabilityPipelineGeneratedMetricIncrementByField = &datadogV2.ObservabilityPipelineGeneratedMetricIncrementByField{
					Strategy: "increment_by_field",
					Field:    m.Value[0].Field.ValueString(),
				}
			}
		}

		metrics = append(metrics, datadogV2.ObservabilityPipelineGeneratedMetric{
			Name:       m.Name.ValueString(),
			Include:    m.Include.ValueString(),
			MetricType: datadogV2.ObservabilityPipelineGeneratedMetricMetricType(m.MetricType.ValueString()),
			Value:      val,
			GroupBy:    groupBy,
		})
	}
	proc.SetMetrics(metrics)

	return datadogV2.ObservabilityPipelineGenerateMetricsV2ProcessorAsObservabilityPipelineConfigProcessorItem(proc)
}

// ---------- Destinations ----------

func flattenDatadogLogsDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineDatadogLogsDestination) *datadogLogsDestinationModel {
	if src == nil {
		return nil
	}
	out := &datadogLogsDestinationModel{}

	if routes := src.GetRoutes(); len(routes) > 0 {
		out.Routes = make([]datadogLogsDestinationRouteModel, 0, len(routes))
		for _, route := range routes {
			routeModel := datadogLogsDestinationRouteModel{}

			routeModel.RouteId = types.StringValue(route.GetRouteId())
			routeModel.Name = types.StringNull()
			if value, ok := route.GetNameOk(); ok {
				routeModel.Name = types.StringValue(*value)
			}
			routeModel.Include = types.StringValue(route.GetInclude())
			routeModel.Site = types.StringValue(route.GetSite())
			routeModel.ApiKeyKey = types.StringValue(route.GetApiKeyKey())
			out.Routes = append(out.Routes, routeModel)
		}
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandDatadogLogsDestination(ctx context.Context, dest *destinationModel, src *datadogLogsDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	d := datadogV2.NewObservabilityPipelineDatadogLogsDestinationWithDefaults()
	d.SetId(dest.Id.ValueString())
	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	d.SetInputs(inputs)

	if len(src.Routes) > 0 {
		routes := make([]datadogV2.ObservabilityPipelineDatadogLogsDestinationRoute, 0, len(src.Routes))
		for _, route := range src.Routes {
			apiRoute := datadogV2.ObservabilityPipelineDatadogLogsDestinationRoute{}
			apiRoute.SetRouteId(route.RouteId.ValueString())
			if !route.Name.IsNull() && !route.Name.IsUnknown() {
				apiRoute.SetName(route.Name.ValueString())
			}
			apiRoute.SetInclude(route.Include.ValueString())
			apiRoute.SetSite(route.Site.ValueString())
			apiRoute.SetApiKeyKey(route.ApiKeyKey.ValueString())
			routes = append(routes, apiRoute)
		}

		d.SetRoutes(routes)
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			d.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineDatadogLogsDestination: d,
	}
}

func flattenDatadogMetricsDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineDatadogMetricsDestination) *datadogMetricsDestinationModel {
	if src == nil {
		return nil
	}
	out := &datadogMetricsDestinationModel{}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandDatadogMetricsDestination(ctx context.Context, dest *destinationModel, src *datadogMetricsDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	d := datadogV2.NewObservabilityPipelineDatadogMetricsDestinationWithDefaults()
	d.SetId(dest.Id.ValueString())
	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	d.SetInputs(inputs)

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			d.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineDatadogMetricsDestination: d,
	}
}

func expandHttpClientDestination(ctx context.Context, dest *destinationModel, src *httpClientDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	d := datadogV2.NewObservabilityPipelineHttpClientDestinationWithDefaults()
	d.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	d.SetInputs(inputs)

	d.SetEncoding(datadogV2.ObservabilityPipelineHttpClientDestinationEncoding(src.Encoding.ValueString()))
	if !src.TokenKey.IsNull() {
		d.SetTokenKey(src.TokenKey.ValueString())
	}
	if !src.PasswordKey.IsNull() {
		d.SetPasswordKey(src.PasswordKey.ValueString())
	}
	if !src.UriKey.IsNull() {
		d.SetUriKey(src.UriKey.ValueString())
	}
	if !src.UsernameKey.IsNull() {
		d.SetUsernameKey(src.UsernameKey.ValueString())
	}
	if !src.CustomKey.IsNull() {
		d.SetCustomKey(src.CustomKey.ValueString())
	}
	if !src.AuthStrategy.IsNull() {
		d.SetAuthStrategy(datadogV2.ObservabilityPipelineHttpClientDestinationAuthStrategy(src.AuthStrategy.ValueString()))
	}

	if len(src.Compression) > 0 {
		comp := datadogV2.ObservabilityPipelineHttpClientDestinationCompression{
			Algorithm: datadogV2.ObservabilityPipelineHttpClientDestinationCompressionAlgorithm(src.Compression[0].Algorithm.ValueString()),
		}
		d.SetCompression(comp)
	}

	d.Tls = observability_pipeline.ExpandClientTls(src.Tls)

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			d.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineHttpClientDestination: d,
	}
}

func flattenHttpClientDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineHttpClientDestination) *httpClientDestinationModel {
	if src == nil {
		return nil
	}

	out := &httpClientDestinationModel{
		Encoding: types.StringValue(string(src.GetEncoding())),
	}
	if v, ok := src.GetTokenKeyOk(); ok {
		out.TokenKey = types.StringValue(*v)
	}
	if v, ok := src.GetPasswordKeyOk(); ok {
		out.PasswordKey = types.StringValue(*v)
	}
	if v, ok := src.GetUriKeyOk(); ok {
		out.UriKey = types.StringValue(*v)
	}
	if v, ok := src.GetUsernameKeyOk(); ok {
		out.UsernameKey = types.StringValue(*v)
	}
	if v, ok := src.GetCustomKeyOk(); ok {
		out.CustomKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenClientTls(src.Tls)
	}

	if auth, ok := src.GetAuthStrategyOk(); ok {
		out.AuthStrategy = types.StringValue(string(*auth))
	}

	if comp, ok := src.GetCompressionOk(); ok {
		out.Compression = []httpClientDestinationCompressionModel{
			{
				Algorithm: types.StringValue(string(comp.GetAlgorithm())),
			},
		}
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandFluentdSource(src *fluentdSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	source := datadogV2.NewObservabilityPipelineFluentdSourceWithDefaults()
	source.SetId(id)
	if !src.AddressKey.IsNull() {
		source.SetAddressKey(src.AddressKey.ValueString())
	}
	source.Tls = observability_pipeline.ExpandMtlsServerTls(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineFluentdSource: source,
	}
}

func expandFluentBitSource(src *fluentBitSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	source := datadogV2.NewObservabilityPipelineFluentBitSourceWithDefaults()
	source.SetId(id)
	if !src.AddressKey.IsNull() {
		source.SetAddressKey(src.AddressKey.ValueString())
	}
	if src.Tls != nil {
		source.Tls = observability_pipeline.ExpandMtlsServerTls(src.Tls)
	}

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineFluentBitSource: source,
	}
}

func flattenFluentdSource(src *datadogV2.ObservabilityPipelineFluentdSource) *fluentdSourceModel {
	if src == nil {
		return nil
	}

	out := &fluentdSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTls(src.Tls)
	}

	return out
}

func flattenFluentBitSource(src *datadogV2.ObservabilityPipelineFluentBitSource) *fluentBitSourceModel {
	if src == nil {
		return nil
	}

	out := &fluentBitSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTls(src.Tls)
	}

	return out
}

func decodingSchema() schema.StringAttribute {
	return schema.StringAttribute{
		Required:    true,
		Description: "The decoding format used to interpret incoming logs.",
		Validators: []validator.String{
			stringvalidator.OneOf("json", "gelf", "syslog", "bytes"),
		},
	}
}

func expandHttpServerSource(src *httpServerSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	s := datadogV2.NewObservabilityPipelineHttpServerSourceWithDefaults()
	s.SetId(id)
	if !src.AddressKey.IsNull() {
		s.SetAddressKey(src.AddressKey.ValueString())
	}
	s.SetAuthStrategy(datadogV2.ObservabilityPipelineHttpServerSourceAuthStrategy(src.AuthStrategy.ValueString()))
	s.SetDecoding(datadogV2.ObservabilityPipelineDecoding(src.Decoding.ValueString()))
	if !src.PasswordKey.IsNull() {
		s.SetPasswordKey(src.PasswordKey.ValueString())
	}
	if !src.UsernameKey.IsNull() {
		s.SetUsernameKey(src.UsernameKey.ValueString())
	}
	if len(src.ValidTokens) > 0 {
		s.SetValidTokens(expandHttpServerValidTokens(src.ValidTokens))
	}
	s.Tls = observability_pipeline.ExpandMtlsServerTlsWithClientIdentity(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineHttpServerSource: s,
	}
}

func flattenHttpServerSource(src *datadogV2.ObservabilityPipelineHttpServerSource) *httpServerSourceModel {
	if src == nil {
		return nil
	}

	out := &httpServerSourceModel{
		AuthStrategy: types.StringValue(string(src.GetAuthStrategy())),
		Decoding:     types.StringValue(string(src.GetDecoding())),
	}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if v, ok := src.GetPasswordKeyOk(); ok {
		out.PasswordKey = types.StringValue(*v)
	}
	if v, ok := src.GetUsernameKeyOk(); ok {
		out.UsernameKey = types.StringValue(*v)
	}
	if tokens, ok := src.GetValidTokensOk(); ok && tokens != nil {
		out.ValidTokens = flattenHttpServerValidTokens(*tokens)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTlsWithClientIdentity(src.Tls)
	}

	return out
}

func expandSplunkHecSource(src *splunkHecSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	s := datadogV2.NewObservabilityPipelineSplunkHecSourceWithDefaults()
	s.SetId(id)
	if !src.AddressKey.IsNull() {
		s.SetAddressKey(src.AddressKey.ValueString())
	}
	if !src.StoreHecToken.IsNull() {
		s.SetStoreHecToken(src.StoreHecToken.ValueBool())
	}
	if len(src.ValidTokens) > 0 {
		s.SetValidTokens(expandSplunkHecValidTokens(src.ValidTokens))
	}
	if src.Tls != nil {
		s.Tls = observability_pipeline.ExpandMtlsServerTlsWithClientIdentity(src.Tls)
	}

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineSplunkHecSource: s,
	}
}

func flattenSplunkHecSource(src *datadogV2.ObservabilityPipelineSplunkHecSource) *splunkHecSourceModel {
	if src == nil {
		return nil
	}

	out := &splunkHecSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if src.HasStoreHecToken() {
		out.StoreHecToken = types.BoolValue(src.GetStoreHecToken())
	}
	if tokens, ok := src.GetValidTokensOk(); ok && tokens != nil {
		out.ValidTokens = flattenSplunkHecValidTokens(*tokens)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTlsWithClientIdentity(src.Tls)
	}

	return out
}

func expandSplunkHecValidTokens(src []splunkHecValidTokenModel) []datadogV2.ObservabilityPipelineSplunkHecSourceValidToken {
	out := make([]datadogV2.ObservabilityPipelineSplunkHecSourceValidToken, 0, len(src))
	for _, t := range src {
		token := datadogV2.NewObservabilityPipelineSplunkHecSourceValidTokenWithDefaults()
		token.SetTokenKey(t.TokenKey.ValueString())
		if !t.Enabled.IsNull() && !t.Enabled.IsUnknown() {
			token.SetEnabled(t.Enabled.ValueBool())
		}
		if len(t.FieldToAdd) > 0 {
			token.SetFieldToAdd(expandValidTokenFieldToAdd(&t.FieldToAdd[0]))
		}
		out = append(out, *token)
	}
	return out
}

func flattenSplunkHecValidTokens(src []datadogV2.ObservabilityPipelineSplunkHecSourceValidToken) []splunkHecValidTokenModel {
	out := make([]splunkHecValidTokenModel, 0, len(src))
	for _, t := range src {
		model := splunkHecValidTokenModel{
			TokenKey: types.StringValue(t.GetTokenKey()),
			Enabled:  types.BoolValue(t.GetEnabled()),
		}
		if fa, ok := t.GetFieldToAddOk(); ok && fa != nil {
			model.FieldToAdd = []validTokenFieldToAddModel{flattenValidTokenFieldToAdd(fa)}
		}
		out = append(out, model)
	}
	return out
}

func expandHttpServerValidTokens(src []httpServerValidTokenModel) []datadogV2.ObservabilityPipelineHttpServerSourceValidToken {
	out := make([]datadogV2.ObservabilityPipelineHttpServerSourceValidToken, 0, len(src))
	for _, t := range src {
		token := datadogV2.NewObservabilityPipelineHttpServerSourceValidTokenWithDefaults()
		token.SetTokenKey(t.TokenKey.ValueString())
		if !t.Enabled.IsNull() && !t.Enabled.IsUnknown() {
			token.SetEnabled(t.Enabled.ValueBool())
		}
		if len(t.FieldToAdd) > 0 {
			token.SetFieldToAdd(expandValidTokenFieldToAdd(&t.FieldToAdd[0]))
		}
		if len(t.PathToToken) > 0 {
			token.SetPathToToken(expandHttpServerValidTokenPathToToken(&t.PathToToken[0]))
		}
		out = append(out, *token)
	}
	return out
}

func flattenHttpServerValidTokens(src []datadogV2.ObservabilityPipelineHttpServerSourceValidToken) []httpServerValidTokenModel {
	out := make([]httpServerValidTokenModel, 0, len(src))
	for _, t := range src {
		model := httpServerValidTokenModel{
			TokenKey: types.StringValue(t.GetTokenKey()),
			Enabled:  types.BoolValue(t.GetEnabled()),
		}
		if fa, ok := t.GetFieldToAddOk(); ok && fa != nil {
			model.FieldToAdd = []validTokenFieldToAddModel{flattenValidTokenFieldToAdd(fa)}
		}
		if pt, ok := t.GetPathToTokenOk(); ok && pt != nil {
			if mapped := flattenHttpServerValidTokenPathToToken(pt); mapped != nil {
				model.PathToToken = []httpServerValidTokenPathToTokenModel{*mapped}
			}
		}
		out = append(out, model)
	}
	return out
}

func expandValidTokenFieldToAdd(src *validTokenFieldToAddModel) datadogV2.ObservabilityPipelineSourceValidTokenFieldToAdd {
	return datadogV2.ObservabilityPipelineSourceValidTokenFieldToAdd{
		Key:   src.Key.ValueString(),
		Value: src.Value.ValueString(),
	}
}

func flattenValidTokenFieldToAdd(src *datadogV2.ObservabilityPipelineSourceValidTokenFieldToAdd) validTokenFieldToAddModel {
	return validTokenFieldToAddModel{
		Key:   types.StringValue(src.GetKey()),
		Value: types.StringValue(src.GetValue()),
	}
}

func expandHttpServerValidTokenPathToToken(src *httpServerValidTokenPathToTokenModel) datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToToken {
	if !src.Header.IsNull() && src.Header.ValueString() != "" {
		header := datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToTokenHeader{
			Header: src.Header.ValueString(),
		}
		return datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToTokenHeaderAsObservabilityPipelineHttpServerSourceValidTokenPathToToken(&header)
	}
	location := datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToTokenLocation(src.Location.ValueString())
	return datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToTokenLocationAsObservabilityPipelineHttpServerSourceValidTokenPathToToken(&location)
}

func flattenHttpServerValidTokenPathToToken(src *datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToToken) *httpServerValidTokenPathToTokenModel {
	switch v := src.GetActualInstance().(type) {
	case *datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToTokenLocation:
		return &httpServerValidTokenPathToTokenModel{
			Location: types.StringValue(string(*v)),
		}
	case *datadogV2.ObservabilityPipelineHttpServerSourceValidTokenPathToTokenHeader:
		return &httpServerValidTokenPathToTokenModel{
			Header: types.StringValue(v.Header),
		}
	}
	return nil
}

func validTokenFieldToAddSchema() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "An optional metadata field attached to every event authenticated by the token. Both `key` and `value` must match `^[A-Za-z0-9_]+$`.",
		Validators: []validator.List{
			listvalidator.SizeAtMost(1),
		},
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"key": schema.StringAttribute{
					Required:    true,
					Description: "The metadata field name to add to incoming events.",
				},
				"value": schema.StringAttribute{
					Required:    true,
					Description: "The metadata field value to add to incoming events.",
				},
			},
		},
	}
}

func httpServerValidTokenPathToTokenSchema() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "Specifies where the worker extracts the token from the incoming HTTP request. Set either `location` for a built-in source or `header` to read it from a request header.",
		Validators: []validator.List{
			listvalidator.SizeAtMost(1),
		},
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"location": schema.StringAttribute{
					Optional:    true,
					Description: "Built-in token location on the incoming HTTP request. One of `path`, `address`.",
					Validators: []validator.String{
						stringvalidator.OneOf("path", "address"),
					},
				},
				"header": schema.StringAttribute{
					Optional:    true,
					Description: "The name of the HTTP header that carries the token.",
				},
			},
		},
	}
}

func expandGoogleCloudStorageDestination(ctx context.Context, destModel *destinationModel, d *gcsDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	dest := datadogV2.NewObservabilityPipelineGoogleCloudStorageDestinationWithDefaults()

	dest.SetId(destModel.Id.ValueString())
	dest.SetBucket(d.Bucket.ValueString())
	dest.SetStorageClass(datadogV2.ObservabilityPipelineGoogleCloudStorageDestinationStorageClass(d.StorageClass.ValueString()))

	if !d.Acl.IsNull() {
		dest.SetAcl(datadogV2.ObservabilityPipelineGoogleCloudStorageDestinationAcl(d.Acl.ValueString()))
	}

	if !d.KeyPrefix.IsNull() {
		dest.SetKeyPrefix(d.KeyPrefix.ValueString())
	}

	if auth := expandGcpAuth(d.Auth); auth != nil {
		dest.SetAuth(*auth)
	}

	var metadata []datadogV2.ObservabilityPipelineMetadataEntry
	for _, m := range d.Metadata {
		metadata = append(metadata, datadogV2.ObservabilityPipelineMetadataEntry{
			Name:  m.Name.ValueString(),
			Value: m.Value.ValueString(),
		})
	}
	dest.SetMetadata(metadata)

	var inputs []string
	destModel.Inputs.ElementsAs(ctx, &inputs, false)
	dest.SetInputs(inputs)

	if len(d.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(d.Buffer[0])
		if buffer != nil {
			dest.SetBuffer(*buffer)
		}
	}

	if len(d.Compression) > 0 {
		dest.SetCompression(expandGoogleCloudStorageCompression(d.Compression[0]))
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineGoogleCloudStorageDestination: dest,
	}
}

// expandGoogleCloudStorageCompression converts the archive compression model to the API oneOf.
func expandGoogleCloudStorageCompression(m observability_pipeline.ArchiveCompressionModel) datadogV2.ObservabilityPipelineGoogleCloudStorageDestinationCompression {
	switch m.Algorithm.ValueString() {
	case "zstd":
		c := datadogV2.NewObservabilityPipelineGoogleCloudStorageDestinationCompressionZstdWithDefaults()
		c.SetLevel(m.Level.ValueInt64())
		return datadogV2.ObservabilityPipelineGoogleCloudStorageDestinationCompressionZstdAsObservabilityPipelineGoogleCloudStorageDestinationCompression(c)
	default: // "gzip"
		c := datadogV2.NewObservabilityPipelineGoogleCloudStorageDestinationCompressionGzipWithDefaults()
		c.SetLevel(m.Level.ValueInt64())
		return datadogV2.ObservabilityPipelineGoogleCloudStorageDestinationCompressionGzipAsObservabilityPipelineGoogleCloudStorageDestinationCompression(c)
	}
}

func flattenGoogleCloudStorageDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineGoogleCloudStorageDestination) *gcsDestinationModel {
	if src == nil {
		return nil
	}

	var metadata []metadataEntry
	for _, m := range src.GetMetadata() {
		metadata = append(metadata, metadataEntry{
			Name:  types.StringValue(m.Name),
			Value: types.StringValue(m.Value),
		})
	}

	out := &gcsDestinationModel{
		Bucket:       types.StringValue(src.GetBucket()),
		KeyPrefix:    types.StringPointerValue(src.KeyPrefix),
		StorageClass: types.StringValue(string(src.GetStorageClass())),
		Metadata:     metadata,
	}

	if acl, ok := src.GetAclOk(); ok {
		out.Acl = types.StringValue(string(*acl))
	}

	if auth, ok := src.GetAuthOk(); ok {
		out.Auth = flattenGcpAuth(auth)
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	if compression, ok := src.GetCompressionOk(); ok {
		out.Compression = flattenGoogleCloudStorageCompression(compression)
	}

	return out
}

// flattenGoogleCloudStorageCompression converts the API archive compression oneOf to the Terraform model.
func flattenGoogleCloudStorageCompression(src *datadogV2.ObservabilityPipelineGoogleCloudStorageDestinationCompression) []observability_pipeline.ArchiveCompressionModel {
	if src == nil {
		return nil
	}
	switch {
	case src.ObservabilityPipelineGoogleCloudStorageDestinationCompressionGzip != nil:
		level := types.Int64Null()
		if v, ok := src.ObservabilityPipelineGoogleCloudStorageDestinationCompressionGzip.GetLevelOk(); ok {
			level = types.Int64Value(*v)
		}
		return []observability_pipeline.ArchiveCompressionModel{{
			Algorithm: types.StringValue("gzip"),
			Level:     level,
		}}
	case src.ObservabilityPipelineGoogleCloudStorageDestinationCompressionZstd != nil:
		level := types.Int64Null()
		if v, ok := src.ObservabilityPipelineGoogleCloudStorageDestinationCompressionZstd.GetLevelOk(); ok {
			level = types.Int64Value(*v)
		}
		return []observability_pipeline.ArchiveCompressionModel{{
			Algorithm: types.StringValue("zstd"),
			Level:     level,
		}}
	default:
		return nil
	}
}

func expandGooglePubSubDestination(ctx context.Context, dest *destinationModel, d *googlePubSubDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	pubsub := datadogV2.NewObservabilityPipelineGooglePubSubDestinationWithDefaults()
	pubsub.SetId(dest.Id.ValueString())
	pubsub.SetProject(d.Project.ValueString())
	pubsub.SetTopic(d.Topic.ValueString())

	if !d.Encoding.IsNull() {
		pubsub.SetEncoding(datadogV2.ObservabilityPipelineGooglePubSubDestinationEncoding(d.Encoding.ValueString()))
	}
	if !d.EndpointUrlKey.IsNull() {
		pubsub.SetEndpointUrlKey(d.EndpointUrlKey.ValueString())
	}

	if len(d.Auth) > 0 {
		auth := datadogV2.ObservabilityPipelineGcpAuth{}
		auth.SetCredentialsFile(d.Auth[0].CredentialsFile.ValueString())
		pubsub.SetAuth(auth)
	}

	pubsub.Tls = observability_pipeline.ExpandTls(d.Tls)

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	pubsub.SetInputs(inputs)

	if len(d.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(d.Buffer[0])
		if buffer != nil {
			pubsub.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineGooglePubSubDestination: pubsub,
	}
}

func flattenGooglePubSubDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineGooglePubSubDestination) *googlePubSubDestinationModel {
	if src == nil {
		return nil
	}

	out := &googlePubSubDestinationModel{
		Project: types.StringValue(src.GetProject()),
		Topic:   types.StringValue(src.GetTopic()),
	}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}

	if encoding, ok := src.GetEncodingOk(); ok {
		out.Encoding = types.StringValue(string(*encoding))
	}

	if auth, ok := src.GetAuthOk(); ok {
		out.Auth = flattenGcpAuth(auth)
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandSplunkTcpSource(src *splunkTcpSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	s := datadogV2.NewObservabilityPipelineSplunkTcpSourceWithDefaults()
	s.SetId(id)
	if !src.AddressKey.IsNull() {
		s.SetAddressKey(src.AddressKey.ValueString())
	}
	if !src.MaxConnectionDurationSecs.IsNull() {
		s.SetMaxConnectionDurationSecs(src.MaxConnectionDurationSecs.ValueInt64())
	}
	s.Tls = observability_pipeline.ExpandMtlsServerTlsWithClientIdentity(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineSplunkTcpSource: s,
	}
}

func flattenSplunkTcpSource(src *datadogV2.ObservabilityPipelineSplunkTcpSource) *splunkTcpSourceModel {
	if src == nil {
		return nil
	}
	out := &splunkTcpSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if v, ok := src.GetMaxConnectionDurationSecsOk(); ok {
		out.MaxConnectionDurationSecs = types.Int64Value(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTlsWithClientIdentity(src.Tls)
	}
	return out
}

func expandAmazonS3Source(src *amazonS3SourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	s := datadogV2.NewObservabilityPipelineAmazonS3SourceWithDefaults()
	s.SetId(id)

	s.SetRegion(src.Region.ValueString())
	if !src.Compression.IsNull() {
		s.SetCompression(datadogV2.ObservabilityPipelineAmazonS3SourceCompression(src.Compression.ValueString()))
	}
	if !src.UrlKey.IsNull() {
		s.SetUrlKey(src.UrlKey.ValueString())
	}
	if len(src.Auth) > 0 {
		s.SetAuth(observability_pipeline.ExpandAwsAuth(src.Auth[0]))
	}
	s.Tls = observability_pipeline.ExpandTls(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineAmazonS3Source: s,
	}
}

func flattenAmazonS3Source(src *datadogV2.ObservabilityPipelineAmazonS3Source) *amazonS3SourceModel {
	if src == nil {
		return nil
	}

	out := &amazonS3SourceModel{
		Region: types.StringValue(src.GetRegion()),
	}
	if v, ok := src.GetCompressionOk(); ok {
		out.Compression = types.StringValue(string(*v))
	}
	if v, ok := src.GetUrlKeyOk(); ok {
		out.UrlKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}

	if auth, ok := src.GetAuthOk(); ok {
		out.Auth = observability_pipeline.FlattenAwsAuth(auth)
	}

	return out
}

func expandSumoLogicDestination(ctx context.Context, dest *destinationModel, src *sumoLogicDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	sumo := datadogV2.NewObservabilityPipelineSumoLogicDestinationWithDefaults()
	sumo.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	sumo.SetInputs(inputs)

	if !src.Encoding.IsNull() {
		sumo.SetEncoding(datadogV2.ObservabilityPipelineSumoLogicDestinationEncoding(src.Encoding.ValueString()))
	}
	if !src.EndpointUrlKey.IsNull() {
		sumo.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}
	if !src.HeaderHostName.IsNull() {
		sumo.SetHeaderHostName(src.HeaderHostName.ValueString())
	}
	if !src.HeaderSourceName.IsNull() {
		sumo.SetHeaderSourceName(src.HeaderSourceName.ValueString())
	}
	if !src.HeaderSourceCategory.IsNull() {
		sumo.SetHeaderSourceCategory(src.HeaderSourceCategory.ValueString())
	}

	if len(src.HeaderCustomFields) > 0 {
		var fields []datadogV2.ObservabilityPipelineSumoLogicDestinationHeaderCustomFieldsItem
		for _, f := range src.HeaderCustomFields {
			fields = append(fields, datadogV2.ObservabilityPipelineSumoLogicDestinationHeaderCustomFieldsItem{
				Name:  f.Name.ValueString(),
				Value: f.Value.ValueString(),
			})
		}
		sumo.SetHeaderCustomFields(fields)
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			sumo.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineSumoLogicDestination: sumo,
	}
}

func flattenSumoLogicDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineSumoLogicDestination) *sumoLogicDestinationModel {
	if src == nil {
		return nil
	}

	out := &sumoLogicDestinationModel{}
	if v, ok := src.GetEncodingOk(); ok {
		out.Encoding = types.StringValue(string(*v))
	}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}
	if v, ok := src.GetHeaderHostNameOk(); ok {
		out.HeaderHostName = types.StringValue(*v)
	}
	if v, ok := src.GetHeaderSourceNameOk(); ok {
		out.HeaderSourceName = types.StringValue(*v)
	}
	if v, ok := src.GetHeaderSourceCategoryOk(); ok {
		out.HeaderSourceCategory = types.StringValue(*v)
	}
	if v, ok := src.GetHeaderCustomFieldsOk(); ok {
		for _, f := range *v {
			out.HeaderCustomFields = append(out.HeaderCustomFields, headerCustomFieldModel{
				Name:  types.StringValue(f.Name),
				Value: types.StringValue(f.Value),
			})
		}
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandRsyslogSource(src *rsyslogSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	obj := datadogV2.NewObservabilityPipelineRsyslogSourceWithDefaults()
	obj.SetId(id)
	if !src.AddressKey.IsNull() {
		obj.SetAddressKey(src.AddressKey.ValueString())
	}
	if !src.Mode.IsNull() {
		obj.SetMode(datadogV2.ObservabilityPipelineSyslogSourceMode(src.Mode.ValueString()))
	}
	obj.Tls = observability_pipeline.ExpandMtlsServerTls(src.Tls)
	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineRsyslogSource: obj,
	}
}

func flattenRsyslogSource(src *datadogV2.ObservabilityPipelineRsyslogSource) *rsyslogSourceModel {
	if src == nil {
		return nil
	}
	out := &rsyslogSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if v, ok := src.GetModeOk(); ok {
		out.Mode = types.StringValue(string(*v))
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTls(src.Tls)
	}
	return out
}

func expandSyslogNgSource(src *syslogNgSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	obj := datadogV2.NewObservabilityPipelineSyslogNgSourceWithDefaults()
	obj.SetId(id)
	if !src.AddressKey.IsNull() {
		obj.SetAddressKey(src.AddressKey.ValueString())
	}
	if !src.Mode.IsNull() {
		obj.SetMode(datadogV2.ObservabilityPipelineSyslogSourceMode(src.Mode.ValueString()))
	}
	obj.Tls = observability_pipeline.ExpandMtlsServerTls(src.Tls)
	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineSyslogNgSource: obj,
	}
}

func flattenSyslogNgSource(src *datadogV2.ObservabilityPipelineSyslogNgSource) *syslogNgSourceModel {
	if src == nil {
		return nil
	}
	out := &syslogNgSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if v, ok := src.GetModeOk(); ok {
		out.Mode = types.StringValue(string(*v))
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTls(src.Tls)
	}
	return out
}

func expandRsyslogDestination(ctx context.Context, dest *destinationModel, src *rsyslogDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	obj := datadogV2.NewObservabilityPipelineRsyslogDestinationWithDefaults()
	obj.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	obj.SetInputs(inputs)

	if !src.EndpointUrlKey.IsNull() {
		obj.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}
	if !src.Keepalive.IsNull() {
		obj.SetKeepalive(src.Keepalive.ValueInt64())
	}
	obj.Tls = observability_pipeline.ExpandTls(src.Tls)

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			obj.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineRsyslogDestination: obj,
	}
}

func flattenRsyslogDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineRsyslogDestination) *rsyslogDestinationModel {
	if src == nil {
		return nil
	}
	out := &rsyslogDestinationModel{}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}
	if v, ok := src.GetKeepaliveOk(); ok {
		out.Keepalive = types.Int64Value(*v)
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}
	return out
}

func expandSyslogNgDestination(ctx context.Context, dest *destinationModel, src *syslogNgDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	obj := datadogV2.NewObservabilityPipelineSyslogNgDestinationWithDefaults()
	obj.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	obj.SetInputs(inputs)

	if !src.EndpointUrlKey.IsNull() {
		obj.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}
	if !src.Keepalive.IsNull() {
		obj.SetKeepalive(src.Keepalive.ValueInt64())
	}
	obj.Tls = observability_pipeline.ExpandClientTls(src.Tls)

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			obj.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineSyslogNgDestination: obj,
	}
}

func flattenSyslogNgDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineSyslogNgDestination) *syslogNgDestinationModel {
	if src == nil {
		return nil
	}
	out := &syslogNgDestinationModel{}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenClientTls(src.Tls)
	}
	if v, ok := src.GetKeepaliveOk(); ok {
		out.Keepalive = types.Int64Value(*v)
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}
	return out
}

func expandElasticsearchDestination(ctx context.Context, dest *destinationModel, src *elasticsearchDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	obj := datadogV2.NewObservabilityPipelineElasticsearchDestinationWithDefaults()
	obj.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	obj.SetInputs(inputs)

	if !src.ApiVersion.IsNull() {
		obj.SetApiVersion(datadogV2.ObservabilityPipelineElasticsearchDestinationApiVersion(src.ApiVersion.ValueString()))
	}
	if !src.BulkIndex.IsNull() {
		obj.SetBulkIndex(src.BulkIndex.ValueString())
	}
	if !src.EndpointUrlKey.IsNull() {
		obj.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}
	if !src.IdKey.IsNull() {
		obj.SetIdKey(src.IdKey.ValueString())
	}
	if !src.Pipeline.IsNull() {
		obj.SetPipeline(src.Pipeline.ValueString())
	}
	if !src.RequestRetryPartial.IsNull() {
		obj.SetRequestRetryPartial(src.RequestRetryPartial.ValueBool())
	}
	if len(src.Auth) > 0 {
		authModel := src.Auth[0]
		auth := datadogV2.NewObservabilityPipelineElasticsearchDestinationAuthWithDefaults()
		strategy, _ := datadogV2.NewObservabilityPipelineAmazonOpenSearchDestinationAuthStrategyFromValue(authModel.Strategy.ValueString())
		if strategy != nil {
			auth.SetStrategy(*strategy)
		}
		if !authModel.UsernameKey.IsNull() {
			auth.SetUsernameKey(authModel.UsernameKey.ValueString())
		}
		if !authModel.PasswordKey.IsNull() {
			auth.SetPasswordKey(authModel.PasswordKey.ValueString())
		}
		obj.SetAuth(*auth)
	}
	if len(src.DataStream) > 0 {
		ds := datadogV2.NewObservabilityPipelineElasticsearchDestinationDataStream()
		dsModel := src.DataStream[0]
		if !dsModel.Dtype.IsNull() {
			ds.SetDtype(dsModel.Dtype.ValueString())
		}
		if !dsModel.Dataset.IsNull() {
			ds.SetDataset(dsModel.Dataset.ValueString())
		}
		if !dsModel.Namespace.IsNull() {
			ds.SetNamespace(dsModel.Namespace.ValueString())
		}
		if !dsModel.AutoRouting.IsNull() {
			ds.SetAutoRouting(dsModel.AutoRouting.ValueBool())
		}
		if !dsModel.SyncFields.IsNull() {
			ds.SetSyncFields(dsModel.SyncFields.ValueBool())
		}
		obj.DataStream = ds
	}
	if len(src.Compression) > 0 {
		compressionModel := src.Compression[0]
		compression := datadogV2.NewObservabilityPipelineElasticsearchDestinationCompressionWithDefaults()
		compression.SetAlgorithm(datadogV2.ObservabilityPipelineElasticsearchDestinationCompressionAlgorithm(compressionModel.Algorithm.ValueString()))
		if !compressionModel.Level.IsNull() {
			compression.SetLevel(compressionModel.Level.ValueInt64())
		}
		obj.SetCompression(*compression)
	}
	if len(src.Tls) > 0 {
		obj.Tls = observability_pipeline.ExpandTls(src.Tls)
	}
	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			obj.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineElasticsearchDestination: obj,
	}
}

func flattenElasticsearchDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineElasticsearchDestination) *elasticsearchDestinationModel {
	if src == nil {
		return nil
	}
	out := &elasticsearchDestinationModel{}
	if v, ok := src.GetApiVersionOk(); ok {
		out.ApiVersion = types.StringValue(string(*v))
	}
	if v, ok := src.GetBulkIndexOk(); ok {
		out.BulkIndex = types.StringValue(*v)
	}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}
	if v, ok := src.GetIdKeyOk(); ok {
		out.IdKey = types.StringValue(*v)
	}
	if v, ok := src.GetPipelineOk(); ok {
		out.Pipeline = types.StringValue(*v)
	}
	if v, ok := src.GetRequestRetryPartialOk(); ok {
		out.RequestRetryPartial = types.BoolValue(*v)
	}
	if auth, ok := src.GetAuthOk(); ok && auth != nil {
		authModel := elasticsearchDestinationAuthModel{
			Strategy: types.StringValue(string(auth.GetStrategy())),
		}
		if v, ok := auth.GetUsernameKeyOk(); ok {
			authModel.UsernameKey = types.StringValue(*v)
		}
		if v, ok := auth.GetPasswordKeyOk(); ok {
			authModel.PasswordKey = types.StringValue(*v)
		}
		out.Auth = []elasticsearchDestinationAuthModel{authModel}
	}
	if ds, ok := src.GetDataStreamOk(); ok && ds != nil {
		dsModel := elasticsearchDestinationDataStreamModel{}
		if v, ok := ds.GetDtypeOk(); ok {
			dsModel.Dtype = types.StringValue(*v)
		}
		if v, ok := ds.GetDatasetOk(); ok {
			dsModel.Dataset = types.StringValue(*v)
		}
		if v, ok := ds.GetNamespaceOk(); ok {
			dsModel.Namespace = types.StringValue(*v)
		}
		if v, ok := ds.GetAutoRoutingOk(); ok {
			dsModel.AutoRouting = types.BoolValue(*v)
		}
		if v, ok := ds.GetSyncFieldsOk(); ok {
			dsModel.SyncFields = types.BoolValue(*v)
		}
		out.DataStream = []elasticsearchDestinationDataStreamModel{dsModel}
	}
	if compression, ok := src.GetCompressionOk(); ok && compression != nil {
		compressionModel := elasticsearchDestinationCompressionModel{
			Algorithm: types.StringValue(string(compression.GetAlgorithm())),
		}
		if v, ok := compression.GetLevelOk(); ok {
			compressionModel.Level = types.Int64Value(*v)
		}
		out.Compression = []elasticsearchDestinationCompressionModel{compressionModel}
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}
	return out
}

func expandAzureStorageDestination(ctx context.Context, dest *destinationModel, src *azureStorageDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	obj := datadogV2.NewAzureStorageDestinationWithDefaults()
	obj.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	obj.SetInputs(inputs)

	obj.SetContainerName(src.ContainerName.ValueString())

	if !src.BlobPrefix.IsNull() {
		obj.SetBlobPrefix(src.BlobPrefix.ValueString())
	}

	if !src.ConnectionStringKey.IsNull() {
		obj.SetConnectionStringKey(src.ConnectionStringKey.ValueString())
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			obj.SetBuffer(*buffer)
		}
	}

	if len(src.Compression) > 0 {
		obj.SetCompression(expandAzureStorageCompression(src.Compression[0]))
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		AzureStorageDestination: obj,
	}
}

// expandAzureStorageCompression converts the Terraform archive compression model to the API oneOf.
func expandAzureStorageCompression(m observability_pipeline.ArchiveCompressionModel) datadogV2.ObservabilityPipelineAzureStorageDestinationCompression {
	switch m.Algorithm.ValueString() {
	case "zstd":
		c := datadogV2.NewObservabilityPipelineAzureStorageDestinationCompressionZstdWithDefaults()
		c.SetLevel(m.Level.ValueInt64())
		return datadogV2.ObservabilityPipelineAzureStorageDestinationCompressionZstdAsObservabilityPipelineAzureStorageDestinationCompression(c)
	default: // "gzip"
		c := datadogV2.NewObservabilityPipelineAzureStorageDestinationCompressionGzipWithDefaults()
		c.SetLevel(m.Level.ValueInt64())
		return datadogV2.ObservabilityPipelineAzureStorageDestinationCompressionGzipAsObservabilityPipelineAzureStorageDestinationCompression(c)
	}
}

func flattenAzureStorageDestination(ctx context.Context, src *datadogV2.AzureStorageDestination) *azureStorageDestinationModel {
	if src == nil {
		return nil
	}
	out := &azureStorageDestinationModel{
		ContainerName: types.StringValue(src.GetContainerName()),
	}
	if v, ok := src.GetBlobPrefixOk(); ok {
		out.BlobPrefix = types.StringValue(*v)
	}

	if v, ok := src.GetConnectionStringKeyOk(); ok {
		out.ConnectionStringKey = types.StringValue(*v)
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	if compression, ok := src.GetCompressionOk(); ok {
		out.Compression = flattenAzureStorageCompression(compression)
	}

	return out
}

// flattenAzureStorageCompression converts the API archive compression oneOf to the Terraform model.
func flattenAzureStorageCompression(src *datadogV2.ObservabilityPipelineAzureStorageDestinationCompression) []observability_pipeline.ArchiveCompressionModel {
	if src == nil {
		return nil
	}
	switch {
	case src.ObservabilityPipelineAzureStorageDestinationCompressionGzip != nil:
		level := types.Int64Null()
		if v, ok := src.ObservabilityPipelineAzureStorageDestinationCompressionGzip.GetLevelOk(); ok {
			level = types.Int64Value(*v)
		}
		return []observability_pipeline.ArchiveCompressionModel{{
			Algorithm: types.StringValue("gzip"),
			Level:     level,
		}}
	case src.ObservabilityPipelineAzureStorageDestinationCompressionZstd != nil:
		level := types.Int64Null()
		if v, ok := src.ObservabilityPipelineAzureStorageDestinationCompressionZstd.GetLevelOk(); ok {
			level = types.Int64Value(*v)
		}
		return []observability_pipeline.ArchiveCompressionModel{{
			Algorithm: types.StringValue("zstd"),
			Level:     level,
		}}
	default:
		return nil
	}
}

func expandMicrosoftSentinelDestination(ctx context.Context, dest *destinationModel, src *microsoftSentinelDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	obj := datadogV2.NewMicrosoftSentinelDestinationWithDefaults()
	obj.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	obj.SetInputs(inputs)

	obj.SetClientId(src.ClientId.ValueString())
	obj.SetTenantId(src.TenantId.ValueString())
	obj.SetDcrImmutableId(src.DcrImmutableId.ValueString())
	obj.SetTable(src.Table.ValueString())
	if !src.ClientSecretKey.IsNull() {
		obj.SetClientSecretKey(src.ClientSecretKey.ValueString())
	}
	if !src.DceUriKey.IsNull() {
		obj.SetDceUriKey(src.DceUriKey.ValueString())
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			obj.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		MicrosoftSentinelDestination: obj,
	}
}

func flattenMicrosoftSentinelDestination(ctx context.Context, src *datadogV2.MicrosoftSentinelDestination) *microsoftSentinelDestinationModel {
	if src == nil {
		return nil
	}
	out := microsoftSentinelDestinationModel{
		ClientId:       types.StringValue(src.GetClientId()),
		TenantId:       types.StringValue(src.GetTenantId()),
		DcrImmutableId: types.StringValue(src.GetDcrImmutableId()),
		Table:          types.StringValue(src.GetTable()),
	}
	if v, ok := src.GetClientSecretKeyOk(); ok {
		out.ClientSecretKey = types.StringValue(*v)
	}
	if v, ok := src.GetDceUriKeyOk(); ok {
		out.DceUriKey = types.StringValue(*v)
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return &out
}

func expandSumoLogicSource(src *sumoLogicSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	obj := datadogV2.NewObservabilityPipelineSumoLogicSourceWithDefaults()
	obj.SetId(id)
	if !src.AddressKey.IsNull() {
		obj.SetAddressKey(src.AddressKey.ValueString())
	}
	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineSumoLogicSource: obj,
	}
}

func flattenSumoLogicSource(src *datadogV2.ObservabilityPipelineSumoLogicSource) *sumoLogicSourceModel {
	if src == nil {
		return nil
	}
	out := &sumoLogicSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	return out
}

func expandAmazonDataFirehoseSource(src *amazonDataFirehoseSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	firehose := datadogV2.NewObservabilityPipelineAmazonDataFirehoseSourceWithDefaults()
	firehose.SetId(id)
	if !src.AddressKey.IsNull() {
		firehose.SetAddressKey(src.AddressKey.ValueString())
	}
	if len(src.Auth) > 0 {
		firehose.SetAuth(observability_pipeline.ExpandAwsAuth(src.Auth[0]))
	}

	if src.Tls != nil {
		firehose.Tls = observability_pipeline.ExpandTls(src.Tls)
	}

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineAmazonDataFirehoseSource: firehose,
	}
}

func flattenAmazonDataFirehoseSource(src *datadogV2.ObservabilityPipelineAmazonDataFirehoseSource) *amazonDataFirehoseSourceModel {
	if src == nil {
		return nil
	}

	out := &amazonDataFirehoseSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}
	if auth, ok := src.GetAuthOk(); ok {
		out.Auth = observability_pipeline.FlattenAwsAuth(auth)
	}
	return out
}

func expandHttpClientSource(src *httpClientSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	httpSrc := datadogV2.NewObservabilityPipelineHttpClientSourceWithDefaults()
	httpSrc.SetId(id)
	httpSrc.SetDecoding(datadogV2.ObservabilityPipelineDecoding(src.Decoding.ValueString()))
	if !src.EndpointUrlKey.IsNull() {
		httpSrc.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}
	if !src.TokenKey.IsNull() {
		httpSrc.SetTokenKey(src.TokenKey.ValueString())
	}
	if !src.PasswordKey.IsNull() {
		httpSrc.SetPasswordKey(src.PasswordKey.ValueString())
	}
	if !src.UsernameKey.IsNull() {
		httpSrc.SetUsernameKey(src.UsernameKey.ValueString())
	}
	if !src.CustomKey.IsNull() {
		httpSrc.SetCustomKey(src.CustomKey.ValueString())
	}
	if !src.ScrapeInterval.IsNull() {
		httpSrc.SetScrapeIntervalSecs(src.ScrapeInterval.ValueInt64())
	}
	if !src.ScrapeTimeout.IsNull() {
		httpSrc.SetScrapeTimeoutSecs(src.ScrapeTimeout.ValueInt64())
	}
	if !src.AuthStrategy.IsNull() {
		auth := datadogV2.ObservabilityPipelineHttpClientSourceAuthStrategy(src.AuthStrategy.ValueString())
		httpSrc.SetAuthStrategy(auth)
	}
	httpSrc.Tls = observability_pipeline.ExpandClientTls(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineHttpClientSource: httpSrc,
	}
}

func flattenHttpClientSource(src *datadogV2.ObservabilityPipelineHttpClientSource) *httpClientSourceModel {
	if src == nil {
		return nil
	}

	out := &httpClientSourceModel{
		Decoding: types.StringValue(string(src.GetDecoding())),
	}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}
	if v, ok := src.GetTokenKeyOk(); ok {
		out.TokenKey = types.StringValue(*v)
	}
	if v, ok := src.GetPasswordKeyOk(); ok {
		out.PasswordKey = types.StringValue(*v)
	}
	if v, ok := src.GetUsernameKeyOk(); ok {
		out.UsernameKey = types.StringValue(*v)
	}
	if v, ok := src.GetCustomKeyOk(); ok {
		out.CustomKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenClientTls(src.Tls)
	}
	if v, ok := src.GetScrapeIntervalSecsOk(); ok {
		out.ScrapeInterval = types.Int64Value(*v)
	}
	if v, ok := src.GetScrapeTimeoutSecsOk(); ok {
		out.ScrapeTimeout = types.Int64Value(*v)
	}
	if v, ok := src.GetAuthStrategyOk(); ok && v != nil {
		out.AuthStrategy = types.StringValue(string(*v))
	}
	return out
}

func expandGooglePubSubSource(src *googlePubSubSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	pubsub := datadogV2.NewObservabilityPipelineGooglePubSubSourceWithDefaults()
	pubsub.SetId(id)
	pubsub.SetProject(src.Project.ValueString())
	pubsub.SetSubscription(src.Subscription.ValueString())
	pubsub.SetDecoding(datadogV2.ObservabilityPipelineDecoding(src.Decoding.ValueString()))

	if auth := expandGcpAuth(src.Auth); auth != nil {
		pubsub.SetAuth(*auth)
	}

	pubsub.Tls = observability_pipeline.ExpandTls(src.Tls)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineGooglePubSubSource: pubsub,
	}
}

func flattenGooglePubSubSource(src *datadogV2.ObservabilityPipelineGooglePubSubSource) *googlePubSubSourceModel {
	if src == nil {
		return nil
	}
	out := &googlePubSubSourceModel{
		Project:      types.StringValue(src.GetProject()),
		Subscription: types.StringValue(src.GetSubscription()),
		Decoding:     types.StringValue(string(src.GetDecoding())),
	}

	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenTls(src.Tls)
	}

	if auth, ok := src.GetAuthOk(); ok {
		out.Auth = flattenGcpAuth(auth)
	}

	return out
}

func expandLogstashSource(src *logstashSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	logstash := datadogV2.NewObservabilityPipelineLogstashSourceWithDefaults()
	logstash.SetId(id)
	if !src.AddressKey.IsNull() {
		logstash.SetAddressKey(src.AddressKey.ValueString())
	}
	logstash.Tls = observability_pipeline.ExpandMtlsServerTls(src.Tls)
	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineLogstashSource: logstash,
	}
}

func flattenLogstashSource(src *datadogV2.ObservabilityPipelineLogstashSource) *logstashSourceModel {
	if src == nil {
		return nil
	}
	out := &logstashSourceModel{}
	if v, ok := src.GetAddressKeyOk(); ok {
		out.AddressKey = types.StringValue(*v)
	}
	if src.Tls != nil {
		out.Tls = observability_pipeline.FlattenMtlsServerTls(src.Tls)
	}
	return out
}

func expandGoogleSecopsDestination(ctx context.Context, dest *destinationModel, src *googleSecopsDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	chronicle := datadogV2.NewObservabilityPipelineGoogleChronicleDestinationWithDefaults()
	chronicle.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	chronicle.SetInputs(inputs)

	if len(src.Auth) > 0 {
		auth := datadogV2.ObservabilityPipelineGcpAuth{}
		if !src.Auth[0].CredentialsFile.IsNull() {
			auth.SetCredentialsFile(src.Auth[0].CredentialsFile.ValueString())
		}
		chronicle.SetAuth(auth)
	}

	if !src.CustomerId.IsNull() {
		chronicle.SetCustomerId(src.CustomerId.ValueString())
	}
	if !src.Encoding.IsNull() {
		chronicle.SetEncoding(datadogV2.ObservabilityPipelineGoogleChronicleDestinationEncoding(src.Encoding.ValueString()))
	}
	if !src.LogType.IsNull() {
		chronicle.SetLogType(src.LogType.ValueString())
	}
	if !src.EndpointUrlKey.IsNull() {
		chronicle.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			chronicle.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineGoogleChronicleDestination: chronicle,
	}
}

func flattenGoogleSecopsDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineGoogleChronicleDestination) *googleSecopsDestinationModel {
	if src == nil {
		return nil
	}

	out := &googleSecopsDestinationModel{}

	if v, ok := src.GetCustomerIdOk(); ok && v != nil && *v != "" {
		out.CustomerId = types.StringValue(*v)
	}
	if v, ok := src.GetEncodingOk(); ok && v != nil && string(*v) != "" {
		out.Encoding = types.StringValue(string(*v))
	}
	if v, ok := src.GetLogTypeOk(); ok && v != nil && *v != "" {
		out.LogType = types.StringValue(*v)
	}
	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}

	if auth, ok := src.GetAuthOk(); ok {
		out.Auth = flattenGcpAuth(auth)
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandNewRelicDestination(ctx context.Context, dest *destinationModel, src *newRelicDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	newrelic := datadogV2.NewObservabilityPipelineNewRelicDestinationWithDefaults()
	newrelic.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	newrelic.SetInputs(inputs)

	if !src.AccountIdKey.IsNull() {
		newrelic.SetAccountIdKey(src.AccountIdKey.ValueString())
	}
	if !src.LicenseKeyKey.IsNull() {
		newrelic.SetLicenseKeyKey(src.LicenseKeyKey.ValueString())
	}
	if !src.Region.IsNull() {
		newrelic.SetRegion(datadogV2.ObservabilityPipelineNewRelicDestinationRegion(src.Region.ValueString()))
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			newrelic.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineNewRelicDestination: newrelic,
	}
}

func flattenNewRelicDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineNewRelicDestination) *newRelicDestinationModel {
	if src == nil {
		return nil
	}

	out := newRelicDestinationModel{}
	if v, ok := src.GetAccountIdKeyOk(); ok {
		out.AccountIdKey = types.StringValue(*v)
	}
	if v, ok := src.GetLicenseKeyKeyOk(); ok {
		out.LicenseKeyKey = types.StringValue(*v)
	}
	if v, ok := src.GetRegionOk(); ok {
		out.Region = types.StringValue(string(*v))
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}
	return &out
}

func expandSentinelOneDestination(ctx context.Context, dest *destinationModel, src *sentinelOneDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	sentinel := datadogV2.NewObservabilityPipelineSentinelOneDestinationWithDefaults()
	sentinel.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	sentinel.SetInputs(inputs)

	if !src.TokenKey.IsNull() {
		sentinel.SetTokenKey(src.TokenKey.ValueString())
	}
	if !src.Region.IsNull() {
		sentinel.SetRegion(datadogV2.ObservabilityPipelineSentinelOneDestinationRegion(src.Region.ValueString()))
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			sentinel.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineSentinelOneDestination: sentinel,
	}
}

func flattenSentinelOneDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineSentinelOneDestination) *sentinelOneDestinationModel {
	if src == nil {
		return nil
	}

	out := sentinelOneDestinationModel{}
	if v, ok := src.GetTokenKeyOk(); ok {
		out.TokenKey = types.StringValue(*v)
	}
	if v, ok := src.GetRegionOk(); ok {
		out.Region = types.StringValue(string(*v))
	}
	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}
	return &out
}

func expandOpenSearchDestination(ctx context.Context, dest *destinationModel, src *opensearchDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	opensearch := datadogV2.NewObservabilityPipelineOpenSearchDestinationWithDefaults()
	opensearch.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	opensearch.SetInputs(inputs)

	if !src.BulkIndex.IsNull() {
		opensearch.SetBulkIndex(src.BulkIndex.ValueString())
	}
	if !src.EndpointUrlKey.IsNull() {
		opensearch.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}

	if len(src.Auth) > 0 {
		authModel := src.Auth[0]
		auth := datadogV2.NewObservabilityPipelineElasticsearchDestinationAuthWithDefaults()
		strategy, _ := datadogV2.NewObservabilityPipelineAmazonOpenSearchDestinationAuthStrategyFromValue(authModel.Strategy.ValueString())
		if strategy != nil {
			auth.SetStrategy(*strategy)
		}
		if !authModel.UsernameKey.IsNull() {
			auth.SetUsernameKey(authModel.UsernameKey.ValueString())
		}
		if !authModel.PasswordKey.IsNull() {
			auth.SetPasswordKey(authModel.PasswordKey.ValueString())
		}
		opensearch.SetAuth(*auth)
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			opensearch.SetBuffer(*buffer)
		}
	}

	if len(src.DataStream) > 0 {
		ds := datadogV2.NewObservabilityPipelineOpenSearchDestinationDataStream()
		if !src.DataStream[0].Dtype.IsNull() {
			ds.SetDtype(src.DataStream[0].Dtype.ValueString())
		}
		if !src.DataStream[0].Dataset.IsNull() {
			ds.SetDataset(src.DataStream[0].Dataset.ValueString())
		}
		if !src.DataStream[0].Namespace.IsNull() {
			ds.SetNamespace(src.DataStream[0].Namespace.ValueString())
		}
		opensearch.DataStream = ds
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineOpenSearchDestination: opensearch,
	}
}

func flattenOpenSearchDestination(ctx context.Context, src *datadogV2.ObservabilityPipelineOpenSearchDestination) *opensearchDestinationModel {
	if src == nil {
		return nil
	}

	out := &opensearchDestinationModel{
		BulkIndex: types.StringPointerValue(src.BulkIndex),
	}

	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		out.EndpointUrlKey = types.StringValue(*v)
	}

	if auth, ok := src.GetAuthOk(); ok && auth != nil {
		authModel := opensearchDestinationAuthModel{
			Strategy: types.StringValue(string(auth.GetStrategy())),
		}
		if v, ok := auth.GetUsernameKeyOk(); ok {
			authModel.UsernameKey = types.StringValue(*v)
		}
		if v, ok := auth.GetPasswordKeyOk(); ok {
			authModel.PasswordKey = types.StringValue(*v)
		}
		out.Auth = []opensearchDestinationAuthModel{authModel}
	}

	if ds, ok := src.GetDataStreamOk(); ok && ds != nil {
		out.DataStream = []opensearchDestinationDataStreamModel{{
			Dtype:     types.StringPointerValue(ds.Dtype),
			Dataset:   types.StringPointerValue(ds.Dataset),
			Namespace: types.StringPointerValue(ds.Namespace),
		}}
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			out.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return out
}

func expandAmazonOpenSearchDestination(ctx context.Context, dest *destinationModel, src *amazonOpenSearchDestinationModel) datadogV2.ObservabilityPipelineConfigDestinationItem {
	amazonopensearch := datadogV2.NewObservabilityPipelineAmazonOpenSearchDestinationWithDefaults()
	amazonopensearch.SetId(dest.Id.ValueString())

	var inputs []string
	dest.Inputs.ElementsAs(ctx, &inputs, false)
	amazonopensearch.SetInputs(inputs)

	if !src.BulkIndex.IsNull() {
		amazonopensearch.SetBulkIndex(src.BulkIndex.ValueString())
	}

	if !src.EndpointUrlKey.IsNull() {
		amazonopensearch.SetEndpointUrlKey(src.EndpointUrlKey.ValueString())
	}

	if len(src.DataStream) > 0 {
		ds := datadogV2.NewObservabilityPipelineOpenSearchDestinationDataStream()
		if !src.DataStream[0].Dtype.IsNull() {
			ds.SetDtype(src.DataStream[0].Dtype.ValueString())
		}
		if !src.DataStream[0].Dataset.IsNull() {
			ds.SetDataset(src.DataStream[0].Dataset.ValueString())
		}
		if !src.DataStream[0].Namespace.IsNull() {
			ds.SetNamespace(src.DataStream[0].Namespace.ValueString())
		}
		amazonopensearch.SetDataStream(*ds)
	}

	if len(src.Auth) > 0 {
		authSrc := src.Auth[0]
		auth := datadogV2.ObservabilityPipelineAmazonOpenSearchDestinationAuth{
			Strategy: datadogV2.ObservabilityPipelineAmazonOpenSearchDestinationAuthStrategy(authSrc.Strategy.ValueString()),
		}
		if !authSrc.AwsRegion.IsNull() {
			auth.AwsRegion = authSrc.AwsRegion.ValueStringPointer()
		}
		if !authSrc.AssumeRole.IsNull() {
			auth.AssumeRole = authSrc.AssumeRole.ValueStringPointer()
		}
		if !authSrc.ExternalId.IsNull() {
			auth.ExternalId = authSrc.ExternalId.ValueStringPointer()
		}
		if !authSrc.SessionName.IsNull() {
			auth.SessionName = authSrc.SessionName.ValueStringPointer()
		}
		if !authSrc.UsernameKey.IsNull() {
			auth.UsernameKey = authSrc.UsernameKey.ValueStringPointer()
		}
		if !authSrc.PasswordKey.IsNull() {
			auth.PasswordKey = authSrc.PasswordKey.ValueStringPointer()
		}
		amazonopensearch.SetAuth(auth)
	}

	if len(src.Buffer) > 0 {
		buffer := observability_pipeline.ExpandBufferOptions(src.Buffer[0])
		if buffer != nil {
			amazonopensearch.SetBuffer(*buffer)
		}
	}

	return datadogV2.ObservabilityPipelineConfigDestinationItem{
		ObservabilityPipelineAmazonOpenSearchDestination: amazonopensearch,
	}
}

func flattenAmazonOpenSearchDestination(src *datadogV2.ObservabilityPipelineAmazonOpenSearchDestination) *amazonOpenSearchDestinationModel {
	if src == nil {
		return nil
	}

	model := &amazonOpenSearchDestinationModel{}

	if v, ok := src.GetBulkIndexOk(); ok {
		model.BulkIndex = types.StringValue(*v)
	}

	if v, ok := src.GetEndpointUrlKeyOk(); ok {
		model.EndpointUrlKey = types.StringValue(*v)
	}

	if ds, ok := src.GetDataStreamOk(); ok && ds != nil {
		model.DataStream = []opensearchDestinationDataStreamModel{{
			Dtype:     types.StringPointerValue(ds.Dtype),
			Dataset:   types.StringPointerValue(ds.Dataset),
			Namespace: types.StringPointerValue(ds.Namespace),
		}}
	}

	if auth, ok := src.GetAuthOk(); ok && auth != nil {
		model.Auth = []amazonOpenSearchAuthModel{
			{
				Strategy:    types.StringValue(string(auth.Strategy)),
				AwsRegion:   types.StringPointerValue(auth.AwsRegion),
				AssumeRole:  types.StringPointerValue(auth.AssumeRole),
				ExternalId:  types.StringPointerValue(auth.ExternalId),
				SessionName: types.StringPointerValue(auth.SessionName),
				UsernameKey: types.StringPointerValue(auth.UsernameKey),
				PasswordKey: types.StringPointerValue(auth.PasswordKey),
			},
		}
	}

	if buffer, ok := src.GetBufferOk(); ok {
		outBuffer := observability_pipeline.FlattenBufferOptions(buffer)
		if outBuffer != nil {
			model.Buffer = []observability_pipeline.BufferOptionsModel{*outBuffer}
		}
	}

	return model
}
