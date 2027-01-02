---
name: test
description: "Author, execute and evaluate behavior-first deterministic tests; test-first and regression coverage, frozen acceptance and trusted receipts. Not integrated customer QA."
argument-hint: "<behavior, acceptance criterion, test suite, or regression register>"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [test, write tests, unit test, component test, integration test, regression test, test coverage, legacy test suite]
    version: 1.2.0
    effects: [source-read, repository-write, artifact-write, process-exec]
    host_requirements: [legion, lg-verify]
    phone_capable: false
---
# Test

Canonical test method; directly callable or used by Workorder to freeze the executable part of Architect's behavioral contract. Test authors and runs tests, assesses legacy suites and owns regression methods. It does not implement product changes, grant execution authority, approve integration, release, or add a mandatory stage. The approved delivery runner executes the frozen checks during implementation; QA separately proves the integrated customer journey, UX and UI. Review assesses the code and evidence. Audit is read-only system assessment and consumes Test's historical receipts.

1. **Discover and freeze.** Read the actual target, project policy, test conventions and criterion. Select the smallest distinct observable behavior at the lowest sufficient permitted layer. Write literal expected outputs/effects/refusals, positive and relevant negative/boundary/unchanged cases. Bind exact target, fixture, runner, immutable named tests/acceptance and revision before implementation. If unclear, hold instead of inventing a contract. Workorder owns the freeze and file scopes; Test supplies the check method.
2. **Author.** Reuse meaningful existing checks; add only when a distinct behavior or historical defect cannot be proved. Assert through the real interface, not implementation details, mocks, duplicated production logic, trivial execution or test-count padding. Choose unit/integration, property, fuzz, invariant, trace, performance or race check only where the behavior requires it. Use deterministic isolated disposable fixtures; respect shared resources and run independent checks in parallel when authorized. For direct test-authoring-only requests change tests, not product code; route unknown cause to Debug, implementation to Workorder.
3. **Run and bind.** Execute through the repository's approved runner; compile only through the declared Gate route. For a changed behavior, red must be the expected defect (same assertion), not setup/import error; green must prove the same criterion on the corrected candidate. A first-run pass is not red. If baseline cannot run, retain the reason; candidate proof is current-only. No raw bypass, fabricated evidence or weakened assertion. Reuse exact matching trusted receipts and run only missing, stale or inadequate checks. Keep worker claims separate from trusted machine evidence; deterministic checks do not need a model verdict.
4. **Report.** For each case give pass/fail/blocked/not-run; exact expected vs observed, command/runner, revision/artifact, target/fixture, exit/status, elapsed time and evidence/cleanup. Zero cases or unavailable host is not pass; queued Gate is pending. No release authority. See `references/test-first.md` and `references/test-quality.md` for the existing test-first method.
5. **Legacy suite / regression.** Freeze the original test/behavior and historical incident denominator; map each check to distinct observed contract or historical bug, exact source and independent proof. Keep, replace, consolidate or retire only with evidence of equivalent coverage or a removed requirement; unknown remains unproven, not deleted, and count reduction never qualifies. See `references/regression/procedure.md`, `references/regression/guide.md`, `references/regression/register.schema.json` and `references/regression/register.example.json`. Preserve the existing `legion regression check/freeze/report/replay/record` CLI, exact broken/fixed/current direct-case receipts and separate ordinary-route enforcement accounting. Replay and changes need named authorization, never read-only Audit.

## Policy overlay

Behavior-first and real interfaces are general testing etiquette. For Orthic projects specifically the owner's Go-only test policy is mandatory, including existing tests; no grandfathering or fallback to Rust, JS, Python or another test language. If a real interface cannot express a required behavior in Go, document exact missing interface, alternatives and evidence; only Adrian's recorded personal per-app approval supplies an exception. Follow declared project runner and execution authority; do not silently disable or delete existing coverage to satisfy policy. Outside Orthic use the project's approved language and runner, not Orthic's policy as a universal rule.

Test is not integrated QA. For real customer flows, OS/UI behavior and rendered states use QA's declared isolated route; do not treat a component check or screenshot as product qualification. OD-54 permits only a separate real-app synthetic profile with disposable accounts (a specific owner-authorized real-data copy is exceptional); never attach to live data.
