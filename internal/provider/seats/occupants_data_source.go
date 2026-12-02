// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

// Package seats implements the caputchin_seat_occupants data source.
package seats

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

// NewOccupantsDataSource is the factory for the caputchin_seat_occupants data
// source: every seat occupant on the account (user members and troop-PATs),
// each with the troops it sits in and the perms/scope held there.
func NewOccupantsDataSource() datasource.DataSource {
	return &occupantsDataSource{}
}

type occupantsDataSource struct {
	client *client.Client
}

type permsModel struct {
	Create types.Bool `tfsdk:"create"`
	Edit   types.Bool `tfsdk:"edit"`
	Read   types.Bool `tfsdk:"read"`
	Manage types.Bool `tfsdk:"manage"`
}

type scopeModel struct {
	Kind    types.String `tfsdk:"kind"`
	SiteIDs types.List   `tfsdk:"site_ids"`
}

type membershipModel struct {
	MembershipID types.String `tfsdk:"membership_id"`
	TroopID      types.String `tfsdk:"troop_id"`
	TroopName    types.String `tfsdk:"troop_name"`
	Perms        permsModel   `tfsdk:"perms"`
	Scope        scopeModel   `tfsdk:"scope"`
}

type userModel struct {
	AccountID   types.String      `tfsdk:"account_id"`
	Email       types.String      `tfsdk:"email"`
	Memberships []membershipModel `tfsdk:"memberships"`
}

type patModel struct {
	PatID       types.String      `tfsdk:"pat_id"`
	Name        types.String      `tfsdk:"name"`
	Prefix      types.String      `tfsdk:"prefix"`
	Type        types.String      `tfsdk:"type"`
	Memberships []membershipModel `tfsdk:"memberships"`
}

type occupantsModel struct {
	Users []userModel `tfsdk:"users"`
	Pats  []patModel  `tfsdk:"pats"`
}

// Wire shapes for GET /v1/management/seats/occupants. Kept apart from the
// Terraform models because types.* values don't decode from encoding/json.
type apiPerms struct {
	Create bool `json:"create"`
	Edit   bool `json:"edit"`
	Read   bool `json:"read"`
	Manage bool `json:"manage"`
}

type apiScope struct {
	Kind    string   `json:"kind"`
	SiteIDs []string `json:"site_ids"`
}

type apiMembership struct {
	MembershipID string   `json:"membership_id"`
	TroopID      string   `json:"troop_id"`
	TroopName    string   `json:"troop_name"`
	Perms        apiPerms `json:"perms"`
	Scope        apiScope `json:"scope"`
}

type apiUser struct {
	AccountID   string          `json:"account_id"`
	Email       string          `json:"email"`
	Memberships []apiMembership `json:"memberships"`
}

type apiPat struct {
	PatID       string          `json:"pat_id"`
	Name        string          `json:"name"`
	Prefix      string          `json:"prefix"`
	Type        string          `json:"type"`
	Memberships []apiMembership `json:"memberships"`
}

type occupantsEnvelope struct {
	Users []apiUser `json:"users"`
	Pats  []apiPat  `json:"pats"`
}

func (d *occupantsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_seat_occupants"
}

func membershipsAttribute(owner string) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Computed:    true,
		Description: fmt.Sprintf("Troops the %s sits in, one entry per membership.", owner),
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"membership_id": schema.StringAttribute{Computed: true, Description: "Membership identifier (the `id` of the matching `caputchin_troop_member` or `caputchin_troop_pat`)."},
				"troop_id":      schema.StringAttribute{Computed: true, Description: "Troop identifier."},
				"troop_name":    schema.StringAttribute{Computed: true, Description: "Troop name."},
				"perms": schema.SingleNestedAttribute{
					Computed:    true,
					Description: "Permission set held in this troop.",
					Attributes: map[string]schema.Attribute{
						"create": schema.BoolAttribute{Computed: true, Description: "May create site keys / configs in scope."},
						"edit":   schema.BoolAttribute{Computed: true, Description: "May edit existing site keys / configs in scope."},
						"read":   schema.BoolAttribute{Computed: true, Description: "May read site keys / configs / stats in scope."},
						"manage": schema.BoolAttribute{Computed: true, Description: "May manage the troop's members and PAT memberships."},
					},
				},
				"scope": schema.SingleNestedAttribute{
					Computed:    true,
					Description: "Site scope in this troop.",
					Attributes: map[string]schema.Attribute{
						"kind":     schema.StringAttribute{Computed: true, Description: "`full` (every site in the troop) or `partial` (only `site_ids`)."},
						"site_ids": schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Sites the perms apply to when `kind=\"partial\"`; empty for `full`."},
					},
				},
			},
		},
	}
}

func (d *occupantsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Every seat occupant on the account: user members and troop access tokens, each with the troops it sits in and the permissions and scope held there. Account-level read: requires an account-PAT; a troop-PAT is refused (`seats-account-only`).",
		Attributes: map[string]schema.Attribute{
			"users": schema.ListNestedAttribute{
				Computed:    true,
				Description: "User members across the account's troops.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"account_id":  schema.StringAttribute{Computed: true, Description: "The member's account identifier."},
						"email":       schema.StringAttribute{Computed: true, Description: "The member's email."},
						"memberships": membershipsAttribute("user"),
					},
				},
			},
			"pats": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Troop access tokens attached to the account's troops.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"pat_id":      schema.StringAttribute{Computed: true, Description: "Token identifier (the `id` of `caputchin_account_token`)."},
						"name":        schema.StringAttribute{Computed: true, Description: "Token name."},
						"prefix":      schema.StringAttribute{Computed: true, Description: "Token display prefix."},
						"type":        schema.StringAttribute{Computed: true, Description: "Token type (`troop` or `account`)."},
						"memberships": membershipsAttribute("token"),
					},
				},
			},
		},
	}
}

func (d *occupantsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *occupantsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var env occupantsEnvelope
	if err := d.client.Get(ctx, "/v1/management/seats/occupants", &env); err != nil {
		resp.Diagnostics.AddError("seat-occupants-read-failed", err.Error())
		return
	}
	state := env.toModel(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (e occupantsEnvelope) toModel(ctx context.Context, diags *diag.Diagnostics) occupantsModel {
	users := make([]userModel, 0, len(e.Users))
	for _, u := range e.Users {
		users = append(users, userModel{
			AccountID:   types.StringValue(u.AccountID),
			Email:       types.StringValue(u.Email),
			Memberships: membershipsToModel(ctx, u.Memberships, diags),
		})
	}
	pats := make([]patModel, 0, len(e.Pats))
	for _, p := range e.Pats {
		pats = append(pats, patModel{
			PatID:       types.StringValue(p.PatID),
			Name:        types.StringValue(p.Name),
			Prefix:      types.StringValue(p.Prefix),
			Type:        types.StringValue(p.Type),
			Memberships: membershipsToModel(ctx, p.Memberships, diags),
		})
	}
	return occupantsModel{Users: users, Pats: pats}
}

// membershipsToModel projects wire memberships into state. The server echoes
// an empty site_ids for a full scope; a missing one is stored as empty too.
func membershipsToModel(ctx context.Context, ms []apiMembership, diags *diag.Diagnostics) []membershipModel {
	out := make([]membershipModel, 0, len(ms))
	for _, m := range ms {
		ids := m.Scope.SiteIDs
		if ids == nil {
			ids = []string{}
		}
		siteIDs, listDiags := types.ListValueFrom(ctx, types.StringType, ids)
		diags.Append(listDiags...)
		out = append(out, membershipModel{
			MembershipID: types.StringValue(m.MembershipID),
			TroopID:      types.StringValue(m.TroopID),
			TroopName:    types.StringValue(m.TroopName),
			Perms: permsModel{
				Create: types.BoolValue(m.Perms.Create),
				Edit:   types.BoolValue(m.Perms.Edit),
				Read:   types.BoolValue(m.Perms.Read),
				Manage: types.BoolValue(m.Perms.Manage),
			},
			Scope: scopeModel{
				Kind:    types.StringValue(m.Scope.Kind),
				SiteIDs: siteIDs,
			},
		})
	}
	return out
}
