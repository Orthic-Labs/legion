# Pinterest Ads

Read for strategy or audit of Pinterest Ads: promoted Pins, shopping and catalog ads, Performance+, Pinterest Tag and Conversions API. Pair with `server-side-tracking.md` for the Conversions API and `attribution.md` for reconciliation.

Adapted from the claude-ads Pinterest control reference (AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion. Advisory only; it does not read or change a live account.

## Verify before evaluating

Record objective, placement, geography, measurement path, claimed-domain and catalog state, privacy choices, policy status and account eligibility. Missing evidence is `unknown`. Catalog, Performance+, collections, targeting, format, policy and availability claims need a dated official source or account evidence ("as of <date>, source <url>").

## Dated platform facts

- Objective migration: as of 2026-10-07, source https://developers.pinterest.com/docs/work-with-ads/try-out-campaign-objective-type-simplification/ , the SALES and LEADS objectives are in production. Restrictions on creating legacy objectives are scheduled for 2027-02-01, and archival of listed legacy campaigns for 2027-04-30. Vendor dates can move; recheck the API changelog (https://developers.pinterest.com/docs/changelog/changelog/) before advising. While both exist, reports need filters covering current and legacy objective values.
- Policy: as of 2026-10-07, source https://policy.pinterest.com/en/advertising-guidelines , a policy update previewed for 2026-11-12 was not the active policy on that date. Check the current text before a compliance verdict.
- Conversions API: https://help.pinterest.com/en/business/article/the-pinterest-api-for-conversions (the upstream's registered source for it).

## Structure and bidding

- Objective, optimization event and campaign type must match the business outcome; a bid or budget that cannot buy enough of the chosen event is a structure fault, not a bidding one.
- Performance+ and similar automation should be a deliberate, eligibility-checked choice, not a default left on.
- Pinterest is search and discovery intent: judge first-party, interest and keyword audiences, and any expansion, against that intent, and measure expansion rather than assuming it helps.

## Measurement

Declare the source: Pinterest Tag, Conversions API, a mobile measurement partner, or offline upload. When browser and server both send an event, use event IDs or the documented deduplication field. Review diagnostics, latency and representative test events. Privacy flags and data-use choices must match the geography and consent state. Details in `server-side-tracking.md`.

## Catalog and shopping

Check required fields, variants, prices, availability, links and images; make sure refreshes stop stale or out-of-stock items serving. The claimed domain, destination URL and tracking parameters must agree, and the landing page must keep the Pin's product and promise.

## Creative

Pins must meet the current format requirements (read them from the official page at time of use; none are fixed here). Cover materially different concepts, formats and funnel stages. Disclose AI-generated content where policy requires.

## Audit controls

Result per row: pass, fail, unknown or not applicable.

| ID | Area | Evidence question |
|----|------|-------------------|
| PN-M01 | Measurement | Tag, API, MMP or offline source declared and verified? |
| PN-M02 | Measurement | Browser and server events deduplicated by event ID? |
| PN-M03 | Measurement | Event quality, latency, diagnostics and test events reviewed? |
| PN-M04 | Measurement | Privacy flags match geography and consent? |
| PN-R01 | Retail | Catalog fields, variants, prices, availability, links and images validate? |
| PN-R02 | Retail | Refreshes keep stale or unavailable products from serving? |
| PN-R03 | Retail | Claimed domain, destination and tracking consistent? |
| PN-S01 | Structure | Objective, optimization event and campaign type match the outcome? |
| PN-S02 | Structure | Automation such as Performance+ intentional and eligible? |
| PN-A01 | Audience | First-party, interest, keyword and expansion choices fit search/discovery intent? |
| PN-C01 | Creative | Pins meet format requirements and state value without unsupported claims? |
| PN-C02 | Creative | Diverse concepts, formats and funnel stages? |
| PN-C03 | Creative | Landing page keeps the Pin promise, product and tracking parameters? |
| PN-B01 | Budget | Budget and bidding viable for the optimization event and data volume? |
| PN-P01 | Policy | Merchant, creative, privacy, AI-disclosure and regulated-category duties reviewed? |
| PN-E01 | Experiment | One decision per test with audience, window and success measure declared? |

Unavailable, beta, premium or ineligible features are unscored opportunities. Practitioner material may add context but never replaces official sources.
