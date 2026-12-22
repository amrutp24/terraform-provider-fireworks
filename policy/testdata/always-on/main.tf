terraform {
  required_providers {
    fireworks = {
      source = "amrutp24/fireworks"
    }
  }
}

# Allowed by settings.yaml.
resource "fireworks_deployment" "pinned" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  min_replica_count = 1
}

resource "fireworks_deployment" "pool" {
  count = 2

  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  min_replica_count = 2
  max_replica_count = 3
}

# Allowed for every instance by its address without the key.
resource "fireworks_deployment" "regional" {
  for_each = toset(["a", "b"])

  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  min_replica_count = 1
}
