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

// connectionsPageSize is the page size requested from GET /api/v1/connections,
// which returns 10 connections per page by default.
const connectionsPageSize = "100"

// listConnections reads every connection, requesting the page after the last
// connection received while Kinde reports has_more.
func listConnections(ctx context.Context, client *managementHTTP) ([]listedConnection, error) {
	query := url.Values{"page_size": {connectionsPageSize}}

	var connections []listedConnection
	for {
		page, hasMore, err := getConnectionsPage(ctx, client, "/api/v1/connections", query)
		if err != nil {
			return nil, err
		}
		connections = append(connections, page...)

		if !hasMore || len(page) == 0 {
			return connections, nil
		}
		last := page[len(page)-1].ID
		if last == query.Get("starting_after") {
			return nil, fmt.Errorf("GET /api/v1/connections: has_more is set but the page after %s returned no new connections", last)
		}
		query.Set("starting_after", last)
	}
}

// listApplicationConnections reads an application's connections. The
// endpoint is not paginated and returns all of them.
func listApplicationConnections(ctx context.Context, client *managementHTTP, applicationID string) ([]listedConnection, error) {
	connections, _, err := getConnectionsPage(ctx, client, fmt.Sprintf("/api/v1/applications/%s/connections", url.PathEscape(applicationID)), nil)
	return connections, err
}

func getConnectionsPage(ctx context.Context, client *managementHTTP, endpoint string, query url.Values) ([]listedConnection, bool, error) {
	req, err := client.NewRequest(ctx, http.MethodGet, endpoint, query, nil)
	if err != nil {
		return nil, false, err
	}

	var response struct {
		Connections []listedConnection `json:"connections"`
		HasMore     bool               `json:"has_more"`
	}
	if err := client.DoRequest(req, &response); err != nil {
		return nil, false, err
	}

	return response.Connections, response.HasMore, nil
}
