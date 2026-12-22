#!/usr/bin/env bash
# Tests the guardrail policy against real plans.
#
# Runs the Rego unit tests, then builds the provider from this checkout,
# plans each configuration under policy/testdata and compares what Conftest
# reports with that case's expected.txt. Planning these configurations makes
# no API calls, so no credentials are needed and nothing is created.
#
# Needs go, terraform and conftest. CONFTEST can name another command to run
# Conftest with, such as a container.
set -euo pipefail

cd "$(dirname "$0")/.."

# Unquoted on purpose, so CONFTEST can carry arguments.
conftest_cmd=${CONFTEST:-conftest}
namespace=fireworks.guardrails
work=$(mktemp -d)

echo "== unit tests"
$conftest_cmd verify --policy policy/fireworks --no-color

echo "== building the provider"
platform="$(go env GOOS)_$(go env GOARCH)"
mirror="$work/mirror/registry.terraform.io/amrutp24/fireworks/0.0.1/$platform"
mkdir -p "$mirror"
go build -o "$mirror/terraform-provider-fireworks_v0.0.1" .

# Terraform installs the provider from this build instead of the registry.
cat > "$work/terraform.rc" <<EOF
provider_installation {
  filesystem_mirror {
    path    = "$work/mirror"
    include = ["amrutp24/fireworks"]
  }
  direct {
    exclude = ["amrutp24/fireworks"]
  }
}
EOF
export TF_CLI_CONFIG_FILE="$work/terraform.rc"
export TF_IN_AUTOMATION=1
export FIREWORKS_API_KEY=unused
export FIREWORKS_ACCOUNT_ID=policy-test

echo "== plans"
status=0
for dir in policy/testdata/*/; do
  name=$(basename "$dir")
  run="$work/$name"
  cp -R "$dir" "$run"

  terraform -chdir="$run" init -input=false -backend=false > "$run/init.log" 2>&1 ||
    { cat "$run/init.log"; exit 1; }
  terraform -chdir="$run" plan -input=false -no-color -out=tfplan > "$run/plan.log" 2>&1 ||
    { cat "$run/plan.log"; exit 1; }
  terraform -chdir="$run" show -json tfplan > "$run/plan.json"

  args=(test "$run/plan.json" --policy policy/fireworks --namespace "$namespace" --no-color)
  if [ -f "$run/settings.yaml" ]; then
    args+=(--data "$run/settings.yaml")
  fi

  # Conftest exits 1 when a rule denies. The comparison below decides
  # whether that was expected.
  $conftest_cmd "${args[@]}" > "$run/out.txt" 2>&1 || true
  if ! grep -q ' tests, ' "$run/out.txt"; then
    echo "FAIL $name: Conftest did not run the policy"
    cat "$run/out.txt"
    status=1
    continue
  fi

  { grep -E '^(FAIL|WARN) - ' "$run/out.txt" || true; } |
    sed -E "s/^(FAIL|WARN) - .* - $namespace - /\1 - /" |
    LC_ALL=C sort > "$run/got.txt"
  tr -d '\r' < "$dir/expected.txt" | LC_ALL=C sort > "$run/want.txt"

  if diff -u "$run/want.txt" "$run/got.txt"; then
    echo "ok   $name"
  else
    echo "FAIL $name: reported lines differ from expected.txt (- expected, + reported)"
    status=1
  fi
done

exit $status
