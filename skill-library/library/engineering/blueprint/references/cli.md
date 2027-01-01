# Blueprint CLI and evidence contract

Use the optional `blueprint-graph` capability. Resolve the absolute installed executable under
`Orthic Labs/Blueprint/current/bin` in the user's data directory. On Windows use
`%LOCALAPPDATA%` and `blueprint.exe`. On macOS use `~/Library/Application Support` and
`blueprint`. On Linux use `XDG_DATA_HOME` (default `~/.local/share`) and `blueprint`.
Expand these paths before invoking. Never search PATH, run legacy scripts or start a resident.

Before launch require host verification of the installed release against Blueprint's
current signed identity contract. On Windows require valid Authenticode from Damned
Ventures LLC. On macOS require strict verification, team 6KLGD3LLKF and Blueprint's
assigned signing identifier. On Linux require the signed runtime artifact checked
against the pinned suite key, product identity, size and digest. Missing identity,
unverified payload or version mismatch means NO_CAPABILITY. Never execute an unknown
file to learn whether it is trusted. After verification compare the version response
with the qualified release before querying the graph.

Below, CLI is that absolute file, STATE is the existing absolute state root supplied by the
host or user, and REPO is the authorized checkout's absolute root. Pass separate literal
arguments. Check the version and schemas first. Use one state root and separate receipts
per checkout. Supply each enrolled root explicitly with `--root` for multi-root queries.

```text
CLI version --json
CLI --state-root STATE status --repo-root REPO --json
CLI --state-root STATE doctor --repo-root REPO --json
CLI --state-root STATE search --repo-root REPO --query TERM --limit 10 --json
CLI --state-root STATE architecture --repo-root REPO --deadline-ms 30000 --json
CLI --state-root STATE docs --repo-root REPO --json
```

If the executable or required state configuration is absent, return
`{"status":"NO_CAPABILITY","capability":"blueprint-graph"}` with the missing prerequisite.
Bounded source inspection may continue, clearly labelled as having no graph evidence.
Keep an actual error or refusal distinct from empty results. Exit 2 means invalid input,
3 means the request exceeds the limit and 4 means the writer is busy. Never guess a store,
launch a second writer or rebuild just because a query failed.

## Evidence and synthesis

Use `docs` or `documentTruth` for claim evidence. An empty claims list proves no coverage.
Inventory canonical and historical documents. Distinguish current descriptions, decisions,
requirements, plans, completion claims, metrics, examples and external assertions. Check
each against evidence of the right kind. A plan may be pending even when a “shipped” claim
about the same feature is false.

For a full run use Blueprint's `phase2_plan` contract. Planning may persist artifacts.
Reuse only verdicts and dimensions the planner marks reusable by evidence fingerprint.
For each miss, inspect the named file, symbol, configuration, route and linked checks.
Record claim ID, source and document spans actually read, evidence, uncertainty and verdict.
Separate verified, contradicted, stale and unresolved claims. Resolve conflicting readings
by inspecting the same revision and evidence, preserving uncertainty where proof ends.

Synthesize architecture, interfaces, health, contract, security and SOLID. Ground each in
observed components and dependencies. Include real directed flows and coverage gaps with
the missing edge, reason and evidence needed. A declared target or passing unit test alone
cannot prove a live integration.

## Submit the evidence

Use the installed schema. For protocol v1, pipe one JSON object to
`CLI --state-root STATE request` on stdin. Example for a plan without persistence
(substitute the absolute checkout, omit any completion or write options except `write: false`).

```json
{"protocolVersion":1,"requestId":"map-1","method":"phase2_plan","deadlineMs":30000,"input":{"repoRoot":"REPO","write":false}}
```

Require a matching request ID, `ok: true` and the expected result. For a seal, use a
new request ID, method `phase2_seal`, and input fields `repoRoot`, `verdicts` and
`understanding`. Both objects carry the same `sourceGenerationId` from the graph.
The verdicts object contains a `verdicts` array of claimId, verdict, evidence spans and
rationale. Understanding contains these sections and array fields for this contract.
Check the installed schema for changes. Leave unsupported observations empty and explain
coverage gaps instead of filling fields speculatively.

- **architecture** - stack components dataFlow entryPoints stateStores externalDeps deployableUnits externalServices infrastructure crossCutting capabilityCoverage flows coverageGaps
- **interfaces** - publicApi moduleInterfaces dataContracts configKeys extensionPoints fragileContracts
- **health** - oversized slop hotspots duplication coupling untested deadWeight top10
- **contract** - invariants constraints assumptions entropy decisions
- **security** - trustBoundaries secrets injectionSurface authz dataProtection dangerousPatterns posture
- **solid** - dimensions scorecard top5

Set `understanding.incremental.dimensions` for each section with the exact `inputFiles`
and `inputVerdictIds` used. For example, in the recovered mixed-doc fixture, read the
refresh function, its configuration and the matching documentation. Trace the call from
the supplied root to the returned root, configured maxFiles and refresh flag. Record the
absence of a caller or linked test. A symbol match alone cannot establish that behaviour.

Verify with `CLI --state-root STATE phase2_verify --repo-root REPO --json`.
Check reasons and phase states, including reconciliation where required. An unchanged
plan can reuse all inputs. When source changes, refresh and follow the new plan before
accepting the old conclusions. Never write files directly into the engine store.

## Trace and compare

Start with the index. Bound search, resolve, expand, impact, path and recall to the question.
Read the actual source spans before asserting behaviour. Trace entry → dispatch → state
change → observable outcome. Separate measured execution, static links and inferred edges.
For a whole repo, account for every component and entry point, including unsupported files,
generated code and unlinked tests. Missing test links leave dynamic coverage unknown.

Prefer relevant runtime
proof, then current source, then canonical and historical material for what exists. Use
owner decisions for what is required. Check scope and explicit supersession before dates.
