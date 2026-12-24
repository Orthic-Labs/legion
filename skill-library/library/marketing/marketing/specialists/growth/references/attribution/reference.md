---
name: growth attribution
description: Decide which marketing efforts caused conversions and revenue: attribution models, measurement approaches (multi-touch, mix modeling, incrementality), self-reported attribution, reconciling conflicting dashboards, blind spots, and first-party identity stitching.
---

# Attribution

Source pattern: coreyhaines31/marketingskills `attribution` (MIT), rewritten. This reference interprets and joins data. Event schemas, UTMs and GA4 setup belong to `../analytics/reference.md`; ad-platform pixels and server-side conversions to the ads skill; pipeline stages to `../revops/reference.md`; AI-search visibility to SEO.

## Set expectations

Attribution is a directional model built on incomplete data, and every model is an opinion about whose story to believe. Say so. Count real conversions once, in one source of truth (usually the backend or CRM), and explain credit separately; platform totals will exceed reality because each claims the same sale.

## Models and how they mislead

| Model | Credit rule | Misleads by |
|---|---|---|
| First touch | All to the first touch | Ignoring what closed the sale |
| Last touch | All to the last touch | Crediting branded search and direct for demand made elsewhere |
| Last non-direct | Last touch, skipping direct | Still single-touch |
| Linear | Equal | Treating a throwaway visit like a demo |
| Time decay | More to recent | Under-crediting the top of the funnel |
| Position-based | Heavy first and last, light middle | An arbitrary split |
| Data-driven | Modeled contribution | Opacity; needs volume, and thin data collapses toward last click |

Show first-touch and last-touch side by side for long cycles; the gap is the insight. Consistency matters more than the model chosen. Ad platforms change which models they expose and their data thresholds, so check the platform's current documentation and date it.

## Three measurement paradigms

Multi-touch attribution (user-level paths; weakened by privacy loss and click bias), marketing mix modeling (top-down, needs long history and real spend swings), and incrementality tests (holdout or on-off experiments; the strongest causal evidence, but few at a time). Small budget and short cycle: clean UTMs, last non-direct and a survey beat anything fancier. Several channels: MTA daily plus periodic incrementality on the largest lines. Large spend with offline and brand: mix modeling validated by incrementality. Use incrementality as the tiebreaker when two channels claim one sale.

## Self-reported attribution

Ask at conversion: "How did you first hear about us?" with a pick-list of known channels plus free text. It sees podcasts, word of mouth and dark social that tracking cannot. Recall favors the memorable touch, so treat it as evidence of awareness, not a share of credit.

## Reconcile conflicting numbers

1. Fix one source of truth for the count.
2. Never sum across platforms; de-duplicate to the source total.
3. Trust direction (every source says paid search is up) over absolute match.
4. Break ties with a survey or an experiment; do not turn a platform gap into a multiplier.
5. Report "platforms claim N, we verify M, the delta is over-claim, view-through and untracked", with confidence levels.

## Blind spots

Direct (bookmarks, stripped referrers, app-to-web, dropped tracking), branded search (credit to the thing that made people search), dark social (DMs, chat apps, podcasts), and AI answers that send people via branded search. A large direct and branded share often means the top of funnel works and tracking hides it; rule out existing customers and lost referrers, then check a survey or a test. Say which reading the evidence supports.

## Business-type defaults

B2B with long cycles: CRM as truth, first-touch plus position-based side by side, self-reported at demo and signup, pipeline as the scoreboard. Ecommerce: platform return figures with distrust, mix modeling once spend is material, holdouts on the biggest channels, a post-purchase survey.

## First-party identity

Anonymous visitors get an id and first-touch fields; at each real conversion call identify with a stable id so history merges. The common failure is that nothing calls identify. Audit which conversions are already identified, then close only the gaps, including conversions on a domain you do not own (pass the identifier through the booking or checkout link and write it back). Any implementation is code work outside this skill.
