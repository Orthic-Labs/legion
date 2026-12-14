---
name: verify
description: "Before saying done, fixed or passing: run every gate with lg-verify and exercise the real behavior."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [done, fixed, passing, works]
    roles: [oracle]
    version: 1.0.1
    effects: [source-read, process-exec]
    host_requirements: [lg-verify]
    phone_capable: false
---
# verify: evidence before claims

1. `lg-verify` runs the ladder for the task's depth (typecheck, lint, tests, each acceptance check of the active task, and an external receipt if configured) and records the result for the exact current tree, every file included except `verify.ignore` (docs, build output). It skips the run when that exact tree already passed. Each acceptance criterion gets its own result, and only its own pass proves it: a command that ran no test is not-run. Before the work, `lg-verify --baseline` records where each criterion starts (`--expect-fail <id>` for one that must start red). While iterating, `lg-verify --rung 1` or `--rung 2` is fine for speed, but **only a full `lg-verify` counts**: the stop gate rejects partial, failed and stale runs and runs during which the code changed.
   A receipt and a build cache answer different questions. A receipt is fresh only for the exact tree, policy and gate revision it names; a cached build is reusable when its real inputs are unchanged. So a change to gate metadata alone is no reason to clean or rebuild, and a reused build is never a reason to accept a stale receipt. Check each on its own terms.
2. The integration owner is the only checker, on the primary checkout: after each slice when working inline, after each group of delegated slices, never once at the end. Workers run none of this. Checks by language and moment: `legion:build` (`references/checks.md`).
3. Gates passing is not the feature working. Exercise the behavior once for real, starting with the task's first acceptance check, the command a real user would run on the built artifact: run the CLI, endpoint or script with a realistic input, run the specific test that encodes the acceptance check, or open the UI and look. Check the real target the user named, not a proxy.
4. Report each check with one of four words, nothing in between:
   - **pass**: ran and succeeded (quote the summary line);
   - **fail**: ran and failed (quote the decisive line);
   - **blocked**: could not run here (say what blocked it: missing service, credentials, platform);
   - **not-run**: you did not run it (say why).
   Never describe a not-run or blocked check as passing, and never say "should work". Name the highest rung actually proven (`verified@R0`), never a bare "verified". In a managed repository, pass or fail comes from the gate's result file and the R0 verdict, never from an agent's statement; R0 is static evidence only, and a gate job that is queued, running or testing is pending.
5. A session may end while the work is unverified, but the status stays unverified (`lg-verify --status`), the next session starts by saying so, and merging, releasing or publishing asks the user first. A task at depth 3 also needs an Oracle completion validation of the tree.
6. No verify commands detected (`lg-verify` says so)? Ask the user for the test command once, and suggest adding it to `.legion/config.json` under `verify.commands` (the user approves that edit).

Without this: no "done", "fixed" or "works". The stop gate blocks a finished-sounding reply when code changed and no full passing verification exists for it, and it rechecks the diff for weakened tests, debug leftovers and gate changes.
