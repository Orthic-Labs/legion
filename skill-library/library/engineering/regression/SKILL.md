---
name: regression
description: Measure how many known reproducible failures a project's checks prevent & add checks for uncovered cases. Use for historical regression campaigns and preflight coverage targets.
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [regression coverage, historical replay, prevent past bugs]
    version: 1.0.0
    effects: [source-read, repository-write, process-exec, artifact-write]
    host_requirements: [lg-verify]
    phone_capable: false
---
# Regression prevention

1. Agree scope from the request. Inventory fixes, reversions, release notes, incidents & user reports. Link duplicates by cause and observable failure. Preserve materially different platform outcomes. Keep unknowns and exclusions with reasons outside the frozen reproducible register.
2. Follow [evidence rules](references/evidence.md). Set a baseline, target & current revision. Prioritize recurring, high-impact failures with cheap reliable checks.
3. Use debug to reproduce the failure. Choose a type, lint rule or local preflight when it rejects the actual mistake. Otherwise use a production API test or an outside app journey for packaging, wiring or OS behavior. Keep fixtures private. Avoid mocks of the behavior under test.
4. Replay one check against broken, fixed & current behavior through project-approved tools. Record the actual assertion, revision, result & redacted evidence. Reject unrelated failures. Use QA for critical journeys. Restore every stopped app and verify availability even after failures or interruption.
5. Integrate checks in the normal local gate or existing CI. Use verify on the final revision. Recompute after each batch, preserving the denominator. Continue until target or a concrete blocker. Report numerator, denominator, target gap, open IDs & separate rollback protection. Release authority always comes from the user.
