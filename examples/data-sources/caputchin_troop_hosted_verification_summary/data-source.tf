data "caputchin_troop_hosted_verification_summary" "marketing" {
  troop_id = "troop_abc123"
}

output "marketing_uses_hosted_verification" {
  value = data.caputchin_troop_hosted_verification_summary.marketing.any_enabled
}
