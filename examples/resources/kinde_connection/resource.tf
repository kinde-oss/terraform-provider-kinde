variable "google_client_secret" {
  type      = string
  sensitive = true
}

resource "kinde_connection" "google" {
  name         = "google"
  display_name = "Google"
  strategy     = "oauth2:google"

  options = {
    client_id     = "1234567890-abc.apps.googleusercontent.com"
    client_secret = var.google_client_secret

    # Merge users on email address only after they verify it with a one-time code.
    trust_mode = "validate"
  }
}
