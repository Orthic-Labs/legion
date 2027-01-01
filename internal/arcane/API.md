# Arcane Delivery coordinator API

`arcane.Open(path)` is opt-in. It creates a SQLite database with WAL and full
transaction synchronization. It does not start a goroutine, call a model, or
run a worker.

The host adapter maps these calls to the control surface.

| Control | Call | Effect |
|---|---|---|
| start | `Begin(ctx, StartRequest)` | Idempotently records request, exact plan/revision, source/tree/target, policy, orders and edges. Same request identity with changed binding returns `ErrConflict`. |
| status | `Run(ctx, runID)`, `Events(ctx, runID, after, limit)` | Reads persisted state and outbox events. |
| pause | `Pause(ctx, runID)` | Moves ready/running run to paused. It does not destroy leases or receipts. |
| resume | `Resume(ctx, runID)` | Moves paused run to running. |
| cancel | `Cancel(ctx, runID)` | Moves run to cancel_pending. Worker/host adapter must settle each attempt before final cancellation. |
| amend | `Amend(ctx, Amendment)` | Requires expected plan revision, increments revision and epoch atomically, changes only named orders/edges and fences old order revisions. |

The execution adapter calls `Lease` for ready orders. Dependency edges require
the exact upstream revision and the requested `integrated`, `landed` or
`qualified` milestone before a downstream lease is issued. A lease includes
attempt and generation. `Submit` accepts a receipt only when all of those values
plus commit, tree, target, policy, non-expired lease and non-empty proof match
the current run. A passing receipt also names its candidate and exact required
milestone; a cancelled run cannot be reopened by a late pass. It writes the
receipt and `gate.completion` outbox event in one transaction.

Duplicate event IDs are idempotent. `Consume` is an acknowledgement only and
does not determine qualification. Results are typed. `pass` creates `passed`.
Failed, changed, refused, cancelled and interrupted results never open
downstream work. A scratch cancellation stops only the owned active command
and settles a cancelled receipt after return; uncertain process cleanup
quarantines its lease. An existing, exactly accepted Gate result can be
read back and acknowledged after run closure, without admitting new evidence.
Landing recovery retains repeated unknown observations and holds or resolves
them by readback without repeating the external effect. `unknown` remains unknown. `Recover` quarantines expired leases;
`Reconcile` must explicitly release or cancel a quarantined order before any new
lease. No result is inferred from telemetry. `Complete` closes a run only after
all orders have passed.
