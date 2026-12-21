terraform {
  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

# Reads FIREWORKS_API_KEY and FIREWORKS_ACCOUNT_ID from the environment.
provider "fireworks" {}

variable "environment" {
  type    = string
  default = "dev"
}

# The smallest shape Fireworks has validated for the model.
data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version
  display_name     = "llama-${var.environment}"

  # No replicas, and no GPU spend, while idle. The first request after that
  # waits for a cold start.
  min_replica_count = 0
  max_replica_count = var.environment == "prod" ? 4 : 1

  annotations = {
    "custom/env"  = var.environment
    "custom/team" = "ml-platform"
  }
}

output "deployment" {
  value = fireworks_deployment.llama.name
}

# Send requests to this model ID to reach this deployment.
output "model" {
  value = "${fireworks_deployment.llama.base_model}#${fireworks_deployment.llama.name}"
}

output "hardware" {
  value = "${data.fireworks_deployment_shape.llama.accelerator_count}x ${data.fireworks_deployment_shape.llama.accelerator_type}, ${data.fireworks_deployment_shape.llama.precision}"
}
