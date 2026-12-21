terraform {
  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.6"
    }
  }
}

provider "fireworks" {}

variable "monthly_budget_usd" {
  type    = number
  default = 12000
}

locals {
  max_replicas = 2
}

data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

# No API calls: the numbers are known at plan time.
data "fireworks_cost_estimate" "llama" {
  accelerator_type  = data.fireworks_deployment_shape.llama.accelerator_type
  accelerator_count = data.fireworks_deployment_shape.llama.accelerator_count
  min_replica_count = 0
  max_replica_count = local.max_replicas
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version

  min_replica_count = 0
  max_replica_count = local.max_replicas

  # Stop paying 10 minutes after the last request instead of an hour.
  autoscaling_policy = {
    scale_to_zero_window = "10m"
  }

  lifecycle {
    precondition {
      condition     = data.fireworks_cost_estimate.llama.max_monthly_usd <= var.monthly_budget_usd
      error_message = "Worst case is USD ${data.fireworks_cost_estimate.llama.max_monthly_usd} a month, over the monthly budget of USD ${var.monthly_budget_usd}. Lower max_replicas or raise the budget."
    }
  }
}

output "worst_case_monthly_usd" {
  value = data.fireworks_cost_estimate.llama.max_monthly_usd
}

output "idle_monthly_usd" {
  value = data.fireworks_cost_estimate.llama.min_monthly_usd
}

output "rate_source" {
  value = data.fireworks_cost_estimate.llama.rate_source
}
