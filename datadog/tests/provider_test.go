package test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/terraform-providers/terraform-provider-datadog/datadog"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"

	common "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	ddtesting "github.com/DataDog/dd-sdk-go-testing"
	"github.com/hashicorp/go-cleanhttp"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/jonboulle/clockwork"
	datadogCommunity "github.com/zorkian/go-datadog-api"
	ddhttp "gopkg.in/DataDog/dd-trace-go.v1/contrib/net/http"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/ext"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/tracer"
	"gopkg.in/dnaeon/go-vcr.v3/cassette"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
)

type clockContextKey string

const (
	ddTestOrg         = "fasjyydbcgwwc2uc"
	testAPIKeyEnvName = "DD_TEST_CLIENT_API_KEY"
	testAPPKeyEnvName = "DD_TEST_CLIENT_APP_KEY"
	testAPIUrlEnvName = "DD_TEST_SITE_URL"
	testOrgEnvName    = "DD_TEST_ORG"
)

var isTestOrgC *bool

var allowedHeaders = map[string]string{"Accept": "", "Content-Type": ""}

var testFiles2EndpointTags = map[string]string{
	"resource_datadog_dashboard_widget_time_test.go":                                     "dashboard",
	"tests/data_source_datadog_api_key_test":                                             "api_keys",
	"tests/data_source_datadog_apm_retention_filters_order_test":                         "apm_retention_filters_order",
	"tests/data_source_datadog_app_builder_app_test":                                     "app_builder_app",
	"tests/data_source_datadog_action_connection_test":                                   "action_connection",
	"tests/data_source_datadog_csm_threats_agent_rule_test":                              "cloud-workload-security",
	"tests/data_source_datadog_csm_threats_agent_rules_test":                             "cloud-workload-security",
	"tests/data_source_datadog_csm_threats_policies_test":                                "cloud-workload-security",
	"tests/data_source_datadog_current_user_test":                                        "users",
	"tests/data_source_datadog_dashboard_list_test":                                      "dashboard-lists",
	"tests/data_source_datadog_dashboard_test":                                           "dashboard",
	"tests/data_source_datadog_feature_flag_test":                                        "feature-flags",
	"tests/data_source_datadog_hosts_test":                                               "hosts",
	"tests/data_source_datadog_integration_aws_logs_services_test":                       "integration-aws",
	"tests/data_source_datadog_integration_aws_available_logs_services_test":             "integration-aws",
	"tests/data_source_datadog_integration_aws_available_namespaces_test":                "integration-aws",
	"tests/data_source_datadog_integration_aws_external_id_test":                         "integration-aws",
	"tests/data_source_datadog_integration_aws_namespace_rules_test":                     "integration-aws",
	"tests/data_source_datadog_integration_aws_iam_permissions_test":                     "integration-aws",
	"tests/data_source_datadog_integration_aws_iam_permissions_standard_test":            "integration-aws",
	"tests/data_source_datadog_integration_aws_iam_permissions_resource_collection_test": "integration-aws",
	"tests/data_source_datadog_integration_slack_channels_test":                          "integration-slack-channel",
	"tests/data_source_datadog_ip_ranges_test":                                           "ip-ranges",
	"tests/data_source_datadog_logs_archives_order_test":                                 "logs-archive",
	"tests/data_source_datadog_logs_indexes_order_test":                                  "logs-index",
	"tests/data_source_datadog_logs_indexes_test":                                        "logs-index",
	"tests/data_source_datadog_logs_pipelines_order_test":                                "logs-pipelines",
	"tests/data_source_datadog_logs_pipelines_test":                                      "logs-pipelines",
	"tests/data_source_datadog_monitor_config_policies_test":                             "monitor-config-policies",
	"tests/data_source_datadog_monitor_config_policy_test":                               "monitor-config-policies",
	"tests/data_source_datadog_metric_active_tags_and_aggregations_test":                 "metrics",
	"tests/data_source_datadog_metric_metadata_test":                                     "metrics",
	"tests/data_source_datadog_metric_tags_test":                                         "metrics",
	"tests/data_source_datadog_metrics_test":                                             "metrics",
	"tests/data_source_datadog_monitor_test":                                             "monitors",
	"tests/data_source_datadog_monitors_test":                                            "monitors",
	"tests/data_source_datadog_organization_settings_test":                               "organization",
	"tests/data_source_datadog_permissions_test":                                         "permissions",
	"tests/data_source_datadog_powerpack_test":                                           "powerpacks",
	"tests/data_source_datadog_reference_table_test":                                     "reference-tables",
	"tests/data_source_datadog_reference_table_rows_test":                                "reference-tables",
	"tests/data_source_datadog_restriction_policy_test":                                  "restriction-policy",
	"tests/data_source_datadog_role_permissions_test":                                    "roles",
	"tests/data_source_datadog_role_test":                                                "roles",
	"tests/data_source_datadog_role_users_test":                                          "roles",
	"tests/data_source_datadog_roles_test":                                               "roles",
	"tests/data_source_datadog_rum_application_test":                                     "rum-application",
	"tests/data_source_datadog_rum_retention_filters_test":                               "rum_retention_filters",
	"tests/data_source_datadog_security_monitoring_filters_test":                         "security-monitoring",
	"tests/data_source_datadog_security_monitoring_rules_test":                           "security-monitoring",
	"tests/data_source_datadog_security_monitoring_suppressions_test":                    "security-monitoring",
	"tests/data_source_datadog_sensitive_data_scanner_group_order_test":                  "sensitive-data-scanner",
	"tests/data_source_datadog_sensitive_data_scanner_standard_pattern_test":             "sensitive-data-scanner",
	"tests/data_source_datadog_service_account_test":                                     "users",
	"tests/data_source_datadog_service_level_objective_test":                             "service-level-objectives",
	"tests/data_source_datadog_service_level_objectives_test":                            "service-level-objectives",
	"tests/data_source_datadog_software_catalog_test":                                    "software-catalog",
	"tests/data_source_datadog_synthetics_global_variable_test":                          "synthetics",
	"tests/data_source_datadog_synthetics_locations_test":                                "synthetics",
	"tests/data_source_datadog_synthetics_test_test":                                     "synthetics",
	"tests/data_source_datadog_team_memberships_test":                                    "team",
	"tests/data_source_datadog_team_test":                                                "team",
	"tests/data_source_datadog_teams_test":                                               "teams",
	"tests/data_source_datadog_user_test":                                                "users",
	"tests/data_source_datadog_users_test":                                               "users",
	"tests/data_source_datadog_workflow_automation_test":                                 "workflow_automation",
	"tests/data_source_datadog_cost_budget_test":                                         "cost-budget",
	"tests/import_datadog_downtime_test":                                                 "downtimes",
	"tests/import_datadog_integration_pagerduty_test":                                    "integration-pagerduty",
	"tests/import_datadog_logs_pipeline_test":                                            "logs-pipelines",
	"tests/import_datadog_monitor_test":                                                  "monitors",
	"tests/import_datadog_user_test":                                                     "users",
	"tests/provider_test":                                                                "terraform",
	"tests/resource_datadog_ai_gateway_governance_test":                                  "ai-gateway",
	"tests/resource_datadog_ai_gateway_rate_limit_test":                                  "ai-gateway",
	"tests/resource_datadog_ai_gateway_data_capture_override_test":                       "ai-gateway",
	"tests/resource_datadog_ai_gateway_model_group_test":                                 "ai-gateway",
	"tests/resource_datadog_ai_gateway_policy_test":                                      "ai-gateway",
	"tests/resource_datadog_ai_gateway_routing_rule_test":                                "ai-gateway",
	"tests/resource_datadog_ai_gateway_budget_test":                                      "ai-gateway",
	"tests/resource_datadog_api_key_test":                                                "api_keys",
	"tests/resource_datadog_apm_retention_filter_test":                                   "apm_retention_filter",
	"tests/resource_datadog_apm_retention_filter_order_test":                             "apm_retention_filter_order",
	"tests/resource_datadog_app_builder_app_test":                                        "app_builder_app",
	"tests/resource_datadog_application_key_test":                                        "application_keys",
	"tests/resource_datadog_appsec_waf_custom_rule_test":                                 "application-security",
	"tests/resource_datadog_appsec_waf_exclusion_filter_test":                            "application-security",
	"tests/resource_datadog_authn_mapping_test":                                          "authn_mapping",
	"tests/resource_datadog_aws_wif_identity_mapping_test":                               "cloud-authentication",
	"tests/resource_datadog_aws_wif_intake_mapping_test":                                 "cloud-authentication",
	"tests/resource_datadog_github_oidc_intake_mapping_test":                             "cloud-authentication",
	"tests/resource_datadog_github_oidc_identity_mapping_test":                           "cloud-authentication",
	"tests/resource_datadog_hcp_terraform_identity_mapping_test":                         "cloud-authentication",
	"tests/resource_datadog_child_organization_test":                                     "organization",
	"tests/resource_datadog_cloud_configuration_rule_test":                               "security-monitoring",
	"tests/resource_datadog_cloud_inventory_sync_config_test":                            "cloud-inventory",
	"tests/resource_datadog_action_connection_test":                                      "action_connection",
	"tests/resource_datadog_action_execution_policy_test":                                "execution_policy",
	"tests/resource_datadog_agentless_scanning_aws_scan_options_test":                    "agentless-scanning",
	"tests/resource_datadog_agentless_scanning_azure_scan_options_test":                  "agentless-scanning",
	"tests/resource_datadog_agentless_scanning_gcp_scan_options_test":                    "agentless-scanning",
	"tests/resource_datadog_ai_gateway_provider_test":                                    "ai-gateway",
	"tests/resource_datadog_csm_threats_agent_rule_test":                                 "cloud-workload-security",
	"tests/resource_datadog_csm_threats_policy_test":                                     "cloud-workload-security",
	"tests/resource_datadog_dashboard_alert_graph_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_alert_value_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_change_test":                                       "dashboards",
	"tests/resource_datadog_dashboard_check_status_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_cross_org_test":                                    "dashboards",
	"tests/resource_datadog_dashboard_distribution_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_event_stream_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_event_timeline_test":                               "dashboards",
	"tests/resource_datadog_dashboard_free_text_test":                                    "dashboards",
	"tests/resource_datadog_dashboard_geomap_test":                                       "dashboards",
	"tests/resource_datadog_dashboard_heatmap_test":                                      "dashboards",
	"tests/resource_datadog_dashboard_hostmap_test":                                      "dashboards",
	"tests/resource_datadog_dashboard_iframe_test":                                       "dashboards",
	"tests/resource_datadog_dashboard_image_test":                                        "dashboards",
	"tests/resource_datadog_dashboard_json_test":                                         "dashboards-json",
	"tests/resource_datadog_dashboard_list_stream_storage_test":                          "dashboards",
	"tests/resource_datadog_dashboard_list_stream_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_list_test":                                         "dashboard-lists",
	"tests/resource_datadog_dashboard_log_stream_test":                                   "dashboards",
	"tests/resource_datadog_dashboard_manage_status_test":                                "dashboards",
	"tests/resource_datadog_dashboard_note_test":                                         "dashboards",
	"tests/resource_datadog_dashboard_powerpack_test":                                    "dashboards",
	"tests/resource_datadog_dashboard_query_table_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_query_value_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_run_workflow_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_scatterplot_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_service_map_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_slo_list_test":                                     "dashboards",
	"tests/resource_datadog_dashboard_slo_test":                                          "dashboards",
	"tests/resource_datadog_dashboard_split_graph_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_style_test":                                        "dashboards",
	"tests/resource_datadog_dashboard_sunburst_test":                                     "dashboards",
	"tests/resource_datadog_dashboard_tab_test":                                          "dashboards",
	"tests/resource_datadog_dashboard_default_timeframe_test":                            "dashboards",
	"tests/resource_datadog_dashboard_test":                                              "dashboards",
	"tests/resource_datadog_dashboard_time_spans_test":                                   "dashboards",
	"tests/resource_datadog_dashboard_timeseries_test":                                   "dashboards",
	"tests/resource_datadog_dashboard_top_list_test":                                     "dashboards",
	"tests/resource_datadog_dashboard_topology_map_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_trace_service_test":                                "dashboards",
	"tests/resource_datadog_dashboard_treemap_test":                                      "dashboards",
	"tests/resource_datadog_secure_embed_dashboard_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_v2_test":                                           "dashboards",
	"tests/resource_datadog_dashboard_v2_timeseries_event_query_test":                    "dashboards",
	"tests/resource_datadog_dashboard_v2_network_device_flows_test":                      "dashboards",
	"tests/resource_datadog_dashboard_v2_funnel_test":                                    "dashboards",
	"tests/resource_datadog_dashboard_v2_hostmap_infrastructure_test":                    "dashboards",
	"tests/resource_datadog_dashboard_v2_hostmap_ddsql_test":                             "dashboards",
	"tests/resource_datadog_dashboard_v2_heatmap_histogram_test":                         "dashboards",
	"tests/resource_datadog_dashboard_v2_bar_chart_test":                                 "dashboards",
	"tests/resource_datadog_dashboard_v2_sankey_test":                                    "dashboards",
	"tests/resource_datadog_dashboard_v2_wildcard_test":                                  "dashboards",
	"tests/resource_datadog_dashboard_v2_point_plot_test":                                "dashboards",
	"tests/resource_datadog_dashboard_v2_distribution_histogram_test":                    "dashboards",
	"tests/resource_datadog_dashboard_v2_embedded_app_test":                              "dashboards",
	"tests/resource_datadog_dashboard_v2_apm_metrics_query_test":                         "dashboards",
	"tests/resource_datadog_dashboard_v2_wildcard_histogram_test":                        "dashboards",
	"tests/resource_datadog_dashboard_v2_toplist_sort_test":                              "dashboards",
	"tests/resource_datadog_dashboard_v2_toplist_display_test":                           "dashboards",
	"tests/resource_datadog_dashboard_v2_query_value_conditional_formats_test":           "dashboards",
	"tests/resource_datadog_dashboard_v2_query_value_comparison_test":                    "dashboards",
	"tests/resource_datadog_dashboard_v2_query_table_sort_test":                          "dashboards",
	"tests/resource_datadog_dashboard_v2_timeseries_legend_columns_test":                 "dashboards",
	"tests/resource_datadog_dashboard_v2_tab_test":                                       "dashboards",
	"tests/resource_datadog_dashboard_v2_treemap_style_sort_test":                        "dashboards",
	"tests/resource_datadog_dashboard_v2_sunburst_sort_test":                             "dashboards",
	"tests/resource_datadog_dashboard_v2_product_analytics_queries_test":                 "dashboards",
	"tests/resource_datadog_dashboard_v2_product_analytics_widgets_test":                 "dashboards",
	"tests/resource_datadog_dashboard_v2_funnel_grouped_display_test":                    "dashboards",
	"tests/resource_datadog_dashboard_v2_sankey_audience_test":                           "dashboards",
	"tests/resource_datadog_dataset_test":                                                "dataset",
	"tests/resource_datadog_datastore_test":                                              "datastores",
	"tests/resource_datadog_datastore_item_test":                                         "datastores",
	"tests/resource_datadog_domain_allowlist_test":                                       "domain-allowlist",
	"tests/resource_datadog_feature_flag_test":                                           "feature-flags",
	"tests/resource_datadog_fleet_access_scope_live_test":                                "fleet-automation",
	"tests/resource_datadog_fleet_schedule_live_test":                                    "fleet-automation",
	"tests/resource_datadog_security_notification_rule_test":                             "security_notification_rule",
	"tests/resource_datadog_security_findings_notification_rule_test":                    "security_findings_notification_rule",
	"tests/data_source_datadog_security_findings_notification_rule_test":                 "security_findings_notification_rule",
	"tests/resource_datadog_observability_pipeline_test":                                 "observability-pipelines",
	"tests/resource_datadog_openapi_api_test":                                            "apimanagement",
	"tests/resource_datadog_powerpack_test":                                              "powerpacks",
	"tests/resource_datadog_powerpack_alert_graph_test":                                  "powerpacks",
	"tests/resource_datadog_powerpack_alert_value_test":                                  "powerpacks",
	"tests/resource_datadog_powerpack_change_test":                                       "powerpacks",
	"tests/resource_datadog_powerpack_check_status_test":                                 "powerpacks",
	"tests/resource_datadog_powerpack_distribution_test":                                 "powerpacks",
	"tests/resource_datadog_powerpack_event_stream_test":                                 "powerpacks",
	"tests/resource_datadog_powerpack_event_timeline_test":                               "powerpacks",
	"tests/resource_datadog_powerpack_geomap_test":                                       "powerpacks",
	"tests/resource_datadog_powerpack_iframe_test":                                       "powerpacks",
	"tests/resource_datadog_powerpack_image_test":                                        "powerpacks",
	"tests/resource_datadog_powerpack_free_text_test":                                    "powerpacks",
	"tests/resource_datadog_powerpack_heatmap_test":                                      "powerpacks",
	"tests/resource_datadog_powerpack_hostmap_test":                                      "powerpacks",
	"tests/resource_datadog_powerpack_list_stream_test":                                  "powerpacks",
	"tests/resource_datadog_powerpack_log_stream_test":                                   "powerpacks",
	"tests/resource_datadog_powerpack_manage_status_test":                                "powerpacks",
	"tests/resource_datadog_powerpack_note_test":                                         "powerpacks",
	"tests/resource_datadog_powerpack_query_table_test":                                  "powerpacks",
	"tests/resource_datadog_powerpack_query_value_test":                                  "powerpacks",
	"tests/resource_datadog_powerpack_run_workflow_test":                                 "powerpacks",
	"tests/resource_datadog_powerpack_scatterplot_test":                                  "powerpacks",
	"tests/resource_datadog_powerpack_servicemap_test":                                   "powerpacks",
	"tests/resource_datadog_powerpack_slo_test":                                          "powerpacks",
	"tests/resource_datadog_powerpack_slo_list_test":                                     "powerpacks",
	"tests/resource_datadog_powerpack_sunburst_test":                                     "powerpacks",
	"tests/resource_datadog_powerpack_timeseries_test":                                   "powerpacks",
	"tests/resource_datadog_powerpack_toplist_test":                                      "powerpacks",
	"tests/resource_datadog_powerpack_topology_map_test":                                 "powerpacks",
	"tests/resource_datadog_powerpack_trace_service_test":                                "powerpacks",
	"tests/resource_datadog_powerpack_treemap_test":                                      "powerpacks",
	"tests/resource_datadog_downtime_test":                                               "downtimes",
	"tests/resource_datadog_downtime_schedule_test":                                      "downtimes",
	"tests/resource_datadog_integration_aws_lambda_arn_test":                             "integration-aws",
	"tests/resource_datadog_integration_aws_log_collection_test":                         "integration-aws",
	"tests/resource_datadog_integration_aws_tag_filter_test":                             "integration-aws",
	"tests/resource_datadog_integration_aws_test":                                        "integration-aws",
	"tests/data_source_datadog_integration_aws_account_test":                             "integration-aws",
	"tests/resource_datadog_integration_aws_account_test":                                "integration-aws",
	"tests/resource_datadog_integration_aws_account_ccm_config_test":                     "integration-aws",
	"tests/resource_datadog_integration_aws_event_bridge_test":                           "integration-aws",
	"tests/resource_datadog_integration_aws_external_id_test":                            "integration-aws",
	"tests/resource_datadog_integration_azure_test":                                      "integration-azure",
	"tests/resource_datadog_integration_cloudflare_account_test":                         "integration-cloudflare",
	"tests/resource_datadog_integration_confluent_account_test":                          "integration-confluend-account",
	"tests/resource_datadog_integration_confluent_resource_test":                         "integration-confluend-resource",
	"tests/resource_datadog_integration_fastly_account_test":                             "integration-fastly-account",
	"tests/resource_datadog_integration_gcp_sts_test":                                    "integration-gcp",
	"tests/resource_datadog_integration_gcp_test":                                        "integration-gcp",
	"tests/resource_datadog_integration_microsoft_teams_handle_test":                     "integration-microsoft-teams",
	"tests/resource_datadog_integration_ms_teams_workflows_handle_test":                  "integration-microsoft-teams",
	"tests/resource_datadog_integration_opsgenie_service_object_test":                    "integration-opsgenie-service",
	"tests/resource_datadog_integration_pagerduty_service_object_test":                   "integration-pagerduty",
	"tests/resource_datadog_integration_pagerduty_test":                                  "integration-pagerduty",
	"tests/resource_datadog_integration_slack_channel_test":                              "integration-slack-channel",
	"tests/resource_datadog_ip_allowlist_test":                                           "ip_allowlist",
	"tests/resource_datadog_logs_archive_order_test":                                     "logs-archive-order",
	"tests/resource_datadog_logs_archive_test":                                           "logs-archive",
	"tests/resource_datadog_logs_custom_destination_test":                                "logs-custom-destination",
	"tests/resource_datadog_logs_custom_pipeline_test":                                   "logs-pipelines",
	"tests/resource_datadog_event_pipeline_test":                                         "event-pipelines",
	"tests/resource_datadog_event_pipeline_order_test":                                   "event-pipelines",
	"tests/resource_datadog_logs_index_test":                                             "logs-index",
	"tests/resource_datadog_logs_metric_test":                                            "logs-metric",
	"tests/resource_datadog_logs_restriction_query_test":                                 "logs-restriction-queries",
	"tests/resource_datadog_metric_metadata_test":                                        "metrics",
	"tests/resource_datadog_derived_metric_test":                                         "metrics",
	"tests/resource_datadog_historical_metrics_configuration_test":                       "metrics",
	"tests/resource_datadog_metric_tag_configuration_test":                               "metrics",
	"tests/resource_datadog_tag_indexing_rule_test":                                      "metrics",
	"tests/resource_datadog_tag_indexing_rule_exemption_test":                            "metrics",
	"tests/resource_datadog_tag_indexing_rule_order_test":                                "metrics",
	"tests/resource_datadog_monitor_config_policy_test":                                  "monitor-config-policies",
	"tests/resource_datadog_monitor_fwprovider_test":                                     "monitors",
	"tests/resource_datadog_monitor_json_test":                                           "monitors-json",
	"tests/resource_datadog_monitor_notification_rule_test":                              "monitor-notification-rule",
	"tests/resource_datadog_monitor_test":                                                "monitors",
	"tests/resource_datadog_on_call_escalation_policy_test":                              "on-call",
	"tests/resource_datadog_on_call_schedule_test":                                       "on-call",
	"tests/resource_datadog_on_call_team_routing_rules_test":                             "on-call",
	"tests/resource_datadog_on_call_user_notification_channel_test":                      "on-call",
	"tests/resource_datadog_on_call_user_notification_rule_test":                         "on-call",
	"tests/resource_datadog_organization_settings_test":                                  "organization",
	"tests/resource_datadog_org_connection_test":                                         "org_connection",
	"tests/resource_datadog_org_group_test":                                              "org_group",
	"tests/resource_datadog_org_group_membership_test":                                   "org_group_membership",
	"tests/resource_datadog_org_group_policy_test":                                       "org_group_policy",
	"tests/resource_datadog_org_group_policy_override_test":                              "org_group_policy_override",
	"tests/data_source_datadog_org_groups_test":                                          "org_group",
	"tests/data_source_datadog_org_group_memberships_test":                               "org_group_membership",
	"tests/data_source_datadog_org_group_policies_test":                                  "org_group_policy",
	"tests/data_source_datadog_org_group_policy_overrides_test":                          "org_group_policy_override",
	"tests/resource_datadog_reference_table_test":                                        "reference-tables",
	"tests/resource_datadog_restriction_policy_test":                                     "restriction-policy",
	"tests/resource_datadog_role_test":                                                   "roles",
	"tests/resource_datadog_rum_application_test":                                        "rum-application",
	"tests/resource_datadog_rum_metric_test":                                             "rum-metric",
	"tests/resource_datadog_rum_operation_journey_link_test":                             "rum-operation",
	"tests/resource_datadog_rum_operation_test":                                          "rum-operation",
	"tests/resource_datadog_rum_retention_filter_test":                                   "rum-retention-filter",
	"tests/resource_datadog_rum_retention_filters_order_test":                            "rum-retention-filters-order",
	"tests/resource_datadog_saml_idp_metadata_test":                                      "organization",
	"tests/resource_datadog_screenboard_test":                                            "dashboards",
	"tests/resource_datadog_security_analyst_situational_knowledge_test":                 "security-monitoring",
	"tests/resource_datadog_security_analyst_skill_test":                                 "security-monitoring",
	"tests/resource_datadog_security_findings_default_inbox_rule_test":                   "security-monitoring",
	"tests/resource_datadog_security_findings_due_date_rule_test":                        "security-monitoring",
	"tests/resource_datadog_security_findings_due_date_rules_order_test":                 "security-monitoring",
	"tests/resource_datadog_security_findings_inbox_rule_test":                           "security-monitoring",
	"tests/resource_datadog_security_findings_inbox_rules_order_test":                    "security-monitoring",
	"tests/resource_datadog_security_findings_mute_rule_test":                            "security-monitoring",
	"tests/resource_datadog_security_findings_mute_rules_order_test":                     "security-monitoring",
	"tests/resource_datadog_security_findings_severity_modifier_rule_test":               "security-monitoring",
	"tests/resource_datadog_security_findings_severity_modifier_rules_order_test":        "security-monitoring",
	"tests/resource_datadog_security_findings_ticket_creation_rule_test":                 "security-monitoring",
	"tests/resource_datadog_security_findings_ticket_creation_rules_order_test":          "security-monitoring",
	"tests/resource_datadog_security_monitoring_default_rule_migration_test":             "security-monitoring",
	"tests/resource_datadog_security_monitoring_default_rule_test":                       "security-monitoring",
	"tests/resource_datadog_security_monitoring_filter_test":                             "security-monitoring",
	"tests/resource_datadog_security_monitoring_filter_migration_test":                   "security-monitoring",
	"tests/resource_datadog_security_monitoring_rule_json_test":                          "security-monitoring",
	"tests/resource_datadog_security_monitoring_rule_test":                               "security-monitoring",
	"tests/resource_datadog_security_monitoring_rule_migration_test":                     "security-monitoring",
	"tests/resource_datadog_security_monitoring_suppression_test":                        "security-monitoring",
	"tests/resource_datadog_security_monitoring_critical_asset_test":                     "security-monitoring",
	"tests/resource_datadog_security_analyst_global_knowledge_test":                      "security-monitoring",
	"tests/resource_datadog_sensitive_data_scanner_group_order_test":                     "sensitive-data-scanner",
	"tests/resource_datadog_sensitive_data_scanner_group_test":                           "sensitive-data-scanner",
	"tests/resource_datadog_sensitive_data_scanner_rule_test":                            "sensitive-data-scanner",
	"tests/resource_datadog_service_account_application_key_test":                        "users",
	"tests/resource_datadog_service_account_test":                                        "users",
	"tests/resource_datadog_service_access_token_test":                                   "users",
	"tests/resource_datadog_service_definition_yaml_test":                                "service-definition",
	"tests/resource_datadog_service_level_objective_test":                                "service-level-objectives",
	"tests/resource_datadog_slo_correction_test":                                         "slo_correction",
	"tests/resource_datadog_software_catalog_test":                                       "software-catalog",
	"tests/resource_datadog_spans_metric_test":                                           "spans-metric",
	"tests/resource_datadog_synthetics_concurrency_cap_test":                             "synthetics",
	"tests/resource_datadog_synthetics_global_variable_test":                             "synthetics",
	"tests/resource_datadog_synthetics_private_location_test":                            "synthetics",
	"tests/resource_datadog_synthetics_suite_test":                                       "synthetics",
	"tests/resource_datadog_synthetics_test_test":                                        "synthetics",
	"tests/resource_datadog_team_link_test":                                              "team",
	"tests/resource_datadog_team_membership_test":                                        "team",
	"tests/resource_datadog_team_permission_setting_test":                                "team",
	"tests/resource_datadog_team_test":                                                   "team",
	"tests/resource_datadog_team_hierarchy_links_test":                                   "team",
	"tests/resource_datadog_team_notification_rule_test":                                 "team",
	"tests/resource_datadog_team_connection_test":                                        "team",
	"tests/resource_datadog_team_sync_test":                                              "team",
	"tests/data_source_datadog_team_notification_rule_test":                              "team",
	"tests/data_source_datadog_team_notification_rules_test":                             "team",
	"tests/resource_datadog_timeboard_test":                                              "dashboards",
	"tests/resource_datadog_user_test":                                                   "users",
	"tests/resource_datadog_usage_quota_test":                                            "usage-quotas",
	"tests/resource_datadog_user_role_test":                                              "roles",
	"tests/resource_datadog_webhook_custom_variable_test":                                "webhook_custom_variable",
	"tests/resource_datadog_webhook_oauth2_client_credentials_test":                      "webhook_oauth2_client_credentials",
	"tests/resource_datadog_webhook_test":                                                "webhook",
	"tests/resource_datadog_workflow_automation_test":                                    "workflow_automation",
	"tests/resource_datadog_compliance_resource_evaluation_filter_test":                  "resource_filters",
	"tests/resource_datadog_compliance_custom_framework_test":                            "compliance_custom_framework",
	"tests/resource_datadog_cost_budget_test":                                            "cost-budget",
	"tests/resource_datadog_cost_custom_forecast_test":                                   "cost-custom-forecast",
	"tests/resource_datadog_tag_pipeline_ruleset_test":                                   "tag-pipeline",
	"tests/data_source_datadog_tag_pipeline_ruleset_test":                                "tag-pipeline",
	"tests/resource_datadog_tag_pipeline_rulesets_test":                                  "tag-pipeline",
	"tests/resource_datadog_tag_rule_test":                                               "tag-rules",
	"tests/resource_datadog_app_key_registration_test":                                   "app_key_registration",
	"tests/resource_datadog_aws_cur_config_test":                                         "cost-management",
	"tests/resource_datadog_case_management_project_test":                                "case-management",
	"tests/data_source_datadog_case_management_project_test":                             "case-management",
	"tests/resource_datadog_gcp_uc_config_test":                                          "cost-management",
	"tests/resource_datadog_azure_uc_config_test":                                        "cost-management",
	"tests/resource_datadog_custom_allocation_rule_test":                                 "cost-management",
	"tests/resource_datadog_custom_allocation_rules_test":                                "cost-management",
	"tests/resource_datadog_incident_type_test":                                          "incidents",
	"tests/data_source_datadog_incident_type_test":                                       "incidents",
	"tests/resource_datadog_incident_notification_template_test":                         "incidents",
	"tests/data_source_datadog_incident_notification_template_test":                      "incidents",
	"tests/resource_datadog_incident_notification_rule_test":                             "incidents",
	"tests/data_source_datadog_incident_notification_rule_test":                          "incidents",
	"tests/resource_datadog_incident_user_defined_field_test":                            "incidents",
	"tests/resource_datadog_incident_user_defined_role_test":                             "incidents",
	"tests/resource_datadog_deployment_gate_test":                                        "deployment-gates",
	"tests/resource_datadog_governance_control_test":                                     "governance-console",
	"tests/resource_datadog_telemetry_quota_test":                                        "governance-console",
	"tests/resource_datadog_status_page_test":                                            "status-page",
	"tests/resource_datadog_status_page_component_test":                                  "status-page",
	"tests/resource_datadog_status_page_degradation_template_test":                       "status-page",
	"tests/resource_datadog_status_page_email_access_policy_test":                        "status-page",
	"tests/resource_datadog_status_page_maintenance_template_test":                       "status-page",
	"tests/resource_datadog_feature_flag_environment_test":                               "feature-flags",
}

// getEndpointTagValue traverses callstack frames to find the test function that invoked this call;
// it then matches the file defining this function against testFiles2EndpointTags to figure out
// the tag value to set on span
func getEndpointTagValue(t *testing.T) (string, error) {
	var pcs [512]uintptr
	var frame runtime.Frame
	more := true
	n := runtime.Callers(1, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	functionFile := ""
	testName := t.Name()
	for more {
		frame, more = frames.Next()
		// nested test functions like `TestAuthenticationValidate/200_Valid` will have frame.Function ending with
		// ".funcX", `e.g. datadog.TestAuthenticationValidate.func1`, so trim everything after last "/" in test name
		// and everything after last "." in frame function name
		frameFunction := frame.Function
		if strings.Contains(testName, "/") {
			testName = testName[:strings.LastIndex(testName, "/")]
			frameFunction = frameFunction[:strings.LastIndex(frameFunction, ".")]
		}
		if strings.HasSuffix(frameFunction, "."+testName) {
			functionFile = frame.File
			// when we find the frame with the current test function, match it against testFiles2EndpointTags
			for file, tag := range testFiles2EndpointTags {
				if strings.HasSuffix(functionFile, fmt.Sprintf("datadog/%s.go", file)) {
					return tag, nil
				}
			}
		}
	}
	return "", fmt.Errorf(
		"Endpoint tag for test file %s not found in datadog/provider_test.go, please add it to `testFiles2EndpointTags`",
		functionFile)
}

func isRecording() bool {
	return os.Getenv("RECORD") == "true"
}

func isReplaying() bool {
	return os.Getenv("RECORD") == "false"
}

// skipUnlessReplaying skips tests whose live API calls need org state that the test org does not have.
func skipUnlessReplaying(t *testing.T, reason string) {
	t.Helper()
	if !isReplaying() {
		t.Skipf("replay-only test (RECORD=false): %s", reason)
	}
}

func isDebug() bool {
	return os.Getenv("DEBUG") == "true"
}

func isAPIKeySet() bool {
	if os.Getenv(testAPIKeyEnvName) != "" {
		return true
	}
	return false
}

func isAPPKeySet() bool {
	if os.Getenv(testAPPKeyEnvName) != "" {
		return true
	}
	return false
}

func isTestOrg() bool {
	if isTestOrgC != nil {
		return *isTestOrgC
	}

	var apiURL string
	if apiURL = os.Getenv(testAPIUrlEnvName); apiURL == "" {
		apiURL = "https://api.datadoghq.com"
	}

	// If keys belong to test org, then this get will succeed, otherwise it will fail with 400
	publicID := ddTestOrg
	if v := os.Getenv(testOrgEnvName); v != "" {
		publicID = v
		// If DD_TEST_ORG is explicitly set, validate by checking current_user endpoint
		// instead of org endpoint (which requires admin permissions)
		client := &http.Client{}
		req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/v2/current_user", strings.TrimRight(apiURL, "/")), nil)
		req.Header.Add("DD-API-KEY", os.Getenv(testAPIKeyEnvName))
		req.Header.Add("DD-APPLICATION-KEY", os.Getenv(testAPPKeyEnvName))
		resp, err := client.Do(req)
		if err != nil || resp.StatusCode != 200 {
			r := false
			isTestOrgC = &r
			return r
		}
		// Parse response to check if org public_id matches
		var result map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&result); err == nil {
			if data, ok := result["data"].(map[string]interface{}); ok {
				if relationships, ok := data["relationships"].(map[string]interface{}); ok {
					if org, ok := relationships["org"].(map[string]interface{}); ok {
						if _, ok := org["data"].(map[string]interface{}); ok {
							// Check included orgs for public_id match
							if included, ok := result["included"].([]interface{}); ok {
								for _, item := range included {
									if itemMap, ok := item.(map[string]interface{}); ok {
										if itemType, _ := itemMap["type"].(string); itemType == "orgs" {
											if attrs, ok := itemMap["attributes"].(map[string]interface{}); ok {
												if publicIDAttr, ok := attrs["public_id"].(string); ok && publicIDAttr == publicID {
													r := true
													isTestOrgC = &r
													return r
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
		resp.Body.Close()
		r := false
		isTestOrgC = &r
		return r
	}

	client := &http.Client{}
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/%s/%s", strings.TrimRight(apiURL, "/"), "api/v1/org", publicID), nil)
	req.Header.Add("DD-API-KEY", os.Getenv(testAPIKeyEnvName))
	req.Header.Add("DD-APPLICATION-KEY", os.Getenv(testAPPKeyEnvName))
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		r := false
		isTestOrgC = &r
		return r
	}
	r := true
	isTestOrgC = &r
	return r
}

// isCIRun returns true if the CI environment variable is set to "true"
func isCIRun() bool {
	return os.Getenv("CI") == "true"
}

func setClock(t *testing.T) clockwork.FakeClock {
	os.MkdirAll("cassettes", 0755)
	f, err := os.Create(fmt.Sprintf("cassettes/%s.freeze", t.Name()))
	if err != nil {
		t.Fatalf("Could not set clock: %v", err)
	}
	defer f.Close()
	now := clockwork.NewRealClock().Now()
	f.WriteString(now.Format(time.RFC3339Nano))
	return clockwork.NewFakeClockAt(now)
}

func restoreClock(t *testing.T) clockwork.FakeClock {
	data, err := os.ReadFile(fmt.Sprintf("cassettes/%s.freeze", t.Name()))
	if err != nil {
		t.Logf("Could not load clock: %v", err)
		return setClock(t)
	}
	now, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("Could not parse clock date: %v", err)
	}
	return clockwork.NewFakeClockAt(now)
}

func testClock(t *testing.T) clockwork.FakeClock {
	return testClockWithName(t, t.Name())
}

func testClockWithName(t *testing.T, name string) clockwork.FakeClock {
	if isRecording() {
		return setClock(t)
	} else if isReplaying() {
		return restoreClockWithName(t, name)
	}
	// do not set or restore frozen time
	return clockwork.NewFakeClockAt(clockwork.NewRealClock().Now())
}

func restoreClockWithName(t *testing.T, name string) clockwork.FakeClock {
	data, err := os.ReadFile(fmt.Sprintf("cassettes/%s.freeze", name))
	if err != nil {
		t.Logf("Could not load clock for %s: %v", name, err)
		return setClock(t)
	}
	now, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("Could not parse clock date: %v", err)
	}
	return clockwork.NewFakeClockAt(now)
}

func clockFromContext(ctx context.Context) clockwork.FakeClock {
	return ctx.Value(clockContextKey("clock")).(clockwork.FakeClock)
}

// uniqueEntityName will return a unique string that can be used as a title/description/summary/...
// of an API entity. When used in Azure Pipelines and RECORD=true or RECORD=none, it will include
// BuildId to enable mapping resources that weren't deleted to builds.
func uniqueEntityName(ctx context.Context, t *testing.T) string {
	name := withUniqueSurrounding(clockFromContext(ctx), t.Name())
	return name
}

// SecurePath replaces all dangerous characters in the path.
func SecurePath(path string) string {
	badChars := []string{"\\", "?", "%", "*", ":", "|", `"`, "<", ">"}
	for _, c := range badChars {
		path = strings.ReplaceAll(path, c, "_")
	}
	return filepath.Clean(path)
}

// withUniqueSurrounding will wrap a string that can be used as a title/description/summary/...
// of an API entity. When used in Azure Pipelines and RECORD=true or RECORD=none, it will include
// BuildId to enable mapping resources that weren't deleted to builds.
func withUniqueSurrounding(clock clockwork.FakeClock, name string) string {
	buildID, present := os.LookupEnv("BUILD_BUILDID")
	if !present || !isCIRun() || isReplaying() {
		buildID = "local"
	}

	// NOTE: some endpoints have limits on certain fields (e.g. Roles V2 names can only be 55 chars long),
	// so we need to keep this short
	result := fmt.Sprintf("tf-%s-%s-%d", SecurePath(name), buildID, clock.Now().Unix())
	// In case this is used in URL, make sure we replace the slash that is added by subtests
	result = strings.ReplaceAll(result, "/", "-")
	return result
}

// uniqueAWSAccountID takes uniqueEntityName result, hashes it to get a unique string
// and then returns first 12 characters (numerical only), so that the value can be used
// as AWS account ID and is still as unique as possible, it changes in CI, but is stable locally
func uniqueAWSAccountID(ctx context.Context, t *testing.T) string {
	uniq := uniqueEntityName(ctx, t)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(uniq)))
	result := ""
	for _, r := range hash {
		result = fmt.Sprintf("%s%s", result, strconv.Itoa(int(r)))
	}
	return result[:12]
}

// uniqueGCPProjectID matches the GCP project ID format: lowercase, starts with a letter, 6-30 chars.
func uniqueGCPProjectID(ctx context.Context, t *testing.T) string {
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(uniqueEntityName(ctx, t))))
	return "tf-" + hash[:17]
}

// uniqueAgentRuleName takes the current/frozen time and uses it to generate a unique agent
// rule name that changes in CI, but is stable locally.
func uniqueAgentRuleName(ctx context.Context) string {
	var seededRand *rand.Rand = rand.New(rand.NewSource(clockFromContext(ctx).Now().Unix()))
	charset := "abcdefghijklmnopqrstuvwxyz"
	nameLength := 10
	var buf bytes.Buffer
	buf.Grow(nameLength)
	for i := 0; i < nameLength; i++ {
		buf.WriteString(string(charset[seededRand.Intn(len(charset))]))
	}
	return buf.String()
}

// uniqueAWSAccessKeyID takes uniqueEntityName result, hashes it to get a unique string
// and then returns first 16 characters (numerical only), so that the value can be used
// as AWS account ID and is still as unique as possible, it changes in CI, but is stable locally
func uniqueAWSAccessKeyID(ctx context.Context, t *testing.T) string {
	uniq := uniqueEntityName(ctx, t)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(uniq)))
	result := "AKIA"
	for _, r := range hash {
		result = fmt.Sprintf("%s%s", result, strconv.Itoa(int(r)))
	}
	return result[:16]
}

// uniqueDatasetName generates a unique string that is under the 40 characters dataset name limit
func uniqueDatasetName(ctx context.Context, t *testing.T) string {
	result := fmt.Sprintf("tf-test-%s-%d", strings.TrimPrefix(SecurePath(t.Name()), "TestAccDatadogDataset_"), clockFromContext(ctx).Now().Unix())
	return result
}

func removeURLSecrets(u *url.URL) *url.URL {
	query := u.Query()
	query.Del("api_key")
	query.Del("application_key")
	u.RawQuery = query.Encode()
	return u
}

func initRecorder(t *testing.T) *recorder.Recorder {
	return initRecorderWithName(t, t.Name())
}

func initRecorderWithName(t *testing.T, cassetteName string) *recorder.Recorder {
	var mode recorder.Mode
	if isRecording() {
		mode = recorder.ModeRecordOnly
	} else if isReplaying() {
		mode = recorder.ModeReplayOnly
	} else {
		mode = recorder.ModePassthrough
	}

	opts := &recorder.Options{
		CassetteName:       fmt.Sprintf("cassettes/%s", cassetteName),
		Mode:               mode,
		SkipRequestLatency: true,
		RealTransport:      http.DefaultTransport,
	}

	rec, err := recorder.NewWithOptions(opts)
	if err != nil {
		t.Fatalf("Failed to initialize cassette recorder for %q: %v", cassetteName, err)
	}

	rec.SetMatcher(matchInteraction)

	redactHook := func(i *cassette.Interaction) error {
		u, err := url.Parse(i.Request.URL)
		if err != nil {
			return err
		}
		i.Request.URL = removeURLSecrets(u).String()

		filterHeaders(i)
		return nil
	}
	rec.AddHook(redactHook, recorder.AfterCaptureHook)

	return rec
}

// filterHeaders filter out headers
func filterHeaders(i *cassette.Interaction) {
	requestHeadersCopy := i.Request.Headers.Clone()
	responseHeadersCopy := i.Response.Headers.Clone()

	for k := range requestHeadersCopy {
		if _, ok := allowedHeaders[k]; !ok {
			i.Request.Headers.Del(k)
		}
	}
	for k := range responseHeadersCopy {
		if _, ok := allowedHeaders[k]; !ok {
			i.Response.Headers.Del(k)
		}
	}
}

// matchInteraction checks if the request matches a store request in the given cassette.
func matchInteraction(r *http.Request, i cassette.Request) bool {
	// Default matching on method and URL without secrets
	if !(r.Method == i.Method && removeURLSecrets(r.URL).String() == i.URL) {
		log.Printf("HTTP method: %s != %s; URL: %s != %s", r.Method, i.Method, removeURLSecrets(r.URL), i.URL)
		return false
	}

	// Request does not contain body (e.g. `GET`)
	if r.Body == nil {
		log.Printf("request body is empty and cassette body is: %s", i.Body)
		return i.Body == ""
	}

	// Load request body
	var b bytes.Buffer
	if _, err := b.ReadFrom(r.Body); err != nil {
		log.Printf("could not read request body: %v\n", err)
		return false
	}
	r.Body = io.NopCloser(&b)

	matched := b.String() == "" || b.String() == i.Body

	// Normalize JSON bodies so key ordering differences don't cause mismatches.
	// This allows v1 (struct serialization) and v2 (map serialization) to share cassettes.
	if !matched && isJSONBody(b.String()) && isJSONBody(i.Body) {
		matched = jsonEquivalent(b.String(), i.Body)
	}

	// Ignore boundary differences for multipart/form-data content
	if !matched && strings.HasPrefix(r.Header["Content-Type"][0], "multipart/form-data") {
		rl := strings.Split(strings.TrimSpace(b.String()), "\n")
		cl := strings.Split(strings.TrimSpace(i.Body), "\n")
		if len(rl) > 1 && len(cl) > 1 {
			rs := strings.Join(rl[1:len(rl)-1], "\n")
			cs := strings.Join(cl[1:len(cl)-1], "\n")
			if rs == cs {
				matched = true
			}
		}
	}

	if !matched {
		log.Printf("%s != %s", b.String(), i.Body)
		log.Printf("full cassette info: %v", i)
		log.Printf("full request info: %v", *r)
	}
	return matched
}

// jsonEquivalent compares two JSON strings for semantic equality, ignoring:
//   - key ordering (Go map vs struct serialization)
//   - absent vs zero-value fields ("id":"" vs no "id" key)
//   - widget IDs the cassette did not record (see dropUnrecordedWidgetIDs)
//
// This allows v1 (typed struct serialization) and v2 (map serialization) request
// bodies to match against the same cassette.
func jsonEquivalent(a, b string) bool {
	var va, vb interface{}
	if err := json.Unmarshal([]byte(a), &va); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(b), &vb); err != nil {
		return false
	}
	dropUnrecordedWidgetIDs(va, vb)
	return deepEquivalent(va, vb)
}

// dropUnrecordedWidgetIDs removes numeric widget "id" fields from the request
// wherever the matching cassette widget has none. v1 never sent widget IDs on
// update, while v2 sends back the IDs it read from state, so v1-era cassettes
// would otherwise never match. Cassettes that do record widget IDs still
// require an exact match.
func dropUnrecordedWidgetIDs(req, cas interface{}) {
	switch rv := req.(type) {
	case map[string]interface{}:
		cv, ok := cas.(map[string]interface{})
		if !ok {
			return
		}
		for k, v := range rv {
			if k == "widgets" {
				rw, rok := v.([]interface{})
				cw, cok := cv[k].([]interface{})
				if rok && cok && len(rw) == len(cw) {
					for i := range rw {
						rWidget, rok := rw[i].(map[string]interface{})
						cWidget, cok := cw[i].(map[string]interface{})
						if !rok || !cok {
							continue
						}
						if _, isNum := rWidget["id"].(float64); isNum {
							if _, recorded := cWidget["id"]; !recorded {
								delete(rWidget, "id")
							}
						}
					}
				}
			}
			dropUnrecordedWidgetIDs(v, cv[k])
		}
	case []interface{}:
		cv, ok := cas.([]interface{})
		if !ok || len(rv) != len(cv) {
			return
		}
		for i := range rv {
			dropUnrecordedWidgetIDs(rv[i], cv[i])
		}
	}
}

// deepEquivalent recursively compares two JSON values, treating absent keys
// as equivalent to zero values (empty string, empty array, nil, false, 0).
func deepEquivalent(a, b interface{}) bool {
	// Both nil
	if a == nil && b == nil {
		return true
	}

	// One nil, the other must be a zero value
	if a == nil {
		return isZeroValue(b)
	}
	if b == nil {
		return isZeroValue(a)
	}

	switch av := a.(type) {
	case map[string]interface{}:
		bv, ok := b.(map[string]interface{})
		if !ok {
			return false
		}
		// Check all keys from both maps
		allKeys := make(map[string]bool)
		for k := range av {
			allKeys[k] = true
		}
		for k := range bv {
			allKeys[k] = true
		}
		for k := range allKeys {
			if !deepEquivalent(av[k], bv[k]) {
				return false
			}
		}
		return true

	case []interface{}:
		bv, ok := b.([]interface{})
		if !ok {
			return false
		}
		if len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !deepEquivalent(av[i], bv[i]) {
				return false
			}
		}
		return true

	default:
		return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
	}
}

// isZeroValue returns true if v is a JSON zero value (empty string, empty array, 0, false, nil).
func isZeroValue(v interface{}) bool {
	switch tv := v.(type) {
	case nil:
		return true
	case string:
		return tv == ""
	case float64:
		return tv == 0
	case bool:
		return !tv
	case []interface{}:
		return len(tv) == 0
	case map[string]interface{}:
		return len(tv) == 0
	}
	return false
}

// isJSONBody returns true if s looks like a JSON object or array.
func isJSONBody(s string) bool {
	s = strings.TrimSpace(s)
	return (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"))
}

func testSpan(ctx context.Context, t *testing.T) context.Context {
	t.Helper()
	tag, err := getEndpointTagValue(t)
	if err != nil {
		t.Fatal(err.Error())
	}

	ctx, finish := ddtesting.StartTestWithContext(ctx, t, ddtesting.WithSkipFrames(3), ddtesting.WithSpanOptions(
		// Set resource name to TestName
		tracer.ResourceName(t.Name()),

		// We need to make the tag be something that is then searchable in monitors
		// https://docs.datadoghq.com/tracing/guide/metrics_namespace/#errors
		// "version" is really the only one we can use here
		// NOTE: version is treated in slightly different way, because it's a special tag;
		// if we set it in StartSpanFromContext, it would get overwritten
		tracer.Tag(ext.Version, tag),
	))
	t.Cleanup(finish)
	return ctx
}

func initAccProvider(ctx context.Context, t *testing.T, httpClient *http.Client) *schema.Provider {
	return initAccProviderWithClock(ctx, t, httpClient, testClock(t))
}

func initAccProviderWithClock(ctx context.Context, t *testing.T, httpClient *http.Client, clock clockwork.FakeClock) *schema.Provider {
	p := datadog.Provider()
	p.ConfigureContextFunc = testProviderConfigure(ctx, httpClient, clock)

	return p
}

func buildContext(ctx context.Context, apiKey string, appKey string, apiURL string) (context.Context, error) {
	ctx = context.WithValue(
		ctx,
		common.ContextAPIKeys,
		map[string]common.APIKey{
			"apiKeyAuth": {
				Key: apiKey,
			},
			"appKeyAuth": {
				Key: appKey,
			},
		},
	)

	if apiURL != "" {
		parsedAPIURL, parseErr := url.Parse(apiURL)
		if parseErr != nil {
			return nil, fmt.Errorf(`invalid API Url : %v`, parseErr)
		}
		if parsedAPIURL.Host == "" || parsedAPIURL.Scheme == "" {
			return nil, fmt.Errorf(`missing protocol or host : %v`, apiURL)
		}
		// If api url is passed, set and use the api name and protocol on ServerIndex{1}
		ctx = context.WithValue(ctx, common.ContextServerIndex, 1)

		serverVariables := map[string]string{
			"name":     parsedAPIURL.Host,
			"protocol": parsedAPIURL.Scheme,
		}
		ctx = context.WithValue(ctx, common.ContextServerVariables, serverVariables)
	}
	return ctx, nil
}

func buildDatadogClient(ctx context.Context, httpClient *http.Client) *common.APIClient {
	// Datadog API config.HTTPClient
	config := common.NewConfiguration()
	// Invalid retry env vars fail test setup instead of silently changing retry behavior.
	if err := utils.ApplyHTTPRetryConfigFromEnv(ctx.Value("http_retry_enable") == true, config); err != nil {
		panic(err)
	}
	config.Debug = isDebug()
	config.HTTPClient = httpClient
	config.UserAgent = utils.GetUserAgent(config.UserAgent)
	return common.NewAPIClient(config)
}

func testProviderConfigure(ctx context.Context, httpClient *http.Client, clock clockwork.FakeClock) schema.ConfigureContextFunc {
	return func(_ context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
		apiKey := d.Get("api_key").(string)
		if apiKey == "" {
			apiKey, _ = utils.GetMultiEnvVar(utils.APIKeyEnvVars[:]...)
		}

		appKey := d.Get("app_key").(string)
		if appKey == "" {
			appKey, _ = utils.GetMultiEnvVar(utils.APPKeyEnvVars[:]...)
		}

		apiURL := d.Get("api_url").(string)
		if apiURL == "" {
			apiURL, _ = utils.GetMultiEnvVar(utils.APIUrlEnvVars[:]...)
		}

		communityClient := datadogCommunity.NewClient(apiKey, appKey)
		if apiURL != "" {
			communityClient.SetBaseUrl(apiURL)
		}

		c := ddhttp.WrapClient(httpClient)

		communityClient.HttpClient = c
		communityClient.ExtraHeader["User-Agent"] = utils.GetUserAgent(fmt.Sprintf(
			"datadog-api-client-go/%s (go %s; os %s; arch %s)",
			"go-datadog-api",
			runtime.Version(),
			runtime.GOOS,
			runtime.GOARCH,
		))

		ctx, err := buildContext(ctx, apiKey, appKey, apiURL)
		if err != nil {
			return nil, diag.FromErr(err)
		}

		return &datadog.ProviderConfiguration{
			CommunityClient:     communityClient,
			DatadogApiInstances: &utils.ApiInstances{HttpClient: buildDatadogClient(ctx, c)},
			Auth:                ctx,

			Now: clock.Now,
		}, nil
	}
}

func testAccProvidersWithHTTPClient(ctx context.Context, t *testing.T, httpClient *http.Client) map[string]func() (*schema.Provider, error) {
	provider := initAccProvider(ctx, t, httpClient)
	return map[string]func() (*schema.Provider, error){
		"datadog": func() (*schema.Provider, error) {
			return provider, nil
		},
	}
}

func testAccProviders(ctx context.Context, t *testing.T) (context.Context, map[string]func() (*schema.Provider, error)) {
	ctx = testSpan(ctx, t)
	rec := initRecorder(t)
	ctx = context.WithValue(ctx, clockContextKey("clock"), testClock(t))
	c := cleanhttp.DefaultClient()
	c.Transport = rec
	p := testAccProvidersWithHTTPClient(ctx, t, c)
	t.Cleanup(func() {
		rec.Stop()
	})

	return ctx, p
}

// testAccProvidersWithCassette works like testAccProviders but uses cassetteName
// for the VCR cassette and freeze file instead of t.Name(). This allows v2 resource
// tests to reuse cassettes recorded for v1 tests, proving backward compatibility.
func testAccProvidersWithCassette(ctx context.Context, t *testing.T, cassetteName string) (context.Context, map[string]func() (*schema.Provider, error)) {
	ctx = testSpan(ctx, t)
	rec := initRecorderWithName(t, cassetteName)
	clock := testClockWithName(t, cassetteName)
	ctx = context.WithValue(ctx, clockContextKey("clock"), clock)
	c := cleanhttp.DefaultClient()
	c.Transport = rec
	// Use initAccProviderWithClock to avoid the second testClock(t) call in initAccProvider
	// that would use t.Name() (the v2 test name) instead of the v1 cassette name.
	provider := initAccProviderWithClock(ctx, t, c, clock)
	p := map[string]func() (*schema.Provider, error){
		"datadog": func() (*schema.Provider, error) {
			return provider, nil
		},
	}
	t.Cleanup(func() {
		rec.Stop()
	})

	return ctx, p
}

func testAccProvider(t *testing.T, accProviders map[string]func() (*schema.Provider, error)) func() (*schema.Provider, error) {
	accProvider, ok := accProviders["datadog"]
	if !ok {
		t.Fatal("could not find datadog provider")
	}
	return accProvider
}

func withDefaultTags(providerFactory func() (*schema.Provider, error), defaultTags map[string]interface{}) func() (*schema.Provider, error) {
	provider, err := providerFactory()
	newProvider := *provider
	return func() (*schema.Provider, error) {
		configureFunc := func(lctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
			config, diags := provider.ConfigureContextFunc(lctx, d)
			if config != nil {
				config.(*datadog.ProviderConfiguration).DefaultTags = defaultTags
			}
			return config, diags
		}
		newProvider.ConfigureContextFunc = configureFunc
		return &newProvider, err
	}
}

// withIgnoreTagKeys wraps an SDKv2 provider factory so the provider-level ignore_tag_keys is set,
// mirroring withDefaultTags. It lets a test exercise the provider-block ignore_tag_keys path the
// same way a user setting it in their provider config would.
func withIgnoreTagKeys(providerFactory func() (*schema.Provider, error), ignoreTagKeys []string) func() (*schema.Provider, error) {
	provider, err := providerFactory()
	newProvider := *provider
	return func() (*schema.Provider, error) {
		configureFunc := func(lctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
			config, diags := provider.ConfigureContextFunc(lctx, d)
			if config != nil {
				config.(*datadog.ProviderConfiguration).IgnoreTagKeys = ignoreTagKeys
			}
			return config, diags
		}
		newProvider.ConfigureContextFunc = configureFunc
		return &newProvider, err
	}
}

func TestProvider(t *testing.T) {
	rec := initRecorder(t)
	defer rec.Stop()

	c := cleanhttp.DefaultClient()
	c.Transport = rec
	accProvider := initAccProvider(context.Background(), t, c)

	if err := accProvider.InternalValidate(); err != nil {
		t.Fatalf("err: %s", err)
	}
}

func TestProvider_impl(t *testing.T) {
	_ = datadog.Provider()
}

// TestProviderConfigure_CloudAuthOnly tests that cloud auth works when only cloud_provider_type is set
func TestProviderConfigure_CloudAuthOnly(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"org_uuid":              "test-org-uuid",
		"cloud_provider_type":   "aws",
		"cloud_provider_region": "us-east-1",
		"api_url":               "https://api.datad0g.com",
		"validate":              false, // Skip validation since we don't have real creds
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("providerConfigure should not error with cloud auth only, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	// Verify DelegatedTokenConfig is set (cloud auth is enabled)
	if config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when using cloud auth only")
	}
}

// TestProviderConfigure_APIKeyOnly tests that API key auth works when only api_key/app_key are set
func TestProviderConfigure_APIKeyOnly(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"api_key":  "test_api_key",
		"app_key":  "test_app_key",
		"api_url":  "https://api.datad0g.com",
		"validate": false, // Skip validation since we don't have real creds
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("providerConfigure should not error with API key auth only, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	// Verify DelegatedTokenConfig is NOT set (API key auth is used)
	if config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig != nil {
		t.Errorf("DelegatedTokenConfig should NOT be set when using API key auth, got: %+v",
			config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig)
	}
}

// TestProviderConfigure_CloudAuthWithAPIKey tests that cloud auth takes precedence:
// When both cloud_provider_type and api_key are set, cloud auth should take precedence
func TestProviderConfigure_CloudAuthWithAPIKey(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"api_key":               "test_api_key",
		"app_key":               "test_app_key",
		"org_uuid":              "test-org-uuid",
		"cloud_provider_type":   "aws",
		"cloud_provider_region": "us-east-1",
		"api_url":               "https://api.datad0g.com",
		"validate":              false, // Skip validation since we don't have real creds
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("providerConfigure should not error when both cloud auth and API keys are set, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	// Verify DelegatedTokenConfig IS set (cloud auth takes precedence over API keys)
	if config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when cloud_provider_type is explicitly configured (cloud auth takes precedence)")
	}
}

// TestProviderConfigure_CloudAuthWithEnvVarAPIKey tests that explicit config takes precedence:
// When cloud_provider_type is explicitly set in config and DD_API_KEY/DD_APP_KEY env vars are set,
// cloud auth should take precedence (explicit config > environment variables)
func TestProviderConfigure_CloudAuthWithEnvVarAPIKey(t *testing.T) {
	// Set environment variables
	os.Setenv("DD_API_KEY", "test_api_key_from_env")
	os.Setenv("DD_APP_KEY", "test_app_key_from_env")
	defer func() {
		os.Unsetenv("DD_API_KEY")
		os.Unsetenv("DD_APP_KEY")
	}()

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"org_uuid":              "test-org-uuid",
		"cloud_provider_type":   "aws",
		"cloud_provider_region": "us-east-1",
		"api_url":               "https://api.datad0g.com",
		"validate":              false, // Skip validation since we don't have real creds
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("providerConfigure should not error when cloud auth is set with env var API keys, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	// Verify DelegatedTokenConfig IS set (explicit cloud_provider_type config takes precedence over env vars)
	if config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when cloud_provider_type is explicitly configured (takes precedence over env var API keys)")
	}
}

// TestProviderConfigure_CloudAuthWithOnlyAppKey tests that cloud auth takes precedence:
// When both cloud_provider_type and app_key are set, cloud auth should take precedence
func TestProviderConfigure_CloudAuthWithOnlyAppKey(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"app_key":               "test_app_key",
		"org_uuid":              "test-org-uuid",
		"cloud_provider_type":   "aws",
		"cloud_provider_region": "us-east-1",
		"api_url":               "https://api.datad0g.com",
		"validate":              false, // Skip validation since we don't have real creds
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("providerConfigure should not error when both cloud auth and app_key are set, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	// Verify DelegatedTokenConfig IS set (cloud auth takes precedence)
	if config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when cloud_provider_type is explicitly configured (cloud auth takes precedence)")
	}
}

// TestProviderConfigure_BearerTokenOnly tests that Bearer auth works when only `bearer_token` is set.
func TestProviderConfigure_BearerTokenOnly(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Unsetenv("DD_BEARER_TOKEN")
	os.Unsetenv("DATADOG_BEARER_TOKEN")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"bearer_token": "ddpat_test_token",
		"api_url":      "https://api.datad0g.com",
		"validate":     "false", // Skip validation since we don't have real creds
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	if diags.HasError() {
		t.Errorf("providerConfigure should not error with bearer_token only, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	// Bearer auth should be plumbed via ContextAccessToken on config.Auth.
	if got, ok := config.Auth.Value(common.ContextAccessToken).(string); !ok || got != "ddpat_test_token" {
		t.Errorf("ContextAccessToken should be set to the bearer token, got %q (ok=%v)", got, ok)
	}
	// API key context should NOT be set when only bearer_token is provided.
	if _, ok := config.Auth.Value(common.ContextAPIKeys).(map[string]common.APIKey); ok {
		t.Error("ContextAPIKeys should NOT be set when only bearer_token is provided")
	}
	// DelegatedTokenConfig should NOT be set when only bearer_token is provided.
	if config.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig != nil {
		t.Error("DelegatedTokenConfig should NOT be set when using Bearer auth")
	}
}

// TestProviderConfigure_BearerTokenEnvVar tests env-var fallback for bearer_token (DD_BEARER_TOKEN).
func TestProviderConfigure_BearerTokenEnvVar(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Setenv("DD_BEARER_TOKEN", "ddpat_from_env")
	defer os.Unsetenv("DD_BEARER_TOKEN")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"api_url":  "https://api.datad0g.com",
		"validate": "false",
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	if diags.HasError() {
		t.Errorf("providerConfigure should not error with bearer_token env var, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	if got, ok := config.Auth.Value(common.ContextAccessToken).(string); !ok || got != "ddpat_from_env" {
		t.Errorf("ContextAccessToken should be set from DD_BEARER_TOKEN, got %q (ok=%v)", got, ok)
	}
}

// TestProviderConfigure_BearerTokenWinsOverAPIKey tests that bearer_token takes precedence over API keys
// when both are configured: only the Bearer token is plumbed, no DD-API-KEY/DD-APPLICATION-KEY headers.
func TestProviderConfigure_BearerTokenWinsOverAPIKey(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Unsetenv("DD_BEARER_TOKEN")
	os.Unsetenv("DATADOG_BEARER_TOKEN")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"api_key":      "test_api_key",
		"app_key":      "test_app_key",
		"bearer_token": "ddpat_test_token",
		"api_url":      "https://api.datad0g.com",
		"validate":     "false",
	})

	p := datadog.Provider()
	result, diags := p.ConfigureContextFunc(context.Background(), d)

	if diags.HasError() {
		t.Errorf("providerConfigure should not error with bearer_token + API keys, got: %v", diags)
	}
	if result == nil {
		t.Fatal("providerConfigure should return a result")
	}

	config := result.(*datadog.ProviderConfiguration)
	if got, ok := config.Auth.Value(common.ContextAccessToken).(string); !ok || got != "ddpat_test_token" {
		t.Errorf("ContextAccessToken should be set to the bearer token when both bearer_token and API keys are provided (bearer_token wins), got %q (ok=%v)", got, ok)
	}
	if _, ok := config.Auth.Value(common.ContextAPIKeys).(map[string]common.APIKey); ok {
		t.Error("ContextAPIKeys should NOT be set when bearer_token is also provided (bearer_token takes precedence)")
	}
}

// TestProviderConfigure_NoCredentialsErrors tests that configure errors with no credentials and validate=true.
func TestProviderConfigure_NoCredentialsErrors(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Unsetenv("DD_BEARER_TOKEN")
	os.Unsetenv("DATADOG_BEARER_TOKEN")

	d := schema.TestResourceDataRaw(t, datadog.Provider().Schema, map[string]interface{}{
		"api_url":  "https://api.datad0g.com",
		"validate": "true",
	})

	p := datadog.Provider()
	_, diags := p.ConfigureContextFunc(context.Background(), d)
	if !diags.HasError() {
		t.Error("providerConfigure should error when no credentials are provided and validate=true")
	}
}

func testAccPreCheck(t *testing.T) {
	// Unset all regular env to avoid mistakenly running tests against wrong org
	var envVars []string
	envVars = append(envVars, utils.APPKeyEnvVars...)
	envVars = append(envVars, utils.APIKeyEnvVars...)
	envVars = append(envVars, utils.APIUrlEnvVars...)

	for _, v := range envVars {
		_ = os.Unsetenv(v)
	}

	if isReplaying() {
		return
	}

	if !isAPIKeySet() {
		t.Fatalf("%s must be set for acceptance tests", testAPIKeyEnvName)
	}
	if !isAPPKeySet() {
		t.Fatalf("%s must be set for acceptance tests", testAPPKeyEnvName)
	}

	if !isTestOrg() {
		t.Fatalf(
			"The keys you've set potentially belong to a production environment. "+
				"Tests do all sorts of create/update/delete calls to the organisation, so only run them against a sandbox environment. "+
				"If you know what you are doing, set the `%s` environment variable to the public ID of your organization. "+
				"See https://docs.datadoghq.com/api/latest/organizations/#list-your-managed-organizations to get it.",
			testOrgEnvName,
		)
	}

	if err := os.Setenv(utils.DDAPIKeyEnvName, os.Getenv(testAPIKeyEnvName)); err != nil {
		t.Fatalf("Error setting API key: %v", err)
	}

	if err := os.Setenv(utils.DDAPPKeyEnvName, os.Getenv(testAPPKeyEnvName)); err != nil {
		t.Fatalf("Error setting API key: %v", err)
	}
	if err := os.Setenv(utils.DDAPIUrlEnvName, os.Getenv(testAPIUrlEnvName)); err != nil {
		t.Fatalf("Error setting API url: %v", err)
	}
}

func testCheckResourceAttrs(name string, checkExists resource.TestCheckFunc, assertions []string) []resource.TestCheckFunc {
	typeSet := "TypeSet"
	funcs := []resource.TestCheckFunc{}
	funcs = append(funcs, checkExists)
	for _, assertion := range assertions {
		assertionPair := strings.Split(assertion, " = ")
		if len(assertionPair) == 1 {
			assertionPair = strings.Split(assertion, " =")
		}
		key := assertionPair[0]
		value := ""
		if len(assertionPair) > 1 {
			value = assertionPair[1]
		}

		// Handle TypeSet attributes
		if strings.Contains(key, typeSet) {
			key = strings.Replace(key, typeSet, "*", 1)
			funcs = append(funcs, resource.TestCheckTypeSetElemAttr(name, key, value))
		} else {
			funcs = append(funcs, resource.TestCheckResourceAttr(name, key, value))
			// Use utility method below, instead of the above one, to print out all state keys/values during test debugging
			// funcs = append(funcs, CheckResourceAttr(name, key, value))
		}
	}
	return funcs
}

/*
Utility method for Debugging purpose. This method helps list assertions as well
It is a duplication of `resource.TestCheckResourceAttr` into which we added print statements.
*/
func CheckResourceAttr(name, key, value string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		ms := s.RootModule()
		rs, ok := ms.Resources[name]
		if !ok {
			return nil
		}

		is := rs.Primary
		if is == nil {
			return nil
		}

		for k, val := range is.Attributes {
			fmt.Printf("%v = %v\n", k, val)
		}

		// Empty containers may be elided from the state.
		// If the intent here is to check for an empty container, allow the key to
		// also be non-existent.
		emptyCheck := value == "0" && (strings.HasSuffix(key, ".#") || strings.HasSuffix(key, ".%"))

		if v, ok := is.Attributes[key]; !ok || v != value {

			if emptyCheck && !ok {
				return nil
			}

			if !ok {
				return fmt.Errorf("%s: Attribute '%s' not found", name, key)
			}

			return fmt.Errorf(
				"%s: Attribute '%s' expected %#v, got %#v",
				name,
				key,
				value,
				v)
		}
		return nil
	}
}
