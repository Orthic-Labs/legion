# Reddit Ads

Read for strategy or audit of Reddit Ads: conversation and community placements, Reddit Pixel, Conversions API, catalog and dynamic product ads. Pair with `server-side-tracking.md` and `attribution.md`.

Adapted from the claude-ads Reddit control reference (AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion. Advisory only; it does not read or change a live account.

## Verify before evaluating

Record objective, placement, geography, identity, measurement path, catalog use, reporting definitions, policy and account eligibility. Missing evidence is `unknown`. Targeting, format, policy and catalog claims need a dated official source ("as of <date>, source <url>").

## Dated API changes

As of 2026-10-12, source https://ads-api.reddit.com/docs/v3/history :

- From 2026-09-30, creating an onsite Lead Generation Form returns `410 Gone`; existing forms can still be retrieved and ads using onsite forms are paused. Plan lead capture through the destination site instead.
- From 2026-09-23, creative writes must set `enhancements.user_generated_content.enroll_status`; the removed `enhancements.allow_user_generated_content` field returns HTTP 400.
- From 2026-09-21, new campaign objective values roll out while legacy values keep working. Campaigns made with the new objectives return the new values, which breaks anything that stores, maps or reports on objective names. `use_catalog` was added and applies only to SALES objectives that need a catalog. Read Reddit's mapping table before comparing objectives across accounts or dates.
- From 2026-10-01, SALES and LEAD_GENERATION objectives are supported in Create Campaign for Max campaigns.
- From 2026-12-08, report requests with an `HOUR` breakdown over more than seven days, or with unsupported breakdown combinations, return 400. Until that date it is a migration deadline, not current behaviour.

Supported conversion events: https://business.reddithelp.com/articles/Knowledge/supported-conversion-events .

## Structure and audience

- Objective and optimization event must match the business outcome. Keep prospecting and retargeting distinguishable and add exclusions so they do not bid against each other.
- Community, interest, keyword and first-party targeting should each be backed by the offer and by evidence. Treat audience expansion as a test to measure, not a given.

## Creative

Reddit rewards ads that read naturally in the chosen placement and community; promotional tone that ignores the community context tends to be rejected by readers. Keep the ad promise, the comment context and the landing page consistent, and hold several different concepts and hooks ready to test. Read exact format limits from the official page at time of use.

## Measurement

Name the primary conversion source and its owner. Map Pixel or Conversions API events to the business conversion taxonomy, and deduplicate when both paths send the same event. Review Events Manager diagnostics and representative test events. See `server-side-tracking.md`.

## Catalog

When commerce formats run, check catalog fields, availability, prices, links and refresh behaviour, and that dynamic product ads map to the right catalog and measurement source.

## Audit controls

Result per row: pass, fail, unknown or not applicable.

| ID | Area | Evidence question |
|----|------|-------------------|
| RD-M01 | Measurement | Primary conversion source and owner identified? |
| RD-M02 | Measurement | Pixel/API events match the business conversion taxonomy? |
| RD-M03 | Measurement | Pixel and server events deduplicated? |
| RD-M04 | Measurement | Diagnostics and test events reviewed? |
| RD-S01 | Structure | Objective and optimization event match the outcome? |
| RD-S02 | Structure | Prospecting vs retargeting distinct, with exclusions? |
| RD-A01 | Audience | Community, interest, keyword or first-party targeting supported by evidence? |
| RD-A02 | Audience | Expansion deliberate and measured? |
| RD-C01 | Creative | Reads naturally in the placement and community? |
| RD-C02 | Creative | Different concepts, hooks and formats to test? |
| RD-C03 | Creative | Ad promise, comment context and landing page consistent? |
| RD-R01 | Retail | Catalog fields, availability, prices, links and refresh healthy? |
| RD-R02 | Retail | Dynamic product ads map catalog and measurement source? |
| RD-B01 | Budget | Budget and bid viable for objective, data volume and test design? |
| RD-P01 | Policy | Brand safety, placement, regulated-category and privacy controls reviewed? |
| RD-E01 | Experiment | Isolated decision, success criteria, no overlapping changes? |

Unavailable, beta, premium or ineligible features are unscored opportunities.
