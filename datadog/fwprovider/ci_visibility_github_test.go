package fwprovider

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ciVisibilityGitHubTestAPI struct {
	accounts []datadogV2.CIAppGitHubAccountData
	requests []datadogV2.CIAppGitHubAccountUpdateRequest
	err      error
}

func (a *ciVisibilityGitHubTestAPI) ListCIAppGitHubAccounts(context.Context) (datadogV2.CIAppGitHubAccountsResponse, *http.Response, error) {
	return datadogV2.CIAppGitHubAccountsResponse{Data: a.accounts}, nil, a.err
}

func (a *ciVisibilityGitHubTestAPI) UpdateCIAppGitHubAccount(_ context.Context, req datadogV2.CIAppGitHubAccountUpdateRequest) (datadogV2.CIAppGitHubAccountResponse, *http.Response, error) {
	a.requests = append(a.requests, req)
	return datadogV2.CIAppGitHubAccountResponse{Data: a.accounts[0]}, nil, a.err
}

func ciVisibilityGitHubTestAccount() datadogV2.CIAppGitHubAccountData {
	host, account, repo := "github.com", "example", "app"
	yes, no := true, false
	count := int64(1)
	return datadogV2.CIAppGitHubAccountData{
		Id: host + "/" + account, Type: datadogV2.CIAPPGITHUBACCOUNTTYPE_CI_GITHUB_ACCOUNT,
		Attributes: datadogV2.CIAppGitHubAccountAttributes{
			Host: &host, Account: &account, Enabled: &yes, RepoCount: &count,
			Repositories: []datadogV2.CIAppGitHubAccountRepository{{Name: &repo, Enabled: &no}},
		},
	}
}

func TestCIVisibilityGitHubStatusLifecycle(t *testing.T) {
	ctx := context.Background()
	for _, repo := range []string{"", "app"} {
		t.Run("repository="+repo, func(t *testing.T) {
			api := &ciVisibilityGitHubTestAPI{accounts: []datadogV2.CIAppGitHubAccountData{ciVisibilityGitHubTestAccount()}}
			r := &ciVisibilityGitHubStatusResource{api: api, auth: ctx}
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
			model := ciVisibilityGitHubStatusModel{
				ID: types.StringUnknown(), Host: types.StringValue("github.com"), Account: types.StringValue("example"),
				Repository: types.StringNull(), Enabled: types.BoolValue(true),
			}
			if repo != "" {
				model.Repository = types.StringValue(repo)
			}
			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			if diags := plan.Set(ctx, &model); diags.HasError() {
				t.Fatal(diags)
			}
			created := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
			if created.Diagnostics.HasError() {
				t.Fatal(created.Diagnostics)
			}
			attrs := api.requests[0].Data.Attributes
			if attrs.Host == nil || *attrs.Host != "github.com" || attrs.Account != "example" {
				t.Fatalf("unexpected identity: %#v", attrs)
			}
			if repo == "" && (attrs.Enabled == nil || !*attrs.Enabled || attrs.Repository != nil) {
				t.Fatalf("unexpected account update: %#v", attrs)
			}
			if repo != "" && (attrs.Enabled != nil || attrs.Repository == nil || attrs.Repository.Name != repo || !attrs.Repository.Enabled) {
				t.Fatalf("unexpected repository update: %#v", attrs)
			}
			var state ciVisibilityGitHubStatusModel
			if diags := created.State.Get(ctx, &state); diags.HasError() {
				t.Fatal(diags)
			}
			wantID := "github.com/example"
			if repo != "" {
				wantID += "/" + repo
			}
			if state.ID.ValueString() != wantID {
				t.Fatalf("got id %q, want %q", state.ID.ValueString(), wantID)
			}
			imported := resource.ImportStateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			empty := ciVisibilityGitHubStatusModel{
				ID: types.StringNull(), Host: types.StringNull(), Account: types.StringNull(),
				Repository: types.StringNull(), Enabled: types.BoolNull(),
			}
			if diags := imported.State.Set(ctx, &empty); diags.HasError() {
				t.Fatal(diags)
			}
			r.ImportState(ctx, resource.ImportStateRequest{ID: wantID}, &imported)
			if imported.Diagnostics.HasError() {
				t.Fatal(imported.Diagnostics)
			}
			refreshed := resource.ReadResponse{State: imported.State}
			r.Read(ctx, resource.ReadRequest{State: imported.State}, &refreshed)
			if refreshed.Diagnostics.HasError() {
				t.Fatal(refreshed.Diagnostics)
			}
			if diags := refreshed.State.Get(ctx, &state); diags.HasError() {
				t.Fatal(diags)
			}
			if state.Host.ValueString() != "github.com" || state.Account.ValueString() != "example" || state.Enabled.ValueBool() != (repo == "") {
				t.Fatalf("unexpected imported state: %#v", state)
			}
			state.Enabled = types.BoolValue(false)
			state.ID = types.StringValue(wantID)
			if diags := plan.Set(ctx, &state); diags.HasError() {
				t.Fatal(diags)
			}
			updated := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.Update(ctx, resource.UpdateRequest{Plan: plan}, &updated)
			if updated.Diagnostics.HasError() {
				t.Fatal(updated.Diagnostics)
			}
			if len(api.requests) != 2 {
				t.Fatalf("expected two updates, got %d", len(api.requests))
			}
			last := api.requests[1].Data.Attributes
			if (repo == "" && (last.Enabled == nil || *last.Enabled)) || (repo != "" && (last.Repository == nil || last.Repository.Enabled)) {
				t.Fatalf("false status was not sent: %#v", last)
			}
			r.Delete(ctx, resource.DeleteRequest{State: updated.State}, &resource.DeleteResponse{})
			if len(api.requests) != 2 {
				t.Fatal("destroy changed the remote setting")
			}
			api.accounts = nil
			missing := resource.ReadResponse{State: refreshed.State}
			r.Read(ctx, resource.ReadRequest{State: refreshed.State}, &missing)
			if missing.Diagnostics.HasError() || !missing.State.Raw.IsNull() {
				t.Fatalf("missing account should remove state: %v", missing.Diagnostics)
			}
		})
	}
}

func TestCIVisibilityGitHubDataSources(t *testing.T) {
	ctx := context.Background()
	api := &ciVisibilityGitHubTestAPI{accounts: []datadogV2.CIAppGitHubAccountData{ciVisibilityGitHubTestAccount()}}
	plural := &ciVisibilityGitHubAccountsDataSource{api: api, auth: ctx}
	var schemaResp datasource.SchemaResponse
	plural.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	response := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	plural.Read(ctx, datasource.ReadRequest{}, &response)
	if response.Diagnostics.HasError() {
		t.Fatal(response.Diagnostics)
	}
	var state ciVisibilityGitHubAccountsModel
	if diags := response.State.Get(ctx, &state); diags.HasError() {
		t.Fatal(diags)
	}
	if len(state.Accounts) != 1 || len(state.Accounts[0].Repositories) != 1 || state.Accounts[0].Repositories[0].Enabled.ValueBool() {
		t.Fatalf("unexpected list: %#v", state)
	}
	api.accounts = nil
	response = datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	plural.Read(ctx, datasource.ReadRequest{}, &response)
	if response.Diagnostics.HasError() {
		t.Fatal(response.Diagnostics)
	}
	if diags := response.State.Get(ctx, &state); diags.HasError() || len(state.Accounts) != 0 {
		t.Fatalf("expected empty list: %v %#v", diags, state)
	}
	singular := &ciVisibilityGitHubAccountDataSource{api: api, auth: ctx}
	singular.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	configPlan := tfsdk.Plan{Schema: schemaResp.Schema}
	configModel := ciVisibilityGitHubAccountModel{Host: types.StringValue("github.com"), Account: types.StringValue("example")}
	if diags := configPlan.Set(ctx, &configModel); diags.HasError() {
		t.Fatal(diags)
	}
	config := tfsdk.Config{Raw: configPlan.Raw, Schema: schemaResp.Schema}
	read := func() datasource.ReadResponse {
		resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		singular.Read(ctx, datasource.ReadRequest{Config: config}, &resp)
		return resp
	}
	if resp := read(); !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for missing account")
	}
	api.accounts = []datadogV2.CIAppGitHubAccountData{ciVisibilityGitHubTestAccount()}
	resp := read()
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var account ciVisibilityGitHubAccountModel
	if diags := resp.State.Get(ctx, &account); diags.HasError() || account.ID.ValueString() != "github.com/example" {
		t.Fatalf("unexpected account: %v %#v", diags, account)
	}
	api.accounts = append(api.accounts, api.accounts[0])
	if resp := read(); !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for duplicate accounts")
	}
	api.err = errors.New("API unavailable")
	if resp := read(); !resp.Diagnostics.HasError() {
		t.Fatal("expected API error")
	}
}

func TestCIVisibilityGitHubImportID(t *testing.T) {
	for _, id := range []string{"", "github.com", "github.com/", "/account", "github.com/account/", "a/b/c/d"} {
		if _, _, _, err := parseCIVisibilityGitHubID(id); err == nil {
			t.Errorf("expected invalid ID %q to fail", id)
		}
	}
}

func TestCIVisibilityGitHubStatusReadFailures(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name        string
		account     datadogV2.CIAppGitHubAccountData
		apiErr      error
		wantError   bool
		wantRemoved bool
	}{
		{name: "repository removed", account: func() datadogV2.CIAppGitHubAccountData {
			account := ciVisibilityGitHubTestAccount()
			account.Attributes.Repositories = []datadogV2.CIAppGitHubAccountRepository{}
			count := int64(0)
			account.Attributes.RepoCount = &count
			return account
		}(), wantRemoved: true},
		{name: "repository list incomplete", account: func() datadogV2.CIAppGitHubAccountData {
			account := ciVisibilityGitHubTestAccount()
			account.Attributes.Repositories = []datadogV2.CIAppGitHubAccountRepository{}
			return account
		}(), wantError: true},
		{name: "repository list omitted", account: func() datadogV2.CIAppGitHubAccountData {
			account := ciVisibilityGitHubTestAccount()
			account.Attributes.Repositories = nil
			return account
		}(), wantError: true},
		{name: "repository status missing", account: func() datadogV2.CIAppGitHubAccountData {
			account := ciVisibilityGitHubTestAccount()
			account.Attributes.Repositories[0].Enabled = nil
			return account
		}(), wantError: true},
		{name: "API failure", account: ciVisibilityGitHubTestAccount(), apiErr: errors.New("unavailable"), wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &ciVisibilityGitHubTestAPI{accounts: []datadogV2.CIAppGitHubAccountData{tc.account}, err: tc.apiErr}
			r := &ciVisibilityGitHubStatusResource{api: api, auth: ctx}
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
			state := tfsdk.State{Schema: schemaResp.Schema}
			model := ciVisibilityGitHubStatusModel{
				ID: types.StringValue("github.com/example/app"), Host: types.StringValue("github.com"),
				Account: types.StringValue("example"), Repository: types.StringValue("app"), Enabled: types.BoolValue(true),
			}
			if diags := state.Set(ctx, &model); diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)
			if resp.Diagnostics.HasError() != tc.wantError || resp.State.Raw.IsNull() != tc.wantRemoved {
				t.Fatalf("unexpected read result: diagnostics=%v removed=%t", resp.Diagnostics, resp.State.Raw.IsNull())
			}
		})
	}
}
