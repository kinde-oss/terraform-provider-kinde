// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"errors"
	"testing"

	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

func TestExpectResponse(t *testing.T) {
	success := &management_api.SuccessResponse{}

	got, err := expectResponse[*management_api.SuccessResponse](success, nil)
	if err != nil || got != success {
		t.Fatalf("expectResponse(success) = %v, %v; want the response and no error", got, err)
	}

	callErr := errors.New("connection refused")
	if _, err := expectResponse[*management_api.SuccessResponse](nil, callErr); !errors.Is(err, callErr) {
		t.Fatalf("expectResponse(nil, err) error = %v, want %v", err, callErr)
	}
}

func TestExpectResponseErrorResponses(t *testing.T) {
	tests := []struct {
		name       string
		res        any
		wantStatus int
		wantCode   string
		wantText   string
	}{
		{
			name: "per-status error response",
			res: &management_api.UpdateOrganizationBadRequest{Errors: []management_api.Error{{
				Code:    management_api.NewOptString("ORGANIZATION_INVALID"),
				Message: management_api.NewOptString("Invalid organization"),
			}}},
			wantStatus: 400,
			wantCode:   "ORGANIZATION_INVALID",
			wantText:   "unexpected status code: 400, ORGANIZATION_INVALID: Invalid organization",
		},
		{
			name:       "rate limited",
			res:        &management_api.GetOrganizationTooManyRequests{},
			wantStatus: 429,
			wantText:   "unexpected status code: 429",
		},
		{
			name: "shared not found response",
			res: &management_api.NotFoundResponse{Errors: management_api.NewOptNotFoundResponseErrors(management_api.NotFoundResponseErrors{
				Code: management_api.NewOptString("ORGANIZATION_INVALID"),
			})},
			wantStatus: 404,
			wantCode:   "ORGANIZATION_INVALID",
			wantText:   "unexpected status code: 404, ORGANIZATION_INVALID",
		},
		{
			name:     "unknown response type",
			res:      &management_api.ErrorResponse{},
			wantText: "unexpected response: *management_api.ErrorResponse",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := expectResponse[*management_api.SuccessResponse](tt.res, nil)
			if err == nil {
				t.Fatal("expectResponse() error = nil, want an error")
			}
			if got := err.Error(); got != tt.wantText {
				t.Errorf("error = %q, want %q", got, tt.wantText)
			}
			if tt.wantStatus != 0 && !hasStatusCode(err, tt.wantStatus) {
				t.Errorf("hasStatusCode(%d) = false", tt.wantStatus)
			}
			if got := isNotFoundError(err); got != (tt.wantStatus == 404) {
				t.Errorf("isNotFoundError() = %t", got)
			}
			if tt.wantCode != "" && !containsAnyErrorCode(err, tt.wantCode) {
				t.Errorf("containsAnyErrorCode(%q) = false", tt.wantCode)
			}
		})
	}
}
