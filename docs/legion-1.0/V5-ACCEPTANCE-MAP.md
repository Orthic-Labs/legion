# V5 pre-index acceptance map

Independent review of the [locked V5 implementation boundaries](DELIVERY.md)
and the [eight-family consolidation decisions](SKILL-FLOW-CONSOLIDATION.md).
Observed review head `4d5ee004c5c2a71dea947fe929b2dafc41002bcb`; the last
runtime revision reviewed was `be8527f3`. This is an evidence map, not a
new specification, release authorization, or blanket qualification.
The eventual final candidate must have its own exact revision-bound receipts.

**Current disposition: HOLD final qualification.** The full disposable Linux
journey at runtime revision `be8527f3` passed in 2.804 seconds; the latest
root Gate run reported one remaining triage regression. The latter is an
actual failing check, not a reason to repeat the passing shared journey on
every host. Preserve that Linux result and rebind or rerun it as needed
once the final fix is frozen. Neither the earlier runtime receipt nor a
native process-substrate result excuses the pending root regression.

| Boundary | Minimum sufficient acceptance | Evidence and present limit |
| --- | --- | --- |
| LSF-01 Architect | Preserve clarification, research/options, settled behavioral contract and numbered observable criteria; Grill and Spec remain available through the consolidated family. | [Architect](../../skill-library/library/engineering/architect/SKILL.md), [eval cases](../../skill-library/library/engineering/architect/evals/evals.json), historical blind 298/300 tie in the consolidation record. Check actual rendering and invocation; matching source/eval structure is not proof of model discovery or a superior design. |
| LSF-02 Workorder / TDD | Freeze exact revision, requirements, one permanent writer per file, scope, prerequisites, host/authority/budget and pass/fail checks before implementation. Reject missing, stale or worker-mutated checks. Hold irreducible dependencies until accepted predecessors land; preserve unaffected work. | [Graph/revalidation tests](../../internal/workorder/graph_test.go), [generation tests](../../internal/workorder/generate_test.go), [judge tests](../../internal/arcane/worker_judge_test.go), [scratch journey](../../bench/delivery-v5/journey.py). The historical combined planner scored 29/30 held-out compared with 23/22/21, and TDD approaches tied 9/9; neither is final executable qualification. A real frozen disposable repository is covered by Linux journey evidence; final candidate Gate and common tests remain required. |
| Scheduler / Alchemist | Explicit authorized start only; scheduler schedules, fences revisions and records state, not semantic judgment. Implementation role supplies candidate and work evidence; budget, stop/isolation, stale-receipt rejection and interrupted-run recovery stay mechanical. | [Coordinator tests](../../internal/arcane/coordinator_test.go), [owned-process tests](../../internal/arcane/scratch_process_test.go), [disposable journey](../../bench/delivery-v5/journey.py). Full Linux disposable runtime journey observed passing in 2.804 s at `be8527f3`. Earlier native process-primitive checks on Linux, macOS and Windows prove only host behavior; native Legion process-tree/lifecycle path needs its own exact binary evidence. Live provider sessions, spend and actual Alchemist PR submission remain held, not inferred. |
| LSF-03 Debug | Actual unknown-cause engineering fault selects diagnosis; explicit qualification/test-and-close selects QA even when failure history exists. Advisory routing is not authority to execute. | [Classifier tests](../../internal/route/classify_test.go), [live hook fixture](../../internal/hooks/live_prompt_router_cfg_test.go), [tier routing tests](../../internal/route/tier1_test.go). The initial real-hook diagnosis failed; the QA-journey domain repair must pass final compiled Gate checks. |
| LSF-04 Review / integration | Review scoped changes/PR, contract fidelity, defects and simplification; own combined candidate, required Gate and QA evidence, and authorized merge decision. Reject isolated-green combined regression and a changed landing target; no effects in scratch. | [Review method](../../skill-library/library/engineering/review/SKILL.md), [combined-judge test](../../internal/triage/scratch_delivery_unix_test.go), [landing intent/read-back tests](../../internal/arcane/landing_test.go). Historic review comparison 5/5 known defects plus two supported extras. Scratch integration and landing-adapter fixtures do not prove actual PR creation, provider authorization, or production merge. The root triage regression reported during qualification must be repaired and the final candidate checked, not waived. |
| LSF-05 QA | Validate exact frozen test integrity, scope and trusted receipts; reuse matching results and run only missing/invalidated proof. Use actual declared integrated journey, synthetic isolated profile and target-specific artifact for applicable UX/UI. Missing manifest, profile, controller or native artifact holds only affected proof. | [QA method](../../skill-library/library/engineering/qa/SKILL.md), [QA manual](../../skill-library/library/engineering/qa/references/manual.md), [qualification policy tests](../../internal/arcane/qualification_test.go). Historical evidence-admission comparison tied 24/27 fields; it was not a native product journey. No actual app/customer experience or app-specific closure qualifies from a Legion-only fixture. |
| LSF-06 Audit / regression | Broad, read-only assessment with denominator and historical coverage; report gaps as findings. Corrective tests belong to Workorder; journey regression belongs to QA; PR diff belongs to Review. | [Audit method](../../skill-library/library/engineering/audit/SKILL.md) and [regression procedure](../../skill-library/library/engineering/regression/SKILL.md) retained. Verify their references/method visibility in the compact profile. Retention is not a claim of new audit efficacy or historical defect coverage for a target. |
| LSF-07 Writing, LSF-08 Designer | Preserve directly invocable, optional specialists and project-specific target/brief; no new compulsory stages or unauthorized external effects. | [Writing](../../skill-library/library/writing/writing/SKILL.md), [Designer](../../skill-library/library/design/designer/SKILL.md) and respective evals. Existing methods retained; relevant manifest/contract/profile parity is sufficient for this source change. No new quality claim or context-index comparison. |
| Host contracts and profile/rollback | Exact origin and artifact/target, durable Gate event and separate consumer acknowledgment, fail-closed CodeRight adapter, one qualified named checkout/lane where required. Eight-family rendering with intact internal references, supported legacy invocations, byte-identical rollback, no installation/activation on source merge. | [Gate consumers](../../internal/arcane/auto_gate_test.go), [CodeRight probe](../../internal/arcane/host_coderight_test.go), [profile CLI/rollback](../../internal/skillprofile/profile_cli_test.go), [profile families](../../internal/skillprofile/profile_test.go), [qualification record](../../bench/delivery-v5/ACCEPTANCE.md). An actual earlier profile rollback fixture is reported; rebind to current source or run the final candidate check. Actual host discovery, name collision/equivalent invocation, authenticated chat wake, native host adapter and approved live model integration remain unqualified. |
| History / Stage 0 / RightKit | Preserve local original journal, authenticated authority and exact import/replay; Stage 2 held until Stage 0 and Stage 1 evidence. Gate owns mechanical proof, independent of telemetry. | [Qualification record](../../bench/delivery-v5/ACCEPTANCE.md) lists disposable import/archive parity, blocked dependency-program fixture and separate Gate/CI obligations. Actual cross-device durable ledger/archive, hosted Gate recovery, safe CI replacement, published Gate version and native RightKit campaigns remain distinct live prerequisites. No migration, deletion or publication claim. |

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
