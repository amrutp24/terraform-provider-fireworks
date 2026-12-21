---
page_title: "Stop or warm up a deployment on demand"
subcategory: "Guides"
description: |-
  Use the fireworks_deployment_scale action to scale a deployment to zero now, or bring a replica up ahead of traffic.
---

# Stop or warm up a deployment on demand

A deployment with `min_replica_count = 0` stops its replicas by itself, but
only after it has been idle for the scale-to-zero window, an hour by default.
Until then the GPUs are billed.

The `fireworks_deployment_scale` action asks Fireworks to change the replica
count now. It is the same request as `firectl deployment scale`. Declaring
an action does nothing during a normal apply; it runs when you invoke it.

```terraform
terraform {
  # Actions need Terraform 1.14 or later.
  required_version = ">= 1.14"

  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.7"
    }
  }
}

# Reads FIREWORKS_API_KEY and FIREWORKS_ACCOUNT_ID from the environment.
provider "fireworks" {}

data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version

  min_replica_count = 0
  max_replica_count = 2

  # Left alone, idle replicas stay up for an hour before they stop.
  autoscaling_policy = {
    scale_to_zero_window = "1h"
  }
}

# Stop the replicas now, for example at the end of the day:
#
#   terraform apply -invoke=action.fireworks_deployment_scale.stop
action "fireworks_deployment_scale" "stop" {
  config {
    deployment_id = fireworks_deployment.llama.id
    replica_count = 0
  }
}

# Bring one replica up ahead of traffic, so the first request doesn't wait
# for a cold start:
#
#   terraform apply -invoke=action.fireworks_deployment_scale.warm
action "fireworks_deployment_scale" "warm" {
  config {
    deployment_id = fireworks_deployment.llama.id
    replica_count = 1
  }
}

output "deployment" {
  value = fireworks_deployment.llama.name
}
```

Stop the replicas:

```shell
terraform apply -invoke=action.fireworks_deployment_scale.stop
```

Bring one up before a demo or a batch run:

```shell
terraform apply -invoke=action.fireworks_deployment_scale.warm
```

To see what would run without running it, use `terraform plan` with the same
`-invoke` argument.

An action can also run from a resource's lifecycle. This asks for zero
replicas right after a deployment is created or changed:

```terraform
resource "fireworks_deployment" "llama" {
  # ...

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.fireworks_deployment_scale.stop]
    }
  }
}
```

## Things to know

- Actions need Terraform 1.14 or later. OpenTofu doesn't support them; the
  rest of the provider works there as usual.
- The action leaves `min_replica_count`, `max_replica_count` and
  `autoscaling_policy` as they are. Fireworks doesn't document how long a
  requested count holds before autoscaling adjusts it. Treat it as a
  one-time request, and change the deployment's own settings for anything
  that has to last.
- The action returns once Fireworks accepts the request. It doesn't wait for
  replicas to stop or become ready.
