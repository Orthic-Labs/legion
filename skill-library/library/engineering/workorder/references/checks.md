# Checks by language and moment

Read by Workorder and Verify. One rule for every language: each change gets the
fastest real check its toolchain allows, at the moment of the change. A check that needs a heavy
build runs at the earliest point the build system admits. Nothing is reported green that did not
run.

Outside Orthic use the project-approved runner, including for Go. Gate and broker requirements apply only where mandated. For example, an unmanaged Go project may authorize `go vet` & `go test -count=1` through its own workflow. The authorized inline owner runs each applicable column when no delegation is involved.

Select by test language. Orthic uses the Go row for every product language, including Rust. Other language rows are historical examples outside Orthic unless Adrian records a precise per-app exception. Managed Rust product timing below also governs Go checks against Rust. The integration owner submits one broker job per compatible test-only batch through Gate. A changed observable behavior or frozen test-first obligation requires red. No fast path means not-run with reason & hold dependent implementation until observed. Only an explicitly observation-only criterion without behavioral change goes directly to real artifact verification.

| Language | At the edit | Before the slice's commit | After a group of slices | At delivery |
| --- | --- | --- | --- | --- |
| Go in Orthic | static formatting/lint evidence as permitted | Gate broker job for required red. Hold implementation until observed | the authorized integration owner runs the declared Go workspace checks | the authorized integration owner runs the built binary's journey |
| Python | lint and compile the file | the module's tests | the repository's contract and budget checks | the command runs for real |
| TypeScript | lint the file | type check, the file's tests | the full tests | the built app runs the journey |
| Rust in a managed repository | format check and the static (Class A) checks | Test first. Required red pending or not-run holds implementation | one admitted job through the broker; never polled | qualification on the exact commit, then the installed build |
| Documentation only | the documentation and contract checks | the same | the same | no build |

`legion verify` runs the commands the repository declares for the task's depth. This table says what to
expect at each moment; the repository's own rules file wins where it differs. Where a shell hook
refuses one of these commands, report the refusal and never route around it.

## Who runs what

- Workers and implementers are edit-only for delivery checks. They run no build, test, type check,
  lint, install or journey as delivery proof.
- A delegated worker is edit-only. It runs no build, test, type check or lint: those read files
  other workers are changing, so the result would describe no tree anyone can name.
- The authorized integration owner runs the approved Gate/runner on the primary checkout after a
  group returns, then runs delivery journeys. Only that run is delivery evidence.

## Rust products managed by Gate

A Rust compile goes through the broker as the repository's gate rules say; no Rust build runs per
slice. Freeze tests first. If required red needs a managed job, the integration owner submits the test-only batch. Hold each dependent implementation until its expected failure is observed. Only then edit product code, check Class A & commit. When a dependency level of slices is
committed, the integration owner submits one job for the group, and work continues on the next
ready slices while it queues. A failed job stops only the slices that depend on it, and the
after-failure record (`legion task after-failure`) comes before the next submission. Class A is static
evidence only. A job that is queued, running or testing is pending, never a pass.

Late compile feedback is paid for in design. Keep logic in small crates with few dependencies, so a
slice touches few crates. Keep pure logic apart from input and output. Let types carry the
invariants. For Orthic, drive the real Rust product from Go through its supported public interface. Existing non-Go results remain unverified without an exact owner decision.
A broker failure that a static rule could have caught adds that rule to Class A.
