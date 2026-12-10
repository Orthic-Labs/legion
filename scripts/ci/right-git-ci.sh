#!/usr/bin/env bash
set -euo pipefail

if [[ "${GITHUB_ACTIONS:-}" != "true" ]]; then
  echo "Run this build gate through the managed GitHub workflow." >&2
  exit 1
fi

# Remove only empty IPC storage: failed process-tree reaping deliberately
# retains live namespaces. Never recursively remove them from an EXIT trap.
legion_ci_ipc_storage=""
cleanup_ci_storage() {
  local status=$?
  if [[ -n "${regen_log:-}" ]]; then rm -f "$regen_log"; fi
  if [[ -n "${regen_patch:-}" ]]; then rm -f "$regen_patch"; fi
  if [[ -n "$legion_ci_ipc_storage" ]]; then
    if ! rmdir "$legion_ci_ipc_storage"; then
      printf 'Preserving IPC run storage: %s\n' "$legion_ci_ipc_storage" >&2
    fi
  fi
  return "$status"
}
trap cleanup_ci_storage EXIT

regenerate_workflow=false
if [[ "${GITHUB_WORKFLOW:-}" == "legion-regenerate" ]]; then
  regenerate_workflow=true
fi

if [[ "$regenerate_workflow" != "true" ]]; then
  if [[ -n "$(git status --porcelain --untracked-files=all)" ]]; then
    echo "Refusing canonical regeneration: CI checkout is not clean before the gate." >&2
    exit 1
  fi
fi

# Dependency-independent deterministic checks run first, before installation,
# regeneration and compilation, so a defect fails in seconds instead of after the
# build. They need only Python, rustfmt and the committed tree; each keeps the
# fail-closed set -e semantics. Later checks run right after their prerequisites.
export PYTHONDONTWRITEBYTECODE=1
(cd engine && cargo fmt --all -- --check)

# python-lint (orthic V5 A01; gate.json `python-lint`): the pinned ruff, installed with pip --require-hashes,
# over every tracked Python file in scripts/lint/python-files.txt. Fails on a file missing from that list.
legion_python="$(command -v python3 || command -v python)"
"$legion_python" -I scripts/lint/python_lint.py install
"$legion_python" -I scripts/lint/python_lint.py check
# frozen-paths (orthic V5 A09; gate.json `frozen-paths`): frozen history and policy files hold their recorded content.
"$legion_python" -I scripts/frozen/frozen_paths.py check
# contracts, budgets, generated, core-tests (orthic#36 proposal 50; gate.json's checks of the same ids): the 1.0.1
# contracts and budgets, the generated files, and the core Python tests. core-tests runs where gate.json lists it
# (macOS and Linux); gate.json has no Windows entry for it.
"$legion_python" -I contracts/tools/contract_tests.py
"$legion_python" -I contracts/tools/check_budgets.py
"$legion_python" -I adapters/generate.py --check
if [[ "${RUNNER_OS:-}" != "Windows" ]]; then
  "$legion_python" -I -m unittest discover -s tests/core
fi

pnpm install --frozen-lockfile

if [[ "$regenerate_workflow" != "true" ]]; then
  regen_log="$(mktemp)"
  regen_patch="$(mktemp)"
  if ! bash scripts/ci/regenerate.sh > "$regen_log" 2>&1; then
    cat "$regen_log" >&2
    echo "Canonical regeneration failed; stopping CI." >&2
    exit 1
  fi
  cat "$regen_log"

  if [[ -n "$(git status --porcelain --untracked-files=all)" ]]; then
    if [[ -n "$(git status --porcelain -- engine/Cargo.lock)" ]]; then
      echo "Cargo.lock drift: canonical lock update is included in the patch below."
    fi
    git diff --binary --no-ext-diff HEAD -- > "$regen_patch"
    while IFS= read -r -d '' path; do
      git diff --no-index --binary --no-ext-diff -- /dev/null "$path" >> "$regen_patch" || [[ "$?" -eq 1 ]]
    done < <(git ls-files --others --exclude-standard -z)
    echo "BEGIN_RIGHT_GIT_CANONICAL_REGEN_PATCH"
    cat "$regen_patch"
    echo "END_RIGHT_GIT_CANONICAL_REGEN_PATCH"
    echo "Canonical regeneration produced tracked or untracked changes; apply the patch and rerun CI." >&2
    exit 1
  fi
fi

# Hosted runners own Cargo directly; local package scripts use the RightKit
# broker client, which is intentionally absent from hosted CI.

checks=(
  "check-canonical-names"
  "check-waivers"
  "check-authority-parity"
  "check-blueprint-config"
  "check-portability"
  "check-version-parity"
  "generate-schemas --check"
  "check-dependency-closure"
  "check-publication-surface"
  "check-skill-references"
  "check-skill-evals"
  "run-skill-evals"
  "check-retirements"
  "check-packed-import-closure"
  "check-distribution-contract"
  "check-release-obligations"
  "generate-codex-skill-sidecars --check"
  "generate-skill-catalog --check"
  "generate-host-projection --check"
  "refresh-local-skill-manifests --check"
  "generate-manifest --check"
  "generate-catalogs --check"
  "verify-plugin-parity --check --structural-only"
  "native-cli-inventory"
  "check-native-cli-surface --phase enforce"
)
for check in "${checks[@]}"; do
  read -r -a check_args <<< "$check"
  if cargo run -q --locked --manifest-path engine/Cargo.toml -p legion-dev -- "${check_args[@]}"; then
    continue
  fi
  exit 1
done

# The managed regenerate lane runs this gate on Linux to prove its pull
# request is consistent: derived-artifact checks above plus formatting. Full
# compile, test and installer validation stays on the Windows and macOS legs.
if [[ "${RUNNER_OS:-}" == "Linux" ]]; then
  exit 0
fi

# RUNNER_TEMP may have ACL-bearing ancestors. Provision short private IPC
# storage explicitly; native validation still rejects every nonempty ancestor
# ACL, symlink, foreign owner or unsafe mode. Keep artifacts in RUNNER_TEMP.
if [[ "${RUNNER_OS:-}" == "macOS" ]]; then
  legion_ci_ipc_storage="$(mktemp -d /private/tmp/li-ci.XXXXXXXX)"
  chmod 700 "$legion_ci_ipc_storage"
  export LEGION_CI_IPC_STORAGE="$legion_ci_ipc_storage"
fi

# Provision pinned Chrome assets through RightKit before native qualification.
RIGHTKIT_CHROME_FOR_TESTING_ROOT="${RUNNER_TEMP}/rightkit-chrome-for-testing"
export RIGHTKIT_CHROME_FOR_TESTING_ROOT
RIGHTKIT_CHROME_FOR_TESTING="$(pnpm exec rightkit-qa-chrome install)"
export RIGHTKIT_CHROME_FOR_TESTING
if [[ "${RUNNER_OS:-}" == "Windows" ]]; then
  RIGHTKIT_CHROME_HEADLESS_SHELL="$(pnpm exec rightkit-qa-chrome path --headless-shell)"
  export RIGHTKIT_CHROME_HEADLESS_SHELL
fi

# Lint gate (formerly the ci.yml lint job): every clippy and compiler warning
# fails the build. rustfmt drift is checked at the top.

# Every command records its own status before the installer delivery barrier.
workspace_failures=0
if [[ "${RIGHT_GIT_RUST_CHANGED:-true}" == "true" ]]; then
  if (cd engine && cargo clippy --workspace --all-targets --locked --keep-going -- -D warnings); then
    :
  else
    workspace_status=$?
    workspace_failures=$((workspace_failures + 1))
    printf '::error::Workspace clippy failed (exit %s).\n' "$workspace_status" >&2
  fi
  if (cd engine && cargo check --workspace --all-targets --locked); then
    :
  else
    workspace_status=$?
    workspace_failures=$((workspace_failures + 1))
    printf '::error::Workspace check failed (exit %s).\n' "$workspace_status" >&2
  fi
  if (cd engine && cargo test --locked --no-fail-fast); then
    :
  else
    workspace_status=$?
    workspace_failures=$((workspace_failures + 1))
    printf '::error::Workspace tests failed (exit %s).\n' "$workspace_status" >&2
  fi
fi

ci_target_root="$(cargo metadata --locked --no-deps --format-version 1 --manifest-path engine/Cargo.toml | node -e 'let input=""; process.stdin.on("data", chunk => input += chunk); process.stdin.on("end", () => console.log(JSON.parse(input).target_directory.replace(/\\/g, "/")));')"
ci_binary_root="${ci_target_root}${CARGO_BUILD_TARGET:+/${CARGO_BUILD_TARGET}}/debug"

# Assemble the exact CI candidate and smoke the installed native CLI.
export CARGO_INCREMENTAL=1
(cd engine && cargo build --locked --bins)
ci_xtask="${ci_binary_root}/xtask"
if [[ "${RUNNER_OS:-}" == "Windows" ]]; then
  ci_xtask="${ci_xtask}.exe"
fi
test -f "$ci_xtask"
"$ci_xtask" assemble-native-release --profile debug --bin-dir "$ci_binary_root" --out "${RUNNER_TEMP}/legion-install" --force
"$ci_xtask" native-installed-smoke "${RUNNER_TEMP}/legion-install"

# Capsule preflight, bounded Ember audit and the A/A behavior benchmark ran the assembled CLI
# through LEGION_PROVIDER_REGISTRY, a dev switch that was deleted with every debug-only path
# (Adrian: debug assertions gone). They return only when they run against a real installed home
# as end-to-end cases (Orthic-Labs/legion#118).

if (( workspace_failures != 0 )); then
  printf 'CI checks failed: %s workspace command(s); stopping.\n' \
    "$workspace_failures" >&2
  exit 1
fi
