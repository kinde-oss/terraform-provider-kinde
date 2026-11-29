// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

var (
	_ resource.Resource                = &APIApplicationAuthorizationResource{}
	_ resource.ResourceWithImportState = &APIApplicationAuthorizationResource{}
)

func NewAPIApplicationAuthorizationResource() resource.Resource {
	return &APIApplicationAuthorizationResource{}
}

type APIApplicationAuthorizationResource struct {
	client *management_api.Client
}

type apiApplicationAuthorizationResourceModel struct {
	ID            types.String `tfsdk:"id"`
	APIID         types.String `tfsdk:"api_id"`
	ApplicationID types.String `tfsdk:"application_id"`
}

func (r *APIApplicationAuthorizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_application_authorization"
}

func (r *APIApplicationAuthorizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Authorizes an application to request access tokens for a Kinde API. " +
			"An application must be authorized before it can be granted the API's scopes with `kinde_api_application_scope`.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Composite ID of the authorization, `api_id:application_id`",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"api_id": schema.StringAttribute{
				MarkdownDescription: "ID of the API",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"application_id": schema.StringAttribute{
				MarkdownDescription: "Client ID of the application to authorize",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *APIApplicationAuthorizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*Clients)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *provider.Clients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = clients.Management
}

func (r *APIApplicationAuthorizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiApplicationAuthorizationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.setAuthorization(ctx, plan.APIID.ValueString(), plan.ApplicationID.ValueString(), true); err != nil {
		resp.Diagnostics.AddError(
			"Error Authorizing Application",
			fmt.Sprintf("Could not authorize application ID %s for API ID %s: %s", plan.ApplicationID.ValueString(), plan.APIID.ValueString(), err),
		)
		return
	}

	plan.ID = types.StringValue(fmt.Sprintf("%s:%s", plan.APIID.ValueString(), plan.ApplicationID.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *APIApplicationAuthorizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiApplicationAuthorizationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api, err := expectResponse[*management_api.GetAPIResponse](r.client.GetAPI(ctx, management_api.GetAPIParams{APIID: state.APIID.ValueString()}))
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading API",
			fmt.Sprintf("Could not read API ID %s: %s", state.APIID.ValueString(), err),
		)
		return
	}

	// Check the application is still authorized
	authorized := false
	for _, application := range api.API.Value.Applications {
		if application.ID.Value == state.ApplicationID.ValueString() {
			authorized = application.IsActive.Set && !application.IsActive.Null && application.IsActive.Value
			break
		}
	}

	if !authorized {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *APIApplicationAuthorizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// No updates are possible, all fields require replacement
	var plan apiApplicationAuthorizationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *APIApplicationAuthorizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiApplicationAuthorizationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.setAuthorization(ctx, state.APIID.ValueString(), state.ApplicationID.ValueString(), false)
	if err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError(
			"Error Revoking Application Authorization",
			fmt.Sprintf("Could not revoke authorization of application ID %s for API ID %s: %s", state.ApplicationID.ValueString(), state.APIID.ValueString(), err),
		)
	}
}

func (r *APIApplicationAuthorizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import format: api_id:application_id
	idParts, err := splitID(req.ID, 2, "api_id:application_id")
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			err.Error(),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("api_id"), idParts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_id"), idParts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// setAuthorization authorizes the application for the API, or revokes it.
func (r *APIApplicationAuthorizationResource) setAuthorization(ctx context.Context, apiID, applicationID string, authorize bool) error {
	item := management_api.UpdateAPIApplicationsReqApplicationsItem{ID: applicationID}
	if !authorize {
		item.Operation = management_api.NewOptString("delete")
	}

	_, err := expectResponse[*management_api.AuthorizeAppAPIResponse](r.client.UpdateAPIApplications(ctx,
		&management_api.UpdateAPIApplicationsReq{Applications: []management_api.UpdateAPIApplicationsReqApplicationsItem{item}},
		management_api.UpdateAPIApplicationsParams{APIID: apiID},
	))
	return err
}
