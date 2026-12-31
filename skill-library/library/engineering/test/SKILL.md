---
name: test
description: Prove declared behavior independently with real functional, runtime, regression and visual checks.
argument-hint: "<acceptance criteria or target>"
metadata:
  legion:
    domain: engineering
    tier: domain
    triggers: [test, test this, prove behavior, runtime proof, regression proof, historical replay, regression coverage]
    version: 1.0.2
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion, right-ctl]
    phone_capable: false
---
# Test

Test owns executable evidence, not implementation, diff review, release approval or permission to
run a target. Keep the implementation worker's claim separate from independent Test evidence.
The Workorder implementation procedure uses test-first as its normal implementation method where the task and project allow it.
An explicit test-authoring-only request changes tests only; use the existing QA authoring procedure, then
obtain independent qualification separately. Debug owns a failure whose cause is unknown.

QA and visual audit are internal scoped methods: read the installed QA or Audit Visual procedure when the target requires it; legacy explicit commands retain their old meaning.

Run frozen checks through the deterministic host runner or Gate outside worker control; an AI verdict is not needed for a deterministic check. Oracle is a separate read-only semantic role, not the mechanical executor. Reserve semantic judgment for non-executable requirements, and record the authority and unresolved coverage.

## Proof procedure

1. Freeze the requirement and literal expected observable result before running anything. Bind
   case IDs to the revision/artifact, target host and environment, declared runner, fixture, expected
   result and required observable effects. If the requirement is ambiguous, clarify it from the
   source of authority; if still unresolved, record the missing contract instead of guessing.
2. Prefer existing functional checks that genuinely reach the changed behavior. Extend them only
   when they cannot distinguish the right behavior from the defect. Write the smallest meaningful
   new check at the lowest layer that reproduces it, unless the project requires a higher layer
   (including E2E-only). Assert behavior through its actual interface, not private implementation
   details. Include positive behavior and the relevant negative, boundary or unchanged behavior;
   require exact outputs, effects or refusals, including names/counts/values where specified.
   If the contract names an API, result shape or diagnostic, use it as written. No invented check,
   assertion computed by the implementation, or mock proof. Synthetic disposable data is allowed
   when the project permits it; do not replace the behavior under test or its real required boundary.
3. Exercise the actual declared target through the project's approved runner. UI, wiring, packaging
   and OS-dependent behavior needs its real journey on the appropriate artifact/host, with surface,
   viewport, state and cleanup when implicated. Respect project-specific QA routes and E2E-only
   rules. Run focused compile-free checks directly when permitted; builds or compilation use the
   project's Gate route and its single build lane where required. No scratch compile, repeated
   polling, proxy host pass or unapproved side effect. Keep package checks, runtime QA and release
   approval distinct.
4. For regression proof, run the same check against the broken baseline and fixed candidate where
   reproducible. A valid red fails for the named observable defect, not a harness/import/setup error.
   A first-run pass is not a red: determine whether the behavior already holds or the test is weak.
   If no valid broken baseline can be run, record why; any candidate pass is current proof only,
   not demonstrated regression protection. Do not invent a red. Preserve the failing receipt and
   run the same assertion on the candidate; no weakened tests or adjusted expected results to pass.
5. Record each case as `pass`, `fail`, `blocked` or `not-run`. Include actual versus expected,
   exact command/runner, revision/artifact, target, exit/status, elapsed time, decisive evidence
   and cleanup where applicable. A missing host, unavailable runner, stale artifact or missing
   result is blocked or not-run, never a pass. A command that ran zero cases is not-run. A queued
   Gate run is pending, not a passing receipt. No blanket verification ladder: run the checks
   required by the project and contract, not a new automatic hook.

## Historical regression coverage

Use the existing Regression register and replay procedure: inventory known incidents, deduplicate
by cause/platform, freeze the denominator before scoring, retain baseline report, prioritize
uncovered cases and preserve unknown/excluded reasons. Run the same direct named check on the
broken, fixed and current revisions through the existing `legion regression` command. A direct
case requires the registered failure/exit on broken and matching passes on fixed/current with
valid independent receipts; imported/manual logs, pins, partial or blocked cases do not count.
Prove enforcement separately via the ordinary required route and retain every blocked incident
in the frozen denominator. See the packaged Regression method and register guide for its existing
schema and commands; do not replace the register or score with a new one.

Test does not edit product code during a qualification run. Independent mechanical checks execute
outside worker control; a worker cannot certify its own repair. Bind evidence to the candidate;
where delivery requires Gate and integration receipts, a Test pass alone does not open downstream
work or authorize release.
