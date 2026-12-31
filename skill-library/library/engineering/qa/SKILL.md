---
name: qa
description: "Run declared Go QA journeys through right-ctl, verify web and package behavior, or author focused native, backend and web tests."
disable-model-invocation: true
allowed-tools: []
metadata:
  legion:
    domain: engineering
    tier: user-only
    version: 1.0.3
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion]
    phone_capable: false
---

# QA

PRIMARY_DELIVERABLE: Bounded functional, behavioral, browser, & runtime evidence; or a contract-matching test for an explicitly test-only request.
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: Runtime QA has exact evidence against frozen criteria; test-only authoring has a contract-matching test and truthful red/green status.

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
3. Select the surface and check authorization before execution. For a migrated desktop app, use its declared external Go journeys to drive the private dev entry through `right-ctl`. The agent judges observed UI and effects. An unqualified or unmigrated route is blocked. For web-only products use the repository's declared Go checks and browser control through `right-ctl` when interaction is needed. Keep package checks independent of release approval. Physical checks require the named OS surface and authorization, and use the installed app only. Test-only requests author tests using the repository's runner without repairing product code or launching a live journey.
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
- QA produces evidence for the agent or owner to judge. Audit Visual owns rendered-state enumeration and comparison. Designer owns qualitative design judgment.
- Run only the declared surface and cases. Drive desktop UI journeys through right-ctl on the private dev entry. If unavailable, mark blocked. Keep installed smoke separate.
- Use headless interaction by default. Physical interaction is limited to an authorized OS-specific surface, such as a file dialog, device, hotkey, installer or tray. Never capture unrelated windows or desktop contents.
- Package checks verify artifact exclusions without authorizing publication. QA results never authorize or block release.
