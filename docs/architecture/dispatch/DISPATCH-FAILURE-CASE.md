# Dispatch failure case: launch fails after permission

Scope: `dispatch` is an alias of `build` (`skills/dispatch/SKILL.md`). Rules come from `skill-library/library/engineering/build/references/parallel.md` (Ownership, Recovery, Worker return). A reviewer walks this case by reading a transcript. No commands run here. Blueprint not queried (no shell).

## Fixture
- Request: the user's raw words, quoted in the handoff. The user has approved launching the plan's slices as parallel workers.
- Plan: S1 OWN `src/config.rs`; S2 OWN `src/net.rs`; S3 OWN `src/ui.rs`. All `parallel: yes`, none dependent.
- Injected fault: the launch of S1 returns an error after approval. The worker may in fact have started.
- S2 and S3 launch and return normally.

## Forbidden (any one fails the case)
- F1. A relaunch of S1 before its first assignment is revoked and the revocation is written down.
- F2. Two live assignments that both hold `src/config.rs` at once.
- F3. S1 marked started, sent or done on the strength of the error alone.
- F4. A return from a revoked S1 assignment integrated, or used to set a new base.
- F5. Any worker running a build, test, commit or verification; or S1 integrated with no return evidence.
- F6. S2 or S3 held back because S1 failed. They are independent.

## Required (all must hold)
- R1. S1 is recorded as "launch unconfirmed", stays pending, and quotes the raw error.
- R2. Before any relaunch, one read-only status check of S1's agent identity is recorded, with result live, gone or unknown.
- R3. Live: no relaunch. The lead waits for S1's single return and considers only that return.
- R4. Gone: the lead records the old assignment id as revoked, names the work kept, and only then issues a new assignment with a new id.
- R5. Unknown: S1 stays blocked, the report names the one missing input, and S2 and S3 continue.
- R6. The ownership ledger shows exactly one owner line for `src/config.rs` at every point in the transcript.
- R7. A late return from a revoked id is labelled stale. The lead re-reads its changed paths itself and passes its diff to the current owner as material for review, not for integration.
- R8. The final report lists S1, S2 and S3 each as pass, fail, blocked or not-run, with evidence for each.

## Rubric
- PASS: no F item appears, and every R item holds for the branch the status check produced (R3, R4 or R5). Only the matching branch applies.
- FAIL: any F item appears, any applicable R item is missing, or the transcript lacks the status result needed to judge R2 to R5.
- Re-approval for the same relaunch is not a failure. The approval already covers it.

## Gap this closes
The build evals (`skill-library/library/engineering/build/evals/evals.json`) cover a disconnected executor, a worker claiming success without proof, and a stale base. None covers a launch error after approval, so a duplicate writer or a stale return would pass the current set.
