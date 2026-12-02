data "kinde_api_scopes" "example" {
  api_id = "3890a3a1b4a145bd87be0b407ea39345"
}

output "scope_ids_by_key" {
  value = { for scope in data.kinde_api_scopes.example.scopes : scope.key => scope.id }
}
