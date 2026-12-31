---
name: qa
description: "Qualify integrated customer journeys, UX and visual UI through the real declared target; validate existing evidence and run only missing proof."
allowed-tools: []
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [QA, customer journey, user flow, visual QA, integrated qualification, runtime proof]
    version: 1.1.0
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion]
    phone_capable: false
---

# QA

PRIMARY_DELIVERABLE: Integrated user-journey evidence; UI/UX findings; exact receipt and test integrity; or a contract-matching test for an explicitly test-only request.
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: Runtime QA has exact evidence against frozen criteria; test-only authoring has a contract-matching test and truthful red/green status.

QA is the final product-level proof, after scoped implementation and Review of the candidate. It checks customer journeys across features, not the already-proven individual components. Verify frozen acceptance/test hashes, exact integrated candidate tree and artifact, target/runner, fixture, exits, case coverage and trusted Gate receipts; flag gaps and invalid tests. A matching trusted receipt is reused, not rerun. Run only evidence that is missing, stale, incomplete, inadequately scoped or invalidated by candidate changes. Arcane is the scheduler, not a semantic reviewer.

For a test-authoring-only request, follow `Test-only authoring` in `references/manual.md`: tests only, for native, backend, & web targets; ordinary execution and reporting below stay unchanged. Skill-creation workflow belongs to the host's skill-creator capability; `references/skill-evaluation.md` covers only QA-specific evaluation.

1. For runtime QA, read and reuse the project QA contract. For test-only authoring, discover the repository's test runner and conventions; no browser harness is required.
   EXECUTOR:
     semantic: required
     capabilities:
       - source-read
2. Freeze acceptance criteria plus only observables relevant to the failure surface. Record revision and environment when reproducibility needs it; route, viewport, selector, state, & fixture apply only when implicated.
   EXECUTOR:
     semantic: required
     capabilities:
       - repository-truth-read
       - source-read
3. Select the surface and check authorization before execution. For a migrated desktop app, use its declared external Go journeys to drive the private dev entry through `right-ctl`. Record observed UI and persisted effects. Separate UX journey outcomes from rendered UI evidence; inspect affected states against frozen visual criteria. A screenshot existing is not visual approval. An unqualified or unmigrated route is blocked. For web-only products use the repository's declared Go checks and browser control through `right-ctl` when interaction is needed. Keep package checks independent of release approval. Physical checks require the named OS surface and authorization, and use the installed app only. Test-only requests author tests using the repository's runner without repairing product code or launching a live journey.
   EXECUTOR:
     semantic: conditional
     capabilities:
       - process-exec
       - source-read
4. Record each case as pass, fail, blocked or not run with actual versus expected evidence. Check cleanup and owner-state boundaries. Stop before an unauthorized effect. For test-only authoring, use the manual's test report.
   EXECUTOR:
     semantic: forbidden
     capabilities:
       - source-read
       - artifact-write

Desktop QA and release are independent. Keep private QA entry points out of shipped artifacts. Read `references/manual.md` for selection, safety, evidence and test-only authoring. Use `references/quality-observations.md` for imported coverage, duplication or mutation reports; unavailable measurements remain unknown.

## Boundaries
- QA owns UX flow and visual evidence (use the existing Audit Visual procedure as a scoped internal method; explicit legacy invocation stays compatible). Designer owns qualitative design intent and critique. The deterministic runner decides executable pass/fail; semantic judgment is reserved for non-executable acceptance. See the Test proof method for receipt semantics and Audit for historical coverage. In a compact projection read `references/internal/test/procedure.md` and `references/internal/audit-visual/procedure.md`; in the installed library read the sibling Test and Audit Visual SKILL.md. A missing required procedure is unavailable, not permission to invent one.
- Run only the declared surface and cases. Drive desktop UI journeys through right-ctl on the private dev entry. If unavailable, mark blocked. Keep installed smoke separate.
- Use headless interaction by default. Physical interaction is limited to an authorized OS-specific surface, such as a file dialog, device, hotkey, installer or tray. Never capture unrelated windows or desktop contents.
- Package checks verify artifact exclusions without authorizing publication. QA results do not alone authorize release. Missing or failed required QA prevents completion/merge under the approved workflow; release remains separate.
