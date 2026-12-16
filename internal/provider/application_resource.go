// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

var (
	_ resource.Resource                = &ApplicationResource{}
	_ resource.ResourceWithImportState = &ApplicationResource{}
)

func NewApplicationResource() resource.Resource {
	return &ApplicationResource{}
}

type ApplicationResource struct {
	client *management_api.Client
}

type applicationResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Type         types.String `tfsdk:"type"`
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	LoginURI     types.String `tfsdk:"login_uri"`
	HomepageURI  types.String `tfsdk:"homepage_uri"`
	LogoutURIs   types.List   `tfsdk:"logout_uris"`
	RedirectURIs types.List   `tfsdk:"redirect_uris"`
}

func (r *ApplicationResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (r *ApplicationResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Applications facilitates the interface for users to authenticate against. See [documentation](https://docs.kinde.com/build/applications/about-applications/) for more details.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "ID of the application",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the application. Currently, there is no way to change this via the management application.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of the application",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"client_id": schema.StringAttribute{
				MarkdownDescription: "Client id of the application",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"client_secret": schema.StringAttribute{
				MarkdownDescription: "Client secret of the application",
				Computed:            true,
				Sensitive:           true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"login_uri": schema.StringAttribute{
				Description: "The login URI of the application.",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"homepage_uri": schema.StringAttribute{
				Description: "The homepage URI of the application.",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"logout_uris": schema.ListAttribute{
				Description: "The logout URIs of the application. Setting an empty list, or removing a list this resource set, removes them all in Kinde.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"redirect_uris": schema.ListAttribute{
				Description: "The redirect URIs of the application. Setting an empty list, or removing a list this resource set, removes them all in Kinde.",
				Optional:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func (r *ApplicationResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	if clients.Management == nil {
		resp.Diagnostics.AddError(
			"Unconfigured Applications Client",
			"Expected configured applications client. Please report this issue to the provider developers.",
		)
		return
	}

	r.client = clients.Management
	tflog.Debug(ctx, "Application resource configured")
}

func (r *ApplicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan applicationResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create application with required fields
	created, err := expectResponse[*management_api.CreateApplicationResponse](r.client.CreateApplication(ctx, &management_api.CreateApplicationReq{
		Name: plan.Name.ValueString(),
		Type: management_api.CreateApplicationReqType(plan.Type.ValueString()),
	}))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Application",
			fmt.Sprintf("Could not create application: %s", err),
		)
		return
	}

	app := created.Application.Value
	if app.ID.Value == "" {
		resp.Diagnostics.AddError(
			"Error Creating Application",
			"Kinde did not return an ID for the created application.",
		)
		return
	}

	// Set all values from application data
	plan.ID = types.StringValue(app.ID.Value)
	plan.ClientID = types.StringValue(app.ClientID.Value)
	plan.ClientSecret = types.StringValue(app.ClientSecret.Value)

	// Update the application with optional settings if provided. A new
	// application has no URIs yet, so nothing needs clearing.
	logoutURIs, diags := uriListToSend(ctx, plan.LogoutURIs, types.ListNull(types.StringType))
	resp.Diagnostics.Append(diags...)
	redirectURIs, diags := uriListToSend(ctx, plan.RedirectURIs, types.ListNull(types.StringType))
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Only update if any of the optional fields are set
	if !plan.LoginURI.IsNull() || !plan.HomepageURI.IsNull() || logoutURIs != nil || redirectURIs != nil {
		tflog.Debug(ctx, "Updating application with additional settings", map[string]interface{}{
			"id":             app.ID.Value,
			"has_login":      !plan.LoginURI.IsNull(),
			"has_homepage":   !plan.HomepageURI.IsNull(),
			"logout_count":   len(logoutURIs),
			"redirect_count": len(redirectURIs),
		})

		err = r.updateApplication(ctx, app.ID.Value, plan.LoginURI, plan.HomepageURI, logoutURIs, redirectURIs)
		if err != nil {
			if cleanupErr := r.cleanupApplicationOnCreateFailure(ctx, app.ID.Value); cleanupErr != nil {
				resp.Diagnostics.AddWarning(
					"Application Create Rollback Failed",
					fmt.Sprintf("Could not update created application and automatic rollback also failed for application ID %s: %s. Manual intervention may be required to delete the partially created application.", app.ID.Value, cleanupErr),
				)
			}
			resp.Diagnostics.AddError(
				"Error Updating Application",
				fmt.Sprintf("Could not update application ID %s: %s", app.ID.Value, err),
			)
			return
		}

		tflog.Debug(ctx, "Application updated successfully")
	}

	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	tflog.Debug(ctx, "Application creation completed")
}

// cleanupApplicationOnCreateFailure best-effort deletes an application that was
// successfully created but could not be fully configured, so that a failed
// Create does not leave an orphaned application that Terraform state never
// tracks (and that `terraform destroy` therefore cannot clean up).
func (r *ApplicationResource) cleanupApplicationOnCreateFailure(ctx context.Context, applicationID string) error {
	if applicationID == "" {
		return nil
	}

	if err := r.deleteApplication(ctx, applicationID); err != nil && !isNotFoundError(err) {
		tflog.Warn(ctx, "Failed to clean up application after create failure", map[string]interface{}{
			"id":    applicationID,
			"error": err.Error(),
		})
		return err
	}

	return nil
}

func (r *ApplicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state applicationResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	app, err := getApplication(ctx, r.client, state.ID.ValueString())
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Application",
			fmt.Sprintf("Could not read application ID %s: %s", state.ID.ValueString(), err),
		)
		return
	}

	// Set all values from application data
	state.ID = types.StringValue(app.ID.Value)
	state.Name = types.StringValue(app.Name.Value)
	state.Type = types.StringValue(string(app.Type.Value))
	state.ClientID = types.StringValue(app.ClientID.Value)
	state.ClientSecret = types.StringValue(app.ClientSecret.Value)

	// Set optional values
	if app.LoginURI.Value != "" {
		state.LoginURI = types.StringValue(app.LoginURI.Value)
	} else {
		state.LoginURI = types.StringNull()
	}

	if app.HomepageURI.Value != "" {
		state.HomepageURI = types.StringValue(app.HomepageURI.Value)
	} else {
		state.HomepageURI = types.StringNull()
	}

	// Handle URI lists
	// Keep logout and redirect URIs from state as they are not returned by the API
	if state.LogoutURIs.IsNull() {
		state.LogoutURIs = types.ListNull(types.StringType)
	}
	if state.RedirectURIs.IsNull() {
		state.RedirectURIs = types.ListNull(types.StringType)
	}

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *ApplicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan applicationResourceModel
	var state applicationResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update basic settings if changed. A URI list removed from the
	// configuration, or emptied, is sent as [] so that Kinde clears it too.
	logoutURIs, diags := uriListToSend(ctx, plan.LogoutURIs, state.LogoutURIs)
	resp.Diagnostics.Append(diags...)
	redirectURIs, diags := uriListToSend(ctx, plan.RedirectURIs, state.RedirectURIs)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Only update if any of the optional fields are set
	if !plan.LoginURI.IsNull() || !plan.HomepageURI.IsNull() || logoutURIs != nil || redirectURIs != nil {
		tflog.Debug(ctx, "Updating application settings", map[string]interface{}{
			"id":             plan.ID.ValueString(),
			"has_login":      !plan.LoginURI.IsNull(),
			"has_homepage":   !plan.HomepageURI.IsNull(),
			"logout_count":   len(logoutURIs),
			"redirect_count": len(redirectURIs),
		})

		err := r.updateApplication(ctx, plan.ID.ValueString(), plan.LoginURI, plan.HomepageURI, logoutURIs, redirectURIs)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Updating Application",
				fmt.Sprintf("Could not update application ID %s: %s", plan.ID.ValueString(), err),
			)
			return
		}

		tflog.Debug(ctx, "Application settings updated successfully")
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *ApplicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state applicationResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.deleteApplication(ctx, state.ID.ValueString())
	if err != nil {
		if isNotFoundError(err) {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Application",
			fmt.Sprintf("Could not delete application ID %s: %s", state.ID.ValueString(), err),
		)
		return
	}
}

func (r *ApplicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// uriListToSend returns the URI list to send for one attribute: the planned
// list, an empty list when the configuration removed a list that the prior
// state has (even an empty one), and nil, to leave the list out, when
// neither has one. A removed list is sent empty because Kinde may keep a
// list the request leaves out: it clears one only until it stops clearing
// omitted lists.
func uriListToSend(ctx context.Context, planned, prior types.List) ([]string, diag.Diagnostics) {
	if planned.IsUnknown() {
		return nil, nil
	}
	if planned.IsNull() {
		if prior.IsNull() || prior.IsUnknown() {
			return nil, nil
		}
		return []string{}, nil
	}
	uris := []string{}
	diags := planned.ElementsAs(ctx, &uris, false)
	return uris, diags
}

// updateApplication sends the optional application settings. Empty login and
// homepage URIs are left out, as the legacy SDK did, so they keep their
// current value. A nil URI list is left out, which Kinde reads as no change
// once it stops clearing omitted lists; an empty one is sent as [] and
// clears the list.
func (r *ApplicationResource) updateApplication(ctx context.Context, id string, loginURI, homepageURI types.String, logoutURIs, redirectURIs []string) error {
	req := management_api.UpdateApplicationReq{}
	if value := loginURI.ValueString(); value != "" {
		req.LoginURI = management_api.NewOptString(value)
	}
	if value := homepageURI.ValueString(); value != "" {
		req.HomepageURI = management_api.NewOptString(value)
	}
	req.LogoutUris = logoutURIs
	req.RedirectUris = redirectURIs

	_, err := expectResponse[*management_api.UpdateApplicationOK](r.client.UpdateApplication(ctx,
		management_api.NewOptUpdateApplicationReq(req),
		management_api.UpdateApplicationParams{ApplicationID: id},
	))
	return err
}

func (r *ApplicationResource) deleteApplication(ctx context.Context, id string) error {
	_, err := expectResponse[*management_api.SuccessResponse](r.client.DeleteApplication(ctx, management_api.DeleteApplicationParams{ApplicationID: id}))
	return err
}
