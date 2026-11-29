// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kinde-oss/kinde-go/kinde/management_api"
)

var _ datasource.DataSource = &APIScopesDataSource{}

func NewAPIScopesDataSource() datasource.DataSource {
	return &APIScopesDataSource{}
}

type APIScopesDataSource struct {
	client *management_api.Client
}

type APIScopesDataSourceModel struct {
	APIID  types.String    `tfsdk:"api_id"`
	Scopes []APIScopeModel `tfsdk:"scopes"`
}

type APIScopeModel struct {
	ID          types.String `tfsdk:"id"`
	Key         types.String `tfsdk:"key"`
	Description types.String `tfsdk:"description"`
}

func (d *APIScopesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_scopes"
}

func (d *APIScopesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Use this data source to list the scopes of a Kinde API, for example to look up the IDs of Kinde Management API scopes by key.",

		Attributes: map[string]schema.Attribute{
			"api_id": schema.StringAttribute{
				MarkdownDescription: "ID of the API",
				Required:            true,
			},
			"scopes": schema.ListNestedAttribute{
				MarkdownDescription: "Scopes of the API",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "ID of the scope",
							Computed:            true,
						},
						"key": schema.StringAttribute{
							MarkdownDescription: "Key of the scope, for example `read:users`",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "Description of the scope",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *APIScopesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*Clients)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *provider.Clients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	d.client = clients.Management
}

func (d *APIScopesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data APIScopesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	scopes, err := expectResponse[*management_api.GetAPIScopesResponse](d.client.GetAPIScopes(ctx, management_api.GetAPIScopesParams{APIID: data.APIID.ValueString()}))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading API Scopes",
			fmt.Sprintf("Could not read scopes of API ID %s: %s", data.APIID.ValueString(), err),
		)
		return
	}

	data.Scopes = make([]APIScopeModel, 0, len(scopes.Scopes))
	for _, scope := range scopes.Scopes {
		data.Scopes = append(data.Scopes, APIScopeModel{
			ID:          types.StringValue(scope.ID.Value),
			Key:         types.StringValue(scope.Key.Value),
			Description: types.StringValue(scope.Description.Value),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
