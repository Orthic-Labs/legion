# V5 pre-index acceptance map

Independent review of the [locked V5 implementation boundaries](DELIVERY.md)
and the [eight-family consolidation decisions](SKILL-FLOW-CONSOLIDATION.md).
Initial review head `4d5ee004c5c2a71dea947fe929b2dafc41002bcb`; later
Linux Gate qualification at `05787f6b36bbef223f4e7a171ad64e87358c5c68`.
This is an evidence map, not a new specification, release authorization,
or blanket qualification. Later source changes need their own bound receipts.

The [V5 automatic intake amendment](V5-AUTOMATIC-INTAKE.md) adds its own INT acceptance map. It is initially source-design only: existing authenticated host, read-only method, live anomaly feeder, calibrated threshold policy, and hands-off soak remain HOLD. Prior V5 receipts do not qualify these new boundaries.

**Current disposition: PASS exact shared Linux software qualification at
`05787f6b`; HOLD complete live workflow qualification.** Gate reports three
preflight checks and four test stages passed in 27.281 seconds (run
`01798780534885546377-17d80f`, test digest
`5604bcecde30aa5a8ce67e644c935617854ab979e92ba06c17425cfcd574dd21`).
The earlier full disposable Linux journey passed in 2.804 seconds at
`be8527f3`; the exact stored CLI SHA-256 at both revisions was
`be9f3c5c9c191ac4ca5732b6e4677e6444c432d8c310c0a93ee7f8b7daccae14`.
The earlier root triage assertion failure remains in the record. Fifteen
isolated and three package repetitions did not reproduce it; the unchanged
assertion, with added failure diagnostics, passed the exact later root Gate
run. This is not a demonstrated root-cause fix or proof that it never recurs.
The shared binary evidence does not justify repeating the full suite on
each native host, or promoting unqualified subsequent source changes.

**Later exact source and routing evidence.** The owner-authorized Linux-only
[official CI run 53095403160](https://github.com/Orthic-Labs/legion/actions/runs/53095403160)
passed at exact source revision `55d275af8ebf7eee1c020a8b8d58266df4495236`.
All four Linux jobs (checks, qualify, go, journeys) succeeded; archive,
native systems, signing, packaging and release jobs were skipped.
No publication or owner-machine build occurred. The focused local Linux
Gate probe initially failed registry admission without compiling; after
recovery it passed four targeted packages on that runtime plus a diagnostic
configuration-only revision (`6c0db5b33749da4b1e2772588705ab4c1ca253be`),
Gate run `01798781841443963629-b6a837`, build digest
`74248a2abdb1a5c2cf253b74473246dcbfd3be18fd3e67e0614a8120747c3bde`,
test digest `a4f9bf1a5beda2743a7473c603822a193a87352274eda70ded79e0b8d02400b9`,
and stored CLI SHA-256
`c5b2c9045e8eb0cac58286f6d199fda35480b6bf41e014aaf2175e61165416b9`.
This is targeted Gate evidence, not an additional exact final-source full
root Gate receipt. The hosted run is the exact source qualification for
this revision; it does not establish a real app or live model session.

| Boundary | Minimum sufficient acceptance | Evidence and present limit |
| --- | --- | --- |
| LSF-01 Architect | Preserve clarification, research/options, settled behavioral contract and numbered observable criteria; Grill and Spec remain available through the consolidated family. | [Architect](../../skill-library/library/engineering/architect/SKILL.md), [eval cases](../../skill-library/library/engineering/architect/evals/evals.json), historical blind 298/300 tie in the consolidation record. Check actual rendering and invocation; matching source/eval structure is not proof of model discovery or a superior design. |
| LSF-02 Workorder / TDD | Freeze exact revision, requirements, one permanent writer per file, scope, prerequisites, host/authority/budget and pass/fail checks before implementation. Reject missing, stale or worker-mutated checks. Hold irreducible dependencies until accepted predecessors land; preserve unaffected work. | [Graph/revalidation tests](../../internal/workorder/graph_test.go), [generation tests](../../internal/workorder/generate_test.go), [judge tests](../../internal/arcane/worker_judge_test.go), [scratch journey](../../bench/delivery-v5/journey.py). The historical combined planner scored 29/30 held-out compared with 23/22/21, and TDD approaches tied 9/9; neither is final executable qualification. Exact shared tests passed at the recorded revision; real disposable consumer calibrations below exercise frozen graphs and patch checks, not autonomous execution of all acceptance kinds. |
| Scheduler / Alchemist | Explicit authorized start only; scheduler schedules, fences revisions and records state, not semantic judgment. Implementation role supplies candidate and work evidence; budget, stop/isolation, stale-receipt rejection and interrupted-run recovery stay mechanical. | [Coordinator tests](../../internal/arcane/coordinator_test.go), [owned-process tests](../../internal/arcane/scratch_process_test.go), [disposable journey](../../bench/delivery-v5/journey.py). Full Linux disposable runtime journey observed passing in 2.804 s at `be8527f3`. Earlier native process-primitive checks on Linux, macOS and Windows prove only host behavior; native Legion process-tree/lifecycle path needs its own exact binary evidence. Live provider sessions, spend and actual Alchemist PR submission remain held, not inferred. |
| LSF-03 Debug | Actual unknown-cause engineering fault selects diagnosis; explicit qualification/test-and-close selects QA even when failure history exists. Advisory routing is not authority to execute. | [Classifier tests](../../internal/route/classify_test.go), [live hook fixture](../../internal/hooks/live_prompt_router_cfg_test.go), [tier routing tests](../../internal/route/tier1_test.go). The initial real-hook diagnosis failed; narrow QA-journey domain repair passed the later compiled root Gate run. See the later measured route/hook probe below: direct selection improved; robust natural-language selection and live skill consumption remain held. |
| LSF-04 Review / integration | Review scoped changes/PR, contract fidelity, defects and simplification; own combined candidate, required Gate and QA evidence, and authorized merge decision. Reject isolated-green combined regression and a changed landing target; no effects in scratch. | [Review method](../../skill-library/library/engineering/review/SKILL.md), [combined-judge test](../../internal/triage/scratch_delivery_unix_test.go), [landing intent/read-back tests](../../internal/arcane/landing_test.go). Historic review comparison 5/5 known defects plus two supported extras. Scratch integration and landing-adapter fixtures do not prove actual PR creation, provider authorization, or production merge. The historical triage assertion is preserved and passed the later root Gate run; it is not waived. The cause of the nonreproducing earlier failure remains unknown. |
| LSF-05 QA | Validate exact frozen test integrity, scope and trusted receipts; reuse matching results and run only missing/invalidated proof. Use actual declared integrated journey, synthetic isolated profile and target-specific artifact for applicable UX/UI. Missing manifest, profile, controller or native artifact holds only affected proof. | [QA method](../../skill-library/library/engineering/qa/SKILL.md), [QA manual](../../skill-library/library/engineering/qa/references/manual.md), [qualification policy tests](../../internal/arcane/qualification_test.go). Historical evidence-admission comparison tied 24/27 fields; it was not a native product journey. No actual app/customer experience or app-specific closure qualifies from a Legion-only fixture. |
| LSF-06 Audit / regression | Broad, read-only assessment with denominator and historical coverage; report gaps as findings. Corrective tests belong to Workorder; journey regression belongs to QA; PR diff belongs to Review. | [Audit method](../../skill-library/library/engineering/audit/SKILL.md) and [regression procedure](../../skill-library/library/engineering/regression/SKILL.md) retained. Verify their references/method visibility in the compact profile. Retention is not a claim of new audit efficacy or historical defect coverage for a target. |
| LSF-07 Writing, LSF-08 Designer | Preserve directly invocable, optional specialists and project-specific target/brief; no new compulsory stages or unauthorized external effects. | [Writing](../../skill-library/library/writing/writing/SKILL.md), [Designer](../../skill-library/library/design/designer/SKILL.md) and respective evals. Existing methods retained; relevant manifest/contract/profile parity is sufficient for this source change. No new quality claim or context-index comparison. |
| Host contracts and profile/rollback | Exact origin and artifact/target, durable Gate event and separate consumer acknowledgment, fail-closed CodeRight adapter, one qualified named checkout/lane where required. Eight-family rendering with intact internal references, supported legacy invocations, byte-identical rollback, no installation/activation on source merge. | [Gate consumers](../../internal/arcane/auto_gate_test.go), [CodeRight probe](../../internal/arcane/host_coderight_test.go), [profile CLI/rollback](../../internal/skillprofile/profile_cli_test.go), [profile families](../../internal/skillprofile/profile_test.go), [qualification record](../../bench/delivery-v5/ACCEPTANCE.md). An actual earlier profile rollback fixture is reported; rebind to current source or run the final candidate check. Actual host discovery, name collision/equivalent invocation, authenticated chat wake, native host adapter and approved live model integration remain unqualified. |
| History / Stage 0 / RightKit | Preserve local original journal, authenticated authority and exact import/replay; Stage 2 held until Stage 0 and Stage 1 evidence. Gate owns mechanical proof, independent of telemetry. | [Qualification record](../../bench/delivery-v5/ACCEPTANCE.md) lists disposable import/archive parity, blocked dependency-program fixture and separate Gate/CI obligations. Actual cross-device durable ledger/archive, hosted Gate recovery, safe CI replacement, published Gate version and native RightKit campaigns remain distinct live prerequisites. No migration, deletion or publication claim. |

## Measured route selection, not skill invocation

The route CLI and actual Claude prompt-hook entry were probed using fixed
prompts, with no model or external effect. After the first repair, the
original paired 12 passed while the first held-out set scored 10/14; the
four misses then became named regression fixtures. A new independently
authored fourteen-case blind set was frozen separately before the final
repair and was not disclosed to the routing repair agent.

| Frozen set | Original binary | Final focused diagnostic binary | Interpretation |
| --- | --- | --- | --- |
| Original direct-method paired prompts | 4/12 | 12/12 | Direct named methods and original qualification correction are supported. |
| First held-out set, subsequently repaired regressions | 5/14 | 14/14 | Regression evidence only; not a fresh generalization result. |
| New independent blind set | 7/14 | 8/14 | Six of six negative controls correctly abstained; two of eight intended actions selected the expected method. Five intended actions abstained; one broad audit intent incorrectly selected Debug. General natural-language automatic selection is **not qualified**. |

The two fresh positive selections were architecture and a direct build
failure diagnosis. Work-order decomposition phrased as tickets, PR code
review, installed customer signup, writing polish and native screen mockup
were missed. A broad regression coverage audit selected Debug incorrectly.
Raw inputs and outputs remain in the private evidence archive.

The legacy stale-failure test constructed a route with only a historical
failure flag but required a Debug method. That assertion was replaced with
an exact unchanged role/intent/risk/domain/flags check, plus a separately
selected Debug assertion. The focused current-diagnosis, unrelated stale
history, explicit negation, legacy alias and actual hook tests passed.
The hook emits a specific request to load the chosen method through the
host's skill mechanism; it does not itself execute a Skill tool, establish
a trusted active profile digest, or record a skill invocation. A route
selection or instruction is not a load or use receipt. Explicit invocation
remains supported; do not activate universal automatic routing or infer
model consumption. The independent blind misses are retained; a next
candidate should address general action/object/scope separation, not tune
against these individual phrases. The product QA benchmark and app
inventory are separate work, not part of these V5 route results.

### General action/object/scope follow-up

The next runtime source revision
`527251cd7c35560f47c3b1aa2d927cba17e526ab` added a bounded leading-clause,
conjunctive action/object/scope selector. Focused Linux Gate passed at its
diagnostic configuration-only revision
`0d734eb10049d15c219a7e129c9ba9792d7488a0` (run
`01798782271544295046-efe6f5`, build digest
`9dd15da0ee91e71f1b0f16f53fdf8bd0781170df7bf56eac5d03c38377ecd7de`,
test digest `b7bacd5f35ee5c650ba87eaddf5175bb98f31d07f60f96230f31fa0b9f111d31`,
stored CLI SHA-256
`cc7511c499b3b11824ad9a63a755eb9d80b4630b8825dbf0440dbee3f6496efe`).
This is a scoped compiled check, not the prior full hosted CI run reused
as if it tested the new source.

| Measured set | Prior/original result | General selector | Verdict |
| --- | --- | --- | --- |
| All three earlier sets, now disclosed regression material | 34/40 on preceding runtime | 40/40 | Retained previous direct action and negative regression behavior. |
| New sixteen-case independent sealed blind set | 7/16 | 9/16 | Four of nine positive requests selected correctly; five of seven negative controls abstained. Five omissions and two wrong selections remain. |

Wrong selections were a technical-architecture assessment expressly not a
code diff (incorrect Review) and a historical failure with an express
instruction not to diagnose or rerun (incorrect Debug). Five other clear
method requests were omitted. This is a **material HOLD for automatic
natural-language routing**; the generalized selector does not solve
semantic scope and negation. Preserve the measured misses and stop
phrase-by-phrase tuning against disclosed cases. Opt-in/direct invocation
remains separate. A host-integrated semantic selector needs a typed
selection/abstention decision against the trusted available profile and
observed method-load/use evidence, never effect authority merely from
selection. The hook's instruction is still not a Skill call.

The next product QA benchmark, app inventory and native target journeys
remain separate; no full workflow, actual host model wake, publication or
live landing is claimed.

## Scheduler state and effect coverage

Actual Linux scratch and compiled tests cover the durable mechanical state,
not production provider or GitHub effects:

- Live per-order amendment, unrelated lease preservation, late-receipt
  refusal, exact predecessor milestones, expiry, cancellation, and budgets:
  `TestCoordinator935AmendmentAndMilestoneAdmission`,
  `TestCoordinatorExpiryCancellationAndBudgetReservations`,
  `TestCoordinatorAmendPausedOrderResetsAttemptKeepsGeneration`,
  `TestPausedScratchResumeFencesOldWorkerWithoutLosingOnlyTry`.
- Actual local worker/descendant termination and isolation:
  `TestScratchCancellationStopsAndSettlesOwnedAttempt`,
  `TestScratchWatchDoesNotStopUnrelatedLeaseOnAmendment`. The earlier full
  CLI journey independently observed restart/automatic reattachment,
  cancellation, journal parity, bad digest and failed-check refusal.
- Triage before any live write: `TestSixtyIssueFaultInjectedQualificationSuite`,
  `TestExpiredLeaseReclaimAndLateReturnFenced`,
  `TestRealProcessSuperviseKillAndRestart`,
  `TestReceiptsCountOnlyAfterTheCheckAndTheLanding`,
  `TestRunApplyCLIDryRunCapAndConfirmIdempotency`,
  `TestApprovedIssueModifiedImmediatelyBeforePatchAbortsWithZeroWrites`,
  `TestOmittedOrBlankWorkerDigestYieldsZeroAcceptedCloseTargets`.
  These use test processes, fake providers and/or dry-run/read-back
  controls, not a live issue, tag or label mutation.
- [Landing intent/read-back](../../internal/arcane/landing_test.go) verifies
  persistence before an effect, changed-target hold, stale-epoch fencing and
  recovery without replay of ambiguous effects. Adapter fixtures remain
  separate from actual authorized remote landing and merge.

## Actual consumer delivery calibrations (Linux)

Two settled, bounded engineering requirements were frozen into real disposable
source checkouts and run using the exact Gate-stored CLI binary identified
above. Independent review compared the frozen scope and check digests to the
actual candidate Git objects, changed-file list, proof receipt and unchanged
source tree. Private source, commit IDs and raw consumer logs remain in the
restricted evidence set. No calls to a model, actual provider, remote writer
or product app occurred.

| Consumer calibration | Actual mechanical and behavioral observations | Verdict |
| --- | --- | --- |
| Manifest checker: reject a valid lockfile missing package entries while preserving normal diagnostics | One declared file; first attempt; closed integrated scratch receipt; 1.178 s scheduler / 1.557 s including independent acceptance. Baseline raised a missing-key exception; candidate returned the expected diagnostic and retained ordinary missing-input and populated-lock behavior. Exact candidate bytes and scoped diff matched the frozen graph. | PASS bounded scratch patch integration and external Python behavior check. UI/UX QA and broad audit not applicable to this script change. |
| Resource sampler: preserve child stdout and emit the resource summary to stderr | Historical-replay baseline derived from a pinned repository by restoring the exact historical failing file, not a claim of reproducing an entire historical repository. One declared file; first attempt; closed integrated scratch receipt; 1.410 s scheduler / 1.942 s including external acceptance. Actual Python entrypoint with synthetic child and controlled sampler: baseline polluted stdout, candidate preserved exact child output and emitted parseable stderr JSON with a successful child exit. Original pinned green tree restored exactly. | PASS bounded scratch patch integration and external script channel contract; sampler correctness, native app QA and live host execution not established. |

Both are delivery calibrations, not fresh architecture or skill benchmarks.
A settled requirement is legitimate input without repeating Architect.
Receipt acceptance in the active scratch runtime was the frozen **SHA-256
check** on patch output; the independent red/green executable checks were
run outside that scheduler against the before/after code. The supplied
patch worker is not an automatically awakened Alchemist. Actual automatic
role/skill invocation, live model session, production PR, Review-authorized
merge and app QA are not demonstrated by either case. The separate
tester-identity native behavior path remains held rather than inferred
from source bytes or a platform stand-in.

## Known live integration blockers

The current active scratch executor can prove an approved, digest-bound
patch and SHA-256 result. A work order previously could reach a ready state
with a generic acceptance command that this runtime could not execute. A
scoped Workorder/Arcane admission correction prevents unsupported methods
and commands from leasing and validates frozen patch checks again at
runtime; the correction passed the targeted diagnostic-configuration Gate
probe and exact hosted Linux source checks noted above. The existing
detached executable judge is not an approved general execution lane:
a pathname-only allowlist and inherited environment are not an immutable,
authenticated host-owned runner/effect policy. Do not wire arbitrary order
command strings into it to manufacture completion.

Full behavioral acceptance requires an authorized, isolated, immutable
runner with exact artifact and check identity, trustworthy typed results,
and a binding to the current order/lease. Prefer the existing authoritative
Gate typed completion interface and approved host integration over a new
parallel runner. See [Gate completion boundary](V5-GATE-COMPLETION-BOUNDARY.md)
for the actual producer/host gap and minimal positive/negative proof.
Unsupported effects must remain held. These are genuine unmet V5
integration requirements, not additional native test repetitions.

## Qualification and merge gates

1. **Linux once:** record final exact candidate SHA, executable digest, Gate
   result, common suite, full default disposable journey, scorer pass and
   deliberate rejection, and the stage-2 hold. The earlier 2.804 s journey
   demonstrates one runtime revision; reuse only if the check owner
   establishes unchanged inputs and binds the receipt to the final scope.
   The public synthetic scorer inputs are [structural examples only](../../bench/delivery-v5/PROVENANCE.md),
   not an observed matched planner benchmark. Preserve and re-adjudicate
   actual historical matched evidence without inventing a result or exposing
   private inputs. Any required new matched experiment runs on Linux only.
2. **Native deltas only:** use the exact native Legion executable and
   `journey.py --platform-only` plus the actual owned process/descendant
   cancellation assertion. Native platform-specific adapter behavior is
   tested where present and otherwise held. No repeated full shared suite on
   macOS/Windows; earlier cross-builds at `90769ea1` establish portability
   only, and standalone process-substrate results cannot substitute for
   native Legion application evidence. See the [platform matrix](../../bench/delivery-v5/ACCEPTANCE.md).
3. **Source merge decision:** keep the old runtime and release lock inactive,
   verify all final-stage methods/compatibility paths and independent review,
   and record missing live effects as explicit holds. Do not merge a failed
   or unqualified exact candidate merely because an earlier SHA passed.
   No activation, package publication, production landing or issue closure
   follows from a source merge.
4. **Separate activation prerequisites:** authentic actual-host discovery,
   collision-safe names and compatibility, rollback, exact authenticated
   CodeRight/Gate/Pulse adapter behavior and authorized production/QA
   qualification. No live owner state or app is needed to prove portable
   scratch behavior; no standalone fixture proves those live effects.
   Stage 0/1 and actual published-Gate native RightKit campaigns retain
   their own order and authority. Index/context experiments are excluded.
