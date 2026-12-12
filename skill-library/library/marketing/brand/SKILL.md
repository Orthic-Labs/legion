---
name: brand
description: "Load a source-bound brand card before branded content, design, marketing, social or media work when a named brand governs the output."
metadata:
  legion:
    domain: marketing
    tier: domain
    version: 1.0.1
    effects: [source-read]
    host_requirements: []
    phone_capable: true
---

# Brand

PRIMARY_DELIVERABLE: Source-bound Brand Card.
SPECIALIST_REFS_MAX: 0
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: One source-bound Brand Card is ready for downstream use.

1. Resolve one named brand or approved identity source. Do not infer brand facts from a name.
2. Load only its authorized private overlay or supplied source. This package carries no brand corpus. Project brand data may live in a PROJECT_OVERLAY (a project overlay directory declared by the host, such as the workspace's brand registry); when one is present for the named brand, load it as the authorized source rather than reporting `brand-source-unavailable`.
3. Extract voice, visual system, restrictions, required assets, approval state, & source identity into a compact Brand Card.
4. Treat locked identity rules as invariants. Separate source facts from open decisions.
5. If no authorized source is available, return `brand-source-unavailable`; do not create, substitute, or expose a private identity.
6. Hand the Brand Card to downstream Writing, media production (host capability), Designer, Ads, Social, or Marketing work.

Use `/brand-identity` to create or evolve an identity system.
