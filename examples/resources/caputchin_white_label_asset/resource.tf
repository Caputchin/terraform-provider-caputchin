resource "caputchin_troop" "marketing" {
  name = "marketing"
}

# Upload the logo for a widget-shell skin preset (Apex tier). source_hash
# makes an edit to the file plan a new upload.
resource "caputchin_white_label_asset" "logo" {
  troop_id    = caputchin_troop.marketing.id
  axis        = "skin"
  preset_name = "midnight"
  field_key   = "logo"
  kind        = "image"
  file_path   = "${path.module}/assets/logo.png"
  source_hash = filesha256("${path.module}/assets/logo.png")
}

# Reference the url in the preset. The platform deletes an upload no preset
# references, so keep the two together.
resource "caputchin_white_label_preset" "midnight" {
  troop_id = caputchin_troop.marketing.id
  axis     = "skin"
  name     = "midnight"
  values = jsonencode({
    _theme = "dark"
    logo   = caputchin_white_label_asset.logo.url
  })
}

# A game asset sets game_id (configuration = Solo+, skin / locale = Alpha+).
resource "caputchin_customized_game" "leaf" {
  troop_id = caputchin_troop.marketing.id
  game_id  = "caputchin/games/leaf"
}

resource "caputchin_white_label_asset" "leaf_background" {
  troop_id    = caputchin_troop.marketing.id
  game_id     = caputchin_customized_game.leaf.game_id
  axis        = "skin"
  preset_name = "forest"
  field_key   = "background"
  kind        = "image"
  file_path   = "${path.module}/assets/forest.webp"
  source_hash = filesha256("${path.module}/assets/forest.webp")
}
