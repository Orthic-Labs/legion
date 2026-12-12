# Adopt the no-comments rule in a repository

Do this once per repository, in its own local commit, before the first `/prune comments` run.

1. **Tracking issue.** Find the issue that asked for the ban, or file one in the repository's
   tracker ("Code carries no comments: ratchet and sweep"). In a public repository, filing is
   publication: ask the user first and use `pending` as the issue number until they answer.
2. **ADR.** Write `<ADR folder>/<date>-no-comments-in-code.md` from the template below. Fill in the
   tracking issue, the outside list, and the languages `rightkit-lint comments count` reports.
3. **Outside list.** If the repository holds vendored or generated code beyond `Vendor/`,
   `vendor/`, `third_party/` and `node_modules/`, create `ci/comment-baseline.json` with only
   `{"outside": ["<regex>", ...]}` first, so the baseline never counts it.
4. **Baseline.** `rightkit-lint comments check --update` writes `ci/comment-baseline.json` with every file's
   current count. `rightkit-lint comments check` must then pass.
5. **Enforce.** Add `rightkit-lint comments check` to the repository's own check command (its `check`
   script, CI step or gate rule). If the repository has no place to run its own checks, say so in
   the ADR's known-gap section.
6. **Count.** Put `rightkit-lint comments count` in the commit message, so the starting size is recorded.

## Adopt the docs ratchet

Same commit shape, separate commit.

1. Create `ci/text-baseline.json` with `{"include": [<extra globs>], "generated": [<generated prose files>]}`. The defaults already cover `AGENTS.md`, `CLAUDE.md`, `AGENTS.override.md`, `**/SKILL.md`, `.cursor/rules/**` and `docs/agent-rules/**/*.md`; list here only the extra architecture or spec docs agents are pointed at.
2. `rightkit-lint docs check --update` writes every file's bytes and the total. Fix dead references and duplicate rules it reports before the baseline is written; never baseline a failure.
3. Add `rightkit-lint docs check` next to `rightkit-lint comments check` in the check command.
4. Put the total in the commit message.

## ADR template

```markdown
# Code carries no comments

- **Status:** in force from <date>, on <who asked> (<tracking issue>).
- **Enforced by:** `rightkit-lint comments check` against `ci/comment-baseline.json`.

## Decision

<Repository> source code carries no comments. What a comment used to hold goes to one of three places.

| The comment | Where it goes |
|---|---|
| Records a decision that matters and that the code does not show | An ADR in this folder. The comment is deleted |
| Excuses a shortcut ("for now", "best effort", "ignored", "cannot check") | An issue that says what the shortcut is and what would fix it. The comment is deleted |
| Repeats what the code says, or describes code that is gone | Deleted |

## Why

A comment costs nothing to write and nothing checks it, so it is where a shortcut gets explained
instead of fixed, and where a description outlives its code.

## Comments a tool reads

These stay, are not counted, and are the only ones a new file may have: `// SAFETY:` above unsafe
Rust and a `# Safety` doc section on an unsafe item (Clippy), `// swift-tools-version:` (SwiftPM),
linter and compiler directives (`swiftlint:`, `@ts-expect-error`, `eslint-`, `shellcheck`, and the
like), JSDoc blocks with `@type`, `@param`, `@returns` or `@typedef` (the type checker), and `///`
doc comments inside an item that derives clap's `Parser`, `Subcommand`, `Args` or `ValueEnum`, or
directly above that derive (`--help` text). The list lives in `@rightkit/lint`; a new entry needs
the tool that reads it.

## How the ratchet works

- `ci/comment-baseline.json` holds the comment-line count of every file that still has comments.
- `check` fails when a file has more than its number. A file not in the baseline is allowed none.
- `check --update` rewrites the baseline with today's counts. It refuses to raise a number or add a
  file, so the total only falls.
- Outside the rule: `Vendor/`, `vendor/`, `third_party/`, `node_modules/`<, and the `outside` list>.
- Covered: Rust, Swift, Kotlin, TypeScript and JavaScript, shell, PowerShell, Python, C and
  Objective-C. Not covered: TOML, YAML, CSS, HTML.

## Removing more

`/prune comments <path>` repeats the sweep on another part of the code: read each comment, move the
decisions, file the issues, strip, verify, lower the baseline.

## Known gap

<Where `check` runs, or that nothing runs it yet.>

## Consequences

- A name has to say what a comment used to. A function that needs a paragraph to explain needs a
  better name or a smaller job.
- A caller's obligation that the types do not enforce is a defect to fix, not a sentence to write.
- The reason for a decision is in one folder, under a heading that says what was decided.
```
