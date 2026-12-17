# Shared values: read the resources group that the bootstrap made
data "azurerm_client_config" "current" {}

data "azurerm_resource_group" "app" {
  name = "rg-jurus-lite"
}

locals {
  rg       = data.azurerm_resource_group.app.name
  location = data.azurerm_resource_group.app.location
}

resource "random_string" "suffix" {
  length  = 6
  upper   = false
  special = false
}

# Network: one private network, two rooms
resource "azurerm_virtual_network" "main" {
  name                = "vnet-jurus"
  resource_group_name = local.rg
  location            = local.location
  address_space       = ["10.20.0.0/16"]
}


resource "azurerm_subnet" "vm" {
  name                            = "snet-vm"
  resource_group_name             = local.rg
  virtual_network_name            = azurerm_virtual_network.main.name
  address_prefixes                = ["10.20.1.0/24"]
  default_outbound_access_enabled = false
}

resource "azurerm_subnet" "db" {
  name                 = "snet-db"
  resource_group_name  = local.rg
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.20.2.0/24"]

  # Postgres writes its backup to Azure storage
  service_endpoint {
    service = "Microsoft.Storage"
  }

  delegation {
    name = "postgres"
    service_delegation {
      name    = "Microsoft.DBforPostgreSQL/flexibleServers"
      actions = ["Microsoft.Network/virtualNetworks/subnets/join/action"]
    }
  }
}

# Firewall: nothing gets in to the VM
resource "azurerm_network_security_group" "vm" {
  name                = "nsg-vm"
  resource_group_name = local.rg
  location            = local.location

  security_rule {
    name                       = "deny-all-inbound"
    priority                   = 100
    direction                  = "Inbound"
    access                     = "Deny"
    protocol                   = "*"
    source_port_range          = "*"
    destination_port_range     = "*"
    source_address_prefix      = "*"
    destination_address_prefix = "*"
  }
}

resource "azurerm_subnet_network_security_group_association" "vm" {
  subnet_id                 = azurerm_subnet.vm.id
  network_security_group_id = azurerm_network_security_group.vm.id
}