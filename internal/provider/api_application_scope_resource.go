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
	_ resource.Resource                = &APIApplicationScopeResource{}
	_ resource.ResourceWithImportState = &APIApplicationScopeResource{}
)

func NewAPIApplicationScopeResource() resource.Resource {
	return &APIApplicationScopeResource{}
}

type APIApplicationScopeResource struct {
	client *management_api.Client
}

type apiApplicationScopeResourceModel struct {
	ID            types.String `tfsdk:"id"`
	APIID         types.String `tfsdk:"api_id"`
	ApplicationID types.String `tfsdk:"application_id"`
	ScopeID       types.String `tfsdk:"scope_id"`
}

func (r *APIApplicationScopeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_application_scope"
}

func (r *APIApplicationScopeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Grants a scope of a Kinde API to an application, such as a machine-to-machine (M2M) application. " +
			"The application must first be authorized for the API with `kinde_api_application_authorization`.\n\n" +
			"To grant a scope of the Kinde Management API, the provider's own credentials must hold that scope, " +
			"or hold `create:management_api_application_scopes`; otherwise Kinde refuses the grant with `SCOPE_MISSING`.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Composite ID of the grant, `api_id:application_id:scope_id`",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"api_id": schema.StringAttribute{
				MarkdownDescription: "ID of the API the scope belongs to",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"application_id": schema.StringAttribute{
				MarkdownDescription: "Client ID of the application to grant the scope to",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"scope_id": schema.StringAttribute{
				MarkdownDescription: "ID of the scope to grant. Look up scope IDs by key with the `kinde_api_scopes` data source.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *APIApplicationScopeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *APIApplicationScopeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiApplicationScopeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := expectResponse[*management_api.AddAPIApplicationScopeOK](r.client.AddAPIApplicationScope(ctx, management_api.AddAPIApplicationScopeParams{
		APIID:         plan.APIID.ValueString(),
		ApplicationID: plan.ApplicationID.ValueString(),
		ScopeID:       plan.ScopeID.ValueString(),
	}))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Granting API Scope",
			fmt.Sprintf("Could not grant scope ID %s of API ID %s to application ID %s: %s", plan.ScopeID.ValueString(), plan.APIID.ValueString(), plan.ApplicationID.ValueString(), err),
		)
		return
	}

	plan.ID = types.StringValue(fmt.Sprintf("%s:%s:%s", plan.APIID.ValueString(), plan.ApplicationID.ValueString(), plan.ScopeID.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *APIApplicationScopeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiApplicationScopeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	scopes, err := expectResponse[*management_api.GetAPIApplicationScopesResponse](r.client.GetAPIApplicationScopes(ctx, management_api.GetAPIApplicationScopesParams{
		APIID:         state.APIID.ValueString(),
		ApplicationID: state.ApplicationID.ValueString(),
	}))
	if err != nil {
		if isNotFoundError(err) || isApplicationNotAuthorizedError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading API Application Scopes",
			fmt.Sprintf("Could not read scopes of API ID %s granted to application ID %s: %s", state.APIID.ValueString(), state.ApplicationID.ValueString(), err),
		)
		return
	}

	// Check the scope is still granted
	found := false
	for _, scope := range scopes.Scopes.Value {
		if scope.ID.Value == state.ScopeID.ValueString() {
			found = true
			break
		}
	}

	if !found {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *APIApplicationScopeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// No updates are possible, all fields require replacement
	var plan apiApplicationScopeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *APIApplicationScopeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiApplicationScopeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := expectResponse[*management_api.DeleteAPIApplicationScopeOK](r.client.DeleteAPIApplicationScope(ctx, management_api.DeleteAPIApplicationScopeParams{
		APIID:         state.APIID.ValueString(),
		ApplicationID: state.ApplicationID.ValueString(),
		ScopeID:       state.ScopeID.ValueString(),
	}))
	if err != nil && !isNotFoundError(err) && !isApplicationNotAuthorizedError(err) {
		resp.Diagnostics.AddError(
			"Error Revoking API Scope",
			fmt.Sprintf("Could not revoke scope ID %s of API ID %s from application ID %s: %s", state.ScopeID.ValueString(), state.APIID.ValueString(), state.ApplicationID.ValueString(), err),
		)
	}
}

func (r *APIApplicationScopeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import format: api_id:application_id:scope_id
	idParts, err := splitID(req.ID, 3, "api_id:application_id:scope_id")
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			err.Error(),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("api_id"), idParts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_id"), idParts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("scope_id"), idParts[2])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
