---
name: foundation
description: "Create, audit, reconcile or compare a product's atomic capability foundation: atom inventories, bakeoffs, closure counts, evidence rows."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [foundation, atom inventory, capability canon, bakeoff, closure count, foundation compare]
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: [legion, legion foundation]
    phone_capable: false
---
# Foundation

Foundation creates **and** maintains evidence-backed atomic product canons, then optionally compares implementations per atom across a frozen corpus. `canon` and `compshop` are retired aliases; `/foundation compare` replaces CompShop.

Read `references/model.md` fully before every run, `references/protocol.md` before any creation or comparison stage.

## Modes

Maintenance (existing canons):

- `AUDIT`: classify existing rows and test whether totals are reproducible.
- `NORMALIZE`: preserve ids and history while migrating to explicit hierarchy, state and proof ledgers; apply the atom split test.
- `RECONCILE`: challenge current state against live consumers and exact-state evidence.

Creation and comparison (run only the stages the user requests; `references/protocol.md`):

- `Stage 0`, scope plan: partition the product into comparison surfaces (`Product > Scope > Domain > Atom`).
- `Stage 1`, corpus discovery: emit `CORPUS_DISCOVERY_REQUIRED`; Legion routes Research; freeze exact commits.
- `Stage 2`, atomic canon: two independent source-only passes, consolidated and reconciled against source.
- `Stage 3`, comparison (`/foundation compare`): every canonical atom across every applicable repository; best proven mechanism; combined pattern only when justified.
- `Stage 4`, reuse and license disposition under project policy.

Never begin implementation comparison before the foundation is reconciled. Foundation never calls other skills itself: corpus search is Legion-mediated (`CORPUS_DISCOVERY_REQUIRED`, Research, frozen corpus evidence, resume).

## Counting and closure

One atom is one independently observable behavior with one owner and one closure decision. Count only committed `CAPABILITY` rows; everything else stays outside totals. Never rename, delete, merge, promote or upgrade status implicitly; keep ambiguity as `UNKNOWN`; close only from delivered implementation, fresh qualification, the delivery boundary and no contradictory blocker (`references/model.md`).

## Proof gate

`Observed` needs the exact production path, a symbol that performs the atom, a live caller, a matching platform and direct evidence of any claimed state, fallback, persistence, privacy or test behavior; else `Unclear` or `Not found`. Only operative source proves claims: never read READMEs, docs, issues, benchmarks or earlier research during inspection. Keep minority findings; never majority-vote. One adversarial self-review per pass. Run `legion foundation validate-atom-report` on every inventory, comparison and final report; a PASS does not replace semantic review.

## Completion

"Complete" is relative to the frozen `Scope x Corpus x Applicability Map`: report `requested / evaluated / unresolved (with reason) / excluded`, never a global claim. Installed, device, release, soak or capture acceptance is qualification, never capability; donor, action and phase are metadata. No honest denominator: `not computable`. A producer never self-certifies closure. Architect, not Foundation, decides which atoms the product owns.
