---
name: qa
description: "Write tests only for native, backend, or web behavior, or run web app QA with functional browser assertions, viewport evidence and runtime checks. Desktop and Tauri QA runs through RightKit QA."
allowed-tools: []
metadata:
  legion:
    domain: engineering
    tier: always
    version: 1.0.1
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
3. Use the smallest decisive project-native check. Choose `kind` first: `kind = "functional"` (default) for clicks, typing, and assertions, with no screenshots; `kind = "visual"` only for appearance checks that feed audit-visual. Set `kind` on every scenario (needs rightkit-qa 0.5.0 or later); a functional run refuses screenshot steps.
   Web/browser: web functional QA runs through RightKit QA scenarios with `kind = "functional"`, the same scenario model described above for desktop (needs rightkit-qa 0.5.0 or later). Viewport and screenshot evidence for a visual audit comes from `legion audit visual`, which uses a contained Chrome for Testing that Legion fetches, starts, and stops. Focused native checks need no browser. Evidence lives only in git-ignored `.cache/rightkit-qa`; never commit or copy it elsewhere.
   EXECUTOR:
     semantic: conditional
     capabilities:
       - process-exec
       - source-read
4. Runtime QA: record commands, artifact paths, failures, skipped coverage, & cleanup. Test-only authoring: use the manual's test report format.
   EXECUTOR:
     semantic: forbidden
     capabilities:
       - source-read
       - artifact-write

Desktop and Tauri app QA runs headless and agent-driven through RightKit QA against the real installed build, with `kind = "functional"` or `kind = "visual"` scenarios. A dev server, a `?qa=1` route, a localhost URL, or a browser mock is never proof of a desktop or Tauri app; the web-only rules in step 3 do not apply to it.

Read `references/manual.md` for the web harness, browser acceptance or native checks; desktop and Tauri QA follow the rule above. For an existing coverage, duplication or mutation report, use `references/quality-observations.md` and `legion quality summarize --input normalized.json --report original.json`; it interprets imported evidence without executing tools or turning unavailable measurements into passing scores.
