---
name: decide
description: Offload one repeated judgment over 5+ items (label, filter, rank, yes/no, risk score) to a cheap decision model with legion decide instead of reading the items yourself.
allowed-tools: [legion decide]
metadata:
  legion:
    domain: core
    tier: always
    triggers: [classify many items, triage, rank files, flaky or real, label commits]
    version: 1.0.1
    effects: [source-read, network-request, process-exec]
    host_requirements: [legion, legion decide, legion hunks, legion files]
    phone_capable: false
---
# decide: typed judgments for pennies

`legion decide` sends typed questions (yes/no, pick one, ordered score) and the evidence to a decision model and gets calibrated probabilities back, with no generated text. One call judges up to 48 items. The items never enter your context.

**Off by default.** Opt in with `{"decide": {"backend": "auto"}}` in `.legion/config.json` or `LEGION_DECIDE_BACKEND=auto`; a key in the environment alone does nothing. With a backend on, the items you pass go to that provider. For private code use a local `LEGION_DECIDE_URL` server. `legion decide doctor` checks the backend, `legion decide usage` shows spend.

**ScaleDown serves one thing.** The commit classifier (`legion decide commit`) is the only ScaleDown caller. It is opt-in, starts in shadow mode, turns on only after `legion decide commit-accuracy` passes, and sends the diff (cut at a stated size) and the matching corpus rows to ScaleDown. The commands below refuse the `scaledown` backend, and no hook calls a model for you.

| Need | Command |
|---|---|
| label many items | `legion decide classify --items x.jsonl --instructions "…" --class a="…" --class b="…"` |
| yes/no per item | `legion decide check --items x.jsonl --question "…" --yes "…" --no "…"` |
| which items matter | `legion decide rank --items x.jsonl --query "…" --top 8` |
| severity or priority | `legion decide score --items x.jsonl --question "…" --level low --level mid --level high` |
| one judgment | `legion decide yes "…" --state-file f`, `legion decide pick "…" --option a="…"`, `legion decide rate "…" --level …` |

Items are JSONL `{"id": …, "text": …}`; producers: `legion hunks --jsonl`, `legion files "<terms>"`, your own `jq`.

**Acting on answers.** `auto`, `yes` and `no` at the default 0.8 threshold are safe to act on when a wrong call is cheap or reversible. `review` and `uncertain` go back to you to judge. Raise the threshold when errors are costly; keep destructive actions behind your own confirmation.

**Use for** CI failure triage, issue and commit labeling, file relevance before reading, whether a log supports a claim, review-comment severity, flaky detection. **Do not use for** generating text or code, math, counting, dates, one item you can judge at a glance, or judgments that need multi-step reasoning.

Question design matters more than the model: pass raw evidence, never your own summary; describe each class by what belongs and what does not; phrase yes/no so "yes" is the thing you look for; order score levels lowest to highest; keep option lists small and distinct. More in `references/question-design.md`.
