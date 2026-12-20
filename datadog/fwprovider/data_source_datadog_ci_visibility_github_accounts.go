package fwprovider

import (
	"context"
	"fmt"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type ciVisibilityGitHubAccountsDataSource struct {
	api  ciVisibilityGitHubAPI
	auth context.Context
}

type ciVisibilityGitHubAccountDataSource struct {
	api  ciVisibilityGitHubAPI
	auth context.Context
}

type ciVisibilityGitHubRepositoryModel struct {
	Name    types.String `tfsdk:"name"`
	Enabled types.Bool   `tfsdk:"enabled"`
}

type ciVisibilityGitHubAccountModel struct {
	ID           types.String                        `tfsdk:"id"`
	Account      types.String                        `tfsdk:"account"`
	Host         types.String                        `tfsdk:"host"`
	Enabled      types.Bool                          `tfsdk:"enabled"`
	RepoCount    types.Int64                         `tfsdk:"repo_count"`
	Repositories []ciVisibilityGitHubRepositoryModel `tfsdk:"repositories"`
}

type ciVisibilityGitHubAccountsModel struct {
	Accounts []ciVisibilityGitHubAccountModel `tfsdk:"accounts"`
}

func NewCIVisibilityGitHubAccountsDataSource() datasource.DataSource {
	return &ciVisibilityGitHubAccountsDataSource{}
}

func NewCIVisibilityGitHubAccountDataSource() datasource.DataSource {
	return &ciVisibilityGitHubAccountDataSource{}
}

func (d *ciVisibilityGitHubAccountsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "ci_visibility_github_accounts"
}

func (d *ciVisibilityGitHubAccountDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "ci_visibility_github_account"
}

func configureCIVisibilityGitHubDataSource(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) (ciVisibilityGitHubAPI, context.Context) {
	if req.ProviderData == nil {
		return nil, nil
	}
	p, ok := req.ProviderData.(*FrameworkProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *FrameworkProvider, got %T.", req.ProviderData))
		return nil, nil
	}
	return datadogV2.NewCIVisibilityGitHubAccountsApi(p.DatadogApiInstances.HttpClient), p.Auth
}

func (d *ciVisibilityGitHubAccountsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api, d.auth = configureCIVisibilityGitHubDataSource(req, resp)
}

func (d *ciVisibilityGitHubAccountDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api, d.auth = configureCIVisibilityGitHubDataSource(req, resp)
}

func ciVisibilityGitHubAccountAttributes(singular bool) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":         schema.StringAttribute{Description: "Account ID in the form `host/account`.", Computed: true},
		"host":       schema.StringAttribute{Description: "GitHub host.", Required: singular, Computed: !singular},
		"account":    schema.StringAttribute{Description: "GitHub organization or user name.", Required: singular, Computed: !singular},
		"enabled":    schema.BoolAttribute{Description: "Whether CI Visibility is enabled for the account.", Computed: true},
		"repo_count": schema.Int64Attribute{Description: "Number of repositories known for the account.", Computed: true},
		"repositories": schema.ListNestedAttribute{
			Description: "Repositories and their CI Visibility statuses.", Computed: true,
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"name":    schema.StringAttribute{Description: "Repository name.", Computed: true},
				"enabled": schema.BoolAttribute{Description: "Whether CI Visibility is enabled for the repository.", Computed: true},
			}},
		},
	}
}

func (d *ciVisibilityGitHubAccountsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists GitHub accounts and their CI Visibility statuses. Requires the `integrations_read` permission.",
		Attributes: map[string]schema.Attribute{
			"accounts": schema.ListNestedAttribute{
				Description: "GitHub accounts available through the Datadog GitHub App installation.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: ciVisibilityGitHubAccountAttributes(false)},
			},
		},
	}
}

func (d *ciVisibilityGitHubAccountDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up one GitHub account and its CI Visibility status by host and account name. Requires the `integrations_read` permission.",
		Attributes:  ciVisibilityGitHubAccountAttributes(true),
	}
}

func ciVisibilityGitHubAccountFromAPI(account datadogV2.CIAppGitHubAccountData) ciVisibilityGitHubAccountModel {
	attrs := account.Attributes
	result := ciVisibilityGitHubAccountModel{
		ID: types.StringValue(account.Id), Host: types.StringPointerValue(attrs.Host),
		Account: types.StringPointerValue(attrs.Account), Enabled: types.BoolPointerValue(attrs.Enabled),
		RepoCount: types.Int64PointerValue(attrs.RepoCount),
	}
	if attrs.Repositories != nil {
		result.Repositories = make([]ciVisibilityGitHubRepositoryModel, 0, len(attrs.Repositories))
		for _, repo := range attrs.Repositories {
			result.Repositories = append(result.Repositories, ciVisibilityGitHubRepositoryModel{
				Name: types.StringPointerValue(repo.Name), Enabled: types.BoolPointerValue(repo.Enabled),
			})
		}
	}
	return result
}

func listCIVisibilityGitHubAccounts(api ciVisibilityGitHubAPI, auth context.Context) ([]datadogV2.CIAppGitHubAccountData, error) {
	result, httpResp, err := api.ListCIAppGitHubAccounts(auth)
	if err != nil {
		return nil, utils.TranslateClientError(err, httpResp, "listing GitHub CI Visibility accounts")
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		return nil, err
	}
	for _, entry := range result.Data {
		if err := utils.CheckForUnparsed(entry); err != nil {
			return nil, err
		}
	}
	return result.Data, nil
}

func (d *ciVisibilityGitHubAccountsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	accounts, err := listCIVisibilityGitHubAccounts(d.api, d.auth)
	if err != nil {
		resp.Diagnostics.AddError("Error listing GitHub CI Visibility accounts", err.Error())
		return
	}
	state := ciVisibilityGitHubAccountsModel{Accounts: make([]ciVisibilityGitHubAccountModel, 0, len(accounts))}
	for _, account := range accounts {
		state.Accounts = append(state.Accounts, ciVisibilityGitHubAccountFromAPI(account))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (d *ciVisibilityGitHubAccountDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ciVisibilityGitHubAccountModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	accounts, err := listCIVisibilityGitHubAccounts(d.api, d.auth)
	if err != nil {
		resp.Diagnostics.AddError("Error listing GitHub CI Visibility accounts", err.Error())
		return
	}
	var matched *datadogV2.CIAppGitHubAccountData
	for i := range accounts {
		if accounts[i].Id == config.Host.ValueString()+"/"+config.Account.ValueString() {
			if matched != nil {
				resp.Diagnostics.AddError("Multiple GitHub accounts found", "The API returned more than one matching account.")
				return
			}
			matched = &accounts[i]
		}
	}
	if matched == nil {
		resp.Diagnostics.AddError("GitHub account not found", fmt.Sprintf("No account found for %s/%s.", config.Host.ValueString(), config.Account.ValueString()))
		return
	}
	state := ciVisibilityGitHubAccountFromAPI(*matched)
	// Preserve the required configuration even if the API omits optional attributes.
	state.Host, state.Account = config.Host, config.Account
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
