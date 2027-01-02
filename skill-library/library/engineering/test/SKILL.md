---
name: test
description: "Author, execute and evaluate behavior-first deterministic tests; test-first and regression replay, frozen acceptance and trusted receipts. Not integrated customer QA."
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

Call Test directly or within Workorder to freeze executable acceptance. Test owns authoring, execution method, legacy suites & replay. It grants no authority, implementation, approval, release or serial stage. The integration owner runs approved checks during delivery. Scratch hashes alone hold executable acceptance. QA proves customer flows & UI. Review assesses code. Audit reads historical receipts.

1. **Discover and freeze.** Read the actual target, project policy, test conventions and criterion. Select the smallest distinct observable behavior at the lowest sufficient permitted layer. Consume the independently approved canonical JSON contract's exact expected outputs/effects/refusals and positive, negative and relevant boundary/unchanged cases; never invent expected behavior. Bind exact target, fixture, runner, immutable named tests/acceptance and revision before implementation. If unclear, hold instead of inventing a contract. Workorder owns the freeze and file scopes; Test supplies the check method.
2. **Author.** Reuse meaningful tests; add only for distinct unproved behavior or historical defects. Assert through real interfaces using isolated disposable fixtures; avoid mocks, implementation duplication and count padding. Use only applicable test layers, approved typed Go generation/binding where supported, and freeze generator inputs/outputs. Narrative-only or unsupported bindings hold. Source supplies interface/input discovery and characterization, not expected correctness. See `references/TEST-DESIGN.md`. Test-only requests change tests, not product code; Debug owns unknown cause.
3. **Run and bind.** Use the approved project runner, Gate where mandated. An authorized test author freezes the check. The integration owner must observe expected red before implementation; Test does not silently implement, choose an unsupported runner, install missing infrastructure or weaken a criterion. For a changed behavior, red must be the expected defect (same assertion), not setup/import error; green must prove the same criterion on the corrected candidate. A first-run pass is not red. If required red cannot run, record `not-run` with exact reason and hold implementation until it runs or an explicit owner exception changes the requirement. No raw bypass, fabricated evidence or weakened assertion. Reuse exact matching trusted receipts and run only missing, stale or inadequate checks. Keep worker claims separate from trusted machine evidence; deterministic checks do not need a model verdict.
4. **Report.** Keep immutable contract/test inputs separate from execution evidence; use append-only structured JSONL events for logs and existing exact machine receipts for verdicts. Optional generated HTML is a human view, not a contract or acceptance source. For each case give pass/fail/blocked/not-run; exact expected vs observed, command/runner, revision/artifact, target/fixture, exit/status, elapsed time and evidence/cleanup. A command that ran zero cases is not-run; zero cases or unavailable host is not pass; queued Gate is pending. A worker cannot certify its own repair, and a proof receipt alone does not open downstream work. No release authority. See `references/test-first.md` and `references/test-quality.md` for the existing test-first method.
5. **Legacy suite / regression.** Keep a restore reference for each retirement or replacement. Freeze the original test/behavior and historical incident denominator; map each check to distinct observed contract or historical bug, exact source and independent proof. Keep, replace, consolidate or retire only with evidence of equivalent coverage or a removed requirement; unknown remains unproven, not deleted, and count reduction never qualifies. See `references/regression/procedure.md`, `references/regression/guide.md`, `references/regression/register.schema.json` and `references/regression/register.example.json`. Preserve the existing `legion regression check/freeze/report/replay/record` CLI, exact broken/fixed/current direct-case receipts and separate ordinary-route enforcement accounting. Replay and changes need named authorization, never read-only Audit.

## Policy overlay

Apply Orthic rules to repositories identified as Orthic-owned by workspace or app policy. Third-party repositories use their declared runner. Hold conflicting policy. For Orthic projects the owner's Go-only test policy is mandatory, including existing tests. Unapproved receipts are unverified. No grandfathering & no fallback to Rust, JS, Python or another test language. If a real interface cannot express a required behavior in Go, document exact missing interface, alternatives and evidence; cite Adrian's recorded per-app exception, its scope and decision record or hold. An agent rule cannot grant one. Follow declared project runner and execution authority; do not silently disable or delete existing coverage to satisfy policy. Outside Orthic use the project's approved language and runner, not Orthic's policy as a universal rule.

Test owns software tests only, not integrated QA. It must not author, compile, validate or duplicate UX flow JSON, Go QA definitions or their generated TOML manifest; route those to QA. For real customer flows, OS/UI behavior and rendered states use QA's declared isolated route; do not treat a component check or screenshot as product qualification. Isolate profiles. No direct live-profile reads, including checksum reads. Qualification uses synthetic disposable data; approved normal-interface read-only real-data diagnostics are separate and nonqualifying. No direct owner-profile access or unapproved effects.

## Contract validation
Use `references/TEST-DESIGN.md` for the approved software contract,
deterministic generation, independent controls, receipt validation and historical
reconciliation. Validate the frozen requirement→case→named check→source via
Workorder before implementation; structure is not actual red/green evidence.
