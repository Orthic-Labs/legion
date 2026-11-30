---
name: seo
description: "Use when search visibility is the question: a site or page is not indexed or ranking, traffic or visibility changed, a page needs on-page, schema or Core Web Vitals work, keyword or competitor data must be pulled (Search Console, Ahrefs, Semrush or similar exports), or AI-search visibility (AEO, GEO, Google generative results, Bing AI citations) needs measuring. Diagnoses, prioritizes, improves, verifies and measures crawl, indexation, query ownership, SERP fit, content, entities, citations, links and local, international or ecommerce search."
kind: capability
capabilityClass: domain
discoverability: public
domain: commercial
operations:
  - analyze
  - diagnose
  - decide
  - produce
effects:
  - source-read
  - artifact-write
  - process-exec
  - network-request
hostRequirements:
  - legion
  - banana-image
  - dataforseo
  - firecrawl
  - ahrefs
  - web-search
  - okf
---

# SEO

PRIMARY_DELIVERABLE: Evidence-backed search-visibility decision, finding set, or bounded change.
SPECIALIST_REFS_MAX: 2
CHILD_AGENTS_MAX: 0
EXTERNAL_REQUESTS_MAX: 12
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand, social
TERMINAL: Frozen scope has explicit evidence coverage, one primary next action or justified no-action, and verification/outcome state where applicable.

Freeze domain, market, language, page/query set, dates, repository, access, business goal, irreversible effects, and evidence budget. When durable project context exists, load it rather than rediscovering goals/market/competitors/key pages every run; `references/openseo-absorption.md` defines the portable project-state contract.

SEO owns search diagnosis and search-specific methods. Legion owns orchestration across capabilities; this skill does not spawn agents and calls only the skills named in MAY_CALL_SKILLS (`brand` for the brand card, `social` for platform-specific distribution). Writing owns prose, Marketing owns broader commercial strategy, Designer owns presentation/UX work, and authorized execution follows Legion's normal effect/verification lifecycle.

## Route

- Project setup, provider/capability doctor, market defaults, cache/cost preflight: `references/openseo-absorption.md`; use `legion script seo/seo_project` and `legion script seo/provider_registry`.
- Full audit, coverage, scorecard, or unfamiliar request: `references/manual.md` + `references/quality-gates.md`; use `legion script seo/coverage` for control coverage and `legion script seo/seo_closure` for repository implementation closure.
- Recurring operation, prioritization, "what next", decay, monitoring, release verification, intervention review: `references/operations.md`; use `legion script seo/search_ops` for durable state.
- Policy, bot-policy, logs/crawl efficiency, agent readiness, search appearance/Discover, media/documents, publisher, access states, migration, analytics, forecast/experiment, monitor/release-gate/incident, feeds: `references/workflow-packs.md`.
- Search Console and analytics performance report (traffic, movers, recurring or one-off, read only): `references/analytics-report.md`.
- GEO/AEO/AI search, Google AI Overviews/AI Mode, Bing Copilot/AI citations, ChatGPT/Claude/Perplexity visibility: `references/ai-search-2026.md` + `references/geo.md` when deeper page criteria are needed.
- Technical/crawl/index/render/CWV: `references/technical.md`, `sitemap.md`, `schema.md`, `hreflang.md`, or `cwv-thresholds.md` as needed.
- Page/content/query ownership: `references/page.md`, `eeat-framework.md`, `blog-post-contract.md`, or `images.md`; use `legion script seo/query_ownership` for first-party ownership evidence; use `legion script seo/capture_screenshot` and `legion script seo/analyze_visual` for rendered above-the-fold and visual-hierarchy checks.
- Questions/AEO inventory: `references/ai-search-2026.md`; use `legion script seo/question_inventory` for GSC-first question extraction.
- Rank tracking: `references/openseo-absorption.md`; use `legion script seo/rank_tracker` to persist normalized provider observations and ownership changes.
- SERP intent/page-type mismatch or search experience: `references/search-experience.md`.
- Keyword/topic architecture or semantic clustering: `references/topic-clusters.md`.
- Ecommerce/product/category/Merchant Center/shopping: `references/ecommerce-2026.md` plus `schema.md` when markup is in scope.
- Local: `references/local.md` plus only relevant maps/local-schema reference.
- Links/authority: `references/backlinks.md`, `backlink-quality.md`, or `off-page.md`.
- Programmatic: `references/programmatic.md`; international: `references/hreflang.md`.
- Ahrefs data and export (host capability `ahrefs`; manual export only through the host's built-in browser and only when the user is authorized): `references/ahrefs.md`.
- DataForSEO live SERP, backlink, on-page, keyword and listings data (host capability `dataforseo`; cost preflight, project market defaults): `references/dataforseo.md`.
- Firecrawl crawl, rendered extraction and site mapping (host capability `firecrawl`): `references/firecrawl.md`.
- Google Search Console, GA4, PageSpeed/CrUX, Indexing, Keyword Planner, NLP and YouTube APIs: `references/google.md` and `references/google-assets/*`; use `legion script seo/google_auth`, `seo/gsc_query_v2`, `seo/gsc_inspect`, `seo/pagespeed_check`, `seo/ga4_report`.
- Generating `/llms.txt` or `/pricing.md` (the generator only; auditing an existing llms.txt uses `geo.md`): `references/llms-txt.md`.
- Image generation for OG, hero, product and infographic assets (host capability `banana-image`; use `legion script seo/banana-generate`, `seo/banana-presets`, `seo/banana-cost-tracker`): `references/image-gen.md` and `references/image-gen-assets/*`.
- Schema markup, validation and type eligibility: `references/schema-markup.md`, `schema-types.md`, `local-schema-types.md`; validate with `legion script seo/validate-schema`.
- Competitor and comparison pages: `references/competitor-pages.md`.
- Sitewide crawl checks: `references/site-audit-checks.md`; use `legion script seo/site_audit`.
- Local signals on the website and maps platform references: `references/local-seo-signals.md`, plus `maps-*` through `references/local.md`.
- Free-tier data sources and provider setup: `references/free-data-sources.md`.
- Agent-facing OKF bundle output (host capability `okf`; uncompressed output when absent): `references/okf-output.md`.
- Blog posts: `references/blog-post-contract.md` (brand facts from `/brand`, locations from the project overlay).

## Execute

1. Establish the best available baseline before recommending mutation. Owned first-party evidence leads within its measured scope; provider estimates stay labelled estimates.
2. Run deterministic collection/checks before model judgment. Treat tool output as evidence, not verdict; preserve raw errors and unavailable data.
3. Diagnose structural blockers before copy: indexability, canonical/redirect state, render gaps, page family, query ownership, SERP page-type fit, internal links, and intent.
4. Keep `Evidence -> Finding -> Recommendation -> Action -> Outcome` distinct. Missing evidence is `partial` or `not_testable`, never pass. Separate observed fact, estimate, hypothesis, recommendation, and causal claim.
5. For decision requests, compare eligible interventions and select one primary next action, or explicitly choose `wait`/`retain` when intervention is not justified. Do not optimize for producing work.
6. For changes, capture baseline + hypothesis + target + deployment identity + primary metric + guardrails + evaluation condition before execution; verify deployment separately from later search/business outcome. Use `legion script seo/search_ops` for durable intervention/run state when the host/repo permits artifact writes.
7. For Search Console analytics, prefer `legion script seo/gsc_query_v2`: aggregate totals come from a separate dimensionless query and returned-dimension coverage is explicit. Legacy `legion script seo/gsc_query` delegates analytical queries to v2 semantics.
8. For Google/Bing AI-search exports, normalize with `legion script seo/ai_visibility_import`. Preserve provider/source limitations and never equate impressions, citations, visits, rankings or conversions.
9. For site-scale metadata audits, use `legion script seo/templated_metadata` where parsed page data is available; its output is heuristic evidence, not a ranking verdict.
10. Apply project country/language defaults to compatible keyword/SERP/rank/provider work. Retrieve deeper SERPs only when the decision requires it. Paid-provider work must preserve cost/provenance and must not become a dependency for owned-site first-party operation.
11. The governed checklist source is `config/control-catalog.json`; all 30 phases require an owner and exact source range. `legion script seo/checklist_compiler` keeps source changes reviewable. Run `legion script seo/seo_closure` before claiming repository implementation completeness.
12. Prefer current Google, Bing, schema.org, browser/platform, or protocol authority for unstable rules. `references/ai-search-2026.md` is the current correction layer for AI-search crawler/control/report semantics.
13. Produce machine findings plus one concise human report. A scheduled run is an operator brief, not a full audit dump.
14. Require explicit current authority before indexing submission, external mutation, spend, outreach, publication, deletion, redirect/consolidation, or other consequential effect.

Never treat `llms.txt`, AI crawler training access, schema markup, prompt samples, or third-party visibility estimates as proof of Google/Bing AI citation performance. Never conflate training crawlers with search/citation crawlers.

## Approval and access

- **Approval:** Diagnosis and drafts need no approval. Publishing or changing a live page, sitemap, robots file, redirect or schema, submitting URLs for indexing, or contacting a site for links needs the user's yes for that change.
- **Access:** Name the account or connection used for each step (for example the Search Console property, the ad account, the X account, the mailbox). Logins, passwords, API keys and tokens stay in the host's vault, password manager or secret store; never ask for them in chat, never print them, never put them in files or URLs. If a needed connection is missing, say which one and continue with what does not need it.
