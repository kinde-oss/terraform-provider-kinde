resource "kinde_application" "worker" {
  name = "Orders worker"
  type = "m2m"
}

resource "kinde_api_application_authorization" "worker" {
  api_id         = kinde_api.orders.id
  application_id = kinde_application.worker.client_id
}
