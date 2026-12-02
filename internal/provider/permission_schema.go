// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type PermissionResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Key         types.String `tfsdk:"key"`
	Description types.String `tfsdk:"description"`
}

// kindePermission is a permission as Kinde returns it in lists and on create.
type kindePermission struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// permissionPayload is the body Kinde takes to create a permission. Every
// field is sent, so an empty description is sent as empty.
type permissionPayload struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Key         string `json:"key"`
}

func expandPermissionPayload(d PermissionResourceModel) permissionPayload {
	return permissionPayload{
		Name:        d.Name.ValueString(),
		Description: d.Description.ValueString(),
		Key:         d.Key.ValueString(),
	}
}

func flattenPermissionResource(permission *kindePermission) PermissionResourceModel {
	return PermissionResourceModel{
		ID:          types.StringValue(permission.ID),
		Name:        types.StringValue(permission.Name),
		Key:         types.StringValue(permission.Key),
		Description: types.StringValue(permission.Description),
	}
}
