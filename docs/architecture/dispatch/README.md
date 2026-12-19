# Legion migration · start here

Use the [A–Z plan](../GO-MIGRATION.md) for dependencies & the [acceptance checklist](ACCEPTANCE.md) for evidence. Track migration in [#175](https://github.com/Orthic-Labs/legion/issues/175) & Dispatch in [#176](https://github.com/Orthic-Labs/legion/issues/176). These cards grant no authority.

Card IDs A1–A3, B1–B5, C1–C2 & D are handoff cards, not plan outcomes. They map to plan rows so the letters never collide. A1 serves D. A2 serves K & L. A3 serves J & I. B1 serves D. B2 serves G. B3 serves N. B4 serves Q. B5 serves I. C1 serves M, O & P. C2 serves R & T. Card D serves X, Y & Z1. Z2 is the final cross-repository handoff.

## Ownership & final location

The temporary active source for skill assets is Legion `skill-library/` (the entire former Membrane skill-library). Existing `skills/` & all tooling stay in Legion until full Go parity. The shared install stays pinned & `adapters/plugin/library.lock.json` is not re-pinned. The former Pulse skill source is frozen & read-only. Prana is the host runtime.

The move comes last. After Go parity is verified, one move relocates all skill assets to Membrane. That covers commands, scripts, engine, evals, aliases, packaging, skill hooks & tools. Legion keeps agent roles, cards, authority, SOUL & doctrine only. No card moves anything early. Only skill-library paths move. Pulse runtime & consumer paths stay in Pulse.

## Operator guides

[Frozen scope](FROZEN-SCOPE.md) · [Provider comparison](PROVIDER-CHECK.md) · [Skill evidence](SKILL-EVALS.md)

## Who does what

Codex integrates. Prefer Claude CLI Haiku for mechanical tasks. Use Sonnet for decisions where valid output could mask incorrect behavior. Pi runs SubQ Savant 1.4 read-only for architecture & adversarial coverage review. Use Muse Spark for paired trials on the same inputs as Haiku, with blind grading & separate outputs. Oracle independently checks completed work.

Keep up to ten ready assignments active, counting cross-repository owners. Refill each free slot from the dependency table. First inspect prior returns & in-flight work. Never duplicate an assignment to fill capacity. Keep two matched read-only samples separate from changes to shared files. If a model is unavailable, report it & advance another ready task.

## Read once

[System](../legion-system.md) · [Audit design](../audit-design.md) · [Coverage floor](../audit-coverage.md) · [Provider map](../audit-provider-map.md) · [Dispatch review](DISPATCH-REVIEW.md)

**First milestone** — Resolve command inconsistencies, demonstrate that absent Audit evidence cannot pass & remove ambiguity from Dispatch. Leave live Audit, installed plugins, release qualification & existing consumers unchanged.

| Ready after preflight | Repository | Assignment | Result to inspect |
|---|---|---|---|
| [A1](A1-commands.md) | Legion | Command metadata & Oracle handoff | Wake explicitly invoked, complete dependencies, one review method |
| [A2](A2-reader.md) | Legion | Read-only ShellCheck comparison | Real missing-evidence case stays UNKNOWN. No scanner execution. |
| [A3](A3-dispatch.md) | Legion (`skill-library/`) | Portable assignment procedure | Unambiguous ownership, scheduling, role mapping & return rules |

A2 discovery can start immediately. A2 implementation needs the verified baseline & Go layout from steps C & E. A1, A2 & A3 can share the Legion checkout only with disjoint files, and each file has one writer. A3 needs no Pulse write. Codex coordinates & is the Legion integration owner. No parent gitlink updates. The next assignments, including first-class Go coverage, are in [NEXT.md](NEXT.md).

## Before any worker writes

1. Read live repository instructions & nested overlays. Use primary `main`. At each root run `git rev-parse HEAD`, `git status --short`, `pulse blueprint status`, then `pulse blueprint refresh` if the indexed revision differs from live `HEAD` & `pulse blueprint search <subject>`. Capture revision, generation & freshness. With a stale graph inspect sources directly & report it.
2. Check against authored baselines below. A later documentation commit is expected. Review relevant changes since baseline, including dirty files. Preserve all existing edits. Exclude any contested file until its owner resolves it. Never reset the checkout. For a new file record expected absence.
3. Resolve each worker's actual identity & access. The Legion role describes duties. A role name alone cannot select Savant. Use an existing authorized connection or manual handoff. Do not create chats, install software, upload private files, share credentials or launch paid runs from this guide. Without checkout access, accept a proposed patch as text only. The repository owner inspects it against current source before applying within scope.
4. If using Legion tooling, run `legion ctx` first. Use an explicit, approved plan with concrete paths. Never select a “latest” plan for this handoff. Track tasks in the host task list or a local lead ledger. Check that all writes are inside the approved plan before activating its guard. A missing integration is a named limitation, never a simulated success.
5. Give each worker the complete linked card plus the live header below. Fill every field. Include Adrian's exact current request & corrections, without inherited conversation. For a manual session the worker must acknowledge its actual checkout & file ownership before editing. Never send the entire project history.
6. Hold HEAD steady within each edit batch. Recheck owned files before application. A changed upstream input, competing edit or correction invalidates the affected assignment. Withdraw it, keep evidence of work already done & reissue against the new state. Never launch two writers on one file, even serially under different IDs for the same change.

```text
Job / card / attempt =
Current verbatim request & corrections =
Repo root / current main SHA / relevant dirty paths =
Blueprint generation / revision / search / limitations =
Executor identity / route (CLI, native, manual or unavailable) / allowed mode (edit, read-only or text proposal) =
Exact OWN paths with expected starting digests or ABSENT =
Inputs accepted from upstream jobs, with revisions & digests =
Integration owner / independent reviewer =
```

**When pasting manually** — Codex emits the populated header followed by the full card as one message. The worker returns the form at the end of its card. Feed that response back to Codex with the card ID. Codex reads the actual diff. This works without model-to-model messaging.

**If a worker cannot see the files** — Codex supplies only authorized relevant excerpts, original paths & digests in text-proposal mode. The worker identifies any missing input instead of guessing. Only the integration owner may apply that patch after confirming current file identity. No required evidence may be inferred from a proposed patch.

**Delivery evidence** — Record one route per card in Codex’s ledger. For `CLI`, retain invocation ID, requested & reported model, exit status, output & scope. An empty response cannot count as a review. For `native`, require an actual host session or invocation ID plus the executor's matching acknowledgment. For `manual`, record the returned card ID, attempt, base & executor acknowledgment. For `unavailable`, leave the task unassigned & name the missing access. A generated prompt proves preparation only.

## Codex’s acceptance loop

- Record one row per task with ID, attempt, owner, base, owned paths, dependencies, acceptance evidence, status & next action. Use `ready → assigned → returned → inspected → verified`. Track `blocked` & `superseded` separately. A returned edit may unblock source inspection. It never proves runtime behavior.
- Compare scoped pre/post diffs including new files. Verify no overlapping writes, unexpected deletions, generated drift or changed unrelated files. Ask the same owner to repair omissions. After two identical failures, investigate the shared assumption before trying again. Never discard another worker's edits.
- Use [the acceptance guide](ACCEPTANCE.md) for specific evidence. Independent Oracle receives raw request, corrections, exclusions, artifact & claims, without worker reasoning. It reads only. It never re-runs verification. Missing required proof stays open.
- Integration owner alone handles manifest refresh, projections, verification & local commits in dependency order. Keep generated files with their source changes. Follow repository rules for the exact revision. Compile, build, gate-test, CI, CI-triggering pushes, publication & installation require Adrian's express approval in the executing chat. A request requires complete Class A command, exact commit, scan count, every result, named failures, proposed commands & evidence-backed pass verdict. A queued job is pending.
- Run no parallel verification batches for the same tree. Roll back by disabling the new reader or reverting the isolated owner commit with its matching generated artifacts. Preserve unrelated changes. Report local commits as unpushed. Do not delete a provider while proof is pending.

## Authored baselines

Legion current `acecea27c74ed1e54db5db72f6a1501d21ec6287` · Blueprint `xxh128:a43e8f86a7de55f27918a585ed3f2bb7`
Legion authored `3b21fecfd648157c2755874f23471238a121261d` · Blueprint `xxh128:356282023242e9b1c7dec3df477feda9`
Pulse authored `648f09d175c29e4d8521265c6f382f0a39ef86ba` · Blueprint `xxh128:f13f45f08bf568eee20c75562cab7a34` · frozen, read-only

The authored graphs reported fresh at those revisions after Pulse refresh. The current Legion pair comes from the owner's status at assignment time. Rebind every assignment to live source. The migration guides are proposals. Existing contracts govern until their owners adopt changes.
