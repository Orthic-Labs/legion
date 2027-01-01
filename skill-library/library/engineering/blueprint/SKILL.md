---
name: blueprint
description: "Run Blueprint to understand a repository, trace flows and impact, or reconcile documentation with code. Quick maps stay bounded. Requires optional blueprint-graph, otherwise returns NO_CAPABILITY."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [blueprint, map this repo, onboard, impact analysis, docs reconcile]
    version: 1.1.0
    effects: [source-read, process-exec, artifact-write]
    host_requirements: [blueprint-graph]
    phone_capable: false
---
# Blueprint

## Choose the scope

- **Full** — “run Blueprint”, “use Blueprint” or a request for a complete understanding of a
  repository runs all four phases below. Continue through final verification without asking
  between phases. A successful map alone is a partial result.
- **Map** — an explicit quick map, Phase 1 only, task brief, onboarding overview or
  `/blueprint graph` stops after the requested graph evidence. A flow, caller or impact
  question needs only the relevant paths. Label the result with its scope.
- **Docs** — `/blueprint docs` checks selected claims against the same graph using phases 1,
  2 and 4. Return the comparison directly unless documentation changes were requested.
- Routine maintenance never starts synthesis or publishes documents. A read-only request
  stays read-only, including planning, sealing and file output. Name any phases left out.

Blueprint owns the graph, store, extraction and deterministic outputs. Legion owns the
investigation, judgment and explanation. Architect decides target design, tradeoffs and
migration. Audit owns diagnosis and findings from the frozen audit projection. Read isolated files and transcripts directly.

## 1. Map the current checkout

Read `references/cli.md` for installed paths, commands and request schemas. Use the
absolute installed CLI and explicit state and repository roots. Never search PATH or
start a service. Missing CLI or state configuration returns
`{"status":"NO_CAPABILITY","capability":"blueprint-graph"}`. Distinguish query errors,
missing graphs and empty results. Label any direct inspection as source-only.

Check revision, checkout changes, generation, freshness, provider coverage, confidence,
parse failures, truncation and omissions. Preserve packet bytes, manifest digest and receipt
when forwarding. Label stale evidence and hold conclusions that depend on freshness.
Refer missing graphs to Blueprint's explicit `build` and ordinary changes to incremental
`refresh` only within authorized maintenance. Recheck status after maintenance.

Trace entry to outcome. Separate measured behaviour, static links and inference. Name unsupported components and unlinked tests.

## 2. Verify claims and synthesize

Use `docs` for claims. Check each statement against its source spans, configuration
and tests. Distinguish plans from shipped behaviour. For a full run use `phase2_plan`
(which can write), reusing only fingerprint matches. Follow `references/cli.md` for
submission. Cover architecture, interfaces, health, contract, security and SOLID.
Show actual flows, missing edges and what would prove them.

## 3. Generate the human map

Submit verdicts and understanding bound to the exact source generation through Blueprint's
supported artifact contract. Use `phase2_seal` and `phase2_verify` to check the result.
Preview `generate-docs` before authorized `--write`. Stop on edited or unverified targets,
even with an empty conflict list. Preserve history and README prose. Report conflicts and
fallback paths. Explain entry points, facts and gaps with source links.

## 4. Reconcile and prove completion

Lead with **RECONCILE** when decisions remain. Give each claim's document span, actual
behaviour and source span, verdict, proposed fix and open decision. Check authority and explicit supersession.

- **SUPERSEDED-BY** — cite the authoritative replacement and the scope it replaces.
- **CODE-FELL-SHORT** — a promised outcome is missing or partial. Check whether a TODO
  really lies on the delivery path before treating a “shipped” claim as contradicted.
- **CODE-IS-BETTER** — demonstrate the improvement against the original requirement.
  Otherwise leave the judgement unresolved.

Propose changes. Never silently rewrite decisions or mark a discrepancy settled. Preserve
each claim ID and copy its sealed reconciliation fingerprint into the decision input.
Reopen changed evidence. Put unresolved decisions above the map in the response and in
supported generated reports. Emit the portable OKF bundle through Blueprint when supported,
including coverage risks and missed commitments. Durable memory ingestion is separate.

After emission recheck freshness, replan affected claims and dimensions, reseal and run
`CLI --state-root STATE doctor --repo-root REPO --full --json`. Report full completion only
with a current `completion.state=complete`, verified artifacts, all six dimensions, flow
evidence, current reconciliation and OKF output. Exit zero, `checked: true` or a ready graph
alone is insufficient. If a step is unsupported, return the useful evidence, label the
result incomplete and name the missing capability or outstanding decision. Never fabricate
an artifact or treat an unavailable check as a pass.

## Workorder planning contract

Every code-change Workorder invokes `/blueprint graph` before it freezes an execution graph. The
repository graph answers current dependencies. Workorder owns the separate execution graph, which
records order IDs, revisions, source evidence, read/write scopes, required milestones, and reasons
for every dependency or deliberate parallel edge.

Workorder must query the graph at the exact base commit, record generation, freshness, coverage and
omissions, then verify uncertain relationships against source, tests, manifests and Gate's native
workspace inputs. A stale, incomplete, unsupported or unavailable graph is typed evidence of
degradation. It never means that no dependency exists. Workorder may continue independent work, but
holds any order whose safety cannot be established and records the condition that releases it.

Arcane dispatches from the frozen execution graph. It does not call a model or live Blueprint query
to rediscover dependencies on every dispatch, retry or restart. A material base, contract, caller,
manifest, generated input or acceptance change revalidates only affected orders and edges before
admission. This method does not grant execution authority, release authority or permission to edit.
