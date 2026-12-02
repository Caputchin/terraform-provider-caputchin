// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

// Acceptance test for caputchin_seat_occupants. It drives REAL Terraform
// against a LIVE management API, so it is gated behind TF_ACC=1
// (resource.Test skips otherwise) and needs CAPUTCHIN_ENDPOINT +
// CAPUTCHIN_MANAGEMENT_TOKEN (an account-PAT: troop-PATs are refused with
// `seats-account-only`). Run with `make testacc`; it does not run in CI.
//
// Self-contained: it creates a throwaway troop, site key and troop-PAT,
// attaches the PAT to the troop with a partial scope (one seat while the test
// runs, so the account needs a free seat), reads the occupants and tears
// everything down.
//
// External test package (seats_test): the suite imports the provider package,
// which itself imports seats, so an internal-package test would be an import
// cycle.

package seats_test

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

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

func TestAccSeatOccupants_listsAttachedPat(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOccupantsConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.caputchin_seat_occupants.all", "users.#"),
					testAccCheckPatOccupant,
				),
			},
		},
	})
}

const testAccOccupantsConfig = `
resource "caputchin_troop" "test" { name = "tf-acc-seat-occupants" }

resource "caputchin_site_key" "test" {
  name     = "tf-acc-seat-occupants"
  troop_id = caputchin_troop.test.id
}

resource "caputchin_account_token" "test" { name = "tf-acc-seat-occupants" }

resource "caputchin_troop_pat" "test" {
  troop_id = caputchin_troop.test.id
  pat_id   = caputchin_account_token.test.id

  perms = {
    create = false
    edit   = true
    read   = true
    manage = false
  }

  scope = {
    kind     = "partial"
    site_ids = [caputchin_site_key.test.id]
  }
}

data "caputchin_seat_occupants" "all" {
  depends_on = [caputchin_troop_pat.test]
}
`

// testAccCheckPatOccupant finds the test token in `pats` and checks its
// membership in the test troop mirrors the caputchin_troop_pat it came from.
func testAccCheckPatOccupant(s *terraform.State) error {
	mod := s.RootModule()
	ds, ok := mod.Resources["data.caputchin_seat_occupants.all"]
	if !ok {
		return fmt.Errorf("data.caputchin_seat_occupants.all not in state")
	}
	attachment := mod.Resources["caputchin_troop_pat.test"].Primary.Attributes
	site := mod.Resources["caputchin_site_key.test"].Primary.ID
	a := ds.Primary.Attributes

	want := map[string]string{
		"name":                           "tf-acc-seat-occupants",
		"type":                           "troop",
		"memberships.#":                  "1",
		"memberships.0.membership_id":    attachment["id"],
		"memberships.0.troop_id":         attachment["troop_id"],
		"memberships.0.troop_name":       "tf-acc-seat-occupants",
		"memberships.0.perms.create":     "false",
		"memberships.0.perms.edit":       "true",
		"memberships.0.perms.read":       "true",
		"memberships.0.perms.manage":     "false",
		"memberships.0.scope.kind":       "partial",
		"memberships.0.scope.site_ids.#": "1",
		"memberships.0.scope.site_ids.0": site,
	}
	n, err := strconv.Atoi(a["pats.#"])
	if err != nil {
		return fmt.Errorf("pats.# = %q: %w", a["pats.#"], err)
	}
	for i := 0; i < n; i++ {
		prefix := fmt.Sprintf("pats.%d.", i)
		if a[prefix+"pat_id"] != attachment["pat_id"] {
			continue
		}
		for k, v := range want {
			if got := a[prefix+k]; got != v {
				return fmt.Errorf("%s%s = %q, want %q", prefix, k, got, v)
			}
		}
		if a[prefix+"prefix"] == "" {
			return fmt.Errorf("%sprefix is empty", prefix)
		}
		return nil
	}
	return fmt.Errorf("token %s not found among %d pats", attachment["pat_id"], n)
}
