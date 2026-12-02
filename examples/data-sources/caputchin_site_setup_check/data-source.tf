data "caputchin_site_setup_check" "blog" {
  site_id = "site_abc123"
}

# Fail a post-deploy check when the last 15 minutes of real traffic never
# reached a server-side verification.
check "blog_verifies" {
  assert {
    condition     = data.caputchin_site_setup_check.blog.server_verified
    error_message = "No verified session in the last 15 minutes (failure: ${coalesce(data.caputchin_site_setup_check.blog.failure, "none")})."
  }
}
