# Follow-up assignments

**Current direction** — Apply the [A–Z plan](../GO-MIGRATION.md) first. Paths assume the module root approved in step E. Rebind paths in the header if layout changes. B1 & B2 describe existing compatibility surfaces. Inventory those before assigning repairs. New runtime logic belongs in Go. No Rust runtime remains in the target. Skill assets stay in Legion `skill-library/` & `skills/` until Go parity, then move to Membrane as the last step (see [README](README.md#ownership--final-location)). The former Pulse skill source is frozen & read-only.

Codex owns sequencing. Use the [live header](README.md#before-any-worker-writes), the complete block below & **one** numbered assignment. Provide the relevant approved acceptance rows from [ACCEPTANCE.md](ACCEPTANCE.md). For discovery work, replace the request to edit with the specified read-only deliverable. Every path is relative to the named repository.

```text
You are the named executor for one assignment, with no inherited conversation.
Use the header's actual main revision, repository & permissions. Read current AGENTS
instructions & nested overlays. Confirm scoped status & input digests first.
Run pulse blueprint status, have the owner run pulse blueprint refresh if the indexed revision differs from live HEAD,
then pulse blueprint search using the subject. Record generation & revision.
If stale, disclose it & inspect source. Do not trust a worker summary as proof.
Read only named sources, approved handoff excerpts, owned files & relevant rules.
Write only exact OWN files. In read-only mode write nothing. Preserve existing edits.
No builds, tests, installs, generators, re-pins, credentials, model calls, pushes,
commits, worktrees, branches or subdelegation. Codex integrates & verifies.
If input changes, pause affected work. Never change policy to obtain a pass.
Return ID, attempt, HEAD, actual executor, finished work, remaining criteria,
blockers, evidence by path & symbol, read-only commands & next integration step.
```

### B1 · Codex discovery & alias projection

**Legion · legion:alchemist-specialist · after A1 source inspection.** Specialist reason: duplicate command discovery or a stale alias can silently select an unintended procedure.

- READ `.codex-plugin/plugin.json`, `skills/dispatch/SKILL.md`, `adapters/plugin/library.lock.json`, `src/registry/skills/index.json`, `engine/bins/legion-dev/src/generators/skill_catalog.rs`, `contracts/C10-naming-and-invocation.md`, `adapters/generate.py` & [Dispatch review](DISPATCH-REVIEW.md).
- OWN `bin/lg-install`, `tests/core/test_library.py`. No cache or generated edits.
- Trace existing plugin-only & standalone paths. Preserve standalone commands when no plugin is present. In plugin mode project missing library targets once, resolve aliases to names exposed by that host & reject missing or mismatched required targets. Do not infer plugin presence from a cached directory. Preserve unrelated user skills, hooks & uninstall ownership. If installer cannot establish mode authoritatively, return a specific contract change for Codex before editing.
- Leave the lock pinned. No re-pin before the final move.
- Report whether the old catalog is live. Any separate generator change requires a new, scoped assignment. Codex checks discovery for all ten entries, five targets, updated library, missing library & rollback on one installed host before broader rollout.

### B2 · Guard behavior when Python is missing

**Legion · legion:alchemist-specialist · after host contract is settled.** Specialist reason: launcher success can mask a missing mandatory control.

- READ `contracts/C04-hook-protocol.md`, `core/hooks/run.py`, `core/hooks/codex.json`, `hooks/hooks.json` & [system decision](../legion-system.md).
- OWN `core/hooks/lg-hook`, `core/hooks/lg-hook.cmd`, `tests/core/test_guard.py`.
- Establish host-specific meanings of deny, unavailable & successful completion before writing. Preserve the actual child exit code on each shell. Missing interpreter, malformed reply or timeout cannot authorize a mandatory effect. Keep optional context failures visible without disabling unrelated work. If a host requires changes outside OWN, return its exact gap. Never add a second policy engine.
- This is a temporary launcher repair. Plan step G replaces `core/hooks/run.py` with Go, so add no new policy logic & carry its cases into G.
- Codex verifies interpreter present/absent, child refusal, malformed output, timeout, allow & optional degradation separately for Windows & POSIX hosts. A launcher exit alone is insufficient.

### B3 · First-class Go coverage

**Legion · legion:alchemist-specialist · after A2 output contract is inspected.** Specialist reason: missing nested modules or build variants could yield a misleading clean report.

- READ `internal/audit/compare.go`, `src/registry/coverage/coverage-registry.json`, `engine/crates/legion-audit/src/native_providers/legacy_checks/resolver.rs`, `docs/architecture/audit-coverage.md`. Codex supplies authorized inventory excerpts for RustRight's nested `qualification-gate/src/go.mod`.
- OWN `internal/audit/go_evidence.go`, `internal/audit/go_evidence_test.go`.
- From frozen inventory & supplied reports, enumerate nested modules, workspace membership, package exclusions, target OS, architecture, build tags & relevant CGO settings. Separate package enumeration, formatting, vet, static checks, tests, race evidence where supported & dependency findings. No subprocess invocation or dependency downloads. Return explicit gaps when missing. Reuse A2 identity & evidence handling.
- Codex compares real package sets per variant. Include a nested module, excluded package, unsupported race target & stale input. Compare semantic findings for cancellation, goroutines, channels & process cleanup independently. No new registry activation in this assignment.

### B4 · Preserve all reasoning obligations

**Legion · legion:alchemist-specialist · after A2 output contract is inspected.** Specialist reason: returned packets can hide missing paths or missing independent judgments.

- READ `internal/audit/compare.go`, `src/registry/providers.json`, `engine/crates/legion-audit/src/native_providers/reasoning/mod.rs`, sibling `lens_plan.rs`, `triggers.rs`, `ingest.rs`, `engine/crates/legion-audit/src/native_providers/security/pipeline.rs` & [coverage floor](../audit-coverage.md).
- OWN `internal/audit/reasoning_evidence.go`, `internal/audit/reasoning_evidence_test.go`.
- Compare expected versus observed lens, trigger, packet part, path, evidence kind, model capability, independence, follow-up & required verification. Account for 17 reasoning definitions plus separate chain adjudication. Do not invoke a model. Preserve rejected, superseded & unavailable states. Keep raw excerpts private.
- Codex verifies that omitted packets, reused reviewer identity, unsupported trigger checks, unverifiable citations & partial coverage remain open. Preserve a valid independent blocker alongside unrelated gaps.

### B5 · Prana continuity & Membrane boundaries

**Pulse (skill source frozen) · read-only discovery only · after A3 source inspection.** Prana is the host runtime. Codex inspects this inline or uses a fresh read-only investigator. OWN none & no Pulse write at any stage. Skill-side findings use Legion `skill-library/`.

- READ `docs/prana/BINDING_DELTA.md`, `docs/architecture/unified-agent-architecture-handoff-prana.md`, `membrane/engine/crates/membrane-runtime/src/ledger/skill_documents.rs` (all in Pulse, read-only) & Legion `skill-library/README.md`. Use Blueprint search for agent instances, routines, grants & revocation. Return exact live symbols with evidence. Confirm additional reads with integration owner through a bounded follow-up.
- Map one PR-watch job from subscription to frozen review to advisory result, plus one terminal review consuming the same pinned method. Identify existing ownership for agent ID, memory scope, policy, generation, attempts, effect deduplication & cancellation.
- Return a proposed exact file list, current behavior, missing pieces & one integrated acceptance case. Codex assigns separate edits only against verified live paths. Prove that a new head invalidates the prior result, revocation blocks delivery, a retry cannot double-post & another agent cannot see private history. Use local readbacks without external publication.

### C1 · Expand deterministic coverage one family at a time

**Legion · repeatable dispatch · after A2 comparison is proven for that evidence shape.** Keep B3 & B4 independent. Never wait on an unavailable scanner to inventory another family's obligations.

1. Codex chooses one row of the [provider map](../audit-provider-map.md), reads its registry selectors, actual producer & consumers, then fills the family brief below. Use `legion:alchemist-specialist` when a mistaken mapping could certify unexamined input. Otherwise use `legion:alchemist`.
2. Start with typed versus source-only Kotlin, then prioritize real Python, TS/Node, Rust, React/Tauri & data-layer results. Include all remaining applicable groups. Retain existing providers until each successor passes. Keep old reports readable.
3. Use shared Go normalization. Compare behavior with [existing parity code](../../../tests/qualification/audit_parity.py). Do not create a file per tool by default. If several changes need one shared reader, the original owner makes them together.

```text
Selected IDs / original selectors / actual consumer =
Representative repository / exact revision / target variants =
READ exact producer, schema, plan, evidence & compatibility paths =
OWN exact non-overlapping reader & test paths, or none for analysis =
Specialist reason when applicable =
Implement one conversion to the accepted evidence contract.
Retain omissions, version, rule, provenance, scope, trigger & diagnostics.
Expected old units / known incidents / corrected and incomplete cases =
Owner verifies same input, equivalent results, no second scanner run.
Return unresolved differences & rollback. Never remove the original.
```

### C2 · Share review procedure across entry points

**Legion (`skill-library/`) · legion:alchemist-specialist · after B4 establishes evidence requirements.** Specialist reason: an unresolved claim could turn into a clean review or a false accusation.

- READ `skill-library/README.md`, `skill-library/library/engineering/audit/references/execution-contract.md`, sibling `lens-subagents.md`, plus Codex-supplied approved excerpts of [Audit design](../audit-design.md).
- OWN `skill-library/library/engineering/audit/SKILL.md`, `skill-library/library/engineering/review/SKILL.md`, `skill-library/library/engineering/pr-review/SKILL.md`, `skill-library/library/engineering/pr-review/evals/evals.json` & `skill-library/library/_shared/review-evidence.md`. Confirm the last three are new before writing.
- Keep existing invocation contracts. Share evidence vocabulary & references within library rules. PR review uses trusted base policy, frozen revisions, static inputs, material gap reconciliation, checked citations & independent challenge. Preserve BLOCK over unrelated gaps, UNKNOWN for missing required proof & PASS with P1 only. Preserve full Audit coverage. An unavailable runner must be reported. No automatic posts, workflow installation or untrusted scripts.
- Codex verifies compatibility, confirms any changed skill count explicitly & regenerates the `skill-library/` manifest. No re-pin before the final move. A new PR entry stays unpublished until supported by an actual host path.

### D · Integration & retirement

Codex owns this stage with the relevant repository owners. No generic deletion assignment.

- Reconcile B1–C2 with current contract owners. Trace consumers of audit-specific RightKit decisions, retain shared mechanics, migrate actual callers & prove behavior before removing dependencies. Replace Python hooks & remaining Legion runtime code with Go in verified slices. Check every host & recovery path before retiring the previous implementation.
- For each provider, consume [acceptance evidence](ACCEPTANCE.md). Require separate approval for any deliberate loss of useful coverage. Never remove an unproven path to hit a size target.
- Sequence the stage last. Retirements (Y) & full Go verification (Z1) come first. Only then move all skill assets to Membrane in one reversible step. That covers `skill-library/`, `skills/`, commands, scripts, engine, evals, aliases, packaging, skill hooks & tools. Legion keeps agent roles, cards, authority, SOUL & doctrine. Apply Z2 in GO-MIGRATION.md with coordinated consumer migration, verification & rollback.
- Prepare a single reversible retirement per verified family. List exact consumers, files, generated outputs, compatibility reader, [retirement ledger](../../provenance/retirements.md) entry & rollback. Route each write through the repository owner. Use existing release process only with its required approvals.
