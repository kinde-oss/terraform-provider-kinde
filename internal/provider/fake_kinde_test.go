// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// fakeKinde is an in-memory stand-in for the Kinde Management API, used to
// run Terraform against the provider without a real Kinde business. It models
// only the behaviour the provider relies on.
type fakeKinde struct {
	t      *testing.T
	server *httptest.Server
	mux    *http.ServeMux

	mu            sync.Mutex
	nextID        int
	organizations map[string]map[string]any
	// writeOnly records settings Kinde accepts but never returns, keyed by
	// object ID then field, so tests can assert what was sent.
	writeOnly map[string]map[string]any
}

func newFakeKinde(t *testing.T) *fakeKinde {
	t.Helper()

	f := &fakeKinde{
		t:             t,
		mux:           http.NewServeMux(),
		organizations: map[string]map[string]any{},
		writeOnly:     map[string]map[string]any{},
	}

	f.mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": "fake-token",
			"token_type":   "bearer",
			"expires_in":   3600,
		})
	})
	f.registerOrganizations()

	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth2/token" && r.Header.Get("Authorization") != "Bearer fake-token" {
			writeJSON(w, http.StatusUnauthorized, errorBody("UNAUTHORIZED", "missing bearer token"))
			return
		}
		f.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.server.Close)

	return f
}

// providerConfig returns a provider block pointing at the fake server. It is
// explicit so KINDE_* variables set for real acceptance tests are ignored.
func (f *fakeKinde) providerConfig() string {
	return fmt.Sprintf(`
provider "kinde" {
  domain        = %[1]q
  audience      = "%[1]s/api"
  client_id     = "fake-client"
  client_secret = "fake-secret"
}
`, f.server.URL)
}

func (f *fakeKinde) newID(prefix string) string {
	f.nextID++
	return fmt.Sprintf("%s_%04d", prefix, f.nextID)
}

func (f *fakeKinde) recordWriteOnly(id, field string, value any) {
	if f.writeOnly[id] == nil {
		f.writeOnly[id] = map[string]any{}
	}
	f.writeOnly[id][field] = value
}

// writeOnlyValue returns a setting recorded by recordWriteOnly.
func (f *fakeKinde) writeOnlyValue(id, field string) (any, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, ok := f.writeOnly[id][field]
	return value, ok
}

func (f *fakeKinde) registerOrganizations() {
	f.mux.HandleFunc("POST /api/v1/organization", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if !readJSON(w, r, &body) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		code := f.newID("org")
		f.organizations[code] = map[string]any{
			"code":                       code,
			"name":                       body["name"],
			"handle":                     body["handle"],
			"is_default":                 false,
			"external_id":                nil,
			"is_auto_membership_enabled": false,
			"allowed_domains":            []any{},
			"theme_code":                 "light",
			"color_scheme":               "light",
			"created_on":                 "2026-11-30T01:02:03.456789+00:00",
			"is_allow_registrations":     nil,
			"sender_name":                nil,
			"sender_email":               nil,
			"is_suspended":               false,
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"code":         "OK",
			"message":      "Success",
			"organization": map[string]any{"code": code},
		})
	})

	f.mux.HandleFunc("GET /api/v1/organization", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		org, ok := f.organizations[r.URL.Query().Get("code")]
		if !ok {
			writeJSON(w, http.StatusNotFound, errorBody("ORGANIZATION_INVALID", "organization not found"))
			return
		}
		writeJSON(w, http.StatusOK, org)
	})

	f.mux.HandleFunc("PATCH /api/v1/organization/{code}", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if !readJSON(w, r, &body) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		code := r.PathValue("code")
		org, ok := f.organizations[code]
		if !ok {
			writeJSON(w, http.StatusNotFound, errorBody("ORGANIZATION_INVALID", "organization not found"))
			return
		}

		for field, value := range body {
			switch field {
			case "background_color", "button_color", "button_text_color", "link_color",
				"background_color_dark", "button_color_dark", "button_text_color_dark", "link_color_dark":
				org[field] = map[string]any{"raw": value, "hex": value, "hsl": "hsl(0, 0%, 0%)"}
			case "theme_code":
				org["theme_code"] = value
				org["color_scheme"] = map[string]string{"light": "light", "dark": "dark", "user_preference": "light dark"}[fmt.Sprint(value)]
			case "is_auto_join_domain_list", "is_enable_advanced_orgs", "is_enforce_mfa":
				f.recordWriteOnly(code, field, value)
			default:
				org[field] = value
			}
		}

		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	})

	f.mux.HandleFunc("DELETE /api/v1/organization/{code}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		code := r.PathValue("code")
		if _, ok := f.organizations[code]; !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"errors": map[string]any{"code": "ORGANIZATION_INVALID", "message": "organization not found"}})
			return
		}
		delete(f.organizations, code)
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("INVALID_JSON", err.Error()))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func errorBody(code, message string) map[string]any {
	return map[string]any{"errors": []any{map[string]any{"code": code, "message": message}}}
}
