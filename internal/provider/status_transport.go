// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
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

// successStatusTransport lets the generated client accept any 2xx success,
// as the legacy SDK did. The generated client only decodes the one success
// status the spec documents for each operation and treats any other 2xx as
// an error, so this rewrites a 2xx response to the documented status, and
// gives an empty success body an empty JSON object to decode.
type successStatusTransport struct {
	base http.RoundTripper
}

func (t *successStatusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.base.RoundTrip(req)
	if err != nil || res.StatusCode < 200 || res.StatusCode > 299 {
		return res, err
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
