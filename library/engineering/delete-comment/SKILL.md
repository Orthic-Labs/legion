---
name: delete-comment
description: "Delete the comments in one part of the code: decisions go to an ADR, shortcuts to issues, the rest is deleted; verify and lower the baseline."
argument-hint: "<path>..."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [delete comments, no-comments rule, comment baseline]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: [legion]
    phone_capable: false
---
# Delete comments

Code carries no comments. What a comment held goes to an ADR (a decision), an issue (a shortcut), or nowhere (a repeat of the code). One part of a repository per run; the argument is one or more paths inside it. Not for writing documentation or adding comments. Full run: `references/procedure.md`.

The tool is `legion comments` (`check [--update]`, `list`, `strip`, `verify`, `count`, `--root <dir>`). If it is missing, stop and say the installed Legion is too old; never strip by hand.

**Bind first** (read `AGENTS.md` and `CLAUDE.md`): the ADR folder (existing, else `docs/architecture/adr/`), the tracking issue, the repository's own issue tracker, and the code outside the rule (regexes in `outside` in `ci/comment-baseline.json`; `Vendor/`, `vendor/`, `third_party/`, `node_modules/` always). No `ci/comment-baseline.json` means the rule is not adopted: adopt it first, in its own commit (`references/adopt.md`).

**Size**: at most 800 comments per run (`legion comments list <path> | wc -l`); split larger paths by folder or file.

1. **List** to a ledger file outside the repository.
2. **Read every line** with `required: null` and classify it: tautology (delete), stale (delete; file an issue if its code is dead), excuse for a shortcut (delete, file an issue), decision record (ADR first, then delete). Unsure between tautology and decision: would a careful reader of the code alone choose differently? Then it is a decision.
3. **Write the ADRs first**, while the comments exist, quoting the comment's own words; never paraphrase.
4. **One issue per excuse.** On a public repository filing is publication: draft them and ask the user once.
5. **Strip** (`legion comments strip <files>`), **format** with the repository's pinned formatter, then **verify**: `legion comments verify <path>` must print `0 with a change that is not a comment or layout`; otherwise restore the file from `HEAD` and report the tool fault.
6. **Lower the baseline**: `legion comments check --update`, then `legion comments check`. Commit locally, citing the tracking issue. No build, no push.

**Rules.** Never raise a baseline number or add a file to it. Never delete a `// SAFETY:` line or a linter or compiler directive. Before the first run on a crate, check what reads its doc comments (clap, schemars, specta, argh): a doc comment a macro prints is program text. Do not ask for a new required pattern, or reword a comment into a longer name, to keep text. Leave comments in code outside the rule. Report the four class counts, lines removed, ADR files, issue numbers or drafts, and end with `legion comments count`.
