package test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"testing"

	common "github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/hashicorp/go-cleanhttp"
	frameworkDiag "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-mux/tf6muxserver"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	datadogCommunity "github.com/zorkian/go-datadog-api"
	ddhttp "gopkg.in/DataDog/dd-trace-go.v1/contrib/net/http"

	"github.com/terraform-providers/terraform-provider-datadog/datadog"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type compositeProviderStruct struct {
	sdkV2Provider     *schema.Provider
	frameworkProvider *fwprovider.FrameworkProvider
}

func buildFrameworkDatadogClient(ctx context.Context, httpClient *http.Client) *common.APIClient {
	//Datadog API config.HTTPClient
	config := common.NewConfiguration()

	config.SetUnstableOperationEnabled("v2.CreateQuotas", true)
	config.SetUnstableOperationEnabled("v2.GetQuota", true)
	config.SetUnstableOperationEnabled("v2.UpdateQuota", true)
	config.SetUnstableOperationEnabled("v2.DeleteQuota", true)
	config.SetUnstableOperationEnabled("v2.CreateRUMOperation", true)
	config.SetUnstableOperationEnabled("v2.GetRUMOperation", true)
	config.SetUnstableOperationEnabled("v2.UpdateRUMOperation", true)
	config.SetUnstableOperationEnabled("v2.DeleteRUMOperation", true)
	config.SetUnstableOperationEnabled("v2.CreateRUMOperationStrongLink", true)
	config.SetUnstableOperationEnabled("v2.UpdateRUMOperationStrongLink", true)
	config.SetUnstableOperationEnabled("v2.DeleteRUMOperationStrongLink", true)
	config.SetUnstableOperationEnabled("v2.CreateSecurityFindingsNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsNotificationRules", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityFindingsNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityFindingsNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.CreateOpenAPI", true)
	config.SetUnstableOperationEnabled("v2.UpdateOpenAPI", true)
	config.SetUnstableOperationEnabled("v2.GetOpenAPI", true)
	config.SetUnstableOperationEnabled("v2.DeleteOpenAPI", true)
	config.SetUnstableOperationEnabled("v2.ListAWSLogsServices", true)
	config.SetUnstableOperationEnabled("v2.GetDataset", true)
	config.SetUnstableOperationEnabled("v2.CreateDataset", true)
	config.SetUnstableOperationEnabled("v2.UpdateDataset", true)
	config.SetUnstableOperationEnabled("v2.DeleteDataset", true)
	config.SetUnstableOperationEnabled("v2.ListEventPipelines", true)
	config.SetUnstableOperationEnabled("v2.GetEventPipeline", true)
	config.SetUnstableOperationEnabled("v2.CreateEventPipeline", true)
	config.SetUnstableOperationEnabled("v2.UpdateEventPipeline", true)
	config.SetUnstableOperationEnabled("v2.DeleteEventPipeline", true)
	config.SetUnstableOperationEnabled("v2.GetEventPipelineOrder", true)
	config.SetUnstableOperationEnabled("v2.UpdateEventPipelineOrder", true)
	config.SetUnstableOperationEnabled("v2.CreateFleetSchedule", true)
	config.SetUnstableOperationEnabled("v2.UpdateFleetSchedule", true)
	config.SetUnstableOperationEnabled("v2.DeleteFleetSchedule", true)
	config.SetUnstableOperationEnabled("v2.ListFleetAccessScopesV2", true)
	config.SetUnstableOperationEnabled("v2.CreateFleetAccessScopeV2", true)
	config.SetUnstableOperationEnabled("v2.GetFleetAccessScopeV2", true)
	config.SetUnstableOperationEnabled("v2.UpdateFleetAccessScopeV2", true)
	config.SetUnstableOperationEnabled("v2.DeleteFleetAccessScopeV2", true)
	config.SetUnstableOperationEnabled("v2.CreateAWSCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.GetAWSCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.DeleteAWSCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.CreateAWSCloudAuthIntakeMapping", true)
	config.SetUnstableOperationEnabled("v2.GetAWSCloudAuthIntakeMapping", true)
	config.SetUnstableOperationEnabled("v2.DeleteAWSCloudAuthIntakeMapping", true)
	config.SetUnstableOperationEnabled("v2.CreateGitHubCloudAuthIntakeMapping", true)
	config.SetUnstableOperationEnabled("v2.GetGitHubCloudAuthIntakeMapping", true)
	config.SetUnstableOperationEnabled("v2.DeleteGitHubCloudAuthIntakeMapping", true)
	config.SetUnstableOperationEnabled("v2.CreateGitHubCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.GetGitHubCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.DeleteGitHubCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.CreateTerraformCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.GetTerraformCloudAuthPersonaMapping", true)
	config.SetUnstableOperationEnabled("v2.DeleteTerraformCloudAuthPersonaMapping", true)

	// Enable AI Gateway data capture overrides
	config.SetUnstableOperationEnabled("v2.GetAiGatewayDataCaptureConfiguration", true)
	config.SetUnstableOperationEnabled("v2.CreateAiGatewayDataCaptureOverride", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayDataCaptureOverride", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayDataCaptureOverride", true)

	// Enable Logs Restriction Queries
	config.SetUnstableOperationEnabled("v2.CreateRestrictionQuery", true)
	config.SetUnstableOperationEnabled("v2.GetRestrictionQuery", true)
	config.SetUnstableOperationEnabled("v2.UpdateRestrictionQuery", true)
	config.SetUnstableOperationEnabled("v2.DeleteRestrictionQuery", true)
	config.SetUnstableOperationEnabled("v2.AddRoleToRestrictionQuery", true)
	config.SetUnstableOperationEnabled("v2.RemoveRoleFromRestrictionQuery", true)

	config.SetUnstableOperationEnabled("v2.CreateAWSAccountCCMConfig", true)
	config.SetUnstableOperationEnabled("v2.GetAWSAccountCCMConfig", true)
	config.SetUnstableOperationEnabled("v2.UpdateAWSAccountCCMConfig", true)
	config.SetUnstableOperationEnabled("v2.DeleteAWSAccountCCMConfig", true)

	// Enable AI Gateway governance
	config.SetUnstableOperationEnabled("v2.GetAiGatewayGovernance", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayGovernance", true)

	// Enable Custom Forecast
	config.SetUnstableOperationEnabled("v2.UpsertCustomForecast", true)
	config.SetUnstableOperationEnabled("v2.GetCustomForecast", true)
	config.SetUnstableOperationEnabled("v2.DeleteCustomForecast", true)

	// Enable Observability Pipelines
	config.SetUnstableOperationEnabled("v2.CreatePipeline", true)
	config.SetUnstableOperationEnabled("v2.GetPipeline", true)
	config.SetUnstableOperationEnabled("v2.UpdatePipeline", true)
	config.SetUnstableOperationEnabled("v2.DeletePipeline", true)

	// Enable MonitorNotificationRule
	config.SetUnstableOperationEnabled("v2.CreateMonitorNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.GetMonitorNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteMonitorNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateMonitorNotificationRule", true)

	// Enable IncidentType
	config.SetUnstableOperationEnabled("v2.CreateIncidentType", true)
	config.SetUnstableOperationEnabled("v2.GetIncidentType", true)
	config.SetUnstableOperationEnabled("v2.UpdateIncidentType", true)
	config.SetUnstableOperationEnabled("v2.DeleteIncidentType", true)

	// Enable IncidentNotificationTemplate
	config.SetUnstableOperationEnabled("v2.CreateIncidentNotificationTemplate", true)
	config.SetUnstableOperationEnabled("v2.GetIncidentNotificationTemplate", true)
	config.SetUnstableOperationEnabled("v2.UpdateIncidentNotificationTemplate", true)
	config.SetUnstableOperationEnabled("v2.DeleteIncidentNotificationTemplate", true)
	config.SetUnstableOperationEnabled("v2.ListIncidentNotificationTemplates", true)

	// Enable IncidentPostmortemTemplate
	config.SetUnstableOperationEnabled("v2.CreateIncidentPostmortemTemplate", true)
	config.SetUnstableOperationEnabled("v2.GetIncidentPostmortemTemplate", true)
	config.SetUnstableOperationEnabled("v2.UpdateIncidentPostmortemTemplate", true)
	config.SetUnstableOperationEnabled("v2.DeleteIncidentPostmortemTemplate", true)

	config.SetUnstableOperationEnabled("v2.ListIncidentUserDefinedFields", true)
	config.SetUnstableOperationEnabled("v2.CreateIncidentUserDefinedField", true)
	config.SetUnstableOperationEnabled("v2.GetIncidentUserDefinedField", true)
	config.SetUnstableOperationEnabled("v2.UpdateIncidentUserDefinedField", true)
	config.SetUnstableOperationEnabled("v2.DeleteIncidentUserDefinedField", true)

	config.SetUnstableOperationEnabled("v2.ListIncidentUserDefinedRoles", true)
	config.SetUnstableOperationEnabled("v2.CreateIncidentUserDefinedRole", true)
	config.SetUnstableOperationEnabled("v2.GetIncidentUserDefinedRole", true)
	config.SetUnstableOperationEnabled("v2.UpdateIncidentUserDefinedRole", true)
	config.SetUnstableOperationEnabled("v2.DeleteIncidentUserDefinedRole", true)

	// Enable OrgGroup
	config.SetUnstableOperationEnabled("v2.CreateOrgGroup", true)
	config.SetUnstableOperationEnabled("v2.GetOrgGroup", true)
	config.SetUnstableOperationEnabled("v2.UpdateOrgGroup", true)
	config.SetUnstableOperationEnabled("v2.DeleteOrgGroup", true)
	config.SetUnstableOperationEnabled("v2.ListOrgGroups", true)
	config.SetUnstableOperationEnabled("v2.GetOrgGroupMembership", true)
	config.SetUnstableOperationEnabled("v2.ListOrgGroupMemberships", true)
	config.SetUnstableOperationEnabled("v2.UpdateOrgGroupMembership", true)
	config.SetUnstableOperationEnabled("v2.CreateOrgGroupPolicy", true)
	config.SetUnstableOperationEnabled("v2.GetOrgGroupPolicy", true)
	config.SetUnstableOperationEnabled("v2.UpdateOrgGroupPolicy", true)
	config.SetUnstableOperationEnabled("v2.DeleteOrgGroupPolicy", true)
	config.SetUnstableOperationEnabled("v2.ListOrgGroupPolicies", true)
	config.SetUnstableOperationEnabled("v2.CreateOrgGroupPolicyOverride", true)
	config.SetUnstableOperationEnabled("v2.GetOrgGroupPolicyOverride", true)
	config.SetUnstableOperationEnabled("v2.UpdateOrgGroupPolicyOverride", true)
	config.SetUnstableOperationEnabled("v2.DeleteOrgGroupPolicyOverride", true)
	config.SetUnstableOperationEnabled("v2.ListOrgGroupPolicyOverrides", true)

	// Enable IncidentNotificationRule
	config.SetUnstableOperationEnabled("v2.CreateIncidentNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.GetIncidentNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateIncidentNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteIncidentNotificationRule", true)
	config.SetUnstableOperationEnabled("v2.ListIncidentNotificationRules", true)

	// Enable DeploymentGates
	config.SetUnstableOperationEnabled("v2.CreateDeploymentGate", true)
	config.SetUnstableOperationEnabled("v2.UpdateDeploymentGate", true)
	config.SetUnstableOperationEnabled("v2.DeleteDeploymentGate", true)
	config.SetUnstableOperationEnabled("v2.GetDeploymentGate", true)

	config.SetUnstableOperationEnabled("v2.CreateDeploymentRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateDeploymentRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteDeploymentRule", true)
	config.SetUnstableOperationEnabled("v2.GetDeploymentRule", true)
	config.SetUnstableOperationEnabled("v2.GetDeploymentGateRules", true)

	// Security findings automation rules
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsAutomationMuteRules", true)
	config.SetUnstableOperationEnabled("v2.CreateSecurityFindingsAutomationMuteRule", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsAutomationMuteRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityFindingsAutomationMuteRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityFindingsAutomationMuteRule", true)
	config.SetUnstableOperationEnabled("v2.ReorderSecurityFindingsAutomationMuteRules", true)
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsAutomationDueDateRules", true)
	config.SetUnstableOperationEnabled("v2.CreateSecurityFindingsAutomationDueDateRule", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsAutomationDueDateRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityFindingsAutomationDueDateRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityFindingsAutomationDueDateRule", true)
	config.SetUnstableOperationEnabled("v2.ReorderSecurityFindingsAutomationDueDateRules", true)
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsAutomationTicketCreationRules", true)
	config.SetUnstableOperationEnabled("v2.CreateSecurityFindingsAutomationTicketCreationRule", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsAutomationTicketCreationRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityFindingsAutomationTicketCreationRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityFindingsAutomationTicketCreationRule", true)
	config.SetUnstableOperationEnabled("v2.ReorderSecurityFindingsAutomationTicketCreationRules", true)
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsAutomationSeverityModifierRules", true)
	config.SetUnstableOperationEnabled("v2.CreateSecurityFindingsAutomationSeverityModifierRule", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsAutomationSeverityModifierRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityFindingsAutomationSeverityModifierRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityFindingsAutomationSeverityModifierRule", true)
	config.SetUnstableOperationEnabled("v2.ReorderSecurityFindingsAutomationSeverityModifierRules", true)
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsAutomationInboxRules", true)
	config.SetUnstableOperationEnabled("v2.CreateSecurityFindingsAutomationInboxRule", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsAutomationInboxRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityFindingsAutomationInboxRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityFindingsAutomationInboxRule", true)
	config.SetUnstableOperationEnabled("v2.ReorderSecurityFindingsAutomationInboxRules", true)
	config.SetUnstableOperationEnabled("v2.ListSecurityFindingsAutomationDefaultInboxRules", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityFindingsAutomationDefaultInboxRule", true)
	config.SetUnstableOperationEnabled("v2.EnableSecurityFindingsAutomationDefaultInboxRule", true)
	config.SetUnstableOperationEnabled("v2.DisableSecurityFindingsAutomationDefaultInboxRule", true)

	config.SetUnstableOperationEnabled("v2.CreateTagIndexingRule", true)
	config.SetUnstableOperationEnabled("v2.GetTagIndexingRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateTagIndexingRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteTagIndexingRule", true)
	config.SetUnstableOperationEnabled("v2.ListTagIndexingRules", true)
	config.SetUnstableOperationEnabled("v2.ReorderTagIndexingRules", true)
	config.SetUnstableOperationEnabled("v2.CreateTagIndexingRuleExemption", true)
	config.SetUnstableOperationEnabled("v2.GetTagIndexingRuleExemption", true)
	config.SetUnstableOperationEnabled("v2.DeleteTagIndexingRuleExemption", true)

	// Enable Governance Controls
	config.SetUnstableOperationEnabled("v2.GetGovernanceControl", true)
	config.SetUnstableOperationEnabled("v2.UpdateGovernanceControl", true)
	config.SetUnstableOperationEnabled("v2.GetGovernanceControlNotificationSettings", true)
	config.SetUnstableOperationEnabled("v2.UpdateGovernanceControlNotificationSettings", true)

	// Enable Telemetry Quotas
	config.SetUnstableOperationEnabled("v2.CreateTelemetryQuota", true)
	config.SetUnstableOperationEnabled("v2.GetTelemetryQuota", true)
	config.SetUnstableOperationEnabled("v2.UpdateTelemetryQuota", true)
	config.SetUnstableOperationEnabled("v2.DeleteTelemetryQuota", true)
	config.SetUnstableOperationEnabled("v2.ListTelemetryQuotas", true)

	// Enable Governance Tag Rules
	config.SetUnstableOperationEnabled("v2.CreateTagRule", true)
	config.SetUnstableOperationEnabled("v2.GetTagRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateTagRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteTagRule", true)

	// Enable Execution Policies
	config.SetUnstableOperationEnabled("v2.CreateExecutionPolicy", true)
	config.SetUnstableOperationEnabled("v2.GetExecutionPolicy", true)
	config.SetUnstableOperationEnabled("v2.UpdateExecutionPolicy", true)
	config.SetUnstableOperationEnabled("v2.DeleteExecutionPolicy", true)
	config.SetUnstableOperationEnabled("v2.ListExecutionPolicies", true)

	// Enable AI Gateway rate limits
	config.SetUnstableOperationEnabled("v2.CreateAiGatewayRateLimit", true)
	config.SetUnstableOperationEnabled("v2.GetAiGatewayRateLimit", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayRateLimit", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayRateLimit", true)

	// Enable AI Gateway model groups
	config.SetUnstableOperationEnabled("v2.CreateAiGatewayModelGroup", true)
	config.SetUnstableOperationEnabled("v2.GetAiGatewayModelGroup", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayModelGroup", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayModelGroup", true)

	// Enable AI Gateway providers
	config.SetUnstableOperationEnabled("v2.CreateAiGatewayProvider", true)
	config.SetUnstableOperationEnabled("v2.GetAiGatewayProvider", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayProvider", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayProvider", true)

	// Enable AI Gateway policies
	config.SetUnstableOperationEnabled("v2.UpsertAiGatewayPolicy", true)
	config.SetUnstableOperationEnabled("v2.GetAiGatewayPolicy", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayPolicy", true)
	config.SetUnstableOperationEnabled("v2.ListAiGatewayPolicies", true)

	// Enable AI Gateway routing rules
	config.SetUnstableOperationEnabled("v2.CreateAiGatewayRoutingRule", true)
	config.SetUnstableOperationEnabled("v2.GetAiGatewayRoutingRule", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayRoutingRule", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayRoutingRule", true)
	config.SetUnstableOperationEnabled("v2.ListAiGatewayRoutingRules", true)

	// Enable AI Gateway budgets
	config.SetUnstableOperationEnabled("v2.CreateAiGatewayBudget", true)
	config.SetUnstableOperationEnabled("v2.GetAiGatewayBudget", true)
	config.SetUnstableOperationEnabled("v2.UpdateAiGatewayBudget", true)
	config.SetUnstableOperationEnabled("v2.DeleteAiGatewayBudget", true)

	// Enable signal grouping strategies
	config.SetUnstableOperationEnabled("v2.CreateSignalGroupingStrategy", true)
	config.SetUnstableOperationEnabled("v2.GetSignalGroupingStrategy", true)
	config.SetUnstableOperationEnabled("v2.UpdateSignalGroupingStrategy", true)
	config.SetUnstableOperationEnabled("v2.DeleteSignalGroupingStrategy", true)
	config.SetUnstableOperationEnabled("v2.GetSignalGroupingStrategyConfiguration", true)
	config.SetUnstableOperationEnabled("v2.UpdateSignalGroupingStrategyConfiguration", true)
	config.SetUnstableOperationEnabled("v2.DeleteSignalGroupingStrategyConfiguration", true)
	// Enable Bits Security Analyst situational knowledge
	config.SetUnstableOperationEnabled("v2.CreateSecurityAgentSituationalKnowledge", true)
	config.SetUnstableOperationEnabled("v2.GetSecurityAgentSituationalKnowledge", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityAgentSituationalKnowledge", true)
	config.SetUnstableOperationEnabled("v2.DeleteSecurityAgentSituationalKnowledge", true)
	// Enable Bits Security Analyst global knowledge
	config.SetUnstableOperationEnabled("v2.GetSecurityAgentGlobalKnowledge", true)
	config.SetUnstableOperationEnabled("v2.UpdateSecurityAgentGlobalKnowledge", true)
	fwprovider.EnableGeneratedUnstableOperations(config)

	// Invalid retry env vars fail test setup instead of silently changing retry behavior.
	if err := utils.ApplyHTTPRetryConfigFromEnv(ctx.Value("http_retry_enable") == true, config); err != nil {
		panic(err)
	}
	config.Debug = isDebug()
	config.HTTPClient = httpClient
	return common.NewAPIClient(config)
}

func initAccTestApiClients(ctx context.Context, t *testing.T, httpClient *http.Client) (context.Context, *utils.ApiInstances, *datadogCommunity.Client) {
	// This logic was previously done by the PreCheck func (e.g PreCheck: func() { testAccPreCheck(t) })
	// Since we no longer configure the providers with a callback function, this
	// step must occur prior to test running.
	testAccPreCheck(t)

	apiKey, _ := utils.GetMultiEnvVar(utils.APIKeyEnvVars[:]...)
	appKey, _ := utils.GetMultiEnvVar(utils.APPKeyEnvVars[:]...)
	apiURL, _ := utils.GetMultiEnvVar(utils.APIUrlEnvVars[:]...)

	communityClient := datadogCommunity.NewClient(apiKey, appKey)
	if apiURL != "" {
		communityClient.SetBaseUrl(apiURL)
	}
	c := ddhttp.WrapClient(httpClient)
	communityClient.HttpClient = c

	ctx, _ = buildContext(ctx, apiKey, appKey, apiURL)
	apiInstances := &utils.ApiInstances{HttpClient: buildFrameworkDatadogClient(ctx, httpClient)}

	return ctx, apiInstances, communityClient
}

func testAccFrameworkMuxProvidersServer(ctx context.Context, sdkV2Provider *schema.Provider, frameworkProvider *fwprovider.FrameworkProvider) map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"datadog": func() (tfprotov6.ProviderServer, error) {
			upgradedSdkProvider, err := tf5to6server.UpgradeServer(ctx, sdkV2Provider.GRPCProvider)
			if err != nil {
				return nil, err
			}

			muxServer, err := tf6muxserver.NewMuxServer(ctx,
				providerserver.NewProtocol6(frameworkProvider),
				func() tfprotov6.ProviderServer { return upgradedSdkProvider },
			)
			return muxServer, err
		},
	}
}

func testAccFrameworkMuxProviders(ctx context.Context, t *testing.T) (context.Context, *compositeProviderStruct, map[string]func() (tfprotov6.ProviderServer, error)) {
	ctx, httpClient := initHttpClient(ctx, t)
	ctx, apiInstances, communityClient := initAccTestApiClients(ctx, t, httpClient)

	// Init sdkV2 provider
	sdkV2Provider := datadog.Provider()
	sdkV2Provider.ConfigureContextFunc = func(context.Context, *schema.ResourceData) (interface{}, diag.Diagnostics) {
		return &datadog.ProviderConfiguration{
			Auth:                ctx,
			CommunityClient:     communityClient,
			DatadogApiInstances: apiInstances,

			Now: clockFromContext(ctx).Now,
		}, nil
	}

	// Init framework provider
	frameworkProvider := &fwprovider.FrameworkProvider{
		Auth:                ctx,
		CommunityClient:     communityClient,
		DatadogApiInstances: apiInstances,

		Now: clockFromContext(ctx).Now,
		ConfigureCallbackFunc: func(p *fwprovider.FrameworkProvider, request *provider.ConfigureRequest, config *fwprovider.ProviderSchema) frameworkDiag.Diagnostics {
			return nil
		},
	}

	// The provider must be initialized prior to setting User-Agent headers
	// Hence we add the headers here after initialization.
	communityClient.ExtraHeader["User-Agent"] = utils.GetUserAgent(fmt.Sprintf(
		"datadog-api-client-go/%s (go %s; os %s; arch %s)",
		"go-datadog-api",
		runtime.Version(),
		runtime.GOOS,
		runtime.GOARCH,
	))
	apiInstances.HttpClient.Cfg.UserAgent = utils.GetUserAgent(apiInstances.HttpClient.Cfg.UserAgent)

	// Init mux servers
	muxServer := testAccFrameworkMuxProvidersServer(ctx, sdkV2Provider, frameworkProvider)

	providers := &compositeProviderStruct{
		sdkV2Provider:     sdkV2Provider,
		frameworkProvider: frameworkProvider,
	}

	return ctx, providers, muxServer
}

func initHttpClient(ctx context.Context, t *testing.T) (context.Context, *http.Client) {
	ctx = context.WithValue(ctx, clockContextKey("clock"), testClock(t))
	ctx = testSpan(ctx, t)
	rec := initRecorder(t)
	httpClient := cleanhttp.DefaultClient()
	httpClient.Transport = rec
	t.Cleanup(func() {
		rec.Stop()
	})

	return ctx, httpClient
}

func withDefaultTagsFw(ctx context.Context, providers *compositeProviderStruct, defaultTags map[string]string) func() (tfprotov6.ProviderServer, error) {
	return func() (tfprotov6.ProviderServer, error) {
		providers.frameworkProvider.DefaultTags = defaultTags

		upgradedSdkProvider, err := tf5to6server.UpgradeServer(
			ctx,
			providers.sdkV2Provider.GRPCProvider,
		)
		if err != nil {
			return nil, err
		}
		muxServer, err := tf6muxserver.NewMuxServer(ctx,
			providerserver.NewProtocol6(providers.frameworkProvider),
			func() tfprotov6.ProviderServer { return upgradedSdkProvider },
		)
		return muxServer, err
	}
}

// withIgnoreTagKeysFw wraps the muxed framework provider so the provider-level ignore_tag_keys is
// set, mirroring withDefaultTagsFw. Framework resources read it via providerData.IgnoreTagKeys in
// Configure, so setting it on the struct before the mux server is built is what a user's provider
// block does.
func withIgnoreTagKeysFw(ctx context.Context, providers *compositeProviderStruct, ignoreTagKeys []string) func() (tfprotov6.ProviderServer, error) {
	return func() (tfprotov6.ProviderServer, error) {
		providers.frameworkProvider.IgnoreTagKeys = ignoreTagKeys

		upgradedSdkProvider, err := tf5to6server.UpgradeServer(
			ctx,
			providers.sdkV2Provider.GRPCProvider,
		)
		if err != nil {
			return nil, err
		}
		muxServer, err := tf6muxserver.NewMuxServer(ctx,
			providerserver.NewProtocol6(providers.frameworkProvider),
			func() tfprotov6.ProviderServer { return upgradedSdkProvider },
		)
		return muxServer, err
	}
}

// TestFrameworkProviderConfigure_CloudAuthOnly tests that cloud auth works when only cloud_provider_type is set
func TestFrameworkProviderConfigure_CloudAuthOnly(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		OrgUuid:                types.StringValue("test-org-uuid"),
		CloudProviderType:      types.StringValue("aws"),
		CloudProviderRegion:    types.StringValue("us-east-1"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("framework provider configure should not error with cloud auth only, got: %v", diags)
	}
	if p.DatadogApiInstances == nil {
		t.Fatal("DatadogApiInstances should be set")
	}

	// Verify DelegatedTokenConfig is set (cloud auth is enabled)
	if p.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when using cloud auth only")
	}
}

// TestFrameworkProviderConfigure_APIKeyOnly tests that API key auth works when only api_key/app_key are set
func TestFrameworkProviderConfigure_APIKeyOnly(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		ApiKey:                 types.StringValue("test_api_key"),
		AppKey:                 types.StringValue("test_app_key"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("framework provider configure should not error with API key auth only, got: %v", diags)
	}
	if p.DatadogApiInstances == nil {
		t.Fatal("DatadogApiInstances should be set")
	}

	// Verify DelegatedTokenConfig is NOT set (API key auth is used)
	if p.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig != nil {
		t.Errorf("DelegatedTokenConfig should NOT be set when using API key auth, got: %+v",
			p.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig)
	}
}

// TestFrameworkProviderConfigure_CloudAuthWithAPIKey tests that cloud auth takes precedence:
// When both cloud_provider_type and api_key are set, cloud auth should take precedence
func TestFrameworkProviderConfigure_CloudAuthWithAPIKey(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		ApiKey:                 types.StringValue("test_api_key"),
		AppKey:                 types.StringValue("test_app_key"),
		OrgUuid:                types.StringValue("test-org-uuid"),
		CloudProviderType:      types.StringValue("aws"),
		CloudProviderRegion:    types.StringValue("us-east-1"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("framework provider configure should not error when both cloud auth and API keys are set, got: %v", diags)
	}
	if p.DatadogApiInstances == nil {
		t.Fatal("DatadogApiInstances should be set")
	}

	// Verify DelegatedTokenConfig IS set (cloud auth takes precedence over API keys)
	if p.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when cloud_provider_type is explicitly configured (cloud auth takes precedence)")
	}
}

// TestFrameworkProviderConfigure_CloudAuthWithEnvVarAPIKey tests that explicit config takes precedence:
// When cloud_provider_type is explicitly set in config and DD_API_KEY/DD_APP_KEY env vars are set,
// cloud auth should take precedence (explicit config > environment variables)
func TestFrameworkProviderConfigure_CloudAuthWithEnvVarAPIKey(t *testing.T) {
	// Set environment variables
	os.Setenv("DD_API_KEY", "test_api_key_from_env")
	os.Setenv("DD_APP_KEY", "test_app_key_from_env")
	defer func() {
		os.Unsetenv("DD_API_KEY")
		os.Unsetenv("DD_APP_KEY")
	}()

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		OrgUuid:                types.StringValue("test-org-uuid"),
		CloudProviderType:      types.StringValue("aws"),
		CloudProviderRegion:    types.StringValue("us-east-1"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	// Populate config from environment variables
	ctx := context.Background()
	diags := p.ConfigureConfigDefaults(ctx, config)
	if diags.HasError() {
		t.Fatalf("ConfigureConfigDefaults failed: %v", diags)
	}

	request := &provider.ConfigureRequest{}
	diags = p.ConfigureCallbackFunc(p, request, config)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("framework provider configure should not error when cloud auth is set with env var API keys, got: %v", diags)
	}
	if p.DatadogApiInstances == nil {
		t.Fatal("DatadogApiInstances should be set")
	}

	// Verify DelegatedTokenConfig IS set (explicit cloud_provider_type config takes precedence over env vars)
	if p.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when cloud_provider_type is explicitly configured (takes precedence over env var API keys)")
	}
}

// TestFrameworkProviderConfigure_CloudAuthWithOnlyAppKey tests that cloud auth takes precedence:
// When both cloud_provider_type and app_key are set, cloud auth should take precedence
func TestFrameworkProviderConfigure_CloudAuthWithOnlyAppKey(t *testing.T) {
	// Clear environment variables
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		AppKey:                 types.StringValue("test_app_key"),
		OrgUuid:                types.StringValue("test-org-uuid"),
		CloudProviderType:      types.StringValue("aws"),
		CloudProviderRegion:    types.StringValue("us-east-1"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)

	// Should not have errors
	if diags.HasError() {
		t.Errorf("framework provider configure should not error when both cloud auth and app_key are set, got: %v", diags)
	}
	if p.DatadogApiInstances == nil {
		t.Fatal("DatadogApiInstances should be set")
	}

	// Verify DelegatedTokenConfig IS set (cloud auth takes precedence)
	if p.DatadogApiInstances.HttpClient.GetConfig().DelegatedTokenConfig == nil {
		t.Error("DelegatedTokenConfig should be set when cloud_provider_type is explicitly configured (cloud auth takes precedence)")
	}
}

// TestFrameworkProviderConfigure_BearerTokenOnly tests that Bearer auth works when only `bearer_token` is set.
func TestFrameworkProviderConfigure_BearerTokenOnly(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Unsetenv("DD_BEARER_TOKEN")
	os.Unsetenv("DATADOG_BEARER_TOKEN")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		BearerToken:            types.StringValue("ddpat_test_token"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)

	if diags.HasError() {
		t.Errorf("framework provider configure should not error with bearer_token only, got: %v", diags)
	}
	if p.DatadogApiInstances == nil {
		t.Fatal("DatadogApiInstances should be set")
	}

	// Bearer auth should be plumbed via ContextAccessToken on p.Auth.
	if got, ok := p.Auth.Value(common.ContextAccessToken).(string); !ok || got != "ddpat_test_token" {
		t.Errorf("ContextAccessToken should be set to the bearer token, got %q (ok=%v)", got, ok)
	}
	// API key context should NOT be set when only bearer_token is provided.
	if _, ok := p.Auth.Value(common.ContextAPIKeys).(map[string]common.APIKey); ok {
		t.Error("ContextAPIKeys should NOT be set when only bearer_token is provided")
	}
}

// TestFrameworkProviderConfigure_BearerTokenEnvVar tests env-var fallback for bearer_token.
func TestFrameworkProviderConfigure_BearerTokenEnvVar(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Setenv("DD_BEARER_TOKEN", "ddpat_from_env")
	defer os.Unsetenv("DD_BEARER_TOKEN")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	ctx := context.Background()
	if diags := p.ConfigureConfigDefaults(ctx, config); diags.HasError() {
		t.Fatalf("ConfigureConfigDefaults failed: %v", diags)
	}
	if got := config.BearerToken.ValueString(); got != "ddpat_from_env" {
		t.Errorf("BearerToken should be populated from DD_BEARER_TOKEN, got %q", got)
	}

	request := &provider.ConfigureRequest{}
	if diags := p.ConfigureCallbackFunc(p, request, config); diags.HasError() {
		t.Errorf("framework provider configure should not error with bearer_token env var, got: %v", diags)
	}
	if got, ok := p.Auth.Value(common.ContextAccessToken).(string); !ok || got != "ddpat_from_env" {
		t.Errorf("ContextAccessToken should be set from DD_BEARER_TOKEN, got %q (ok=%v)", got, ok)
	}
}

// TestFrameworkProviderConfigure_BearerTokenWinsOverAPIKey tests that bearer_token takes precedence over API keys
// when both are configured: only the Bearer token is plumbed, no DD-API-KEY/DD-APPLICATION-KEY headers.
func TestFrameworkProviderConfigure_BearerTokenWinsOverAPIKey(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Unsetenv("DD_BEARER_TOKEN")
	os.Unsetenv("DATADOG_BEARER_TOKEN")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		ApiKey:                 types.StringValue("test_api_key"),
		AppKey:                 types.StringValue("test_app_key"),
		BearerToken:            types.StringValue("ddpat_test_token"),
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("false"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)
	if diags.HasError() {
		t.Errorf("framework provider configure should not error with bearer_token + API keys, got: %v", diags)
	}
	if got, ok := p.Auth.Value(common.ContextAccessToken).(string); !ok || got != "ddpat_test_token" {
		t.Errorf("ContextAccessToken should be set to the bearer token when both bearer_token and API keys are provided (bearer_token wins), got %q (ok=%v)", got, ok)
	}
	if _, ok := p.Auth.Value(common.ContextAPIKeys).(map[string]common.APIKey); ok {
		t.Error("ContextAPIKeys should NOT be set when bearer_token is also provided (bearer_token takes precedence)")
	}
}

// TestFrameworkProviderConfigure_NoCredentials tests that configure errors with no credentials and validate=true.
func TestFrameworkProviderConfigure_NoCredentialsErrors(t *testing.T) {
	os.Unsetenv("DD_API_KEY")
	os.Unsetenv("DD_APP_KEY")
	os.Unsetenv("DATADOG_API_KEY")
	os.Unsetenv("DATADOG_APP_KEY")
	os.Unsetenv("DD_BEARER_TOKEN")
	os.Unsetenv("DATADOG_BEARER_TOKEN")

	p := fwprovider.New().(*fwprovider.FrameworkProvider)
	config := &fwprovider.ProviderSchema{
		ApiUrl:                 types.StringValue("https://api.datad0g.com"),
		Validate:               types.StringValue("true"),
		HttpClientRetryEnabled: types.StringValue("false"),
	}

	request := &provider.ConfigureRequest{}
	diags := p.ConfigureCallbackFunc(p, request, config)
	if !diags.HasError() {
		t.Error("framework provider configure should error when no credentials are provided and validate=true")
	}
}
