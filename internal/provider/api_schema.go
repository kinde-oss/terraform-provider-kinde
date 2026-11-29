// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

type APIResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Audience        types.String `tfsdk:"audience"`
	IsManagementAPI types.Bool   `tfsdk:"is_management_api"`
}

func flattenAPIResource(api management_api.GetAPIResponseAPI) APIResourceModel {
	return APIResourceModel{
		ID:              types.StringValue(api.ID.Value),
		Name:            types.StringValue(api.Name.Value),
		Audience:        types.StringValue(api.Audience.Value),
		IsManagementAPI: types.BoolValue(api.IsManagementAPI.Value),
	}
}

type APIDataSourceModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Audience types.String `tfsdk:"audience"`
}

func flattenAPIDataSource(api management_api.GetAPIResponseAPI) APIDataSourceModel {
	return APIDataSourceModel{
		ID:       types.StringValue(api.ID.Value),
		Name:     types.StringValue(api.Name.Value),
		Audience: types.StringValue(api.Audience.Value),
	}
}

// getAPI reads an API, returning a 404 error when Kinde returns no API.
func getAPI(ctx context.Context, client *management_api.Client, id string) (management_api.GetAPIResponseAPI, error) {
	res, err := expectResponse[*management_api.GetAPIResponse](client.GetAPI(ctx, management_api.GetAPIParams{APIID: id}))
	if err != nil {
		return management_api.GetAPIResponseAPI{}, err
	}
	if !res.API.Set {
		return management_api.GetAPIResponseAPI{}, &managementAPIError{StatusCode: http.StatusNotFound, Response: "API not found"}
	}
	return res.API.Value, nil
}
