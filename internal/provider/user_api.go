// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kinde-oss/kinde-go/kinde/management_api"
	"github.com/nyaruka/phonenumbers"
)

// kindeUser is a user as GET /api/v1/user returns it. The published spec
// leaves out updated_on, which Kinde returns and the provider stores, so
// users are read with plain HTTP.
type kindeUser struct {
	ID          string    `json:"id"`
	LastName    string    `json:"last_name"`
	FirstName   string    `json:"first_name"`
	IsSuspended bool      `json:"is_suspended"`
	CreatedOn   time.Time `json:"created_on"`
	UpdatedOn   time.Time `json:"updated_on"`
}

// createUserPayload is the body sent to create a user. It is sent with
// plain HTTP because the provider has always sent the organization as
// org_code, while the published spec names the field organization_code.
type createUserPayload struct {
	Profile    userProfilePayload    `json:"profile"`
	Identities []userIdentityPayload `json:"identities,omitempty"`
	OrgCode    string                `json:"org_code,omitempty"`
}

type userProfilePayload struct {
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
}

type userIdentityPayload struct {
	Type    string            `json:"type"`
	Details map[string]string `json:"details"`
}

// userIdentity is one of a user's identities.
type userIdentity struct {
	ID   string
	Type string
	Name string
}

func (r *UserResource) createUser(ctx context.Context, payload createUserPayload) (string, error) {
	req, err := r.http.NewRequest(ctx, http.MethodPost, "/api/v1/user", nil, payload)
	if err != nil {
		return "", err
	}

	var response struct {
		ID string `json:"id"`
	}
	if err := r.http.DoRequest(req, &response); err != nil {
		return "", err
	}
	if response.ID == "" {
		return "", fmt.Errorf("kinde did not return an ID for the created user")
	}

	return response.ID, nil
}

func (r *UserResource) getUser(ctx context.Context, id string) (*kindeUser, error) {
	req, err := r.http.NewRequest(ctx, http.MethodGet, "/api/v1/user", url.Values{"id": {id}}, nil)
	if err != nil {
		return nil, err
	}

	var user kindeUser
	if err := r.http.DoRequest(req, &user); err != nil {
		return nil, err
	}

	return &user, nil
}

func (r *UserResource) deleteUser(ctx context.Context, id string) error {
	_, err := expectResponse[*management_api.SuccessResponse](r.client.DeleteUser(ctx, management_api.DeleteUserParams{ID: id}))
	return err
}

func (r *UserResource) getIdentities(ctx context.Context, userID string) ([]userIdentity, error) {
	res, err := expectResponse[*management_api.GetIdentitiesResponse](r.client.GetUserIdentities(ctx, management_api.GetUserIdentitiesParams{UserID: userID}))
	if err != nil {
		return nil, err
	}

	identities := make([]userIdentity, 0, len(res.Identities))
	for _, identity := range res.Identities {
		identities = append(identities, userIdentity{
			ID:   identity.ID.Value,
			Type: identity.Type.Value,
			Name: identity.Name.Value,
		})
	}
	return identities, nil
}

// addIdentity adds an identity to the user. Phone numbers are sent as a
// national number and country, as Kinde expects.
func (r *UserResource) addIdentity(ctx context.Context, userID, identityType, value string) error {
	req := management_api.CreateUserIdentityReq{
		Type:  management_api.NewOptCreateUserIdentityReqType(management_api.CreateUserIdentityReqType(identityType)),
		Value: management_api.NewOptString(value),
	}

	if identityType == "phone" {
		localNumber, countryID, err := splitPhoneNumber(value)
		if err != nil {
			return fmt.Errorf("invalid phone number: %w", err)
		}
		req.Value = management_api.NewOptString(localNumber)
		req.PhoneCountryID = management_api.NewOptString(countryID)
	}

	_, err := expectResponse[*management_api.CreateIdentityResponse](r.client.CreateUserIdentity(ctx,
		management_api.NewOptCreateUserIdentityReq(req),
		management_api.CreateUserIdentityParams{UserID: userID},
	))
	return err
}

func (r *UserResource) deleteIdentity(ctx context.Context, identityID string) error {
	_, err := expectResponse[*management_api.SuccessResponse](r.client.DeleteIdentity(ctx, management_api.DeleteIdentityParams{IdentityID: identityID}))
	return err
}

// splitPhoneNumber turns a phone number in international format, such as
// +61412345678, into its national number and lower-case country code
// ("412345678", "au").
func splitPhoneNumber(number string) (localNumber, countryID string, err error) {
	parsed, err := phonenumbers.Parse(number, "")
	if err != nil {
		return "", "", fmt.Errorf("invalid phone number format: %w", err)
	}
	if !phonenumbers.IsValidNumber(parsed) {
		return "", "", fmt.Errorf("invalid phone number")
	}

	countryID = strings.ToLower(phonenumbers.GetRegionCodeForNumber(parsed))
	localNumber = fmt.Sprint(parsed.GetNationalNumber())
	return localNumber, countryID, nil
}
