# Test quality

Loaded by Test's test-first method when a test passes too easily, when a legacy area has no tests, or before a slice's
tests are reported. A test is evidence only if it can fail for the reason it names.

## The red must be the right red

A first run counts as red only when it fails on the assertion that encodes the behaviour. A failure
from a missing import, a syntax error, an unbuilt fixture or a wrong path is a broken harness: fix
the harness and run again before writing any production code. A test that passes on first run
tests something that already holds, or nothing. Find out which before going on.

## Which test proves a criterion

Prove a criterion at the lowest layer that genuinely reproduces it, using the existing test runner
and public interface; prefer a suitable existing check. A focused integration test can cover real
boundaries, failure paths, timeouts and races. An installed or declared app journey is required for
wiring, packaging, OS behavior or the user-visible surface. A project-specific E2E-only rule still
controls its own scope. The repository's own test rule comes before this list.

One journey may prove several criteria, and one negative case may guard several past failures. The
plan maps criteria to tests, many to many. Add a test only for a criterion or a credible failure
that no existing test would catch. Boundary and invalid-input cases belong where the contract names
them, not by default.

A mock never stands in for the behaviour being claimed. A test for a critical criterion is shown
failing on the defect it guards. A change that removes tests names what still covers their criteria.

## Tests that prove nothing

Each of these is a finding in review and is not reported as coverage.

- The assertion restates the implementation: the expected value is computed by the same function,
  or copied from its output without being checked against the requirement.
- The only assertion is that a mock was called, or that nothing threw.
- The system under test or required integration boundary is replaced by a mock. No mock is proof.
- The fixture is special-cased in production code so that the test passes.
- The test depends on run order, wall-clock time, a random seed it does not fix, or a shared
  resource another test also writes.
- A snapshot accepted without reading it, or a snapshot so large that no reviewer will.
- An assertion loosened, a case skipped or a timeout widened in the same change as the code it
  covers, with no reason the task names.

## Doubles

Use the actual collaborator and disposable test data for evidence. A project that permits a double
for development still requires a real independent check of the boundary before claiming proof; a
project-wide no-mocks rule takes precedence. Never replace the behavior being tested. A synthetic
input is not a fake production implementation.

## Legacy code with no tests

Before changing it, write characterization tests that record what it does now, including behaviour
that looks wrong. They protect the change; they are not the specification. A recorded behaviour that
contradicts the contract is reported, and changed only when the task says so.

## When there is no cheap test

A changed observable behavior or frozen test-first obligation requires red. No fast path means not-run with reason & hold dependent implementation until observed. Only an explicitly observation-only criterion without behavioral change goes directly to real artifact verification. Do not write a test that cannot fail in order to have
one.

## Reporting

Name each test with the behaviour it encodes and its state: `pass`, `fail`, `blocked` or `not-run`.
A test that needs a Rust build in a managed repository is `not-run` until the integrated test-only batch. Required red holds implementation until observed. Never report an unobserved failure.

## Authoring safety and source-derived cases

Do not silently choose or install a framework when the declared infrastructure is absent; report the
discovered project CI/runner command and hold if it cannot execute. Do not snapshot unreviewed output.
When a testability seam is needed, route it to Architect rather than weakening the boundary. Compare
performance only with a named baseline, and record sanitizer wiring when it is part of the criterion.
Use a `TARGET` / `BOUNDARY` report: target behavior, boundary exercised, expected result, observed
result, runner, revision and evidence. Generate deterministic cases from independent approved machine contracts and authoritative approved tables or schemas. Production interfaces and graph may locate the executable boundary or provide input candidates, not expected correctness. Freeze source, inputs and expected artifact; hold unsupported typed cases rather than generate a guessed assertion. Characterization records what exists; they do not prove it is
correct against intent.

## Test-only authoring

For one named behavior, including a regression, edge case, property/fuzz case, invariant, trace,
performance budget, or race check, write tests only; do not diagnose or repair product code. First
read the actual runner manifest and CI command, then inspect nearby tests for location, naming,
fixtures, factories, mocks and assertion style. Reuse their seams. If infrastructure is absent,
state that fact and propose the smallest addition; never install a framework silently.

Name the failure mode, relevant boundaries, and input or state a careless implementation would
mishandle. Choose shape from that failure mode: unit, integration, property, fuzz, invariant,
trace, performance budget, or race. Author one named target at a time. If a product-code seam or
refactor is needed, report it to Architect; Debug owns diagnosis and repair. Coverage is a
byproduct, not the contract.

For each authoring task report these fields exactly:

```text
TARGET:    <one named behavior>
RUNNER:    <discovered command>
LOCATION:  <test path, following repository convention>
CONTRACT:  <failure mode and relevant boundaries>
SHAPE:     <unit | integration | property | fuzz | invariant | trace | perf-budget | race | other>
RED:       <actual failure, or why it was not practical>
GREEN:     <actual pass, or not run with reason>
BOUNDARY:  <test only; product repair is outside this authoring task>
```

Retain actual failing assertion/output where red is practical, then actual passing output on the
corrected candidate. Never claim red or green without observed results. This report is test-only;
runtime QA keeps its existing acceptance and evidence contract.

## Acceptance evidence

Freeze the literal expected observable result, including names/counts/values where specified.
Report actual versus expected with the exact command/runner. No invented check or mock proof
may substitute for the real required boundary. Follow project-specific QA routes and E2E-only
constraints. No scratch compile or proxy host pass qualifies.

Do not invent a red. Require the intended behavioral failure, not a harness/import/setup error.
A first-run pass is not a red. Without a red, a passing characterization is not demonstrated regression protection.
For historical replay, freeze the denominator before scoring, retain every blocked incident &
attach results on broken, fixed and current revisions. Prove enforcement separately.
