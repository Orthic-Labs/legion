# Test: test-first implementation method

Test supplies this method to Workorder for code changes where applicable, using frozen pre-implementation acceptance. This is not independent qualification;
keep worker evidence separate. Invoke Test, not a separate TDD skill. A separately authorized test author writes and runs the check; the implementer does not invent the expected result or silently substitute a runner.

1. Pick ONE behavior from the slice. First reuse a focused public-interface test at the lowest layer that genuinely reproduces the behavior, subject to project-specific rules (including E2E-only). Add a new test only when existing tests cannot distinguish the defect. Test behavior, not implementation: literal expected results for the positive case and relevant negative/boundary/unchanged case.
2. **Red**: the separately authorized test author writes the test and runs only it through the project-approved runner (using the project-approved language and runner). It must fail for the expected reason, not an import or syntax error. Note the command, its exit status and the failing assertion in the slice record. If an authoritative schema/table/enum or real public interface can deterministically generate cases, freeze that source, input and expected artifact; do not invent expected values.
3. **Green**: the implementation worker owns the smallest code that passes; Test does not implement product changes. The worker runs the same check again and records its receipt outside Test's authoring evidence.
4. **Refactor**: the implementation worker refactors only what it touched and runs the same check again; Test records the resulting evidence without certifying the worker's repair.
5. Repeat per behavior. Bind the frozen test hash, base revision and observed red (or not-run with exact reason) to the implementation leaf before code changes. Record the observed checks (including not-run/blocked); pass the frozen candidate to the independent mechanical runner under the project-required check route; QA owns integrated UX/UI and Review owns acceptance/merge. A retired or replaced check keeps a restore reference and remains unproven until restored or equivalently replaced. `legion verify` is optional when explicitly selected, not an automatic ladder.

In a managed repository, commands that need compilation follow the declared Gate route and single build lane, never a scratch compile or raw build/test that bypasses it. Write tests requiring the integrated build first; pending runs are not-run, never claimed as red. Run permitted focused compile-free checks directly; do not poll a queued build. A failing test is reported, never changed: change a test only when the task names it.

A first-run pass is not red: check whether the behavior already holds or the assertion is weak. An import/setup failure is not red. No mock proves the real behavior: `test-quality.md` (right red, which test proves a criterion, doubles, legacy code).

No cheap test path (layout, infrastructure, an exploratory spike)? Record why red is not-run and verify on the real artifact through the declared route. Do not invent a check.
