// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package sites

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

func TestHostedVerificationSummaryRead_Decodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/management/troops/troop_a/hosted-verification/summary" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"any_enabled": true})
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	var summary apiHostedVerificationSummary
	if err := c.Get(context.Background(), "/v1/management/troops/troop_a/hosted-verification/summary", &summary); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if !summary.AnyEnabled {
		t.Errorf("expected any_enabled true")
	}
}

func TestSessionGames_DropsTheNoGameRow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/management/sites/site_1/stats/games" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"games": []map[string]any{{"id": "dino-runner"}, {"id": nil}, {"id": "chef-rush"}},
		})
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	var games apiSessionGames
	if err := c.Get(context.Background(), "/v1/management/sites/site_1/stats/games", &games); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	var diags diag.Diagnostics
	list := games.gameIDs(context.Background(), &diags)
	if diags.HasError() {
		t.Fatalf("projection diags: %v", diags)
	}
	var ids []string
	diags.Append(list.ElementsAs(context.Background(), &ids, false)...)
	if diags.HasError() {
		t.Fatalf("elements diags: %v", diags)
	}
	if len(ids) != 2 || ids[0] != "dino-runner" || ids[1] != "chef-rush" {
		t.Errorf("unexpected ids: %v", ids)
	}
}

func TestSessionGames_EmptyIsAnEmptyList(t *testing.T) {
	var diags diag.Diagnostics
	list := apiSessionGames{}.gameIDs(context.Background(), &diags)
	if diags.HasError() || list.IsNull() || len(list.Elements()) != 0 {
		t.Errorf("no games should project to an empty, non-null list: %s %v", list, diags)
	}
}

func TestSetupCheckPath(t *testing.T) {
	if got := setupCheckPath("site_1", types.Int64Null()); got != "/v1/management/me/sites/site_1/setup-check" {
		t.Errorf("unset since: got %q", got)
	}
	if got := setupCheckPath("site_1", types.Int64Value(1764684000000)); got != "/v1/management/me/sites/site_1/setup-check?since=1764684000000" {
		t.Errorf("since: got %q", got)
	}
}

func TestSetupCheckRead_DecodesNullAndSetFailure(t *testing.T) {
	bodies := []map[string]any{
		{"widget_loaded": true, "challenge_solved": true, "server_verified": true, "failure": nil},
		{"widget_loaded": true, "challenge_solved": true, "server_verified": false, "failure": "siteverify_missing"},
	}
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/management/me/sites/site_1/setup-check" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(bodies[n])
		n++
	}))
	t.Cleanup(srv.Close)
	c := client.NewClient(srv.URL, "cpt_pat_test", "test")

	var ok apiSetupCheck
	if err := c.Get(context.Background(), setupCheckPath("site_1", types.Int64Null()), &ok); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if !ok.ServerVerified || ok.Failure != nil || !types.StringPointerValue(ok.Failure).IsNull() {
		t.Errorf("verified check should have a null failure: %+v", ok)
	}

	var open apiSetupCheck
	if err := c.Get(context.Background(), setupCheckPath("site_1", types.Int64Null()), &open); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if open.ServerVerified || types.StringPointerValue(open.Failure).ValueString() != "siteverify_missing" {
		t.Errorf("unexpected open check: %+v", open)
	}
}

func TestSetupCheckRead_TroopPatRefusalPassesThrough(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "team-pat-not-supported"})
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	var check apiSetupCheck
	err := c.Get(context.Background(), setupCheckPath("site_1", types.Int64Null()), &check)
	apiErr, ok := err.(*client.APIError)
	if !ok || apiErr.Status != http.StatusForbidden || apiErr.Code != "team-pat-not-supported" {
		t.Fatalf("expected a 403 team-pat-not-supported APIError, got %v", err)
	}
}
