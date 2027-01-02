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

PRIMARY_DELIVERABLE: Integrated user-journey evidence; UI/UX findings; exact receipt and test integrity.
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: Runtime QA has exact evidence against frozen criteria.

QA is final product-level proof after implementation and Review: integrated journeys, not previously proven components. Freeze backlog issue/leaf IDs and classify proof by layer: Test supplies component and integration checks; Workorder freezes them and the mechanical runner executes them; QA owns integrated journeys and rendered UI. Map each leaf to a named check or hold; share journeys with named assertions. No child-agent fanout or one journey per issue. Verify frozen acceptance/test hashes, exact integrated candidate tree and artifact, target/runner, fixture, exits, case coverage and trusted Gate receipts; flag gaps and invalid tests. A matching trusted receipt is reused, not rerun. Run only evidence that is missing, stale, incomplete, inadequately scoped or invalidated by candidate changes. Arcane is the scheduler, not a semantic reviewer.

For test-only authoring, component tests and legacy suites, use canonical Test, not QA. Skill-creation workflow belongs to the host skill-creator; `references/skill-evaluation.md` covers only QA-specific evaluation.

1. For runtime QA, read the consumer app's AGENTS and declared qualification contract; they must define the app-agnostic RightKit qualification path for "qualify and close", even when no slash skill was loaded. This skill supplements that contract and grants no permission. Missing, contradictory or undeclared prerequisites are held, never guessed.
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
3. Select the declared surface and check authorization before execution. OD-54: every product journey uses the real app and engine on a proven separate test profile with synthetic data and disposable accounts; even read-only journeys must never attach to the live profile. Real-data copies are permitted only for the specifically owner-authorized run. For a migrated desktop app, use its declared external Go journeys and private dev entry through `right-ctl`, following the stored-runner and Gate receipt admission in `references/manual.md`. Require `qa-journeys check` before launch, exact Gate-stored artifacts for `qa-journeys run`, and `qa-journeys verify` for the resulting receipt. Do not bypass a refused manifest or runner with direct execution of its Go test program. Missing isolation, artifact or route is blocked. Separate UX observations from rendered UI evidence; inspect affected states against frozen criteria. A screenshot existing is not visual approval. Web-only products use declared Go checks and `right-ctl` browser control where required. Authorized physical installed-product checks are a separate exact artifact/OS proof, never a substitute for the private dev entry.
   EXECUTOR:
     semantic: conditional
     capabilities:
       - process-exec
       - source-read
4. Record each case as pass, fail, blocked or not run with actual versus expected evidence. Check cleanup and owner-state boundaries. Stop before an unauthorized effect.
   EXECUTOR:
     semantic: forbidden
     capabilities:
       - source-read
       - artifact-write

Desktop QA and release are independent. The declared desktop/browser interaction route uses the host controller capability in `references/route-resources.json`; a missing controller blocks only dependent checks. Keep private QA entry points out of shipped artifacts. Read `references/manual.md` for selection, safety and evidence. Use `references/quality-observations.md` for imported coverage, duplication or mutation reports; unavailable measurements remain unknown.

## Boundaries
- QA owns UX flow and visual evidence (use the existing Audit Visual procedure as a scoped internal method; explicit legacy invocation stays compatible). Designer owns qualitative design intent and critique. The deterministic runner decides executable pass/fail; semantic judgment is reserved for non-executable acceptance. Test owns deterministic proof, test-first authoring and historical regression receipts; Audit reads that evidence. QA consumes signed or otherwise trusted receipts without authoring or replaying tests. For visual evidence use `procedure.md` under `references/internal/audit-visual/` in compact profiles or `../audit-visual/SKILL.md` in the full library. A missing required procedure is unavailable, not permission to invent one.
- Run only the declared surface and cases. Drive desktop UI journeys through right-ctl on the private dev entry. If unavailable, mark blocked. Keep installed smoke separate.
- Use headless interaction by default. Physical interaction is limited to an authorized OS-specific surface, such as a file dialog, device, hotkey, installer or tray. Never capture unrelated windows or desktop contents.
- Package checks verify artifact exclusions without authorizing publication. QA results do not alone authorize release. Missing or failed required QA prevents completion/merge under the approved workflow; release remains separate.
