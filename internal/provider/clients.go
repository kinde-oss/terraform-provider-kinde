// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// Clients is the provider data handed to every resource and data source:
// the official kinde-oss/kinde-go Management API client, and a plain HTTP
// client for the endpoints the generated client cannot decode. Both use the
// same M2M credentials and tokens.
type Clients struct {
	Management *management_api.Client
	// HTTP makes plain requests, with the same tokens, to endpoints whose
	// responses do not match the published spec.
	HTTP *managementHTTP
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

// tokenRequestTimeout bounds each access token request, so an unresponsive
// token endpoint fails the operation instead of blocking Terraform.
var tokenRequestTimeout = 30 * time.Second

// newManagementClient builds the official Management API client and a plain
// HTTP client sharing its tokens. Tokens are requested the same way as the
// legacy SDK: credentials, audience and scopes in the form body of a
// client_credentials grant to <domain>/oauth2/token. No request is made
// until the first API call.
func newManagementClient(cfg clientConfig) (*management_api.Client, *managementHTTP, error) {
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
	// Configure returns, so it must not be tied to that context. Token
	// requests therefore cannot use a request's context either, so they get
	// their own timeout.
	tokenCtx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Timeout: tokenRequestTimeout})
	tokens := oauthConfig.TokenSource(tokenCtx)

	client, err := management_api.NewClient(domain, &tokenSecuritySource{tokens: tokens},
		management_api.WithClient(&http.Client{Transport: &responseTransport{base: http.DefaultTransport}}),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("could not create Kinde Management API client: %w", err)
	}

	httpClient := &managementHTTP{
		domain: domain,
		client: &http.Client{Transport: &oauth2.Transport{Source: tokens}},
	}

	return client, httpClient, nil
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
