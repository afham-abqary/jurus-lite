# Versions and remote state (the tfstate drawer)
terraform {
  required_version = ">= 1.17"

  backend "azurerm" {
    resource_group_name = "rg-jurus-tfstate"
    container_name      = "tfstate"
    key                 = "app.tfstate"
    use_azuread_auth    = true
    # storage_account_name is passed at init wth -backend-config
  }

  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 5.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.9"
    }
  }
}

provider "azurerm" {
  features {}
}
# End of section