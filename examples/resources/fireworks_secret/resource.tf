variable "wandb_api_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "fireworks_secret" "wandb" {
  secret_id = "wandb"
  key_name  = "WANDB_API_KEY"

  # Write-only (Terraform 1.11+): never stored in plan or state.
  value_wo = var.wandb_api_key
  # Change this to push a new value.
  value_wo_version = 1
}
