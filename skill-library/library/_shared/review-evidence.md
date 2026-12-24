# Shared Tier-1 Diff Review Contract (`review` and `commit`)

Tier-1 review evaluates a concrete change candidate (`base` + staged index, working branch, or PR head) against user intent. It never runs a whole-repository `/audit` sweep.

## 1. Scope & Contract-Following Read Horizon

1. Start from deterministic hunk and risk inventory (`legion hunks` and `legion risk --no-model`). Hunks scored `skip` (pure docs/comments/formatting with zero executable or config impact) require zero subagent dispatch.
2. Immediate callers and consumers of changed symbols are a **starting point, not a fixed 1-hop ceiling**: follow any materially affected contract (types, IPC commands, SQL/schema migrations, auth guards, error/retry semantics) until you reach the owning state/effect boundary, or explicitly report the unread continuation as a review gap.
3. When a diff **deletes or weakens** lines in `riskyPath` (auth, crypto, permissions, validation, billing, migrations, hooks), run `git blame` / `git log -S` on the removed span to verify what historical invariant it protected.
4. Keep `introduced`, `regressed-elsewhere`, and `pre-existing` findings explicitly separated.

## 2. Three Reporting Axes (Blocking vs. Advisory)

Report findings across three separate axes without merging them:
- **Axis 1 — Spec & Intent Fidelity (Blocking):** Missed user requirements, unrequested behavior drift, or broken acceptance criteria.
- **Axis 2 — Demonstrated Defects (Blocking):** Concrete failures in `correctness`, `security` (with concrete exploit/trigger path, excluding speculative DoS/rate-limit noise), `schema`/`data-safety` (rollback, migration skew, partial-write corruption), broken required user flows (including broken keyboard, focus, or dialog `a11y` operation), leaked secrets, red tests covering changed code, or candidate tree drift.
- **Axis 3 — Advisory Simplification & Hygiene (Non-Blocking):** Ponytail `minimize` cuts (`delete`, `stdlib`, `native`, `yagni`, `shrink`), `ai-slop`, `naming`/style, minor non-breaking `a11y` polish, and unmeasured static `performance` ideas. Advisory items never block `/commit`, never force speculative refactors, and never mark a run `incomplete`.

## 3. Leaf Verification & In-Invocation Reuse

- Any dispatched reviewer worker (`legion:oracle`) runs as a read-only **leaf task** with explicit diff/file inputs and spawns zero child skill calls.
- Persist **no** `.legion/state/review-receipt.json` cache file. Reuse a review result **only within the same invocation** when `(repo_root, base_sha, candidate_tree_sha, scope, policy)` are unchanged (identical tree SHA under a different `base_sha` is a different diff and must be reviewed).
