# Paid Media Experiments

Read to design or read out an A/B or split test: creative, audience, bid, landing page.

Adapted from the claude-ads experiment skill (`skills/ads-test/SKILL.md`, AgriciDaniel/claude-ads v2.1.0, MIT), rewritten for Legion.

## Design

State, before spend:

- the decision the test informs
- the causal hypothesis, the treatment and the control
- the randomisation unit and the population
- the primary metric, guardrail metrics, the smallest effect worth acting on, and the stopping rule

Then check platform constraints, overlapping experiments, conversion lag, seasonality, interference between arms and measurement quality. Compute sample size and duration from stated assumptions and say which are approximations. Change one decision surface unless the design deliberately estimates interactions. Fix exclusions, quality checks, analysis and decision thresholds in advance.

## Readout

1. Verify assignment integrity and data completeness first.
2. Then estimate the effect with its uncertainty.
3. Give a plain-language decision.

## Do not

- Peek repeatedly and stop on a favourable result.
- Call underpowered noise a winner.
- Generalise beyond the tested population.

A winner roll-out that changes budget or live campaigns needs the user's yes.
