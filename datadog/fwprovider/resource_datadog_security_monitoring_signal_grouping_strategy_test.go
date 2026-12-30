package fwprovider

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSignalGroupingErrorDiagConflict(t *testing.T) {
	const refresh = "It was changed outside Terraform. Run terraform plan to review the changes, then run the command again."
	for _, tc := range []struct {
		code       string
		wantDetail string
	}{
		{code: "version_conflict", wantDetail: refresh},
		{code: "name_already_used", wantDetail: "Another strategy already uses this name."},
	} {
		t.Run(tc.code, func(t *testing.T) {
			body := `{"errors":[{"code":"` + tc.code + `","detail":"Another strategy already uses this name."}]}`
			err := datadog.GenericOpenAPIError{
				ErrorBody:    []byte(body),
				ErrorMessage: "409 Conflict",
				ErrorModel:   datadogV2.JSONAPIErrorResponse{Errors: []datadogV2.JSONAPIErrorItem{{Code: datadog.PtrString(tc.code)}}},
			}
			d := signalGroupingErrorDiag(err, &http.Response{StatusCode: http.StatusConflict}, "error updating signal grouping strategy")
			if got := d.Summary() + d.Detail(); !strings.Contains(got, tc.wantDetail) {
				t.Errorf("diagnostic %q does not contain %q", got, tc.wantDetail)
			}
		})
	}
}

func TestJSONObjectValidator(t *testing.T) {
	for value, wantErr := range map[string]bool{`{"lookback":3600}`: false, `{`: false, `[]`: true, `null`: true} {
		resp := &validator.StringResponse{}
		jsonObjectValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		if resp.Diagnostics.HasError() != wantErr {
			t.Errorf("%s: got error %v, want %v", value, resp.Diagnostics.HasError(), wantErr)
		}
	}
}
