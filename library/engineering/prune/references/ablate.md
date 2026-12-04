# prune ablate: does the remaining text earn its context?

Run only when the user asks, or `prune report` recommends it and the user agrees. It spends many agent runs.

## Before any run

1. **Tasks.** One or two real tasks from the repository, each with an objective rubric (points per requirement) and probe tests that exercise the built result, including stress cases.
2. **Pre-register the prune rule** in the ledger before the first run, for example: drop the larger text set unless its median score beats the smaller set by at least 2 points. Do not change it after seeing scores.
3. **Conditions**, on commits that differ only in the text under test:
   - A: full current instructions and skills.
   - B: domain-only instructions.
   - C: minimal root instructions, no skills or extra docs.
4. **Control what the repository does not hold.** Hooks, installed plugins, user memory and global instructions also put text in context. Record them per condition and hold them equal, or the comparison is void.
5. **Isolation.** The run copies need the user's express exception to the no-clones, no-branches rule, scoped to the scratch volume. Ask once, with the run count.

## Runs

- Three fresh, isolated replicates per condition per task.
- Keep each transcript. Audit it for leaks: which files the agent actually opened, versus text that only sat in context.

## Grading

- Strip branch names, SHAs, notes and condition labels. Grade only the diff and the built artifact.
- A separate judge model scores against the rubric; the probe tests run automatically. Report both.

## Decide

- Apply the pre-registered rule. Text that fails it is deleted.
- Text never opened in any run is a candidate, not proof: the tasks may not have needed it.
- Three replicates is a small sample. Report the spread, not just the median.
- Each recurring failure mode becomes a test or lint, never a new paragraph.

## Report

A scorecard per condition and task (median, spread, probe pass rate), the files never opened, where extra text helped or hurt, and what was deleted.
