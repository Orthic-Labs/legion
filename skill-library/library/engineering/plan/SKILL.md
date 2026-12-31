---
name: plan
description: Turn a spec or goal into a phased plan of small vertical slices, each with a test-first step; also task lists and run preflights.
disable-model-invocation: true
argument-hint: "[spec/brief path or goal]"
metadata:
  legion:
    domain: engineering
    tier: user-only
    triggers: []
    roles: [scout, sage]
    version: 1.1.0
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [lg-ctx, lg-guard, lg-task, lg-files]
    phone_capable: false
---
# Plan (manual compatibility)
New planning uses `legion:workorder`. Explicit legacy Plan/tasklist calls keep the existing
Markdown plan, plan-guard and task-list format through
`../workorder/references/legacy-plan.md`. Load that internal procedure for this call.
This entry prepares only; do not activate implementation or delivery implicitly.
