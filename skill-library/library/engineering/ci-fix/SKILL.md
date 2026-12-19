---
name: ci-fix
description: "A CI run failed: fix it from classified failures (real, flaky, infra, lint, dependency, config), not raw logs."
argument-hint: "[--run ID]"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [ci failed, failing checks]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec, network-request]
    host_requirements: [legion ci, legion verify, github-cli]
    phone_capable: false
---
# ci-fix: triage first, then fix only what is real

Run `legion ci $ARGUMENTS` first (add `--run ID` when one was given). Each block it prints has a label (from the decision model when configured), the failing test ids, a squeezed excerpt and a full-log path. Classify from that saved output before rerunning anything; rerun only after something relevant changed. Act by label:

- **lint**: run the project's formatter or linter fix locally, commit `style: ...` or `chore: lint`.
- **real**: reproduce locally with the exact failing test id, then apply `legion:debug`.
- **flaky**: never rerun a failed test to see it pass. Reproduce it with the failing test id over repeated runs (vary seed and order), treat it as real until a cause is named, and note it for `legion:learn`.
- **dependency**: regenerate the lockfile with the package manager; never hand-edit it.
- **infra** (the log names a lost runner, the network or a quota): rerun the failed jobs once without asking (`gh run rerun <run> --failed`); a second failure is reported with its decisive line.
- **config**: report the decisive line to the user. For both: do not change product code to work around CI machinery.
- **review** or unclassified: read that block's excerpt (and full-log ranges if needed) and decide.

Then push, following the push policy in `legion:commit`, and wait once (`gh pr checks --watch --fail-fast`, or the host's own CI event); never loop on status calls. Report per job: label, action, result.
