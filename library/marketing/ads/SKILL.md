---
name: ads
description: "Use for paid ads: a weak campaign, a budget or bid decision, a launch or test, tracking that disagrees, or an account audit."
metadata:
  legion:
    domain: marketing
    tier: domain
    version: 1.0.1
    effects: [source-read, network-request]
    host_requirements: [banana-image, web-search, legion]
    phone_capable: false
---

# Ads

PRIMARY_DELIVERABLE: Evidence-bound paid-media findings or plan.
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 6
EXTERNAL_REQUESTS_MAX: 12
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: writing, designer, audit-visual, qa
TERMINAL: Paid-media findings or plan answer frozen scope with evidence.

Work only within granted accounts, URLs, files, dates, platforms, & spend.

## Route

- Read the reference the intent table names (`references/manual.md`, ## Routing, by intent) first. Platform audits, scoring, agent briefs and platform exceptions: ## Routing notes in that file.

## Shared preflight (every route; a narrow request needs no full audit)

- **Offer & proof:** name audience, promise, mechanism, CTA, conversion event and offer terms. Support claims with supplied evidence or remove them.
- **Measurement:** name the conversion event, tracking source, attribution window and whether value is recorded. For creative-only work, unknown tracking is an open launch blocker; never imply optimization or launch readiness without it.
- **Destination:** if supplied, check message-to-page match, visible offer, trust, CTA and mobile readiness. If it cannot be inspected, leave launch readiness unverified.
- **Platform & compliance:** use the exact platform spec; check policy, privacy and claim rules.
- **Spend bounds:** a proposed budget is not a cap. Claim a hard ceiling only after verifying a supported cap control for the actual campaign type, duration and account. Otherwise name a numeric stop threshold, monitoring owner, cadence and headroom from spend behavior and reporting delay, or keep launch blocked with spend control unverified. Never infer eligibility from features for other or new campaigns.

Creative may be a **provisional draft** when a missing input does not block safe concept or copy work: mark assumptions and open gates, and do not call it launch-ready until the offer, proof, tracking, destination, platform and compliance gates pass. Omit or label unsupported claims.

## Execute

1. Freeze objective, platform, market, account scope, dates, budget, conversion event and evidence.
2. Label missing access or data; never invent performance, spend, benchmarks or attribution.
3. Prefer official platform sources for unstable policies or specifications.
4. Separate observed facts, calculations, assumptions and recommendations.
5. Return prioritized actions with owner, expected effect, confidence and verification.
6. Require explicit current-build authority before spend, publication or live account mutation.

## Approval and access

- **Approval:** Analysis and drafts need no approval. Creating, launching, pausing or editing a live campaign, changing a budget or bid, uploading creative, or any spend needs the user's yes for that exact change, with the amount stated.
- **Access:** Name the account or connection for each step. Credentials stay in the host's vault; never ask for, print or file them. If a connection is missing, say which and continue without it.
