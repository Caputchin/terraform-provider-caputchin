data "caputchin_game_customization" "leaf" {
  troop_id = "troop_abc123"
  game_id  = "caputchin/games/leaf"
}

# The skin presets the game ships with, by name.
output "leaf_bundled_skins" {
  value = try(keys(jsondecode(data.caputchin_game_customization.leaf.axes).skin.bundled), [])
}

output "leaf_update_available" {
  value = data.caputchin_game_customization.leaf.update_available
}
