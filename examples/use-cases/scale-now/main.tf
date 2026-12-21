terraform {
  # Actions need Terraform 1.14 or later.
  required_version = ">= 1.14"

  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.7"
    }
  }
}

# Reads FIREWORKS_API_KEY and FIREWORKS_ACCOUNT_ID from the environment.
provider "fireworks" {}

data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version

  min_replica_count = 0
  max_replica_count = 2

  # Left alone, idle replicas stay up for an hour before they stop.
  autoscaling_policy = {
    scale_to_zero_window = "1h"
  }
}

# Stop the replicas now, for example at the end of the day:
#
#   terraform apply -invoke=action.fireworks_deployment_scale.stop
action "fireworks_deployment_scale" "stop" {
  config {
    deployment_id = fireworks_deployment.llama.id
    replica_count = 0
  }
}

# Bring one replica up ahead of traffic, so the first request doesn't wait
# for a cold start:
#
#   terraform apply -invoke=action.fireworks_deployment_scale.warm
action "fireworks_deployment_scale" "warm" {
  config {
    deployment_id = fireworks_deployment.llama.id
    replica_count = 1
  }
}

output "deployment" {
  value = fireworks_deployment.llama.name
}
