# Audit coverage ledger

This ledger tracks the [recovery plan](AUDIT-RECOVERY-PLAN.md) & [provider map](../../architecture/audit-provider-map.md). [Recovery evidence](RECOVERY-EVIDENCE.md) records the comparison runs, limitations & rollback. The original 14 & 18 December inventory remains in Git at `1413f3b9`.

## Reading the results

The Legion column reports a clean checkout at freeze time. `C` means CHECKED, `G` means GAP & `NA` means no matching input or trigger. Parentheses count raw findings, including deliberate test cases. They do not establish a defect. Scanner results come from `facts.json` before any reviewer input. `report.md` carries later decisions, challenges & the final per-run coverage.

| Repository | Commit | Run | Frozen / judged | C / NA / G |
|---|---|---|---:|---:|
| Legion | `2f51983ae654` | `20261220T133710Z-b5a84551` | 3541 / 3535 | 52 / 7 / 50 |

Each run has 109 unique check IDs. The primary registry supplies 100. The other nine cover three gate stages, two Go analyzers & four historical source checks. The 31 historical labels below include aliases & reviewer questions. Counting them as additional executed checks would inflate coverage.

**Evidence.** The last column covers three clean checkouts. `Ran` means at least one produced a complete result. `Imported` means the gate supplied matching evidence. `Reviewed` records an accepted answer for at least one unit. `Control only` identifies an isolated executable example. `Evidence gap` & `Decision required` describe implemented paths awaiting input. No behavior was retired by design. Private app results stay with their owners.

**How to inspect a row.** Look up the ID under `checks` in `facts.json`. Follow `evidence` for the output, `tools` for executable, version, arguments, exit & inputs, or `gate` for stored results. A gap records the reason & next action. Lens assignments are in `review.json` with the accepted answers in `reviews/<lens>/`. Independent observations live in `decisions/` & group dispositions in `challenges/`. Raw evidence stays local.

## Primary registry

The historical columns preserve the August inventory, destination & recovery step. Step 4 has 38 rows. “Ext” means an August extension.

| Check | Kind | August | Destination | Step | Successor | Legion | Evidence |
| --- | --- | --- | --- | ---: | --- | ---: | --- |
| `architecture.core` | script | yes | Keep | 4 | Go import graph & cycles | C | Ran |
| `architecture.structure` | script | no | Keep | 4 | Go module & ownership inventory | C | Ran |
| `code.dotnet` | script | yes | Import | 4 | Gate target frameworks | G | Evidence gap |
| `code.javascript` | script | yes | Split | 4 | Go JS/TS source rules | C (96) | Ran |
| `code.javascript.native` | script | no | Split | 1 | Biome & Oxlint file accounting | G (1108) | Ran |
| `code.jvm` | script | yes | Import | 4 | Gate classpath & generated files | G (1) | Evidence gap |
| `code.kotlin.detekt-source` | script | no | Import | 4 | Detekt source SARIF | G | Ran |
| `code.kotlin.detekt-typed` | script | no | Import | 4 | Typed Detekt, gate classpath & generated files | G | Evidence gap |
| `code.android.lint` | script | no | Import | 4 | Gate Android variants | G | Evidence gap |
| `code.long-tail` | script | yes | Split | 4 | Go language rules | C | Ran |
| `code.mobile` | script | yes | Split | 4 | Go mobile source rules | C | Ran |
| `code.apple.targets` | script | no | Split | 4 | Gate destinations & tests | G | Evidence gap |
| `code.python` | script | yes | Import | 1 | Ruff & gate phase evidence | G | Evidence gap |
| `code.rust` | script | yes | Split | 4 | Go Rust source rules | NA | Ran |
| `code.rust.targets` | script | no | Split | 4 | Gate triples, features & target results | G | Evidence gap |
| `compatibility.core` | script | yes | Split | 4 | Gate producer, consumer & baseline | G | Evidence gap |
| `container.iac` | script | yes | Split | 4 | trivy | G | Control only |
| `dependency.osv` | script | yes | Split | 4 | osv-scanner | C (144) | Ran |
| `docs.contract` | script | yes | Split | 1 | Frozen citations, gate claim pairs & independent decisions | G (2) | Decision required |
| `framework.backend` | script | yes | Split | 4 | Go backend inventory | C | Ran |
| `framework.data` | script | yes | Split | 4 | Go data inventory | C | Ran |
| `framework.nginx` | script | no | Split | 4 | Go bounded includes & directives | G (7) | Control only |
| `framework.frontend` | script | yes | Split | 4 | Go frontend inventory | C | Ran |
| `governance.policy` | script | yes | Keep | 1 | Gate policy authority & expiry | G | Evidence gap |
| `governance.capability-ownership` | script | no | Keep | 1 | Gate declaration & observed owner | G | Evidence gap |
| `imported.sarif` | script | yes | Keep | 1 | Gate producer, exit & source digests | G | Evidence gap |
| `legacy.accessibility.internal-suite` | script | yes | Split | 1 | Go candidates & source-bound decisions | G | Decision required |
| `legacy.apple.platform` | tool check | yes | Split | 2 | Go Apple platform inventory | C (2) | Ran |
| `legacy.architecture.decomposition` | tool check | yes | Keep | 2 | Go source size checks | C (147) | Ran |
| `legacy.core.repo` | tool check | yes | Keep | 2 | Go checkout status | C | Ran |
| `legacy.framework.major-suite` | script | yes | Split | 1 | Go candidates & source-bound decisions | G | Ran |
| `legacy.data.internal-suite` | script | no | Split | 1 | Go candidates & source-bound decisions | G | Decision required |
| `legacy.infrastructure.internal-suite` | script | no | Split | 1 | Go candidates & source-bound decisions | G | Decision required |
| `legacy.quality.build` | tool check | yes | Delegate | 2 | Gate stored build | C | Imported |
| `legacy.quality.test` | tool check | no | Delegate | 2 | Gate stored tests | C | Imported |
| `legacy.quality.dead-code` | tool check | yes | Import | 2 | knip | C (207) | Ran |
| `legacy.quality.debt-markers` | tool check | yes | Optional | 2 | Go debt markers | C (29) | Ran |
| `legacy.quality.duplication` | tool check | yes | Import | 2 | jscpd | C (2059) | Ran |
| `legacy.quality.lint` | tool check | yes | Import | 2 | Gate preflight or isolated linters | C | Imported |
| `legacy.quality.negative-space` | tool check | yes | Keep | 2 | Go empty-source checks | C | Ran |
| `legacy.quality.rust-unused-deps` | tool check | yes | Import | 2 | cargo-machete | C (16) | Ran |
| `legacy.quality.swift-lint` | tool check | yes | Import | 2 | swiftlint | C | Ran |
| `legacy.quality.tool-coverage` | tool check | yes | Keep | 2 | Go manifest coverage | C | Ran |
| `legacy.quality.types` | tool check | yes | Import | 2 | mypy & tsc | G (20) | Ran |
| `legacy.react.hooks-config` | tool check | yes | Split | 2 | Go hooks config, effects & keys | C | Ran |
| `legacy.runtime.app` | tool check | yes | Delegate | 3 | Installed RightKit QA v4 via gate | G | Evidence gap |
| `reasoning.doc-drift` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.architecture` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.correctness` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.ai-slop` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.naming` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.dead-file` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.schema` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.security` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.minimize` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.performance` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.a11y` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.data-safety` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.resilience` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.platform-parity` | reviewer | no | Review | 1 | Host lens & independent challenge | G | Reviewed |
| `reasoning.release-readiness` | reviewer | no | Split | 1 | Host lens & independent challenge | G | Reviewed |
| `legacy.security.adjudication` | reviewer | yes | Review | 1 | Source-bound independent decisions | G | Decision required |
| `legacy.security.binary-pins` | tool check | yes | Keep | 2 | Go source rules | C (1) | Ran |
| `legacy.security.dependency-pinning` | tool check | yes | Keep | 2 | Go source rules | C | Ran |
| `legacy.security.docker` | tool check | yes | Split | 2 | Hadolint | NA | Control only |
| `legacy.security.github-actions-lint` | tool check | yes | Import | 2 | actionlint | C (5) | Ran |
| `legacy.security.js-licenses` | tool check | yes | Split | 2 | license-checker | G (1) | Ran |
| `legacy.security.node-dependencies` | tool check | yes | Split | 2 | npm & pnpm | G (16) | Ran |
| `legacy.security.python-dependencies` | tool check | yes | Split | 2 | pip-audit & uv | NA | Ran |
| `legacy.security.rust-advisories` | tool check | yes | Split | 2 | cargo-audit | C (2) | Ran |
| `legacy.security.rust-policy` | tool check | yes | Split | 2 | cargo-deny | G | Ran |
| `legacy.security.rust-unsafe` | tool check | yes | Import | 2 | Gate cargo-geiger report | G | Evidence gap |
| `legacy.security.sast` | tool check | yes | Split | 2 | semgrep | G | Ran |
| `legacy.security.secrets` | tool check | yes | Split | 2 | gitleaks | C (6) | Ran |
| `legacy.security.variant-analysis` | reviewer | yes | Review | 1 | Follow-up after confirmation | NA | No trigger |
| `legacy.security.vendored-dependencies` | tool check | yes | Keep | 2 | Go source rules | C (1) | Ran |
| `legacy.stack.node-outdated` | tool check | yes | Optional | 2 | npm & pnpm | C (11) | Ran |
| `legacy.stack.rust-outdated` | tool check | yes | Optional | 2 | cargo-outdated | G | Ran |
| `legacy.tauri.capabilities` | tool check | yes | Keep | 2 | Go Tauri permissions | C (6) | Ran |
| `legacy.tauri.contract-mirror` | tool check | yes | Keep | 2 | Go Tauri call & command matching | C (6) | Ran |
| `legacy.visual.core` | script | yes | Delegate | 3 | Go PNG comparison with supplied spec | G | Visual control |
| `requirements.traceability` | script | yes | Split | 4 | Go document, code & test references | NA | Control only |
| `secrets.current-history` | script | yes | Split | 4 | gitleaks | C (94) | Ran |
| `security.opengrep` | script | yes | Split | 4 | opengrep | G | Ran |
| `security.credentials` | script | Ext | Split | 4 | Go source rules | C (3) | Ran |
| `security.insecure-defaults` | script | Ext | Split | 4 | Go source rules | C | Ran |
| `security.misuse-resistance` | script | no | Split | 4 | Go source rules | C (7) | Ran |
| `security.agentic-ci` | script | no | Split | 4 | Go source rules | C (1) | Ran |
| `security.agent-skill-mcp` | script | no | Split | 4 | Go source rules | C (6) | Ran |
| `structural.ast-grep` | script | yes | Split | 4 | ast-grep | C (50) | Ran |
| `supply-chain.license-sbom-provenance` | script | yes | Split | 4 | Go license, SBOM & provenance inventory | G | Evidence gap |
| `test-quality.core` | script | yes | Split | 4 | Go test subjects & assertion checks | C (233) | Ran |
| `security.scanner-squawk` | script | no | Import | 4 | squawk | C (100) | Ran |
| `security.scanner-sqlfluff` | script | no | Import | 4 | sqlfluff | C (2) | Ran |
| `security.scanner-shellcheck` | script | no | Import | 1 | shellcheck | C (13) | Ran |
| `security.scanner-zizmor` | script | no | Import | 4 | zizmor | C (7) | Ran |
| `security.suppression-changes` | script | no | Keep | 4 | Go source rules | C (16) | Ran |
| `security.surface-model` | script | no | Review | 4 | Frozen source & control inventory | C | Ran |
| `security.attack-path-synthesis` | script | no | Review | 4 | Control co-occurrences for review | C | Ran |
| `security.chain-adjudication` | script | no | Review | 4 | Separate independent relationship decision | G | Decision required |

## Nine supplemental checks

| Check | Successor | Legion | Evidence |
| --- | --- | ---: | --- |
| `gate.preflight` | Stored Class A result | C | Imported |
| `gate.build` | Stored workspace steps | C | Imported |
| `gate.tests` | Stored test outcome | C | Imported |
| `go.staticcheck` | staticcheck | C (90) | Ran |
| `go.govulncheck` | govulncheck | G | Ran |
| `native.family-suite` | Gate language phases per source & target | G | Evidence gap |
| `generic.source-accounting` | Go per-file source family inventory | C | Ran |
| `code.c-family` | Gate compilation database & five phases | NA | Evidence gap |
| `code.php-ruby` | Gate five phases per language | NA | No trigger |

## Earlier labels

The 31 labels comprise five aliases, four independent source rows, the Go mapping & 21 security topics. The remaining two of the 23 security questions share primary IDs `security.credentials` & `security.insecure-defaults`. A single accepted host answer included all 23 topic keys with nonempty notes. A topic can be inapplicable with a reason. The notes do not certify a scanner or a whole repository.

| Label | Destination | Step | Evidence |
|---|---|---:|---|
| `accessibility.internal-suite` | `legacy.accessibility.internal-suite` | 1 | Decision required |
| `code.c-family` | Supplemental check above | 4 | Evidence gap |
| `code.go` | Gate build, vet & tests plus `go.staticcheck` & `go.govulncheck` | 2 | See supplemental rows |
| `code.php-ruby` | Supplemental check above | 4 | No trigger |
| `data.internal-suite` | `legacy.data.internal-suite` | 1 | Decision required |
| `framework.major-suite` | `legacy.framework.major-suite` | 1 | Ran |
| `generic.source-accounting` | Supplemental check above | 4 | Ran |
| `infrastructure.internal-suite` | `legacy.infrastructure.internal-suite` | 1 | Decision required |
| `native.family-suite` | Supplemental check above | 4 | Evidence gap |
| `security.abuse-observability` | `reasoning.security` | 1 | Topic reviewed |
| `security.ai-excessive-agency` | `reasoning.security` | 1 | Topic reviewed |
| `security.ai-integrity` | `reasoning.security` | 1 | Topic reviewed |
| `security.ai-output-handling` | `reasoning.security` | 1 | Topic reviewed |
| `security.ai-prompt-injection` | `reasoning.security` | 1 | Topic reviewed |
| `security.authentication-session` | `reasoning.security` | 1 | Topic reviewed |
| `security.authorization-tenant` | `reasoning.security` | 1 | Topic reviewed |
| `security.browser-http` | `reasoning.security` | 1 | Topic reviewed |
| `security.business-logic` | `reasoning.security` | 1 | Topic reviewed |
| `security.cicd-automation` | `reasoning.security` | 1 | Topic reviewed |
| `security.crypto-data-privacy` | `reasoning.security` | 1 | Topic reviewed |
| `security.embedded-iot` | `reasoning.security` | 1 | Topic reviewed |
| `security.ics-ot` | `reasoning.security` | 1 | Topic reviewed |
| `security.injection` | `reasoning.security` | 1 | Topic reviewed |
| `security.mobile` | `reasoning.security` | 1 | Topic reviewed |
| `security.native-workspace` | `reasoning.security` | 1 | Topic reviewed |
| `security.output-handling` | `reasoning.security` | 1 | Topic reviewed |
| `security.repository-footprint` | `reasoning.security` | 1 | Topic reviewed |
| `security.request-boundaries` | `reasoning.security` | 1 | Topic reviewed |
| `security.smart-contract` | `reasoning.security` | 1 | Topic reviewed |
| `security.supply-developer` | `reasoning.security` | 1 | Topic reviewed |
| `visual.core` | `legacy.visual.core` | 3 | Visual control |

## Inventory decisions, step 1 [plan A18-2]

Made on the branch `feat/audit-recovery`. "Reached" means a symbol-level walk from the `audit.` calls in `internal/legioncli` (non-test files) found a path to it. Retirement rows are in `docs/provenance/retirements.d/AR1.md`.

| Piece | Decision | Why |
|---|---|---|
| `lg-audit-run` | retired | `legion audit` calls the same `audit.RunShellCheck` on its own frozen list |
| `lg-audit-shell` | retired | offline counts over a supplied digest; claims no coverage |
| `lg-audit-compare` | retired | second-observation parity for ShellCheck; no caller |
| `lg-audit-js-evidence` | retired | verified a recorded report; `legion audit` runs Biome and Oxlint itself when their assets are given |
| `lg-audit-python-evidence` | retired | verified recorded Ruff, mypy and compile output; `legion audit` runs Ruff itself |
| `lg-audit-kotlin` | retired | counted inventory entries; `kotlin_selector.go` stays for step 4 |
| `lg-audit-scope` | retired | classified supplied `git ls-tree` output and declared Go variants; the frozen list is now made by `legion audit` |
| `lg-receipt-check` | retired | checked one signed receipt; ordinary audits write none, `legion verify` reads old ones |
| `lg-compare-providers` | folded into `legion providers compare` | catalog diff, unrelated to a verdict; same code and exit codes |
| `AnalyzeArchitecture`, `AnalyzeCompatibility`, `AnalyzeDocs`, `AnalyzeTestQuality` | retired | reported `pass` for rows nothing produces |
| `PlanRustObligations` and the Rust target matrix types | retired | needs a declared target matrix Legion never reads; Rust compile results come from the gate |
| `QualifyTool` in `wf_tool_identity.go` | wired | records tool version, command and exit status in `facts.json` (A14-8) |
| `ValidateReasoningAnchors` | wired (tightened, A18-4) | the quote check of every ingested finding |
| `legacy_node_outdated.go`, `legacy_node_observed.go`, `legacy_python_requirements.go`, `legacy_python_observed.go`, `legacy_rust_outdated.go` | kept as readers of old signed runs | reached by `ReconstructVerdict` for `legion verify`; the checks themselves are step 2 rows of the tool table |
| `dotnet_sdk.go`, `go_*.go`, `gomodules.go` (except `GoVariant`), `tree.go`, `workspace_inputs.go`, `js_package*.go`, `kotlin_scope.go`, `python_{compile,manifest,mypy,record,snapshot,tree,wheel}.go`, `shell_{evidence,gaps,ledger,observation,path_compare,paths,selection,candidates}.go`, `reasoning_challenge.go`, `review_{gather,host,stream}.go`, dead chunks of `lens_plan.go` | retired | only the retired programs or tests called them |
| `GoVariant` (`gomodules.go`) | kept | `VerifyProviderSettlements` reads old signed Go settlements with it |
