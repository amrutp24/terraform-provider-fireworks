terraform {
  # Ephemeral variables need 1.10 and write-only arguments need 1.11.
  required_version = ">= 1.11"

  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

provider "fireworks" {}

# Set with TF_VAR_wandb_api_key. Ephemeral, so Terraform never writes it to
# a plan or state file.
variable "wandb_api_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

# Bump after rotating the key to push the new value.
variable "wandb_api_key_version" {
  type    = number
  default = 1
}

resource "fireworks_secret" "wandb" {
  secret_id = "wandb"
  key_name  = "WANDB_API_KEY"

  value_wo         = var.wandb_api_key
  value_wo_version = var.wandb_api_key_version
}
