data "caputchin_site_proxy_dashboard" "shop" {
  site_id = "site_abc123"
  range   = "last7days"
}

# Requests the gate let through without a challenge in the last 7 days.
output "shop_passthrough" {
  value = data.caputchin_site_proxy_dashboard.shop.lifetime.passthrough
}

# A custom range needs both bounds (ISO 8601, at most 366 days apart).
data "caputchin_site_proxy_dashboard" "shop_november" {
  site_id = "site_abc123"
  range   = "custom"
  start   = "2026-11-01T00:00:00Z"
  end     = "2026-12-01T00:00:00Z"
}
