---
name: research
description: "Research an external question into a cited, dated brief with stated uncertainty, when outside sources must be searched and opened."
metadata:
  legion:
    domain: research
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write, network-request]
    host_requirements: [legion, web-search]
    phone_capable: false
---

# Research

Use Research only when external information must be found and synthesized; local transcripts, repository files or supplied sources stay direct. Medical and legal are private internal routes; India consumer-commission filing is a Legal workflow.

When synthesis must decide architecture (boundaries, runtime ownership, pipeline topology, latency or quality budgets, or a technology choice that commits an integration shape), Research supplies evidence and Architect owns the decision; unresolved material tradeoffs go to Sage.

PRIMARY_DELIVERABLE: Frozen `ResearchRoute` plus route-scoped evidence artifact.
RESOURCE_BUDGET: hook-metered by route scale, never model-counted.
MAY_ADD_TASKS: NO · MAY_CALL_SKILLS: NONE
TERMINAL: Receipt records route, effects, evidence, gaps, checks, verdict.

`doctor`, `legal`, `consumer-court`, `notebooklm` are internal routes, never catalog entries.

1. Freeze the route: `legion research --query <query>`, optionally `--domain` (general, market, technical, scientific, medical, legal) and `--sensitivity` (public, private, highly-sensitive). The caller chooses the domain.
2. Open the two or three most authoritative sources from distinct domains (three fetches max). Write one record per source (`--source-record <record.json>`), then run the route as the very next call. Search more only after it returns, to close gaps.
3. Run the route as one plain command: no chaining, no prefixes, no `--help`. Report its typed result verbatim. Never replace it with web search, and never say it cannot run before issuing it once.
4. Execute only through installed `legion research`; the retired Python prototype and `src/lib/research-core/**` do not ship. NotebookLM stateful work needs a callable `notebooklm` host adapter, else record `unavailable`.
5. A hit is a lead; evidence needs an opened source and a located passage. Keep atomic claims, contradictions, dates, scope and uncertainty.
6. `verified` adds domain verification, citation-support and DOI retraction checks; corrections use `issue-patch` and `apply-patch` under HMAC and grant rules.

Detail (record rules, flags, route JSON, NotebookLM, patches): `references/router.md` (## Route procedure).

## Without the `legion` program

When `legion research` is absent, the evidence rules still apply and only the route record is skipped: search (a lead, never evidence), quote located passages with URL and date, keep contradictions, mark single-source or unverified, and say the route was not validated on this host. Steps: `references/router.md` (## Without the legion program).

## Approval and access

- **Approval:** Public-source search needs no approval. Submitting forms, creating accounts, uploading private material to a service (including NotebookLM) or contacting anyone needs the user's yes.
- **Access:** Name the account or connection for each step. Credentials stay in the host; never ask for, print or file them. If a connection is missing, say which and continue without it.
