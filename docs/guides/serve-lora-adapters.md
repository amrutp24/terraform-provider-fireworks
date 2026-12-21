---
page_title: "Serve LoRA adapters"
subcategory: "Guides"
description: |-
  Load several LoRA adapters onto one multi-LoRA deployment.
---

# Serve LoRA adapters

Several LoRA adapters can share one base deployment. The deployment needs a
shape with the `MULTI_LORA` capability and `enable_addons = true`. Setting
`enable_addons` on the data source returns only those shapes. Llama 3.1 8B
has none at the moment; Mistral 7B does.

Each adapter in `lora_models` is loaded with `fireworks_deployed_model`. The
first adapter loaded for a model becomes its default.

```terraform
terraform {
  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

provider "fireworks" {}

variable "lora_models" {
  type        = list(string)
  description = "Your LoRA models, e.g. accounts/my-account/models/support-bot-v1."
}

# Only shapes with the MULTI_LORA capability can serve adapters.
data "fireworks_deployment_shape" "multi_lora" {
  base_model    = "accounts/fireworks/models/mistral-7b"
  enable_addons = true
}

# One base deployment shared by every adapter.
resource "fireworks_deployment" "base" {
  base_model       = data.fireworks_deployment_shape.multi_lora.base_model
  deployment_shape = data.fireworks_deployment_shape.multi_lora.version
  enable_addons    = true

  min_replica_count = 0
  max_replica_count = 1

  annotations = {
    "custom/purpose" = "lora-serving"
  }
}

resource "fireworks_deployed_model" "adapter" {
  for_each = toset(var.lora_models)

  model      = each.value
  deployment = fireworks_deployment.base.name
}

output "adapters" {
  value = { for m, a in fireworks_deployed_model.adapter : m => a.name }
}
```

Addons need a full-precision shape; FP8 and FP4 deployments can't load them.

## Without a dedicated deployment

To skip the base deployment, load an adapter onto shared serverless GPUs.
Fireworks allows up to three adapters per base model this way.

```terraform
resource "fireworks_deployed_model" "adapter" {
  model      = "accounts/my-account/models/support-bot-v1"
  serverless = true
}
```
