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

## What `legion audit <folder>` does with a check, step 1

Written on the branch `feat/audit-recovery`; nothing here has run on a real repository yet, so no row changes state. The fixtures under `internal/legioncli/testdata/audit/` are not a proof.

| Kind of check | Result in `facts.json` |
|---|---|
| The 12 checks Go can run (`audit_native.go`) | `CHECKED` only when the result is complete and holds no gap, no degradation and no unadjudicated candidate; otherwise `GAP` with the executor's own gap codes. Output is in `checks/<id>.json`; ShellCheck and Ruff also write `tools/` with command, exit status and raw output |
| Every other applicable check with no executor | `GAP` with `provider-execution-unavailable:<id>`; no command closes it yet |
| The 17 reviewer lenses | `GAP` until `legion audit units`, `ingest` and `report` cover every file of the lens; a lens that adjudicates scanner candidates, or holds no readable file, is `GAP` with `reasoning-lens-unplannable` |
| A check with an empty denominator, or a lens whose trigger did not fire | `NA` with the reason |
| `legacy.quality.build`, `legacy.quality.test`, and the rows `gate.preflight`, `gate.build`, `gate.tests` | read from the gate's stored result for the audited commit; `GAP` with the gate command when the result is missing, stale (another tree), the tree is dirty or the folder has no commit; `NA` without a `.gate.toml`; a stored failure stands as a failure |

Finding while wiring: `CompileNativePlan` froze provider slots without `version`, `denominatorKind`, `runner` and `sourceSides`, so `ParseShellPlan` rejected every plan and `security.scanner-shellcheck` could only end `shellcheck-input-rejected`. The slots now carry them, and ShellCheck ran in a real run of the fixture. A second defect hid behind it: `NativePlan.DenominatorPaths` never passed the frozen denominator digest, so it failed for every check; no reviewer lens got a file and every scanner finding was dropped. Both are fixed. In an ordinary run a readable ShellCheck report that covers its frozen files is `CHECKED` and its findings go to `facts.json`; the signed route still asks for a second report to compare with.

## The tool table, step 2 [plan A14-2, A18-6, D1]

`internal/audit/tooltable.go` holds one table: check, tool, fixed read-only argument list given the frozen files, how the output is read, install hint. `legion audit tools` prints it with what is on PATH. Written on `feat/audit-recovery-2`; no row has run on a real repository, so the last column of the ledger is untouched.

| Rule | Behaviour |
|---|---|
| Missing tool | `GAP` `<tool>-tool-unavailable` with the install command; a tool found inside the audited folder is refused |
| Tool fails, wrong exit status, unreadable or inconsistent output | `GAP` (`<tool>-exit-N`, `<tool>-output-unreadable`, `<tool>-timeout`); an exit status that disagrees with the findings printed is unreadable |
| `CHECKED` | the tool ran and its output was read; `facts.json` records version, argv (`<N files>` for the file list), exit status and the output file under `tools/` |
| Findings | recorded in `facts.json`; a finding outside the frozen file list is dropped; high and critical block, medium and low are listed |
| Linters | `ruff` and `biome` run only without a gate; with a `.gate.toml` the lint row is the gate's stored preflight |
| Held | `semgrep` (no pinned local rule set) and the Rust unsafe counter (compiles the crate) are `GAP tool-held-by-design`, with no command |
| No input | a check whose tool has nothing to read here (for example `pip-audit` with no requirements file) is `GAP tool-table-has-no-input` with the reason |
| Rust tools | the rows read `cargo-audit`, `cargo-deny`, `cargo-machete` and `cargo-outdated`; `legacy.security.rust-unsafe` is held for `cargo-geiger` |
| Go analyzers | `go.staticcheck` and `go.govulncheck` are table rows with no registry check; `NA` without a `go.mod` |
| Not in the table | `eslint` and the Rust linter (they load project code or compile), `yarn audit` (lockfile not read), and every `fs` or `grep` row (`legacy.apple.platform`, `architecture.decomposition`, `core.repo`, `debt-markers`, `negative-space`, `tool-coverage`, `binary-pins`, `dependency-pinning`, `vendored-dependencies`, `react.hooks-config`, `tauri.*`): `GAP no-go-code-yet`, step 4. These July checks are not restored |

Bench detectors (`bench/manifest.json`): secrets, deps_cve, dead_code, duplication and types are wired. Each has a Go test that runs the table against the planted case and the negative control with a fake tool on PATH replaying `internal/audit/testdata/tools/<detector>/<id>.out`. Those recordings are written by hand in each tool's documented output shape, not captured from a real run, so the tests prove the reader and the row logic, not the tool's recall: knip does not report unreachable code, so a real knip will not find AU20-005. `drift` is not wired: no scanner reads a README against a constant, and a reviewer lens may not certify a scanner case (A18-5).

## The 100 checks in the registry

| Check | Kind | Go code | Callable by | `legion audit` runs it (Legion, 14 Dec) | Proved on a real repository | Destination | In the August version | Step | State |
|---|---|---|---|---|---|---|---|---|---|
| `architecture.core` | script | no: `AnalyzeArchitecture` retired (AR1) | nothing | no | no | Keep | yes | 4 | open |
| `architecture.structure` | script | no | nothing | no | no | Keep | no | 4 | open |
| `code.dotnet` | script | no: `dotnet_sdk.go` retired (AR1) | nothing | no | no | Import | yes | 4 | open |
| `code.javascript` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.javascript.native` | script | yes | `legion audit` | yes: incomplete: biome-asset-unavailable | no | Split | no | 1 | open |
| `code.jvm` | script | no | nothing | no | no | Import | yes | 4 | open |
| `code.kotlin.detekt-source` | script | partial: `kotlin_selector.go` chooses targets; nothing runs detekt | nothing | no | no | Import | no | 4 | open |
| `code.kotlin.detekt-typed` | script | partial: `kotlin_selector.go` chooses targets; nothing runs detekt | nothing | no | no | Import | no | 4 | open |
| `code.android.lint` | script | no | nothing | no | no | Import | no | 4 | open |
| `code.long-tail` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.mobile` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.apple.targets` | script | no | nothing | no | no | Split | no | 4 | open |
| `code.python` | script | yes | `legion audit` | yes: incomplete: python-provider-coverage-unverified | no | Import | yes | 1 | open |
| `code.rust` | script | no | nothing | no | no | Split | yes | 4 | open |
| `code.rust.targets` | script | no: `PlanRustObligations` retired (AR1) | nothing | no: not selected for Legion | no | Split | no | 4 | open |
| `compatibility.core` | script | no: `AnalyzeCompatibility` retired (AR1) | nothing | no | no | Split | yes | 4 | open |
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
| `legacy.quality.build` | tool check | imported from the gate (`gate.build`) | `legion audit` | yes: from the stored gate result; GAP with the gate command when missing | no | Delegate | yes | 2 | open |
| `legacy.quality.test` | tool check | imported from the gate (`gate.tests`) | `legion audit` | yes: from the stored gate result; GAP with the gate command when missing | no | Delegate | no | 2 | open |
| `legacy.quality.dead-code` | tool check | tool table: knip (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
| `legacy.quality.debt-markers` | tool check | no | nothing | no | no | Optional | yes | 2 | open |
| `legacy.quality.duplication` | tool check | tool table: jscpd (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
| `legacy.quality.lint` | tool check | tool table: ruff, biome (no gate); the gate preflight (gate repository) (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
| `legacy.quality.negative-space` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.quality.rust-unused-deps` | tool check | tool table: the Rust unused-dependency finder (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
| `legacy.quality.swift-lint` | tool check | tool table: swiftlint (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
| `legacy.quality.tool-coverage` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.quality.types` | tool check | tool table: tsc, mypy (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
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
| `legacy.security.docker` | tool check | tool table: hadolint (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.github-actions-lint` | tool check | tool table: actionlint (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Import | yes | 2 | open |
| `legacy.security.js-licenses` | tool check | tool table: license-checker (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.node-dependencies` | tool check | tool table: npm audit, pnpm audit (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.python-dependencies` | tool check | tool table: pip-audit (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.rust-advisories` | tool check | tool table: the Rust advisory scanner (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.rust-policy` | tool check | tool table: the Rust policy checker (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.rust-unsafe` | tool check | tool table names it, held: the unsafe counter compiles the crate | nothing | no: GAP `tool-held-by-design` | no | Import | yes | 2 | open |
| `legacy.security.sast` | tool check | tool table names it, held: semgrep needs a pinned local rule set | nothing | no: GAP `tool-held-by-design` | no | Split | yes | 2 | open |
| `legacy.security.secrets` | tool check | tool table: gitleaks (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Split | yes | 2 | open |
| `legacy.security.variant-analysis` | reviewer | lens registry and ingest (`reasoning_registry.go`, `reasoning_ingest.go`) | `legion audit ingest` | no: not selected for Legion | no | Review | yes | 1 | open |
| `legacy.security.vendored-dependencies` | tool check | no | nothing | no | no | Keep | yes | 2 | open |
| `legacy.stack.node-outdated` | tool check | tool table: npm outdated, pnpm outdated (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Optional | yes | 2 | open |
| `legacy.stack.rust-outdated` | tool check | tool table: the Rust outdated reporter (`tooltable.go`, `tooltable_read.go`) | `legion audit` | yes: CHECKED with version, argv, exit status and output path in `facts.json`; GAP with the install command when the tool is missing | no | Optional | yes | 2 | open |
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
| `test-quality.core` | script | no: `AnalyzeTestQuality` retired (AR1) | nothing | no | no | Split | yes | 4 | open |
| `security.scanner-squawk` | script | no | nothing | no | no | Import | no | 4 | open |
| `security.scanner-sqlfluff` | script | no | nothing | no | no | Import | no | 4 | open |
| `security.scanner-shellcheck` | script | yes | `legion audit` | yes: incomplete: shellcheck-input-rejected | no | Import | no | 1 | open |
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
