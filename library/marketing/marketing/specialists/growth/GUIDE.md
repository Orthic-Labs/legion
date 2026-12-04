---
name: marketing-growth
description: >
  Growth branch. Routes to specialized references for experiments, analytics, lead magnets,
  pricing, referral programs, revenue operations, sales enablement, community,
  partnerships, content performance audits, operator content systems, GTM-readiness audits,
  and telemetry/instrumentation audits. Use when user says "/marketing growth",
  "A/B test", "experiment", "analytics", "lead magnet", "pricing", "referral", "revops",
  "sales collateral", "community", "co-marketing", "partnerships",
  "press", "PR", "influencer", "events", "SMS", "WhatsApp", "app store", "ASO", "attribution", "directory submissions", "prospecting", "competitor profile", "reverse engineer",
  "conversion system", "content performance", "content machine", "operator OS", "media team",
  "content leverage", "GTM audit", "launch readiness", "launch strategy", "go-to-market audit",
  "distribution strategy", "telemetry audit", "instrumentation review", "activation funnel audit",
  "are we tracking the right things", or "event hygiene".
argument-hint: "ab-test | analytics | lead-magnets | pricing | referral | community | partnerships | revops | sales-enablement | content-performance | operator-content-os | gtm-audit | telemetry-audit | public-relations | influencer | events | sms | attribution | directory-submissions | prospecting | aso | competitor-profiling | reverse-engineer | <freeform>"
---

# Growth - revenue and experiment router

Single entry for measurable growth work. Load only the matching reference.

## Routing

| Intent / phrasing | Read reference |
|---|---|
| A/B test, split test, experiment design, variant setup | `references/ab-test/reference.md` |
| Analytics setup, tracking plan, event schema, attribution | `references/analytics/reference.md` |
| Lead magnet, freebie, checklist, calculator, gated offer | `references/lead-magnets/reference.md` |
| Pricing, packaging, tiers, discounting, offer economics | `references/pricing/reference.md` |
| Referral program, ambassador loop, viral incentive | `references/referral/reference.md` |
| Community-led growth, Discord/Slack/forum strategy, rituals, advocates | `references/community/reference.md` |
| Co-marketing, partner campaigns, directory/listing layer, borrowed audiences | `references/partnerships/reference.md` |
| Revenue operations, CRM, funnel ops, pipeline hygiene | `references/revops/reference.md` |
| Sales collateral, pitch deck, one-pager, enablement docs | `references/sales-enablement/reference.md` |
| Content performance audit, channel/content metrics | `references/content-performance/reference.md` |
| Operator content OS, media team, content machine, leverage/systems for creator-led growth | `references/operator-content-os/reference.md` |
| GTM-readiness audit, launch strategy, distribution audit, why-now narrative, channel strategy, fatal flaw | `references/gtm-audit.md` |
| Telemetry / instrumentation audit, activation funnel coverage, event hygiene, PII scan, vanity metric flags | `references/telemetry-audit.md` |
| Press, podcasts, newsletters, press release, crisis statement | `references/public-relations/reference.md` |
| Creator, influencer, ambassador, sponsorship, UGC program | `references/influencer/reference.md` |
| Webinar, conference, booth, sponsorship ROI, speaking, event follow-up | `references/events/reference.md` |
| SMS, MMS, WhatsApp, text consent and registration | `references/sms/reference.md` |
| Which channel caused the sale, conflicting dashboards, attribution models, self-reported attribution | `references/attribution/reference.md` |
| Directory and listing submissions, AI-tool and agent registries | `references/directory-submissions/reference.md` |
| Prospect lists, ICP qualification, enrichment, account research | `references/prospecting/reference.md` |
| App Store or Google Play listing audit | `references/aso/reference.md` |
| Dated competitor profiles (what they are today) | `references/competitor-profiling/reference.md` |
| How a competitor grew, a dated moves log, plays to copy | `references/reverse-engineer/reference.md` |

Draft-only rule for this group: contacting press, creators, prospects or subscribers, sending messages, submitting listings, and spend all need the user's yes for that action.

## Internal Growth Council

Run this internally after the growth lever is identified and before producing the hypothesis or plan. It is a role pass to avoid single-lens growth advice.

| Reference | Role pass |
|---|---|
| `references/ab-test/reference.md` | Experiment designer, statistician, product owner, implementation skeptic |
| `references/analytics/reference.md` | Tracking architect, analyst, decision maker, data-quality skeptic |
| `references/lead-magnets/reference.md` | Offer strategist, audience pain miner, distribution lead, conversion writer |
| `references/pricing/reference.md` | Finance lead, customer psychologist, competitor analyst, simplicity advocate |
| `references/referral/reference.md` | Incentive designer, fraud skeptic, lifecycle marketer, product-fit lead |
| `references/community/reference.md` | Community builder, member advocate, ritual designer, health-metrics lead |
| `references/partnerships/reference.md` | Partner strategist, audience-overlap analyst, offer matcher, ops skeptic |
| `references/revops/reference.md` | CRM operator, sales lead, data hygiene lead, process simplifier |
| `references/sales-enablement/reference.md` | Sales manager, buyer skeptic, proof builder, enablement operator |
| `references/content-performance/reference.md` | Analyst, editor, SEO/social strategist, repurposing lead |
| `references/operator-content-os/reference.md` | Operator, media-team lead, systems designer, leverage skeptic |
| `references/public-relations/reference.md` | Story editor, journalist skeptic, spokesperson, crisis lead |
| `references/influencer/reference.md` | Creator strategist, audience-fit vetter, compliance guard, ROI skeptic |
| `references/events/reference.md` | Event portfolio planner, pipeline operator, follow-up owner, cost skeptic |
| `references/sms/reference.md` | Lifecycle marketer, consent and compliance guard, cost watcher, recipient advocate |
| `references/attribution/reference.md` | Measurement analyst, model skeptic, reconciliation lead, experiment designer |
| `references/directory-submissions/reference.md` | Distribution operator, positioning editor, destination-page owner, safety gate |
| `references/prospecting/reference.md` | ICP definer, researcher, data-quality verifier, compliance guard |
| `references/aso/reference.md` | Store-listing auditor, conversion analyst, brand-maturity judge, localization lead |
| `references/competitor-profiling/reference.md` | Competitive analyst, evidence auditor, fairness checker, positioning lead |
| `references/reverse-engineer/reference.md` | Growth historian, evidence skeptic, gap analyst, play router |
| `references/gtm-audit.md` | GTM strategist, distribution skeptic, narrative critic, channel prioritizer |
| `references/telemetry-audit.md` | Data architect, activation auditor, PII watchdog, dashboard designer |

Output standard: measurable hypothesis, target metric, constraint/risk, smallest test, and decision rule.

For an optional multi-channel bet comparison, use a compact table when it improves the decision:

| Channel / bet | Mechanism | Baseline | Spend cap | Window | Primary metric | Guardrails | Decision rule |
|---|---|---:|---:|---|---|---|---|
| … | Why this channel should change the outcome | Current value or unavailable | Authorized bound | Start/end or observation period | Defined event and value rule | Risks such as lead quality, margin, or support load | Pre-set stop / hold / scale conditions |

Set each bet's stop, hold, and scale conditions before spend, using the available baseline,
measurement delay, and downside limits; do not impose a universal percentage or spend split. Keep
the comparison optional for single-channel work. If channel metrics use different events, value
rules, attribution windows, or models, show those differences and avoid ranking them as directly
comparable.

## Workflow

1. Run `/brand <brand-code>` or read the relevant brand rules for branded work.
2. Identify the growth lever and success metric.
3. Read the matching reference only.
4. Output a measurable hypothesis, concrete next action, and validation plan.

Some ventures are explicitly non-commercial. Do not apply growth tooling to one unless the approving human explicitly asks; the consuming project's per-venture policy governs.
