// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package sites

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

// NewSessionGamesDataSource is the factory for caputchin_site_session_games.
func NewSessionGamesDataSource() datasource.DataSource {
	return &sessionGamesDataSource{}
}

type sessionGamesDataSource struct {
	client *client.Client
}

type sessionGamesModel struct {
	SiteID  types.String `tfsdk:"site_id"`
	GameIDs types.List   `tfsdk:"game_ids"`
}

// Wire shape of GET /sites/{id}/stats/games (AvailableGamesResponse). A null
// id is the row for sessions that never had a game chosen.
type apiSessionGames struct {
	Games []struct {
		ID *string `json:"id"`
	} `json:"games"`
}

func (d *sessionGamesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_site_session_games"
}

func (d *sessionGamesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Games seen in a site key's sessions over the last year (the game filter of the dashboard's session log).",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:    true,
				Description: "Site identifier.",
			},
			"game_ids": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Distinct game ids, in the order the API returns them. Sessions that never had a game chosen are left out, as in the dashboard filter.",
			},
		},
	}
}

func (d *sessionGamesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"unexpected-provider-data",
			fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug.", req.ProviderData),
		)
		return
	}
	d.client = c
}

func (d *sessionGamesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	// Read the one argument by path: Config.Get into a struct without the
	// computed attributes fails with a value conversion error.
	var siteID types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("site_id"), &siteID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var games apiSessionGames
	p := "/v1/management/sites/" + url.PathEscape(siteID.ValueString()) + "/stats/games"
	if err := d.client.Get(ctx, p, &games); err != nil {
		resp.Diagnostics.AddError("site-session-games-read-failed", err.Error())
		return
	}

	ids := games.gameIDs(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, sessionGamesModel{SiteID: siteID, GameIDs: ids})...)
}

func (g apiSessionGames) gameIDs(ctx context.Context, diags *diag.Diagnostics) types.List {
	ids := make([]string, 0, len(g.Games))
	for _, game := range g.Games {
		if game.ID != nil {
			ids = append(ids, *game.ID)
		}
	}
	list, listDiags := types.ListValueFrom(ctx, types.StringType, ids)
	diags.Append(listDiags...)
	return list
}
