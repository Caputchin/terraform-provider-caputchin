data "caputchin_site_session_games" "blog" {
  site_id = "site_abc123"
}

output "blog_games" {
  value = data.caputchin_site_session_games.blog.game_ids
}
