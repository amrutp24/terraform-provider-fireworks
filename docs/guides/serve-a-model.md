---
page_title: "Serve a model with scale-to-zero"
subcategory: "Guides"
description: |-
  Deploy a model on the smallest validated shape, scale to zero when idle, and tag it with annotations.
---

# Serve a model with scale-to-zero

This deploys Llama 3.1 8B on the smallest shape Fireworks has validated for
it. With `min_replica_count = 0` the deployment has no replicas, and no GPU
spend, while idle. The first request after an idle period waits for a cold
start.

`fireworks_deployment_shape` picks the shape. Without a `preset_type` it
returns the shape Fireworks would choose for `deployment_shape = "default"`.
Use `FAST` or `THROUGHPUT` for the other presets. The deployment pins the
exact shape version, so a new version only reaches it when the data source is
read again and the change is applied.

Annotation keys must start with `custom/`. Annotations Fireworks adds itself
are left alone and don't show up as changes.

```terraform
terraform {
  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

# Reads FIREWORKS_API_KEY and FIREWORKS_ACCOUNT_ID from the environment.
provider "fireworks" {}

variable "environment" {
  type    = string
  default = "dev"
}

# The smallest shape Fireworks has validated for the model.
data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version
  display_name     = "llama-${var.environment}"

  # No replicas, and no GPU spend, while idle. The first request after that
  # waits for a cold start.
  min_replica_count = 0
  max_replica_count = var.environment == "prod" ? 4 : 1

  annotations = {
    "custom/env"  = var.environment
    "custom/team" = "ml-platform"
  }
}

output "deployment" {
  value = fireworks_deployment.llama.name
}

# Send requests to this model ID to reach this deployment.
output "model" {
  value = "${fireworks_deployment.llama.base_model}#${fireworks_deployment.llama.name}"
}

output "hardware" {
  value = "${data.fireworks_deployment_shape.llama.accelerator_count}x ${data.fireworks_deployment_shape.llama.accelerator_type}, ${data.fireworks_deployment_shape.llama.precision}"
}
```

The `model` output is the model ID to send requests to: the base model plus
`#` and the deployment name.

GPU rates are on the [pricing page](https://fireworks.ai/pricing). To see a
deployment's cost at plan time, or stop a plan that is over budget, see the
[budget guardrail guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/budget-guardrail).
