// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

type ApplicationDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Type         types.String `tfsdk:"type"`
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
}

// getApplication reads an application, returning a 404 error when Kinde
// returns no application.
func getApplication(ctx context.Context, client *management_api.Client, id string) (management_api.GetApplicationResponseApplication, error) {
	res, err := expectResponse[*management_api.GetApplicationResponse](client.GetApplication(ctx, management_api.GetApplicationParams{ApplicationID: id}))
	if err != nil {
		return management_api.GetApplicationResponseApplication{}, err
	}
	if !res.Application.Set {
		return management_api.GetApplicationResponseApplication{}, &managementAPIError{StatusCode: http.StatusNotFound, Response: "application not found"}
	}
	return res.Application.Value, nil
}
