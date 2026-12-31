---
name: test
description: Exercise the declared target and record behavior evidence through functional, runtime, regression and visual checks.
argument-hint: "<acceptance criteria or target>"
metadata:
  legion:
    domain: engineering
    tier: domain
    triggers: [test, test this, prove behavior, runtime proof, regression proof]
    roles: [oracle]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion, right-ctl]
    phone_capable: false
---
# Test

Test owns executable functional and runtime proof. It can use the existing QA, Verify, Regression,
TDD and visual methods as scoped procedures. It does not accept a worker claim as proof, infer a
semantic pass from a green unit test, or authorize publication.

Freeze the requirement, candidate artifact, baseline where relevant, target host, environment and
test profile first. Run only declared cases through the approved runner or Gate route. Record each
case as `pass`, `fail`, `blocked` or `not-run` with actual versus expected behavior, exact revision,
artifact identity and evidence. Use synthetic disposable data for app journeys. Keep package checks,
runtime QA and release approval separate.

For a regression, show the intended failure against the broken baseline and the passing candidate,
or document why a baseline is impossible. For a visual or desktop case, name the surface, viewport,
state, fixture and cleanup. A missing host, unsupported route, stale artifact or unavailable runner
is blocked or not-run, never a proxy pass.

Independent mechanical checks run outside worker control. Test does not edit product code during a
qualification run. Test evidence is candidate-bound and cannot open downstream work without the
required Gate receipt and integrated milestone.
