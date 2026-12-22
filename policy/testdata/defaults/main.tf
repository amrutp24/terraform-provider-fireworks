terraform {
  required_providers {
    fireworks = {
      source = "amrutp24/fireworks"
    }
  }
}

# Nothing here should be reported with the default settings.
resource "fireworks_deployment" "plain" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type = "NVIDIA_H100_80GB"
}

resource "fireworks_deployment" "shaped" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  deployment_shape = "default"
}

resource "fireworks_deployment" "explicit" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  min_replica_count = 0
  max_replica_count = 4

  autoscaling_policy = {
    scale_to_zero_window = "3600s"
  }
}
