# Audit coverage ledger

Companion to [AUDIT-RECOVERY-PLAN.md](AUDIT-RECOVERY-PLAN.md). Built once, on 14 December 2026, from `src/registry/providers.json`, the list of checks the Go program can run (`internal/audit/scope_languages.go`), the destinations in [audit-provider-map.md](../../architecture/audit-provider-map.md) and one real run of `legion audit . --out <folder>` on Legion itself at commit `fbcf7fe`. From here it is edited by hand: a row changes state only when a real run on a real repository shows the evidence.

The provider map owns the destination of each check. This file tracks only whether the check works yet.

**Revised 18 December 2026.** The first version had one column, "Go code today", and read "no Go code runs it" for 60 checks. Readers took that to mean the code does not exist, and some of it does. Each check now records four separate facts, taken from the source at `849a264e` [plan A18-1]:

- **Go code:** `yes`, `no`, or the file that holds it. `unused` means the code exists and only its tests call it. `partial` means it covers part of the check.
- **Callable by:** the command that can run it today. `tests only` and `nothing` mean no command can.
- **`legion audit` runs it:** whether the ordinary audit dispatches it (`internal/legioncli/audit_native.go:309-369`), with the result of the run on Legion on 14 December.
- **Proved on a real repository:** a run on a real repository found what the check is for, or a planted defect. A clean run on Legion is not proof. No check has this yet.

Before any check is ported, its existing code is wired into `legion audit` or retired with a retirement row [plan A18-2].

**State values.** `open`: not yet shown working. `runs`: the check ran on a real repository and its result was read. `reviewed`: a reviewer lens covered it in a real report. `imported`: the result came from the gate or from QA and was shown. `gap by design`: the audit reports it as a gap on purpose, with the reason and the command. Each row in this state needs the owner's approval by name [added by the second session, 14 December; audit plan A14-3].

## The 100 checks in the registry

| Check | Kind | Go code | Callable by | `legion audit` runs it (Legion, 14 Dec) | Proved on a real repository | Destination | In the August version | Step | State |
|---|---|---|---|---|---|---|---|---|---|
| `architecture.core` | script | unused: `AnalyzeArchitecture` in `architecture.go` | tests only | no | no | Keep | yes | 4 | open |
| `architecture.structure` | script | no | nothing | no | no | Keep | no | 4 | open |
| `code.dotnet` | script | partial, unused: `dotnet_sdk.go` checks the SDK pin only | tests only | no | no | Import | yes | 4 | open |
| `code.javascript` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.javascript.native` | script | yes | `legion audit`, `lg-audit-js-evidence` | yes: incomplete: biome-asset-unavailable | no | Split | no | 1 | open |
| `code.jvm` | script | no | nothing | no | no | Import | yes | 4 | open |
| `code.kotlin.detekt-source` | script | partial: `kotlin_scope.go`, `kotlin_selector.go` choose targets; nothing runs detekt | `lg-audit-kotlin` | no | no | Import | no | 4 | open |
| `code.kotlin.detekt-typed` | script | partial: `kotlin_scope.go`, `kotlin_selector.go` choose targets; nothing runs detekt | `lg-audit-kotlin` | no | no | Import | no | 4 | open |
| `code.android.lint` | script | no | nothing | no | no | Import | no | 4 | open |
| `code.long-tail` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.mobile` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.apple.targets` | script | no | nothing | no | no | Split | no | 4 | open |
| `code.python` | script | yes | `legion audit`, `lg-audit-python-evidence` | yes: incomplete: python-provider-coverage-unverified | no | Import | yes | 1 | open |
| `code.rust` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.rust.targets` | script | unused: `PlanRustObligations` in `rust_targets.go` | tests only | no: not selected for Legion | no | Split | no | 4 | open |
| `compatibility.core` | script | unused: `AnalyzeCompatibility` in `architecture.go` | tests only | no | no | Split | yes | 4 | open |
| `container.iac` | script | no | nothing | no | no | Split | yes | 4 | open |
| `dependency.osv` | script | no | nothing | no | no | Split | yes | 4 | open |
| `docs.contract` | script | yes | `legion audit` | yes: incomplete: docs-claim-authority-unverified | no | Split | yes | 1 | open |
| `framework.backend` | script | no | nothing | no | no | Split | yes | 4 | open |
| `framework.data` | script | no | nothing | no | no | Split | yes | 4 | open |
| `framework.nginx` | script | no | nothing | no | no | Split | no | 4 | open |
| `framework.frontend` | script | no | nothing | no | no | Split | yes | 4 | open |
| `governance.policy` | script | yes | `legion audit` | yes: incomplete: policy-denominator-zero | no | Keep | yes | 1 | open |
| `governance.capability-ownership` | script | yes | `legion audit` | yes: incomplete: ownership-scan-declaration-missing | no | Keep | no | 1 | open |
| `imported.sarif` | script | yes | `legion audit` | yes: incomplete: imported-sarif-execution-unverified | no | Keep | yes | 1 | open |
| `legacy.accessibility.internal-suite` | script | yes | `legion audit` | yes: complete | no: ran on Legion with 0 findings | Split | yes | 1 | open |
| `legacy.apple.platform` | tool check | no | nothing | no | no | Split | yes | 2 | open |
| `legacy.architecture.decomposition` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.core.repo` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.framework.major-suite` | script | yes | `legion audit` | yes: incomplete: framework-no-family-detected | no | Split | yes | 1 | open |
| `legacy.data.internal-suite` | script | yes | `legion audit` | yes: complete | no: ran on Legion with 0 findings | Split | no | 1 | open |
| `legacy.infrastructure.internal-suite` | script | yes | `legion audit` | yes: complete | no: ran on Legion with 0 findings | Split | no | 1 | open |
| `legacy.quality.build` | tool check | no | nothing | no | no | Delegate | yes | 2 | open |
| `legacy.quality.test` | tool check | no | nothing | no | no | Delegate | no | 2 | open |
| `legacy.quality.dead-code` | tool check | no | nothing | no | no | Import | yes | 2 | open |
| `legacy.quality.debt-markers` | tool check | no | nothing | no | no | Optional | yes | 2 | open |
| `legacy.quality.duplication` | tool check | no | nothing | no | no | Import | yes | 2 | open |
| `legacy.quality.lint` | tool check | no | nothing | no | no | Import | yes | 2 | open |
| `legacy.quality.negative-space` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.quality.rust-unused-deps` | tool check | no | nothing | no: not selected for Legion | no | Import | yes | 2 | open |
| `legacy.quality.swift-lint` | tool check | no | nothing | no | no | Import | yes | 2 | open |
| `legacy.quality.tool-coverage` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.quality.types` | tool check | no | nothing | no | no | Import | yes | 2 | open |
| `legacy.react.hooks-config` | tool check | no | nothing | no | no | Split | yes | 2 | open |
| `legacy.runtime.app` | tool check | partial: `visual_runtime.go`, part of the visual code | tests only | no: not selected for Legion | no | Delegate | yes | 3 | open |
| `reasoning.doc-drift` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.architecture` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.correctness` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.ai-slop` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.naming` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.dead-file` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.schema` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.security` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.minimize` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.performance` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.a11y` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.data-safety` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.resilience` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.platform-parity` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | no | 1 | open |
| `reasoning.release-readiness` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Split | no | 1 | open |
| `legacy.security.adjudication` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: waits for a reviewer | no | Review | yes | 1 | open |
| `legacy.security.binary-pins` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.security.dependency-pinning` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.security.docker` | tool check | no | nothing | no: not selected for Legion | no | Split | yes | 2 | open |
| `legacy.security.github-actions-lint` | tool check | no | nothing | no | no | Import | yes | 2 | open |
| `legacy.security.js-licenses` | tool check | no | nothing | no | no | Split | yes | 2 | open |
| `legacy.security.node-dependencies` | tool check | no | nothing | no | no | Split | yes | 2 | open |
| `legacy.security.python-dependencies` | tool check | unused: `legacy_python_requirements.go` | tests only | no: not selected for Legion | no | Split | yes | 2 | open |
| `legacy.security.rust-advisories` | tool check | no | nothing | no: not selected for Legion | no | Split | yes | 2 | open |
| `legacy.security.rust-policy` | tool check | no | nothing | no: not selected for Legion | no | Split | yes | 2 | open |
| `legacy.security.rust-unsafe` | tool check | no | nothing | no: not selected for Legion | no | Import | yes | 2 | open |
| `legacy.security.sast` | tool check | no | nothing | no | no | Split | yes | 2 | open |
| `legacy.security.secrets` | tool check | no | nothing | no | no | Split | yes | 2 | open |
| `legacy.security.variant-analysis` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: not selected for Legion | no | Review | yes | 1 | open |
| `legacy.security.vendored-dependencies` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.stack.node-outdated` | tool check | unused: `legacy_node_outdated.go` reads `npm outdated` output; nothing runs npm | tests only | no | no | Optional | yes | 2 | open |
| `legacy.stack.rust-outdated` | tool check | unused: `legacy_rust_outdated.go` reads a cargo-outdated record; nothing runs it | tests only | no: not selected for Legion | no | Optional | yes | 2 | open |
| `legacy.tauri.capabilities` | tool check | no | nothing | no: not selected for Legion | no | Keep | yes | 2 | open |
| `legacy.tauri.contract-mirror` | tool check | no | nothing | no: not selected for Legion | no | Keep | yes | 2 | open |
| `legacy.visual.core` | script | yes | `legion audit` | yes: incomplete: unavailable | no | Delegate | yes | 3 | open |
| `requirements.traceability` | script | no | nothing | no | no | Split | yes | 4 | open |
| `secrets.current-history` | script | no | nothing | no | no | Split | yes | 4 | open |
| `security.opengrep` | script | no | nothing | no | no | Split | yes | 4 | open |
| `security.credentials` | script | no | nothing | no | no | Split | as an extension | 4 | open |
| `security.insecure-defaults` | script | no | nothing | no | no | Split | as an extension | 4 | open |
| `security.misuse-resistance` | script | no | nothing | no | no | Split | no | 4 | open |
| `security.agentic-ci` | script | no | nothing | no | no | Split | no | 4 | open |
| `security.agent-skill-mcp` | script | no | nothing | no | no | Split | no | 4 | open |
| `structural.ast-grep` | script | no | nothing | no | no | Split | yes | 4 | open |
| `supply-chain.license-sbom-provenance` | script | no | nothing | no | no | Split | yes | 4 | open |
| `test-quality.core` | script | unused: `AnalyzeTestQuality` in `architecture.go` | tests only | no | no | Split | yes | 4 | open |
| `security.scanner-squawk` | script | no | nothing | no | no | Import | no | 4 | open |
| `security.scanner-sqlfluff` | script | no | nothing | no | no | Import | no | 4 | open |
| `security.scanner-shellcheck` | script | yes | `legion audit`, `lg-audit-shell`, `lg-audit-run`, `lg-audit-compare` | yes: incomplete: shellcheck-input-rejected | no | Import | no | 1 | open |
| `security.scanner-zizmor` | script | no | nothing | no | no | Import | no | 4 | open |
| `security.suppression-changes` | script | no | nothing | no | no | Keep | no | 4 | open |
| `security.surface-model` | script | no | nothing | no | no | Review | no | 4 | open |
| `security.attack-path-synthesis` | script | no | nothing | no | no | Review | no | 4 | open |
| `security.chain-adjudication` | script | no | nothing | no | no | Review | no | 4 | open |

## The 31 labels from earlier versions that have no row of their own today

Revised 18 December [plan A18-10]: `security.high-consequence` is not in `src/registry/security-lenses.json` and was removed. The three lenses the registry has and this table lacked were added. The two runtime extensions are registered in `src/registry/providers-runtime.json`; they still need a row here.

| Label | Group | Where it goes | Step | State |
|---|---|---|---|---|
| `accessibility.internal-suite` | runtime extension | follows `legacy.accessibility.internal-suite` | 1 | open |
| `code.c-family` | base providers | no row today; add one or mark it retired with a reason | 4 | open |
| `code.go` | base providers | Go checks in the tool table (`go vet`, staticcheck, govulncheck) | 2 | open |
| `code.php-ruby` | base providers | no row today; add one or mark it retired with a reason | 4 | open |
| `data.internal-suite` | runtime extension | follows `legacy.data.internal-suite` | 1 | open |
| `framework.major-suite` | runtime extension | follows `legacy.framework.major-suite` | 1 | open |
| `generic.source-accounting` | runtime extension | registered in `src/registry/providers-runtime.json`; add its row here, or retire it with your approval by name | 4 | open |
| `infrastructure.internal-suite` | runtime extension | follows `legacy.infrastructure.internal-suite` | 1 | open |
| `native.family-suite` | runtime extension | registered in `src/registry/providers-runtime.json`; add its row here, or retire it with your approval by name | 4 | open |
| `security.abuse-observability` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.ai-excessive-agency` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.ai-integrity` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.ai-output-handling` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.ai-prompt-injection` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.authentication-session` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.authorization-tenant` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.browser-http` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.business-logic` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.cicd-automation` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.crypto-data-privacy` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.embedded-iot` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.ics-ot` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.injection` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.mobile` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.native-workspace` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.output-handling` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.repository-footprint` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.request-boundaries` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.smart-contract` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.supply-developer` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `visual.core` | runtime extension | follows `legacy.visual.core` | 3 | open |
