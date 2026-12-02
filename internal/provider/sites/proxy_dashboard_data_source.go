// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package sites

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

var _ datasource.DataSourceWithValidateConfig = (*proxyDashboardDataSource)(nil)

// statsRanges mirrors RANGES in caputchin-platform packages/core/src/stats/range.ts.
var statsRanges = []string{"today", "yesterday", "last7days", "last28days", "alltime", "custom"}

// proxyDashboardScope tells the shared Proxy dashboard data source whether it
// reads one site key or a whole troop: the two endpoints return the same
// payload, keyed by `site_id` or `troop_id`.
type proxyDashboardScope struct {
	typeSuffix  string
	idAttribute string
	idNoun      string
	pathPrefix  string
	description string
}

var (
	siteProxyScope = proxyDashboardScope{
		typeSuffix:  "_site_proxy_dashboard",
		idAttribute: "site_id",
		idNoun:      "Site identifier.",
		pathPrefix:  "/v1/management/sites/",
		description: "Proxy page-gate dashboard of one site key: totals and time-series counts of gate outcomes (passthrough, challenge served, pass issued, access denied) over a date range. Aggregate counts only, no per-request data.",
	}
	troopProxyScope = proxyDashboardScope{
		typeSuffix:  "_troop_proxy_dashboard",
		idAttribute: "troop_id",
		idNoun:      "Troop identifier.",
		pathPrefix:  "/v1/management/troops/",
		description: "Proxy page-gate dashboard of a troop: the per-site payload of `caputchin_site_proxy_dashboard` summed across every site key in the troop. Aggregate counts only, no per-request data.",
	}
)

// NewSiteProxyDashboardDataSource is the factory for caputchin_site_proxy_dashboard.
func NewSiteProxyDashboardDataSource() datasource.DataSource {
	return &proxyDashboardDataSource{scope: siteProxyScope}
}

// NewTroopProxyDashboardDataSource is the factory for caputchin_troop_proxy_dashboard.
func NewTroopProxyDashboardDataSource() datasource.DataSource {
	return &proxyDashboardDataSource{scope: troopProxyScope}
}

type proxyDashboardDataSource struct {
	client *client.Client
	scope  proxyDashboardScope
}

type proxyTotalsModel struct {
	Passthrough     types.Int64 `tfsdk:"passthrough"`
	ChallengeServed types.Int64 `tfsdk:"challenge_served"`
	PassIssued      types.Int64 `tfsdk:"pass_issued"`
	AuthzDenied     types.Int64 `tfsdk:"authz_denied"`
}

type proxyBucketModel struct {
	Bucket          types.String `tfsdk:"bucket"`
	Passthrough     types.Int64  `tfsdk:"passthrough"`
	ChallengeServed types.Int64  `tfsdk:"challenge_served"`
	PassIssued      types.Int64  `tfsdk:"pass_issued"`
	AuthzDenied     types.Int64  `tfsdk:"authz_denied"`
}

// proxyDashboardModel is the state minus the scope id, whose attribute name
// differs per scope, so Read sets each attribute by path.
type proxyDashboardModel struct {
	Range      types.String       `tfsdk:"range"`
	Start      types.String       `tfsdk:"start"`
	End        types.String       `tfsdk:"end"`
	Resolution types.String       `tfsdk:"resolution"`
	RangeStart types.String       `tfsdk:"range_start"`
	RangeEnd   types.String       `tfsdk:"range_end"`
	Lifetime   proxyTotalsModel   `tfsdk:"lifetime"`
	Series     []proxyBucketModel `tfsdk:"series"`
}

type proxyDashboardConfig struct {
	Range types.String `tfsdk:"range"`
	Start types.String `tfsdk:"start"`
	End   types.String `tfsdk:"end"`
}

// Wire shapes for GET .../proxy/dashboard (SiteProxyDashboardResponse /
// TeamProxyDashboardResponse in the platform's api-schemas).
type apiProxyTotals struct {
	Passthrough     int64 `json:"passthrough"`
	ChallengeServed int64 `json:"challenge_served"`
	PassIssued      int64 `json:"pass_issued"`
	AuthzDenied     int64 `json:"authz_denied"`
}

type apiProxyBucket struct {
	apiProxyTotals
	Bucket string `json:"bucket"`
}

type apiProxyDashboard struct {
	Range      string           `json:"range"`
	Resolution string           `json:"resolution"`
	RangeStart *string          `json:"range_start"`
	RangeEnd   *string          `json:"range_end"`
	Lifetime   apiProxyTotals   `json:"lifetime"`
	Series     []apiProxyBucket `json:"series"`
}

func (d *proxyDashboardDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + d.scope.typeSuffix
}

func proxyCounterAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"passthrough":      schema.Int64Attribute{Computed: true, Description: "Requests let through without a challenge."},
		"challenge_served": schema.Int64Attribute{Computed: true, Description: "Requests shown the challenge page."},
		"pass_issued":      schema.Int64Attribute{Computed: true, Description: "Passes issued after a solved challenge."},
		"authz_denied":     schema.Int64Attribute{Computed: true, Description: "Requests refused by the gate."},
	}
}

func (d *proxyDashboardDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	bucketAttrs := proxyCounterAttributes()
	bucketAttrs["bucket"] = schema.StringAttribute{Computed: true, Description: "ISO 8601 start of the bucket."}

	resp.Schema = schema.Schema{
		Description: d.scope.description,
		Attributes: map[string]schema.Attribute{
			d.scope.idAttribute: schema.StringAttribute{
				Required:    true,
				Description: d.scope.idNoun,
			},
			"range": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Date range: `today` (default), `yesterday`, `last7days`, `last28days`, `alltime` or `custom` (needs `start` and `end`).",
				Validators:  []validator.String{stringvalidator.OneOf(statsRanges...)},
			},
			"start": schema.StringAttribute{
				Optional:    true,
				Description: "Start of a `custom` range, an ISO 8601 timestamp. The span may be at most 366 days.",
			},
			"end": schema.StringAttribute{
				Optional:    true,
				Description: "End of a `custom` range, an ISO 8601 timestamp after `start`.",
			},
			"resolution": schema.StringAttribute{
				Computed:    true,
				Description: "Bucket size the server picked for the range (`second`, `minute`, `fifteenMinute`, `hour`, `day` or `month`).",
			},
			"range_start": schema.StringAttribute{
				Computed:    true,
				Description: "Resolved start of the range (ISO 8601); null for `alltime`.",
			},
			"range_end": schema.StringAttribute{
				Computed:    true,
				Description: "Resolved end of the range (ISO 8601); null for `alltime`.",
			},
			"lifetime": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Totals over the range.",
				Attributes:  proxyCounterAttributes(),
			},
			"series": schema.ListNestedAttribute{
				Computed:     true,
				Description:  "Counts per bucket over the range.",
				NestedObject: schema.NestedAttributeObject{Attributes: bucketAttrs},
			},
		},
	}
}

// ValidateConfig mirrors the API's own checks so a plan fails before the
// request: `start` and `end` go with `range = "custom"` and nothing else.
func (d *proxyDashboardDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var cfg proxyDashboardConfig
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("range"), &cfg.Range)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("start"), &cfg.Start)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("end"), &cfg.End)...)
	if resp.Diagnostics.HasError() || cfg.Range.IsUnknown() || cfg.Start.IsUnknown() || cfg.End.IsUnknown() {
		return
	}
	custom := cfg.Range.ValueString() == "custom"
	if custom && (cfg.Start.IsNull() || cfg.End.IsNull()) {
		resp.Diagnostics.AddAttributeError(path.Root("range"), "missing-custom-bounds",
			"`range = \"custom\"` needs both `start` and `end`.")
	}
	if !custom && (!cfg.Start.IsNull() || !cfg.End.IsNull()) {
		resp.Diagnostics.AddAttributeError(path.Root("range"), "custom-bounds-without-custom-range",
			"`start` and `end` apply only with `range = \"custom\"`.")
	}
}

func (d *proxyDashboardDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *proxyDashboardDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id types.String
	var cfg proxyDashboardConfig
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(d.scope.idAttribute), &id)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("range"), &cfg.Range)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("start"), &cfg.Start)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("end"), &cfg.End)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var dash apiProxyDashboard
	if err := d.client.Get(ctx, d.scope.dashboardPath(id.ValueString(), cfg), &dash); err != nil {
		resp.Diagnostics.AddError("proxy-dashboard-read-failed", err.Error())
		return
	}

	m := dash.toModel(cfg)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(d.scope.idAttribute), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("range"), m.Range)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("start"), m.Start)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("end"), m.End)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("resolution"), m.Resolution)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("range_start"), m.RangeStart)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("range_end"), m.RangeEnd)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("lifetime"), m.Lifetime)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("series"), m.Series)...)
}

// dashboardPath builds the request path with the range query; unset
// arguments are left out so the server applies its own defaults.
func (s proxyDashboardScope) dashboardPath(id string, cfg proxyDashboardConfig) string {
	q := url.Values{}
	if !cfg.Range.IsNull() && !cfg.Range.IsUnknown() {
		q.Set("range", cfg.Range.ValueString())
	}
	if !cfg.Start.IsNull() && !cfg.Start.IsUnknown() {
		q.Set("start", cfg.Start.ValueString())
	}
	if !cfg.End.IsNull() && !cfg.End.IsUnknown() {
		q.Set("end", cfg.End.ValueString())
	}
	p := s.pathPrefix + url.PathEscape(id) + "/proxy/dashboard"
	if len(q) > 0 {
		p += "?" + q.Encode()
	}
	return p
}

// toModel projects the payload into state. `start` and `end` keep the
// configured values (the server echoes them only as range_start/range_end).
func (dash apiProxyDashboard) toModel(cfg proxyDashboardConfig) proxyDashboardModel {
	series := make([]proxyBucketModel, 0, len(dash.Series))
	for _, b := range dash.Series {
		series = append(series, proxyBucketModel{
			Bucket:          types.StringValue(b.Bucket),
			Passthrough:     types.Int64Value(b.Passthrough),
			ChallengeServed: types.Int64Value(b.ChallengeServed),
			PassIssued:      types.Int64Value(b.PassIssued),
			AuthzDenied:     types.Int64Value(b.AuthzDenied),
		})
	}
	return proxyDashboardModel{
		Range:      types.StringValue(dash.Range),
		Start:      cfg.Start,
		End:        cfg.End,
		Resolution: types.StringValue(dash.Resolution),
		RangeStart: types.StringPointerValue(dash.RangeStart),
		RangeEnd:   types.StringPointerValue(dash.RangeEnd),
		Lifetime: proxyTotalsModel{
			Passthrough:     types.Int64Value(dash.Lifetime.Passthrough),
			ChallengeServed: types.Int64Value(dash.Lifetime.ChallengeServed),
			PassIssued:      types.Int64Value(dash.Lifetime.PassIssued),
			AuthzDenied:     types.Int64Value(dash.Lifetime.AuthzDenied),
		},
		Series: series,
	}
}
