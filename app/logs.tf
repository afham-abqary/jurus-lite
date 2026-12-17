# Logs: kept outside the VM
resource "azurerm_log_analytics_workspace" "main" {
  name                         = "log-jurus"
  resource_group_name          = local.rg
  location                     = local.location
  sku                          = "PerGB2018"
  retention_in_days            = 30
  daily_quota_gb               = 0.5
  local_authentication_enabled = false
}

resource "azurerm_virtual_machine_extension" "ama" {
  name                       = "AzureMonitorLinuxAgent"
  virtual_machine_id         = azurerm_linux_virtual_machine.main.id
  publisher                  = "Microsoft.Azure.Monitor"
  type                       = "AzureMonitorLinuxAgent"
  type_handler_version       = "1.33"
  auto_upgrade_minor_version = true

  settings = jsonencode({
    authentication = {
      managedIdentity = {
        identifier-name  = "mi_res_id"
        identifier-value = azurerm_user_assigned_identity.app.id
      }
    }
  })
}

resource "azurerm_monitor_data_collection_rule" "syslog" {
  name                = "dcr-jurus-syslog"
  resource_group_name = local.rg
  location            = local.location
  kind                = "Linux"

  destinations {
    log_analytics {
      name                  = "workspace"
      workspace_resource_id = azurerm_log_analytics_workspace.main.id
    }
  }

  data_flow {
    streams      = ["Microsoft-Syslog"]
    destinations = ["workspace"]
  }

  data_sources {
    syslog {
      name           = "app-and-auth"
      streams        = ["Microsoft-Syslog"]
      facility_names = ["local0", "auth", "authpriv"]
      log_levels     = ["Info", "Notice", "Warning", "Error", "Critical", "Alert", "Emergency"]
    }
  }
}

resource "azurerm_monitor_data_collection_rule_association" "vm" {
  name                    = "dcra-vm"
  target_resource_id      = azurerm_linux_virtual_machine.main.id
  data_collection_rule_id = azurerm_monitor_data_collection_rule.syslog.id
}
# End of section

# Alert: email me when the API logs an error
resource "azurerm_monitor_action_group" "email" {
  name                = "ag-jurus"
  resource_group_name = local.rg
  short_name          = "jurus"

  email_receiver {
    name          = "owner"
    email_address = var.alert_email
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "api_errors" {
  name                  = "alert-api-errors"
  resource_group_name   = local.rg
  location              = local.location
  scopes                = [azurerm_log_analytics_workspace.main.id]
  severity              = 2
  evaluation_frequency  = "PT5M"
  window_duration       = "PT5M"
  skip_query_validation = true

  criteria {
    query                   = "Syslog | where Facility == 'local0' | where SyslogMessage has '\"level\":\"ERROR\"'"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 0
  }

  action {
    action_groups = [azurerm_monitor_action_group.email.id]
  }
}