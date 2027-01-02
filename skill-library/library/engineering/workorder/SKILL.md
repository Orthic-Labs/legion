---
name: workorder
description: Prepare source-backed, small independently verifiable work orders; review an approved execution graph or its settled implementation method.
argument-hint: "<goal, approved plan, issue selection, or work order>"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [workorder, work order, plan, task list, implementation plan, preflight, build, implement, execute plan, decompose implementation, prepare delivery, dispatch guide]
    roles: [legion, scout, sage]
    version: 1.1.0
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion, blueprint-graph, lg-files, lg-task, lg-ctx, lg-guard, lg-verify, lg-squeeze]
    phone_capable: false
---
# Workorder

Canonical planning and settled implementation method. Preparation grants no product edits, worker launch, merge, issue closure, publication or authority. Explicit implementation uses the existing procedure, never automatic dispatch or a new runtime. Plan, Build and Dispatch are retired public entries. Always route their work through canonical Workorder. Preserve migration evidence. No ceremony for ordinary answers or tiny reversible edits.

## Freeze the work

1. Read the user's raw request, locked specification, all chosen issue bodies and existing criteria
   at their revisions. Record stable leaf requirement IDs, exact text, source anchors and original
   thresholds, including failures, exclusions and platform-specific variants. Distinguish dated
   claims from pinned-source observations and independently executed evidence. Never silently
   invent, weaken, supersede or drop a criterion. Refer material unresolved design to Architect.
2. For code changes query Blueprint graph at the exact commit. Record repo, generation, revision,
   freshness, coverage, omissions and Gate workspace/target inputs. Verify uncertain relationships in pinned source, declarations, locks, tests and generated inputs/outputs. Missing,
   stale, unsupported or unavailable graph is a typed limitation, not independence. Record exact
   fallback paths and verified relationships; hold only uncertain work with a precise release
   condition. For non-code work Blueprint is optional.
3. Assign one permanent owner and exact repository-relative file set across the whole plan,
   including manifests, lockfiles, generators, generated outputs and release configuration. Name
   one owner for each integration lane and an independent acceptance authority. Read scopes do
   not grant writes. One path is never handed through serial workers; consolidate its edits. For
   shared dependencies/paired repos, explicitly name repo, base and publication/consumption order;
   maintain a per-repo graph plus a cross-repo milestone ledger, not guessed paths.
4. Map each criterion to the applicable software Test, QA, or integrity obligation. Freeze approved checks/goals and independent proof conditions; QA does not replace software Test.
   Separate **ready read-only preparation**, **conditional implementation** and **held native or
   release qualification** as distinct records. Do not dispatch a preparation as a fix, combine
   ready and held work in a single state, or mistake a fixture or tracer for the product outcome.
   Hold unqualified QA routes (see ledger), not unrelated component checks.
   Source review may establish no change needed; target-dependent fixes hold pending evidence and authority. Prefer bounded vertical outcomes and a complete acceptance ledger.
5. Bind each leaf requirement to the record that proves it; preparation never counts as a proof
   obligation. Record checks, expected positive/negative outcomes, evidence artifact, exact
   source/base and candidate identity, host/device/route where relevant, resource/time/cost
   envelope, and distinct worker claim versus independent verification versus landing receipt.
   Freeze the exact acceptance check before implementation; reuse an existing check or specify a new one and its expected red. Checks must exist or be explicitly labeled proposed/unbound. Unsupported, failed, blocked,
   not-run and passed are distinct; missing evidence is not success. For native evidence verify
   actual signed artifact and recipient/observable state independently; no platform parity from
   fixtures. Criteria needing user-reserved or sensitive validation stay high-level and held.
6. Dependencies are consumed outputs or required milestone/authority, not prose order. Name
   exact predecessor revision and integrated, landed or qualified milestone as appropriate.
   Independent preparation must not wait on unrelated native qualification. Combine coupled
   changes or recut around a stable interface; preserve independent consumers or an approved
   migration path. Reject cycles, incompatible scopes, unknown predecessors and lost obligations.
   No predecessor may wait on its successor. V1 `pinned_reads` means base observations;
   `reads` means potentially consumed outputs.
7. Write the immutable planning ledger and check it with `legion workorder ledger-check <file>`
   (format in `references/ledger.md`). The companion ledger is a structural planning check only.
   Use the existing `legion workorder inspect/freeze/generate/revalidate` V1 artifact for the
   currently supported implementation-only graph. Journey or manual acceptance stays held.
   Never encode proof-only records as fake writes
   or assume the ledger is an executable graph. If the validator cannot express the needed
   relationship, return a precise held boundary rather than widening scope.
8. Reconcile against original obligations and touched paths, including new/renamed files, locks,
   generated files, dependency and target changes, and real evidence. Recut affected orders and
   edges with new revisions, owner, scope and required check; preserve unrelated receipts and
   budgets. Unbounded impact requires the smallest demonstrably safe additional scope. Gate and
   authorized integration remain separate, exact-base admission; a workorder cannot grant it.

List ready/waiting/held leaves, release conditions, coverage and unbound checks. Required red missing/blocked holds implementation; scratch hashes, worker claims and graphs do not prove completion. Load `references/implementation.md`; Test owns test-first (`procedure.md` under `references/internal/test/` in compact profiles, `../test/SKILL.md` in full). Review owns integration after required Gate/QA evidence. Missing references hold; no automatic ladder, permissions or starts.

## Contract trace
For software behavior, freeze the independently approved named Go checks and
Git-bound seal using `references/contract-trace.md`. It is structural, not
semantic/execution proof; the native adapter remains held. QA obligations
are separately mapped; pending intent needs current execution authority.
