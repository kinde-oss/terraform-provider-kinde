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
	apis          map[string]*fakeAPI
	connections   map[string]map[string]any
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
		apis:          map[string]*fakeAPI{},
		connections:   map[string]map[string]any{},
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
	f.registerAPIs()
	f.registerConnections()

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

// fakeAPI is an API with its scopes, the applications that can be
// authorized for it, and the scopes granted to each application.
type fakeAPI struct {
	id           string
	scopes       []map[string]any
	applications map[string]bool                // application ID -> authorized
	grants       map[string]map[string]struct{} // application ID -> scope IDs
}

// seedAPI adds an API and applications that exist outside Terraform.
func (f *fakeKinde) seedAPI(apiID string, applicationIDs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	api := &fakeAPI{id: apiID, applications: map[string]bool{}, grants: map[string]map[string]struct{}{}}
	for _, id := range applicationIDs {
		api.applications[id] = false
	}
	f.apis[apiID] = api
}

func (api *fakeAPI) scope(id string) (int, map[string]any) {
	for i, scope := range api.scopes {
		if scope["id"] == id {
			return i, scope
		}
	}
	return -1, nil
}

func (f *fakeKinde) registerAPIs() {
	// withAPI runs handler with the API named in the path, under the lock.
	withAPI := func(handler func(w http.ResponseWriter, r *http.Request, api *fakeAPI)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()

			api, ok := f.apis[r.PathValue("api_id")]
			if !ok {
				writeJSON(w, http.StatusNotFound, errorBody("API_INVALID", "API not found"))
				return
			}
			handler(w, r, api)
		}
	}
	// withAuthorizedApplication also requires the application in the path to
	// be authorized for the API, as Kinde does for application scopes.
	withAuthorizedApplication := func(handler func(w http.ResponseWriter, r *http.Request, api *fakeAPI, applicationID string)) http.HandlerFunc {
		return withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
			applicationID := r.PathValue("application_id")
			if !api.applications[applicationID] {
				writeJSON(w, http.StatusBadRequest, errorBody("APPLICATION_NOT_AUTHORIZED", "application is not authorized for this API"))
				return
			}
			handler(w, r, api, applicationID)
		})
	}

	f.mux.HandleFunc("GET /api/v1/apis/{api_id}", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		applications := []any{}
		for id, authorized := range api.applications {
			applications = append(applications, map[string]any{
				"id": id, "name": id, "type": "Machine to machine (M2M)", "is_active": authorized,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "api": map[string]any{
			"id": api.id, "name": api.id, "audience": "https://" + api.id, "is_management_api": false,
			"scopes": api.scopes, "applications": applications,
		}})
	}))

	f.mux.HandleFunc("PATCH /api/v1/apis/{api_id}/applications", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		var body struct {
			Applications []struct {
				ID        string `json:"id"`
				Operation string `json:"operation"`
			} `json:"applications"`
		}
		if !readJSON(w, r, &body) {
			return
		}

		connected, disconnected := []string{}, []string{}
		for _, application := range body.Applications {
			if _, ok := api.applications[application.ID]; !ok {
				writeJSON(w, http.StatusBadRequest, errorBody("APPLICATION_INVALID", "unknown application"))
				return
			}
			authorize := application.Operation != "delete"
			api.applications[application.ID] = authorize
			if authorize {
				connected = append(connected, application.ID)
			} else {
				disconnected = append(disconnected, application.ID)
				delete(api.grants, application.ID)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"code": "OK", "message": "Success",
			"applications_connected": connected, "applications_disconnected": disconnected,
		})
	}))

	f.mux.HandleFunc("GET /api/v1/apis/{api_id}/scopes", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "scopes": api.scopes})
	}))

	f.mux.HandleFunc("POST /api/v1/apis/{api_id}/scopes", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		var body struct {
			Key         string `json:"key"`
			Description string `json:"description"`
		}
		if !readJSON(w, r, &body) {
			return
		}

		id := f.newID("scope")
		api.scopes = append(api.scopes, map[string]any{"id": id, "key": body.Key, "description": body.Description})
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success", "scope": map[string]any{"id": id}})
	}))

	f.mux.HandleFunc("GET /api/v1/apis/{api_id}/scopes/{scope_id}", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		_, scope := api.scope(r.PathValue("scope_id"))
		if scope == nil {
			writeJSON(w, http.StatusNotFound, errorBody("SCOPE_INVALID", "scope not found"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "scope": scope})
	}))

	f.mux.HandleFunc("PATCH /api/v1/apis/{api_id}/scopes/{scope_id}", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		var body struct {
			Description string `json:"description"`
		}
		if !readJSON(w, r, &body) {
			return
		}

		_, scope := api.scope(r.PathValue("scope_id"))
		if scope == nil {
			writeJSON(w, http.StatusNotFound, errorBody("SCOPE_INVALID", "scope not found"))
			return
		}
		scope["description"] = body.Description
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	}))

	f.mux.HandleFunc("DELETE /api/v1/apis/{api_id}/scopes/{scope_id}", withAPI(func(w http.ResponseWriter, r *http.Request, api *fakeAPI) {
		i, _ := api.scope(r.PathValue("scope_id"))
		if i < 0 {
			writeJSON(w, http.StatusNotFound, errorBody("SCOPE_INVALID", "scope not found"))
			return
		}
		api.scopes = append(api.scopes[:i], api.scopes[i+1:]...)
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	}))

	f.mux.HandleFunc("GET /api/v1/apis/{api_id}/applications/{application_id}/scopes", withAuthorizedApplication(func(w http.ResponseWriter, r *http.Request, api *fakeAPI, applicationID string) {
		granted := []map[string]any{}
		for _, scope := range api.scopes {
			if _, ok := api.grants[applicationID][scope["id"].(string)]; ok {
				granted = append(granted, scope)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "scopes": granted})
	}))

	f.mux.HandleFunc("POST /api/v1/apis/{api_id}/applications/{application_id}/scopes/{scope_id}", withAuthorizedApplication(func(w http.ResponseWriter, r *http.Request, api *fakeAPI, applicationID string) {
		scopeID := r.PathValue("scope_id")
		if _, scope := api.scope(scopeID); scope == nil {
			writeJSON(w, http.StatusBadRequest, errorBody("SCOPE_INVALID", "scope not found"))
			return
		}
		if api.grants[applicationID] == nil {
			api.grants[applicationID] = map[string]struct{}{}
		}
		api.grants[applicationID][scopeID] = struct{}{}
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	}))

	f.mux.HandleFunc("DELETE /api/v1/apis/{api_id}/applications/{application_id}/scopes/{scope_id}", withAuthorizedApplication(func(w http.ResponseWriter, r *http.Request, api *fakeAPI, applicationID string) {
		delete(api.grants[applicationID], r.PathValue("scope_id"))
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	}))
}

func (f *fakeKinde) registerConnections() {
	// recordOptions keeps the options Kinde was sent; it never returns them.
	recordOptions := func(id string, body map[string]any) {
		if options, ok := body["options"].(map[string]any); ok {
			f.recordWriteOnly(id, "options", options)
		}
	}

	f.mux.HandleFunc("POST /api/v1/connections", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if !readJSON(w, r, &body) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		id := f.newID("conn")
		f.connections[id] = map[string]any{
			"id": id, "name": body["name"], "display_name": body["display_name"], "strategy": body["strategy"],
		}
		recordOptions(id, body)
		writeJSON(w, http.StatusCreated, map[string]any{"code": "OK", "message": "Success", "connection": map[string]any{"id": id}})
	})

	f.mux.HandleFunc("GET /api/v1/connections/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		connection, ok := f.connections[r.PathValue("id")]
		if !ok {
			writeJSON(w, http.StatusNotFound, errorBody("CONNECTION_INVALID", "connection not found"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success", "connection": connection})
	})

	f.mux.HandleFunc("PATCH /api/v1/connections/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if !readJSON(w, r, &body) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		id := r.PathValue("id")
		connection, ok := f.connections[id]
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"errors": map[string]any{"code": "CONNECTION_INVALID"}})
			return
		}
		for _, field := range []string{"name", "display_name"} {
			if value, ok := body[field]; ok {
				connection[field] = value
			}
		}
		recordOptions(id, body)
		writeJSON(w, http.StatusOK, map[string]any{"code": "OK", "message": "Success"})
	})

	f.mux.HandleFunc("DELETE /api/v1/connections/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		id := r.PathValue("id")
		if _, ok := f.connections[id]; !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"errors": map[string]any{"code": "CONNECTION_INVALID"}})
			return
		}
		delete(f.connections, id)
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
