// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

func TestResolveClientConfig(t *testing.T) {
	t.Setenv("KINDE_DOMAIN", "https://env.kinde.com")
	t.Setenv("KINDE_AUDIENCE", "https://env.kinde.com/api")
	t.Setenv("KINDE_CLIENT_ID", "env-id")
	t.Setenv("KINDE_CLIENT_SECRET", "env-secret")
	t.Setenv("KINDE_SCOPES", "read:users  read:roles")

	cfg := resolveClientConfig(KindeProviderModel{
		Domain:       types.StringValue("  https://config.kinde.com  "),
		Audience:     types.StringValue("   "),
		ClientID:     types.StringNull(),
		ClientSecret: types.StringUnknown(),
	})

	want := clientConfig{
		Domain:       "https://config.kinde.com",
		Audience:     "https://env.kinde.com/api",
		ClientID:     "env-id",
		ClientSecret: "env-secret",
		Scopes:       []string{"read:users", "read:roles"},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("resolveClientConfig() = %#v, want %#v", cfg, want)
	}
}

func TestNewManagementClientAuthenticatesRequests(t *testing.T) {
	var tokenRequests atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		tokenRequests.Add(1)

		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token request: %v", err)
		}
		wantForm := map[string]string{
			"grant_type":    "client_credentials",
			"client_id":     "test-id",
			"client_secret": "test-secret",
			"audience":      "https://example.kinde.com/api",
			"scope":         "read:organizations",
		}
		for key, want := range wantForm {
			if got := r.PostForm.Get(key); got != want {
				t.Errorf("token request %s = %q, want %q", key, got, want)
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"test-token","token_type":"bearer","expires_in":3600}`))
	})
	mux.HandleFunc("GET /api/v1/organization", func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("Authorization"), "Bearer test-token"; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("code"), "org_123"; got != want {
			t.Errorf("code = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"org_123","name":"Acme"}`))
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client, _, err := newManagementClient(clientConfig{
		Domain:       server.URL + "/",
		Audience:     "https://example.kinde.com/api",
		ClientID:     "test-id",
		ClientSecret: "test-secret",
		Scopes:       []string{"read:organizations"},
	})
	if err != nil {
		t.Fatalf("newManagementClient() error = %v", err)
	}

	for range 2 {
		res, err := client.GetOrganization(context.Background(), management_api.GetOrganizationParams{Code: "org_123"})
		if err != nil {
			t.Fatalf("GetOrganization() error = %v", err)
		}

		organization, ok := res.(*management_api.GetOrganizationResponse)
		if !ok {
			t.Fatalf("GetOrganization() = %T, want *management_api.GetOrganizationResponse", res)
		}
		if got := organization.Name.Or(""); got != "Acme" {
			t.Fatalf("organization name = %q, want %q", got, "Acme")
		}
	}

	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("token requests = %d, want 1 (token should be cached)", got)
	}
}

func TestTokenRequestsTimeOut(t *testing.T) {
	t.Cleanup(func(previous time.Duration) func() {
		return func() { tokenRequestTimeout = previous }
	}(tokenRequestTimeout))
	tokenRequestTimeout = 100 * time.Millisecond

	// The token endpoint never answers until the test ends.
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	client, _, err := newManagementClient(clientConfig{Domain: server.URL, ClientID: "id", ClientSecret: "secret"})
	if err != nil {
		t.Fatalf("newManagementClient() error = %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := client.GetOrganization(context.Background(), management_api.GetOrganizationParams{Code: "org_123"})
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("GetOrganization() error = nil, want a token timeout")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GetOrganization() still blocked on the token request after 5s")
	}
}
