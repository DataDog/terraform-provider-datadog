package fwprovider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
)

func TestSignalGroupingErrorDiagConflict(t *testing.T) {
	const refresh = "It was changed outside Terraform. Refresh the state and apply again."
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
				ErrorModel:   datadogV2.SignalGroupingErrorResponse{Errors: []datadogV2.SignalGroupingError{{Code: datadog.PtrString(tc.code)}}},
			}
			d := signalGroupingErrorDiag(err, &http.Response{StatusCode: http.StatusConflict}, "error updating signal grouping strategy")
			if got := d.Summary() + d.Detail(); !strings.Contains(got, tc.wantDetail) {
				t.Errorf("diagnostic %q does not contain %q", got, tc.wantDetail)
			}
		})
	}
}
