---
name: audit-visual
description: "Enumerate, capture, and reconcile rendered UI evidence through Legion's shared Audit visual provider. Use for /audit-visual or rendered-state coverage."
metadata:
  legion:
    domain: engineering
    tier: always
    version: 1.0.2
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion]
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
TERMINAL: legacy.visual.core reconciles the declared matrix or reports GAP.
```

Report rendered evidence only. Never modify app code, approve a baseline, launch a project script or substitute a browser page for a native build.

1. Freeze the revision, shipped platforms, states, viewports, themes, locales, interactions & acceptance criteria. Include failures & exclusions. Use `blueprint-grounding` from [route resources](references/route-resources.json) only for optional graph context.
2. For a web page use `legion audit visual capture --url <page> --viewport <WxH> --out <png>`. Legion verifies & owns its pinned Chrome for Testing, temporary profile & process tree. A failed capture is GAP. Use `legion audit visual fetch` to retry a missing download. No installed browser or alternate executable is eligible.
3. Desktop, Tauri & native captures require headless RightKit QA against the real installed build with `kind = "visual"`. Respect the app's evidence location & privacy policy. Leave states without eligible evidence open.
4. Follow [the manual](references/manual.md) to pair captures with independent, approved baselines. Run `legion audit <root> --visual-spec <spec.json>`. Missing inputs or unreadable evidence leave GAP. Preserve untested states in the denominator.
5. Return the run to `/audit` for any remaining review. Run `legion audit report <run>` & `legion audit verify <run>`. Link `report.md` & `checks/legacy.visual.core.json`. Distinguish differences, missing evidence & work outside the declared matrix. A visual-only review cannot clear the repository.

Use `/designer` for qualitative critique & `/qa` for functional checks.
