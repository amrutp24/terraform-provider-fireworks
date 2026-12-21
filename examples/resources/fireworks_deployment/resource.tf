# Fireworks picks a validated shape for the model ("default" is used when
# deployment_shape is unset).
resource "fireworks_deployment" "llama" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  display_name      = "prod inference"
  min_replica_count = 0 # scale to zero when idle
  max_replica_count = 2

  # Keys must start with "custom/".
  annotations = {
    "custom/team" = "ml-platform"
    "custom/env"  = "prod"
  }

  autoscaling_policy = {
    # Scale to zero after 10 idle minutes instead of the default hour.
    scale_to_zero_window = "10m"

    # Keep one replica warm during working hours.
    scaling_schedules = {
      business-hours = {
        min_replica_count = 1
        schedule          = "0 8 * * Mon-Fri"
        duration          = "10h"
        timezone          = "America/New_York"
      }
    }
  }
}

# A specific shape. Hardware and precision come from the shape, so leave
# accelerator_type and precision unset unless the shape allows overrides.
# This one supports LoRA adapters (multi-LoRA).
resource "fireworks_deployment" "multi_lora" {
  base_model       = "accounts/fireworks/models/mistral-7b"
  deployment_shape = "accounts/fireworks/deploymentShapes/un5mmc48"
  enable_addons    = true
}
