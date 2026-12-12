# Codex's integration checklist

**Source review can accept an edit for integration. Runtime acceptance requires observed behavior on the intended target.** Keep the previous implementation active until both are satisfied. Worker text, model votes & empty reports do not establish coverage.

## First batch

| Card | Inspect immediately | Evidence required to finish |
|---|---|---|
| A1 | Compare Wake metadata, scheduler dependency, Oracle handoff & Council declaration against their sources. Confirm no generated edits. | Explicit Wake works, implicit Wake stays off, no scheduler means unavailable. Oracle receives raw request & corrections, refuses self-review & leaves missing evidence unresolved. Dependency paths resolve in installed layout. |
| A2 | Trace one obligation from frozen plan through all batches, source digests, ledgers & receipts. Confirm no process launch or writes. | Historical incomplete input yields UNKNOWN. Real current runs demonstrate clean, diagnostic, missing, truncated, mismatched & partial evidence. Repeated import produces stable results. An authenticated complete difference stays visible. |
| A3 | Walk [Dispatch examples](DISPATCH-REVIEW.md#acceptance-examples-for-a3--b1). Check body limit, no overlapping writers & one explicit activation path. | Actual fresh executor receives only its slice. Disconnected executor leads to a manual handoff. No automatic role substitution. Bad base is rejected. A return without evidence never becomes verified. |

### Real evidence available now

At planning time the local Legion archive contained 28 plans. None named ShellCheck. `.audit/2026-08-27-goal-final-v4/report.json` declared schema 4 & incomplete. Use it only for the missing-evidence case if still present. Keep raw runs local. No new run was requested.

For a positive comparison, obtain a legitimate prior plan, inventory, source identities, accepted observations, terminal report & matching trusted receipts. If unavailable, record exactly what is missing. The issuer should expose missing evidence through its existing mechanism. Do not reverse-engineer trust from a file hash or generate substitute receipts.

## Ownership & verification order

1. Compare each worker's declared paths with actual changes, including untracked files. Check every new file was absent at assignment time. Reconcile changes against the recorded base. Quarantine unexpected edits for the owner without reverting other work.
2. Inspect source & request independent Oracle review on returned work. Attach final evidence for completion claims once available. Re-review affected outputs after material change. Keep the same repair owner.
3. Legion owner controls `skill-library/tools/manifest.py`, the resulting manifest & packaged library until the final move. Confirm its exact bytes, version & contents. Compare against `adapters/plugin/library.lock.json`. Distinguish the source manifest from a packaged manifest containing additional metadata. Do not hand-edit digests.
4. Legion owner controls generated projections & plugin manifest checks through the repository's approved route. Consult `contracts/C02-skill-frontmatter.md`, `contracts/C03-role-card.md`, `contracts/C10-naming-and-invocation.md`, `adapters/generate.py` & applicable workspace rules. The lock stays pinned & the shared install is unchanged. Re-pinning belongs to the final move to Membrane. A1 & A3 are both inspected against the existing pin.
5. Determine allowed commands from live gate configuration. Verify changes under the exact commit being reported. Never bypass Class A, launch gate tests without authorization or count pending evidence as green. Record a separate status for each platform & host. Never report successful installation from source inspection.
6. Keep one commit per coherent change in each repository. Revalidate after any change in inputs. Retain old reader, lock & matching projections for rollback. Do not change a parent gitlink or push by default.

## Parity record for B3, B4 & C1

Attach a row per real case to the existing owner evidence store or task ledger. This is a comparison template, not a new runtime schema.

```text
provider or lens / unit / question =
repository / revision / policy / inventory / platform / variant =
required evidence / provenance / actual observations =
previously checked / excluded / unresolved =
successor checked / excluded / unresolved =
known defect / corrected case / new false positives =
follow-up / independent challenge / reviewer =
lost paths, obligations, defects or availability =
outcome / remaining gap / rollback =
```

A missing observation stays open. Normalize paths before comparing sets. Preserve original path spelling for evidence. Never let a sampled success replace exhaustive coverage. For high-impact findings, check actual consequence & independent challenge. For a model change, compare the same blind inputs, repeat unstable cases & inspect disagreement. Retain every useful confirmed detection even if it is advisory.

## Copy to an independent Oracle

```text
Read only. Reconstruct requested behavior from the attached raw request, corrections
& exclusions. Inspect these changed files, consumers & primary evidence at the named
revision. Check scope, duplicate owners, unsupported claims, rollback & lost coverage.
Do not execute checks, edit files, produce receipts or rely on the worker's verdict.
Return scope, inspected evidence, exclusions & the applicable Oracle verdict.
Name each unresolved required check explicitly. No pass from missing evidence.
```

## Codex's handoff back to Adrian

```text
Integrated locally / commits / unpushed =
Verified on actual targets =
Edited but unverified =
Coverage preserved / gaps discovered =
Blocked operations & exact missing evidence =
Next independent assignment =
```
