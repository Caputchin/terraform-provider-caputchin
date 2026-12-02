// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package seats

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

func TestSeatOccupants_DecodesAndProjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/management/seats/occupants" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"users": []map[string]any{{
				"account_id": "acct_member",
				"email":      "member@example.com",
				"memberships": []map[string]any{{
					"membership_id": "mem_u1",
					"troop_id":      "troop_a",
					"troop_name":    "marketing",
					"perms":         map[string]bool{"create": true, "edit": true, "read": true, "manage": false},
					"scope":         map[string]any{"kind": "full", "site_ids": []string{}},
				}},
			}},
			"pats": []map[string]any{{
				"pat_id": "tok_ci",
				"name":   "ci-prod",
				"prefix": "cpt_pat_ab",
				"type":   "troop",
				"memberships": []map[string]any{{
					"membership_id": "mem_p1",
					"troop_id":      "troop_b",
					"troop_name":    "shop",
					"perms":         map[string]bool{"create": false, "edit": false, "read": true, "manage": false},
					"scope":         map[string]any{"kind": "partial", "site_ids": []string{"site_1", "site_2"}},
				}},
			}},
		})
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	var env occupantsEnvelope
	if err := c.Get(context.Background(), "/v1/management/seats/occupants", &env); err != nil {
		t.Fatalf("get failed: %v", err)
	}
	var diags diag.Diagnostics
	m := env.toModel(context.Background(), &diags)
	if diags.HasError() {
		t.Fatalf("projection diags: %v", diags)
	}

	if len(m.Users) != 1 || len(m.Pats) != 1 {
		t.Fatalf("expected 1 user and 1 pat, got %d/%d", len(m.Users), len(m.Pats))
	}
	u := m.Users[0]
	if u.AccountID.ValueString() != "acct_member" || u.Email.ValueString() != "member@example.com" {
		t.Errorf("unexpected user: %+v", u)
	}
	um := u.Memberships[0]
	if um.MembershipID.ValueString() != "mem_u1" || um.TroopName.ValueString() != "marketing" {
		t.Errorf("unexpected user membership: %+v", um)
	}
	if !um.Perms.Create.ValueBool() || um.Perms.Manage.ValueBool() {
		t.Errorf("unexpected user perms: %+v", um.Perms)
	}
	if um.Scope.Kind.ValueString() != "full" || um.Scope.SiteIDs.IsNull() || len(um.Scope.SiteIDs.Elements()) != 0 {
		t.Errorf("full scope should project to an empty, non-null site_ids list: %+v", um.Scope)
	}

	p := m.Pats[0]
	if p.PatID.ValueString() != "tok_ci" || p.Name.ValueString() != "ci-prod" || p.Prefix.ValueString() != "cpt_pat_ab" || p.Type.ValueString() != "troop" {
		t.Errorf("unexpected pat: %+v", p)
	}
	pm := p.Memberships[0]
	var siteIDs []string
	diags.Append(pm.Scope.SiteIDs.ElementsAs(context.Background(), &siteIDs, false)...)
	if pm.Scope.Kind.ValueString() != "partial" || len(siteIDs) != 2 || siteIDs[0] != "site_1" || siteIDs[1] != "site_2" {
		t.Errorf("unexpected partial scope: %+v", pm.Scope)
	}
	if !pm.Perms.Read.ValueBool() || pm.Perms.Edit.ValueBool() {
		t.Errorf("unexpected pat perms: %+v", pm.Perms)
	}
}

// A scope with no site_ids on the wire still lands as an empty list, so the
// attribute is never null in state.
func TestSeatOccupants_MissingSiteIDsIsEmptyList(t *testing.T) {
	env := occupantsEnvelope{Pats: []apiPat{{
		PatID:       "tok_x",
		Memberships: []apiMembership{{Scope: apiScope{Kind: "full"}}},
	}}}
	var diags diag.Diagnostics
	m := env.toModel(context.Background(), &diags)
	if diags.HasError() {
		t.Fatalf("projection diags: %v", diags)
	}
	ids := m.Pats[0].Memberships[0].Scope.SiteIDs
	if ids.IsNull() || len(ids.Elements()) != 0 {
		t.Errorf("expected empty non-null list, got %v", ids)
	}
}

func TestSeatOccupants_TroopPATForbiddenPassthrough(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "seats-account-only"})
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	var env occupantsEnvelope
	err := c.Get(context.Background(), "/v1/management/seats/occupants", &env)
	apiErr, ok := err.(*client.APIError)
	if !ok {
		t.Fatalf("expected APIError, got %T (%v)", err, err)
	}
	if apiErr.Code != "seats-account-only" {
		t.Errorf("expected code passthrough, got %q", apiErr.Code)
	}
}
