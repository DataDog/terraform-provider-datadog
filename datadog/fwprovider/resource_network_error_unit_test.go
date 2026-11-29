package fwprovider

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection reset by peer")
}

func offlineAPIClient() *datadog.APIClient {
	config := datadog.NewConfiguration()
	config.HTTPClient = &http.Client{Transport: offlineTransport{}}
	return datadog.NewAPIClient(config)
}

func TestReadWorkflowNetworkError(t *testing.T) {
	_, err, status := readWorkflow(context.Background(), datadogV2.NewWorkflowAutomationApi(offlineAPIClient()), "workflow-id")

	if err == nil {
		t.Fatal("expected an error")
	}
	if status != 0 {
		t.Errorf("status = %d, want 0 when there is no response", status)
	}
}

func TestCSMThreatsAgentRuleReadNetworkError(t *testing.T) {
	ctx := context.Background()
	r := &csmThreatsAgentRuleResource{api: datadogV2.NewCSMThreatsApi(offlineAPIClient()), auth: ctx}
	schemaResponse := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResponse)
	state := tfsdk.State{
		Schema: schemaResponse.Schema,
		Raw:    tftypes.NewValue(schemaResponse.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := state.SetAttribute(ctx, path.Root("id"), "rule-id"); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	response := &resource.ReadResponse{State: state}

	r.Read(ctx, resource.ReadRequest{State: state}, response)

	if !response.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	if response.State.Raw.IsNull() {
		t.Error("the resource must stay in state")
	}
}
