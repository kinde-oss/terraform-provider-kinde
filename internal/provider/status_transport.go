// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// documentedCreatedResponses are the requests the provider makes whose
// success response the published spec documents as 201 Created. Every other
// request the provider makes through the generated client is documented as
// 200 OK.
var documentedCreatedResponses = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodPost, regexp.MustCompile(`^/api/v1/applications$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/connections$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/roles$`)},
	{http.MethodPatch, regexp.MustCompile(`^/api/v1/roles/[^/]+$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/users/[^/]+/identities$`)},
}

// responseTransport adapts Kinde's responses to the generated client, which
// only handles the statuses the published spec documents for each operation.
//
// A 2xx response is rewritten to the documented success status, and an empty
// success body becomes an empty JSON object, so any success decodes, as it
// did with the legacy SDK.
//
// A response of 400 or above is returned as a *managementAPIError with
// Kinde's error codes and messages. The generated client discards the body
// of a status the spec does not document, which would leave only "unexpected
// status code", and lose codes such as USER_NOT_IN_ORGANIZATION that the
// provider checks for.
type responseTransport struct {
	base http.RoundTripper
}

func (t *responseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	if res.StatusCode >= http.StatusBadRequest {
		defer func() { _ = res.Body.Close() }()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read response body: %w", err)
		}
		return nil, responseError(res.StatusCode, raw)
	}

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return res, nil
	}

	want := documentedSuccessStatus(req.Method, req.URL.Path)
	if res.StatusCode == want {
		return res, nil
	}

	if res.StatusCode == http.StatusNoContent || res.ContentLength == 0 {
		_ = res.Body.Close()
		res.Body = io.NopCloser(strings.NewReader("{}"))
		res.ContentLength = 2
		res.Header = res.Header.Clone()
		res.Header.Set("Content-Type", "application/json")
	}
	res.StatusCode = want
	res.Status = http.StatusText(want)

	return res, nil
}

func documentedSuccessStatus(method, path string) int {
	for _, created := range documentedCreatedResponses {
		if method == created.method && created.path.MatchString(path) {
			return http.StatusCreated
		}
	}
	return http.StatusOK
}
