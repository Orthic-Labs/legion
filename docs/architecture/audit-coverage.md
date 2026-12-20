# Audit migration coverage floor

**Audit recovery.** The [Go audit manual](../../skill-library/library/engineering/audit/references/manual.md) describes the ordinary command. See the [coverage ledger](../plans/2026-12-14-audit-recovery/COVERAGE-LEDGER.md) & [measured results](../plans/2026-12-14-audit-recovery/RECOVERY-EVIDENCE.md) for rows K–R & the audit portion of Y. The original targets below remain the comparison criteria.

**Proposed acceptance criteria · 12 December 2026 · [Legion #175](https://github.com/Orthic-Labs/legion/issues/175)**

[Audit design](audit-design.md) · [100-provider map](audit-provider-map.md)

**Retire an implementation only after its useful checks survive.** This applies to every existing stack. Prioritize the rows below. A smaller runner may change how evidence arrives. It must preserve what users can learn, including findings that never block release.

## What counts as coverage

Freeze the old plan before selecting replacements. Compare the same source, policy, profile, platform, dependency state & authorized inputs. Include optional diagnostics, default behavior, explicit full review, targeted modes, runtime evidence & checks outside the primary registry. Preserve the difference between a feature users can request & one that runs by default.

| Layer | Compare old & new | Stop retirement if |
|---|---|---|
| Deterministic | Rule, selector, actual paths examined, exclusions, configuration, target, version, evidence quality, finding & failure status | An input or rule disappears, a check weakens, an exclusion widens, or a missing tool becomes clean |
| LLM | Lens, trigger, required inputs, context fidelity, assignment, isolation, review depth, verification, omissions & confirmed defects | A required question, packet part, counterexample check or independently validated finding disappears |
| Integration | Cross-language caller, contract, failure path, platform behavior & product consequence | Both sides pass separately while a known integration defect escapes |
| Operational | Evidence owner, default availability, authorization, cost, time, freshness & report visibility | A previously usable check becomes unreachable, silently optional or dependent on unavailable evidence |

A migrated result can be honestly UNKNOWN while still failing parity. Keep the old path available when the replacement loses previously established coverage. If neither path covers an applicable requirement, record a pre-existing gap. Close it before claiming support. Reclassifying useful checks as optional, sampled, delegated or advisory cannot satisfy parity by itself.

## Stack matrix

These are required comparison questions & proposed additions. They describe neither installed tools nor completed audits. Use matching existing evidence from authorized runs. Never trigger builds, tests, installations or paid model calls just to fill a row.

| Surface | Deterministic evidence to retain or add | LLM review & regression examples |
|---|---|---|
| Python | Source compilation, Ruff, mypy, pytest, wheel contents, environment, dependencies & package roots | Async cancellation, resource leaks, exception behavior, packaging omissions |
| TypeScript & JavaScript | Every workspace, TS project references, type checks, ESLint, JS/TS variants, generated declarations, actual file inclusion | Runtime validation at typed boundaries, promise errors, wrong exports |
| Node.js & pnpm | Package exports, ESM/CJS resolution, lockfiles, scripts, dependency policy, server tests | Unhandled rejections, stream shutdown, partial writes, queue retries & process lifecycle |
| React, Vite, Tailwind & CSS | Hooks configuration, frontend lint, browser assertions, accessibility & layout evidence | Stale closures, effect cleanup, loading/error states, keyboard focus & visual regressions |
| Rust | Workspace members, target triples, features, metadata, compiler diagnostics, Clippy, tests, advisories & unsafe-code policy | Ownership across tasks, cancellation, lock lifetime, error propagation & platform differences |
| Tauri | Compare frontend calls, Rust command registration, argument/result shapes, events, permissions, capability files & installed desktop observations | Trace one user action across TypeScript → IPC → Rust → UI, including denial, cancellation & shutdown |
| Go | **Add dedicated coverage.** Discover nested modules & workspaces. Reconcile packages, build tags, OS/architecture, formatting, vet, static analysis, tests, race evidence where supported & dependency checks | Goroutine lifetime, context propagation, channel closure, subprocess cleanup & concurrent state |
| SQLite, PostgreSQL, Drizzle & SQL | Schema and migration ordering, constraints, query checks, backup/restore & compatibility evidence | Interrupted migration, partial writes, retry safety, data loss & old-client compatibility |
| Swift, Apple platforms, Kotlin & Android | Swift packages, Xcode targets, entitlements, Gradle variants, Android manifests, source & typed detekt, Android lint | Lifecycle, main-thread work, platform callbacks, permission denial & bridge parity |
| C, C++, C# & native bridges | Where present, compare ABI, generated bindings, platform targets & native diagnostics including Windows helpers | Buffer ownership, lifetime across callbacks, error translation & platform-specific cleanup |
| Express, Hono & Cloudflare Workers | Route schemas, environment bindings, D1, KV, R2, deployments & service tests | Retry behavior, tenant boundaries, stale reads, state consistency & partial failure |
| Shell, PowerShell, workflows, Docker & release scripts | Interpreter-specific diagnostics, workflow policy, configuration, packaging targets & signed artifact evidence | Quoting, path handling, failed subprocesses, rollback & cross-platform behavior |

Every row also inherits repository-wide checks for secrets, dependency & supply-chain policy, suppressions, licensing, dead code, duplication, accessibility where applicable, tests, documentation, requirements & change attribution. Keep every distinct trigger from the [provider map](audit-provider-map.md). The stack list sets priorities, never exclusions.

## Preserve model work explicitly

The former [host interface](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/reasoning/mod.rs#L84) defined 17 reasoning providers. An invocation may split into several packets. Conditional providers need trigger evidence. Counts of model calls do not establish coverage.

| Group | Obligations |
|---|---|
| Ten standard lenses | `doc-drift`, `architecture`, `correctness`, `ai-slop`, `naming`, `dead-file`, `schema`, `security`, `minimize`, `performance` |
| Five [conditional lenses](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/reasoning/triggers.rs) | `a11y`, `data-safety`, `resilience`, `platform-parity`, `release-readiness` |
| Two additional reasoning providers | `legacy.security.adjudication`, `legacy.security.variant-analysis` |
| Separate independent input | [Chain adjudication](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/security/pipeline.rs) needs independent assessment when applicable. Keep it distinct from the 17. |

Preserve [per-lens requirements](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/reasoning/lens_plan.rs), including raw excerpts where needed, model capability, candidate routing, follow-up, skeptical verification & fresh review of high or critical findings. Preserve host subagent ingestion & authorized direct-model execution where supported. A timeout, missing part, rejected receipt or unavailable trigger input cannot count as a completed review. Never let a model certify a deterministic check or let a scanner answer a semantic question.

## Acceptance before removal

1. Inventory old obligations by repository, profile, platform, check or lens, unit & evidence kind. Include every supported variant. Store a reference to the old plan & original observations.
2. Select real historical defects, corresponding fixes, clean cases & incomplete runs. Include at least one cross-boundary case per relevant integration. Freeze expected outcomes from source & observed behavior before showing either reviewer the comparison.
3. Reconcile deterministic units exactly. For model changes, use fresh independent sessions on equivalent blind inputs. Repeat variable cases, report per-case misses & false positives, and have an independent reviewer resolve disagreements against primary evidence. A tie on aggregate scores cannot offset a lost defect.
4. Preserve **every validated defect class & required obligation**. Resolve false positives with counterevidence. Require zero lost confirmed regression cases, zero unjustified skips & zero false clean verdicts. Record uncertainty instead of inferring future recall from finite examples.
5. Document each successor, supporting evidence, report location & rollback. Keep the old implementation whenever evidence is insufficient. A deliberate removal of useful coverage is a separate product decision outside this migration.

## Baseline evidence

Legion `40289fd5`, Blueprint `xxh128:5a12ca7cfac27710cdf00814a0e79b45`. The [registry](../../src/registry/providers.json) declares 52 deterministic roles, 30 candidate generators, 17 adjudicators & one variant analyst. These roles overlap the runner classification. The 17 reasoning providers are included in the 100.

At the baseline, Go had some [test discovery](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/legacy_checks/resolver.rs#L388) & dependency handling. No dedicated Go analyzer appeared in the primary registry. Include nested `qualification-gate/src/go.mod` in RustRight as a required discovery case. The generic [coverage registry](../../src/registry/coverage/coverage-registry.json) marks language qualification unproven. Separate language packs such as [Rust](../../src/registry/coverage/language.rust.json) also record limitations on cross-file & runtime evidence. Verify actual results before claiming parity.

Workspace scope came from tracked paths & selected manifests. Pulse & CodeRight expose mobile projects, RightKit includes Windows helpers, native bridges & Worker configuration, SellRight includes PostgreSQL & Drizzle, and RightSites includes Cloudflare bindings. Presence establishes scope to investigate. It cannot prove deployment, current usage or successful execution.
