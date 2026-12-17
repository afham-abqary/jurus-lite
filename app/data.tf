# Private DNS: lets the VM find Postgres by name inside the network
resource "azurerm_private_dns_zone" "db" {
  name                = "jurus.private.postgres.database.azure.com"
  resource_group_name = local.rg
}

resource "azurerm_private_dns_zone_virtual_network_link" "db" {
  name                = "link-vnet-jurus"
  private_dns_zone_id = azurerm_private_dns_zone.db.id
  virtual_network_id  = azurerm_virtual_network.main.id
}

# Postgres: private address only, Entra login only (no password exists)
resource "azurerm_postgresql_flexible_server" "main" {
  name                          = "psql-jurus-${random_string.suffix.result}"
  resource_group_name           = local.rg
  location                      = local.location
  version                       = "17"
  sku_name                      = "B_Standard_B2ats_v2"
  storage_mb                    = 32768
  backup_retention_days         = 7
  delegated_subnet_id           = azurerm_subnet.db.id
  private_dns_zone_id           = azurerm_private_dns_zone.db.id
  public_network_access_enabled = false

  authentication {
    active_directory_auth_enabled = true
    password_auth_enabled         = false
    tenant_id                     = data.azurerm_client_config.current.tenant_id
  }

  lifecycle {
    ignore_changes = [zone]
  }

  depends_on = [azurerm_private_dns_zone_virtual_network_link.db]
}