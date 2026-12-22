terraform {
  required_providers {
    fireworks = {
      source = "amrutp24/fireworks"
    }
  }
}

resource "fireworks_deployment" "big" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  max_replica_count = 3

  autoscaling_policy = {
    scale_to_zero_window = "1800s"
  }
}

resource "fireworks_deployment" "slow" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type = "NVIDIA_H100_80GB"

  autoscaling_policy = {
    scale_to_zero_window = "45m"
  }
}

# No autoscaling_policy, so Fireworks' one hour applies.
resource "fireworks_deployment" "default_window" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type = "NVIDIA_H100_80GB"
}

resource "fireworks_deployment" "gpu" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type = "NVIDIA_B200_180GB"

  autoscaling_policy = {
    scale_to_zero_window = "10m"
  }
}

# The accelerator comes from the shape and isn't in the plan.
resource "fireworks_deployment" "shaped" {
  base_model       = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  deployment_shape = "default"

  autoscaling_policy = {
    scale_to_zero_window = "10m"
  }
}
