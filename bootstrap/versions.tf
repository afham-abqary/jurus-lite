# Versions: Terraform and the provider plugins this folder needs
terraform {
  required_version = ">= 1.17"

  backend "azurerm" {
    resource_group_name  = "rg-jurus-tfstate"
    storage_account_name = "stjurustf683pxc"
    container_name       = "bootstrap"
    key                  = "bootstrap.tfstate"
    use_azuread_auth     = true
  }

  required_providers {
    random = {
      source  = "hashicorp/random"
      version = "~> 3.9"
    }
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 5.0"
    }
  }
}
# End of section

# Provider: how Terraform logs in to Azure (Entra ID for storage, not shared keys)
provider "azurerm" {
  features {}
  storage_use_azuread = true
}
# End of section
