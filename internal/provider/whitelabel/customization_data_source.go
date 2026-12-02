// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package whitelabel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

var (
	_ datasource.DataSource                     = (*customizationDataSource)(nil)
	_ datasource.DataSourceWithConfigure        = (*customizationDataSource)(nil)
	_ datasource.DataSourceWithConfigValidators = (*customizationDataSource)(nil)
)

// NewCustomizationDataSource is the factory for caputchin_game_customization:
// the dashboard game editor's detail for one game at a troop or site key
// (GET game-customization/customization?game=).
func NewCustomizationDataSource() datasource.DataSource {
	return &customizationDataSource{}
}

type customizationDataSource struct {
	client *client.Client
}

type customizationModel struct {
	TroopID           types.String         `tfsdk:"troop_id"`
	SiteID            types.String         `tfsdk:"site_id"`
	GameID            types.String         `tfsdk:"game_id"`
	IsMarketplace     types.Bool           `tfsdk:"is_marketplace"`
	AffectedSiteCount types.Int64          `tfsdk:"affected_site_count"`
	ManifestURL       types.String         `tfsdk:"manifest_url"`
	ManifestError     types.String         `tfsdk:"manifest_error"`
	PinnedVersionID   types.String         `tfsdk:"pinned_version_id"`
	AutoUpdate        types.Bool           `tfsdk:"auto_update"`
	UpdateAvailable   types.Bool           `tfsdk:"update_available"`
	Axes              jsontypes.Normalized `tfsdk:"axes"`
	RunArtifact       jsontypes.Normalized `tfsdk:"run_artifact"`
}

// customizationWire mirrors the `game` object of the customization detail
// response. `axes` and `run_artifact` stay raw: their nested shapes are
// free-form (game schemas, preset values) and are exposed as JSON.
type customizationWire struct {
	ID                string          `json:"id"`
	IsMarketplace     bool            `json:"is_marketplace"`
	AffectedSiteCount int64           `json:"affected_site_count"`
	ManifestURL       *string         `json:"manifest_url"`
	ManifestError     *string         `json:"manifest_error"`
	Axes              json.RawMessage `json:"axes"`
	RunArtifact       json.RawMessage `json:"run_artifact"`
	PinnedVersionID   *string         `json:"pinned_version_id"`
	AutoUpdate        bool            `json:"auto_update"`
	UpdateAvailable   bool            `json:"update_available"`
}

type customizationEnvelope struct {
	Game customizationWire `json:"game"`
}

// customizationPath builds the per-game editor detail endpoint.
func customizationPath(troopID, siteID, gameID types.String) string {
	scope, id := scopeSegment(troopID, siteID)
	q := url.Values{}
	q.Set("game", gameID.ValueString())
	return fmt.Sprintf("/v1/management/%s/%s/game-customization/customization?%s", scope, id, q.Encode())
}

func (d *customizationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_game_customization"
}

func (d *customizationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The full customization detail of one game at a troop or site key, as the dashboard's game editor shows it: per axis the bundled presets, the effective field schema and the troop / site preset banks, plus whether it is a marketplace game, how many site keys an edit affects, the manifest url or error, the install state and, for a custom game, its run artifact. Set exactly one of `troop_id` / `site_id`. The read fails with a 404 when the scope has not registered the game (a site key also sees games registered at its troop). Use `jsondecode()` on `axes` and `run_artifact`.",
		Attributes: map[string]schema.Attribute{
			"troop_id": schema.StringAttribute{
				Description: "Troop id. Exactly one of `troop_id` / `site_id` is required.",
				Optional:    true,
			},
			"site_id": schema.StringAttribute{
				Description: "Site id. Exactly one of `troop_id` / `site_id` is required.",
				Optional:    true,
			},
			"game_id": schema.StringAttribute{
				Description: "Game id, e.g. `caputchin/games/leaf`.",
				Required:    true,
			},
			"is_marketplace": schema.BoolAttribute{
				Description: "True for a marketplace game, false for a custom game.",
				Computed:    true,
			},
			"affected_site_count": schema.Int64Attribute{
				Description: "How many site keys an edit at this scope affects (always 1 at a site key).",
				Computed:    true,
			},
			"manifest_url": schema.StringAttribute{
				Description: "URL of the game's manifest (`caputchin.json`). Null for a custom game or when the manifest could not be read.",
				Computed:    true,
			},
			"manifest_error": schema.StringAttribute{
				Description: "Why a marketplace game's manifest could not be read. Null when it was read, and always null for a custom game.",
				Computed:    true,
			},
			"pinned_version_id": schema.StringAttribute{
				Description: "Pinned version of the install at this exact scope. Null when unpinned, or for a troop game read at a site key (managed at the troop).",
				Computed:    true,
			},
			"auto_update": schema.BoolAttribute{
				Description: "Whether the install at this exact scope follows new versions automatically. False for a troop game read at a site key.",
				Computed:    true,
			},
			"update_available": schema.BoolAttribute{
				Description: "Whether a newer version than the pinned one exists. False for a troop game read at a site key.",
				Computed:    true,
			},
			"axes": schema.StringAttribute{
				Description: "JSON object keyed by axis (`locale`, `skin`, `configuration`). Each holds `bundled` (the marketplace presets shipped with the game, null for a custom game), `schema` (the effective editable-field schema, or null), `troop` and `site` (the authored presets at each scope, preset name to values; `site` is empty at a troop).",
				Computed:    true,
				CustomType:  jsontypes.NormalizedType{},
			},
			"run_artifact": schema.StringAttribute{
				Description: "JSON object of the custom game's active run artifact (`version_hash`, `uploaded_at`, `self_check_ok`, `run`, `modules`), as `caputchin_custom_game_run_artifact` uploads it. Null for a marketplace game or a custom game with no upload yet.",
				Computed:    true,
				CustomType:  jsontypes.NormalizedType{},
			},
		},
	}
}

func (d *customizationDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("troop_id"), path.MatchRoot("site_id")),
	}
}

func (d *customizationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("unexpected-provider-data", fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug.", req.ProviderData))
		return
	}
	d.client = c
}

func (d *customizationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg customizationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var env customizationEnvelope
	if err := d.client.Get(ctx, customizationPath(cfg.TroopID, cfg.SiteID, cfg.GameID), &env); err != nil {
		resp.Diagnostics.AddError("game-customization-read-failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, customizationFromWire(cfg, env.Game))...)
}

// customizationFromWire keeps the configured scope and game and fills every
// computed attribute from the response.
func customizationFromWire(cfg customizationModel, w customizationWire) customizationModel {
	cfg.IsMarketplace = types.BoolValue(w.IsMarketplace)
	cfg.AffectedSiteCount = types.Int64Value(w.AffectedSiteCount)
	cfg.ManifestURL = types.StringPointerValue(w.ManifestURL)
	cfg.ManifestError = types.StringPointerValue(w.ManifestError)
	cfg.PinnedVersionID = types.StringPointerValue(w.PinnedVersionID)
	cfg.AutoUpdate = types.BoolValue(w.AutoUpdate)
	cfg.UpdateAvailable = types.BoolValue(w.UpdateAvailable)
	cfg.Axes = rawToNormalized(w.Axes)
	cfg.RunArtifact = rawToNormalized(w.RunArtifact)
	return cfg
}

// rawToNormalized exposes a raw JSON value as a normalized-JSON attribute;
// an absent value or JSON null becomes a Terraform null.
func rawToNormalized(raw json.RawMessage) jsontypes.Normalized {
	if len(raw) == 0 || string(raw) == "null" {
		return jsontypes.NewNormalizedNull()
	}
	return jsontypes.NewNormalizedValue(string(raw))
}
