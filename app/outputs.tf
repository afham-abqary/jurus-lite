# Outputs: names you need in later commands
output "vm_public_ip" {
  value = azurerm_public_ip.vm.ip_address
}

output "postgres_name" {
  value = azurerm_postgresql_flexible_server.main.name
}

output "postgres_fqdn" {
  value = azurerm_postgresql_flexible_server.main.fqdn
}

output "key_vault_name" {
  value = azurerm_key_vault.main.name
}

output "app_identity_principal_id" {
  value = azurerm_user_assigned_identity.app.principal_id
}