---
name: tdd
description: Red-green-refactor one behavior at a time when a fast local test path exists.
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [implement feature, fix bug, test first]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: [legion verify]
    phone_capable: false
---
# tdd: one behavior at a time

1. Pick ONE behavior from the slice. First look for an existing journey or public-interface test to extend; a new test only when none can carry it. Test through the public interface with literal expected values: test behavior, not implementation.
2. **Red**: write the test and run only it (for example `python -m pytest path::test -q`, `pnpm exec vitest run <file> -t "<name>"`, `go test ./pkg -run TestX`, `cargo test name`). It must fail for the expected reason, not an import or syntax error. Note the command, its exit status and the failing assertion in the slice record.
3. **Green**: the smallest code that passes. Run it again.
4. **Refactor**: only what you touched; run it again.
5. Repeat per behavior. At the end of the slice: `legion verify`.

In a managed repository, a command that compiles Rust goes through the broker, whatever its rung; admit it as the repository's rules say and never poll it. Write the tests that need a Rust build first and run them in the integrated batch; until then their red is `not-run`, never claimed. Every other test runs at once: see it fail before the code and pass after it. A failing test is reported, never changed: change a test only when the task names it.

A test that passes on first run, asserts only that a mock was called, or fails for the wrong reason proves nothing: `references/test-quality.md` (right red, which test proves a criterion, doubles, legacy code).

No cheap test path (layout, infrastructure, an exploratory spike)? Say so and verify by running the real artifact instead (`legion:verify`).
