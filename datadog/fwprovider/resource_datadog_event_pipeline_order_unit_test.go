package fwprovider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestBuildEventPipelineOrderRequest(t *testing.T) {
	req := buildEventPipelineOrderRequest([]string{"b", "a", "c"})

	got, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"data":{"attributes":{"pipeline_ids":["b","a","c"]},"type":"event_pipeline_order"}}`
	if string(got) != want {
		t.Fatalf("request body mismatch\n got: %s\nwant: %s", got, want)
	}
}

func TestSetEventPipelineOrderState(t *testing.T) {
	var resp datadogV2.EventPipelineOrderResponse
	body := `{"data":{"id":"order","type":"event_pipeline_order","attributes":{"pipeline_ids":["p2","p1","integration"]}}}`
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	state := eventPipelineOrderModel{Name: types.StringValue("main")}
	var diags diag.Diagnostics
	setEventPipelineOrderState(&state, resp, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	if state.ID.ValueString() != "main" {
		t.Errorf("id = %q, want %q", state.ID.ValueString(), "main")
	}
	var ids []string
	diags.Append(state.Pipelines.ElementsAs(context.Background(), &ids, false)...)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := []string{"p2", "p1", "integration"}
	if len(ids) != len(want) {
		t.Fatalf("pipelines = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("pipelines = %v, want %v (order must be kept)", ids, want)
		}
	}
}
