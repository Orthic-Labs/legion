---
name: commit
description: "Atomic commits from frozen hunk IDs: run the fast diff gate (blocking defects only, advisory minimize), verify staged checks, commit, and push only when asked."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [commit, push, deliver, open a PR]
    roles: [oracle]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec, network-request]
    host_requirements: [lg-hunks, lg-verify, lg-task, github-cli]
    phone_capable: false
---
# commit: atomic commits from hunk ids

For supervised work require `legion task supervision` exit zero before delivery.

Rerun `legion hunks --worktree` before each group. Commits renumber ids.

1. Group hunks by intent, tests with code. Separate unrelated commits, list files per group & let user pick. Read ambiguous hunks via `legion hunks --show h3 h7`.
2. **Freeze.** `legion hunks --stage <ids>`, then record `git write-tree`. After committing, `git rev-parse HEAD^{tree}` must equal it; a mismatch means the shipped content is not the validated content: do not push.
3. **Review the frozen diff** (`references/review.md`). Every changed file gets a recorded disposition and the summary carries a coverage line, `reviewed N of M changed files`. A file left unreviewed for any reason other than binary or generated makes the result `incomplete`, never clean. Report the three axes of `../../_shared/review-evidence.md`. Repair only blocking defects (intent and demonstrated defects), at most two repair-or-recheck cycles; then report `incomplete` and do not commit or push. Advisory notes never block. A finding is withdrawn only by citing the line that disproves it.
4. **Check.** `legion verify --for commit`. The commit hook scans the staged diff for secrets and checks the staged scope. A red test is a hard stop. A commit never needs more than the rungs this reports.
5. **Commit.** `git commit -m "<type>(<scope>): <imperative summary, at most 60 chars>" -m "<why, one or two lines>"`. Types: feat fix refactor perf test docs build ci chore; scope is the module. State the why from the task or issue, not a file list. Follow the repository's commit policy (DCO, signing, trailers) and the host's attribution rule; never fabricate a sign-off; never `--no-verify`; never commit secrets, debug prints, unrelated formatting churn or generated files the repository does not track.
6. **Push only when asked.** Git's pre-push hook asks the gate for a stored passing result for the commit being pushed (in a CI-qualified repository the stored preflight is enough, and the CI run is verified before any delivery step). With none it refuses and names the gate command to run. Fetch first, plain `git push`, never `--force`; history rewrite needs explicit authorization and `--force-with-lease=<ref>:<expected>`. A protected default branch or an unclear remote: open a PR or ask. After the push read back the remote: `git ls-remote origin <branch>` must equal local `HEAD`; if it does not, say so and do not report pushed.
7. **Report only reached states**: local-validated, committed, pushed, remote-CI-passed, review-approved, merged, deployed, verified-in-production. This skill reaches "pushed"; say "pushed; CI not yet observed". Merge needs explicit current-request authorization; "full-send" alone grants neither scope nor merge. A PR meant for user handoff: check auto-merge and the merge queue before pushing, because the push can trigger a configured merge. Details: `references/review.md`.

Report one line per commit: `sha subject`.
