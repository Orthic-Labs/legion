---
name: audit-visual
description: "Compatibility visual proof method: enumerate and reconcile rendered states through the shared Audit visual provider."
disable-model-invocation: true
metadata:
  legion:
    domain: engineering
    tier: user-only
    version: 1.0.4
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
MAY_CALL_SKILLS: NONE
REQUIRED_READS:
- `references/manual.md` for the visual method and output shape
- `references/visual-qa-capture.md` for step 3 capture
- `references/platform-fidelity.md` when a desktop or mobile app ships on more than one OS
TERMINAL: legacy.visual.core reconciles the declared matrix or reports GAP.
```

QA owns integrated rendered-state proof. This compatibility/internal method reconciles existing exact captures; it is not an independent public workflow stage. Report rendered evidence only. Never modify app code, approve a baseline, launch a project script or substitute a browser page for a native build. When captures are missing, retain the case as GAP; only the authorized QA workflow obtains new captures on its declared isolated route.

1. Freeze the revision, shipped platforms, states, viewports, themes, locales, interactions & acceptance criteria. Include failures & exclusions. Use `blueprint-grounding` from [route resources](references/route-resources.json) only for optional graph context.
2. For a web page consume the exact capture and owned-session cleanup receipt from QA's declared Go browser journey through `right-ctl`. Missing or failed capture is GAP. If new capture is needed, report the required authorized QA route rather than launching from Audit or repeating unchanged proof.
3. Desktop, Tauri & native captures require exact QA evidence: the declared external Go journey through `right-ctl` and private dev entry on a separate synthetic test profile, or separately authorized physical proof of the exact installed artifact. Respect the app's evidence location and privacy policy. Leave states without eligible evidence open; never capture the live profile.
4. Follow [the manual](references/manual.md) to pair captures with independent, approved baselines. Run `legion audit <root> --visual-spec <spec.json>`. Missing inputs or unreadable evidence leave GAP. Preserve untested states in the denominator.
5. Return the visual reconciliation to QA, or the existing read-only Audit if it supplied the capture matrix; do not start another skill. Run `legion audit report <run>` & `legion audit verify <run>`. Link `report.md` & `checks/legacy.visual.core.json`. Distinguish differences, missing evidence & work outside the declared matrix. A visual-only review cannot clear the repository.

Use `/designer` for qualitative critique & `/qa` for functional checks.
