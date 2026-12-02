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
	_ resource.Resource                = &APIScopeResource{}
	_ resource.ResourceWithImportState = &APIScopeResource{}
)

func NewAPIScopeResource() resource.Resource {
	return &APIScopeResource{}
}

type APIScopeResource struct {
	client *management_api.Client
}

type apiScopeResourceModel struct {
	ID          types.String `tfsdk:"id"`
	APIID       types.String `tfsdk:"api_id"`
	Key         types.String `tfsdk:"key"`
	Description types.String `tfsdk:"description"`
}

func (r *APIScopeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_scope"
}

func (r *APIScopeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a scope of a Kinde API. Grant it to an application with `kinde_api_application_scope`.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "ID of the scope",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"api_id": schema.StringAttribute{
				MarkdownDescription: "ID of the API the scope belongs to",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"key": schema.StringAttribute{
				MarkdownDescription: "Key of the scope, for example `read:orders` (1-64 characters, no white space). Changing it replaces the scope.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description of what the scope allows",
				Optional:            true,
			},
		},
	}
}

func (r *APIScopeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *APIScopeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan apiScopeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	scopeReq := &management_api.AddAPIScopeReq{Key: plan.Key.ValueString()}
	if description, ok := stringValueIfSet(plan.Description); ok {
		scopeReq.Description = management_api.NewOptString(description)
	}

	created, err := expectResponse[*management_api.CreateAPIScopesResponse](
		r.client.AddAPIScope(ctx, scopeReq, management_api.AddAPIScopeParams{APIID: plan.APIID.ValueString()}),
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating API Scope",
			fmt.Sprintf("Could not create scope %s for API ID %s: %s", plan.Key.ValueString(), plan.APIID.ValueString(), err),
		)
		return
	}

	scopeID := created.Scope.Value.ID.Value
	if scopeID == "" {
		resp.Diagnostics.AddError(
			"Error Creating API Scope",
			fmt.Sprintf("Kinde did not return an ID for scope %s of API ID %s.", plan.Key.ValueString(), plan.APIID.ValueString()),
		)
		return
	}

	plan.ID = types.StringValue(scopeID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *APIScopeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state apiScopeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	scope, err := expectResponse[*management_api.GetAPIScopeResponse](r.client.GetAPIScope(ctx, management_api.GetAPIScopeParams{
		APIID:   state.APIID.ValueString(),
		ScopeID: state.ID.ValueString(),
	}))
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading API Scope",
			fmt.Sprintf("Could not read scope ID %s of API ID %s: %s", state.ID.ValueString(), state.APIID.ValueString(), err),
		)
		return
	}
	if !scope.Scope.Set {
		resp.State.RemoveResource(ctx)
		return
	}

	state.Key = types.StringValue(scope.Scope.Value.Key.Value)
	// Kinde returns an empty description for a scope created without one.
	if description := scope.Scope.Value.Description.Value; description != "" || !state.Description.IsNull() {
		state.Description = types.StringValue(description)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *APIScopeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan apiScopeResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only the description can change; the other attributes force replacement.
	_, err := expectResponse[*management_api.UpdateAPIScopeOK](r.client.UpdateAPIScope(ctx,
		&management_api.UpdateAPIScopeReq{Description: management_api.NewOptString(plan.Description.ValueString())},
		management_api.UpdateAPIScopeParams{APIID: plan.APIID.ValueString(), ScopeID: plan.ID.ValueString()},
	))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating API Scope",
			fmt.Sprintf("Could not update scope ID %s of API ID %s: %s", plan.ID.ValueString(), plan.APIID.ValueString(), err),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *APIScopeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state apiScopeResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := expectResponse[*management_api.DeleteAPIScopeOK](r.client.DeleteAPIScope(ctx, management_api.DeleteAPIScopeParams{
		APIID:   state.APIID.ValueString(),
		ScopeID: state.ID.ValueString(),
	}))
	if err != nil && !isNotFoundError(err) {
		resp.Diagnostics.AddError(
			"Error Deleting API Scope",
			fmt.Sprintf("Could not delete scope ID %s of API ID %s: %s", state.ID.ValueString(), state.APIID.ValueString(), err),
		)
	}
}

func (r *APIScopeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import format: api_id:scope_id
	idParts, err := splitID(req.ID, 2, "api_id:scope_id")
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			err.Error(),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("api_id"), idParts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), idParts[1])...)
}
