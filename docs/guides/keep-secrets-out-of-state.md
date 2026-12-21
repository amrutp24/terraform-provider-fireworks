---
page_title: "Keep integration keys out of state"
subcategory: "Guides"
description: |-
  Store a key such as a Weights & Biases API key in a Fireworks secret without writing it to a plan or state file.
---

# Keep integration keys out of state

`value_wo` is write-only: Terraform 1.11 and later send it to the provider
but never store it in a plan or state file. Passing it an ephemeral variable
keeps the key out of those files entirely.

```terraform
terraform {
  # Ephemeral variables need 1.10 and write-only arguments need 1.11.
  required_version = ">= 1.11"

  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

provider "fireworks" {}

# Set with TF_VAR_wandb_api_key. Ephemeral, so Terraform never writes it to
# a plan or state file.
variable "wandb_api_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

# Bump after rotating the key to push the new value.
variable "wandb_api_key_version" {
  type    = number
  default = 1
}

resource "fireworks_secret" "wandb" {
  secret_id = "wandb"
  key_name  = "WANDB_API_KEY"

  value_wo         = var.wandb_api_key
  value_wo_version = var.wandb_api_key_version
}
```

Set the key in the environment rather than in a file, for example
`TF_VAR_wandb_api_key`, before planning and applying.

Terraform can't see changes to a write-only value, so after rotating the key
bump `wandb_api_key_version` (or `value_wo_version`) to push the new value.

On Terraform older than 1.11, use `value` instead. It works the same way but
is stored in state.
