// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

// organizationUserRole is a role assigned to a user in an organization.
type organizationUserRole struct {
	ID string
}

// organizationMemberships wraps the Management API calls for a user's
// membership of an organization and their roles in it.
type organizationMemberships struct {
	client *management_api.Client
}

// getUserRoles returns the user's roles in the organization. Kinde returns an
// error, such as USER_NOT_IN_ORGANIZATION, when the user is not a member.
func (m organizationMemberships) getUserRoles(ctx context.Context, orgCode, userID string) ([]organizationUserRole, error) {
	res, err := expectResponse[*management_api.GetOrganizationsUserRolesResponse](m.client.GetOrganizationUserRoles(ctx, management_api.GetOrganizationUserRolesParams{
		OrgCode: orgCode,
		UserID:  userID,
	}))
	if err != nil {
		return nil, err
	}

	roles := make([]organizationUserRole, 0, len(res.Roles))
	for _, role := range res.Roles {
		roles = append(roles, organizationUserRole{ID: role.ID.Value})
	}
	return roles, nil
}

func (m organizationMemberships) addUser(ctx context.Context, orgCode, userID string) error {
	_, err := expectResponse[*management_api.AddOrganizationUsersResponse](m.client.AddOrganizationUsers(ctx,
		management_api.NewOptAddOrganizationUsersReq(management_api.AddOrganizationUsersReq{
			Users: []management_api.AddOrganizationUsersReqUsersItem{{ID: management_api.NewOptString(userID)}},
		}),
		management_api.AddOrganizationUsersParams{OrgCode: orgCode},
	))
	return err
}

func (m organizationMemberships) removeUser(ctx context.Context, orgCode, userID string) error {
	_, err := expectResponse[*management_api.SuccessResponse](m.client.RemoveOrganizationUser(ctx, management_api.RemoveOrganizationUserParams{
		OrgCode: orgCode,
		UserID:  userID,
	}))
	return err
}

func (m organizationMemberships) addUserRole(ctx context.Context, orgCode, userID, roleID string) error {
	_, err := expectResponse[*management_api.SuccessResponse](m.client.CreateOrganizationUserRole(ctx,
		&management_api.CreateOrganizationUserRoleReq{RoleID: management_api.NewOptString(roleID)},
		management_api.CreateOrganizationUserRoleParams{OrgCode: orgCode, UserID: userID},
	))
	return err
}

func (m organizationMemberships) removeUserRole(ctx context.Context, orgCode, userID, roleID string) error {
	_, err := expectResponse[*management_api.SuccessResponse](m.client.DeleteOrganizationUserRole(ctx, management_api.DeleteOrganizationUserRoleParams{
		OrgCode: orgCode,
		UserID:  userID,
		RoleID:  roleID,
	}))
	return err
}
