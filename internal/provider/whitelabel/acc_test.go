// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

// Acceptance tests for the override-pipeline resources. These
// drive REAL Terraform (plan/apply/import/destroy) against a LIVE management
// API, so they are gated behind TF_ACC=1 (resource.Test skips otherwise) and
// require CAPUTCHIN_ENDPOINT + CAPUTCHIN_MANAGEMENT_TOKEN. Run them against a
// non-production instance with `make testacc` (or scripts/testacc-bootstrap.sh);
// they do NOT run in CI (TF_ACC unset).
//
// External test package (whitelabel_test): the suite imports the provider
// package, which itself imports whitelabel, so an internal-package test would
// be an import cycle.
//
// Tier-safety: every test exercises Solo+ surfaces (game-customization
// `configuration` axis, custom-game schemas which carry no tier gate, and the
// customized-games registry which is Solo+), so they pass on any account tier.
// The widget-shell white-label path (Apex) is the same resource code minus the
// game id; its gate is covered by unit tests + the API. Each test is
// self-contained: it creates a throwaway troop and tears it down.

package whitelabel_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider"
	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

const accTestGame = "tf-acc/override-game"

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

// accClient builds a management-API client from the same env the provider
// reads, used by CheckDestroy to confirm the server actually deleted the row.
func accClient() *client.Client {
	return client.NewClient(os.Getenv("CAPUTCHIN_ENDPOINT"), os.Getenv("CAPUTCHIN_MANAGEMENT_TOKEN"), "acctest")
}

// gone reports whether a GET against `path` indicates the resource is absent.
// Lenient by design: after a destroy the parent troop is also gone, so the
// API may answer 404 (preset/schema/game missing) OR a troop-scope error;
// either way the resource is not retrievable. Only a clean 200 means it
// survived destroy.
func gone(path string) error {
	var out map[string]any
	err := accClient().Get(context.Background(), path, &out)
	if err == nil {
		return fmt.Errorf("resource still retrievable after destroy: GET %s returned 200", path)
	}
	return nil
}

func troopID(s *terraform.State) (string, error) {
	rs, ok := s.RootModule().Resources["caputchin_troop.test"]
	if !ok || rs.Primary == nil {
		return "", fmt.Errorf("caputchin_troop.test not found in state")
	}
	return rs.Primary.ID, nil
}

// ---------- caputchin_white_label_preset (game-axis configuration) ----------

func TestAccWhiteLabelPreset_gameConfiguration(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             testAccCheckPresetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPresetConfig(`{"difficulty":"hard"}`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("caputchin_white_label_preset.test", "axis", "configuration"),
					resource.TestCheckResourceAttr("caputchin_white_label_preset.test", "name", "hard"),
					resource.TestCheckResourceAttr("caputchin_white_label_preset.test", "game_id", accTestGame),
					resource.TestCheckResourceAttr("caputchin_white_label_preset.test", "values", `{"difficulty":"hard"}`),
					resource.TestCheckResourceAttrSet("caputchin_white_label_preset.test", "troop_id"),
					resource.TestCheckResourceAttrSet("caputchin_white_label_preset.test", "updated_at"),
				),
			},
			{
				Config: testAccPresetConfig(`{"difficulty":"insane"}`),
				Check:  resource.TestCheckResourceAttr("caputchin_white_label_preset.test", "values", `{"difficulty":"insane"}`),
			},
			{
				ResourceName:      "caputchin_white_label_preset.test",
				ImportState:       true,
				ImportStateVerify: true,
				// `values` round-trips in the server's canonical key order on
				// import vs the config order kept on apply (semantically equal,
				// different raw string). Verify identity, not the JSON bytes.
				ImportStateVerifyIgnore: []string{"values"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					id, err := troopID(s)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("troop|%s|%s|configuration|hard", id, accTestGame), nil
				},
			},
		},
	})
}

func testAccPresetConfig(values string) string {
	return fmt.Sprintf(`
resource "caputchin_troop" "test" { name = "tf-acc-override-preset" }

resource "caputchin_customized_game" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = %q
}

resource "caputchin_white_label_preset" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = caputchin_customized_game.test.game_id
  axis     = "configuration"
  name     = "hard"
  values   = %q
}
`, accTestGame, values)
}

func testAccCheckPresetDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "caputchin_white_label_preset" {
			continue
		}
		a := rs.Primary.Attributes
		q := url.Values{}
		q.Set("name", a["name"])
		q.Set("game", a["game_id"])
		path := fmt.Sprintf("/v1/management/troops/%s/game-customization/%s/preset?%s", a["troop_id"], a["axis"], q.Encode())
		if err := gone(path); err != nil {
			return err
		}
	}
	return nil
}

// ---------- caputchin_custom_game_schema (no tier gate) ----------

func TestAccCustomGameSchema(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             testAccCheckSchemaDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccSchemaConfig(`{"ship_color":"color"}`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("caputchin_custom_game_schema.test", "axis", "skin"),
					resource.TestCheckResourceAttr("caputchin_custom_game_schema.test", "game_id", accTestGame),
					resource.TestCheckResourceAttr("caputchin_custom_game_schema.test", "schema", `{"ship_color":"color"}`),
					resource.TestCheckResourceAttrSet("caputchin_custom_game_schema.test", "updated_at"),
				),
			},
			{
				Config: testAccSchemaConfig(`{"ship_color":"color","bg":"image"}`),
				// jsontypes.Normalized keeps the configured representation in
				// state (semantically equal to the server's), so the stored
				// string preserves the config's key order, not a re-sorted one.
				Check: resource.TestCheckResourceAttr("caputchin_custom_game_schema.test", "schema", `{"ship_color":"color","bg":"image"}`),
			},
			{
				ResourceName:      "caputchin_custom_game_schema.test",
				ImportState:       true,
				ImportStateVerify: true,
				// On import there is no config, so `schema` comes back in the
				// server's canonical (sorted) key order, which differs as a raw
				// string from the config-order kept on apply. They are
				// semantically equal; verify identity + the rest, not the JSON
				// byte-string. Content is covered by the create/update checks.
				ImportStateVerifyIgnore: []string{"schema"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					id, err := troopID(s)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("troop|%s|%s|skin", id, accTestGame), nil
				},
			},
		},
	})
}

func testAccSchemaConfig(schema string) string {
	return fmt.Sprintf(`
resource "caputchin_troop" "test" { name = "tf-acc-override-schema" }

resource "caputchin_customized_game" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = %q
}

resource "caputchin_custom_game_schema" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = caputchin_customized_game.test.game_id
  axis     = "skin"
  schema   = %q
}
`, accTestGame, schema)
}

func testAccCheckSchemaDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "caputchin_custom_game_schema" {
			continue
		}
		a := rs.Primary.Attributes
		q := url.Values{}
		q.Set("game", a["game_id"])
		path := fmt.Sprintf("/v1/management/troops/%s/game-customization/%s/schema?%s", a["troop_id"], a["axis"], q.Encode())
		if err := gone(path); err != nil {
			return err
		}
	}
	return nil
}

// ---------- caputchin_customized_game (Solo+, source auto-derived) ----------

func TestAccCustomizedGame(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             testAccCheckCustomizedGameDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccCustomizedGameConfig(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("caputchin_customized_game.test", "game_id", accTestGame),
					// accTestGame is not in the marketplace catalog → custom.
					resource.TestCheckResourceAttr("caputchin_customized_game.test", "source", "custom"),
				),
			},
			{
				ResourceName:      "caputchin_customized_game.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					id, err := troopID(s)
					if err != nil {
						return "", err
					}
					return fmt.Sprintf("troop|%s|%s", id, accTestGame), nil
				},
			},
		},
	})
}

func testAccCustomizedGameConfig() string {
	return fmt.Sprintf(`
resource "caputchin_troop" "test" { name = "tf-acc-override-game" }

resource "caputchin_customized_game" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = %q
}
`, accTestGame)
}

func testAccCheckCustomizedGameDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "caputchin_customized_game" {
			continue
		}
		a := rs.Primary.Attributes
		q := url.Values{}
		q.Set("game", a["game_id"])
		path := fmt.Sprintf("/v1/management/troops/%s/game-customization/game?%s", a["troop_id"], q.Encode())
		if err := gone(path); err != nil {
			return err
		}
	}
	return nil
}

// TestAccWhiteLabelAsset uploads a game asset on the configuration axis
// (Solo+), references its url in a preset and reads the game's editor detail
// through caputchin_game_customization. The second step drops the url from
// the preset: the platform reaps the unreferenced upload, so the refresh
// after apply finds it gone and plans a new upload (non-empty plan).
func TestAccWhiteLabelAsset(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mark.png")
	// 1x1 transparent PNG.
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	if err := os.WriteFile(file, png, 0o600); err != nil {
		t.Fatal(err)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             testAccCheckPresetDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccAssetConfig(file, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("caputchin_white_label_asset.test", "url"),
					resource.TestCheckResourceAttrSet("caputchin_white_label_asset.test", "object_key"),
					resource.TestCheckResourceAttrPair("caputchin_white_label_asset.test", "id", "caputchin_white_label_asset.test", "object_key"),
					testAccCheckAssetServed("caputchin_white_label_asset.test", http.StatusOK),
					resource.TestCheckResourceAttr("data.caputchin_game_customization.test", "is_marketplace", "false"),
					resource.TestCheckResourceAttr("data.caputchin_game_customization.test", "affected_site_count", "0"),
					resource.TestCheckNoResourceAttr("data.caputchin_game_customization.test", "manifest_url"),
					resource.TestCheckNoResourceAttr("data.caputchin_game_customization.test", "run_artifact"),
					testAccCheckCustomizationHasPreset("data.caputchin_game_customization.test", "caputchin_white_label_asset.test"),
				),
			},
			{
				Config:             testAccAssetConfig(file, false),
				Check:              testAccCheckAssetServed("caputchin_white_label_asset.test", http.StatusNotFound),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccAssetConfig(file string, referenced bool) string {
	values := `jsonencode({ difficulty = "easy" })`
	if referenced {
		values = `jsonencode({ difficulty = "easy", mark = caputchin_white_label_asset.test.url })`
	}
	return fmt.Sprintf(`
resource "caputchin_troop" "test" { name = "tf-acc-override-asset" }

resource "caputchin_customized_game" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = %q
}

# A custom game keeps only the preset values its schema declares.
resource "caputchin_custom_game_schema" "test" {
  troop_id = caputchin_troop.test.id
  game_id  = caputchin_customized_game.test.game_id
  axis     = "configuration"
  schema   = jsonencode({ difficulty = "string", mark = "image" })
}

resource "caputchin_white_label_asset" "test" {
  troop_id    = caputchin_troop.test.id
  game_id     = caputchin_customized_game.test.game_id
  axis        = "configuration"
  preset_name = "easy"
  field_key   = "mark"
  kind        = "image"
  file_path   = %q
}

resource "caputchin_white_label_preset" "test" {
  troop_id = caputchin_custom_game_schema.test.troop_id
  game_id  = caputchin_customized_game.test.game_id
  axis     = "configuration"
  name     = "easy"
  values   = %s
}

data "caputchin_game_customization" "test" {
  troop_id   = caputchin_troop.test.id
  game_id    = caputchin_customized_game.test.game_id
  depends_on = [caputchin_white_label_preset.test]
}
`, accTestGame, file, values)
}

// testAccCheckAssetServed checks the uploaded file's public url answers want.
func testAccCheckAssetServed(name string, want int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in state", name)
		}
		got, err := accClient().PublicStatus(context.Background(), rs.Primary.Attributes["url"])
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("GET %s = %d, want %d", rs.Primary.Attributes["url"], got, want)
		}
		return nil
	}
}

// testAccCheckCustomizationHasPreset checks the data source's troop bank holds
// the preset with the asset's url.
func testAccCheckCustomizationHasPreset(ds, asset string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		d, ok := s.RootModule().Resources[ds]
		if !ok {
			return fmt.Errorf("%s not found in state", ds)
		}
		a, ok := s.RootModule().Resources[asset]
		if !ok {
			return fmt.Errorf("%s not found in state", asset)
		}
		var axes map[string]struct {
			Troop map[string]map[string]any `json:"troop"`
		}
		if err := json.Unmarshal([]byte(d.Primary.Attributes["axes"]), &axes); err != nil {
			return fmt.Errorf("axes not JSON: %w", err)
		}
		if got := axes["configuration"].Troop["easy"]["mark"]; got != a.Primary.Attributes["url"] {
			return fmt.Errorf("configuration.troop.easy.mark = %v, want %s", got, a.Primary.Attributes["url"])
		}
		return nil
	}
}
