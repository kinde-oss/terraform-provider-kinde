resource "kinde_api" "orders" {
  name     = "Orders API"
  audience = "https://orders.example.com"
}

resource "kinde_api_scope" "read_orders" {
  api_id      = kinde_api.orders.id
  key         = "read:orders"
  description = "Read orders"
}
