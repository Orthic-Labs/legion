# prune comments: the run in full

Code carries no comments. What a comment held goes to an ADR (a decision), an issue (a shortcut), or nowhere (a repeat of the code). This procedure clears one part of a repository at a time. The argument is one or more paths inside the repository.

The tool is `rightkit-lint comments` (`check [--update]`, `list`, `strip`, `verify`, `count`, with `--root <dir>`; the root defaults to the git top level). If `rightkit-lint comments` is missing, stop and say `@rightkit/lint` is too old; never strip by hand.

## Bind the repository first

Read the repository's overlay (`AGENTS.md`, `CLAUDE.md`) and fix these four before step 1:

- **ADR folder:** the repository's existing ADR folder, else `docs/architecture/adr/`.
- **Tracking issue:** the issue that records the comment ban in this repository.
- **Issue tracker:** the repository's own (`git remote get-url origin`).
- **Outside the rule:** vendored or generated code, listed as regexes in the `outside` array of `ci/comment-baseline.json`. `Vendor/`, `vendor/`, `third_party/` and `node_modules/` are always outside.

If `ci/comment-baseline.json` does not exist, the repository has not adopted the rule: read `adopt.md` and adopt it first, in its own commit.

## Size of one run

Take a part with at most 800 comments. Every comment is read; a run too large to read is a run that guesses. `rightkit-lint comments list <path> | wc -l` gives the count. Split a larger path by folder or by file.

## Steps

1. **List.** `rightkit-lint comments list <path> > <ledger file outside the repository>`. One JSON line per comment: `id` (file and line), `text`, `next` (the code line under it), `required` (a tool reads it; it stays).
2. **Read every line of the ledger** that has `required: null`, and put each comment in one of four classes.

| Class | Test | Action |
| --- | --- | --- |
| Tautology | It says what the code under it already says: what a function returns, what a field holds, a section banner | Delete |
| Stale | It names a file, function, build or behavior that is no longer there. Check: does the name still exist in the repository? | Delete. If the code it sat on is dead too, file an issue for the dead code |
| Excuse | It admits a shortcut: a fixed sleep, a swallowed error, a value that is required and ignored, a rule the code "cannot check", a flag that covers a race | Delete, and file an issue |
| Decision record | It gives a reason the code does not show and that someone would otherwise undo: a security rule, a limit and where it came from, an incident, the user's words, an issue number behind a choice | Move into an ADR, then delete |

When unsure between tautology and decision, ask: would a careful person, reading only the code, make a different choice? If yes, it is a decision.

3. **Write the ADRs first, while the comments still exist.** One file per subject in the ADR folder, named `<date>-<subject>.md`. Each entry: a heading that states the decision in plain words, the file and item it sat on, and the comment's own words as a quote. Do not paraphrase the body; a paraphrase loses the detail that made it a decision.
4. **File one issue per excuse** in the repository's tracker: where it is, the comment's words, why it is a shortcut, what a fix would be. Link the tracking issue. If the repository is public, filing is publication: put the drafted issues in the ledger, finish the run, and ask the user once with the list.
5. **Strip.** `rightkit-lint comments strip <files>`. It deletes every comment no tool requires and leaves the required ones.
6. **Format.** Run the repository's pinned formatter on each changed file, then its check mode (Rust: `rustfmt --edition <crate edition>` then `rustfmt --check`). Where the language has no formatter on the host, the strip already removes the blank lines it opens up.
7. **Verify.** `rightkit-lint comments verify <path>` must print `0 with a change that is not a comment or layout`. A file it names had a token change: read that diff. Two cases are known and harmless, both the formatter's doing once a comment is gone: it removes the braces around a one-expression closure or match arm, and it re-sorts `use` lines that a comment used to keep apart. Anything else is a wrong strip, so restore the file from `HEAD` and report the tool fault.
8. **Lower the baseline.** `rightkit-lint comments check --update`, then `rightkit-lint comments check`.
9. **Commit locally,** citing the tracking issue. No build, no push.

## Rules

- Never raise a number in `ci/comment-baseline.json` and never add a file to it. `check --update` refuses both.
- Never delete a `// SAFETY:` line or a linter or compiler directive. The tool keeps them; do not work around it.
- Before the first run on a crate, check what reads its doc comments: `git grep -nE "derive\([^)]*\b(Parser|Subcommand|Args|ValueEnum|JsonSchema|FromArgs)\b"` and the crate's `Cargo.toml` for clap, schemars, specta or argh. A doc comment such a macro prints is program text. The tool keeps clap's (`///` inside a `Parser`, `Subcommand`, `Args` or `ValueEnum` item, or directly above its derive); any other reader needs its rule added to `rightkit-lint comments` first. To retire clap's, move the text into `#[command(about = "...")]` or `#[arg(help = "...")]` in its own commit, check `--help` is unchanged, then sweep.
- Do not ask for a new required pattern to keep a comment you like. A pattern needs the tool that reads it.
- Do not reword a comment into a longer function name to keep its text. If the name was wrong, rename; if a caller's obligation is not enforced, that is an issue.
- A comment in code outside the rule is not the repository's; leave it.
- Report the four class counts, the lines removed, the ADR files, and the issue numbers or the drafted issues awaiting approval.
- `rightkit-lint comments count` prints the lines left by language; end the report with it.
