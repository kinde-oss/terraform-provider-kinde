// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
)

// managementAPIError is a non-success response from the official Management
// API client. The generated client returns documented error statuses (400,
// 403, 429, ...) as typed responses rather than errors; this turns them back
// into an error that isNotFoundError and containsAnyErrorCode understand.
type managementAPIError struct {
	StatusCode int
	Response   string
	Errors     []managementAPIErrorDetail
}

type managementAPIErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *managementAPIError) Error() string {
	var b strings.Builder

	if e.StatusCode != 0 {
		fmt.Fprintf(&b, "unexpected status code: %d", e.StatusCode)
	} else {
		fmt.Fprintf(&b, "unexpected response: %s", e.Response)
	}

	for _, detail := range e.Errors {
		switch {
		case detail.Code != "" && detail.Message != "":
			fmt.Fprintf(&b, ", %s: %s", detail.Code, detail.Message)
		case detail.Code != "":
			fmt.Fprintf(&b, ", %s", detail.Code)
		case detail.Message != "":
			fmt.Fprintf(&b, ", %s", detail.Message)
		}
	}

	return b.String()
}

// expectResponse returns res as T when the call succeeded with that response
// type, and otherwise the error, or a *managementAPIError for a documented
// error response.
func expectResponse[T any](res any, err error) (T, error) {
	var zero T

	if err != nil {
		return zero, err
	}
	if value, ok := res.(T); ok {
		return value, nil
	}

	return zero, newManagementAPIError(res)
}

// responseStatusSuffixes maps the suffixes ogen gives per-status response
// types to their HTTP status codes.
var responseStatusSuffixes = []struct {
	suffix string
	status int
}{
	{"BadRequest", http.StatusBadRequest},
	{"Unauthorized", http.StatusUnauthorized},
	{"Forbidden", http.StatusForbidden},
	{"NotFoundResponse", http.StatusNotFound},
	{"NotFound", http.StatusNotFound},
	{"Conflict", http.StatusConflict},
	{"TooManyRequests", http.StatusTooManyRequests},
	{"InternalServerError", http.StatusInternalServerError},
}

func newManagementAPIError(res any) *managementAPIError {
	apiErr := &managementAPIError{Response: fmt.Sprintf("%T", res)}

	value := reflect.ValueOf(res)
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return apiErr
		}
		value = value.Elem()
	}

	name := value.Type().Name()
	for _, candidate := range responseStatusSuffixes {
		if strings.HasSuffix(name, candidate.suffix) {
			apiErr.StatusCode = candidate.status
			break
		}
	}

	if value.Kind() == reflect.Struct {
		apiErr.Errors = errorDetails(value.FieldByName("Errors"))
	}

	return apiErr
}

// errorDetails reads the code and message of each entry in an ogen "errors"
// field, which is either a slice of error objects or an optional single one.
func errorDetails(field reflect.Value) []managementAPIErrorDetail {
	if !field.IsValid() {
		return nil
	}

	if field.Kind() == reflect.Struct && field.FieldByName("Set").IsValid() {
		if !field.FieldByName("Set").Bool() {
			return nil
		}
		field = field.FieldByName("Value")
	}

	var entries []reflect.Value
	switch field.Kind() {
	case reflect.Slice:
		for i := range field.Len() {
			entries = append(entries, field.Index(i))
		}
	case reflect.Struct:
		entries = append(entries, field)
	}

	details := make([]managementAPIErrorDetail, 0, len(entries))
	for _, entry := range entries {
		details = append(details, managementAPIErrorDetail{
			Code:    optStringField(entry, "Code"),
			Message: optStringField(entry, "Message"),
		})
	}

	return details
}

func optStringField(value reflect.Value, name string) string {
	field := value.FieldByName(name)
	if !field.IsValid() || field.Kind() != reflect.Struct {
		return ""
	}
	if set := field.FieldByName("Set"); !set.IsValid() || !set.Bool() {
		return ""
	}
	if inner := field.FieldByName("Value"); inner.IsValid() && inner.Kind() == reflect.String {
		return inner.String()
	}
	return ""
}
