# Campaign Launch

Read when drafting a launch plan or when asked to create, publish, activate or upload a campaign. The default output is a draft.

Adapted from the claude-ads launch skill (`skills/ads-launch/SKILL.md`, AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion.

## Draft requirements

Refuse to call a draft ready if it lacks any of: account and object scope, objective, conversion event, budget, dates, targeting, assets, destinations, measurement, policy eligibility. Pull these from the preflight in `SKILL.md`.

## The change plan

List each proposed object with: before and after state, blast radius, learning impact, owner, success measure, verification window, rollback.

## Applying

Applying a live change needs the user's yes for that exact plan with the amount stated (see `SKILL.md`, Approval and access). Then:

1. Make the smallest reversible change.
2. Verify the remote state matches the plan.
3. Keep a record of what changed, and how to roll it back.

Stop instead of applying when a spend ceiling is missing, account state differs from the plan, tracking is incomplete, a policy review failed, or the access needed is not available. Do not delete campaigns permanently; pause or archive only, and only with the user's yes.
