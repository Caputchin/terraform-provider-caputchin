// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

// Acceptance test for the site and troop read data sources that mirror the MCP
// parity B1 reads (proxy dashboards, hosted-verification summary, session
// games, setup check). It drives REAL Terraform against a LIVE management API,
// so it is gated behind TF_ACC=1 (resource.Test skips otherwise) and needs
// CAPUTCHIN_ENDPOINT + CAPUTCHIN_MANAGEMENT_TOKEN (an account-PAT: the setup
// check refuses troop-PATs with `team-pat-not-supported`). Run with
// `make testacc`; it does not run in CI.
//
// Self-contained: it creates a throwaway troop and site key, reads every data
// source against them (plus caputchin_site_stats and caputchin_site_key) (no traffic, so counters are zero and the setup check
// is all false) and tears both down.
//
// External test package (sites_test): the suite imports the provider package,
// which itself imports sites, so an internal-package test would be an import
// cycle.

package sites_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider"
)

var protoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"caputchin": providerserver.NewProtocol6WithError(provider.New("acctest")()),
}

func testAccPreCheck(t *testing.T) {
	if os.Getenv("CAPUTCHIN_MANAGEMENT_TOKEN") == "" {
		t.Fatal("CAPUTCHIN_MANAGEMENT_TOKEN must be set for acceptance tests (an account-PAT for the test account)")
	}
	if os.Getenv("CAPUTCHIN_ENDPOINT") == "" {
		t.Fatal("CAPUTCHIN_ENDPOINT must be set to the management API base URL")
	}
}

func TestAccSiteReads_freshSiteKey(t *testing.T) {
	site := "data.caputchin_site_proxy_dashboard.week"
	troop := "data.caputchin_troop_proxy_dashboard.custom"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSiteReadsConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(site, "site_id", "caputchin_site_key.test", "id"),
					resource.TestCheckResourceAttr(site, "range", "last7days"),
					resource.TestCheckResourceAttrSet(site, "resolution"),
					resource.TestCheckResourceAttrSet(site, "range_start"),
					resource.TestCheckResourceAttrSet(site, "series.#"),
					resource.TestCheckResourceAttr(site, "lifetime.passthrough", "0"),
					resource.TestCheckResourceAttr(site, "lifetime.challenge_served", "0"),
					resource.TestCheckResourceAttr(site, "lifetime.pass_issued", "0"),
					resource.TestCheckResourceAttr(site, "lifetime.authz_denied", "0"),

					resource.TestCheckResourceAttr("data.caputchin_site_proxy_dashboard.default", "range", "today"),
					resource.TestCheckNoResourceAttr("data.caputchin_site_proxy_dashboard.alltime", "range_start"),

					resource.TestCheckResourceAttrPair(troop, "troop_id", "caputchin_troop.test", "id"),
					resource.TestCheckResourceAttr(troop, "range", "custom"),
					resource.TestCheckResourceAttr(troop, "start", "2026-11-01T00:00:00Z"),
					resource.TestCheckResourceAttr(troop, "range_start", "2026-11-01T00:00:00.000Z"),
					resource.TestCheckResourceAttr(troop, "range_end", "2026-11-08T00:00:00.000Z"),
					resource.TestCheckResourceAttr(troop, "lifetime.passthrough", "0"),

					resource.TestCheckResourceAttr("data.caputchin_troop_hosted_verification_summary.test", "any_enabled", "false"),
					resource.TestCheckResourceAttr("data.caputchin_site_session_games.test", "game_ids.#", "0"),

					resource.TestCheckResourceAttr("data.caputchin_site_setup_check.test", "widget_loaded", "false"),
					resource.TestCheckResourceAttr("data.caputchin_site_setup_check.test", "challenge_solved", "false"),
					resource.TestCheckResourceAttr("data.caputchin_site_setup_check.test", "server_verified", "false"),
					resource.TestCheckNoResourceAttr("data.caputchin_site_setup_check.test", "failure"),

					// Older single-argument data sources, read the same way.
					resource.TestCheckResourceAttr("data.caputchin_site_stats.test", "sessions_started", "0"),
					resource.TestCheckResourceAttr("data.caputchin_site_key.test", "name", "tf-acc-site-reads"),
				),
			},
		},
	})
}

// A custom range with one bound is refused at plan time, before any request.
func TestAccSiteReads_customRangeNeedsBothBounds(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "caputchin_site_proxy_dashboard" "bad" {
  site_id = "site_does_not_matter"
  range   = "custom"
  start   = "2026-11-01T00:00:00Z"
}
`,
				ExpectError: regexp.MustCompile("missing-custom-bounds"),
			},
		},
	})
}

const testAccSiteReadsConfig = `
resource "caputchin_troop" "test" { name = "tf-acc-site-reads" }

resource "caputchin_site_key" "test" {
  name     = "tf-acc-site-reads"
  troop_id = caputchin_troop.test.id
}

data "caputchin_site_proxy_dashboard" "default" {
  site_id = caputchin_site_key.test.id
}

data "caputchin_site_proxy_dashboard" "week" {
  site_id = caputchin_site_key.test.id
  range   = "last7days"
}

data "caputchin_site_proxy_dashboard" "alltime" {
  site_id = caputchin_site_key.test.id
  range   = "alltime"
}

data "caputchin_troop_proxy_dashboard" "custom" {
  troop_id = caputchin_troop.test.id
  range    = "custom"
  start    = "2026-11-01T00:00:00Z"
  end      = "2026-11-08T00:00:00Z"
}

data "caputchin_troop_hosted_verification_summary" "test" {
  troop_id = caputchin_troop.test.id
}

data "caputchin_site_session_games" "test" {
  site_id = caputchin_site_key.test.id
}

data "caputchin_site_setup_check" "test" {
  site_id = caputchin_site_key.test.id
}

data "caputchin_site_stats" "test" {
  site_id = caputchin_site_key.test.id
}

data "caputchin_site_key" "test" {
  id = caputchin_site_key.test.id
}
`
