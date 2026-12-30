// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package sites

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

// NewSetupCheckDataSource is the factory for caputchin_site_setup_check.
func NewSetupCheckDataSource() datasource.DataSource {
	return &setupCheckDataSource{}
}

type setupCheckDataSource struct {
	client *client.Client
}

type setupCheckModel struct {
	SiteID          types.String `tfsdk:"site_id"`
	Since           types.Int64  `tfsdk:"since"`
	WidgetLoaded    types.Bool   `tfsdk:"widget_loaded"`
	ChallengeSolved types.Bool   `tfsdk:"challenge_solved"`
	ServerVerified  types.Bool   `tfsdk:"server_verified"`
	Failure         types.String `tfsdk:"failure"`
}

// Wire shape of GET /me/sites/{siteId}/setup-check (MeSiteSetupCheckResponse).
type apiSetupCheck struct {
	WidgetLoaded    bool    `json:"widget_loaded"`
	ChallengeSolved bool    `json:"challenge_solved"`
	ServerVerified  bool    `json:"server_verified"`
	Failure         *string `json:"failure"`
}

func (d *setupCheckDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_site_setup_check"
}

func (d *setupCheckDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The dashboard's \"Test it now\" check for a site key: whether its real traffic in the last 15 minutes loaded the widget, solved a challenge and was verified by your server, and why the first open step is open. Read once per plan or refresh; it never creates traffic. Needs an account-PAT: a troop-PAT is refused (`team-pat-not-supported`).",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:    true,
				Description: "Site identifier.",
			},
			"since": schema.Int64Attribute{
				Optional:    true,
				Description: "Count only traffic from this moment on, in epoch milliseconds. The server clamps it to the last 15 minutes and to now; unset means the last 15 minutes.",
				Validators:  []validator.Int64{int64validator.Between(1, 999_999_999_999_999)},
			},
			"widget_loaded": schema.BoolAttribute{
				Computed:    true,
				Description: "A session of this site key started, or was solved, verified or refused, in the window (the widget loaded on a page).",
			},
			"challenge_solved": schema.BoolAttribute{
				Computed:    true,
				Description: "A session was solved in the window, or a token from an earlier solve reached `/siteverify` in it.",
			},
			"server_verified": schema.BoolAttribute{
				Computed:    true,
				Description: "A session was confirmed in the window by a `/siteverify` call from your server.",
			},
			"failure": schema.StringAttribute{
				Computed: true,
				Description: "Why the first open step is open, or null while nothing has gone wrong: `challenge_blocked`, `rate_limited`, " +
					"`game_too_fast`, `too_many_attempts`, `input_not_human`, `solve_rejected`, `siteverify_rejected`, `siteverify_wrong_secret` or `siteverify_missing`.",
			},
		},
	}
}

func (d *setupCheckDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *setupCheckDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg setupCheckModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var check apiSetupCheck
	if err := d.client.Get(ctx, setupCheckPath(cfg.SiteID.ValueString(), cfg.Since), &check); err != nil {
		resp.Diagnostics.AddError("site-setup-check-read-failed", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, setupCheckModel{
		SiteID:          cfg.SiteID,
		Since:           cfg.Since,
		WidgetLoaded:    types.BoolValue(check.WidgetLoaded),
		ChallengeSolved: types.BoolValue(check.ChallengeSolved),
		ServerVerified:  types.BoolValue(check.ServerVerified),
		Failure:         types.StringPointerValue(check.Failure),
	})...)
}

func setupCheckPath(siteID string, since types.Int64) string {
	p := "/v1/management/me/sites/" + url.PathEscape(siteID) + "/setup-check"
	if !since.IsNull() && !since.IsUnknown() {
		p += "?since=" + strconv.FormatInt(since.ValueInt64(), 10)
	}
	return p
}
