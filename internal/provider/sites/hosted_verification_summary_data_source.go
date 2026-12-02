// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package sites

import (
	"context"
	"fmt"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

// NewHostedVerificationSummaryDataSource is the factory for
// caputchin_troop_hosted_verification_summary.
func NewHostedVerificationSummaryDataSource() datasource.DataSource {
	return &hostedVerificationSummaryDataSource{}
}

type hostedVerificationSummaryDataSource struct {
	client *client.Client
}

type hostedVerificationSummaryModel struct {
	TroopID    types.String `tfsdk:"troop_id"`
	AnyEnabled types.Bool   `tfsdk:"any_enabled"`
}

type apiHostedVerificationSummary struct {
	AnyEnabled bool `json:"any_enabled"`
}

func (d *hostedVerificationSummaryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_troop_hosted_verification_summary"
}

func (d *hostedVerificationSummaryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Whether any site key in a troop has hosted verification turned on (see `caputchin_hosted_verification`).",
		Attributes: map[string]schema.Attribute{
			"troop_id": schema.StringAttribute{
				Required:    true,
				Description: "Troop identifier.",
			},
			"any_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "True when at least one site key in the troop has hosted verification enabled.",
			},
		},
	}
}

func (d *hostedVerificationSummaryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *hostedVerificationSummaryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg hostedVerificationSummaryModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var summary apiHostedVerificationSummary
	p := "/v1/management/troops/" + url.PathEscape(cfg.TroopID.ValueString()) + "/hosted-verification/summary"
	if err := d.client.Get(ctx, p, &summary); err != nil {
		resp.Diagnostics.AddError("hosted-verification-summary-read-failed", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, hostedVerificationSummaryModel{
		TroopID:    cfg.TroopID,
		AnyEnabled: types.BoolValue(summary.AnyEnabled),
	})...)
}
