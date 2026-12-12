# Legion migration · start here

**Superseded launch instructions** — Start with the [A–Z plan](../GO-MIGRATION.md). Codex integrates. Claude executes. Savant audits. Spark takes matched trials. The earlier Claude-led prompt below is retained for context only. Do not relaunch work already underway.

**Claude leads & integrates. SubQ Savant edits one bounded assignment per fresh session. Oracle reviews independently.** This is a proposed execution guide for [#175](https://github.com/Orthic-Labs/legion/issues/175) & [#176](https://github.com/Orthic-Labs/legion/issues/176). Reading it grants no execution, publication or spending authority.

## Paste into Claude

```text
Begin source implementation of A1, A2 & A3 under my workspace rules.
Lead the Legion migration from D:/Claude/legion/docs/architecture/dispatch/README.md.
Use the current approved scope in this chat. Read README, DISPATCH-REVIEW & the four linked designs.
Stay integration owner. Use fresh SubQ Savant sessions for edit-only assignments when available.
Confirm the executor can see this same primary checkout. Never silently substitute a model.
If there is no bridge, give me each complete ready prompt to paste into an existing Savant session.
Start with the readiness checks below. Issue ready A1, A2 & A3 independently.
Keep one owner per file. Continue other ready work when one assignment is blocked.
Preserve every useful deterministic check, model lens, trigger, follow-up & independent challenge.
No port, provider deletion, coverage downgrade or release change on the strength of the design alone.
Own verification, approval requests, commits & rollback. Only Adrian grants approvals.
Report edited, verified & blocked separately.
After the first batch, use NEXT.md within current scope. Never treat a worker's response as acceptance.
```

## Read once

[System](../legion-system.md) · [Audit design](../audit-design.md) · [Coverage floor](../audit-coverage.md) · [Provider map](../audit-provider-map.md) · [Dispatch review](DISPATCH-REVIEW.md)

**First milestone** — Resolve command inconsistencies, demonstrate that absent Audit evidence cannot pass & remove ambiguity from Dispatch. Leave live Audit, installed plugins, release qualification & existing consumers unchanged.

| Ready after preflight | Repository | Assignment | Result to inspect |
|---|---|---|---|
| [A1](A1-commands.md) | Legion | Command metadata & Oracle handoff | Wake explicitly invoked, complete dependencies, one review method |
| [A2](A2-reader.md) | Legion | Read-only ShellCheck comparison | Real missing-evidence case stays UNKNOWN. No scanner execution. |
| [A3](A3-dispatch.md) | Pulse / Membrane | Portable assignment procedure | Unambiguous ownership, scheduling, role mapping & return rules |

These cards are independent. A1 & A2 can share a checkout only with disjoint files. A3 requires the Pulse repository owner. Claude coordinates across repositories. Each repository has one integration owner. No parent gitlink updates. The next assignments, including first-class Go coverage, are in [NEXT.md](NEXT.md).

## Before any worker writes

1. Read live repository instructions & nested overlays. Use primary `main`. At each root run `git rev-parse HEAD`, `git status --short`, `pulse blueprint status`, then `pulse blueprint refresh` if the indexed revision differs from live `HEAD` & `pulse blueprint search <subject>`. Capture revision, generation & freshness. With a stale graph inspect sources directly & report it.
2. Check against authored baselines below. A later documentation commit is expected. Review relevant changes since baseline, including dirty files. Preserve all existing edits. Exclude any contested file until its owner resolves it. Never reset the checkout. For a new file record expected absence.
3. Resolve each worker's actual identity & access. The Legion role describes duties. A role name alone cannot select Savant. Use an existing authorized connection or manual handoff. Do not create chats, install software, upload private files, share credentials or launch paid runs from this guide. Without checkout access, accept a proposed patch as text only. The repository owner inspects it against current source before applying within scope.
4. If using Legion tooling, run `lg-ctx` first. Use an explicit, approved plan with concrete paths. Never select a “latest” plan for this handoff. Track tasks in the host task list or a local lead ledger. Check that all writes are inside the approved plan before activating its guard. A missing integration is a named limitation, never a simulated success.
5. Give each worker the complete linked card plus the live header below. Fill every field. Include Adrian's exact current request & corrections, without inherited conversation. For a manual session the worker must acknowledge its actual checkout & file ownership before editing. Never send the entire project history.
6. Hold HEAD steady within each edit batch. Recheck owned files before application. A changed upstream input, competing edit or correction invalidates the affected assignment. Withdraw it, keep evidence of work already done & reissue against the new state. Never launch two writers on one file, even serially under different IDs for the same change.

```text
Job / card / attempt =
Current verbatim request & corrections =
Repo root / current main SHA / relevant dirty paths =
Blueprint generation / revision / search / limitations =
Executor identity / route (native, manual or unavailable) / allowed mode (edit or text proposal) =
Exact OWN paths with expected starting digests or ABSENT =
Inputs accepted from upstream jobs, with revisions & digests =
Integration owner / independent reviewer =
```

**When pasting manually** — Claude emits the populated header followed by the full card as one message. The worker returns the form at the end of its card. Feed that response back to Claude with the card ID. Claude reads the actual diff. This works without model-to-model messaging.

**If a worker cannot see the files** — Claude supplies only authorized relevant excerpts, original paths & digests in text-proposal mode. The worker identifies any missing input instead of guessing. Only the integration owner may apply that patch after confirming current file identity. No required evidence may be inferred from a proposed patch.

**Delivery evidence** — Record one route per card in Claude's ledger. For `native`, require an actual host session or invocation ID plus the executor's matching acknowledgment. For `manual`, record the returned card ID, attempt, base & executor acknowledgment. For `unavailable`, leave the task unassigned & name the missing access. A generated prompt proves preparation only. Neither Savant route was exercised while writing these guides.

**When only one Savant session is available** — Issue one card at a time in a clean context. Start A2 first because its evidence format feeds B3 & B4. Keep the other assignments ready. Do not reuse one model's unverified reasoning as another worker's instructions.

## Claude's acceptance loop

- Record one row per task with ID, attempt, owner, base, owned paths, dependencies, acceptance evidence, status & next action. Use `ready → assigned → returned → inspected → verified`. Track `blocked` & `superseded` separately. A returned edit may unblock source inspection. It never proves runtime behavior.
- Compare scoped pre/post diffs including new files. Verify no overlapping writes, unexpected deletions, generated drift or changed unrelated files. Ask the same owner to repair omissions. After two identical failures, investigate the shared assumption before trying again. Never discard another worker's edits.
- Use [the acceptance guide](ACCEPTANCE.md) for specific evidence. Independent Oracle receives raw request, corrections, exclusions, artifact & claims, without worker reasoning. It reads only. It never re-runs verification. Missing required proof stays open.
- Integration owner alone handles manifest refresh, projections, verification & local commits in dependency order. Keep generated files with their source changes. Follow repository rules for the exact revision. Compile, build, gate-test, CI, CI-triggering pushes, publication & installation require Adrian's express approval in the executing chat. A request requires complete Class A command, exact commit, scan count, every result, named failures, proposed commands & evidence-backed pass verdict. A queued job is pending.
- Run no parallel verification batches for the same tree. Roll back by disabling the new reader or reverting the isolated owner commit with its matching generated artifacts. Preserve unrelated changes. Report local commits as unpushed. Do not delete a provider while proof is pending.

## Authored baselines

Legion `3b21fecfd648157c2755874f23471238a121261d` · Blueprint `xxh128:356282023242e9b1c7dec3df477feda9`
Pulse `648f09d175c29e4d8521265c6f382f0a39ef86ba` · Blueprint `xxh128:f13f45f08bf568eee20c75562cab7a34`

Both graphs reported fresh at those revisions after Pulse refresh. Rebind every assignment to live source. The migration guides are proposals. Existing contracts govern until their owners adopt changes.
