# Paid Media Monitoring

Read for daily or weekly account checks, anomaly review, budget pacing, creative fatigue and post-launch verification. For one-off health scoring use the platform audit reference instead.

Adapted from the claude-ads monitoring skill (`skills/ads-monitor/SKILL.md`, AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion. Monitoring observes; it changes nothing.

## Procedure

1. Take two or more snapshots with compatible account, timezone, currency, metric and attribution definitions.
2. Check data freshness and finalization windows before comparing periods.
3. Separate expected effects (learning, seasonality, reporting latency, planned changes) from unexplained anomalies.
4. Review pacing, delivery, conversion quality, unit economics, creative fatigue, tracking health, policy status and any changed account objects.
5. Report observations, confidence, likely causes, what to investigate and the thresholds that would trigger a decision.
6. Record each detected failure as a follow-up task with an owner.

## What to check

| Area | Question |
|------|----------|
| Pacing | Spend against the planned budget and any numeric stop threshold |
| Delivery | Limited by budget, bid, audience, or review status? |
| Conversions | Volume and cost against the account's own baseline |
| Tracking | Events still arriving, deduplicated, matched |
| Creative | Frequency and engagement decay |
| Policy | Disapprovals, limited ads, account warnings |

## Rules

- Never alert on a percentage change with a trivial denominator or on incomparable windows.
- When evidence cannot separate noise from a real change, say so.
- Keep recommendations as drafts. Pausing, a budget change or a bid change needs the user's yes for that exact change.
- Platforms report late; name the lag per platform before reading yesterday's numbers.
