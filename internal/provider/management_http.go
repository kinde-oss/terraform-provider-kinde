// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// managementHTTP makes plain JSON requests to the Kinde Management API with
// the same tokens as the official client. It is for the few endpoints whose
// real responses do not match the published spec, so the generated client
// would decode them wrongly; each caller says which mismatch it works around.
type managementHTTP struct {
	domain string
	client *http.Client
}

var _ kindeRequester = (*managementHTTP)(nil)

func (c *managementHTTP) NewRequest(ctx context.Context, method, path string, query url.Values, payload any) (*http.Request, error) {
	u, err := url.Parse(c.domain)
	if err != nil {
		return nil, fmt.Errorf("failed to parse domain URL: %w", err)
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	if query != nil {
		u.RawQuery = query.Encode()
	}

	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		body = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

// DoRequest sends req and decodes a successful response into result. Like
// the legacy SDK, a response is a failure when its status is 400 or above or
// its body has an "errors" field.
func (c *managementHTTP) DoRequest(req *http.Request, result any) error {
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", req.Method, req.URL.Path, err)
	}
	defer func() { _ = res.Body.Close() }()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("%s %s: failed to read response body: %w", req.Method, req.URL.Path, err)
	}

	if res.StatusCode >= http.StatusBadRequest || hasErrorsField(raw) {
		return fmt.Errorf("%s %s: %w", req.Method, req.URL.Path, responseError(res.StatusCode, raw))
	}

	if result != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, result); err != nil {
			return fmt.Errorf("%s %s: failed to parse response body: %w", req.Method, req.URL.Path, err)
		}
	}

	return nil
}

// hasErrorsField reports whether a response body has a non-null "errors"
// field, which Kinde sometimes returns with a success status.
func hasErrorsField(raw []byte) bool {
	var body struct {
		Errors json.RawMessage `json:"errors"`
	}
	_ = json.Unmarshal(raw, &body)
	return len(body.Errors) > 0 && string(body.Errors) != "null"
}

// responseError turns a failed response into a *managementAPIError with
// Kinde's error codes and messages, or the raw body when it has none.
func responseError(status int, raw []byte) *managementAPIError {
	var body struct {
		Errors json.RawMessage `json:"errors"`
	}
	_ = json.Unmarshal(raw, &body)

	apiErr := &managementAPIError{StatusCode: status, Errors: decodeErrorDetails(body.Errors)}
	if len(apiErr.Errors) == 0 && len(bytes.TrimSpace(raw)) > 0 {
		apiErr.Errors = []managementAPIErrorDetail{{Message: strings.TrimSpace(string(raw))}}
	}
	return apiErr
}

// decodeErrorDetails reads Kinde's "errors" field, which is a list of
// {code, message} objects or, on some endpoints, a single one.
func decodeErrorDetails(raw json.RawMessage) []managementAPIErrorDetail {
	var list []managementAPIErrorDetail
	if err := json.Unmarshal(raw, &list); err != nil {
		var single managementAPIErrorDetail
		if err := json.Unmarshal(raw, &single); err != nil {
			return nil
		}
		list = []managementAPIErrorDetail{single}
	}
	return list
}
