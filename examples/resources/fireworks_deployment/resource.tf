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
}

# A specific shape. Hardware and precision come from the shape, so leave
# accelerator_type and precision unset unless the shape allows overrides.
# This one supports LoRA adapters (multi-LoRA).
resource "fireworks_deployment" "multi_lora" {
  base_model       = "accounts/fireworks/models/mistral-7b"
  deployment_shape = "accounts/fireworks/deploymentShapes/un5mmc48"
  enable_addons    = true
}
