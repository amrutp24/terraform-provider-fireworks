# Changelog

All notable changes to this provider. Versions follow [SemVer](https://semver.org).

## [0.8.0] - 2026-12-21

### Added
- Conftest policy pack in `policy/fireworks`: rules that check a plan for always-on GPUs, long idle windows, too many replicas, accelerators outside an allowed list, and a worst-case cost over a budget. The limits are settings
- Guide for running the policy pack

No changes to the provider itself.

## [0.7.0] - 2026-12-21

### Added
- `fireworks_deployment_scale` action: asks Fireworks to scale a deployment to a replica count now, including zero. Needs Terraform 1.14 or later
- Guide and example for stopping or warming up a deployment on demand

### Changed
- The serve-a-model guide points to the budget guardrail guide for cost

## [0.6.0] - 2026-12-21

### Added
- `autoscaling_policy` on `fireworks_deployment`: scale-up, scale-down and scale-to-zero windows, load targets, and up to five scaling schedules. Durations are written like `"10m"`
- `fireworks_cost_estimate` data source: hourly and monthly cost of a deployment at its minimum and maximum replica counts, known at plan time. Built-in rates are Fireworks' published on-demand prices as of 2026-12-21; `gpu_hourly_rate_usd` overrides them
- Guide and example for failing a plan whose worst-case cost is over a monthly budget

## [0.5.1] - 2026-12-20

### Added
- Guides on the registry: serving a model with scale-to-zero, serving LoRA adapters, and keeping integration keys out of state. Matching runnable examples are in `examples/use-cases/`

No changes to the provider itself.

## [0.5.0] - 2026-12-20

### Added
- `fireworks_deployment_shape` data source. It finds a validated shape for a model, optionally filtered by preset, GPU, precision or LoRA support, or looks up a named shape's latest version
- `annotations` on `fireworks_deployment` and its data source. Keys must start with `custom/`

### Changed
- `deployment_shape` on `fireworks_deployment` also accepts a shape version name

## [0.4.0] - 2026-12-20

### Added
- `fireworks_secret` resource. `value_wo` and `value_wo_version` keep the value out of state (Terraform 1.11+)
- `fireworks_deployed_model` resource for loading a LoRA or fine-tuned model onto a deployment or serverless
- `deployment_shape`, `deployment_shape_version`, `accept_shapeless_risk` and `enable_addons` on `fireworks_deployment`

### Fixed
- `fireworks_deployment` couldn't create deployments because Fireworks now requires a shape. The provider sends `"default"` when none is set
- Creating a deployment without a region failed with an inconsistent-result error

### Changed
- Destroying a `fireworks_supervised_fine_tuning_job` that is still queued or running cancels it before deleting it
- `region` on `fireworks_deployment` is now computed as well as optional

### Deprecated
- `fireworks_dataset` and `fireworks_supervised_fine_tuning_job`. Fireworks no longer creates datasets or accepts new managed fine-tuning jobs

### Security
- Go toolchain 1.26.10 → 1.26.12
- `golang.org/x/net` v0.60.0 → v0.64.0, `golang.org/x/crypto` v0.57.0 → v0.60.0, `github.com/yuin/goldmark` v1.7.7 → v1.7.17
- CI now scans for secrets (gitleaks), vulnerable dependencies (OSV-Scanner) and code issues (CodeQL)

## [0.3.2] - 2026-11-09

### Security
- Go toolchain 1.26.5 → 1.26.10
- `golang.org/x/net` v0.57.0 → v0.60.0, `golang.org/x/crypto` v0.54.0 → v0.57.0, `google.golang.org/grpc` v1.82.1 → v1.83.2

### Changed
- README rewritten

## [0.3.1] - 2026-08-01

### Security
- `google.golang.org/grpc` v1.79.3 → v1.82.1 (GO-2026-6061)

## [0.3.0] - 2026-07-11

### Added
- `docs/` now generated from the provider schema with tfplugindocs; CI fails on drift
- CI: golangci-lint, govulncheck, `go mod tidy` check, and acceptance tests across a Terraform version matrix (1.5 → latest)
- Dependabot for Go modules and GitHub Actions; all CI actions pinned to commit SHAs
- Community health files (contributing, security policy, issue/PR templates)

### Security
- Go toolchain 1.26.2 → 1.26.5 and `golang.org/x/net` v0.52.0 → v0.57.0, clearing all govulncheck findings (crypto/tls ECH leak, net/textproto, crypto/x509, x/net idna and HTTP/2 issues)

## [0.2.0] - 2026-07-08

### Added
- `fireworks_supervised_fine_tuning_job` resource — asynchronous SFT jobs (immutable; state tracked on refresh)
- `fireworks_model` data source — look up a model, e.g. a fine-tune's output model

## [0.1.0] - 2026-07-07

### Added
- Initial release: `fireworks_deployment` resource (full CRUD, import, waits for `READY`), `fireworks_dataset` resource (immutable), `fireworks_deployment` data source
- Mock-API acceptance test suite; GoReleaser release pipeline with GPG-signed registry artifacts
