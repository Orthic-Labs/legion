# Design it twice, and the red flags

Loaded by `architect` for `D1` and `D2` designs. Skip it for `D0` and for a diff that fits in the chat.

## Two shapes from opposing constraints

One shape is a guess. Write two that differ in who owns the state or where the boundary runs, plus
the smallest change or no change at all. Force them apart by giving each the opposite constraint:

| Shape A must | Shape B must |
| --- | --- |
| keep one owner of the state and take every write through it | let each caller hold its own state and reconcile |
| expose one deep call that hides the sequence | expose small steps the caller composes |
| add no process, service or dependency | move the work behind a process or storage boundary |
| change the callers once, atomically | keep old callers working unchanged |

Pick the two rows the drivers actually argue about. For each shape give five lines: the main call
site, the state owner, what gets easier, what gets harder later, and how it fails. Compare on the
drivers only. A shape that differs from the other in names or file layout is the same shape.

## Eight agent-aware red flags

Each one is a way a design written by a model looks complete and is not. Revise before recommending.

1. **Layer for its own sake.** A manager, service, factory or adapter with one implementation and one
   caller. Delete it and call the thing.
2. **Invented present.** A function, flag, table or file the design relies on that was not read in this
   turn. Cite `path:line` or mark it new.
3. **Second owner.** The same state written or cached in two places with no rule for disagreement.
4. **Flag instead of type.** A boolean or optional field that makes an illegal combination possible.
5. **Happy path only.** No answer for a timeout, a partial write, a duplicate delivery or a restart
   between two steps.
6. **Permanent migration.** A shim, dual write or fallback with no date or condition that removes it.
7. **Proof by assertion.** "Faster", "safer" or "scales" with no number, probe or counterexample.
8. **Work moved to the caller.** The new interface needs the caller to know the order, the retry or the
   invariant the module was meant to hide.

## Decomposition rules

Use these when the choice reshapes modules or interfaces, after the drivers and invariants are known.

1. Choose a responsibility boundary from the drivers, not from the technology.
2. Give every responsibility one element, with its ownership, information authority and lifecycle.
3. State what a caller must know beyond the types: invariants, operation order, configuration and
   error behavior.
4. **Deletion test.** If removing the module makes the complexity disappear, it was a pass-through. If
   the complexity spreads across callers, name what the module saves them.
5. Put a seam only where a dependency really varies or a required test must substitute it. Keep
   test-only seams private.
6. Walk each shape through the chosen scenarios. Prefer tests through the public interface, and keep
   existing coverage until the new interface covers it.
7. Stop at the level that can change the decision. Leave the rest to implementation.

## Example

Partner imports must survive duplicate delivery and a restart. Shape A: the import boundary records a
receipt before it acknowledges, and the job-state owner alone holds progress. Shape B: each worker
keeps its own progress and a sweeper reconciles. A wins on duplicate delivery; B wins only if workers
must run while the state owner is down. Do not choose a queue or a database until that driver needs it.

## 7. Mechanical self-review, fresh-reader stamp & slim ADR

- **4-point self-review:** (1) every driver covered, (2) zero placeholders/TBD, (3) type/ID/field names consistent, (4) caller sketches and tables unambiguous.
- **Fresh-reader `D2` check:** send *only* the doc + cited interfaces to one fresh reader (`legion:oracle`, or `egm-review` if installed) and stamp: `review: <reader|degraded-single-context> · N findings · X resolved · Y open`.
- **Slim ADR (`docs/adr/NNNN-<slug>.md`, <=25 lines):** write *only* when hard to reverse, surprising without context, AND a real trade-off. Include `Status`, `Product outcome`, `Context` (`<=10` lines), `Decision & rejected alternative`, `Riskiest assumption + test`, and `Cutover / Rollback / Hidden coupling`.
