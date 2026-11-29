resource "kinde_organization" "example" {
  name   = "Acme"
  handle = "acme"

  # Users who sign up with an @acme.com email address join this organization.
  allowed_domains          = ["acme.com"]
  is_auto_join_domain_list = true

  sender_name = "Acme"
}
