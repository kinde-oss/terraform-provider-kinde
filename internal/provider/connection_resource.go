// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

var (
	_ resource.Resource                = &ConnectionResource{}
	_ resource.ResourceWithImportState = &ConnectionResource{}
)

func NewConnectionResource() resource.Resource {
	return &ConnectionResource{}
}

type ConnectionResource struct {
	client *management_api.Client
}

// connectionTrustModes are the values Kinde accepts for options.trust_mode.
var connectionTrustModes = []string{"none", "validate", "trust"}

// ConnectionOptionsModel represents OAuth2 connection options.
type ConnectionOptionsModel struct {
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	TrustMode    types.String `tfsdk:"trust_mode"`
}

// IsEmpty returns true if every field is null or empty.
func (m *ConnectionOptionsModel) IsEmpty() bool {
	if m == nil {
		return true
	}
	// Consider both null and empty string as empty.
	isEmpty := func(value types.String) bool { return value.IsNull() || value.ValueString() == "" }
	return isEmpty(m.ClientID) && isEmpty(m.ClientSecret) && isEmpty(m.TrustMode)
}

// Validate ensures both fields are either both set or both null.
func (m *ConnectionOptionsModel) Validate() error {
	if m == nil {
		return nil
	}

	// If either field is set, both must be set
	if (!m.ClientID.IsNull() || !m.ClientSecret.IsNull()) &&
		(m.ClientID.IsNull() || m.ClientSecret.IsNull()) {
		return fmt.Errorf("both client_id and client_secret must be set if either is provided")
	}

	return nil
}

// toCreateOptions converts the model to the OAuth2 options of a create request.
func (m *ConnectionOptionsModel) toCreateOptions() management_api.CreateConnectionReqOptions {
	opts := management_api.CreateConnectionReqOptions0{}
	if m != nil {
		if value, ok := stringValueIfSet(m.ClientID); ok && value != "" {
			opts.ClientID = management_api.NewOptString(value)
		}
		if value, ok := stringValueIfSet(m.ClientSecret); ok && value != "" {
			opts.ClientSecret = management_api.NewOptString(value)
		}
		if value, ok := stringValueIfSet(m.TrustMode); ok && value != "" {
			opts.TrustMode = management_api.NewOptCreateConnectionReqOptions0TrustMode(management_api.CreateConnectionReqOptions0TrustMode(value))
		}
	}
	return management_api.NewCreateConnectionReqOptions0CreateConnectionReqOptions(opts)
}

// toUpdateOptions converts the model to the OAuth2 options of an update request.
func (m *ConnectionOptionsModel) toUpdateOptions() management_api.UpdateConnectionReqOptions {
	opts := management_api.UpdateConnectionReqOptions0{}
	if m != nil {
		if value, ok := stringValueIfSet(m.ClientID); ok && value != "" {
			opts.ClientID = management_api.NewOptString(value)
		}
		if value, ok := stringValueIfSet(m.ClientSecret); ok && value != "" {
			opts.ClientSecret = management_api.NewOptString(value)
		}
		if value, ok := stringValueIfSet(m.TrustMode); ok && value != "" {
			opts.TrustMode = management_api.NewOptUpdateConnectionReqOptions0TrustMode(management_api.UpdateConnectionReqOptions0TrustMode(value))
		}
	}
	return management_api.NewUpdateConnectionReqOptions0UpdateConnectionReqOptions(opts)
}

// ConnectionResourceModel represents the resource model.
type ConnectionResourceModel struct {
	ID          types.String            `tfsdk:"id"`
	Name        types.String            `tfsdk:"name"`
	DisplayName types.String            `tfsdk:"display_name"`
	Strategy    types.String            `tfsdk:"strategy"`
	Options     *ConnectionOptionsModel `tfsdk:"options"`
}

// Plan modifier for options.
type optionsEmptyPreserveModifier struct{}

func (m optionsEmptyPreserveModifier) Description(ctx context.Context) string {
	return "Handles options removal and preserves plan values since API never returns sensitive values."
}

func (m optionsEmptyPreserveModifier) MarkdownDescription(ctx context.Context) string {
	return "Handles options removal and preserves plan values since API never returns sensitive values."
}

func (m optionsEmptyPreserveModifier) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	// If config has a value, use it.
	if !req.ConfigValue.IsNull() {
		resp.PlanValue = req.ConfigValue
		return
	}

	// If state has a value, preserve it.
	if !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
		return
	}

	// Otherwise, use null.
	resp.PlanValue = req.ConfigValue
}

func (r *ConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_connection"
}

func (r *ConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a connection in Kinde.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "ID of the connection",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the connection",
				Required:            true,
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Display name of the connection",
				Required:            true,
			},
			"strategy": schema.StringAttribute{
				MarkdownDescription: "Strategy of the connection. Changing this forces a new connection to be created, because the Kinde API does not support updating the strategy of an existing connection.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"options": schema.SingleNestedAttribute{
				MarkdownDescription: `Options for the connection. Required for OAuth2 connections.

**Warning:** Terraform state is not encrypted by default. The ` + "`client_id`" + ` and ` + "`client_secret`" + ` values are stored in state (even when marked as sensitive) and may be written to local state files and remote backends. Use an encrypted remote backend (for example Terraform Cloud/Enterprise, or S3 with ` + "`encrypt = true`" + ` and SSE-KMS).

Example (S3 backend with KMS):

~~~hcl
terraform {
  backend "s3" {
    bucket     = "my-tf-state"
    key        = "kinde/terraform.tfstate"
    region     = "us-east-1"
    encrypt    = true
    kms_key_id = "arn:aws:kms:..."
  }
}
~~~

See: https://developer.hashicorp.com/terraform/language/state/sensitive-data`,
				Optional:      true,
				PlanModifiers: []planmodifier.Object{&optionsEmptyPreserveModifier{}},
				Attributes: map[string]schema.Attribute{
					"client_id": schema.StringAttribute{
						Optional:  true,
						Sensitive: true,
					},
					"client_secret": schema.StringAttribute{
						Optional:  true,
						Sensitive: true,
					},
					"trust_mode": schema.StringAttribute{
						MarkdownDescription: "How email addresses from this connection are trusted when matching existing users: " +
							"`none` never merges on email alone, `validate` sends a one-time code to the address on first sign-in and merges once it is verified, " +
							"and `trust` merges immediately. Kinde does not return this setting, so changes made outside Terraform are not detected.",
						Optional: true,
					},
				},
			},
		},
	}
}

func (r *ConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ConnectionResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &management_api.CreateConnectionReq{
		Name:        management_api.NewOptString(plan.Name.ValueString()),
		DisplayName: management_api.NewOptString(plan.DisplayName.ValueString()),
		Strategy:    management_api.NewOptCreateConnectionReqStrategy(management_api.CreateConnectionReqStrategy(plan.Strategy.ValueString())),
	}

	if plan.Options != nil {
		if err := checkOptionsSupported(plan.Strategy.ValueString()); err != nil {
			resp.Diagnostics.AddError(
				"Error Converting Options",
				fmt.Sprintf("Could not convert options: %s", err),
			)
			return
		}
		createReq.Options = management_api.NewOptCreateConnectionReqOptions(plan.Options.toCreateOptions())
	}

	created, err := expectResponse[*management_api.CreateConnectionResponse](r.client.CreateConnection(ctx, createReq))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Connection",
			fmt.Sprintf("Could not create connection: %s", err),
		)
		return
	}

	connectionID := created.Connection.Value.ID.Value
	if connectionID == "" {
		resp.Diagnostics.AddError(
			"Error Creating Connection",
			"Kinde did not return an ID for the created connection.",
		)
		return
	}

	// Set ID from response, keep other fields from plan including options
	plan.ID = types.StringValue(connectionID)

	// Store plan in state, including options with sensitive values
	// We'll rely on state encryption for security
	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *ConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ConnectionResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	res, err := expectResponse[*management_api.Connection](r.client.GetConnection(ctx, management_api.GetConnectionParams{ConnectionID: state.ID.ValueString()}))
	if err != nil {
		if isNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Connection",
			fmt.Sprintf("Could not read connection ID %s: %s", state.ID.ValueString(), err),
		)
		return
	}

	// Set basic fields from API response
	conn := res.Connection.Value
	state.ID = types.StringValue(conn.ID.Value)
	state.Name = types.StringValue(conn.Name.Value)
	state.DisplayName = types.StringValue(conn.DisplayName.Value)
	state.Strategy = types.StringValue(conn.Strategy.Value)

	// API doesn't return sensitive options, so preserve them from state
	// We're relying on state encryption for security

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *ConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq := &management_api.UpdateConnectionReq{
		Name:        management_api.NewOptString(plan.Name.ValueString()),
		DisplayName: management_api.NewOptString(plan.DisplayName.ValueString()),
	}

	if plan.Options != nil {
		if err := checkOptionsSupported(plan.Strategy.ValueString()); err != nil {
			resp.Diagnostics.AddError(
				"Error Converting Options",
				fmt.Sprintf("Could not convert options: %s", err),
			)
			return
		}
		updateReq.Options = management_api.NewOptUpdateConnectionReqOptions(plan.Options.toUpdateOptions())
	}

	_, err := expectResponse[*management_api.SuccessResponse](r.client.UpdateConnection(ctx, updateReq, management_api.UpdateConnectionParams{ConnectionID: plan.ID.ValueString()}))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Connection",
			fmt.Sprintf("Could not update connection ID %s: %s", plan.ID.ValueString(), err),
		)
		return
	}

	// Store plan in state, including options with sensitive values
	// We'll rely on state encryption for security
	diags := resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
}

func (r *ConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ConnectionResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := expectResponse[*management_api.SuccessResponse](r.client.DeleteConnection(ctx, management_api.DeleteConnectionParams{ConnectionID: state.ID.ValueString()}))
	if err != nil {
		if isNotFoundError(err) {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Connection",
			fmt.Sprintf("Could not delete connection ID %s: %s", state.ID.ValueString(), err),
		)
		return
	}
}

func (r *ConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import just the ID, the Read method will handle the rest
	// Note that sensitive options won't be imported and will need to be set in configuration
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)

	// Add a warning about sensitive values
	resp.Diagnostics.AddWarning(
		"Sensitive Values Not Imported",
		"Sensitive connection options like client_id and client_secret cannot be imported and must be set in your configuration. "+
			"After import, you'll need to set these values in your configuration before making any changes that would trigger an update.",
	)
}

// checkOptionsSupported reports whether the provider can send options for
// the strategy. Only OAuth2 (social) connection options are supported.
func checkOptionsSupported(strategy string) error {
	if !strings.HasPrefix(strategy, "oauth2:") {
		return fmt.Errorf("unsupported strategy: %s", strategy)
	}
	return nil
}

func (r *ConnectionResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data ConnectionResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate strategy
	if !data.Strategy.IsNull() {
		strategy := data.Strategy.ValueString()
		if strings.HasPrefix(strategy, "oauth2:") {
			if data.Options == nil {
				resp.Diagnostics.AddError(
					"Missing OAuth2 Options",
					"options must be set for OAuth2 connections. Use an explicit empty object (`options = {}`) to intentionally clear sensitive values, or provide both client_id and client_secret.",
				)
				return
			}

			if data.Options.IsEmpty() {
				return
			}

			if trustMode, ok := stringValueIfSet(data.Options.TrustMode); ok && !slices.Contains(connectionTrustModes, trustMode) {
				resp.Diagnostics.AddAttributeError(
					path.Root("options").AtName("trust_mode"),
					"Invalid Trust Mode",
					fmt.Sprintf("trust_mode must be one of %s, got %q.", strings.Join(connectionTrustModes, ", "), trustMode),
				)
				return
			}

			if err := data.Options.Validate(); err != nil {
				resp.Diagnostics.AddError(
					"Invalid Options Configuration",
					err.Error(),
				)
				return
			}
		} else {
			if data.Options != nil && !data.Options.IsEmpty() {
				resp.Diagnostics.AddError(
					"Unsupported Options",
					"options is only supported for OAuth2 connection strategies.",
				)
				return
			}
		}
	}
}
