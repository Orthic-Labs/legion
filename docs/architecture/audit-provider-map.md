# Audit provider migration map

**Audit recovery.** The [Go audit manual](../../skill-library/library/engineering/audit/references/manual.md) describes the ordinary command. See the [coverage ledger](../plans/2026-12-14-audit-recovery/COVERAGE-LEDGER.md) & [measured results](../plans/2026-12-14-audit-recovery/RECOVERY-EVIDENCE.md) for rows K–R & the audit portion of Y. The original targets below remain the comparison criteria.

**Proposed destinations · 12 December 2026 · [Legion #175](https://github.com/Orthic-Labs/legion/issues/175)**

[Audit design](audit-design.md) · [System architecture](legion-system.md)

The [coverage floor](audit-coverage.md) governs every destination below. Preserve existing default visibility, on-demand access & evidence quality. A change of owner cannot remove a check.

This map assigns each of the 100 IDs in [providers.json](../../src/registry/providers.json) at `84225098` once. A registration proves neither execution nor redundancy. The [alias table](../../src/registry/provider-aliases.json) & [runtime extension](../../src/registry/providers-runtime.json) are separate compatibility inputs. Trace their consumers before retirement. Counts below cover the primary registry only.

## Preserve each provider’s role

An implementation destination never changes the evidence required from a registered role. Diff both catalogs with `legion providers compare BEFORE.json AFTER.json`. Its output reports metadata differences only. Compare execution results separately on matched inputs before replacing any provider.

| Registered role | Count | Evidence required before retirement |
|---|---:|---|
| Deterministic | 52 | Map each rule, selector, exclusion & severity to executable evidence. A model review cannot replace this portion of a split row. |
| Candidate generator | 30 | Follow generated candidates into their registered consumers. A missing producer or unaccounted candidate leaves a gap even when the reviewer returns zero findings. |
| Adjudicator | 17 | Bind each decision to its required inputs. For chain adjudication verify the security model & hypotheses before accepting a negative result. |
| Variant analysis | 1 | Preserve separate follow-up on a confirmed finding, including related occurrences, excluded units & independent disposition. |

**Additional Go obligation** — Step N owns Go discovery & qualification. Track nested modules, workspaces, OS, architecture, tags, CGO, race support & skipped packages separately. Register new coverage only after real evidence. A root test invocation cannot prove that a nested module ran. This addition is outside the original 100.

## Destination key

| Destination | Proposed action |
|---|---|
| Keep | Preserve the registered role, its inputs, downstream consumers & default policy. |
| Import | Consume matching evidence from an existing tool. Preserve applicability, execution identity & omissions. |
| Review | Move the question to a relevant skill or independent reviewer. Preserve deterministic proof where required. |
| Delegate | Another owner performs the operation. Audit displays its evidence or a gap when required. |
| Optional | Keep existing maintenance diagnostics available at the same depth & frequency. Preserve mandatory project policy. |
| Split | Separate responsibilities first. Retain current behavior until each obligation has a verified destination. |

## What the line counts actually show

At the baseline, Rust under [native_providers](https://github.com/Orthic-Labs/legion/tree/84225098022368b1c45f10cf14c4f19f3aa035dd/engine/crates/legion-audit/src/native_providers/) totaled 85,430 lines. Folder names describe organization. They do not measure replaceable logic.

| Source group | Lines |
|---|---:|
| reasoning | 22,373 |
| code | 19,027 |
| legacy_checks + legacy | 18,209 |
| security | 12,364 |
| architecture | 10,675 |
| p11d_quality | 2,423 |
| mod.rs + availability.rs | 359 |

The legacy group is included in those 85,430 lines. Shared modules serve several IDs. Assigning their entire size to each provider would count them repeatedly. Measure unique retired files & surviving shared dependencies after each migration.

Baseline examples include [OSV & Gitleaks handling](https://github.com/Orthic-Labs/legion/blob/84225098022368b1c45f10cf14c4f19f3aa035dd/engine/crates/legion-audit/src/native_providers/security/producer.rs#L1109), [source & typed detekt](https://github.com/Orthic-Labs/legion/blob/84225098022368b1c45f10cf14c4f19f3aa035dd/engine/crates/legion-audit/src/native_providers/code/kotlin_detekt.rs) & [scanner result handling](https://github.com/Orthic-Labs/legion/blob/84225098022368b1c45f10cf14c4f19f3aa035dd/engine/crates/legion-audit/src/native_providers/security/scanner_tools.rs#L201). Reuse working integrations first.

## Repository facts & product contracts

| Current IDs | Destination | Evidence to preserve or compare |
|---|---|---|
| `architecture.core`, `architecture.structure`, `legacy.architecture.decomposition` | Keep | Reuse Blueprint when current, plus direct inventory. Preserve dependency boundaries, cycles & size triggers. Size alone cannot block. |
| `compatibility.core`, `docs.contract`, `requirements.traceability` | Split | Trace compatibility, documentation & requirements to changed behavior. Preserve named source, consumer & baseline. |
| `framework.backend`, `framework.data`, `framework.nginx`, `framework.frontend` | Split | Load relevant backend, data, Nginx or frontend questions. Keep deterministic findings until the replacement addresses each rule. |
| `governance.policy`, `governance.capability-ownership` | Keep | Keep policy enforcement. Capability ownership stays advisory where its registry flag is optional. |
| `imported.sarif` | Keep | Validate SARIF identity & scope once. A list of diagnostics alone cannot establish coverage. |
| `legacy.core.repo` | Keep | One frozen repository inventory for every reader. Preserve untracked inputs when local scope requires them. |
| `legacy.accessibility.internal-suite`, `legacy.framework.major-suite`, `legacy.data.internal-suite`, `legacy.infrastructure.internal-suite` | Split | Map accessibility, framework, data & infrastructure rules individually. Route runtime evidence to QA. Retain unique checks until mapped. |
| `legacy.tauri.capabilities`, `legacy.tauri.contract-mirror` | Keep | Preserve Tauri capability & contract comparison against product-specific source. A general linter cannot establish this. |
| `test-quality.core` | Split | Inspect public behavior, independent expected values & misleading tests. Import actual test outcomes separately. |

## Language & platform evidence

| Current IDs | Destination | Evidence to preserve or compare |
|---|---|---|
| `code.dotnet` | Import | Use owner-supplied .NET diagnostics. Distinguish project, target framework & configuration. |
| `code.javascript`, `code.javascript.native` | Split | Reuse existing JS lint & type reports. Reconcile native & other paths per workspace, configuration & ignored files before merging. |
| `code.jvm` | Import | Use JVM project reports with exact module, classpath & generated-source coverage. |
| `code.kotlin.detekt-source` | Import | Keep source-only detekt evidence independent of build availability. |
| `code.kotlin.detekt-typed` | Import | Require matching classpath, generated sources & variant evidence for typed detekt. No source-only fallback. |
| `code.android.lint` | Import | Read Android lint results by module & variant. Excluded targets remain explicit. |
| `code.long-tail` | Split | List supported file types from actual selectors. Record uncovered languages instead of inferring analysis from file discovery. |
| `code.mobile`, `code.apple.targets`, `legacy.apple.platform` | Split | Keep target enumeration separate from mobile & Apple findings. Reuse platform diagnostics for each target actually examined. |
| `code.python` | Import | Import Python lint & type evidence from project tools, retaining environments, packages & exclusions. |
| `code.rust`, `code.rust.targets` | Split | Inventory Rust targets separately. Reuse existing lint evidence such as Clippy from authorized runs. Keep feature & target differences. |

## Quality, runtime & lifecycle

| Current IDs | Destination | Evidence to preserve or compare |
|---|---|---|
| `legacy.quality.build`, `legacy.quality.test` | Delegate | Gate supplies matching build & test results. Static review never implies they ran. |
| `legacy.quality.dead-code`, `legacy.quality.duplication` | Import | Use existing dead-code & duplication results. Recheck generated code, dynamic entry points & false matches. |
| `legacy.quality.debt-markers`, `legacy.stack.node-outdated`, `legacy.stack.rust-outdated` | Optional | Move debt markers & outdated package notices to maintenance reports. Preserve explicit project requirements & separate vulnerability checks. |
| `legacy.quality.lint`, `legacy.quality.swift-lint`, `legacy.quality.types` | Import | Reuse lint, SwiftLint & type reports. Distinguish no diagnostics from no examined inputs. |
| `legacy.quality.negative-space`, `legacy.quality.tool-coverage` | Keep | Compare tool coverage against inventory, including excluded packages, ignored paths & missing expected tests. |
| `legacy.quality.rust-unused-deps` | Import | Use existing Cargo dependency-usage evidence. Retain target-specific exceptions. |
| `legacy.react.hooks-config` | Split | Import React lint diagnostics. Separately check whether relevant hook rules apply to changed files. |
| `legacy.runtime.app`, `legacy.visual.core` | Delegate | QA owns actual runtime & visual observations. Preserve artifact, platform & scenario identity. Static review cannot satisfy them. |

## Specialist review prompts

| Current IDs | Destination | Evidence to preserve or compare |
|---|---|---|
| `reasoning.doc-drift`, `reasoning.architecture`, `reasoning.correctness`, `reasoning.schema` | Review | Ask separate questions about documented intent, architecture, correctness & schemas. Preserve each required answer. |
| `reasoning.ai-slop`, `reasoning.naming`, `reasoning.dead-file`, `reasoning.minimize` | Review | Use standards, naming, reachability & simplification questions selectively. Suppress taste-only observations. |
| `reasoning.security`, `reasoning.data-safety`, `reasoning.resilience` | Review | Challenge trust boundaries, data integrity & recovery against concrete product requirements. Escalate material consequences. |
| `reasoning.performance`, `reasoning.a11y`, `reasoning.platform-parity` | Review | Examine performance, accessibility & platform parity. Require matching measurements or runtime evidence for empirical claims. |
| `reasoning.release-readiness` | Split | Keep the independent release-readiness lens in Audit. Gate owns execution evidence & release qualification. |
| `legacy.security.adjudication`, `legacy.security.variant-analysis`, `security.chain-adjudication` | Review | Preserve separate triggers, independent review & required upstream evidence as detailed above. |

## Existing scanners, policy & coverage

| Current IDs | Destination | Evidence to preserve or compare |
|---|---|---|
| `container.iac`, `legacy.security.docker` | Split | Use admitted container & infrastructure reports. Compare image, build file & infrastructure scope before consolidating. |
| `dependency.osv`, `legacy.security.node-dependencies`, `legacy.security.python-dependencies`, `legacy.security.rust-advisories` | Split | Compare OSV & ecosystem reports by lockfile, package, advisory source & database date. Merge repeated findings only after matching affected versions. |
| `legacy.security.binary-pins`, `legacy.security.dependency-pinning`, `legacy.security.vendored-dependencies` | Keep | Retain binary pin, dependency pin & vendored component accounting. Advisory results cannot answer these policy questions. |
| `legacy.security.github-actions-lint`, `security.scanner-zizmor` | Import | Compare existing workflow diagnostics with zizmor by rule & workflow. Preserve syntax checks with independent coverage. |
| `legacy.security.js-licenses`, `legacy.security.rust-policy`, `supply-chain.license-sbom-provenance` | Split | Separate license, dependency policy, SBOM & provenance evidence. Reuse owner reports. An inventory is insufficient proof of policy compliance. |
| `legacy.security.rust-unsafe` | Import | Consume existing Rust unsafe-code observations with target scope. Presence alone does not establish a material defect. |
| `legacy.security.sast`, `security.opengrep`, `structural.ast-grep` | Split | Compare SAST, OpenGrep & ast-grep rule by rule. Preserve unique structural checks. Do not deploy another scanner by default. |
| `legacy.security.secrets`, `secrets.current-history` | Split | Use matching Gitleaks evidence. Explicitly account for current tree, history depth, suppressions & redaction. |
| `security.credentials`, `security.insecure-defaults`, `security.misuse-resistance`, `security.agentic-ci`, `security.agent-skill-mcp` | Split | Keep project-specific credential handling, defaults, misuse prevention, automation & agent permission requirements. Combine existing diagnostics with independent review. |
| `security.scanner-squawk`, `security.scanner-sqlfluff` | Import | Consume Squawk & SQLFluff results independently. Preserve migration semantics, dialect & configuration. |
| `security.scanner-shellcheck` | Import | Pilot ShellCheck. Reconcile selected paths, attempted batches, parse status & actual observations. |
| `security.suppression-changes` | Keep | Compare suppression changes with trusted baseline. Explain new exclusions before resolving affected units. |
| `security.surface-model`, `security.attack-path-synthesis` | Review | Use existing scope facts to assess relationships between findings. Keep supporting evidence per claim. No standalone graph service. |

## Per-provider retirement record

Record the original ID, actual consumers, prior selectors, evidence kinds, old & new covered units, known losses, successor, rollback path & links to real comparisons. Count a retirement only after resolving mismatches, migrating consumers & recording any required [retirement entry](../provenance/retirements.md).

Begin with [ShellCheck](audit-design.md#first-migration-slice), then typed versus source-only Kotlin evidence, then a contested semantic finding. These exercise tool output, non-interchangeable coverage & independent judgment respectively.
