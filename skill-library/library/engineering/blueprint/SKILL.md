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

Use resident Blueprint transport when available, otherwise bounded one-shot CLI regardless of
enrollment. Preserve packet bytes, generation, freshness, manifest digest, source revision, &
receipt when forwarding. Never substitute ad-hoc grep for graph evidence or call partial output
complete. If both transports fail, return the typed `NO_CAPABILITY` result naming `blueprint-graph`.
