# Arcane Delivery

Implementation reference for locked control-plane V5, SHA-256
`63769fc7515f7b6c346f082f3d1bb75e92b7ff0e71538e4b06bda3f2482c0760`.
The operator surface in this branch is a local scratch CLI. No install,
ordinary prompt, generated hook, history import or routed message starts work.
Keep legacy Commit aliases separate. Existing Git delivery checks remain in force.
See the [pre-index skill-flow consolidation](SKILL-FLOW-CONSOLIDATION.md) for the
updated skill ownership decisions and their evidence. The original V5 authority
and rollout boundaries remain binding. The [canonical product ownership boundary](../LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary) specifies the distinct method, graph, host and history owners without enabling any additional route.

## From a reviewed change to a run

Use a disposable repository, a private state directory outside the checkout and
an approved draft. The executable example in `bench/delivery-v5/journey.py`
creates these inputs and retains no owner data. Pass the path to a Gate-produced
Legion executable to that script.

```text
legion workorder ledger-check LEDGER.json
legion workorder inspect WORKSPACE QUERY
legion workorder freeze WORKSPACE QUERY DRAFT.json > GRAPH.json
legion workorder revalidate GRAPH.json
legion delivery start GRAPH.json --request ID --authority REF --budget-micros 0 --dir DIR
legion delivery status RUN --dir DIR
legion delivery pause RUN --order ORDER --dir DIR
legion delivery amend RUN --graph NEXT.json --expected REV --authority REF --dir DIR
legion delivery resume RUN --order ORDER --dir DIR
legion delivery cancel RUN --dir DIR
legion delivery supervise RUN --dir DIR
```

Start and amend from the approved repository. Store the graph outside it.
A request ID identifies one binding. Retry with the same inputs if the response
is lost. Use the returned run ID for controls. Omit the order selector for
run-wide controls. Supervise reattaches after a host restart. Never reuse a
state directory as the repository, patch source or credentials store.

Architect owns design and numbered acceptance, Workorder owns decomposition and the frozen pre-implementation checks, and QA owns integrated customer-journey and visual evidence. The Alchemist implements and opens a PR; Review owns the integration decision and authorized merge after exact Gate and applicable QA evidence. Reuse trusted unchanged receipts, and run only missing or invalidated evidence. Audit owns wider historical regression assessment, not ordinary PR review. The eight-family trial projection uses Workorder rather than separate Plan/Build/Dispatch entry points; explicit compatibility commands remain until qualified migration. The optional structural ledger validates scope, coverage and prerequisites, not execution or qualification. It cannot admit a worker.

Workorder binds the source revision, repository graph observations, disputed
edges, scope, requirements, method and checks. The frozen graph records the
execution dependencies. Shared reads alone do not create a dependency.
Dispatch evaluates the ready frontier from that graph. An amendment replaces
affected contracts with new revisions. Unrelated leases retain their identity.
Changing a passed patch requires reintegration and is currently refused.
A stale receipt cannot release a successor.

The detached patch worker reads `DIR/inputs/<sha256>.patch`, applies declared
writes in an isolated clone, checks the frozen blob digests and rechecks prior
orders on the combined tree. Only that scratch tree can be closed by this path.
A passing worker, a candidate, an integrated tree, a qualified target and a
landed revision are different observations. A landing intent needs an exact
target, an authorized adapter and independent read-back. Never infer a release.

## Proof boundaries

* Gate owns build results. Bind the request and origin before ingestion.
  Read back the immutable receipt before consuming an event. Interactive
  wake and automated consumption have independent acknowledgements. Retain
  unacknowledged events while a host is offline. A wake carries no authority.
* The coordinator database owns run state, leases, costs and settlements.
  History export and replay are observations only. Preserve the existing
  recorder, original journal and query store: delivery-state SQL stays separate
  from local telemetry and Membrane history ingestion. Prana owns the supported
  downstream sync. Local import, archive durable storage and second-device
  commit require separate receipts; none advances a work order. Blueprint is
  a planning evidence input, not an execution coordinator.
* `skill-profile` renders reversible experiments in a separate directory.
  Keep the deployed library and substantive methods until measured discovery,
  matched outcomes and rollback qualify their replacement.
* `dependency-program evaluate` reads evidence only. Stages 0 and 1 precede
  stage 2. Later stages require their individual exits. CI replacement must
  cover the same required work. Hosted Gate qualification, named native
  acceptance, landing and release each require their own proof.
* `delivery-bench score` scores frozen fixtures. The reference and deliberately
  failing variant exercise the scorer. They do not measure live planner
  accuracy, cost, host performance or real backlog completion.

## Rollout limits

Run deterministic fixtures first. Keep live worker pilots, native machine
qualification, owner data, cloud archive writes, installation changes and
production landing outside this scratch command. The embedding host must prove
its adapter, origin authentication, cancellation, spending bounds and recovery
before enabling those effects. A missing capability leaves work held.

## Recovery and local evidence

Start launches a detached watcher. It waits for the supervisor process to
exit. One unexpected death triggers one reattachment to the saved run.
Normal idle exit, refusal, exhausted authority and cancellation never trigger
a new request. After a machine restart, use the same run ID and state
directory with `delivery supervise`. Check status before resuming held work.

Use `delivery-history snapshot --home DIR --generation ID --out BATCH` and
`delivery-history import BATCH --ledger FILE` with disposable local data.
The importer verifies parity and returns a local receipt. Read the
[qualification record](../../bench/delivery-v5/ACCEPTANCE.md) before
interpreting a result.

For a reversible profile experiment, add `--prior DIR --inputs PACKET` to
`skill-profile render`. The packet is a JSON array of approved excerpts.
Each row needs `id`, `scope`, positive `revision`, `source_digest`, `excerpt`
and its UTF-8 `content_sha256`. Missing inputs remain unavailable. Supply
`--kind` and `--target` to record the chosen methods. Use
`skill-profile rollback --current DIR --prior DIR --out EMPTY_DIR` to restore
the exact earlier projection.
