data "caputchin_troop_proxy_dashboard" "marketing" {
  troop_id = "troop_abc123"
  range    = "last28days"
}

output "marketing_challenges_served" {
  value = data.caputchin_troop_proxy_dashboard.marketing.lifetime.challenge_served
}
