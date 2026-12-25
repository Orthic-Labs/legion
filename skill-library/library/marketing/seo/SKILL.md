---
name: seo
description: "Use when search visibility is the question: indexing, rankings, traffic change, on-page, schema, CWV, keyword data or AI-search citations."
metadata:
  legion:
    domain: marketing
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec, network-request]
    host_requirements: [legion, lg-seo, banana-image, dataforseo, firecrawl, ahrefs, web-search, okf]
    phone_capable: false
---

# SEO

PRIMARY_DELIVERABLE: Evidence-backed search-visibility decision, finding set, or bounded change.
SPECIALIST_REFS_MAX: 2
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 12
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand, social
TERMINAL: Explicit evidence coverage, one primary next action or justified no-action, and verification or outcome state.

Freeze domain, market, language, pages, queries, dates, access, goal, irreversible effects and evidence budget; load durable project context rather than rediscovering it. Spawn no agents. Writing owns prose, Marketing owns commercial strategy, Designer owns UX.

## Tool

Upstream work runs through `legion seo`, the launcher for the pinned `bogusyogi/SEO` CLI (pin in `library/marketing/seo/UPSTREAM`). Run `legion seo --help` for its commands. If the upstream is not installed, follow `references/setup.md`; never install silently.

## Execute

1. Baseline first. Owned first-party evidence leads within its scope; provider estimates stay labelled.
2. Deterministic checks before judgment. Tool output is evidence, not verdict; preserve raw errors, source limits and unavailable data.
3. Diagnose structural blockers before copy: indexability, canonicals, redirects, render, query ownership, SERP fit, internal links, intent.
4. Keep Evidence -> Finding -> Recommendation -> Action -> Outcome distinct. Missing evidence is `partial` or `not_testable`, never pass. Separate fact, estimate, hypothesis, recommendation and causal claim.
5. Decisions select one primary next action or `wait`/`retain`. Changes capture baseline, hypothesis, target, deployment identity, primary metric, guardrails and evaluation condition first.
6. Apply project country and language defaults. Paid providers keep cost and provenance and never become a dependency for owned-site work.
7. Never equate impressions, citations, visits, rankings or conversions. Prefer current Google, Bing, schema.org or protocol authority for unstable rules.
8. Output machine findings plus one concise human report. A scheduled run is an operator brief.
9. Require explicit current authority before indexing submission, external mutation, spend, outreach, publication, deletion, redirects or consolidation.

Never treat `llms.txt`, AI training access, schema markup, prompt samples or third-party estimates as proof of AI citation performance. Never conflate training crawlers with search or citation crawlers.

References: `references/okf-output.md` (agent OKF bundle), `references/analytics-report.md` (Search Console report, read only), `references/setup.md` (upstream install and update).

## Approval and access

- **Approval:** Diagnosis and drafts need none. A request that names the action is the yes. Ask once before changing a live page, sitemap, robots file, redirect or schema, or submitting URLs, when the request did not name that, and before contacting any site for links.
- **Access:** Name the account per step; if one is missing, say which and continue without it. Keep logins, passwords, API keys and tokens in the host's vault; never ask for them in chat, print them, or put them in files or URLs.
