# Legion migration to Go

**Audit recovery.** The [Go audit manual](../../skill-library/library/engineering/audit/references/manual.md) describes the ordinary command. See the [coverage ledger](../plans/2026-12-14-audit-recovery/COVERAGE-LEDGER.md) & [measured results](../plans/2026-12-14-audit-recovery/RECOVERY-EVIDENCE.md) for rows K–R & the audit portion of Y. The original targets below remain the comparison criteria.

**Execution plan · 12 December 2026 · [#175](https://github.com/Orthic-Labs/legion/issues/175) · [#176](https://github.com/Orthic-Labs/legion/issues/176)**

**Historical order of work — amended.** Bring the complete skill library back under Legion development and finish the Go port here. The proposed final skill transfer to Membrane is superseded; Legion retains the skill library, CLI/plugin, roles and doctrine. See the [canonical product ownership boundary](../LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary). Retain port parity and rollback evidence; Rust projects remain first-class Audit targets.

**During the port** — Edit shared skills in `skill-library/library/` with package metadata & tools in `skill-library/`. Keep commands in `skills/` & their implementations in this checkout. Pulse's former source is frozen. Keep the released lock, installed copies & projections intact. A source move grants no release permission.

This decision replaces the earlier conditional Go recommendation, permanent Python hooks & Savant executor assignment. Use the [system boundaries](legion-system.md), [coverage floor](audit-coverage.md), [provider map](audit-provider-map.md) & [handoff discipline](dispatch/README.md) where consistent. Reconcile frozen contracts including C09 before changing their enforcement. Existing approval & release rules continue to apply.

## A–Z implementation sequence

Letters identify outcomes. Dependencies determine order. Keep independent work moving while an outcome awaits evidence.

| ID | Work | Depends on | Acceptance evidence |
|---|---|---|---|
| A | Consolidate Mac main, pending issues & local plans in one history | — | Remote & local SHAs, clean ancestry, tracking links |
| B | Inventory every binary, script, hook, crate, generated projection, consumer & release job | A | Each existing surface has an owner, successor or justified retirement |
| C | Freeze baseline CLI, hook & report behavior on real inputs | B per surface | Inputs, exit status, stdout, stderr, files, user-visible behavior & failure cases |
| D | Resolve catalog drift, Dispatch alias, Wake policy, Oracle duplication & missing dependencies | A | Ten commands resolve, five aliases work or name the missing dependency |
| E | Define Go layout, supported versions, CLI compatibility & reversible switch | B | One module for owned executables unless isolation is demonstrated. Explicit old/new invocation map |
| F | Port foundational paths, identity, state & configuration | C, E | Read compatible history, refuse unsupported schema without mutation, preserve rollback |
| G | Port hooks, Guard, session isolation, retry & stop logic | F | Denial, timeout, cancellation & platform behavior match. Optional hooks degrade visibly |
| H | Port developer CLI, manifest validation, adapters & generation | C, E | Same validated projections, lock, counts & dependency closure across hosts |
| I | Restore shared skills to Legion now, then verify consumers as H lands | A for transfer, D & H for verification | Account for every file, pending edits & manifest hash. Same pinned skill in terminal & persistent job, isolated memory, no implicit grant |
| J | Deliver portable Dispatch with explicit prepare-only & execute modes | D | Missing executor, stale base, conflicting writes & manual delivery exercised |
| K | Implement Go audit inventory, immutable input binding & comparison reader | C, E | Real incomplete case remains UNKNOWN. Every expected obligation has a disposition |
| L | Prove ShellCheck, source-only versus typed Kotlin, then disputed semantic findings | K | Matching & incomplete evidence, no duplicate execution, no false pass |
| M | Map every deterministic rule & candidate generator to a retained tool, adapter or Go check | K | Preserve selectors, coverage, exclusions, advisory findings & provenance per rule |
| N | Add Go module, workspace, package, target, build-tag & race coverage | K | Nested RustRight module accounted for. Unsupported variants remain visible |
| O | Preserve Python, JS/TS, Node, React, Rust, Tauri & IPC behavior | M per family | Historical defects, fixes & cross-language regressions compared on equivalent inputs |
| P | Preserve SQL, native, mobile, shell, automation, infrastructure & runtime evidence | M per family | Platform-specific results, variants, actual QA & explicit gaps |
| Q | Port all 17 reasoning contracts, independent chain assessment & follow-up | C, K | Trigger evidence, exact packet coverage, blind review, capability, receipts & challenge survive |
| R | Unify finding & coverage vocabulary across review, PR review & Audit | K, Q | Confirmed material defect blocks. Required gap stays UNKNOWN. No orphan finding or silent supersession |
| S | Port remaining CLI, research, platform integrations & Apple helpers | C, E | Every retained command works on its intended host, including negative paths |
| T | Audit all shared skills, role cards & user-facing commands | B | Per-skill behavioral cases, trigger precision, missing context, pressure & recovery evidence |
| U | Compare against pstack, Matt Pocock's skills & Superpowers | C, T per skill | Matched task results, blind grading, regressions fixed & repeated before superiority claims |
| V | Consolidate RightKit boundaries & gate inputs | B, E | Shared mechanics stay shared. Review policy changes need no RightKit release |
| W | Replace Rust build, CI, packaging, installation & update paths with Go | G, H, S, V | No Rust build on a docs change. Verified distribution, migration & rollback on supported hosts |
| X | Compare old/new behavior & investigate every loss | L–U per affected surface | No useful check, severity, independence, availability or validated detection lost |
| Y | Retire replaced code, Cargo plumbing & unused dependencies incrementally | W, X per surface | No remaining consumer, old reports readable, ledger & reversible commits |
| Z1 | Independently verify complete Go port in Legion | A–Y complete | Zero Rust implementation or Cargo dependency. Installed Go commands, hooks, tooling, deterministic & model coverage, rollback & supported hosts verified |
| Z2 | Historical transfer to Membrane — **superseded; do not execute or prepare** | — | Legion retains skill ownership. Consumer parity and rollback still govern changes to the Legion package. |

## Historical final handoff (skill transfer superseded; preserve port evidence)

The destination-transfer instructions below are archival, not current implementation direction. Freeze source revisions & record per-file hashes, versions, permissions, dependencies, host bindings & consumer paths. Include Audit, Dispatch, review, aliases, agent-facing commands, prompts, skill-specific hooks, scripts, Go executables & source, provider adapters, schemas, fixtures, evals, packaging, installers & skill projections. Keep skill procedures out of role doctrine. Prana runs persistent jobs.

Verify destination against the frozen source before switching any reader. Exercise standalone & persistent jobs, including missing dependencies, cancellations & incomplete evidence. Switch each consumer once. Restore prior pins on failure. Retire the former source with a retirement ledger only after every consumer & recovery path passes. No permanent Legion runner, forwarding shim or second skill catalog.

## Scope & cutover

On 13 December 2026 the owner directed removal of all Rust before qualification. Commit `aa43a0ee` removed the final 376 Rust files. Compare against `f5fa8d9d` for those paths or `9ae64ac9` for all 409 original files. Use `git show <revision>:<path>` for source & regression inputs. A deletion does not certify Go parity, host cutover or Z1. This supersedes retirement sequencing for Rust. Preserve all coverage, rollback & destination checks for qualification.

Inventory begins at Legion `dcaa564c`. Tracked Rust includes 407 files under `engine/` & two in benchmark corpora. The workspace includes three command binaries, twelve crates & xtask. Treat archived Rust inputs as data. Store benchmark source as inert, clearly labelled test data when needed. Do not delete a regression example to satisfy an extension count.

Port behavior in small vertical slices. Reuse existing tools where they cover the same obligations. No wholesale transliteration. Existing Python is a reference or temporary comparison aid during migration. New durable application logic goes in Go. Thin host launchers may only forward arguments, standard streams & exit status. No hidden business logic in shell scripts.

Preserve existing command names & output formats while callers move. Bind comparisons to the same revision, target, policy & inputs. Never execute the same scanner twice to compare report readers. A new reader returning UNKNOWN where the old one proved coverage is a migration failure. Keep the prior path active. Remove a family only after comparable evidence, consumer migration, owner review & a tested rollback.

## Ten available worker slots

Codex integrates, owns the task board, assigns one writer per file & verifies evidence. Use Claude CLI with explicit Haiku for mechanical work & Sonnet for semantic boundaries. Use Pi with SubQ Savant 1.4 for independent architecture, adversarial review & coverage audits. Use Muse CLI Spark for matched mechanical trials. Preserve actual model identity per return. Unavailable routes are reported.

| Slot | First assignment | Model | Refill |
|---|---|---|---|
| 1 | Command & alias inventory | Haiku | Catalog, dependencies, command metadata |
| 2 | Native CLI & tooling inventory | Haiku | Port simple command families |
| 3 | Hook & Guard behavior inventory | Haiku | Hook adapters & failure cases |
| 4 | Skill evidence sample | Haiku | Remaining shared skills by domain |
| 5 | Matched sample on identical inputs to slot 4, read-only | Spark | Second matched task, then bounded mechanical edits |
| 6 | Go runtime & state compatibility | Sonnet | Guard & host semantics |
| 7 | Audit reader, language contracts & Go module discovery | Sonnet | Evidence reconciliation & cross-language checks |
| 8 | Independent review of architecture & migration risk | Savant | Adversarial review of completed slices |
| 9 | Independent provider & model-coverage accounting | Savant | Verified defects, omissions & counterexamples |
| 10 | Release consumers & dependency inventory | Haiku | Go packaging, rollback & documentation |

Ten is a ceiling. Count active external owners toward capacity. Refill when a worker returns. Never queue a dependent edit against guessed inputs. Hold each batch's base fixed, isolate return files, reject stale results & reuse the same owner for repairs. Skip any duplicate implementation already in flight.

## What “matches or beats” means

Use the same model, host, permissions, revision, tools & task budget when comparing skill systems. Pin the exact [pstack distribution](https://github.com/PickleBoxer/pstack), [Matt Pocock skills](https://github.com/mattpocock/skills) & [Superpowers](https://github.com/obra/superpowers) revision. Report ports separately from upstream. Do not install comparator plugins or copy their skill text without the applicable authority.

Include a real bug, a misleading test, a no-change case, an incomplete review, a multi-file implementation, a failed dependency, an interrupted job & conflicting instructions. Add held-out examples per skill domain. Score independently on task completion, correctness, unwarranted effects, missed defects, false blockers, scope discipline, retries, wall time & usage. Preserve raw evidence privately. Repeat variable cases. A missing run stays unmeasured.

Compare Spark versus Haiku separately using the same instructions, blind IDs & no shared writable path. Prefer the cheaper or faster executor only after correctness & scope discipline hold. Re-run any disputed result independently. Report ties, losses & unavailable cases. Never generalize from a single trial.

## Decision gates

Use today's work window for as many independently verified outcomes as possible. No elapsed time, issue closure, worker count or model vote proves completion. Keep source, verification, deployment & publication distinct. Class A, builds, installs, CI & publication follow live workspace rules. A plan never grants approval. Record the exact blocker, remaining owner & next evidence for each open outcome.
