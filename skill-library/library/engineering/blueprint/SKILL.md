---
name: blueprint
description: "Query or reconcile the repository graph or current-state map (optional blueprint-graph capability): onboarding, flows, impact, docs drift. Returns NO_CAPABILITY if absent."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [blueprint, map this repo, onboard, impact analysis, docs reconcile]
    version: 1.0.1
    effects: [source-read, process-exec, artifact-write]
    host_requirements: [blueprint-graph]
    phone_capable: false
---
# Blueprint

This skill queries and reconciles current repository truth that the Blueprint host capability
(`blueprint-graph`) provides: source identity, graph structure, symbols, references, flows, impact,
freshness, doc truth, contradictions, coverage gaps, & re-anchoring. The package does not build the
graph itself.

The Blueprint host capability is optional; this package does not ship it. When it is unavailable,
this skill does not build or fake a graph: it returns the typed `NO_CAPABILITY` result naming
`blueprint-graph`, and the caller continues with ordinary bounded file inspection while stating that
no graph evidence was produced.

Use this skill for a repository graph or current-state map, or to resolve material relationships.
Chat transcripts, supplied prose, & ordinary bounded file inspection stay direct, with no graph.
Never substitute ad-hoc grep for graph evidence, and never present partial graph output as
complete.

## Entry routes

- Explicit `/blueprint`, “map/onboard to this repo,” or current-state architecture requiring a map →
  `blueprint doctor --json`. `state: ready` means query on. `state: degraded` carries `reasons` (for
  example `stale_graph`): query, and say the graph is stale. A missing graph is returned to the caller
  as `blueprint refresh` (incremental; `blueprint build` for the first graph) rather than built here.
  Then `blueprint architecture`, & bounded `blueprint search|resolve|expand|impact|path|recall <text>`
  as needed. Pass `--deadline-ms 30000` on a repository with tens of thousands of nodes. `graph <verb>`
  names still work for a native verb; `graph flows` and other views do not exist and are refused, so
  use `blueprint architecture` and `blueprint impact`.
- Current documentation truth, drift, or reconciliation → same fresh graph plus
  `blueprint documentTruth` (`blueprint reconcile` is the same call); report the claims and their
  grounding counts from the generated evidence. An empty `claims` list means no document claims were
  recorded for that graph, not that the documents are true.
- Architecture judgment or design → Blueprint produces current state; Architect owns target-state
  choices, quality attributes, tradeoffs, ADRs, migrations, & acceptance.
- Audit → Blueprint supplies frozen audit projection & generation binding; Audit owns diagnosis,
  provider execution, findings, & report reconciliation.

### Workorder planning contract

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

### Submethods

`/blueprint graph` covers repository structure, symbols, references, impact, paths, architecture,
freshness, coverage and known omissions. `/blueprint docs` maps selected documentation claims to
source evidence and preserves contradictions as unresolved findings. Graph and Docs share the same
revision and generation receipt, but Docs does not silently turn a documentation claim into code
truth. Read relevant source directly before making a behavior claim.

Use resident Blueprint transport when available, otherwise bounded one-shot CLI regardless of
enrollment. Preserve packet bytes, generation, freshness, manifest digest, source revision, &
receipt when forwarding. Never substitute ad-hoc grep for graph evidence or call partial output
complete. If both transports fail, return the typed `NO_CAPABILITY` result naming `blueprint-graph`.

## Canonical product architecture
Reconcile approved documentation into PRODUCT.md as the complete architecture SSOT, including or explicitly linking subsystem documents, current behavior and approved pending intended behavior, and source-linked stable requirement IDs. Keep historical research and architecture as non-authoritative references; record supersession explicitly. Use fresh graph and current source for component/dependency inventory and discrepancies, never to invent or replace expected outcomes. Use the fresh repository/code graph to support machine/code design, interface discovery, dependencies and software contract bindings. Extract approved machine contracts into canonical, small schema-valid JSON deterministically for Workorder; the code graph is not used to define or generate QA flows. Human-readable views are derived, never authoritative; report unresolved approval/ambiguity, unknown IDs and missing evidence. Future requirements may be specified, but activate only under an independently approved current revision. Compare legacy tests only after a blind contract-derived test set is frozen when benchmarking.
