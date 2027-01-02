# ADR: Integrated customer-journey QA and evidence

Date: 2027-01-02
Status: Joint design for independent review; implementation and product qualification pending.

This is the QA portion of [PRODUCT.md](../../../PRODUCT.md), alongside the
[software Test design](../../../skill-library/library/engineering/test/references/TEST-DESIGN.md).
It does not alter deployed admission, force a product migration, qualify a runner,
retire tests, or authorize a release. The same product requirement may need both
software Test and QA; neither is a substitute for the other.

## 1. Authority and discovery

Architect maintains approved PRODUCT.md and the explicitly delegated product
contracts, with stable IDs, revisions, authority and supersession. In ordinary
maintenance, inventory actual source, supported interfaces and observed behavior
first. Record current behavior as characterization, not as the expected value.
Independently approved product intent determines correctness. A clear
nonconformance is a failure; ambiguous or missing authority is held for an
owner decision. Never reconcile a contradiction by changing an oracle to match
a bug. New behavior requires an approved observable outcome before implementation. A separately approved execution contract can bind approved pending intent without declaring that product behavior implemented or qualified.

Blind comparative research is different: seal the approved intent and allowed
inputs before independent source binding; record access, limits and deviations.
A nonblind comparison is valuable for leads but cannot claim blind superiority.
Routine maintenance is not required to reproduce experimental author isolation.

## 2. Test and QA are different obligations

| Contract | Owner and proof |
|---|---|
| Product requirements | Architect/product owner: normative behavior, scope, supported surfaces and targets |
| Software Test | Test: unit, integration, protocol, component, refusal, boundary and regression behavior; exact independent assertion and native evidence |
| QA customer journey | QA: a real person, developer or agent accomplishing a meaningful user goal through the actual supported integrated interface; functional outcome and UX/rendered evidence where applicable |
| Workorder | Freeze requirement-to-case/flow links, prerequisites and proof obligation scope; preserve missing and held obligations |
| Gate and shared RightKit runtime | Build and store exact artifact/Go test programs; validate, run and verify product-declared journeys through supported controller/driver routes |
| Review and QA acceptance | Independent semantic review of approved expectation, actual observation and exact evidence; no self-acceptance |
| Arcane | Existing scheduling and dependency admission, not a second runner or reviewer |

Preserve existing unit and integration test coverage, historical behavior and
evidence. For Orthic-owned projects the existing Test policy permits only
authorized Go tests or an exact recorded per-app owner exception, including
legacy cases. Unapproved non-Go execution cannot earn qualification credit;
hold uncovered obligations until equivalent approved proof or a recorded
exception exists. Other repositories follow their declared policy. Do not
silently disable, delete or retire existing coverage, and do not treat this
design as an authorization to execute in a different language. Go is the
shared deterministic authoring/compiler/runner approach where applicable.
A CLI command can be a QA journey when it represents an approved user goal, not
merely a version, help, flag or descriptor check. Count a shared observation once
as an execution class even when it supports several named obligations.

Product repositories own approved customer flows, fixtures, supported bindings
and exact targets. RightKit owns reusable versioned Go models, canonical
compiler/checker, driver registry and evidence handling. Use the existing
`qa-journeys` and `right-ctl` path and supported command/browser/native
drivers; no new scheduler, universal driver, second runner, or alternative
private test path. Where the existing product declaration suffices, do not
require a second hand-edited file with the same information. A derived manifest
and report are projections of approved logical records. A proposed authoring
compiler is not an implemented capability.

## 3. Frozen records and executable evidence

| Record | Minimum contents |
|---|---|
| Authority | Requirement ID/revision, exact approved source blob/span and quote digest, authority and approval, applicability and supersession |
| Flow | Flow ID/revision, meaningful user goal, authority refs, target/surface, starting and reset state, ordered actions, designated main action, required outcome assertions and postconditions, effects, fixture and prerequisite references |
| Binding | Separate stable action/assertion mapping to actual supported product interface, typed observation source and permitted effects; no expected values or arbitrary command execution |
| Plan | Canonical contract, binding, generated bytes, admission policy, runner/tool/driver/fixture identities, platform and target, complete required prerequisite revisions; deterministic generation and explicit hold for unsupported capability |
| Attempt | Immutable attempt ID, exact artifact/source/tree, plan, runner/helper/driver and platform, fixture/reset identity, timestamps, requested/acknowledged action, actual product outcome and exact typed observations, raw terminal result, cleanup and persistence |
| Disposition | Independent reviewer/authority, named assertion, expected versus observed, evidence reference, decision and cause, unresolved obligation and unblock condition |

Freeze authority and acceptance independently of the binding. Verify exact
source spans, not quote-anywhere matches. Freeze bindings, comparator,
fixtures, generated bytes and required control obligations before execution.
Canonical versioned records reject duplicate IDs/keys, unknown fields,
ambiguous or missing bindings, and invalid scope. Distinguish absent, null,
false, zero, empty, stale and unreadable observations. The designated main
action must actually occur and be acknowledged by the product; transport
success, setup success, a file written by the test itself, or process exit zero
is not proof. Assert the relevant before/after change and allowed side effects,
not a proxy already true before the action. Use bounded observation windows
and explicitly distinguish reset, execution, observation and cleanup failure.

Every selected required case emits exactly one typed terminal record. A
required blocked step propagates through its dependent steps and final result,
even if the enclosing Go process exits successfully. An unexpected nonzero
command exit prevents acceptance even without a following observation or when
later steps succeed; a specifically authorized refusal exit is a distinct
expected outcome and still requires the paired successful legal action. Missing, duplicate,
contradictory or unpersisted terminal evidence prevents acceptance. Preserve
known product failure even if cleanup or a later observation fails; record
both causes. Partial safe diagnostics have a separate disposition and never
qualify the whole flow. Do not invent a skipped passing case for held work.

## 4. Actual visual and interaction proof

Functional and visual/UX verdicts are independent. Where an affected rendered
surface is required, preserve relevant before/after screenshots or approved
accessibility/state evidence bound to the exact artifact and observation phase.
Independently inspect what a user can actually see and use against frozen
criteria; a machine pass or the existence of a screenshot proves neither
legibility nor usability. Keyboard eligibility is not actual traversal;
computed hit target is not a physical pointer action. Prove the actual input
when the requirement depends on it, using the declared controller and an
authorized native route where needed. No unrelated window or owner desktop
capture. Unanswered required visual proof holds acceptance; do not label
subjective taste a defect unless it violates an accepted criterion.
Non-rendered surfaces have no invented visual requirement.

## 5. Isolation and effects

Qualification uses the actual product and engine with synthetic disposable
fixtures and a distinct tester identity. No direct live/owner profile access:
not even read, stat, enumerate, checksum, copy, compare or restore. No live
credentials, inherited live sessions, live data or unapproved outward effects.
Before launch, verify effective separation of all product and helper processes
by approved OS/process boundary evidence, without inspecting the owner profile.
Check effects before generation and again against resolved values before
execution; use the stricter of approved intent and actual binding. Stop before
unapproved effects. Verify teardown and absence of residual disposable state
through the isolated run boundary. Missing effective separation or cleanup
proof holds acceptance. A separately authorized, read-only diagnostic through
the normal product interface can observe real data; it is not qualification and
does not permit direct profile access. Keep secrets and customer content out
of receipts, reports and public review materials. Retain immutable original receipts in the authorized evidence store, not raw sensitive content in Membrane telemetry. Structured QA events and optional generated HTML views are observations, not evidence authority; no parallel telemetry database.

## 6. Controls and historical coverage

Each obligation needs a meaningful positive result plus relevant negative,
boundary and wrong-result controls. For refusal, pair the specific expected
reason and unchanged state with a closely matched legal action that succeeds;
accept-all fails refusal, refuse-all fails the legal action. For a state
transition, omit the main action or change a wrong item, supply stale/wrong/
missing observations, and verify the exact named assertion detects it. For
persistence or cleanup, inspect the approved disposable state and deliberately
exercise failure controls. A failure in setup, transport or an unrelated
assertion does not demonstrate control sensitivity. Stand-ins and isolated
counterexamples qualify the method's sensitivity, never the real product.

In initial process qualification, run real eligible product flows twice from
fresh reset using the same frozen plan and artifact; preserve all attempts,
including divergent outcomes and their identity. Where a transparent
pass-through control is used, it must reproduce the direct verdict. A mismatch
holds promotion as unstable, even if both direct runs agree. Independent review distinguishes
product defects, oracle/fixture/binding defects, environment, authority and
missing evidence. Previously failed results remain visible even after a fix.
Retain existing regression coverage, especially undocumented historical
protection; retirement requires matched independent equivalent ordinary-route
proof or an explicitly withdrawn requirement and separate authorization.

## 7. Applicability, reuse, scheduling and closure

Before implementation, freeze a bidirectional applicability/obligation matrix containing approved software cases and separately approved QA goals; bind actual runner interfaces from source when supported. Across merges maintain compatibility with the exact approved revision. Key each QA obligation by requirement, product, flow
revision, target/platform, prerequisite Workorder set and artifact set.
One flow may support multiple issues and one issue may require multiple flows.
An empty queue or missing mapping does not prove non-applicability. An
independently reviewed no-applicable-journey rationale is a distinct software
proof route; scoped exceptions are explicit and earn no QA credit.

Keep unresolved failures, holds, stale/missing evidence and invalidated
obligations selected, even without a source change. Admit each eligible flow
only after its prerequisite work is present in the exact candidate. Reuse
accepted receipt for the same applicable artifact, requirement/binding/fixture,
controls, generator/runner/driver, platform and context. On a changed artifact,
reuse only when independent dependency/trace proof demonstrates applicability;
otherwise conservatively run all required applicable scope within that product.
Never rerun unrelated products or reproduce a valid exact receipt just to
increase counts. Reuse references the original receipt, not a new run.

The existing premerge QA requirements remain in force until the pending
postmerge workflow in PRODUCT.md is actually implemented and qualified. The
target flow is Architect → frozen software Test/Workorder → real native proof →
independent Review → authorized merge → QA on exact merged artifact →
independent acceptance and closure. QA does not wait on issue closure; closure
waits on every applicable Test and QA obligation. Gate/merge alone is not
completion. Existing release admission remains separate, requires applicable
exact evidence, and neither QA nor a draft design authorizes publication.

## 8. Conditional implementation and promotion

This is a reporting-first design, not an implementation or permission to
disable any check. The shared runner must first prove correct verdict
propagation, exact evidence retention, prelaunch isolation and cleanup through
the installed supported route. Then implement/review the typed flow format and
deterministic generator using real approved product records. Exercise both a
meaningful terminal refusal-and-legal-recovery goal and a desktop reorder goal
where eligibility, authority and actual drivers are proven. Both remain held
until these conditions are met; do not silently substitute a more convenient
product or redefine the goal for green. Pilot details and private evidence stay
in the respective owners' approved records.

For the desktop case, record distinct items and initial order, actual drag and
acknowledgment, changed destination/order and preservation of item set.
A selection-only change must fail the order assertion. Capture affected
rendered before/after evidence. For terminal, verify the approved refusal,
legal counterpart, actionable response and allowed effects, not only exit code.
Repeat on required targets with fresh reset. Show multi-Workorder closure
holding on missing prerequisite, disputed authority, stale artifact or failed
proof, and exact reuse for an unchanged shared flow. Only promote after all
required real positive, negative and cleanup controls and independent semantic
and visual review pass. Inventory expansion may proceed in parallel, but no
coverage, runtime qualification, migration or release campaign is claimed.

## 9. Reporting and evidence

Track independently: defined requirements and distinct flows; current,
pending, disputed, unbound and held; generated/compilable/executable;
attempted first and repeat runs; distinct execution/observation classes;
raw pass, fail, block, not run and separate accepted disposition; applicable
qualified targets; unresolved visual and other proof; exact cause, source,
artifact, host and age. Record queue, setup, compile/run and review time,
retries and actual model/provider cost (unknown if unavailable). No generated
flow counts as execution, no partial run counts as accepted proof, no pooled
causal ranking across unmatched benchmarks or teams. Private benchmark
evidence remains separate from this design and is not public source authority.

## Review checkpoints

1. Product intent: stable authority and current versus pending boundaries.
2. Software Test: strict separate machine contracts and existing regression
   suite retained; exact independent native evidence.
3. QA: real user goal, actual action and outcome, visual separation, isolation,
   controls and receipt identity.
4. Cross-document agreement: shared requirements, Workorder selection,
   prerequisite eligibility, independent Review, closure and release boundary.
5. Implementation readiness: actual producer/runner capability, failure and
   hold propagation, immutable receipts, affected-only reuse and actual pilot
   evidence. No sign-off on runtime from document review alone.
