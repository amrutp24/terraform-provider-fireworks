terraform {
  required_providers {
    fireworks = {
      source = "amrutp24/fireworks"
    }
  }
}

resource "terraform_data" "sizing" {
  input = 1
}

resource "fireworks_deployment" "llama" {
  base_model        = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  accelerator_type  = "NVIDIA_H100_80GB"
  max_replica_count = 2
}

# 2 x USD 8 x 730 hours = USD 11680.
data "fireworks_cost_estimate" "llama" {
  accelerator_type  = "NVIDIA_H100_80GB"
  max_replica_count = 2
}

# 1 x USD 13 x 730 hours = USD 9490.
data "fireworks_cost_estimate" "other" {
  accelerator_type = "NVIDIA_B200_180GB"
}

# Read during apply, so the plan has no figure for it.
data "fireworks_cost_estimate" "late" {
  accelerator_type  = "NVIDIA_H100_80GB"
  max_replica_count = terraform_data.sizing.output
}
