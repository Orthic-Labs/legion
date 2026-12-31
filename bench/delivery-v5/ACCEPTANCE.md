# Delivery V5 qualification record

Use the locked spec identified in [Delivery](../../docs/legion-1.0/DELIVERY.md).
The rows below describe the scope of evidence for this branch. Success in
one row grants no authority in another. Keep the release lock unchanged.

| Area | Reproducible check | Limit |
| --- | --- | --- |
| Gate & CI | RustRight PR [133](https://github.com/bogusyogi/rustright/pull/133) owns request persistence, hosted recovery, immutable receipts and completion notifications. Use its own hosted checks. | Stage 0 still needs the matched RightKit workloads and timing evidence. |
| Planning | Workorder exercises requirement mapping, one writer, graph replay, scoped invalidation, new callers and incomplete repository evidence. The journey freezes at a real disposable Git revision. | A stale Blueprint result requires direct evidence or a hold. The hand-written scoring examples establish no planner accuracy. |
| Supervision | Run the journey below. It checks duplicate start, pause, amendment, resume, cancellation, two order proofs, bad digest, failed check and unchanged checkout. On POSIX it interrupts the exact temporary supervisor during its first clone, then checks automatic reattachment, generation fencing and one settlement. | Recovery after losing the entire host needs reattachment. No OS startup service is installed. |
| Queue & integration | The triage scratch tests run the reconciled queue and worker with a disposable provider. They bind the successor to its parent and reject a planted combined regression. Arcane separately checks the #935 amendment, #895 lease, budget and stale-receipt cases. | The queue fixture, patch runner and CodeRight contract probe have different entry points. No live issue changes or paid worker. |
| Gate consumers | Gate completion tests cover replay, changed objects, per-consumer acknowledgement and an offline wake adapter. Arcane verifies a fixture with exact target, artifact and independent proof. | Real chat wake-up needs authenticated host delivery and acknowledgement. A receipt missing proof or artifact identity cannot qualify an order. |
| Landing & host | Disposable adapters cover ambiguous effects, changed target, read-back, CI coverage and native eligibility. | No power-loss or real production landing, publish, native app QA or release claim. |
| Skill profiles | Render two revisions from the library, pass an approved input packet, apply into an empty directory, roll back and compare the full contents. Run skill manifest, eval schema and generated adapter checks. | Projected visibility differs from measured model consumption. Retain installed skills and aliases pending matched discovery and outcome trials. |
| History | Snapshot the local journal, import twice into a temporary ledger, check parity and reject altered input. | No actual Membrane migration, archive upload, deletion, cloud receipt or second-device commit. |
| RightKit | The blocked stage-2 fixture below must report a valid program with unsatisfied prerequisites, exit 1. | Do not start Stage 2 before Stage 0 and Stage 1 pass. No product edits from the evaluator. |

Run from the Legion checkout. Set LEGION to the exact Gate-produced binary.

```sh
python3 bench/delivery-v5/journey.py "$LEGION"
"$LEGION" dependency-program evaluate --program internal/dependencyprogram/testdata/blocked.json --root internal/dependencyprogram/testdata --stage 2
```

See [benchmark provenance](PROVENANCE.md) for positive and negative scorer
examples. Go checks run through `gate build . --workspace root` in Legion.
Do not run Gate's own tests locally.

Run `python3 bench/delivery-v5/legacy.py OLD_CLI OLD_ALIAS_SKILL_MD`
with the retained 1.0.39 executable & its installed Delivery alias. This
checks the alias statically and exercises unsupported start, status & amend
against a staged disposable checkout. It never asks a chat to run Commit.

## Installed CodeRight probe on macOS, 31 December 2026

The bundled engine in `Contents/Resources/coderight-engine/coderight`
returned CLI contract v2 for CodeRight 0.1.150. SHA-256 values for this
observation follow.

| Object | Digest |
| --- | --- |
| Engine | `2d65e258933fa99f07c8cbcd3fa0650ccc14a5290efc9be833cb2a66d57b1618` |
| Raw output of `contract --json` | `ce690d9edc7caae2bec3c24e0adfd3ef2faa2703feea1475b97f3020ca7ba333` |

The manifest declared an empty platforms array. The target check in
`CodeRightHostAdapter.QualifyContract` therefore cannot authorize macOS.
The desktop executable did not return a contract within ten seconds.

With a temporary home & untrusted disposable Git workspace, `run --dry-run`
returned a dry-run receipt for the ephemeral auto-safe command with a USD
0.01 limit. An invalid permission mode exited 2. A separate dry run accepted
a USD -1 limit in its plan. The dry-run path alone cannot demonstrate budget
enforcement. No provider session, interruption, reattachment, actual cost
or native app qualification was tested. Keep model work held.

The local interruption fixture also cancels a ready order while another
order owns the integration lock, then cancels the run. A refusal receipt
for the active attempt is retained. Neither order may gain an integrated
milestone and the cancelled waiting order must have zero attempts.
