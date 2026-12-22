---
page_title: "Check plans against cost guardrails with Conftest"
subcategory: "Guides"
description: |-
  Rego rules for Conftest that stop a plan with always-on GPUs, long idle windows, too many replicas, the wrong accelerator, or a worst-case cost over budget.
---

# Check plans against cost guardrails with Conftest

A `precondition` protects the configuration it is written in. A policy
protects every configuration that runs through the pipeline, whoever wrote
it. The provider's repository has a small set of
[Conftest](https://www.conftest.dev) rules for Fireworks deployments in
[`policy/fireworks`](https://github.com/amrutp24/terraform-provider-fireworks/tree/main/policy/fireworks).
They read a plan in JSON form, so they run before anything is created.

## What is checked

| Rule | Default |
| --- | --- |
| A deployment keeps replicas running when idle (`min_replica_count` above 0) | not allowed |
| A deployment waits too long before scaling to zero (`scale_to_zero_window`) | at most `1h` |
| A deployment can scale too far (`max_replica_count`) | at most 4 |
| A deployment uses an accelerator outside an allowed list | any accelerator |
| The plan's `fireworks_cost_estimate` results add up to more than a budget | no budget |

With the defaults, a deployment that only sets a model passes: Fireworks
gives it no minimum replicas and scales it to zero after an hour.

## Run it

Download the rules into `./policy`, pinned to a release:

```shell
conftest pull "git::https://github.com/amrutp24/terraform-provider-fireworks.git//policy/fireworks?ref=v0.8.0"
```

Then check a plan:

```shell
terraform plan -out=tfplan
terraform show -json tfplan > plan.json
conftest test plan.json --namespace fireworks.guardrails
```

A plan from OpenTofu (`tofu show -json`) works the same way.

Conftest exits with an error when a rule fails:

```text
FAIL - plan.json - fireworks.guardrails - fireworks_deployment.llama keeps replicas running when idle (min_replica_count = 1). Set it to 0, or add the address to allow_always_on.
```

## Change the limits

Put the settings you want to change in a YAML file and pass it with
`--data`. Anything left out keeps its default.

```yaml
# Settings for the guardrail policy. Pass the file to Conftest with --data.
# Anything left out keeps the default shown here.
fireworks_guardrails:
  # Addresses of deployments that may keep replicas running when idle.
  allow_always_on: []

  # Highest max_replica_count a deployment may have.
  max_replica_count: 4

  # Longest a deployment may sit idle before it scales to zero.
  max_scale_to_zero_window: 1h

  # Accelerator types deployments may use. Empty allows any.
  allowed_accelerators: []

  # Monthly budget in USD for the plan's fireworks_cost_estimate results.
  # null turns the check off.
  monthly_budget_usd: null
```

```shell
conftest test plan.json --namespace fireworks.guardrails --data guardrails.yaml
```

`allow_always_on` takes resource addresses as the plan shows them, such as
`module.serving.fireworks_deployment.llama`. An address without its `count`
or `for_each` key covers every instance.

The budget check adds up `max_monthly_usd` from every
`fireworks_cost_estimate` in the plan, so it only covers deployments that
have an estimate. See the
[budget guardrail guide](https://registry.terraform.io/providers/amrutp24/fireworks/latest/docs/guides/budget-guardrail)
for how to write one.

## What a plan can't show

- A replica count or autoscaling policy set from something that only exists
  after apply isn't in the plan. The rules report it as a warning instead
  of letting it through unnoticed. The same goes for the accelerator of a
  deployment that uses a deployment shape, when an allowed list is set, and
  for an estimate that is read during apply. Add `--fail-on-warn` to treat
  warnings as failures.
- When a configuration leaves out `min_replica_count`, `max_replica_count`
  or `scale_to_zero_window`, the plan doesn't have them either. The rules
  then assume Fireworks' documented defaults: no minimum, a maximum equal
  to the minimum or 1, and one hour.
- The rules look at every deployment in the plan except those being
  destroyed, including ones the plan leaves unchanged.
