# Gate completion consumer contract

`NewStore(db)` migrates the caller-owned SQLite database. The Gate producer
calls `Submit` once for a request, then `RecordTerminal` exactly once for its
authoritative typed result. The latter writes the receipt and durable event in
one transaction. Repeating the same receipt is idempotent. A different result
for the same request is rejected.

`Events` is a recoverable per-consumer outbox. It retains events until that
consumer calls `Ack`. `RouteInteractive` checks the authenticated originating
session before returning a Pulse payload. It performs no wake, model call or
Ledger read. `arcane:delivery` may consume the same event independently.

The receipt is bound to request, repository, route, target, source
revision/tree, plan and policy digests, artifact identity, provider build and
attempt identity, receipt reference and raw receipt SHA-256, plus Gate's proof
digest. `VerifyRawReceipt` checks the referenced object before admission.
`RecordTerminalVerified` is the local read-back admission path; a remote
object adapter must perform equivalent authenticated read-back first.
For hosted Gate, `ReceiptRef` is the request-specific
`events/receipts/<requestID>.json` object, never the mutable latest-result
alias. The producer's `receipt_sha256` is carried as `RawReceiptSHA256`.
Statuses other than `pass` are terminal observations and cannot be interpreted
as qualification by this package.

The recovery CLI is `legion gate-completion`: `bind` records the authenticated
host binding, then `ingest --gate-home PATH --request ID` reads only the
request-derived `events/completion/ID.json` and `events/receipts/ID.json`
files. It verifies schema, request, repository, source, target, route,
terminal status, numeric hosted run/attempt identity, stable event ID and raw
receipt hash before admission. It never trusts event `receipt_ref` or a
recipient field to choose a file. `events` replays the durable
outbox, `route` performs the authenticated `pulse:<session>` projection,
`receipt` verifies the stored digest and request binding, and `ack` records
delivery acknowledgement separately from completion.

`WakeExisting` accepts a host adapter callback only after the same verified
projection is read back. The event ID is the adapter idempotency key. A nil,
offline or unknown adapter leaves the event unacknowledged for replay; this
package never sends a real chat notification. `Events` and `Ack` accept only
the originating `pulse:<session>` or independent `arcane:delivery` consumer.

Hosted `rustright.ci/1` receipts without an explicit typed proof digest,
matching raw `artifact_id`, or target are retained as `unknown` notifications;
they cannot promote qualification. Local
Gate snapshots are schema-less detached-run records. Their exit code, state,
finished time, bound repository and current OS are checked, and the registered
commit's tree is recomputed with Git. Local results are always retained as
notification-only `unknown`, never qualification proof.
