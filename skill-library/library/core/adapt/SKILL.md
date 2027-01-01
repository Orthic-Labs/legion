---
name: adapt
description: Review explicit history for preferences or recurring lessons and propose governed improvements.
argument-hint: "taste | insights"
metadata:
  legion:
    domain: core
    tier: domain
    triggers: [adapt, taste, insights, recurring lesson]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [membrane]
    phone_capable: false
---
# Adapt

Adapt is an explicit review method. It does not mine sessions in the background, change a skill,
admit memory, or infer owner authority.

`/adapt taste` reviews selected eligible history for explicit preferences and corrections. Separate
quoted evidence from inference, one-off direction from a persistent preference, and unresolved
proposals. Bind each proposal to source, scope and revision. Show pending proposals and send durable
admission, correction or revocation through Cortex only after the required owner review.

`/adapt insights` reviews selected tool, attempt and run evidence for recurring failures, wasted work
and lessons. Separate observation, inferred cause, counterevidence and proposed control. Report
first. A repeated observation does not become a rule, skill or permission without review and a
source-bound admission.

If Membrane is unavailable, return typed `NO_CAPABILITY` with the missing host requirement. Do not
replace an unavailable archive with a guessed summary or a local unreviewed memory.
