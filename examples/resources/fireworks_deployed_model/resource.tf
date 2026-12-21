# Serve a LoRA model on shared serverless GPUs.
resource "fireworks_deployed_model" "tuned" {
  model        = "accounts/my-account/models/support-bot-v1"
  serverless   = true
  display_name = "support bot v1"
}

# Or load it onto a dedicated deployment that has addons enabled.
resource "fireworks_deployed_model" "dedicated" {
  model      = "accounts/my-account/models/my-lora"
  deployment = "accounts/my-account/deployments/my-addons-deployment"
  default    = true
}
