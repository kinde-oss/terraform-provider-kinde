# Grant a scope of your own API to an M2M application.
resource "kinde_api_application_authorization" "worker" {
  api_id         = kinde_api.orders.id
  application_id = kinde_application.worker.client_id
}

resource "kinde_api_application_scope" "worker_read_orders" {
  # Referencing the authorization makes Terraform authorize the application
  # before granting scopes, and revoke the scopes before the authorization.
  api_id         = kinde_api_application_authorization.worker.api_id
  application_id = kinde_api_application_authorization.worker.application_id
  scope_id       = kinde_api_scope.read_orders.id
}

# Grant Kinde Management API scopes, looked up by key.
data "kinde_api_scopes" "management" {
  api_id = var.management_api_id
}

locals {
  management_scope_ids = { for scope in data.kinde_api_scopes.management.scopes : scope.key => scope.id }
}

resource "kinde_api_application_authorization" "worker_management" {
  api_id         = var.management_api_id
  application_id = kinde_application.worker.client_id
}

resource "kinde_api_application_scope" "worker_management" {
  for_each = toset(["read:users", "read:organizations"])

  api_id         = kinde_api_application_authorization.worker_management.api_id
  application_id = kinde_api_application_authorization.worker_management.application_id
  scope_id       = local.management_scope_ids[each.key]
}
