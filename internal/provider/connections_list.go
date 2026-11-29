// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// listedConnection is one entry of a connection list. The published spec
// describes each entry wrapped as {code, message, connection: {...}}, but
// Kinde returns them flat, so the generated client would decode every entry
// as empty. Connection lists are therefore read with plain HTTP.
type listedConnection struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Strategy    string `json:"strategy"`
}

// listConnections reads one page of a connection list endpoint.
func listConnections(ctx context.Context, client *managementHTTP, endpoint string) ([]listedConnection, error) {
	req, err := client.NewRequest(ctx, http.MethodGet, endpoint, nil, nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Connections []listedConnection `json:"connections"`
	}
	if err := client.DoRequest(req, &response); err != nil {
		return nil, err
	}

	return response.Connections, nil
}

func listApplicationConnections(ctx context.Context, client *managementHTTP, applicationID string) ([]listedConnection, error) {
	return listConnections(ctx, client, fmt.Sprintf("/api/v1/applications/%s/connections", url.PathEscape(applicationID)))
}
