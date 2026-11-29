// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

type RoleResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Key         types.String `tfsdk:"key"`
	Description types.String `tfsdk:"description"`
	Permissions types.Set    `tfsdk:"permissions"`
}

// kindeRole is a role's core fields with its full list of permission IDs.
type kindeRole struct {
	ID          string
	Name        string
	Key         string
	Description string
	Permissions []string
}

func expandRoleCreateRequest(plan RoleResourceModel) management_api.CreateRoleReq {
	req := management_api.CreateRoleReq{
		Name: management_api.NewOptString(plan.Name.ValueString()),
		Key:  management_api.NewOptString(plan.Key.ValueString()),
	}
	if description := plan.Description.ValueString(); description != "" {
		req.Description = management_api.NewOptString(description)
	}
	return req
}

func expandRoleUpdateRequest(plan RoleResourceModel) management_api.UpdateRolesReq {
	req := management_api.UpdateRolesReq{
		Name: plan.Name.ValueString(),
		Key:  plan.Key.ValueString(),
	}
	if description := plan.Description.ValueString(); description != "" {
		req.Description = management_api.NewOptString(description)
	}
	return req
}

func normalizeRolePermissions(permissions []string) []string {
	if len(permissions) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(permissions))
	normalized := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		if permission == "" {
			continue
		}
		if _, exists := seen[permission]; exists {
			continue
		}
		seen[permission] = struct{}{}
		normalized = append(normalized, permission)
	}

	if len(normalized) == 0 {
		return nil
	}

	sort.Strings(normalized)

	return normalized
}

func flattenRoleResource(ctx context.Context, role *kindeRole, permissions []string) (RoleResourceModel, error) {
	permissions = normalizeRolePermissions(permissions)

	var permissionsSet types.Set
	if len(permissions) > 0 {
		var diags diag.Diagnostics
		permissionsSet, diags = types.SetValueFrom(ctx, types.StringType, permissions)
		if diags.HasError() {
			return RoleResourceModel{}, fmt.Errorf("failed to flatten permissions: %v", diags)
		}
	} else {
		permissionsSet = types.SetNull(types.StringType)
	}

	return RoleResourceModel{
		ID:          types.StringValue(role.ID),
		Name:        types.StringValue(role.Name),
		Key:         types.StringValue(role.Key),
		Description: types.StringValue(role.Description),
		Permissions: permissionsSet,
	}, nil
}
