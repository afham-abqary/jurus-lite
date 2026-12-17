# Public IP: used for OUTBOUND only. The firewall drops everything inbound.
resource "azurerm_public_ip" "vm" {
  name                = "pip-vm"
  resource_group_name = local.rg
  location            = local.location
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_network_interface" "vm" {
  name                = "nic-vm"
  resource_group_name = local.rg
  location            = local.location

  ip_configuration {
    name                          = "main"
    subnet_id                     = azurerm_subnet.vm.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.vm.id
  }

  depends_on = [azurerm_subnet_network_security_group_association.vm]
}

# The VM: runs cloudflared and the API
resource "azurerm_linux_virtual_machine" "main" {
  name                  = "vm-jurus"
  resource_group_name   = local.rg
  location              = local.location
  size                  = "Standard_B2ts_v2"
  admin_username        = "jurusadmin"
  network_interface_ids = [azurerm_network_interface.vm.id]

  # replace() removes Windows line endings, which would break the Linux scripts
  custom_data = base64encode(replace(templatefile("${path.module}/cloud-init.yaml", {
    client_id  = azurerm_user_assigned_identity.app.client_id
    vault_name = azurerm_key_vault.main.name
    db_host    = azurerm_postgresql_flexible_server.main.fqdn
  }), "\r\n", "\n"))

  admin_ssh_key {
    username   = "jurusadmin"
    public_key = trimspace(file("${path.module}/vm_key.pub"))
  }

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.app.id]
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  depends_on = [azurerm_role_assignment.vm_reads_secrets]
}