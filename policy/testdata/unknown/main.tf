terraform {
  required_providers {
    fireworks = {
      source = "amrutp24/fireworks"
    }
  }
}

# Values that only exist after apply can't be checked, and are reported as
# warnings instead of being passed silently.
resource "terraform_data" "sizing" {
  input = 1
}

resource "fireworks_deployment" "late" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  min_replica_count = terraform_data.sizing.output
}

module "child" {
  source = "./child"
  count  = 1

  max_replicas = terraform_data.sizing.output
}
