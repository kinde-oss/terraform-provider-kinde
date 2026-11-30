// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

type APIResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Audience        types.String `tfsdk:"audience"`
	IsManagementAPI types.Bool   `tfsdk:"is_management_api"`
}

func flattenAPIResource(api kindeAPI) APIResourceModel {
	return APIResourceModel{
		ID:              types.StringValue(api.ID),
		Name:            types.StringValue(api.Name),
		Audience:        types.StringValue(api.Audience),
		IsManagementAPI: types.BoolValue(api.IsManagementAPI),
	}
}

type APIDataSourceModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Audience types.String `tfsdk:"audience"`
}

func flattenAPIDataSource(api kindeAPI) APIDataSourceModel {
	return APIDataSourceModel{
		ID:       types.StringValue(api.ID),
		Name:     types.StringValue(api.Name),
		Audience: types.StringValue(api.Audience),
	}
}

// kindeAPI is an API as GET /api/v1/apis/{api_id} returns it. APIs are read
// with plain HTTP because Kinde returns "scopes": null for an API without
// scopes, which the published spec does not allow, so the generated client
// fails to decode the response.
type kindeAPI struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Audience        string                `json:"audience"`
	IsManagementAPI bool                  `json:"is_management_api"`
	Applications    []kindeAPIApplication `json:"applications"`
}

// kindeAPIApplication is an application listed on an API. IsActive is true
// when the application is authorized for the API.
type kindeAPIApplication struct {
	ID       string `json:"id"`
	IsActive bool   `json:"is_active"`
}

// getAPI reads an API. A successful response without an API is an error, not
// a not-found, so a malformed response cannot remove an API from state.
func getAPI(ctx context.Context, client *managementHTTP, id string) (kindeAPI, error) {
	req, err := client.NewRequest(ctx, http.MethodGet, "/api/v1/apis/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return kindeAPI{}, err
	}

	var res struct {
		API *kindeAPI `json:"api"`
	}
	if err := client.DoRequest(req, &res); err != nil {
		return kindeAPI{}, err
	}
	if res.API == nil {
		return kindeAPI{}, fmt.Errorf("GET %s: unexpected response: no API in the response body", req.URL.Path)
	}
	return *res.API, nil
}
