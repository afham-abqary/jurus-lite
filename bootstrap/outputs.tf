# Outputs: values the pipeline needs, stored as GitHub Actions variables (never in a file)
output "storage_account_name" {
  value = azurerm_storage_account.storage.name
}

output "plan_client_id" {
  value = azurerm_user_assigned_identity.plan.client_id
}

output "apply_client_id" {
  value = azurerm_user_assigned_identity.apply.client_id
}

output "tenant_id" {
  value = data.azurerm_client_config.current.tenant_id
}

output "subscription_id" {
  value = data.azurerm_client_config.current.subscription_id
}
# End of section
