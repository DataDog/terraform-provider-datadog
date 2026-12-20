package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

type ciVisibilityGitHubAPI interface {
	ListCIAppGitHubAccounts(context.Context) (datadogV2.CIAppGitHubAccountsResponse, *http.Response, error)
	UpdateCIAppGitHubAccount(context.Context, datadogV2.CIAppGitHubAccountUpdateRequest) (datadogV2.CIAppGitHubAccountResponse, *http.Response, error)
}

type ciVisibilityGitHubStatusResource struct {
	api  ciVisibilityGitHubAPI
	auth context.Context
}

type ciVisibilityGitHubStatusModel struct {
	ID         types.String `tfsdk:"id"`
	Host       types.String `tfsdk:"host"`
	Account    types.String `tfsdk:"account"`
	Repository types.String `tfsdk:"repository"`
	Enabled    types.Bool   `tfsdk:"enabled"`
}

func NewCIVisibilityGitHubStatusResource() resource.Resource {
	return &ciVisibilityGitHubStatusResource{}
}

func (r *ciVisibilityGitHubStatusResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "ci_visibility_github_status"
}

func (r *ciVisibilityGitHubStatusResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	p, ok := req.ProviderData.(*FrameworkProvider)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *FrameworkProvider, got %T.", req.ProviderData))
		return
	}
	r.api = datadogV2.NewCIVisibilityGitHubAccountsApi(p.DatadogApiInstances.HttpClient)
	r.auth = p.Auth
}

func (r *ciVisibilityGitHubStatusResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	identity := func(description string, required bool) schema.StringAttribute {
		return schema.StringAttribute{
			Description: description, Required: required, Optional: !required,
			Validators:    []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[^/]+$`), "must be nonempty and not contain a slash")},
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		}
	}
	resp.Schema = schema.Schema{
		Description: "Manages CI Visibility for one GitHub account or one repository. Use separate resources for account-level and repository-level settings. Destroying the resource leaves the setting unchanged. Reading requires `integrations_read`; updates require `ci_provider_settings_write`.",
		Attributes: map[string]schema.Attribute{
			"id":         utils.ResourceIDAttribute(),
			"host":       identity("GitHub host, such as `github.com` or a GitHub Enterprise Server hostname.", true),
			"account":    identity("GitHub organization or user name.", true),
			"repository": identity("Repository name. When omitted, the account-level setting is managed.", false),
			"enabled":    schema.BoolAttribute{Description: "Whether CI Visibility is enabled for the selected account or repository.", Required: true},
		},
	}
}

func (r *ciVisibilityGitHubStatusResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if _, _, _, err := parseCIVisibilityGitHubID(req.ID); err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func parseCIVisibilityGitHubID(id string) (string, string, string, error) {
	parts := strings.Split(id, "/")
	if (len(parts) != 2 && len(parts) != 3) || parts[0] == "" || parts[1] == "" || (len(parts) == 3 && parts[2] == "") {
		return "", "", "", fmt.Errorf("expected host/account or host/account/repository, got %q", id)
	}
	if len(parts) == 3 {
		return parts[0], parts[1], parts[2], nil
	}
	return parts[0], parts[1], "", nil
}

func (r *ciVisibilityGitHubStatusResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var state ciVisibilityGitHubStatusModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.update(&state); err != nil {
		resp.Diagnostics.AddError("Error updating GitHub CI Visibility status", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ciVisibilityGitHubStatusResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state ciVisibilityGitHubStatusModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.update(&state); err != nil {
		resp.Diagnostics.AddError("Error updating GitHub CI Visibility status", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *ciVisibilityGitHubStatusResource) update(state *ciVisibilityGitHubStatusModel) error {
	host, account, repository := state.Host.ValueString(), state.Account.ValueString(), state.Repository.ValueString()
	attrs := datadogV2.NewCIAppGitHubAccountUpdateRequestAttributes(account)
	attrs.Host = &host
	if repository == "" {
		enabled := state.Enabled.ValueBool()
		attrs.Enabled = &enabled
	} else {
		attrs.Repository = datadogV2.NewCIAppGitHubAccountUpdateRequestRepository(state.Enabled.ValueBool(), repository)
	}
	data := datadogV2.NewCIAppGitHubAccountUpdateRequestData(*attrs, datadogV2.CIAPPGITHUBACCOUNTTYPE_CI_GITHUB_ACCOUNT)
	result, httpResp, err := r.api.UpdateCIAppGitHubAccount(r.auth, *datadogV2.NewCIAppGitHubAccountUpdateRequest(*data))
	if err != nil {
		return utils.TranslateClientError(err, httpResp, "updating GitHub CI Visibility status")
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		return err
	}
	id := host + "/" + account
	if result.Data.Id != id {
		return fmt.Errorf("API returned account ID %q, expected %q", result.Data.Id, id)
	}
	if repository != "" {
		id += "/" + repository
	}
	state.ID = types.StringValue(id)
	return nil
}

func (r *ciVisibilityGitHubStatusResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ciVisibilityGitHubStatusModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	host, account, repository, err := parseCIVisibilityGitHubID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid GitHub CI Visibility status ID", err.Error())
		return
	}
	result, httpResp, err := r.api.ListCIAppGitHubAccounts(r.auth)
	if err != nil {
		resp.Diagnostics.Append(utils.FrameworkErrorDiag(utils.TranslateClientError(err, httpResp, "reading GitHub CI Visibility status"), ""))
		return
	}
	if err := utils.CheckForUnparsed(result); err != nil {
		resp.Diagnostics.AddError("Invalid GitHub CI Visibility response", err.Error())
		return
	}
	for _, entry := range result.Data {
		if err := utils.CheckForUnparsed(entry); err != nil {
			resp.Diagnostics.AddError("Invalid GitHub CI Visibility response", err.Error())
			return
		}
		if entry.Id != host+"/"+account {
			continue
		}
		enabled := entry.Attributes.Enabled
		if repository != "" {
			if entry.Attributes.Repositories == nil {
				resp.Diagnostics.AddError("Invalid GitHub CI Visibility response", "The API omitted the repository list, so the repository status cannot be refreshed.")
				return
			}
			enabled = nil
			for _, repo := range entry.Attributes.Repositories {
				if repo.Name != nil && *repo.Name == repository {
					enabled = repo.Enabled
					if enabled == nil {
						resp.Diagnostics.AddError("Invalid GitHub CI Visibility response", "The repository has no enabled status.")
						return
					}
					break
				}
			}
			if enabled == nil {
				if entry.Attributes.RepoCount != nil && *entry.Attributes.RepoCount > int64(len(entry.Attributes.Repositories)) {
					resp.Diagnostics.AddError("Incomplete GitHub CI Visibility response", "The API returned fewer repositories than the account's repository count, so the repository status cannot be refreshed.")
					return
				}
				resp.State.RemoveResource(ctx)
				return
			}
		}
		if enabled == nil {
			resp.Diagnostics.AddError("Invalid GitHub CI Visibility response", "The account has no enabled status.")
			return
		}
		state.Host, state.Account = types.StringValue(host), types.StringValue(account)
		state.Repository = types.StringNull()
		if repository != "" {
			state.Repository = types.StringValue(repository)
		}
		state.Enabled = types.BoolValue(*enabled)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.State.RemoveResource(ctx)
}

func (r *ciVisibilityGitHubStatusResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}
