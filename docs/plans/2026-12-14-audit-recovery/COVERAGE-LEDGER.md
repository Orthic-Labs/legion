# Audit coverage ledger

Companion to [AUDIT-RECOVERY-PLAN.md](AUDIT-RECOVERY-PLAN.md). Built once, on 14 December 2026, from `src/registry/providers.json`, the list of checks the Go program can run (`internal/audit/scope_languages.go`), the destinations in [audit-provider-map.md](../../architecture/audit-provider-map.md) and one real run of `legion audit . --out <folder>` on Legion itself at commit `fbcf7fe`. From here it is edited by hand: a row changes state only when a real run on a real repository shows the evidence.

The provider map owns the destination of each check. This file tracks only whether the check works yet.

**State values.** `open`: not yet shown working. `runs`: the check ran on a real repository and its result was read. `reviewed`: a reviewer lens covered it in a real report. `imported`: the result came from the gate or from QA and was shown. `gap by design`: the audit reports it as a gap on purpose, with the reason and the command. Each row in this state needs the owner's approval by name [added by the second session, 14 December; audit plan A14-3].

## The 100 checks in the registry

| Check | Kind | Go code today | Destination | In the August version | Run on Legion, 14 Dec | Step | State |
|---|---|---|---|---|---|---|---|
| `architecture.core` | script | no | Keep | yes | no Go code runs it | 4 | open |
| `architecture.structure` | script | no | Keep | no | no Go code runs it | 4 | open |
| `code.dotnet` | script | no | Import | yes | no Go code runs it | 4 | open |
| `code.javascript` | script | no | Split | yes | no Go code runs it | 4 | open |
| `code.javascript.native` | script | yes | Split | no | incomplete: biome-asset-unavailable | 1 | open |
| `code.jvm` | script | no | Import | yes | no Go code runs it | 4 | open |
| `code.kotlin.detekt-source` | script | no | Import | no | no Go code runs it | 4 | open |
| `code.kotlin.detekt-typed` | script | no | Import | no | no Go code runs it | 4 | open |
| `code.android.lint` | script | no | Import | no | no Go code runs it | 4 | open |
| `code.long-tail` | script | no | Split | yes | no Go code runs it | 4 | open |
| `code.mobile` | script | no | Split | yes | no Go code runs it | 4 | open |
| `code.apple.targets` | script | no | Split | no | no Go code runs it | 4 | open |
| `code.python` | script | yes | Import | yes | incomplete: python-provider-coverage-unverified | 1 | open |
| `code.rust` | script | no | Split | yes | no Go code runs it | 4 | open |
| `code.rust.targets` | script | no | Split | no | not selected for Legion | 4 | open |
| `compatibility.core` | script | no | Split | yes | no Go code runs it | 4 | open |
| `container.iac` | script | no | Split | yes | no Go code runs it | 4 | open |
| `dependency.osv` | script | no | Split | yes | no Go code runs it | 4 | open |
| `docs.contract` | script | yes | Split | yes | incomplete: docs-claim-authority-unverified | 1 | open |
| `framework.backend` | script | no | Split | yes | no Go code runs it | 4 | open |
| `framework.data` | script | no | Split | yes | no Go code runs it | 4 | open |
| `framework.nginx` | script | no | Split | no | no Go code runs it | 4 | open |
| `framework.frontend` | script | no | Split | yes | no Go code runs it | 4 | open |
| `governance.policy` | script | yes | Keep | yes | incomplete: policy-denominator-zero | 1 | open |
| `governance.capability-ownership` | script | yes | Keep | no | incomplete: ownership-scan-declaration-missing | 1 | open |
| `imported.sarif` | script | yes | Keep | yes | incomplete: imported-sarif-execution-unverified | 1 | open |
| `legacy.accessibility.internal-suite` | script | yes | Split | yes | complete | 1 | open |
| `legacy.apple.platform` | tool check | no | Split | yes | no Go code runs it | 2 | open |
| `legacy.architecture.decomposition` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.core.repo` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.framework.major-suite` | script | yes | Split | yes | incomplete: framework-no-family-detected | 1 | open |
| `legacy.data.internal-suite` | script | yes | Split | no | complete | 1 | open |
| `legacy.infrastructure.internal-suite` | script | yes | Split | no | complete | 1 | open |
| `legacy.quality.build` | tool check | no | Delegate | yes | no Go code runs it | 2 | open |
| `legacy.quality.test` | tool check | no | Delegate | no | no Go code runs it | 2 | open |
| `legacy.quality.dead-code` | tool check | no | Import | yes | no Go code runs it | 2 | open |
| `legacy.quality.debt-markers` | tool check | no | Optional | yes | no Go code runs it | 2 | open |
| `legacy.quality.duplication` | tool check | no | Import | yes | no Go code runs it | 2 | open |
| `legacy.quality.lint` | tool check | no | Import | yes | no Go code runs it | 2 | open |
| `legacy.quality.negative-space` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.quality.rust-unused-deps` | tool check | no | Import | yes | not selected for Legion | 2 | open |
| `legacy.quality.swift-lint` | tool check | no | Import | yes | no Go code runs it | 2 | open |
| `legacy.quality.tool-coverage` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.quality.types` | tool check | no | Import | yes | no Go code runs it | 2 | open |
| `legacy.react.hooks-config` | tool check | no | Split | yes | no Go code runs it | 2 | open |
| `legacy.runtime.app` | tool check | no | Delegate | yes | not selected for Legion | 3 | open |
| `reasoning.doc-drift` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.architecture` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.correctness` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.ai-slop` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.naming` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.dead-file` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.schema` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.security` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.minimize` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.performance` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.a11y` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.data-safety` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.resilience` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.platform-parity` | reviewer | no | Review | no | waits for a reviewer | 1 | open |
| `reasoning.release-readiness` | reviewer | no | Split | no | waits for a reviewer | 1 | open |
| `legacy.security.adjudication` | reviewer | no | Review | yes | waits for a reviewer | 1 | open |
| `legacy.security.binary-pins` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.security.dependency-pinning` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.security.docker` | tool check | no | Split | yes | not selected for Legion | 2 | open |
| `legacy.security.github-actions-lint` | tool check | no | Import | yes | no Go code runs it | 2 | open |
| `legacy.security.js-licenses` | tool check | no | Split | yes | no Go code runs it | 2 | open |
| `legacy.security.node-dependencies` | tool check | no | Split | yes | no Go code runs it | 2 | open |
| `legacy.security.python-dependencies` | tool check | no | Split | yes | not selected for Legion | 2 | open |
| `legacy.security.rust-advisories` | tool check | no | Split | yes | not selected for Legion | 2 | open |
| `legacy.security.rust-policy` | tool check | no | Split | yes | not selected for Legion | 2 | open |
| `legacy.security.rust-unsafe` | tool check | no | Import | yes | not selected for Legion | 2 | open |
| `legacy.security.sast` | tool check | no | Split | yes | no Go code runs it | 2 | open |
| `legacy.security.secrets` | tool check | no | Split | yes | no Go code runs it | 2 | open |
| `legacy.security.variant-analysis` | reviewer | no | Review | yes | not selected for Legion | 1 | open |
| `legacy.security.vendored-dependencies` | tool check | no | Keep | yes | no Go code runs it | 2 | open |
| `legacy.stack.node-outdated` | tool check | no | Optional | yes | no Go code runs it | 2 | open |
| `legacy.stack.rust-outdated` | tool check | no | Optional | yes | not selected for Legion | 2 | open |
| `legacy.tauri.capabilities` | tool check | no | Keep | yes | not selected for Legion | 2 | open |
| `legacy.tauri.contract-mirror` | tool check | no | Keep | yes | not selected for Legion | 2 | open |
| `legacy.visual.core` | script | yes | Delegate | yes | incomplete: unavailable | 3 | open |
| `requirements.traceability` | script | no | Split | yes | no Go code runs it | 4 | open |
| `secrets.current-history` | script | no | Split | yes | no Go code runs it | 4 | open |
| `security.opengrep` | script | no | Split | yes | no Go code runs it | 4 | open |
| `security.credentials` | script | no | Split | as an extension | no Go code runs it | 4 | open |
| `security.insecure-defaults` | script | no | Split | as an extension | no Go code runs it | 4 | open |
| `security.misuse-resistance` | script | no | Split | no | no Go code runs it | 4 | open |
| `security.agentic-ci` | script | no | Split | no | no Go code runs it | 4 | open |
| `security.agent-skill-mcp` | script | no | Split | no | no Go code runs it | 4 | open |
| `structural.ast-grep` | script | no | Split | yes | no Go code runs it | 4 | open |
| `supply-chain.license-sbom-provenance` | script | no | Split | yes | no Go code runs it | 4 | open |
| `test-quality.core` | script | no | Split | yes | no Go code runs it | 4 | open |
| `security.scanner-squawk` | script | no | Import | no | no Go code runs it | 4 | open |
| `security.scanner-sqlfluff` | script | no | Import | no | no Go code runs it | 4 | open |
| `security.scanner-shellcheck` | script | yes | Import | no | incomplete: shellcheck-input-rejected | 1 | open |
| `security.scanner-zizmor` | script | no | Import | no | no Go code runs it | 4 | open |
| `security.suppression-changes` | script | no | Keep | no | no Go code runs it | 4 | open |
| `security.surface-model` | script | no | Review | no | no Go code runs it | 4 | open |
| `security.attack-path-synthesis` | script | no | Review | no | no Go code runs it | 4 | open |
| `security.chain-adjudication` | script | no | Review | no | no Go code runs it | 4 | open |

## The 29 labels from earlier versions that have no row of their own today

| Label | Group | Where it goes | Step | State |
|---|---|---|---|---|
| `accessibility.internal-suite` | runtime extension | follows `legacy.accessibility.internal-suite` | 1 | open |
| `code.c-family` | base providers | no row today; add one or mark it retired with a reason | 4 | open |
| `code.go` | base providers | Go checks in the tool table (`go vet`, staticcheck, govulncheck) | 2 | open |
| `code.php-ruby` | base providers | no row today; add one or mark it retired with a reason | 4 | open |
| `data.internal-suite` | runtime extension | follows `legacy.data.internal-suite` | 1 | open |
| `framework.major-suite` | runtime extension | follows `legacy.framework.major-suite` | 1 | open |
| `generic.source-accounting` | runtime extension | no row today; add one or mark it retired with a reason | 4 | open |
| `infrastructure.internal-suite` | runtime extension | follows `legacy.infrastructure.internal-suite` | 1 | open |
| `native.family-suite` | runtime extension | no row today; add one or mark it retired with a reason | 4 | open |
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
| `security.high-consequence` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.injection` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.mobile` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.native-workspace` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.output-handling` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.repository-footprint` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.request-boundaries` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `security.supply-developer` | security lens registry | already listed in `src/registry/security-lenses.json`; shown used when the security reviewer cites it | 1 | open |
| `visual.core` | runtime extension | follows `legacy.visual.core` | 3 | open |
