# Test quality

Loaded by `tdd` when a test passes too easily, when a legacy area has no tests, or before a slice's
tests are reported. A test is evidence only if it can fail for the reason it names.

## The red must be the right red

A first run counts as red only when it fails on the assertion that encodes the behaviour. A failure
from a missing import, a syntax error, an unbuilt fixture or a wrong path is a broken harness: fix
the harness and run again before writing any production code. A test that passes on first run
tests something that already holds, or nothing. Find out which before going on.

## What one test covers

For each behaviour in the slice write the case that should work, the boundary (empty, one, maximum,
just past maximum), and the invalid input with the error the contract names. Where the code has an
effect, add the failure case: the effect fails, times out or is repeated, and the state afterwards
is the one the contract promises.

## Tests that prove nothing

Each of these is a finding in review and is not reported as coverage.

- The assertion restates the implementation: the expected value is computed by the same function,
  or copied from its output without being checked against the requirement.
- The only assertion is that a mock was called, or that nothing threw.
- The system under test is replaced by a mock. Replace only what is outside it: network, clock,
  filesystem, another service.
- The fixture is special-cased in production code so that the test passes.
- The test depends on run order, wall-clock time, a random seed it does not fix, or a shared
  resource another test also writes.
- A snapshot accepted without reading it, or a snapshot so large that no reviewer will.
- An assertion loosened, a case skipped or a timeout widened in the same change as the code it
  covers, with no reason the task names.

## Doubles

Prefer the real collaborator when it is fast and deterministic, then a fake with real behaviour (an
in-memory store), then a stub. A double must fail the way the real thing fails; a fake that can
never return an error hides every error path. When a boundary is doubled, one test at the
integration level exercises the real boundary.

## Legacy code with no tests

Before changing it, write characterization tests that record what it does now, including behaviour
that looks wrong. They protect the change; they are not the specification. A recorded behaviour that
contradicts the contract is reported, and changed only when the task says so.

## When there is no cheap test

Layout, infrastructure and exploratory work may have no fast test path. Say so, and verify by
running the real artifact (`legion:verify`). Do not write a test that cannot fail in order to have
one.

## Reporting

Name each test with the behaviour it encodes and its state: `pass`, `fail`, `blocked` or `not-run`.
A test that needs a Rust build in a managed repository is `not-run` until the integrated batch. Never
report a red that was not observed.
