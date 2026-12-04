---
name: commit
description: Split the working tree into atomic commits by hunk id, review the frozen diff, push only when asked, read back remote HEAD.
allowed-tools: [lg-verify, "Bash(lg-hunks *)", "Bash(git commit *)", "Bash(git status *)"]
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

Start with `lg-hunks --worktree`. Ids renumber after every commit, so rerun it before the next group.

1. **Scope one delivery unit.** Local changes can be several tasks; group the hunks by intent (a feature slice, a refactor, a fix, tests with their code). Unrelated clusters become separate commits; say which files fall into which and let the user pick. Read a hunk only when its one-liner is ambiguous: `lg-hunks --show h3 h7`.
2. **Freeze.** `lg-hunks --stage <ids>`, then record `git write-tree`. After committing, `git rev-parse HEAD^{tree}` must equal it; a mismatch means the shipped content is not the validated content: do not push.
3. **Review the frozen diff** (`references/review.md`). Every changed file gets a recorded disposition and the summary carries a coverage line, `reviewed N of M changed files`. A file left unreviewed for any reason other than binary or generated makes the result `incomplete`, never clean. Repair only in-scope defects, at most two repair-or-recheck cycles; then report `incomplete` and do not commit or push. A finding is withdrawn only by citing the line that disproves it.
4. **Check.** `lg-verify --for commit`. The commit hook scans the staged diff for secrets and checks the staged scope. A red test is a hard stop. A commit never needs more than the rungs this reports.
5. **Commit.** `git commit -m "<type>(<scope>): <imperative summary, at most 60 chars>" -m "<why, one or two lines>"`. Types: feat fix refactor perf test docs build ci chore; scope is the module. State the why from the task or issue, not a file list. Follow the repository's commit policy (DCO, signing, trailers) and the host's attribution rule; never fabricate a sign-off; never `--no-verify`; never commit secrets, debug prints, unrelated formatting churn or generated files the repository does not track.
6. **Push only when asked.** `lg-verify --for push` states what the commit depth requires (R3 on the pushed tree at depth 2 and 3; in a CI-qualified public repository the push needs R0 and the tree identity, and the CI run is verified before any delivery step). Fetch first, plain `git push`, never `--force`; history rewrite needs explicit authorization and `--force-with-lease=<ref>:<expected>`. A protected default branch or an unclear remote: open a PR or ask. After the push read back the remote: `git ls-remote origin <branch>` must equal local `HEAD`; if it does not, say so and do not report pushed.
7. **Report only reached states**: local-validated, committed, pushed, remote-CI-passed, review-approved, merged, deployed, verified-in-production. This skill reaches "pushed"; say "pushed; CI not yet observed". Merge needs explicit current-request authorization; "full-send" alone grants neither scope nor merge. A PR meant for user handoff: check auto-merge and the merge queue before pushing, because the push can trigger a configured merge. Details: `references/review.md`.

Report one line per commit: `sha subject`.
