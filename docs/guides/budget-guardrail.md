---
page_title: "Fail a plan that could exceed a GPU budget"
subcategory: "Guides"
description: |-
  Estimate a deployment's worst-case cost at plan time and stop the plan when it is over a monthly budget.
---

# Fail a plan that could exceed a GPU budget

A deployment's bill depends on how many replicas are up and for how long.
The worst case is every replica up for the whole month, and that is set by
two numbers in the configuration: the GPU and `max_replica_count`.

`fireworks_cost_estimate` turns those into dollars. It makes no API calls, so
the figures are known during `terraform plan`, and a `precondition` can
reject a plan before anything is created. Raising `max_replicas` past what
the budget allows then fails in review instead of on the invoice.

```terraform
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
```

With one H100 at $8 an hour and up to two replicas, the worst case is
$11,680 a month, which fits the default budget of $12,000. Three replicas
would not, and the plan fails with the figure in the error message.

`scale_to_zero_window` works on the other end of the range: the deployment
stops billing ten minutes after its last request instead of an hour.

## What the estimate is and isn't

- The built-in rates are Fireworks' published on-demand prices on the date
  shown in `rate_source`. Prices change; the
  [pricing page](https://fireworks.ai/pricing) is the authority. Set
  `gpu_hourly_rate_usd` to use a current or negotiated rate, or for a GPU
  with no published price.
- Fireworks bills per GPU-second while replicas are up and nothing while
  scaled to zero, so the real bill falls between `min_monthly_usd` and
  `max_monthly_usd`.
- `preemptible = true` applies the 50% preemptible discount, and
  `region_restricted = true` the 1.5x price of region-restricted deployments.
- Reserved capacity, serverless usage and training aren't covered.
