---
name: prune
description: "Cut model-facing text to what checks cannot catch: `prune comments` for code comments, `prune docs` for agent prose; use when rightkit-lint fails, to adopt ratchets, or to ablate."
argument-hint: "comments|docs|report|ablate <path>..."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [delete comments, prune comments, prune docs, comment baseline, text baseline, rightkit-lint comments, rightkit-lint docs, shrink AGENTS.md, no-comments rule]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: [rightkit-lint]
    phone_capable: false
---
# Prune

Comments and agent prose are text a model reads instead of the code. Each sentence goes one of three ways: it repeats the code or is stale (delete), a machine can check it (write the lint, test or type, then delete the sentence), or it is a judgment call no check can make (keep it, short). A decision a reader of the code would undo goes to an ADR; an excused shortcut goes to an issue.

Enforcement is code, not this skill: `rightkit-lint comments check` and `rightkit-lint docs check` run in the repository's check stage and fail when a count or budget grows, a reference is dead, or a rule is duplicated. This skill is how a failure is fixed. If `rightkit-lint` lacks the subcommand, stop and say `@rightkit/lint` is too old; never strip by hand.

**Never raise a number in a baseline, add a file to one, or move the sentence somewhere else to pass.** `--update` only lowers. Never delete a `// SAFETY:` line or a linter or compiler directive.

Modes, one part of a repository per run:

- `prune comments <path>`: at most 800 comments; `references/comments.md`.
- `prune docs <path>`: agent-facing prose; `references/docs.md`.
- `prune report`: `rightkit-lint docs report`; list never-read files and files whose budget keeps rising, and propose cuts or new lints.
- `prune ablate`: only when the user asks; `references/ablate.md`.
- No `ci/comment-baseline.json` or `ci/text-baseline.json`: adopt first, in its own commit (`references/adopt.md`).

Bind first (read `AGENTS.md`, `CLAUDE.md`): the ADR folder (existing, else `docs/architecture/adr/`), the tracking issue, the repository's issue tracker, and what is outside the rule. On a public repository, filing is publication: draft the issues and ask once.

A rule the user typed (an id like `[T2553]`, or quoted words) is never deleted on this skill's judgment alone: convert it to a check and keep a pointer, or ask.

Finish with a local commit citing the tracking issue, no build, no push, and report: class counts, bytes or lines removed, lints added, ADRs, issues, and `rightkit-lint comments count` or the docs total.
