# QA manual

## Scope

QA covers behavioral evidence, declared journeys, package exclusions and test-only authoring. Audit Visual owns rendered-state coverage, Designer owns qualitative judgment, and Oracle owns independent assurance.

## Test-only authoring

Use this branch when the requested result is a test for one named behavior, including a
regression test, edge-case test, property/fuzz test, invariant, trace assertion, performance
budget, or race check. It applies to native, backend, and web code; a browser is needed only when
the contract is observable only through browser behavior. Write tests only. Do not diagnose or
repair the implementation under test.

Before authoring, discover the target repository's actual test shape:

- Read the runner manifest/configuration and relevant CI invocation; report the command actually
  used rather than guessing from language or framework.
- Inspect a few nearby tests to match location, naming, fixtures/factories, mocks, and assertion
  style. Reuse existing fixtures and boundary seams.
- If no test infrastructure exists, state that fact and propose the smallest suitable addition;
  do not silently choose or install a framework.

Author against one named target at a time. If a test needs a product-code seam or refactor, report
the testability defect and route design to Architect. If evidence shows the behavior is wrong,
Debugger owns diagnosis and repair; this branch may provide the reproducing test as its starting
artifact.

Name the behavioral contract before writing assertions: observable failure modes, relevant
boundaries, and the input or state a careless implementation would mishandle. Reject a test that
only proves the target runs, and do not snapshot unreviewed current output. Keep each test focused
on one behavior. Coverage is a byproduct, not the contract.

Choose test shape from the failure mode; a unit test is a useful default, not a requirement. Use a
property test for a large input space, a fuzz seed/corpus for parser or input-driven crashes, an
invariant check for persistent or relational state, a trace assertion for a multi-step flow, a
performance budget only against a named repeatable baseline, and a race detector for concurrency
failures. Wire memory-safety checks to the repository's sanitizer or leak-check CI when applicable.
Use integration or browser assertions when the contract crosses those boundaries. Do not add every
shape or force a nondeterministic test where a reliable contract cannot be observed.

Where practical, run the test against broken or absent behavior first, retain the actual failing
assertion/output, then run it against the corrected or already-fixed behavior and retain actual
passing output. If red is impractical because the fix already shipped or needed infrastructure is
unavailable, say why and what would make the red run possible. Never claim red/green without both
observed results. A failed test may expose a testability seam or a product defect; leave product
repair to the user or `/debugger`.

For test-only authoring, report:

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

This report is for test-authoring tasks. Runtime QA keeps its existing acceptance, evidence,
reporting, and cleanup method below.

## Select the surface

Read the repository's QA contract and current journey declarations. Record exact cases, revision, host, fixture, expected observations and permitted effects. Use the smallest check that can observe the contract.

- **Migrated desktop or Tauri:** Drive the private dev entry using the repository's external Go journeys and `right-ctl`. The control tool supplies eyes and hands. The tester grades UI observations and persisted effects. Open, drive, restart only when needed, and close the owned session using the declared commands. Check restoration and process cleanup.
- **Unmigrated or unqualified desktop:** Report blocked with the missing entry, case or host proof. Do not choose a retired runner, a dev server or a browser mock. Do not silently drop the case.
- **Web only:** Use the repository's Go HTTP and browser journeys. Drive browser interactions through the declared `right-ctl` browser surface when required. Assert observable responses, rendered state and effects. Keep the owned browser and server lifecycle bounded and verify cleanup.
- **Physical surface:** Use the installed app only for an explicitly authorized OS interaction, such as a native dialog, device, hotkey, installer or tray. Capture only the relevant surface. If headless observation cannot establish the result and physical access is unauthorized, report blocked.
- **Package:** Check actual artifact contents and build inputs for private QA exclusion using the repository's required package checks. Record the artifact and result. Publication requires the owner's separate decision.
- **Unauthorized effects:** Stop before live sends, payments, credentials, owner data mutation or publication. Use disposable data and credentials where permitted. If a safe isolated path cannot prove the case, report blocked.

## Evidence & cleanup

Record actual versus expected, case ID, host, revision, evidence and cleanup for each pass, fail, blocked or not-run case. A missing fixture, wrong host, controller loss, failed reset or incomplete cleanup cannot pass. Before mutation, prove identity, artifact, permissions and isolated data. Batch compatible cases only with disjoint leases, and verify each leaf and cleanup. Check owner-state boundaries independently where the product can touch persistent state. Never log secrets. A successful build alone does not qualify a journey.

A QA report informs the owner. Release admission is independent of QA outcomes. For visual audit coverage, refer to Audit Visual. For qualitative design judgment, refer to Designer.

## Machine-State Boundary (added 2026-08-10 after the SampleApp route-contamination escape)

**Green tests plus clean source do not certify machine state.** A production defect escaped an
audit because the audit inspected final source and fresh test behavior while the actual poison
lived in persistent machine state outside the repo: an intermediate test had written a fake
`two/cpu_only` route into the app's real `recognition-route.json` under the production app-data
directory, and the shipped build then loaded CPU instead of DML. Source passed; the machine was
poisoned. Neither layer could see it structurally: the audit never diffed app-data, and Arcane
maps subprocess file writes to `effect: null` by design (a command string is not a path).

Therefore, when QA/auditing any change whose tests can touch runtime-loaded state:

1. **Enumerate the state surface first.** Before judging tests, list every path the product reads
   at runtime outside the repo — app-data directories, config files, caches, registries,
   env-pointed dirs (`HR_APP_DATA_DIR` and kin). The product's own config-loading code is the
   authority for this list, not the test suite.
2. **Diff production state across the test run.** Mechanical: `legion state snapshot --path
   <app-data> --out before.json` before tests, `legion state verify --snapshot before.json`
   after — nonzero exit names every delta. ANY delta under a production path caused by a test run
   is a finding — `fail`, not a note — regardless of whether the final test code uses mocks. The
   contaminating test may no longer exist; its residue does.
3. **Isolation is proven, not read.** "The committed test uses a mock persister" is evidence about
   source, not about the machine. If QA cannot observe the state surface (no snapshot exists,
   paths unknown), the verdict for state safety is `unknown` — never `pass` inferred from mock
   usage in final source.
4. **Treat synthetic entries in production logs/stores as boundary-breach evidence.** A calibration
   log or route store containing values only a test would produce (`one`, `two`, fixture ids) is
   proof a test crossed the boundary at some point, even if the current suite is clean.

## Boundaries
- QA provides evidence for independent judgment.
- Use only the named authorized surface. Physical interaction is reserved for OS-specific behavior on the installed app.
- Keep screenshots limited to the app surface. Never capture unrelated windows or browser chrome.
