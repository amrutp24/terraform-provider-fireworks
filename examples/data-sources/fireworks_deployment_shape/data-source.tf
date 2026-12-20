# The smallest validated shape for a model.
data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version
}

# A shape that can serve LoRA adapters.
data "fireworks_deployment_shape" "multi_lora" {
  base_model    = "accounts/fireworks/models/mistral-7b"
  enable_addons = true
}
