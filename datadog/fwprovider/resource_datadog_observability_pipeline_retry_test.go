package fwprovider

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestObservabilityPipelineRetryOnConflict(t *testing.T) {
	for _, tc := range []struct {
		name      string
		statuses  []int // status returned per attempt; 0 means success
		wantCalls int
		wantErr   bool
	}{
		{name: "success first try", statuses: []int{0}, wantCalls: 1},
		{name: "conflict then success", statuses: []int{409, 409, 0}, wantCalls: 3},
		{name: "non-conflict error is not retried", statuses: []int{400}, wantCalls: 1, wantErr: true},
		{name: "conflict then non-conflict error", statuses: []int{409, 500}, wantCalls: 2, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			err := observabilityPipelineRetryOnConflict(context.Background(), func() (*http.Response, error) {
				status := tc.statuses[calls]
				calls++
				if status == 0 {
					return &http.Response{StatusCode: http.StatusOK}, nil
				}
				return &http.Response{StatusCode: status}, errors.New(http.StatusText(status))
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if calls != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tc.wantCalls)
			}
		})
	}

	t.Run("nil response is not retried", func(t *testing.T) {
		calls := 0
		err := observabilityPipelineRetryOnConflict(context.Background(), func() (*http.Response, error) {
			calls++
			return nil, errors.New("network error")
		})
		if err == nil || calls != 1 {
			t.Fatalf("err = %v, calls = %d; want error after 1 call", err, calls)
		}
	})

	t.Run("cancelled context stops retrying", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		err := observabilityPipelineRetryOnConflict(ctx, func() (*http.Response, error) {
			calls++
			cancel()
			return &http.Response{StatusCode: http.StatusConflict}, errors.New("Conflict")
		})
		if err == nil {
			t.Fatalf("expected error after context cancellation, got nil (calls=%d)", calls)
		}
	})
}
