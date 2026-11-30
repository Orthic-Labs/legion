# Snapchat Ads

Read for strategy or audit of Snapchat Ads: Snap Pixel, Conversions API, mobile and app campaigns, AR and Lens formats, catalog (dynamic product) ads. Pair with `server-side-tracking.md`, `attribution.md` and `reporting.md`.

Adapted from the claude-ads Snapchat control reference (AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion. Advisory only; it does not read or change a live account.

## Verify before evaluating

Record objective, placement, geography, measurement path, reporting lifecycle, catalog use, policy and account eligibility. Missing evidence is `unknown`. Pixel, API, report-field, format and policy claims need a dated official source ("as of <date>, source <url>").

## Dated platform facts

As of 2026-10-07:

- Source https://developers.snap.com/marketing-api/Ads-API/changelog : the 6 October changelog documents Unified Attribution, App ID and TARGET_COST eligibility endpoints, and an AI self-declaration field. Get account-specific eligibility; never assume access. September changes include asynchronous HOUR reporting and age-bucket changes.
- Compare reports only with the ad-account timezone and the data-finalization timestamp kept alongside.
- Source https://developers.snap.com/marketing-api/Conversions-API/Deduplication : the documented browser/server deduplication mechanism. Old wording that CAPI v2 would be deprecated in early 2025 does not prove it is gone today; verify the version in use separately.
- Policies: https://values.snap.com/policy/advertising-policies?lang=en-US

## Structure

Campaign, ad squad, ad and creative relationships must be valid and the objective must fit. Optimization, placements and delivery choices should match the declared outcome. Budget, bid, pacing and caps use correct currency units; check this explicitly, since unit mistakes pass silently.

## Audience

Audience, geography, device and first-party targeting must be intentional and eligible for the account and market.

## Creative

Mobile-first and native to the Snap placement. Hold materially different hooks, formats and concepts for testing. AR, Lens, Story, collection and lead formats need their own assets and destinations. Read exact specs from official pages at time of use; none are fixed here.

## Measurement and reporting

Declare the source (Pixel, Conversions API, mobile measurement partner or offline). Events and values must match the objective, with deduplication where needed. App campaigns need the required app measurement setup. State attribution windows and report fields so numbers are comparable. Date boundaries use the account timezone; disclose the finalization window. Large or product-level reports use the asynchronous lifecycle. Use `attribution.md` before comparing with other platforms.

## Audit controls

Result per row: pass, fail, unknown or not applicable.

| ID | Area | Evidence question |
|----|------|-------------------|
| SC-M01 | Measurement | Pixel, API, MMP or offline source declared and verified? |
| SC-M02 | Measurement | Events and values match the objective; dedup where needed? |
| SC-M03 | Measurement | App campaigns carry the required app measurement setup? |
| SC-M04 | Measurement | Attribution windows and report fields explicit and comparable? |
| SC-R01 | Reporting | Dates in account timezone; finalization window disclosed? |
| SC-R02 | Reporting | Large/product-level reports use the async lifecycle? |
| SC-S01 | Structure | Campaign, squad, ad, creative and objective relationships valid? |
| SC-S02 | Structure | Optimization, placements and delivery fit the outcome? |
| SC-A01 | Audience | Audience, geography, device and first-party targeting intentional and eligible? |
| SC-C01 | Creative | Mobile-first and native to the placement? |
| SC-C02 | Creative | Different hooks, formats and concepts to test? |
| SC-C03 | Creative | AR, Lens, Story, collection and lead formats have required assets and destinations? |
| SC-D01 | Retail | Catalog mappings, availability and product-level reporting validate for DPA? |
| SC-B01 | Budget | Budget, bid, pacing and caps viable, in correct currency units? |
| SC-P01 | Policy | Brand safety, age, privacy, regulated-category and review status checked? |
| SC-E01 | Experiment | One decision per test, reporting latency accounted for? |

Unavailable, beta, premium or ineligible features are unscored opportunities.
