terraform {
  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

provider "fireworks" {}

variable "lora_models" {
  type        = list(string)
  description = "Your LoRA models, e.g. accounts/my-account/models/support-bot-v1."
}

# Only shapes with the MULTI_LORA capability can serve adapters.
data "fireworks_deployment_shape" "multi_lora" {
  base_model    = "accounts/fireworks/models/mistral-7b"
  enable_addons = true
}

# One base deployment shared by every adapter.
resource "fireworks_deployment" "base" {
  base_model       = data.fireworks_deployment_shape.multi_lora.base_model
  deployment_shape = data.fireworks_deployment_shape.multi_lora.version
  enable_addons    = true

  min_replica_count = 0
  max_replica_count = 1

  annotations = {
    "custom/purpose" = "lora-serving"
  }
}

resource "fireworks_deployed_model" "adapter" {
  for_each = toset(var.lora_models)

  model      = each.value
  deployment = fireworks_deployment.base.name
}

output "adapters" {
  value = { for m, a in fireworks_deployed_model.adapter : m => a.name }
}
