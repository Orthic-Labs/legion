# Coverage & repeat audits

## What was read

`files.json` records the frozen inventory. `lenses.json` describes eligibility. `review.json` lists actual assignments. The report counts accepted review of judged files. Check each lens too. Reading a file for one lens cannot complete another lens. A missing tool, unexamined input, rejected quote or unresolved challenge stays visible.

Default to full review. A requested `--sample N` selects a deterministic subset. It supports a verdict on that subset alone. Never infer a statistical confidence interval or a whole-repository PASS from it.

## Change review

Run a new `legion audit <root>`, then `legion audit units <run> --changed-from <local-commit>`. Record the chosen base, current commit, tree & any working-tree changes. Compare added & modified paths with `omittedChanges`. Check unchanged callers as context for changed contracts. Missing or deleted inputs cannot have current source anchors. Check them against the base & name the limitation.

## Repeat review

Use `--resume <previous-run>` on the new units command. Keep the same lens & sizing options for comparable work. Only exact eligible assignments with matching inputs may carry forward. Complete the remaining assignments & challenge findings in the new run. See [the manual](manual.md) for details.

Compare reports only after checking scopes, file digests, tool versions, inputs, exclusions & reviewed counts. For each previous finding record the new source or test that demonstrates a fix, persistence or uncertainty. A changed group number, missing scanner, narrower scope or missing finding alone proves no improvement. The ordinary report supplies no automatic historical trend or changed-line test coverage percentage.
