// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

// recordedRequest is a request received by a wireServer.
type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   map[string]any
}

// wireServer answers every API request with one canned response and records
// what the provider sent, to pin down request bodies and response decoding.
type wireServer struct {
	t        *testing.T
	requests []recordedRequest
	status   int
	response string
}

func newWireServer(t *testing.T, status int, response string) (*wireServer, *Clients) {
	t.Helper()

	w := &wireServer{t: t, status: status, response: response}
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth2/token" {
			_, _ = io.WriteString(rw, `{"access_token":"wire-token","token_type":"bearer","expires_in":3600}`)
			return
		}

		recorded := recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &recorded.Body); err != nil {
				t.Errorf("request body is not a JSON object: %s", raw)
			}
		}
		w.requests = append(w.requests, recorded)

		rw.WriteHeader(w.status)
		_, _ = io.WriteString(rw, w.response)
	}))
	t.Cleanup(server.Close)

	management, httpClient, err := newManagementClient(clientConfig{
		Domain: server.URL, Audience: "aud", ClientID: "id", ClientSecret: "secret",
	})
	if err != nil {
		t.Fatalf("newManagementClient() error = %v", err)
	}

	return w, &Clients{Management: management, HTTP: httpClient}
}

func (w *wireServer) only() recordedRequest {
	w.t.Helper()
	if len(w.requests) != 1 {
		w.t.Fatalf("got %d requests, want 1: %+v", len(w.requests), w.requests)
	}
	return w.requests[0]
}

func jsonObject(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("invalid JSON %s: %v", raw, err)
	}
	return out
}

func TestManagementHTTPErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		response   string
		wantStatus int
		wantCode   string
	}{
		{"error status with error list", 400, `{"errors":[{"code":"USER_NOT_IN_ORGANIZATION","message":"no"}]}`, 400, "USER_NOT_IN_ORGANIZATION"},
		{"error status with single error", 404, `{"errors":{"code":"ROLE_INVALID","message":"no"}}`, 404, "ROLE_INVALID"},
		{"success status carrying errors", 200, `{"errors":[{"code":"INVALID_PERMISSION_ID"}]}`, 200, "INVALID_PERMISSION_ID"},
		{"error status without a body", 500, ``, 500, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, clients := newWireServer(t, tt.status, tt.response)

			req, err := clients.HTTP.NewRequest(context.Background(), http.MethodGet, "/api/v1/anything", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = clients.HTTP.DoRequest(req, nil)
			if err == nil {
				t.Fatal("DoRequest() error = nil, want an error")
			}
			if !hasStatusCode(err, tt.wantStatus) {
				t.Errorf("hasStatusCode(%d) = false for %v", tt.wantStatus, err)
			}
			if tt.wantCode != "" && !containsAnyErrorCode(err, tt.wantCode) {
				t.Errorf("containsAnyErrorCode(%q) = false for %v", tt.wantCode, err)
			}
		})
	}
}

func TestListApplicationConnectionsDecodesFlatEntries(t *testing.T) {
	wire, clients := newWireServer(t, 200, `{"code":"OK","connections":[{"id":"conn_1","name":"google","display_name":"Google","strategy":"oauth2:google"}]}`)

	got, err := listApplicationConnections(context.Background(), clients.HTTP, "app_1")
	if err != nil {
		t.Fatal(err)
	}

	want := []listedConnection{{ID: "conn_1", Name: "google", DisplayName: "Google", Strategy: "oauth2:google"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("connections = %+v, want %+v", got, want)
	}
	if req := wire.only(); req.Method != http.MethodGet || req.Path != "/api/v1/applications/app_1/connections" {
		t.Fatalf("request = %s %s", req.Method, req.Path)
	}
}

func TestPermissionCreateSendsEveryFieldAndReturnsID(t *testing.T) {
	wire, clients := newWireServer(t, 200, `{"code":"OK","permission":{"id":"perm_1"}}`)
	r := &PermissionResource{client: clients.Management, http: clients.HTTP}

	got, err := r.createPermission(context.Background(), expandPermissionPayload(PermissionResourceModel{
		Name: types.StringValue("Read"), Key: types.StringValue("read"), Description: types.StringNull(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "perm_1" {
		t.Fatalf("ID = %q, want perm_1", got.ID)
	}

	req := wire.only()
	want := jsonObject(t, `{"name":"Read","key":"read","description":""}`)
	if req.Method != http.MethodPost || req.Path != "/api/v1/permissions" || !reflect.DeepEqual(req.Body, want) {
		t.Fatalf("request = %s %s %v, want POST /api/v1/permissions %v", req.Method, req.Path, req.Body, want)
	}
}

func TestUserCreateSendsLegacyPayload(t *testing.T) {
	wire, clients := newWireServer(t, 200, `{"id":"kp_1","created":true}`)
	r := &UserResource{client: clients.Management, http: clients.HTTP}

	id, err := r.createUser(context.Background(), createUserPayload{
		Profile:    userProfilePayload{GivenName: "Ada"},
		OrgCode:    "org_1",
		Identities: []userIdentityPayload{{Type: "email", Details: map[string]string{"email": "ada@example.com"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != "kp_1" {
		t.Fatalf("ID = %q, want kp_1", id)
	}

	want := jsonObject(t, `{
		"profile": {"given_name": "Ada", "family_name": ""},
		"identities": [{"type": "email", "details": {"email": "ada@example.com"}}],
		"org_code": "org_1"
	}`)
	if req := wire.only(); req.Path != "/api/v1/user" || !reflect.DeepEqual(req.Body, want) {
		t.Fatalf("request = %s %v, want /api/v1/user %v", req.Path, req.Body, want)
	}
}

func TestUserGetKeepsTimestampFormat(t *testing.T) {
	_, clients := newWireServer(t, 200, `{"id":"kp_1","first_name":"Ada","created_on":"2026-01-02T03:04:05.123456+00:00","updated_on":"2026-01-03T00:00:00Z"}`)
	r := &UserResource{client: clients.Management, http: clients.HTTP}

	user, err := r.getUser(context.Background(), "kp_1")
	if err != nil {
		t.Fatal(err)
	}

	// The legacy SDK decoded these into time.Time and stored String().
	if got, want := user.CreatedOn.UTC().String(), "2026-01-02 03:04:05.123456 +0000 UTC"; got != want {
		t.Errorf("created_on = %q, want %q", got, want)
	}
	if got, want := user.UpdatedOn.String(), "2026-01-03 00:00:00 +0000 UTC"; got != want {
		t.Errorf("updated_on = %q, want %q", got, want)
	}
}

func TestUserAddPhoneIdentitySendsNationalNumber(t *testing.T) {
	wire, clients := newWireServer(t, 200, `{"code":"OK","identity":{"id":"id_1"}}`)
	r := &UserResource{client: clients.Management, http: clients.HTTP}

	if err := r.addIdentity(context.Background(), "kp_1", "phone", "+61412345678"); err != nil {
		t.Fatal(err)
	}

	want := jsonObject(t, `{"type":"phone","value":"412345678","phone_country_id":"au"}`)
	if req := wire.only(); req.Path != "/api/v1/users/kp_1/identities" || !reflect.DeepEqual(req.Body, want) {
		t.Fatalf("request = %s %v, want %v", req.Path, req.Body, want)
	}

	if err := r.addIdentity(context.Background(), "kp_1", "phone", "12345"); err == nil {
		t.Fatal("addIdentity() with an invalid number error = nil")
	}
}

func TestApplicationUpdateLeavesOutEmptySettings(t *testing.T) {
	wire, clients := newWireServer(t, 200, `{}`)
	r := &ApplicationResource{client: clients.Management}

	err := r.updateApplication(context.Background(), "app_1", types.StringNull(), types.StringValue("https://example.com"), nil, []string{"https://example.com/callback"})
	if err != nil {
		t.Fatal(err)
	}

	want := jsonObject(t, `{"homepage_uri":"https://example.com","redirect_uris":["https://example.com/callback"]}`)
	if req := wire.only(); req.Method != http.MethodPatch || req.Path != "/api/v1/applications/app_1" || !reflect.DeepEqual(req.Body, want) {
		t.Fatalf("request = %s %s %v, want PATCH /api/v1/applications/app_1 %v", req.Method, req.Path, req.Body, want)
	}
}

func TestApplicationUpdateSendsEmptyURIListsToClearThem(t *testing.T) {
	wire, clients := newWireServer(t, 200, `{}`)
	r := &ApplicationResource{client: clients.Management}

	err := r.updateApplication(context.Background(), "app_1", types.StringNull(), types.StringNull(), []string{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := jsonObject(t, `{"logout_uris":[]}`)
	if req := wire.only(); req.Method != http.MethodPatch || req.Path != "/api/v1/applications/app_1" || !reflect.DeepEqual(req.Body, want) {
		t.Fatalf("request = %s %s %v, want PATCH /api/v1/applications/app_1 %v", req.Method, req.Path, req.Body, want)
	}
}

func TestURIListToSend(t *testing.T) {
	ctx := context.Background()
	urls := func(values ...string) types.List {
		// A nil slice would make a null list, not an empty one.
		list, diags := types.ListValueFrom(ctx, types.StringType, append([]string{}, values...))
		if diags.HasError() {
			t.Fatal(diags)
		}
		return list
	}
	null := types.ListNull(types.StringType)
	unknown := types.ListUnknown(types.StringType)

	tests := []struct {
		name           string
		planned, prior types.List
		want           []string
	}{
		{"set list is sent", urls("https://a"), null, []string{"https://a"}},
		{"changed list is sent", urls("https://b"), urls("https://a"), []string{"https://b"}},
		{"empty list is sent empty", urls(), urls("https://a"), []string{}},
		{"empty list is sent empty when none was set", urls(), null, []string{}},
		{"removed list is sent empty", null, urls("https://a"), []string{}},
		{"list never set is left out", null, null, nil},
		{"unknown list is left out", unknown, urls("https://a"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := uriListToSend(ctx, tt.planned, tt.prior)
			if diags.HasError() {
				t.Fatal(diags)
			}
			if !reflect.DeepEqual(got, tt.want) || (got == nil) != (tt.want == nil) {
				t.Fatalf("uriListToSend() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

// Update has to send a URI list the configuration removed or emptied, even
// when nothing else changed. Kinde clears a list an update leaves out only
// while it still clears omitted lists, and then only if an update is sent.
func TestApplicationUpdateClearsRemovedURIs(t *testing.T) {
	ctx := context.Background()
	var schemaResp resource.SchemaResponse
	(&ApplicationResource{}).Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	urls := func(values ...string) types.List {
		// A nil slice would make a null list, not an empty one.
		list, diags := types.ListValueFrom(ctx, types.StringType, append([]string{}, values...))
		if diags.HasError() {
			t.Fatal(diags)
		}
		return list
	}
	model := func(homepage types.String, logout, redirect types.List) applicationResourceModel {
		return applicationResourceModel{
			ID: types.StringValue("app_1"), Name: types.StringValue("App"), Type: types.StringValue("reg"),
			ClientID: types.StringValue("client"), ClientSecret: types.StringValue("secret"),
			LoginURI: types.StringNull(), HomepageURI: homepage, LogoutURIs: logout, RedirectURIs: redirect,
		}
	}
	null := types.ListNull(types.StringType)
	prior := model(types.StringNull(), urls("https://example.com/logout"), urls("https://example.com/callback"))

	tests := []struct {
		name        string
		prior, plan applicationResourceModel
		want        string
	}{
		{
			name:  "removed callback URIs",
			prior: prior,
			plan:  model(types.StringNull(), urls("https://example.com/logout"), null),
			want:  `{"logout_uris":["https://example.com/logout"],"redirect_uris":[]}`,
		},
		{
			name:  "emptied logout URIs",
			prior: prior,
			plan:  model(types.StringNull(), urls(), urls("https://example.com/callback")),
			want:  `{"logout_uris":[],"redirect_uris":["https://example.com/callback"]}`,
		},
		{
			name:  "URI lists never set",
			prior: model(types.StringNull(), null, null),
			plan:  model(types.StringValue("https://example.com"), null, null),
			want:  `{"homepage_uri":"https://example.com"}`,
		},
		// Nothing else is sent, so these need an update for the list alone.
		{
			name:  "only change is removed callback URIs",
			prior: model(types.StringNull(), null, urls("https://example.com/callback")),
			plan:  model(types.StringNull(), null, null),
			want:  `{"redirect_uris":[]}`,
		},
		{
			name:  "only change is emptied logout URIs",
			prior: model(types.StringNull(), urls("https://example.com/logout"), null),
			plan:  model(types.StringNull(), urls(), null),
			want:  `{"logout_uris":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wire, clients := newWireServer(t, 200, `{}`)
			r := &ApplicationResource{client: clients.Management}

			state := tfsdk.State{Schema: schemaResp.Schema}
			if diags := state.Set(ctx, &tt.prior); diags.HasError() {
				t.Fatal(diags)
			}
			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			if diags := plan.Set(ctx, &tt.plan); diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

			r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}

			want := jsonObject(t, tt.want)
			if req := wire.only(); req.Method != http.MethodPatch || req.Path != "/api/v1/applications/app_1" || !reflect.DeepEqual(req.Body, want) {
				t.Fatalf("request = %s %s %v, want PATCH /api/v1/applications/app_1 %v", req.Method, req.Path, req.Body, want)
			}
		})
	}
}

// An application created with an empty URI list in its configuration, such
// as one replacing an imported application, has the list sent so that it
// starts empty.
func TestApplicationCreateSendsEmptyURIList(t *testing.T) {
	ctx := context.Background()
	var schemaResp resource.SchemaResponse
	(&ApplicationResource{}).Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	wire, clients := newWireServer(t, 200, `{"application":{"id":"app_1","client_id":"client","client_secret":"secret"}}`)
	r := &ApplicationResource{client: clients.Management}

	empty, diags := types.ListValueFrom(ctx, types.StringType, []string{})
	if diags.HasError() {
		t.Fatal(diags)
	}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, &applicationResourceModel{
		ID: types.StringUnknown(), Name: types.StringValue("App"), Type: types.StringValue("reg"),
		ClientID: types.StringUnknown(), ClientSecret: types.StringUnknown(),
		LoginURI: types.StringNull(), HomepageURI: types.StringNull(),
		LogoutURIs: types.ListNull(types.StringType), RedirectURIs: empty,
	}); diags.HasError() {
		t.Fatal(diags)
	}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}

	if len(wire.requests) != 2 {
		t.Fatalf("got %d requests, want a create and an update: %+v", len(wire.requests), wire.requests)
	}
	want := jsonObject(t, `{"redirect_uris":[]}`)
	if req := wire.requests[1]; req.Method != http.MethodPatch || req.Path != "/api/v1/applications/app_1" || !reflect.DeepEqual(req.Body, want) {
		t.Fatalf("request = %s %s %v, want PATCH /api/v1/applications/app_1 %v", req.Method, req.Path, req.Body, want)
	}
}

func TestSuccessStatusTransportAcceptsAnySuccess(t *testing.T) {
	// CreateRole is documented as 201 Created; Kinde answering 200 must
	// still decode.
	_, clients := newWireServer(t, 200, `{"code":"OK","role":{"id":"role_1"}}`)
	created, err := expectResponse[*management_api.CreateRolesResponse](clients.Management.CreateRole(context.Background(),
		management_api.NewOptCreateRoleReq(management_api.CreateRoleReq{Name: management_api.NewOptString("Admin")}),
	))
	if err != nil {
		t.Fatalf("CreateRole() error = %v", err)
	}
	if got := created.Role.Value.ID.Value; got != "role_1" {
		t.Fatalf("role ID = %q, want role_1", got)
	}

	// DeleteRole is documented as 200 OK; a 204 or a 200 with no body must
	// succeed.
	for _, status := range []int{http.StatusNoContent, http.StatusOK} {
		_, clients = newWireServer(t, status, ``)
		if _, err := expectResponse[*management_api.SuccessResponse](clients.Management.DeleteRole(context.Background(), management_api.DeleteRoleParams{RoleID: "role_1"})); err != nil {
			t.Fatalf("DeleteRole() with an empty %d error = %v", status, err)
		}
	}
}

func TestManagementClientRejectsSuccessWithErrors(t *testing.T) {
	// Kinde sometimes rejects a request with 200 and an errors body; the
	// generated client must not report it as a success.
	_, clients := newWireServer(t, 200, `{"code":"OK","errors":[{"code":"ROLE_KEY_EXISTS","message":"Key already in use"}]}`)
	_, err := expectResponse[*management_api.CreateRolesResponse](clients.Management.CreateRole(context.Background(),
		management_api.NewOptCreateRoleReq(management_api.CreateRoleReq{Name: management_api.NewOptString("Admin")}),
	))
	if !containsAnyErrorCode(err, "ROLE_KEY_EXISTS") {
		t.Fatalf("CreateRole() error = %v, want ROLE_KEY_EXISTS", err)
	}
}

func TestListConnectionsFollowsPages(t *testing.T) {
	// Kinde pages connections by ID: has_more says another page exists,
	// starting_after asks for the page after the given connection.
	pages := map[string]string{
		"":       `{"code":"OK","has_more":true,"connections":[{"id":"conn_1","name":"one"},{"id":"conn_2","name":"two"}]}`,
		"conn_2": `{"code":"OK","has_more":false,"connections":[{"id":"conn_3","name":"three"}]}`,
	}
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth2/token" {
			_, _ = io.WriteString(rw, `{"access_token":"wire-token","token_type":"bearer","expires_in":3600}`)
			return
		}
		queries = append(queries, r.URL.RawQuery)
		_, _ = io.WriteString(rw, pages[r.URL.Query().Get("starting_after")])
	}))
	t.Cleanup(server.Close)

	_, httpClient, err := newManagementClient(clientConfig{Domain: server.URL, ClientID: "id", ClientSecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}

	got, err := listConnections(context.Background(), httpClient)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, connection := range got {
		ids = append(ids, connection.ID)
	}
	if want := []string{"conn_1", "conn_2", "conn_3"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("connection IDs = %v, want %v", ids, want)
	}
	if want := []string{"page_size=100", "page_size=100&starting_after=conn_2"}; !reflect.DeepEqual(queries, want) {
		t.Fatalf("queries = %v, want %v", queries, want)
	}
}

func TestGetAPIDecodesNullScopes(t *testing.T) {
	// Kinde returns "scopes": null for an API without scopes, which the
	// generated client cannot decode.
	wire, clients := newWireServer(t, 200, `{"code":"OK","api":{"id":"api_1","name":"Orders","audience":"https://orders",
		"is_management_api":false,"scopes":null,
		"applications":[{"id":"app_1","name":"DCR app","type":"Dynamic client registration","is_active":true}]}}`)

	api, err := getAPI(context.Background(), clients.HTTP, "api_1")
	if err != nil {
		t.Fatalf("getAPI() error = %v", err)
	}

	want := kindeAPI{ID: "api_1", Name: "Orders", Audience: "https://orders", Applications: []kindeAPIApplication{{ID: "app_1", IsActive: true}}}
	if !reflect.DeepEqual(api, want) {
		t.Fatalf("api = %+v, want %+v", api, want)
	}
	if req := wire.only(); req.Method != http.MethodGet || req.Path != "/api/v1/apis/api_1" {
		t.Fatalf("request = %s %s", req.Method, req.Path)
	}
}

func TestManagementClientKeepsKindeErrors(t *testing.T) {
	// GetOrganizationUserRoles documents no 400 response, so without
	// responseTransport the generated client would drop the body and the
	// error code with it.
	_, clients := newWireServer(t, 400, `{"errors":[{"code":"USER_NOT_IN_ORGANIZATION","message":"User is not in organization"}]}`)
	_, err := organizationMemberships{client: clients.Management}.getUserRoles(context.Background(), "org_1", "kp_1")
	if !isUserNotInOrganizationError(err) || !hasStatusCode(err, http.StatusBadRequest) {
		t.Fatalf("getUserRoles() error = %v, want a 400 USER_NOT_IN_ORGANIZATION error", err)
	}

	// A documented error status is reported the same way.
	_, clients = newWireServer(t, 404, `{"errors":[{"code":"USER_NOT_FOUND","message":"No user"}]}`)
	err = (&UserResource{client: clients.Management}).deleteUser(context.Background(), "kp_1")
	if !isNotFoundError(err) || !containsAnyErrorCode(err, "USER_NOT_FOUND") {
		t.Fatalf("deleteUser() error = %v, want a 404 USER_NOT_FOUND error", err)
	}

	// An error without Kinde's errors field keeps the body as the message.
	_, clients = newWireServer(t, 502, `Bad Gateway`)
	err = (&UserResource{client: clients.Management}).deleteUser(context.Background(), "kp_1")
	if !hasStatusCode(err, http.StatusBadGateway) || !containsAnyErrorCode(err, "Bad Gateway") {
		t.Fatalf("deleteUser() error = %v, want a 502 with the body", err)
	}
}

func TestGetAPIWithoutAPIIsNotNotFound(t *testing.T) {
	// A success without an API must not read as a deletion, which would
	// remove the API from state.
	_, clients := newWireServer(t, 200, `{"code":"OK"}`)

	_, err := getAPI(context.Background(), clients.HTTP, "api_1")
	if err == nil || isNotFoundError(err) {
		t.Fatalf("getAPI() error = %v, want an error that is not a not-found", err)
	}
}
