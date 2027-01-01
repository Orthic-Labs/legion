# Planning ledger (version 1)

The planning ledger is a record of intended work, not a runnable workorder graph.
`legion workorder ledger-check ledger.json` checks structural validity and returns
SHA-256 digest, exact writer ownership and leaf proof coverage. It performs no tests,
builds, repository lookups, external operations, permissions or dispatch. It does not
prove the source text, the source fallback, the check, or a receipt. Independently inspect
those against pinned evidence before using an approved implementation graph.

A synthetic example (all checks illustrative, not executed):

```json
{
  "schema": "legion.workorder.ledger.v1",
  "batch": "formatting",
  "revision": 1,
  "sources": [{
    "repo": "app",
    "commit": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "graph": "unavailable",
    "coverage": "No graph; pinned declaration and manifest reviewed",
    "fallback": ["src/format.go", "go.mod"]
  }],
  "requirements": [
    {"id":"R1","text":"Output preserves exact spacing","source":"spec.md:9"},
    {"id":"R2","text":"Installed output is identical","source":"spec.md:10"}
  ],
  "records": [
    {"id":"P1","revision":1,"kind":"prepare","state":"ready","repo":"app",
     "owner":"reader","authority":"reviewer","goal":"Inspect source fixture",
     "reads":["src/format.go"],"check":"Read existing fixture",
     "expected":"Source cited","evidence":"Inspection receipt"},
    {"id":"I1","revision":1,"kind":"implementation","state":"held","repo":"app",
     "owner":"formatter","authority":"judge","goal":"Repair only evidenced spacing deficit",
     "writes":["src/format.go","go.mod"],"covers":["R1"],
     "hold":"Proceed only on confirmed deficit, scope and approval",
     "after":[{"order":"P1","revision":1,"milestone":"prepared","reason":"Consume fixture"}],
     "check":"Existing formatting fixture","expected":"Exact spacing","evidence":"Independent check receipt"},
    {"id":"N1","revision":1,"kind":"native-proof","state":"held","repo":"app",
     "owner":"device","authority":"judge","goal":"Installed output agrees with fixture",
     "reads":["src/format.go"],"consumes":["src/format.go"],"covers":["R2"],
     "after":[{"order":"I1","revision":1,"milestone":"landed","reason":"Consume exact artifact"}],
     "check":"Installed output","expected":"Same bytes","evidence":"Native receipt",
     "hold":"Exact signed artifact and authorized native device needed"}
  ]
}
```

* Records have stable IDs and revisions. Ready means eligible preparation or approved
  candidate work only, not permission. Waiting names unresolved predecessor(s); held
  names exact release condition. For integrated journey, target/native or release evidence use
  held, write-free records. A `journey-proof` record must name `route` as one of `dev`, `engine`,
  `native`, `mobile`, `web`, `package`, `sdk` or `unavailable`. The documented route and precise
  hold must bind the required host, runner, isolated fixture, exact artifact and independent
  qualification; the ledger cannot certify them. Lower-layer work stays independently eligible.
  A preparation has no writes or final acceptance coverage. An implementation
  with no direct product proof may support another record's independent proof: leave its
  covers empty and name the dependency. Every leaf requirement is covered exactly once;
  split an original requirement into stable leaf IDs if it has multiple independent proofs.
* Record setup constraints, target/authority, and actual measured thresholds in the
  goal, check, expected and evidence fields; never invent a success from them. The
  validator checks their presence, not their meaning. Keep the original spec text.
  For resource/attempt budgets and actual command admission, the V1 implementation
  graph remains authoritative where representable.
* Source observations use full commit and graph status: fresh requires generation;
  stale, incomplete, unavailable, disabled, unsupported, not-applicable are explicit.
  Record scope/omissions and exact paths for the fallback. Multiple repositories each
  have their own source and exact scopes. Case aliases and duplicate writes are rejected.
  Add any new manifest, lock, generator and generated output to the permanent owner's
  scope before editing; even a later writer assigned to the same file is not permitted.
* A read-only preparation may inspect a pinned old value independent of a pending
  writer. Ordinary pinned reads do not create an edge. List changed outputs in `consumes`; a consumer of a planned output names the immediate exact
  predecessor, revision and milestone: prepared (preparation), integrated/landed
  (implementation), qualified (journey/native/release proof). Don't infer completion from
  schedule, graph status, dependency declaration or missing receipt.
* Before translating any implementation records into the existing V1 graph, verify
  authority, files, source evidence, checks and resource envelope. V1 `reads` names potential
  consumed outputs; `pinned_reads` names only existing, immutable base observations, not a promise
  that a live worker receives an old input. Preserve every approved check identity and execution
  constraint when grouping. Generate/Freeze does not execute preparation or proof-only records;
  never add invented writes or acceptance placeholders to force them through. No runnable graph
  is generated by ledger-check. If a required
  dependency is outside V1, retain the hold until explicit independent proof and
  authorized revision resolve it. Recheck changed sources, new outputs and affected
  records on revision advance.

The current implementation procedure is retained at the manual Build entry for
legacy clients. It is internal execution guidance, not a second discovery family.
Existing Plan files, guard CLI, Dispatch alias, Tasklist alias and stored V1 graphs
remain compatible until qualified migration and consumer inspection establish parity.
