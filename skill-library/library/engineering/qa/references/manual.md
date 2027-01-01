# QA manual

## Scope

QA owns integrated UX journeys, rendered UI evidence, package exclusions and test-only authoring. The Audit Visual procedure is a scoped internal method for reconciliation of rendered-state evidence, not a second QA stage. Designer owns qualitative judgment; Review owns the integration decision, with Oracle independent assurance. Read-only Audit consumes qualified QA evidence rather than launching journeys.

QA is app-agnostic. Every consuming app's AGENTS and declared qualification contract must identify the ordinary "qualify and close" path: the actual required check layer, declared entry/surface, pinned artifacts and Gate workspaces, test-profile isolation, authorized host and fixture, runner commands and receipt admission. That contract applies even when no slash skill is loaded. Reuse the shared RightKit standard, not an app-specific replacement runner or guess at obsolete instructions. If the declared contract conflicts with the owner decision or the actual runner, refuse the affected journey and name the contract or setup repair before closing anything.

When a backlog contains issues reported coded but awaiting qualification, freeze the issue and acceptance-leaf IDs and classify each by the actual proof layer. Workorder specifies the component/contract checks (unit or deterministic preflight, integration for API, payload or state behavior); the approved mechanical runner executes them and Review validates their receipts. QA handles the integrated user-visible and end-to-end workflow proof. Split issues that require more than one layer; do not use a journey as a substitute for a failing component check. A single journey may prove several issues via distinct named assertions, but every leaf needs its own expected outcome, target and receipt or an explicit hold. Never start child agents, write product fixes or close an issue from a coded label alone. Respect existing project caps; if a cap prevents coverage, flag it for the owner rather than dropping cases or silently widening the cap. A genuinely platform-independent component or integration leaf may be eligible on Linux under the app's required check route; retain and validate that exact result. It cannot prove a separate macOS, Windows, iOS, native UI or two-device leaf. Native or physical proof remains held until the declared host, exact artifact, safe fixture and specific required authorization are present; independent lower-layer work need not wait.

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

- **Migrated desktop or Tauri:** Drive the private dev entry using the repository's external Go journeys and `right-ctl`. The control tool supplies eyes and hands. The tester grades UI observations and persisted effects. Open, drive, restart only when needed, and close the owned isolated session using the admitted runner below. Check fixture baseline, noninterference and process cleanup.
- **Unmigrated or unqualified desktop:** Report blocked with the missing entry, case or host proof. Do not choose a retired runner, a dev server or a browser mock. Do not silently drop the case.
- **Web only:** Use the repository's Go HTTP and browser journeys. Drive browser interactions through the declared `right-ctl` browser surface when required. Assert observable responses, rendered state and effects. Keep the owned browser and server lifecycle bounded and verify cleanup.
- **Physical surface:** Use the actual installed artifact only for an explicitly authorized OS interaction, such as a native dialog, device, hotkey, installer or tray, on the named host and exact artifact. Capture only the relevant surface and preserve isolation; a foreground action needs the owner's authorization for its time. Keep physical installed-product proof distinct from a managed native/dev session. Do not use an installed app to substitute for an unavailable private dev route. A managed native receipt that reports `app_build_not_checked` cannot establish the app build. If headless observation cannot establish the result and physical access is unauthorized, report blocked.
- **Package:** Check actual artifact contents and build inputs for private QA exclusion using the repository's required package checks. Record the artifact and result. Publication requires the owner's separate decision.
- **Unauthorized effects:** Stop before live sends, payments, credentials, owner data access or mutation, or publication. OD-54 applies to read-only journeys too. Use a separate synthetic test profile and disposable credentials; no live profile or production service session may be a QA input. If a safe isolated path cannot prove the case, report blocked.

## Admit and run declared journeys

Reuse an exact trusted existing receipt first (the check does not rerun the journey). Before any new launch, freeze the target revision, declared surfaces, selected leaves, required hosts and fixture; prove an independent test profile and all service state roots as described below. A surface label is not evidence: select the actual declared dev, engine, native, mobile, web, package or SDK route; `installed` is not a valid shared journey surface. Do not bulk relabel a manifest to make it pass.

Use the project's documented stored `qa-journeys` runner and the Gate route for the required workspaces. The runner consumes stored binaries; it does not build the app. With the exact clean app revision, known workspace names and fresh private evidence paths outside the checkout, use the shared RightKit runner sequence (derive placeholders from the project; do not guess them):

- `qa-journeys check --root DIR` validates journey declarations and mappings. A declaration alone is coverage still owed.
- `gate stored DIR --commit SHA --to build --workspace ID` yields the exact Gate output record. Store it outside the app. If outputs are absent, only obtain them using the separately authorized Gate build route; otherwise mark blocked. No raw compilation, direct Go test run, old runner or browser substitute for a refused journey.
- `qa-journeys run --root DIR --commit SHA --stored QA_RECORD --stored DEV_RECORD --stored TOOLS_RECORD --out NEWDIR --id CASE`. Supply the test-program record first, then the required app and controller records; a non-desktop case may need only the test-program record. For desktop, the private dev entry and `right-ctl` must match the declared programs and exact receipt (the controller may be from a different pinned repository/revision). Select only the authorized case; external, physical, manual and foreground runs need the exact leaf and separate authorization. Use the declared app test opt-in.
- Inspect `result.json` and the redacted per-program evidence. On the host of the run, use `qa-journeys verify RESULT --root DIR --stored QA_RECORD --stored DEV_RECORD --stored TOOLS_RECORD` with the same required records. Verify reads the result and rebinds it to the clean checkout and stored programs; it does not launch a journey. Verify the selected leaf set, candidate, artifact, host and scope, not just the process exit. The finished passing receipt covers only its exact selected and independently observed outcomes.

An invalid manifest, unqualified target, missing fixture/profile, missing stored program or refusal is **blocked**. Preserve named gaps and the runner's exact refusal; do not invoke the Go test binary directly or choose another runner. When a valid run observes the wrong result, record failure; a skipped or missing test is not-run, never pass. A program failure, incomplete close or cleanup invalidates the run even when a constituent assertion passed. Refuse a zero-case or mismatched receipt. Matching trusted evidence is not rerun just to obtain a second status; rerun only the affected missing, stale, inadequate or invalidated checks.

### Admission examples (not proof)

- Valid manifest, exact Gate-stored test/dev/controller records, proven isolated synthetic profile, authorized host and selected leaf: ready for the declared runner, not passed until verified.
- Invalid surface or refused manifest: blocked before launch (no direct Go test program workaround).
- Missing dedicated profile, wrong service root, live credentials or pending unverified recovery: blocked, including read-only journeys.
- Platform-independent lower-layer check on an eligible Linux host: assess its exact receipt; no native parity.
- Physical native leaf lacking the specific foreground/host approval or exact artifact: held while unrelated eligible checks continue. No visible app launch or substitute route.

## Evidence & cleanup

Record actual versus expected, issue/leaf and case ID, host, revision and artifact identity, manifest/runner and receipt, evidence and cleanup for each pass, fail, blocked or not-run case. A missing fixture, wrong host, controller loss, failed reset or incomplete cleanup cannot pass. Before any journey launch or profile access, prove identity, artifact, permissions and isolated data. Batch compatible cases only with disjoint leases, and verify each leaf and cleanup. Check owner-state noninterference through the trusted isolation runner. Never log secrets or real profile contents. A successful build alone does not qualify a journey.

A QA report informs Review's integration decision. Missing or failed required QA prevents completion and merge; a matching accepted QA receipt does not alone authorize release or publication. Use the internal Audit Visual procedure to reconcile captured UI states against the frozen matrix, not to trigger another review or capture live owner data. For qualitative design judgment, refer to Designer.

## Machine-state boundary (OD-54)

Green tests plus clean source do not certify machine state. A previous audit missed residue written by a test into production app-data. Require the following before a new journey:

1. **Separate test profile on the real app and engine.** Enumerate every state consumer from the product's configuration and startup code, including app-data, config, caches, registries, service and helper roots, and environment-directed directories. The test profile must isolate every participating service (including engine, gateway, memory and UI where applicable), credential namespace, account and external effect. It uses synthetic data and disposable accounts; no mock or forced screen may replace the real behavior. The profile must be excluded from the shipped product.
2. **Fail closed before launch.** Prove the test app, engine and helper identities and dedicated test roots, authorized fixture, exact Gate outputs and cleanup mechanism. Never attach a journey to the live profile, even if the existing tests are read-only. A copy of real data is exceptional, permitted only when the owner explicitly authorizes that particular run, on a separate copy with verified restore where required. Never write the live profile. Missing isolation, recovery pending or unverified state holds the case. Do not inspect, delete, copy, restore or otherwise touch the owner's live contents as a workaround; the responsible recovery owner must resolve pending state or supply a clearly isolated alternative.
3. **Prove noninterference.** Use the declared trusted isolation runner's scratch/test roots, owner-root comparison and independent cleanup receipt. Verify the named fixture baseline before each case and the reset/close outcome. Check that no owner-state changes are reported; do not read or expose owner profile contents or production logs. A reported test-caused production change is a failure, not a note. An unproven owner-state boundary is blocked, never pass inferred from source or an absence of live processes.
4. **Respect existing evidence.** An independently authorized, sanitized historical receipt showing prior contamination is boundary-breach evidence, but does not authorize another run or inspection of production data. Preserve the named failure, stop affected work and report the recovery blocker.

## Boundaries
- QA provides evidence for independent judgment.
- Use only the named authorized surface. Physical interaction is reserved for OS-specific behavior on the installed app.
- Keep screenshots limited to the app surface. Never capture unrelated windows or browser chrome.
