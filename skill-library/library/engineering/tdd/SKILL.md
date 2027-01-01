---
name: tdd
description: Red-green-refactor one behavior at a time when a fast local test path exists.
disable-model-invocation: true
metadata:
  legion:
    domain: engineering
    tier: user-only
    triggers: []
    version: 1.0.2
    effects: [source-read, repository-write, process-exec]
    host_requirements: [lg-verify]
    phone_capable: false
---
# tdd: test-first implementation method

Workorder uses this internal method for code changes where applicable, using frozen pre-implementation acceptance. This is not independent qualification;
keep worker evidence separate. Existing explicit invocation remains supported.

1. Pick ONE behavior from the slice. First reuse a focused public-interface test at the lowest layer that genuinely reproduces the behavior, subject to project-specific rules (including E2E-only). Add a new test only when existing tests cannot distinguish the defect. Test behavior, not implementation: literal expected results for the positive case and relevant negative/boundary/unchanged case.
2. **Red**: write the test and run only it through the project-approved runner (for example a permitted focused Python or Node test). It must fail for the expected reason, not an import or syntax error. Note the command, its exit status and the failing assertion in the slice record.
3. **Green**: the smallest code that passes. Run it again.
4. **Refactor**: only what you touched; run it again.
5. Repeat per behavior. Record the observed checks (including not-run/blocked); pass the frozen candidate to the independent mechanical runner under the project-required check route; QA owns integrated UX/UI and Review owns acceptance/merge. `legion verify` is optional when explicitly selected, not an automatic ladder.

In a managed repository, commands that need compilation follow the declared Gate route and single build lane, never a scratch compile or raw build/test that bypasses it. Write tests requiring the integrated build first; pending runs are not-run, never claimed as red. Run permitted focused compile-free checks directly; do not poll a queued build. A failing test is reported, never changed: change a test only when the task names it.

A first-run pass is not red: check whether the behavior already holds or the assertion is weak. An import/setup failure is not red. No mock proves the real behavior: `references/test-quality.md` (right red, which test proves a criterion, doubles, legacy code).

No cheap test path (layout, infrastructure, an exploratory spike)? Record why red is not-run and verify on the real artifact through the declared route. Do not invent a check.
