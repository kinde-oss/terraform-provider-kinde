// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
	"github.com/nxt-fwd/kinde-go"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// Clients is the provider data handed to every resource and data source.
//
// Resources are being moved one at a time from the community nxt-fwd/kinde-go
// SDK (Legacy) to the official kinde-oss/kinde-go Management API client
// (Management). Both authenticate with the same M2M credentials.
type Clients struct {
	Legacy     *kinde.Client
	Management *management_api.Client
}

// clientConfig holds the resolved M2M credentials for the Kinde Management API.
type clientConfig struct {
	Domain       string
	Audience     string
	ClientID     string
	ClientSecret string
	Scopes       []string
}

// resolveClientConfig takes each value from the provider configuration when
// it is set and not blank, and otherwise from its KINDE_* environment variable.
func resolveClientConfig(data KindeProviderModel) clientConfig {
	return clientConfig{
		Domain:       configOrEnv(data.Domain, "KINDE_DOMAIN"),
		Audience:     configOrEnv(data.Audience, "KINDE_AUDIENCE"),
		ClientID:     configOrEnv(data.ClientID, "KINDE_CLIENT_ID"),
		ClientSecret: configOrEnv(data.ClientSecret, "KINDE_CLIENT_SECRET"),
		Scopes:       strings.Fields(os.Getenv("KINDE_SCOPES")),
	}
}

func configOrEnv(value types.String, envKey string) string {
	if !value.IsNull() && !value.IsUnknown() {
		if trimmed := strings.TrimSpace(value.ValueString()); trimmed != "" {
			return trimmed
		}
	}

	return os.Getenv(envKey)
}

func newLegacyClient(ctx context.Context, cfg clientConfig) *kinde.Client {
	opts := kinde.NewClientOptions().
		WithDomain(cfg.Domain).
		WithAudience(cfg.Audience).
		WithClientID(cfg.ClientID).
		WithClientSecret(cfg.ClientSecret)

	if len(cfg.Scopes) > 0 {
		opts.WithScopes(cfg.Scopes)
	}

	client := kinde.New(ctx, opts)
	return &client
}

// newManagementClient builds the official Management API client. Tokens are
// requested the same way as the legacy SDK: credentials, audience and scopes
// in the form body of a client_credentials grant to <domain>/oauth2/token.
// No request is made until the first API call.
func newManagementClient(cfg clientConfig) (*management_api.Client, error) {
	domain := strings.TrimRight(cfg.Domain, "/")

	oauthConfig := clientcredentials.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		TokenURL:     domain + "/oauth2/token",
		Scopes:       cfg.Scopes,
		AuthStyle:    oauth2.AuthStyleInParams,
	}
	if cfg.Audience != "" {
		oauthConfig.EndpointParams = url.Values{"audience": {cfg.Audience}}
	}

	// The token source outlives Configure, whose context is cancelled once
	// Configure returns, so it must not be tied to that context.
	tokens := oauthConfig.TokenSource(context.Background())

	client, err := management_api.NewClient(domain, &tokenSecuritySource{tokens: tokens})
	if err != nil {
		return nil, fmt.Errorf("could not create Kinde Management API client: %w", err)
	}

	return client, nil
}

// tokenSecuritySource supplies a cached client_credentials access token to
// every Management API request.
type tokenSecuritySource struct {
	tokens oauth2.TokenSource
}

func (s *tokenSecuritySource) KindeBearerAuth(_ context.Context, _ management_api.OperationName) (management_api.KindeBearerAuth, error) {
	token, err := s.tokens.Token()
	if err != nil {
		return management_api.KindeBearerAuth{}, fmt.Errorf("failed to retrieve access token: %w", err)
	}

	return management_api.KindeBearerAuth{Token: token.AccessToken}, nil
}
