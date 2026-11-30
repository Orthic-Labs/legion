# Code carries no comments

- **Status:** in force from 1 December 2026, on Adrian's request in the HRRR chat ("use this skill
  if needed and send to cr too and leggy too"), carried from Pulse (bogusyogi/pulse#646). Legion
  tracking issue: pending, because Legion is a public repository and filing one is publication.
- **Enforced by:** `legion comments check` against `ci/comment-baseline.json`, run as the last step
  of `pnpm legion:check`.

## Decision

Legion source code carries no comments. What a comment used to hold goes to one of three places.

| The comment | Where it goes |
|---|---|
| Records a decision that matters and that the code does not show | An ADR in this folder. The comment is deleted |
| Excuses a shortcut ("for now", "best effort", "ignored", "cannot check") | An issue that says what the shortcut is and what would fix it. The comment is deleted |
| Repeats what the code says, or describes code that is gone | Deleted |

## Why

A comment costs nothing to write and nothing checks it, so it is where a shortcut gets explained
instead of fixed, and where a description outlives its code. Pulse's first sweep found 548 of 652
comments repeating the code, 7 excusing a shortcut with no issue, and 93 decisions spread over 36
files where nobody looking for a decision would find them.

## Comments a tool reads

These stay, are not counted, and are the only ones a new file may have: `// SAFETY:` above unsafe
Rust and a `# Safety` doc section on an unsafe item (Clippy), `// swift-tools-version:` (SwiftPM),
linter and compiler directives (`swiftlint:`, `@ts-expect-error`, `eslint-`, `shellcheck`, and the
like), JSDoc blocks with `@type`, `@param`, `@returns` or `@typedef` (the type checker), and `///`
doc comments in a Rust file that derives clap's `Parser`, `Subcommand`, `Args` or `ValueEnum` or
schemars' `JsonSchema` (the derive turns them into CLI help and schema descriptions; 27 Legion files
on 1 December 2026). The list lives in `engine/bins/legion/src/commands/comments`; a new entry needs
the tool that reads it.

## How the ratchet works

- `ci/comment-baseline.json` holds the comment-line count of every file that still has comments.
- `check` fails when a file has more than its number. A file not in the baseline is allowed none.
- `check --update` rewrites the baseline with today's counts. It refuses to raise a number or add a
  file, so the total only falls.
- Outside the rule: `Vendor/`, `vendor/`, `third_party/`, `node_modules/`, every `fixtures/` folder
  (audit and runtime test inputs carry comments on purpose), and `bench/` (benchmark corpora).
- Covered: Rust, TypeScript and JavaScript, shell, PowerShell, Python, Swift, Kotlin, C and
  Objective-C. Not covered: TOML, YAML, CSS, HTML, Markdown.
- Starting size, 1 December 2026: 23,242 comment lines in 655 files (21,484 Rust, 1,630 JavaScript,
  104 shell and Python, 24 Swift), not counting the clap and schemars doc comments the derives
  read.

## Removing more

`/delete-comment <path>` (`skills/delete-comment/SKILL.md`) sweeps one part of the code: read each
comment, move the decisions, file the issues, strip, verify, lower the baseline.

## Known gap

`legion comments` ships in the Legion release after 0.3.23. Until that release is built, the check
step in `pnpm legion:check` builds the command from source; the installed 0.3.23 binary does not
have it.

## Consequences

- A name has to say what a comment used to. A function that needs a paragraph to explain needs a
  better name or a smaller job.
- A caller's obligation that the types do not enforce is a defect to fix, not a sentence to write.
- The reason for a decision is in one folder, under a heading that says what was decided.
- New clap help text comes from `#[command(about = ...)]` and `#[arg(help = ...)]`. Existing `///`
  help and schema text stays until a commit of its own moves it into those attributes.
