# Checks by language and moment

Read by Workorder and Verify. One rule for every language: each change gets the
fastest real check its toolchain allows, at the moment of the change. A check that needs a heavy
build runs at the earliest point the build system admits. Nothing is reported green that did not
run.

The following historical language examples describe timing, not authorization. Canonical Test governs all test methods. Orthic projects use Go-only tests unless the owner personally records the precise per-app exception; all compile/test commands are subject to the approved Gate/runner, never a raw bypass.

| Language | At the edit | Before the slice's commit | After a group of slices | At delivery |
| --- | --- | --- | --- | --- |
| Go | `gofmt -l`, `go vet` on the package | `go build ./...`, `go test -count=1` on the changed packages | vet and tests of every Go workspace the repository declares | the built binary runs the user's journey |
| Python | lint and compile the file | the module's tests | the repository's contract and budget checks | the command runs for real |
| TypeScript | lint the file | type check, the file's tests | the full tests | the built app runs the journey |
| Rust in a managed repository | format check and the static (Class A) checks | Class A for the slice; tests written first, their red reported `not-run`; local commit | one admitted job through the broker; never polled | qualification on the exact commit, then the installed build |
| Documentation only | the documentation and contract checks | the same | the same | no build |

`legion verify` runs the commands the repository declares for the task's depth. This table says what to
expect at each moment; the repository's own rules file wins where it differs. Where a shell hook
refuses one of these commands, report the refusal and never route around it.

## Who runs what

- Inline work: the agent runs every column itself, slice by slice.
- A delegated worker is edit-only. It runs no build, test, type check or lint: those read files
  other workers are changing, so the result would describe no tree anyone can name.
- The integration owner runs `legion verify` on the primary checkout when the workers of a group have
  returned: after each group, never once at the end. Only that run is evidence.

## Rust in a managed repository

A Rust compile goes through the broker as the repository's gate rules say; no Rust build runs per
slice. The loop is: edit, Class A, local commit, next slice. When a dependency level of slices is
committed, the integration owner submits one job for the group, and work continues on the next
ready slices while it queues. A failed job stops only the slices that depend on it, and the
after-failure record (`legion task after-failure`) comes before the next submission. Class A is static
evidence only. A job that is queued, running or testing is pending, never a pass.

Late compile feedback is paid for in design. Keep logic in small crates with few dependencies, so a
slice touches few crates. Keep pure logic apart from input and output. Let types carry the
invariants. Test at a crate's public interface, and keep integration tests in few test binaries.
A broker failure that a static rule could have caught adds that rule to Class A.
