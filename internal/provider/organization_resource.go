// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

var (
	_ resource.Resource                = &OrganizationResource{}
	_ resource.ResourceWithImportState = &OrganizationResource{}
)

func NewOrganizationResource() resource.Resource {
	return &OrganizationResource{}
}

type OrganizationResource struct {
	client *management_api.Client
}

type OrganizationResourceModel struct {
	ID                      types.String `tfsdk:"id"`
	Code                    types.String `tfsdk:"code"`
	Name                    types.String `tfsdk:"name"`
	ExternalID              types.String `tfsdk:"external_id"`
	BackgroundColor         types.String `tfsdk:"background_color"`
	ButtonColor             types.String `tfsdk:"button_color"`
	ButtonTextColor         types.String `tfsdk:"button_text_color"`
	LinkColor               types.String `tfsdk:"link_color"`
	BackgroundColorDark     types.String `tfsdk:"background_color_dark"`
	ButtonColorDark         types.String `tfsdk:"button_color_dark"`
	ButtonTextColorDark     types.String `tfsdk:"button_text_color_dark"`
	LinkColorDark           types.String `tfsdk:"link_color_dark"`
	ThemeCode               types.String `tfsdk:"theme_code"`
	Handle                  types.String `tfsdk:"handle"`
	IsAutoMembershipEnabled types.Bool   `tfsdk:"is_auto_membership_enabled"`
	AllowedDomains          types.Set    `tfsdk:"allowed_domains"`
	IsAutoJoinDomainList    types.Bool   `tfsdk:"is_auto_join_domain_list"`
	IsEnableAdvancedOrgs    types.Bool   `tfsdk:"is_enable_advanced_orgs"`
	IsEnforceMFA            types.Bool   `tfsdk:"is_enforce_mfa"`
	SenderName              types.String `tfsdk:"sender_name"`
	SenderEmail             types.String `tfsdk:"sender_email"`
	IsSuspended             types.Bool   `tfsdk:"is_suspended"`
	CreatedOn               types.String `tfsdk:"created_on"`
}

func (r *OrganizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

// optionalComputedString is an attribute Terraform sets when configured and
// otherwise reads back from Kinde.
func optionalComputedString(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Description: description,
		Optional:    true,
		Computed:    true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.UseStateForUnknown(),
		},
	}
}

// notEmpty rejects an empty string for attr. The provider does not send
// empty values, so "" would never reach Kinde and the previous value would
// read back.
func notEmpty(attr schema.StringAttribute) schema.StringAttribute {
	attr.Validators = append(attr.Validators, notEmptyStringValidator{})
	return attr
}

type notEmptyStringValidator struct{}

func (notEmptyStringValidator) Description(context.Context) string {
	return "must not be empty"
}

func (v notEmptyStringValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (notEmptyStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() != "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value",
		fmt.Sprintf("%s must not be empty. Remove the attribute to leave the current value unchanged.", req.Path))
}

func optionalComputedBool(description string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Description: description,
		Optional:    true,
		Computed:    true,
		PlanModifiers: []planmodifier.Bool{
			boolplanmodifier.UseStateForUnknown(),
		},
	}
}

// writeOnlySettingNote is appended to settings the Kinde API accepts but does
// not return when an organization is read.
const writeOnlySettingNote = " Kinde does not return this setting, so Terraform cannot detect changes made outside Terraform, and removing it from configuration leaves the current value in Kinde."

func (r *OrganizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Kinde organization.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the organization.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"code": schema.StringAttribute{
				Description: "The organization code.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the organization.",
				Required:    true,
			},
			"external_id":            optionalComputedString("The external ID of the organization."),
			"background_color":       optionalComputedString("The background color of the organization's theme."),
			"button_color":           optionalComputedString("The button color of the organization's theme."),
			"button_text_color":      optionalComputedString("The button text color of the organization's theme."),
			"link_color":             optionalComputedString("The link color of the organization's theme."),
			"background_color_dark":  optionalComputedString("The background color of the organization's dark theme."),
			"button_color_dark":      optionalComputedString("The button color of the organization's dark theme."),
			"button_text_color_dark": optionalComputedString("The button text color of the organization's dark theme."),
			"link_color_dark":        optionalComputedString("The link color of the organization's dark theme."),
			"theme_code":             optionalComputedString("The theme code of the organization: `light`, `dark` or `user_preference`."),
			"handle":                 optionalComputedString("The organization handle."),
			"is_auto_membership_enabled": optionalComputedBool(
				"Whether users who sign up are automatically added to the organization.",
			),
			"allowed_domains": schema.SetAttribute{
				Description: "Email domains used with `is_auto_join_domain_list` to add users to the organization automatically.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"is_auto_join_domain_list": schema.BoolAttribute{
				Description: "Whether users with an email address in `allowed_domains` automatically join the organization." + writeOnlySettingNote,
				Optional:    true,
			},
			"is_enable_advanced_orgs": schema.BoolAttribute{
				Description: "Whether advanced organization features are enabled. Requires a Kinde plan that includes advanced organizations." + writeOnlySettingNote,
				Optional:    true,
			},
			"is_enforce_mfa": schema.BoolAttribute{
				Description: "Whether multi-factor authentication is required for members of the organization." + writeOnlySettingNote,
				Optional:    true,
			},
			"sender_name":  notEmpty(optionalComputedString("The name emails to organization members are sent from.")),
			"sender_email": notEmpty(optionalComputedString("The email address emails to organization members are sent from.")),
			"is_suspended": optionalComputedBool("Whether the organization is suspended."),
			"created_on": schema.StringAttribute{
				Description: "The timestamp when the organization was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *OrganizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *OrganizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OrganizationResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &management_api.CreateOrganizationReq{
		Name: plan.Name.ValueString(),
	}

	handle, hasHandle := stringValueIfSet(plan.Handle)
	if hasHandle {
		createReq.Handle = management_api.NewOptString(handle)
	}

	created, err := expectResponse[*management_api.CreateOrganizationResponse](r.client.CreateOrganization(ctx, createReq))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Organization",
			fmt.Sprintf("Could not create organization: %s", err),
		)
		return
	}

	code := created.Organization.Value.Code.Value
	if code == "" {
		resp.Diagnostics.AddError(
			"Error Creating Organization",
			"Kinde did not return a code for the created organization.",
		)
		return
	}

	// Apply optional attributes immediately after creation when requested.
	if updateReq, needsUpdate := buildOrganizationUpdateRequest(ctx, plan, &resp.Diagnostics); needsUpdate {
		if resp.Diagnostics.HasError() {
			r.cleanupOrganizationOnCreateFailure(ctx, code, &resp.Diagnostics, "update")
			return
		}

		if err := r.updateOrganization(ctx, code, updateReq); err != nil {
			r.cleanupOrganizationOnCreateFailure(ctx, code, &resp.Diagnostics, "update")
			resp.Diagnostics.AddError(
				"Error Updating Organization",
				fmt.Sprintf("Could not update organization code %s after create: %s", code, err),
			)
			return
		}
	}

	organization, err := r.getOrganization(ctx, code)
	if err != nil {
		r.cleanupOrganizationOnCreateFailure(ctx, code, &resp.Diagnostics, "read")
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization code %s: %s", code, err),
		)
		return
	}

	fallbackHandle := ""
	if hasHandle {
		fallbackHandle = handle
	}
	resp.Diagnostics.Append(mapOrganizationToState(organization, &plan, fallbackHandle)...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

// cleanupOrganizationOnCreateFailure best-effort deletes an organization that
// was successfully created but could not be fully configured, so that a
// failed Create does not leave an orphaned organization that Terraform state
// never tracks (and that `terraform destroy` therefore cannot clean up).
func (r *OrganizationResource) cleanupOrganizationOnCreateFailure(ctx context.Context, code string, diags *diag.Diagnostics, step string) {
	err := r.deleteOrganization(ctx, code)
	if err == nil || isNotFoundError(err) {
		return
	}

	tflog.Warn(ctx, "Failed to clean up organization after create failure", map[string]interface{}{
		"code":  code,
		"error": err.Error(),
	})
	diags.AddWarning(
		"Organization Create Rollback Failed",
		fmt.Sprintf("Could not %s created organization and automatic rollback also failed for organization code %s: %s. Manual intervention may be required to delete the partially created organization.", step, code, err),
	)
}

func (r *OrganizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OrganizationResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	organization, err := r.getOrganization(ctx, state.Code.ValueString())
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization code %s: %s", state.Code.ValueString(), err),
		)
		return
	}

	resp.Diagnostics.Append(mapOrganizationToState(organization, &state, "")...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *OrganizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan OrganizationResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	code := plan.Code.ValueString()

	updateReq, _ := buildOrganizationUpdateRequest(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.updateOrganization(ctx, code, updateReq); err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Organization",
			fmt.Sprintf("Could not update organization code %s: %s", code, err),
		)
		return
	}

	organization, err := r.getOrganization(ctx, code)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization code %s: %s", code, err),
		)
		return
	}

	resp.Diagnostics.Append(mapOrganizationToState(organization, &plan, "")...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *OrganizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OrganizationResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.deleteOrganization(ctx, state.Code.ValueString())
	if err != nil {
		if isNotFoundError(err) {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Organization",
			fmt.Sprintf("Could not delete organization code %s: %s", state.Code.ValueString(), err),
		)
		return
	}
}

func (r *OrganizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Get the organization by code
	organization, err := r.getOrganization(ctx, req.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization code %s: %s", req.ID, err),
		)
		return
	}

	// Create a new state. Settings Kinde does not return stay null.
	state := OrganizationResourceModel{
		IsAutoJoinDomainList: types.BoolNull(),
		IsEnableAdvancedOrgs: types.BoolNull(),
		IsEnforceMFA:         types.BoolNull(),
	}

	resp.Diagnostics.Append(mapOrganizationToState(organization, &state, "")...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Set the state
	diags := resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *OrganizationResource) getOrganization(ctx context.Context, code string) (*management_api.GetOrganizationResponse, error) {
	return expectResponse[*management_api.GetOrganizationResponse](
		r.client.GetOrganization(ctx, management_api.GetOrganizationParams{Code: code}),
	)
}

func (r *OrganizationResource) updateOrganization(ctx context.Context, code string, req management_api.UpdateOrganizationReq) error {
	_, err := expectResponse[*management_api.SuccessResponse](
		r.client.UpdateOrganization(ctx, management_api.NewOptUpdateOrganizationReq(req), management_api.UpdateOrganizationParams{OrgCode: code}),
	)
	return err
}

func (r *OrganizationResource) deleteOrganization(ctx context.Context, code string) error {
	_, err := expectResponse[*management_api.SuccessResponse](
		r.client.DeleteOrganization(ctx, management_api.DeleteOrganizationParams{OrgCode: code}),
	)
	return err
}

// buildOrganizationUpdateRequest sends every attribute the plan sets. It
// reports whether anything beyond the name is set, which Create uses to skip
// the follow-up update.
func buildOrganizationUpdateRequest(ctx context.Context, plan OrganizationResourceModel, diags *diag.Diagnostics) (management_api.UpdateOrganizationReq, bool) {
	req := management_api.UpdateOrganizationReq{
		Name: management_api.NewOptString(plan.Name.ValueString()),
	}

	var needsUpdate bool

	setString := func(value types.String, target *management_api.OptString) {
		if v, ok := stringValueIfSet(value); ok && v != "" {
			*target = management_api.NewOptString(v)
			needsUpdate = true
		}
	}
	setNilString := func(value types.String, target *management_api.OptNilString) {
		if v, ok := stringValueIfSet(value); ok && v != "" {
			*target = management_api.NewOptNilString(v)
			needsUpdate = true
		}
	}
	setBool := func(value types.Bool, target *management_api.OptBool) {
		if !value.IsNull() && !value.IsUnknown() {
			*target = management_api.NewOptBool(value.ValueBool())
			needsUpdate = true
		}
	}

	setString(plan.ExternalID, &req.ExternalID)
	setString(plan.BackgroundColor, &req.BackgroundColor)
	setString(plan.ButtonColor, &req.ButtonColor)
	setString(plan.ButtonTextColor, &req.ButtonTextColor)
	setString(plan.LinkColor, &req.LinkColor)
	setString(plan.BackgroundColorDark, &req.BackgroundColorDark)
	setString(plan.ButtonColorDark, &req.ButtonColorDark)
	setString(plan.ButtonTextColorDark, &req.ButtonTextColorDark)
	setString(plan.LinkColorDark, &req.LinkColorDark)
	setString(plan.Handle, &req.Handle)
	setNilString(plan.SenderName, &req.SenderName)
	setNilString(plan.SenderEmail, &req.SenderEmail)

	if v, ok := stringValueIfSet(plan.ThemeCode); ok && v != "" {
		req.ThemeCode = management_api.NewOptUpdateOrganizationReqThemeCode(management_api.UpdateOrganizationReqThemeCode(v))
		needsUpdate = true
	}

	setBool(plan.IsAutoMembershipEnabled, &req.IsAutoMembershipEnabled)
	setBool(plan.IsAutoJoinDomainList, &req.IsAutoJoinDomainList)
	setBool(plan.IsEnableAdvancedOrgs, &req.IsEnableAdvancedOrgs)
	setBool(plan.IsEnforceMFA, &req.IsEnforceMfa)
	setBool(plan.IsSuspended, &req.IsSuspended)

	if !plan.AllowedDomains.IsNull() && !plan.AllowedDomains.IsUnknown() {
		domains := []string{}
		diags.Append(plan.AllowedDomains.ElementsAs(ctx, &domains, false)...)
		req.AllowedDomains = domains
		needsUpdate = true
	}

	return req, needsUpdate
}

// mapOrganizationToState copies what Kinde returns into the model. Settings
// Kinde does not return (is_auto_join_domain_list, is_enable_advanced_orgs,
// is_enforce_mfa) keep the value already in the model.
func mapOrganizationToState(org *management_api.GetOrganizationResponse, model *OrganizationResourceModel, fallbackHandle string) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(org.Code.Value)
	model.Code = types.StringValue(org.Code.Value)
	model.Name = types.StringValue(org.Name.Value)
	model.CreatedOn = organizationCreatedOn(org.CreatedOn)

	switch {
	case org.ThemeCode.Set:
		model.ThemeCode = types.StringValue(string(org.ThemeCode.Value))
	case org.ColorScheme.Set:
		model.ThemeCode = types.StringValue(string(org.ColorScheme.Value))
	default:
		model.ThemeCode = types.StringNull()
	}

	switch {
	case org.Handle.Set && !org.Handle.Null:
		model.Handle = types.StringValue(org.Handle.Value)
	case fallbackHandle != "":
		model.Handle = types.StringValue(fallbackHandle)
	default:
		model.Handle = types.StringNull()
	}

	model.ExternalID = optNilStringValue(org.ExternalID)
	model.SenderName = optNilStringValue(org.SenderName)
	model.SenderEmail = optNilStringValue(org.SenderEmail)

	model.BackgroundColor = colorHex(org.BackgroundColor.Set && !org.BackgroundColor.Null, org.BackgroundColor.Value.Hex)
	model.ButtonColor = colorHex(org.ButtonColor.Set && !org.ButtonColor.Null, org.ButtonColor.Value.Hex)
	model.ButtonTextColor = colorHex(org.ButtonTextColor.Set && !org.ButtonTextColor.Null, org.ButtonTextColor.Value.Hex)
	model.LinkColor = colorHex(org.LinkColor.Set && !org.LinkColor.Null, org.LinkColor.Value.Hex)
	model.BackgroundColorDark = colorHex(org.BackgroundColorDark.Set && !org.BackgroundColorDark.Null, org.BackgroundColorDark.Value.Hex)
	model.ButtonColorDark = colorHex(org.ButtonColorDark.Set && !org.ButtonColorDark.Null, org.ButtonColorDark.Value.Hex)
	model.ButtonTextColorDark = colorHex(org.ButtonTextColorDark.Set && !org.ButtonTextColorDark.Null, org.ButtonTextColorDark.Value.Hex)
	model.LinkColorDark = colorHex(org.LinkColorDark.Set && !org.LinkColorDark.Null, org.LinkColorDark.Value.Hex)

	model.IsAutoMembershipEnabled = types.BoolValue(org.IsAutoMembershipEnabled.Or(false))
	model.IsSuspended = types.BoolValue(org.IsSuspended.Or(false))

	domains := make([]attr.Value, 0, len(org.AllowedDomains))
	for _, domain := range org.AllowedDomains {
		domains = append(domains, types.StringValue(domain))
	}
	allowedDomains, d := types.SetValue(types.StringType, domains)
	diags.Append(d...)
	model.AllowedDomains = allowedDomains

	if model.IsAutoJoinDomainList.IsUnknown() {
		model.IsAutoJoinDomainList = types.BoolNull()
	}
	if model.IsEnableAdvancedOrgs.IsUnknown() {
		model.IsEnableAdvancedOrgs = types.BoolNull()
	}
	if model.IsEnforceMFA.IsUnknown() {
		model.IsEnforceMFA = types.BoolNull()
	}

	return diags
}

// organizationCreatedOn normalises Kinde's timestamp to RFC 3339, as the
// legacy SDK did, so existing state does not change.
func organizationCreatedOn(value management_api.OptString) types.String {
	if !value.Set || value.Value == "" {
		return types.StringNull()
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value.Value); err == nil {
		return types.StringValue(parsed.Format(time.RFC3339))
	}
	return types.StringValue(value.Value)
}

func optNilStringValue(value management_api.OptNilString) types.String {
	if !value.Set || value.Null {
		return types.StringNull()
	}
	return types.StringValue(value.Value)
}

func colorHex(set bool, hex management_api.OptString) types.String {
	if !set || !hex.Set {
		return types.StringNull()
	}
	return types.StringValue(hex.Value)
}

func stringValueIfSet(value types.String) (string, bool) {
	if value.IsNull() || value.IsUnknown() {
		return "", false
	}
	return value.ValueString(), true
}
