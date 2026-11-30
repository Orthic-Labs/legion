---
name: marketing
description: "Use when the question is how to position, sell, price, launch or grow something: who it is for, why they would buy, the offer and pricing, packaging, go-to-market, and the cheapest way to validate the idea; also conversion work (signup, onboarding, paywall, pricing-page or checkout drop-off) and growth channels such as PR, influencers, events, referrals, SMS and app stores. Route paid, search, social, research and copy execution to Ads, SEO, Social, Research or Writing."
kind: capability
capabilityClass: domain
discoverability: public
domain: commercial
operations:
  - analyze
  - decide
  - produce
effects:
  - source-read
  - network-request
hostRequirements:
  - dataforseo
  - ahrefs
  - media-production
  - blueprint-graph
  - morph
  - legion
---

# Marketing

PRIMARY_DELIVERABLE: Commercial decision or specialist route.
SPECIALIST_REFS_MAX: 1 (optional extras beyond REQUIRED_READS)
CHILD_AGENTS_MAX: 1 (at most one /oracle or /council review, only when the user requests it)
EXTERNAL_REQUESTS_MAX: 12
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: brand (brand code known or customer-facing output), research (evidence), ads, seo, social, writing (prose), designer (visual), qa (live-URL browser evidence), oracle (independent review of a deliverable), council (contested decision)
REQUIRED_READS:
- The selected branch's GUIDE or reference (routes below)
- `../_shared/anti-slop.md` for any prose output
- `../_shared/parametric-design.md` for any visual direction work (`references/visual-story.md`)
- `references/manual.md` for mixed or unfamiliar strategy
PRECEDENCE: The selected specialist's REQUIRED_READS override this router's budget; draft mode may skip the edit pass only when the user says draft.
TERMINAL: One bounded commercial decision or specialist route exists.

Load `/brand` when branded. Route one decision:

- Product context or positioning: `specialists/product-context/GUIDE.md`.
- Strategy or launch: `specialists/strategy/GUIDE.md` plus one reference (marketing video production is `references/video.md`).
- Validation: `references/graham.md`; rapid MVP: `specialists/daily-mvp/GUIDE.md`.
- Offer, packaging, price, bonus, or guarantee: `specialists/offer-design/GUIDE.md`.
- Growth or analytics: `specialists/growth/GUIDE.md` (also press, creators, events, SMS, attribution, directory submissions, prospecting, app-store listings, competitor profiles, reverse-engineering a rival's growth); conversion, retention or buyer psychology: `specialists/cro/GUIDE.md`; ideation: `specialists/ideas/GUIDE.md`.

Read one branch plus its REQUIRED_READS. Read `references/manual.md` for mixed or unfamiliar strategy. Freeze product, market, audience, proof, economics, constraints, decision, & evidence. Separate facts from assumptions. Route evidence to Research, paid execution to Ads, search to SEO, distribution to Social, prose to Writing, & design to Designer. Never invent proof or performance.

## Approval and access

- **Approval:** Strategy and drafts need no approval. Launching anything, spending money, changing prices, emailing or posting to real audiences, or contacting people needs the user's yes for that specific action.
- **Access:** Name the account or connection used for each step (for example the Search Console property, the ad account, the X account, the mailbox). Logins, passwords, API keys and tokens stay in the host's vault, password manager or secret store; never ask for them in chat, never print them, never put them in files or URLs. If a needed connection is missing, say which one and continue with what does not need it.
