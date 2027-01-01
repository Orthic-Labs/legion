# V5 Gate completion: producer and host handoff

Companion to the [V5 acceptance map](V5-ACCEPTANCE-MAP.md), not a new
specification or an authorization to change, publish or activate Gate. This
boundary remains **held for live qualification**. Keep ordinary build
completion notification separate from qualification that advances a work
order.

## Observed evidence

| Seam | Existing implementation | Unproven or missing |
| --- | --- | --- |
| Gate producer | RustRight source revision `39017fed176dcf2f3207efd127fafa3d82389a4a`, `qualification-gate/src/completion_event.go:57–129,278–352`: immutable request receipt, hashed outbox event, replay of the recorded result and read-back of the actual hosted attempt. The dispatch and recovery paths preserve provider run/attempt and source identity. | `stages.go:1437–1445,1498–1507` and `completion_event.go:346–351` do not produce the typed work-order qualification contract and exact artifact proof required below. The installed Gate version at observation was 0.6.47 (older source revision `9b43dfe8`); the newer producer's clean-commit stored build/test read-back reported not-stored. A successful older detached-run snapshot is not proof of the newer producer or of a qualified artifact. |
| Legion request, outbox and consumer | [Gate completion package](../../internal/gatecompletion/README.md), [ingest](../../internal/gatecompletion/import.go), [Arcane binding and consumption](../../internal/arcane/auto_gate.go): registered origin, exact request-bound import, deterministic receipt IDs, separate consumer acknowledgements, lease/revision fencing and raw receipt re-verification before promotion. | No observed live host bridge registers and binds an actual Gate invocation and invokes the coordinator callback after publication. The durable core and its test callbacks are not an integrated production transport. |
| QA | RightKit source revision `4d588e9d606404359ae2f8f8ec41d976e362e920`, `docs/RUNNING-JOURNEYS.md:3,7–31`, `qa/go/README.md:67–75`: Gate stores exact test programs/private development entries/controllers; QA checks the declared manifest, runs and verifies the selected journeys, including isolated profile and evidence requirements. | A mechanical Gate result cannot manufacture a QA journey pass. Required native, visual and integrated user evidence is independently held if there is no eligible actual artifact, isolated profile or authority. |

An existing Gate-stored Legion executable (binary SHA-256
`f2f63a3d7c2458c52221993a67aec4b9d447856ef66d5896688cdfe194e38908`)
was exercised against two disposable, synthetic producer-shaped file sets
before the Linux-only benchmark restriction was clarified. A current
producer-shaped terminal success was imported as **unknown**, whereas the
synthetic fully typed shape was imported as **pass**. Both demonstrated
idempotent ingest, replay in separate processes, rejection of unrelated
session routing, independent Pulse and Arcane acknowledgement, and rejection
of changed bytes on re-ingest. These are consumer interface controls, not
actual Gate producer proof, live Arcane qualification, native QA, or a
platform benchmark. The CLI's stored receipt lookup verifies the historical
database record; qualifying new work additionally requires raw read-back as
Arcane performs. No actual model, app or hosted workflow ran for this check.

## Exact missing interfaces

1. **Trusted request admission (Gate and host).** Before accepting a
   qualifying request, bind its authenticated originating principal, session
   and host, a stable Gate request ID, and the approved run/order identity,
   order revision, lease attempt and generation. The qualification envelope
   must bind repository, route, target, commit/tree, `plan_digest`,
   `policy_digest`, and `required_proof`. Specify how an expected artifact
   identity (if one is already known) is compared with the observed exact
   output. The request association must be recoverable across disconnects,
   duplicate dispatch, and restarts. Ordinary Gate calls without this
   authenticated contract remain completion notifications.
2. **Gate-owned observed result.** Derive `artifact_id` and
   `proof_digest` from the exact admitted build/test outputs and result
   records, with the chosen proof policy; do not copy caller assertions or
   reinterpret the hosted workflow's success label as artifact/test proof.
   Gate's existing local stored result logic (RustRight
   `qualification-gate/src/cli.go:434–629`) checks build/test association;
   the hosted result path presently records provider completion, not the
   required artifact binding. A qualifying immutable terminal record needs
   all of the exact envelope fields above plus `request_id`, observed
   `artifact_id`, typed proof digest (or the explicitly admitted exact
   `test_digest`), and numeric hosted workflow run/attempt where applicable.
   Gate must retain terminal bytes and hashed event under request-specific
   names. Recover the same admitted contract and exact observed proof after
   a watcher disconnect; missing or mismatched fields remain unqualified.
3. **Host bridge and Arcane consumer.** Have the authenticated host
   register the originating request with the completion store and bind one
   current work-order lease using `BindGateQualification` before the
   terminal event can advance a milestone. On durable publication, the host
   calls `HandleGateCompletion` with the persisted request identity, never
   a contract inferred from the event. Arcane verifies raw producer bytes,
   frozen contract, exact artifact/proof and current lease, submits its
   deterministic receipt and acknowledges only once accepted. A duplicate
   event replays the same accepted result; a late or mismatched event
   cannot qualify a newer order.
4. **Independent interactive notification (Pulse).** Route the event to
   only its authenticated originating chat, deliver or wake that same
   existing chat when supported, and acknowledge separately using the stable
   event ID. A missing/offline adapter leaves the event recoverable. A
   notification or wake can never authorize a work order or merge.

Responsibilities remain separate: RustRight/Gate owns the authentic
producer, approved host integration owns request/lease association and
event ingress, Arcane owns deterministic advancement, Pulse owns chat
delivery, Review owns integration admission, and RightKit QA supplies
app-agnostic integrated journey evidence. No duplicate runner or AI judge
is required to read an already-qualified deterministic receipt.

## Implementation blocker and minimum acceptance

The authoritative request input and hosted artifact/test-proof identity
are not present in the observed producer's dispatch or recovery contract.
A source edit that merely copies the missing values into pending and
terminal JSON would turn caller-supplied prose into supposed machine proof.
Do not implement or activate such a partial producer. The Gate owner and
the host-binding owner must first agree the authenticated input and the
specific existing artifact/test evidence that satisfies `required_proof`,
then implement producer receipt propagation, recovery, and host integration.

Use one or two bounded, real, disposable cases on **Linux**, with no wider
or repeated platform benchmark:

- **Positive:** submit an admitted exact synthetic-data build/test task,
  have Gate produce the actual typed receipt from its observed artifacts,
  interrupt/recover the watcher or consumer, deliver the event twice, and
  observe precisely one eligible advancement with distinct consumer
  acknowledgements. Obtain an actual executor receipt, not a mock event.
- **Negative:** using that same frozen fixture, withhold or mismatch a
  required artifact/proof/source/lease binding (or alter the raw receipt);
  the host may display terminal notification but Arcane must not advance,
  and subsequent correct eligible proof must remain recoverable.

An unavailable producer, hosted transport or authenticated chat adapter
is an explicit hold, not a reason to broaden the benchmark. Keep
production GitHub effects, native app qualification, publication, and
the existing Gate/RightKit campaign outside these cases. Do not rerun
already-qualified exact evidence solely because this companion was added.
