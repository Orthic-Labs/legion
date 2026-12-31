---
name: build
description: Execute a settled plan slice by slice, test first, one commit per slice; parallel Alchemists only for independent slices.
disable-model-invocation: true
argument-hint: "[plan path]"
metadata:
  legion:
    domain: engineering
    tier: user-only
    triggers: []
    roles: [alchemist, alchemist-specialist]
    version: 1.2.0
    effects: [source-read, repository-write, process-exec]
    host_requirements: [lg-ctx, lg-guard, lg-verify, lg-task, lg-files, lg-squeeze]
    phone_capable: false
---
# Build (manual compatibility)
New planning and settled implementation use `legion:workorder`. For an explicit legacy
Build or Dispatch call, use the existing internal implementation procedure at
`../workorder/references/implementation.md`, preserving the legacy plan format and
explicit guide-only behavior. No worker starts merely because this entry was opened;
the repository's actual acceptance and Gate process govern.
