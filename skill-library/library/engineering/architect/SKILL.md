---
name: architect
description: "Clarify blocking engineering requirements, write observable acceptance, or settle technical shape: boundaries, types, migrations, tech choices, ADRs. Not settled task lists, audits or bug triage."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [design, architecture, ADR, migration, choose a technology, how should I structure, broken seam, vague engineering request, write an engineering spec, acceptance criteria]
    roles: [sage]
    version: 1.2.0
    effects: [source-read, artifact-write]
    host_requirements: []
    phone_capable: true
---
# Architect: deep seams, named ceilings, caller first

Settle boundaries, state authority, and types before code crosses one, or redesign a broken seam escalated from `legion:debug` or `legion:arch-audit`. Performs no product-source edits.
**Not for:** current-state repo mapping (`legion:explore`), whole-repo audits (`legion:audit`), routine bug diagnosis (`legion:debug`), or implementation breakdown on a settled shape (`legion:workorder`).

**Intake and acceptance:** run only the needed procedures in `references/intake-and-acceptance.md`: resolve blocking ambiguity, then write numbered observable acceptance. A brief-only or spec-only request stops at that artifact; clear local work needs neither an interview nor a formal design. Existing decisions are binding; no repeat approval.

## 1. Challenge & size first (zero forced ceremony)

Challenge the premise first: reject unneeded services, dependencies, or wrappers when deleting or extending existing code solves the driver.
- **D0 (no durable boundary, ownership, storage, trust, or migration change):** answer directly in chat; write no file.
- **Strict No-Op:** if live code, tests, and churn show no contract defect or hotspot pain, return `NO_CHANGE_NEEDED` with `path:line` proof.
- **D1-inline (whole boundary/type diff fits in <=15 lines):** showing the caller sketch + type diff in chat *is* the design.
- **D1 (module/public API reshape) & D2 (cross-process/IPC, storage, migration, external tech choice, or structural debug handoff):** lead with a 4-line **`Decision pick`** (`depth & 2-5 numeric drivers · chosen shape & state owner · best-in-class ceiling & cost · riskiest assumption + smallest test`) and write `.legion/designs/<YYYY-MM-DD>-<slug>.md`.

## 2. Ground in live reality (`verify-before-propagate`)

- Read every touched contract, lockfile, and active `docs/adr/` record in this turn and cite `path:line`. Never design from memory.
- **Optional host accelerators (use when available; inspect imports directly and note once when absent):** run `legion hotspots --top 10` (or `Blueprint`) for churn x LOC and co-change pairs; check `rustright owns --compact` and evaluate **reuse owner -> extend owner -> build new** in strict order.

## 3. Proportionate prior art & primary sources

- Survey existing workspace and open-source implementations before inventing new primitives (`REUSE | ADAPT | NOT_REUSE` with concrete reason, runtime, and license).
- Apply proportionate external research: routine local module design needs zero external web lookups; material new external libraries, protocols, models, or shifting external requirements must be verified against current primary sources (`legion:research` / official docs & specs)—never training recall; record any unanswered comparison.

## 4. Never downgrade, name the ceiling, five lenses & design it twice

1. **Never downgrade; name the ceiling:** never propose an option strictly worse than a working solution on capability, speed, security, or maintainability. Prove net gain on a named driver, *and* state what the best-in-class ceiling looks like and costs so the user chooses deliberately.
2. **Five inline lenses (one fast pass):** pressure-test through **User Advocate** (who benefits, first-felt behavior), **Simplifier** (what to cut or defer), **Systems Thinker** (couplings, failure modes, second-order effects), **Creative Provocateur** (sharper non-obvious shape), and **Operator** (deploy, observe, validate).
3. **Caller & types first:** write the 3-10 line main call site first; make illegal states unrepresentable; parse at trust edges; reject single-case boolean flags. Apply the **Deletion Test** and **Two-Adapter Seam Rule** (`1` adapter = hypothetical; `2` = real seam).
4. **Two shapes before one (`D1`/`D2`):** sketch at least **two structurally distinct shapes** (different state owner or boundary, 5 lines each) plus `"smallest change / no-op"`. Screen against the **8 Agent-Aware Red Flags** (`references/design-it-twice-and-red-flags.md`) and revise generic boilerplate.

## 5. Riskiest assumption & smallest disproving test

Name the single assumption most likely to reverse the decision. Run the cheapest disconfirming probe now (`command -> result`) when practical; otherwise mark it `UNPROVEN` and bind it as **Slice 1** of implementation.

## 6. Cutover discipline, version skew & boundary contracts

- **Co-deployed internal callers:** list all callers and plan atomic migration + deletion of the old API in one change (no lingering shims).
- **Independently versioned clients, wire APIs & persisted schemas:** define an explicit expand-migrate-contract compatibility window, version-skew behavior, retention deadline, rollback path, and verification proof.
- When crossing process, IPC, service, storage, queue, or trust boundaries, answer every applicable row in `references/boundary-contracts.md` (`Floor` rows cannot ship `OPEN`).

## 7. Mechanical self-review, fresh-reader stamp & slim ADR

- **4-point self-review:** (1) every driver covered, (2) zero placeholders/TBD, (3) type/ID/field names consistent, (4) caller sketches and tables unambiguous.
- **Fresh-reader `D2` check:** send *only* the doc + cited interfaces to one fresh reader (`legion:oracle`, or `egm-review` if installed) and stamp: `review: <reader|degraded-single-context> · N findings · X resolved · Y open`.
- **Slim ADR (`docs/adr/NNNN-<slug>.md`, <=25 lines):** write *only* when hard to reverse, surprising without context, AND a real trade-off. Include `Status`, `Product outcome`, `Context` (`<=10` lines), `Decision & rejected alternative`, `Riskiest assumption + test`, and `Cutover / Rollback / Hidden coupling`.

## 8. Exit to execution

For requested decomposition, pass the settled decision and acceptance to `legion:workorder`; otherwise ordinary implementation stays ambient. Do not build a second task graph or auto-activate a contract. If Workorder is unavailable, report the missing route; no product edits here.

## Contract-first architecture
Resolve blocking questions about behavior, invariants, failure/refusal, boundaries and observable outcomes with the owner before approving a structured requirement. Give each stable requirement and positive/negative/boundary case an ID, authority/source reference, current/pending/superseded state and software/QA/integrity layer. Expected outcomes are independent of current implementation. Architect owns the approved current and pending intent in PRODUCT.md; Blueprint reconciles and indexes the complete canonical architecture SSOT (root plus explicitly linked subsystem architecture), distinguishing current behavior and approved pending intent, and the approved structured requirements; ambiguous or contradictory authority is held, not silently inferred. Architecture owns intent; the repository graph describes implementation and dependencies, never expected behavior.
