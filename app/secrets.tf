# Key card for the VM: survives a VM rebuild
resource "azurerm_user_assigned_identity" "app" {
  name                = "id-jurus-app"
  resource_group_name = local.rg
  location            = local.location
}

# The safe: holds only the tunnel token
resource "azurerm_key_vault" "main" {
  name                       = "kv-jurus-${random_string.suffix.result}"
  resource_group_name        = local.rg
  location                   = local.location
  tenant_id                  = data.azurerm_client_config.current.tenant_id
  sku_name                   = "standard"
  rbac_authorization_enabled = true
  purge_protection_enabled   = false
  soft_delete_retention_days = 7
}

resource "azurerm_role_assignment" "vm_reads_secrets" {
  scope                = azurerm_key_vault.main.id
  role_definition_name = "Key Vault Secrets User"
  principal_id         = azurerm_user_assigned_identity.app.principal_id
  principal_type       = "ServicePrincipal"
}