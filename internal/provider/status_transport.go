// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"regexp"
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
// only handles the statuses and bodies the published spec documents.
//
// A response of 400 or above, or a success whose body has an "errors" field,
// is returned as a *managementAPIError with Kinde's error codes and messages,
// as the legacy SDK reported them. The generated client would otherwise
// discard the body of a status the spec does not document, leaving only
// "unexpected status code", and would accept a success that carries errors.
//
// Any other 2xx response is rewritten to the documented success status, and
// an empty body becomes an empty JSON object, so every success decodes.
type responseTransport struct {
	base http.RoundTripper
}

func (t *responseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices && res.StatusCode < http.StatusBadRequest {
		return res, nil
	}

	raw, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if res.StatusCode >= http.StatusBadRequest || hasErrorsField(raw) {
		return nil, responseError(res.StatusCode, raw)
	}

	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
		res.Header = res.Header.Clone()
		res.Header.Set("Content-Type", "application/json")
	}
	res.Body = io.NopCloser(bytes.NewReader(raw))
	res.ContentLength = int64(len(raw))

	want := documentedSuccessStatus(req.Method, req.URL.Path)
	res.StatusCode = want
	res.Status = fmt.Sprintf("%d %s", want, http.StatusText(want))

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
