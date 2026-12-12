# X Ads

Read for strategy or audit of X (formerly Twitter) Ads: promoted posts, keyword and conversation targeting, X Pixel, Conversions API, app campaigns. Pair with `server-side-tracking.md` and `attribution.md`.

Adapted from the claude-ads X control reference (AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion. Advisory only; it does not read or change a live account.

## Verify before evaluating

Record objective, placement, geography, measurement path, report definitions, policy, brand-safety controls and account eligibility. Missing evidence is `unknown`. The upstream grounds only website conversion tracking (https://help.x.com/en/business-and-advertising/about-conversion-tracking). Conversions API, app and offline measurement, targeting, format, policy, API and availability claims need a dated official source ("as of <date>, source <url>") or account evidence; until then label them unverified and give no figures.

## Structure and audience

- Objective and optimization event match the business outcome; campaign, line item or ad group and creative objects are valid and eligible.
- Keyword, conversation, interest, follower-lookalike, geography and first-party choices each need evidence. Keep prospecting, retargeting and exclusions from overlapping unintentionally.

## Creative

Copy and media must fit the chosen format and placement and keep the landing-page promise. Cover several different hooks, concepts and formats. Where the placement exposes replies, read the conversation around the ad before launch. Read format limits from the official page at time of use.

## Measurement and reporting

Declare the source: X Pixel, Conversions API, mobile measurement partner or offline. Conversion events must avoid sensitive categories and follow X's data-use policy. Document identifiers, event values and browser/server deduplication. App campaigns need a supported mobile measurement path. Keep date window, attribution, currency and metric definitions consistent, and keep organic engagement separate from paid attribution and optimization claims. See `attribution.md`.

## Brand safety

Review adjacency, regulated categories, privacy and account-status risk before spending; adjacency controls differ by account, so confirm what is available rather than assuming.

## Audit controls

Result per row: pass, fail, unknown or not applicable.

| ID | Area | Evidence question |
|----|------|-------------------|
| XA-M01 | Measurement | Pixel, API, MMP or offline source declared and verified? |
| XA-M02 | Measurement | Events avoid sensitive categories and meet X data-use policy? |
| XA-M03 | Measurement | Identifiers, values and browser/server dedup documented? |
| XA-M04 | Measurement | App campaigns use a supported measurement path? |
| XA-S01 | Structure | Objective and optimization event match the outcome? |
| XA-S02 | Structure | Campaign, line item, creative and account eligibility valid? |
| XA-A01 | Audience | Keyword, conversation, interest, lookalike, geography and first-party choices evidence-based? |
| XA-A02 | Audience | Prospecting, retargeting, exclusions and expansion free of unintended overlap? |
| XA-C01 | Creative | Copy and media fit format, placement and landing-page promise? |
| XA-C02 | Creative | Distinct hooks, concepts and formats? |
| XA-C03 | Creative | Replies and conversation context considered? |
| XA-B01 | Budget | Budget, bid, pacing and optimization state viable for the evidence? |
| XA-R01 | Reporting | Window, attribution, currency and metric definitions consistent? |
| XA-R02 | Reporting | Organic signals kept apart from paid attribution? |
| XA-P01 | Policy | Brand safety, adjacency, regulated category, privacy and account-status risks reviewed? |
| XA-E01 | Experiment | One decision per test, declared window and success measure? |

Unavailable, beta, premium or ineligible features are unscored opportunities.
