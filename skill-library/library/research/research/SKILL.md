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

Use Research only when external information must be found and synthesized; local transcripts, repository files or supplied sources stay direct. Medical and legal are domains of the route; India consumer-commission filing is a Legal workflow.

When synthesis must decide architecture (boundaries, runtime ownership, pipeline topology, latency or quality budgets, or a technology choice that commits an integration shape), Research supplies evidence and Architect owns the decision; unresolved material tradeoffs go to Sage.

PRIMARY_DELIVERABLE: A cited, dated brief and the `legion research` receipt for the sources it rests on.
RESOURCE_BUDGET: set by route scale; the host counts its own fetches (`--step meter` computes the next usage and persists nothing).
MAY_ADD_TASKS: NO · MAY_CALL_SKILLS: NONE
TERMINAL: Receipt records route, effects, evidence, gaps, checks, verdict.

`medical`, `legal` and `consumer-court` are route domains and `notebooklm` is a provider; none is a catalog entry. `--domain medical` is Legion's built-in anonymous evidence route and never reads personal history. A separate `/doctor` skill, if the user has one installed, is not part of Legion and is not called from here: name it as the place for personal or clinical questions and let the user invoke it. `legion doctor` is the installation diagnostic and unrelated.

## Assurance

- `quick`: a direct answer from one opened source; one controlling authority (statute, regulator, court, official guideline, vendor page) is enough by itself, but only for the documentary claim it settles: a price page settles its price, not whether the product works.
- `standard`: an evidence table from two or more independent origins, one targeted search for contrary evidence when it could change the answer, and disagreements stated.
- `verified`: standard, plus every material claim tied to a passage you opened, a host semantic review of each claim against its passage (a claim without one stays `unreviewed`, never `supported`), and `--step retraction` for each cited DOI.

## Procedure

1. Scope before access. Decide domain and sensitivity, and get any approval, before reading private files, uploading, or sending a request that carries private detail. `legion research` never authorizes an earlier call; it checks what the host hands it afterwards.
2. Open the two or three most authoritative sources from distinct origins with the host's own tools (three fetches max for a focused question). A hit is a lead; evidence needs an opened source and a located passage.
3. Write one record per opened source (`references/source-record.example.json`), then run `legion research --query <query> [--domain D] [--sensitivity S] --source-record <a.json> --source-record <b.json>` as one plain command. Search more only after it returns, to close its gaps.
4. Report the typed result verbatim. Exit 0 means `ok`; `partial`, `unproven` and `unavailable` exit 2 and name the failed records or missing capability. Never replace the command with web search, and never say it cannot run before issuing it once.
5. Execute only through installed `legion research`. NotebookLM stateful work needs a callable `notebooklm` host adapter, else the route returns `unavailable`.
6. Keep atomic claims, contradictions, dates, scope and uncertainty. Deterministic checks (`--step ledger-check`, `citecheck`) test structure, spans, numbers and units; they never decide that a passage supports a claim. Report `unreviewed_claims` and `not_checked` with the answer. Corrections use `issue-patch` and `apply-patch` under HMAC and grant rules.

Detail (record rules, flags, route JSON, origins, NotebookLM, patches): `references/router.md`.

## Without the `legion` program

When `legion research` is absent, the evidence rules still apply and only the route record is skipped: search (a lead, never evidence), quote located passages with URL and date, keep contradictions, mark single-source or unverified, and say the route was not validated on this host. Steps: `references/router.md` (## Without the legion program).

## Approval and access

- **Approval:** Public-source search needs no approval. Submitting forms, creating accounts, uploading private material to a service (including NotebookLM) or contacting anyone needs the user's yes.
- **Access:** Name the account or connection for each step. Credentials stay in the host; never ask for, print or file them. If a connection is missing, say which and continue without it.
