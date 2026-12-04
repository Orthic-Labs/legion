# Amazon Ads

Read for strategy or audit of Amazon Ads (Sponsored Products, Sponsored Brands, Sponsored Display, DSP, video). Pair with `attribution.md` for reconciliation and `reporting.md` for output.

Adapted from the claude-ads Amazon control reference (AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion. This reference is advisory; it does not read or change a live Amazon account.

## Verify before evaluating

Record these first. Anything missing is `unknown`, not a pass.

- Profile, marketplace, region, currency, timezone and attribution window.
- Seller or vendor relationship, and who owns the retail listing (price, stock, content).
- Which ad products are in use, and whether API or report access exists.
- Reporting grain (campaign, ad group, target, search term, ASIN) and the report lifecycle: Amazon reports are asynchronous, so check status, download, pagination and missing rows before trusting totals.

Current product, policy, metric, attribution, catalog and format claims are unstable. Cite the official page with a date ("as of <date>, source <url>") or label the claim unverified. As of 2026-10-07, source https://advertising.amazon.com/about-api/ , the API overview was the only source the upstream could verify; its creative-acceptance page exposed no reviewable policy text, so do not enforce any creative limit from memory.

## Account structure

- Portfolios group campaigns by product line or objective owner; campaign type, targeting type and naming should show who owns which ASINs and why.
- Evaluate Sponsored Products, Sponsored Brands, Sponsored Display, DSP and video as separate roles with separate goals; do not blend their results into one efficiency number.
- Targeting types each need a stated purpose: automatic (discovery), keyword, product/ASIN, audience, and defensive (own-brand and own-ASIN protection).

## Measurement

- Keep metrics distinct: orders, sales, ACOS, ROAS, TACOS (ad spend against total sales including organic), new-to-brand and retail metrics are not interchangeable.
- Reconcile Amazon Ads attribution with Seller or Vendor Central and with business-level sales before declaring a win (see `attribution.md`).
- Rewrite no benchmark from memory; take targets from the account's own margin and break-even ACOS.

## Retail readiness (check before blaming ads)

Buy Box ownership, stock depth, price competitiveness, review count and rating, detail-page quality, and suppression or listing-quality flags decide whether ad clicks convert. Variation and catalog relationships must support the advertised ASINs. A weak retail state is a finding on the retail owner, and spending more on ads does not fix it.

## Targeting and search terms

- Harvest search terms into keyword campaigns, and add negatives, only with enough query and conversion evidence; state the sample used.
- Keep automatic, manual and defensive targets in separate campaigns so each can be read on its own.

## Creative

Match Sponsored Brands, video, display and Store assets to the format and to the product promise. Hold at least two materially different value propositions or formats available for testing. Take exact asset limits from the official creative page at the time of use.

## Budget and bidding

Budget, bids, placement adjustments and pacing should reflect margin, stock, objective and evidence. Automation changes must respect profile and region scope and any account ceiling. A budget or bid change needs the user's yes for that exact change (see `SKILL.md`, Approval and access).

## Audit controls

Result per row: pass, fail, unknown or not applicable. Unknowns lower evidence coverage. Optional, beta, premium, unavailable or ineligible features are unscored opportunities.

| ID | Area | Evidence question |
|----|------|-------------------|
| AMZ-M01 | Measurement | Profile, marketplace, region, currency, timezone and attribution window explicit? |
| AMZ-M02 | Measurement | Orders, sales, ACOS, ROAS, TACOS, new-to-brand and retail metrics kept apart? |
| AMZ-M03 | Measurement | Async report status, download, pagination and missing rows validated? |
| AMZ-M04 | Measurement | Ads attribution reconciled with Seller/Vendor and business outcomes? |
| AMZ-S01 | Structure | Portfolios, campaign types, targeting and naming reflect product and objective ownership? |
| AMZ-S02 | Structure | Each ad product and DSP/video role evaluated separately? |
| AMZ-T01 | Targeting | Automatic, keyword, product, audience and defensive targeting each have a purpose? |
| AMZ-T02 | Targeting | Search-term harvesting and negatives rest on enough query and conversion evidence? |
| AMZ-R01 | Retail | Buy Box, stock, price, reviews, detail page and suppression risk checked? |
| AMZ-R02 | Retail | Catalog and variation relationships support the advertised ASINs? |
| AMZ-C01 | Creative | Brand, video, display and Store assets match format and promise? |
| AMZ-C02 | Creative | Different value propositions and formats available to test? |
| AMZ-B01 | Budget | Budget, bids, placement adjustments and pacing fit margin, stock, objective and evidence? |
| AMZ-B02 | Budget | Automation changes respect scope, learning impact and ceilings? |
| AMZ-P01 | Policy | Product eligibility, claims, creative, audience and marketplace policy checked? |
| AMZ-E01 | Experiment | One lever per test, with retail, organic, price and stock changes accounted for? |

## Boundaries

- Do not issue universal pause, bid, budget, learning-phase or attribution rules.
- Apply a benchmark only after checking objective, geography, methodology, sample size, conversion lag and account maturity.
- Vendor case studies are context, not evidence for this account.
