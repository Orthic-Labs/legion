# Ads: Multi-Platform Paid Advertising Audit & Optimization

PRIMARY_DELIVERABLE: Bounded paid-media findings or strategy for frozen account, object, or domain scope.
SPECIALIST_REFS_MAX: 1
CHILD_AGENTS_MAX: 6
EXTERNAL_REQUESTS_MAX: 12
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: writing, designer, audit-visual, qa
TERMINAL: Requested paid-media deliverable meets frozen D3 source budget.

Comprehensive ad account analysis across all major platforms (Google, Meta,
LinkedIn, TikTok, Microsoft). All ad work enters through `/ads`. Detailed
per-platform and per-task instructions live in `references/` and are loaded
on-demand by Read tool. NOT separate skills.

## Front-Door Hard Gates

Before strategy, creative, or optimization recommendations, verify these. If a gate fails, fix or request the missing input before proceeding.

- **Offer gate:** campaign has a specific audience, promise, mechanism, CTA, and conversion event. If copy is the blocker, route through `writing`'s copy branch.
- **Proof gate:** claims, numbers, guarantees, testimonials, and before/after promises are supported or removed.
- **Tracking gate:** conversion event, pixel/tag, attribution window, UTMs, and reporting source are known. No optimization plan without measurement.
- **Landing-page gate:** ad promise matches landing page headline/offer, page has trust/proof, clear CTA, fast load, and mobile usability. Use `designer` or `audit-visual` if the page is weak. When a landing page URL/local preview must be opened, use the shared `qa` skill for hidden screenshots and click/hover/CTA checks; do not rely on foreground desktop screenshots.
- **Platform-native gate:** creative matches platform constraints, placement, format, audience behavior, and first-second/first-line hook.
- **Compliance gate:** regulated categories, claims, targeting, privacy, and platform policy risks are checked.
- **Anti-slop gate:** no generic hooks, bland stock creative, unsupported "limited time" urgency, or ad copy that could fit any competitor.

Failing a front-door gate blocks launch recommendations.

## Routing — by intent (Read the matching reference file before acting)

| User intent | Reference to Read |
|---|---|
| Full multi-platform audit | fan out to the six `audit-*` briefs (see Orchestration Logic) |
| Google Ads (Search, PMax, YouTube, Demand Gen) | `references/google.md` + `references/google-audit.md` |
| Meta Ads (Facebook, Instagram, Advantage+) | `references/meta.md` + `references/meta-audit.md` |
| YouTube Ads specifically | `references/youtube.md` |
| LinkedIn Ads (B2B, Lead Gen) | `references/linkedin.md` + `references/linkedin-audit.md` |
| TikTok Ads (Creative, Shop, Smart+) | `references/tiktok.md` + `references/tiktok-audit.md` |
| Microsoft/Bing Ads | `references/microsoft.md` + `references/microsoft-audit.md` |
| Apple Search Ads | `references/apple.md` |
| Cross-platform creative quality | `references/create.md` |
| Bulk creative generation / variants | `references/generate.md` |
| Landing page conversion check | `references/landing.md` |
| Budget allocation / bidding review | `references/audit-ad-budget.md` + `references/budget-allocation.md` + `references/bidding-strategies.md` |
| Competitor ad intelligence | `references/competitor.md` |
| Brand DNA extraction from URL | `references/dna.md` + `references/brand-dna-template.md` |
| Product photography (5 styles) | `references/photoshoot.md` |
| Industry benchmarks lookup | `references/benchmarks.md` |
| Conversion tracking audit | `references/conversion-tracking.md` |
| Compliance / policy check | `references/compliance.md` |
| Audience targeting strategy | `references/audience-targeting.md` |
| Ad copy frameworks | `references/copy-frameworks.md` + `references/ad-copy-templates.md` |
| Platform setup checklists | `references/platform-setup-checklists.md` |
| Scoring rubric | `references/scoring-system.md` |

## Routing notes (moved from SKILL.md)

- Platform audit: read `references/google-audit.md`, `references/meta-audit.md`, `references/linkedin-audit.md`, `references/tiktok-audit.md` or `references/microsoft-audit.md` for the matching platform; use `references/scoring-system.md`. YouTube and Apple have no audit reference: read `references/youtube.md` or `references/apple.md` instead.
- Platform strategy: read `references/<platform>.md` plus only the relevant targeting, bidding, budget, tracking, compliance or benchmark reference.
- Amazon, Pinterest, Reddit, Snapchat or X: read `references/amazon.md`, `references/pinterest.md`, `references/reddit.md`, `references/snapchat.md` or `references/x.md` (strategy and audit controls in one file); use `references/scoring-system.md` only if a bound scoring profile exists, otherwise report findings without a health score.
- Attribution or cross-platform reconciliation: `references/attribution.md`. Server-side tracking, sGTM or conversion APIs: `references/server-side-tracking.md` plus `references/conversion-tracking.md`.
- Monitoring, pacing or anomaly checks: `references/monitoring.md`. Experiments or A/B tests: `references/testing.md`. Launch plans or going live: `references/launch.md`. Client, executive or exported reports: `references/reporting.md`.
- Creative: `references/create.md`; add the exact platform creative spec and `references/compliance.md`. Landing page: `references/landing.md`. Competitor or brand DNA: `references/competitor.md` or `references/dna.md`.
- Agent briefs: the 10 files in `agents/` are role briefs, not registered plugin agents. Only a full `/ads audit` fans out, to at most six subagents (`audit-google`, `audit-meta`, `audit-creative`, `audit-tracking`, `audit-budget`, `audit-compliance`), each started with the full text of its `agents/<name>.md` as its brief. The creative briefs (`creative-strategist`, `copy-writer`, `visual-designer`, `format-adapter`) run inline, in order, by the main agent; they never spawn.

## Internal Ads Council

Use this after route selection and context intake, before recommendations or creative output. This is a self-council for better ad work, not an independent review. For a high-stakes ad, offer `/council` (or `/jury` for a verdict-only pass).

| Task/ref group | Role pass |
|---|---|
| Platform/account audits | Platform specialist, measurement lead, budget analyst, compliance guard |
| Creative/create/generate/photoshoot | Creative strategist, platform-native producer, brand guardian, conversion skeptic |
| Landing page | Message-match lead, CRO designer, trust/proof skeptic, performance/accessibility lead |
| Budget/bidding | Media buyer, finance/unit-economics lead, learning-phase guard, scaling operator |
| Audience/retargeting | Audience strategist, segmentation skeptic, privacy/compliance guard, experiment designer |
| Competitor/DNA | Positioning analyst, offer mapper, visual-language extractor, proof skeptic |
| Tracking/compliance | Attribution engineer, data-quality auditor, policy reviewer, privacy guard |

Visible output should be the synthesized recommendation, prioritized risks, and the next action. Show role notes only if they explain a tradeoff.

## Quick command shorthand (legacy compatibility)

| Command | Loads |
|---------|-------------|
| `/ads audit` | All platform refs in parallel via subagents |
| `/ads google` | `references/google.md` + `references/google-audit.md` |
| `/ads meta` | `references/meta.md` + `references/meta-audit.md` |
| `/ads youtube` | `references/youtube.md` + `references/youtube-creative-specs.md` |
| `/ads linkedin` | `references/linkedin.md` + `references/linkedin-audit.md` |
| `/ads tiktok` | `references/tiktok.md` + `references/tiktok-audit.md` |
| `/ads microsoft` | `references/microsoft.md` + `references/microsoft-audit.md` |
| `/ads apple` | `references/apple.md` |
| `/ads create` | `references/create.md` + `references/copy-frameworks.md` |
| `/ads generate` | `references/generate.md` |
| `/ads landing` | `references/landing.md` |
| `/ads budget` | `references/audit-ad-budget.md` |
| `/ads competitor` | `references/competitor.md` |
| `/ads dna <url>` | `references/dna.md` |
| `/ads photoshoot` | `references/photoshoot.md` |

## Quick Reference

| Command | What it does |
|---------|-------------|
| `/ads audit` | Full multi-platform audit with parallel subagent delegation |
| `/ads google` | Google Ads deep analysis (Search, PMax, YouTube) |
| `/ads meta` | Meta Ads deep analysis (FB, IG, Advantage+) |
| `/ads youtube` | YouTube Ads specific analysis |
| `/ads linkedin` | LinkedIn Ads deep analysis (B2B, Lead Gen) |
| `/ads tiktok` | TikTok Ads deep analysis (Creative, Shop, Smart+) |
| `/ads microsoft` | Microsoft/Bing Ads deep analysis (Copilot, Import) |
| `/ads creative` | Cross-platform creative quality audit |
| `/ads landing` | Landing page quality assessment for ad campaigns |
| `/ads budget` | Budget allocation and bidding strategy review |
| `/ads apple` | Apple Search Ads (ASA) deep analysis |
| `/ads competitor` | Competitor ad intelligence analysis |
| `/ads dna <url>` | Extract brand DNA from website, outputs `brand-profile.json` |
| `/ads create` | Generate campaign concepts + copy briefs, outputs `campaign-brief.md` |
| `/ads generate` | Generate AI ad images from brief, outputs to `ad-assets/` |
| `/ads photoshoot` | Product photography in 5 styles (Studio, Floating, Ingredient, In Use, Lifestyle) |

## Context Intake (Required: Always Do This First)

Before any audit or analysis, collect this context. Without it, benchmarks will
be generic and recommendations may be wrong for the user's situation.

Ask these questions upfront (combine into one message):

1. **Industry / Business type**: Which best describes you?
   SaaS · E-commerce · Local Service · B2B Enterprise · Info Products · Mobile App ·
   Real Estate · Healthcare · Finance · Agency · Other
2. **Monthly ad spend**: Total budget and per-platform breakdown (approximate is fine)
3. **Primary goal**: Sales / Revenue · Leads / Demos · App Installs · Calls · Brand
4. **Active platforms**: Which platforms are you advertising on?

If the user provides data upfront (e.g. "audit my Google Ads, I spend $5k/mo on SaaS"),
extract context from that and proceed without re-asking.

Use the provided context to:
- Select the correct industry benchmarks from `references/benchmarks.md`
- Calibrate severity scoring (a $500/mo account has different priorities than $50k/mo)

## Orchestration Logic

When the user invokes `/ads audit`, delegate to subagents in parallel:
1. **Collect context** (see Context Intake above; do this first)
2. Collect account data (exports, screenshots, or pasted metrics)
3. Detect business type and identify active platforms
4. Fan out to at most six subagents using the host's subagent facility, one per brief: audit-google, audit-meta, audit-creative, audit-tracking, audit-budget, audit-compliance. The plugin does not register these as named agents, so start each subagent with the full text of `agents/<name>.md` as its brief plus the collected account context. If the host cannot run subagents, run the six briefs one after another inline and say so
5. **Validate**: verify each subagent returned valid JSON scores with required fields before aggregating
6. Collect results and generate unified report with Ads Health Score (0-100)
7. Create prioritized action plan with Quick Wins

For individual commands (`/ads google`, `/ads meta`, etc.), load the relevant
sub-skill directly. Still collect context first if not already provided.

## Creative Workflow

Sequential pipeline (each step is independently runnable):
1. `/ads dna <url>` → `brand-profile.json` in current directory
2. `/ads create` → reads profile + optional audit results → `campaign-brief.md`
3. `/ads generate` → reads brief + profile → `ad-assets/` directory
4. `/ads photoshoot` → standalone or reads profile for style injection

Image generation uses only the `banana-image` host capability. If it is
unavailable, `/ads generate` and `/ads photoshoot` report that and stop; no other
provider is used, and they never fail silently.

## Industry Detection

Detect business type from ad account signals:
- **SaaS**: trial_start/demo_request events, pricing page targeting, long attribution windows
- **E-commerce**: purchase events, product catalog/feed, Shopping/PMax campaigns
- **Local Service**: call extensions, location targeting, store visits, directions events
- **B2B Enterprise**: LinkedIn Ads active, ABM lists, high CPA tolerance ($50+), long sales cycle
- **Info Products**: webinar/course funnels, lead gen forms, low-ticket offers
- **Mobile App**: app install campaigns, in-app events, deep linking
- **Real Estate**: listing feeds, property-specific landing pages, geo-heavy targeting
- **Healthcare**: HIPAA compliance flags, healthcare-specific ad policies
- **Finance**: Special Ad Categories declared, financial products compliance
- **Agency**: multiple client accounts, white-label reporting needs

## Quality Gates

Hard rules (never violate these):
- Never recommend Broad Match without Smart Bidding (Google)
- 3x Kill Rule: flag any ad group/campaign with CPA >3x target for pause
- Budget sufficiency: Meta ≥5x CPA per ad set, TikTok ≥50x CPA per ad group
- Learning phase: never recommend edits during active learning phase
- Compliance: always check Special Ad Categories for housing/employment/credit/finance
- Creative: never run silent video ads on TikTok (sound-on platform)
- Attribution: default to 7-day click / 1-day view (Meta), data-driven (Google)

## Reference Files

Load these on-demand as needed; do NOT load all at startup.

**Path resolution:** All references are installed at `skills/ads/references/`.
When sub-skills or agents reference `ads/references/*.md`, resolve to
`skills/ads/references/*.md`.

- `references/scoring-system.md`: Weighted scoring algorithm and grading thresholds
- `references/benchmarks.md`: Industry benchmarks by platform (CPC, CTR, CVR, ROAS)
- `references/bidding-strategies.md`: Bidding decision trees per platform
- `references/budget-allocation.md`: Platform selection matrix, scaling rules, MER
- `references/platform-specs.md`: Creative specifications across all platforms
- `references/conversion-tracking.md`: Pixel, CAPI, EMQ, ttclid implementation
- `references/compliance.md`: Regulatory requirements, ad policies, privacy
- `references/google-audit.md`: 74-check Google Ads audit checklist
- `references/meta-audit.md`: 46-check Meta Ads audit checklist
- `references/linkedin-audit.md`: 25-check LinkedIn Ads audit checklist
- `references/tiktok-audit.md`: 25-check TikTok Ads audit checklist
- `references/microsoft-audit.md`: 20-check Microsoft Ads audit checklist
- `references/brand-dna-template.md`: Brand DNA schema and extraction guide
- `references/image-providers.md`: banana-image provider config, pricing, limits
- `references/google-creative-specs.md`: PMax/RSA/YouTube generation-ready specs
- `references/meta-creative-specs.md`: Feed/Reels/Stories specs + safe zones
- `references/linkedin-creative-specs.md`: Single image/video B2B constraints
- `references/tiktok-creative-specs.md`: 9:16 only + safe zone overlay
- `references/youtube-creative-specs.md`: Skippable/Bumper/Shorts/Thumbnail
- `references/microsoft-creative-specs.md`: Multimedia Ads + RSA subset
- `references/gaql-notes.md`: GAQL field compatibility, deduplication patterns, filter scope best practices
- `references/voice-to-style.md`: Brand voice axis to visual attribute mapping for image generation
- `references/copy-frameworks.md`: 6 ad copy frameworks (AIDA, PAS, BAB, 4P, FAB, Star-Story-Solution)

## Scoring Methodology

### Ads Health Score (0-100)

Per-platform score using weighted algorithm from `references/scoring-system.md`.
Cross-platform aggregate weighted by budget share only when scores cover the full scoped budget.
If any platform/provider is missing, name it & report coverage; never treat it as zero or silently
rescale remaining shares. A covered-only figure must show its denominator. Before comparing
conversion counts, value, CPA, or ROAS across platforms, align the conversion event & value rule,
attribution window (click and view separately), counting & deduplication rules, reporting timezone,
currency, and attribution model. Mark mismatches unavailable for direct comparison.

```
Aggregate = Sum(Platform_Score x Platform_Budget_Share)
```

### Grading

| Grade | Score | Action Required |
|-------|-------|-----------------|
| A | 90-100 | Minor optimizations only |
| B | 75-89 | Some improvement opportunities |
| C | 60-74 | Notable issues need attention |
| D | 40-59 | Significant problems present |
| F | <40 | Urgent intervention required |

### Priority Levels

- **Critical**: Revenue/data loss risk (fix immediately)
- **High**: Significant performance drag (fix within 7 days)
- **Medium**: Optimization opportunity (fix within 30 days)
- **Low**: Best practice, minor impact (backlog)

## Sub-Skills

This skill routes to 16 targets. They are sections of this package, not separate installed skills; each is served by the reference named in Routing above:

1. Full multi-platform audit: `/ads audit` (six `audit-*` briefs)
2. Google Ads: `references/google.md` + `references/google-audit.md`
3. Meta Ads: `references/meta.md` + `references/meta-audit.md`
4. YouTube Ads: `references/youtube.md`
5. LinkedIn Ads: `references/linkedin.md` + `references/linkedin-audit.md`
6. TikTok Ads: `references/tiktok.md` + `references/tiktok-audit.md`
7. Microsoft/Bing Ads: `references/microsoft.md` + `references/microsoft-audit.md`
8. Cross-platform creative: `references/create.md`
9. Landing page: `references/landing.md`
10. Budget and bidding: `references/audit-ad-budget.md`
11. Competitor intelligence: `references/competitor.md`
12. Apple Search Ads: `references/apple.md`
13. Brand DNA: `references/dna.md`
14. Campaign concepts and copy briefs: `references/create.md`
15. AI image generation: `references/generate.md`
16. Product photography: `references/photoshoot.md`

## Subagents

These are inline subagent briefs loaded from `agents/<name>.md`; they are not registered plugin agents. The six `audit-*` briefs may run in parallel during a full `/ads audit` (the `CHILD_AGENTS_MAX: 6` budget). The four creative briefs below are run inline and sequentially by the main agent, never spawned. Model and `maxTurns` values in the brief headers are advisory sizing hints.

Briefs:
- `audit-google`: Google Ads checks (G01-G74)
- `audit-meta`: Meta Ads checks (M01-M46)
- `audit-creative`: Creative quality for LinkedIn, TikTok, Microsoft
- `audit-tracking`: Conversion tracking health across all platforms
- `audit-budget`: Budget, bidding, structure for LinkedIn, TikTok, Microsoft
- `audit-compliance`: Compliance, settings, performance across all platforms
- `creative-strategist`: Campaign concepts from brand profile + audit results (sonnet, maxTurns: 25)
- `visual-designer`: Image generation with brand injection via the `banana-image` host capability (Sonnet, maxTurns: 30)
- `copy-writer`: Headlines, CTAs, primary text within platform limits (Sonnet, maxTurns: 20)
- `format-adapter`: Asset dimension validation and spec compliance reporting (Haiku, maxTurns: 15)
