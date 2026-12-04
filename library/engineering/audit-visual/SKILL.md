---
name: audit-visual
description: "Enumerate, capture, and reconcile rendered UI evidence through Legion's shared Audit visual provider. Use for /audit-visual or rendered-state coverage."
metadata:
  legion:
    domain: engineering
    tier: always
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion, lg-qa]
    phone_capable: false
---

# Audit Visual

```text
PRIMARY_DELIVERABLE: Shared-provider visual findings with exact evidence.
SPECIALIST_REFS_MAX: 0
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: qa (capture and interaction procedure only)
REQUIRED_READS:
- `references/manual.md` for the visual method and output shape
- `references/visual-qa-capture.md` for step 3 capture
- `references/platform-fidelity.md` when a desktop or mobile app ships on more than one OS
TERMINAL: visual.core reconciles its frozen matrix or reports typed UNPROVEN coverage.
```

`/audit-visual` uses client-native capture tools plus Legion's shared frozen Audit plan.

1. Freeze repository, routes or screens, viewports, states, themes, locales, platforms (each shipped OS is its own dimension), interactions, references, and acceptance criteria. Bind a Blueprint generation only for graph grounding (`blueprint-grounding` in [route resources](references/route-resources.json)).
2. Use an explicit visual specification when comparing against baselines or asserting richer matrix dimensions; never invent evidence.
3. Capture web states through host browser tools, following `references/visual-qa-capture.md`: `lg-qa qa-shot` for screenshots, `lg-qa qa-functional` for flows. Every capture is a `kind = "visual"` scenario (rightkit-qa 0.5.0 or later). Desktop, Tauri, and native apps capture only through RightKit QA against the real installed build, never a dev server or browser mock.
4. Read frozen `plan.json` before `visual.json`; `visual.core` must be selected first. Explicit specs stay authoritative, and runtime screenshots never merge into their matrix.
5. Missing captures, baselines, matrix cases, readable PNGs, runtime states, or required evidence are `UNPROVEN`. Zero pixel findings is not a pass without complete coverage.
6. Finalize through the shared pipeline: `legion audit --out <run-dir>` writes `report.json` and `report.sarif` together.

Use `/designer` for qualitative critique, `/qa` for functional, browser, and runtime checks, and `/audit` for the full provider set.
