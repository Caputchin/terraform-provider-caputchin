// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package sites

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

func TestProxyDashboardPath(t *testing.T) {
	cases := []struct {
		name  string
		scope proxyDashboardScope
		cfg   proxyDashboardConfig
		want  string
	}{
		{
			name:  "site, server defaults",
			scope: siteProxyScope,
			cfg:   proxyDashboardConfig{Range: types.StringNull(), Start: types.StringNull(), End: types.StringNull()},
			want:  "/v1/management/sites/site_1/proxy/dashboard",
		},
		{
			name:  "troop, named range",
			scope: troopProxyScope,
			cfg:   proxyDashboardConfig{Range: types.StringValue("last7days"), Start: types.StringNull(), End: types.StringNull()},
			want:  "/v1/management/troops/site_1/proxy/dashboard?range=last7days",
		},
		{
			name:  "custom range encodes its bounds",
			scope: siteProxyScope,
			cfg: proxyDashboardConfig{
				Range: types.StringValue("custom"),
				Start: types.StringValue("2026-11-01T00:00:00+01:00"),
				End:   types.StringValue("2026-12-01T00:00:00Z"),
			},
			want: "/v1/management/sites/site_1/proxy/dashboard?end=2026-12-01T00%3A00%3A00Z&range=custom&start=2026-11-01T00%3A00%3A00%2B01%3A00",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.dashboardPath("site_1", tc.cfg); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProxyDashboardRead_DecodesAndProjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/management/troops/troop_a/proxy/dashboard" || r.URL.Query().Get("range") != "alltime" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"troop_id":    "troop_a",
			"range":       "alltime",
			"resolution":  "month",
			"range_start": nil,
			"range_end":   nil,
			"lifetime":    map[string]int64{"passthrough": 90, "challenge_served": 10, "pass_issued": 8, "authz_denied": 2},
			"series": []map[string]any{
				{"bucket": "2026-11-01T00:00:00.000Z", "passthrough": 40, "challenge_served": 4, "pass_issued": 3, "authz_denied": 1},
				{"bucket": "2026-12-01T00:00:00.000Z", "passthrough": 50, "challenge_served": 6, "pass_issued": 5, "authz_denied": 1},
			},
		})
	}))
	t.Cleanup(srv.Close)

	cfg := proxyDashboardConfig{Range: types.StringValue("alltime"), Start: types.StringNull(), End: types.StringNull()}
	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	var dash apiProxyDashboard
	if err := c.Get(context.Background(), troopProxyScope.dashboardPath("troop_a", cfg), &dash); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	m := dash.toModel(cfg)

	if m.Range.ValueString() != "alltime" || m.Resolution.ValueString() != "month" {
		t.Errorf("unexpected range/resolution: %s/%s", m.Range, m.Resolution)
	}
	if !m.RangeStart.IsNull() || !m.RangeEnd.IsNull() {
		t.Errorf("alltime should leave range_start/range_end null, got %s/%s", m.RangeStart, m.RangeEnd)
	}
	if !m.Start.IsNull() || !m.End.IsNull() {
		t.Errorf("unset start/end should stay null, got %s/%s", m.Start, m.End)
	}
	if m.Lifetime.Passthrough.ValueInt64() != 90 || m.Lifetime.AuthzDenied.ValueInt64() != 2 {
		t.Errorf("unexpected lifetime: %+v", m.Lifetime)
	}
	if len(m.Series) != 2 {
		t.Fatalf("expected 2 buckets, got %d", len(m.Series))
	}
	b := m.Series[1]
	if b.Bucket.ValueString() != "2026-12-01T00:00:00.000Z" || b.ChallengeServed.ValueInt64() != 6 || b.PassIssued.ValueInt64() != 5 {
		t.Errorf("unexpected bucket: %+v", b)
	}
}

func TestProxyDashboardRead_RangeBoundsProjected(t *testing.T) {
	start, end := "2026-11-01T00:00:00.000Z", "2026-12-01T00:00:00.000Z"
	dash := apiProxyDashboard{Range: "custom", Resolution: "day", RangeStart: &start, RangeEnd: &end}
	cfg := proxyDashboardConfig{
		Range: types.StringValue("custom"),
		Start: types.StringValue("2026-11-01T00:00:00Z"),
		End:   types.StringValue("2026-12-01T00:00:00Z"),
	}
	m := dash.toModel(cfg)
	if m.RangeStart.ValueString() != start || m.RangeEnd.ValueString() != end {
		t.Errorf("unexpected resolved bounds: %s/%s", m.RangeStart, m.RangeEnd)
	}
	if m.Start.ValueString() != "2026-11-01T00:00:00Z" || m.End.ValueString() != "2026-12-01T00:00:00Z" {
		t.Errorf("start/end should keep the configured values, got %s/%s", m.Start, m.End)
	}
	if m.Series == nil || len(m.Series) != 0 {
		t.Errorf("no buckets should project to an empty, non-nil series")
	}
}

// proxyConfig builds a data source config with only the range arguments set
// (nil leaves an argument null).
func proxyConfig(t *testing.T, d *proxyDashboardDataSource, rng, start, end *string) tfsdk.Config {
	t.Helper()
	var sresp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &sresp)
	objType := sresp.Schema.Type().TerraformType(context.Background()).(tftypes.Object)
	vals := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		vals[name] = tftypes.NewValue(typ, nil)
	}
	vals[d.scope.idAttribute] = tftypes.NewValue(tftypes.String, "id_1")
	for name, v := range map[string]*string{"range": rng, "start": start, "end": end} {
		if v != nil {
			vals[name] = tftypes.NewValue(tftypes.String, *v)
		}
	}
	return tfsdk.Config{Schema: sresp.Schema, Raw: tftypes.NewValue(objType, vals)}
}

func TestProxyDashboardValidateConfig(t *testing.T) {
	s := func(v string) *string { return &v }
	cases := []struct {
		name            string
		rng, start, end *string
		wantErr         string
	}{
		{name: "nothing set"},
		{name: "named range", rng: s("last28days")},
		{name: "custom with both bounds", rng: s("custom"), start: s("2026-11-01T00:00:00Z"), end: s("2026-12-01T00:00:00Z")},
		{name: "custom without end", rng: s("custom"), start: s("2026-11-01T00:00:00Z"), wantErr: "missing-custom-bounds"},
		{name: "custom without bounds", rng: s("custom"), wantErr: "missing-custom-bounds"},
		{name: "bounds without range", start: s("2026-11-01T00:00:00Z"), end: s("2026-12-01T00:00:00Z"), wantErr: "custom-bounds-without-custom-range"},
		{name: "bounds with named range", rng: s("today"), end: s("2026-12-01T00:00:00Z"), wantErr: "custom-bounds-without-custom-range"},
	}
	for _, scope := range []proxyDashboardScope{siteProxyScope, troopProxyScope} {
		d := &proxyDashboardDataSource{scope: scope}
		for _, tc := range cases {
			t.Run(scope.idAttribute+"/"+tc.name, func(t *testing.T) {
				var resp datasource.ValidateConfigResponse
				d.ValidateConfig(context.Background(), datasource.ValidateConfigRequest{Config: proxyConfig(t, d, tc.rng, tc.start, tc.end)}, &resp)
				errs := resp.Diagnostics.Errors()
				if tc.wantErr == "" {
					if len(errs) != 0 {
						t.Fatalf("expected no error, got %v", errs)
					}
					return
				}
				if len(errs) != 1 || errs[0].Summary() != tc.wantErr {
					t.Fatalf("expected %s, got %v", tc.wantErr, errs)
				}
			})
		}
	}
}
