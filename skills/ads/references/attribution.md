# Cross-Platform Attribution

Read when comparing, reconciling or totalling results from more than one source: ad platforms, GA4, mobile measurement partners (AppsFlyer, Adjust, Branch, Singular), Apple AdServices or AdAttributionKit, offline or CRM conversions. Platform-specific setup lives in `conversion-tracking.md`.

Adapted from the claude-ads attribution skill (`skills/ads-attribution/SKILL.md`, AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion.

## Procedure

1. Declare the business conversion, its value, the data window, timezone, currency and the decision the analysis must support.
2. Inventory every source (browser, server, platform, analytics, MMP, offline, app) with its identity, counting, deduplication and privacy rules.
3. Reconcile comparable events and explain gaps caused by eligibility, view-through rules, consent, modeled data, conversion lag, thresholds or scope.
4. Keep measurement quality (is the data sound) apart from platform-reported performance (what the platform claims).
5. Return findings, contradictions, confidence, missing evidence and a measurement improvement plan.

No platform is ground truth by default. Recommend an attribution model only when the operator's decision context is known.

## Comparability gate

Do not add or net sources together until they share, or are explicitly normalised to, the same:

- conversion event and value definition
- attribution window and click/view scope
- counting method (every conversion vs one per click) and deduplication identity
- timezone and currency
- attribution model
- treatment of modeled data

Until then show the figures side by side with their definitions and compute no total. Example: a 7-day Meta figure and a 30-day Google figure cannot be summed; reconcile windows and definitions first, then aggregate only the newly comparable set.

## Reading the gaps

| Gap | Check first |
|-----|-------------|
| Platform total exceeds the business total | Overlap: each platform claims the same sale; view-through credit; windows |
| Platform total below the business total | Consent loss, blocked tags, missing server events, offline sales |
| Day-level drift | Timezone mismatch; finalization lag; late conversions |
| Value mismatch | Currency, tax, shipping, refunds, test orders |

## Decision outputs

State which number answers which question: platform-reported for in-platform optimization, reconciled business data for budget moves between platforms. Any budget shift or bid change that follows needs the user's yes (see `SKILL.md`).
