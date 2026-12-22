terraform {
  required_providers {
    fireworks = {
      source = "amrutp24/fireworks"
    }
  }
}

variable "max_replicas" {
  type = number
}

resource "fireworks_deployment" "nested" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  max_replica_count = var.max_replicas
}

# Sets neither count, so the defaults apply and nothing is reported.
resource "fireworks_deployment" "nested_defaults" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type = "NVIDIA_H100_80GB"
}
