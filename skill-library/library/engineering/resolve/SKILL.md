---
name: resolve
description: "Resolve git merge or rebase conflicts: settle mechanical blocks by rule, read and merge only overlapping logic."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [merge conflict, rebase conflict]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: [legion conflicts, legion verify]
    phone_capable: false
---
# resolve: conflicts by category

1. `legion conflicts --classify`. It works without a decision backend too; then every label shows `-`.
2. **Generated** files (lockfiles, snapshots, build output): take either side, then regenerate with the tool (`pnpm install`, `cargo update -p ...`, rerun the snapshot tests).
3. **auto** blocks labeled both, ours, theirs or format: settle them in one call, for example `legion conflicts --take c1=both c2=theirs c4=ours`. Spot-check one with `--show` if unsure.
4. **manual** or **review** blocks: `legion conflicts --show cN`, learn each side's intent (`git log --merge --oneline -- <file>`), and write the combined version with Edit.
5. Confirm: `git diff --check` (no markers left), `legion verify --rung 1`, `git add <files>`, then `git rebase --continue` or `git commit`.
