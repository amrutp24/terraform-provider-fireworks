# terraform-provider-fireworks

[![CI](https://github.com/amrutp24/terraform-provider-fireworks/actions/workflows/ci.yml/badge.svg)](https://github.com/amrutp24/terraform-provider-fireworks/actions/workflows/ci.yml)
[![Registry](https://img.shields.io/badge/registry-amrutp24%2Ffireworks-5c4ee5)](https://registry.terraform.io/providers/amrutp24/fireworks/latest)

Terraform provider for [Fireworks AI](https://fireworks.ai): GPU inference
deployments, LoRA serving and secrets.

Docs: [registry.terraform.io/providers/amrutp24/fireworks/latest/docs](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs).
Changelog: [CHANGELOG.md](CHANGELOG.md).

## Maturity

A community provider at 0.x. Minor releases can change the schema, so pin a
version.

What has been run against the real API:

| Resource or data source | Production |
| --- | --- |
| `fireworks_deployment` | create requests checked with `validateOnly`; full lifecycle in mock tests |
| `fireworks_deployment_shape` | all lookups read against the real API |
| `fireworks_secret` | create, refresh, destroy |
| `fireworks_deployment_scale` (action) | route checked against the real API; not run on a live deployment, which needs a running GPU |
| `fireworks_deployed_model` | mock tests only; needs a LoRA model on the account |
| `fireworks_model` | mock tests only |
| `fireworks_dataset` | create, refresh, destroy, before Fireworks disabled dataset creation |
| `fireworks_supervised_fine_tuning_job` | mock tests only; Fireworks no longer accepts new jobs |

Where the real API has not been exercised, the schema follows Fireworks'
documentation.

## Usage

```terraform
terraform {
  required_providers {
    fireworks = {
      source  = "amrutp24/fireworks"
      version = "~> 0.5"
    }
  }
}

provider "fireworks" {
  # Read from FIREWORKS_API_KEY and FIREWORKS_ACCOUNT_ID when unset here.
  account_id = "my-account"
}

# The smallest shape Fireworks has validated for the model.
data "fireworks_deployment_shape" "llama" {
  base_model  = "accounts/fireworks/models/llama-v3p1-8b-instruct"
  preset_type = "MINIMAL"
}

resource "fireworks_deployment" "llama" {
  base_model       = data.fireworks_deployment_shape.llama.base_model
  deployment_shape = data.fireworks_deployment_shape.llama.version

  # Scale to zero; the first request afterwards pays a cold start.
  min_replica_count = 0
  max_replica_count = 2
}
```

### Deployments

A deployment reserves GPUs while replicas are up. `min_replica_count`
defaults to 0, which scales to zero when idle; anything above 0 is always-on
spend.

Fireworks requires a deployment shape. `fireworks_deployment_shape` finds
one: without a `preset_type` it returns the shape Fireworks picks for
`"default"`, which is also what the provider sends when `deployment_shape` is
unset. `deployment_shape_version` shows the version Fireworks resolved.
Settings that conflict with the shape, such as `accelerator_type` or
`precision`, make the create fail with an error that names them.

`autoscaling_policy` controls how quickly a deployment scales, including
`scale_to_zero_window` (an hour by default, five minutes at least) and
schedules that keep replicas warm at set times. Durations are written like
`"10m"`.

`apply` waits for `READY`. Set `wait_for_ready = false` to return once the API
accepts the request.

`fireworks_cost_estimate` works out the hourly and monthly cost of a
deployment at its minimum and maximum replica counts, at plan time, so a
`precondition` can stop a plan that could exceed a budget. Its built-in rates
are Fireworks' published on-demand prices on a given date and can be out of
date; the [pricing page](https://fireworks.ai/pricing) is the authority, and
you can supply your own rate.

## Use cases

Complete configurations, also published as guides on the registry:

| Use case | Example | Guide |
| --- | --- | --- |
| Serve a model with scale-to-zero, on the smallest validated shape, with annotations | [`serve-model`](examples/use-cases/serve-model) | [guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/serve-a-model) |
| Load several LoRA adapters onto one multi-LoRA deployment, or onto serverless | [`lora-adapters`](examples/use-cases/lora-adapters) | [guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/serve-lora-adapters) |
| Fail a plan whose worst-case GPU cost is over a monthly budget | [`budget-guardrail`](examples/use-cases/budget-guardrail) | [guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/budget-guardrail) |
| Scale a deployment to zero now, or warm it up ahead of traffic, with an action | [`scale-now`](examples/use-cases/scale-now) | [guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/scale-a-deployment-now) |
| Store an integration key in a secret without writing it to state | [`integration-secrets`](examples/use-cases/integration-secrets) | [guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/keep-secrets-out-of-state) |

The acceptance tests apply each example against the mock API, so they stay
in step with the provider.

## Policy pack

[`policy/fireworks`](policy/fireworks) has [Conftest](https://www.conftest.dev)
rules that check a plan for always-on GPUs, long idle windows, too many
replicas, accelerators outside an allowed list, and a worst-case cost over a
budget. The limits are settings; [`settings.example.yaml`](policy/settings.example.yaml)
lists them. The
[guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/policy-guardrails)
shows how to run it.

## Resources

| Name | Notes |
| --- | --- |
| `fireworks_deployment` | On-demand GPU inference. CRUD, import, waits for `READY`. Annotations must use `custom/` keys. |
| `fireworks_dataset` | Deprecated. Fireworks no longer creates datasets; existing ones can be read, imported and deleted. |
| `fireworks_supervised_fine_tuning_job` | Deprecated. Fireworks no longer accepts new managed fine-tuning jobs; existing ones can be read, imported, cancelled and deleted. |
| `fireworks_secret` | Account secret. `value_wo` (Terraform 1.11+) keeps the value out of state; `value` stores it there. The API never returns it, so changes made outside Terraform aren't detected. |
| `fireworks_deployed_model` | LoRA loaded onto a deployment or onto serverless. CRUD, import, waits for `DEPLOYED`. |

## Data sources

| Name | Notes |
| --- | --- |
| `fireworks_deployment` | An existing deployment. |
| `fireworks_model` | A model, such as a fine-tune's output model. |
| `fireworks_deployment_shape` | A validated shape for a model, optionally filtered by preset, GPU, precision or LoRA support, or a named shape's latest version. |
| `fireworks_cost_estimate` | Hourly and monthly cost of a deployment at its minimum and maximum replicas, from published or supplied GPU rates. No API calls. |

## Actions

| Name | Notes |
| --- | --- |
| `fireworks_deployment_scale` | Asks Fireworks to scale a deployment to a replica count now, including zero. Needs Terraform 1.14+. Doesn't change the deployment's own settings. |

API keys can't be managed: Fireworks only creates them after a browser
sign-in, not with an API key.

## Development

Go as pinned in [`go.mod`](go.mod), Terraform 1.5+.

```bash
go build -o bin/terraform-provider-fireworks .
TF_ACC=1 go test ./...
```

```powershell
go build -o bin/terraform-provider-fireworks.exe .
$env:TF_ACC = "1"; go test ./...
```

The acceptance tests run against an in-process mock of the Fireworks API, so
they need no credentials and no GPU spend.

CI runs the build, `golangci-lint`, `govulncheck`, a `tfplugindocs` drift
check, the acceptance tests across Terraform 1.5 through latest, and the
policy pack against real plans (`policy/test.sh`). A
separate workflow runs gitleaks, OSV-Scanner and CodeQL on every push and
weekly. `docs/`
is generated from the schema, `examples/` and `templates/guides/`: regenerate
it after changing any of them or CI fails on the diff.

For a local build, put `dev_overrides` for `amrutp24/fireworks` in a
`dev.tfrc` pointing at `bin/` and set `TF_CLI_CONFIG_FILE` to it ([dev
overrides](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers)).

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
Security reports: [SECURITY.md](SECURITY.md).

## License

[MPL-2.0](LICENSE)
