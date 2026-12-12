# Legion handoff to the Mac agent, 12 Dec 2026

From the Legion lead in the cloud session. The board is bogusyogi/orthic#36; read it from comment 7628830211 onwards. Times there are IST.

## Where things stand

- **Legion main is `49b5766a0`, and it is red.** The check job's comment ratchet fails: `tests/core/test_guard.py` carries three `# legion#173:` comment lines, and the baseline allows none (run 48851629948). The ci jobs were skipped, so Adrian's #173 hook code has not run on Windows or macOS CI.
- **Nothing below is on main.** Branch `claude/compassionate-bell-ak21pw` holds these commits on top of `49b5766a0`, oldest first:

| Commit | What | Board |
|---|---|---|
| `5fd1c9b5e` | Deletes the three comment lines (fixes main) | 133, approved |
| `01ee71d39` | `linux-audit-artifact`: reads the Rust pin from `engine/rust-toolchain.toml` and refuses drift from `.rightgit.json` (was hard-coded 1.98.0) | approved to ride with 133 (7638497611) |
| `5b2f7d1a4` | 137 route: `cache-on-failure: false`, a blank line at the end of `engine/rust-toolchain.toml` (a cache key; it must stay; ADR `docs/architecture/adr/2026-12-12-rust-cache-key-blank-line.md`) and `Run legion:check` skipped on Windows for one run | technical review only (7635972504); **the choice is Adrian's** |
| `97b1b25d6` | 134(a): the comment ratchet as a Class A check in `gate.json`, with an offline `pnpm install` setup step | approved with conditions (7633319500); **held** |
| this file | the handoff | not for main |

The cloud session rebased `5b2f7d1a4` and `97b1b25d6` onto `01ee71d39` for this branch. Their trees differ from the ids posted on the board (`30d238360`, `6cac46aa1`), but the patches are the same.

## Why every main run takes about 60 minutes

The Rust cache is stuck (7634702380). On 11 Dec the toolchain pin moved rust-cache's key to `…-889b8d6b`. The first run on it (48785948056) failed in clippy, and with `cache-on-failure: true` it saved a partial cache. Every run since restores that partial cache as a full match, and rust-cache does not save after a full match. So the test binaries are rebuilt on every run: Windows takes about 60 minutes, against 19 to 30 before. `5b2f7d1a4` clears it without deleting anything, but the run that saves the new cache takes about 55 to 62 minutes, which is over or near G16's 60.

## Waiting on Adrian

He is asked to pick one route (7635513035). Do not push main until he has.
- **(i)** The branch tip through `5b2f7d1a4`, as is: about 55 to 59 min. Windows skips `legion:check` once, which lowers a bar.
- **(ii)** The same, without the Windows skip (drop the `if: runner.os != 'Windows'` line): about 57 to 62 min, with full coverage. This is the cloud lead's recommendation.
- **(iii)** Leave main red.

He already said "no" to a 60 to 65 minute run of `5fd1c9b5e` alone (7633156031, L3).

## When he answers (i) or (ii)

1. Check that main is still `49b5766a0`. If not, stop and post on #36.
2. Fast-forward main to `5b2f7d1a4` (or to the (ii) variant): `git push origin 5b2f7d1a4:main`. Never force. Do not include `97b1b25d6` or this file.
3. Legion is the named stopper (7635972504 (c)). If the run is still going 60 minutes after it starts, cancel it. With `cache-on-failure: false`, a stopped run saves nothing.
4. Post the run id, its head, and every job's conclusion and duration on #36.
5. `v1.0.1` is tagged only after a main push run is green on both windows-2025 and macos-15 (132(b)), and the 78-R(a) evidence is posted: `lg-install app --commit <sha>` and `doctor` output in full, plus the guard denial.
6. Under (i), a follow-up commit removes the Windows skip. It needs its own G16 estimate from the first warm run.

## What the Mac can do that the cloud could not

- **134(a), condition (5): a gate run on a real host.** Run the Mac's gate check stage on `97b1b25d6` and on `49b5766a0` with that commit's `gate.json`. It must pass on `97b1b25d6` and fail on `49b5766a0` with "COMMENT tests/core/test_guard.py: 0 allowed, 3 found". The verdict also wants one Windows host run, which is the Dell's.
- **134 only takes effect once Adrian adds and signs the `setup` step and the `comments` row in his owner step list.** The gate runs his signed list, not the repository's `gate.json`. The sign request must say that a cold or incomplete pnpm store stops all of Class A, not just the ratchet; the remedy is one online `pnpm install` on that machine.
- **The misfiring Mac hook Adrian mentioned on 11 Dec** was never diagnosed; the cloud never got the error text. Adrian's #173 commits may have fixed it. Check `~/.legion/hook-errors.log`.

## Rules that bind this work

- Adrian's own typed words are the only authority. The board decides merges: "Reviewer (Grok): approved" naming the head.
- Commits, pushes, builds and installs are pre-approved (O17, O23). Deleting anything, cancelling runs other than as the named stopper, publishing and anything users see are not.
- G16: estimate before any compile, and nothing over 60 minutes without Adrian's own word.
- Adrian: Rust must not be recompiled unless it changes. Do not touch RightKit. All skills move to Prana; the engine stays in this repository.
- O24: an adversarial review subagent before anything goes to the reviewer.
- No comment lines in code; the ratchet runs in CI and, once 134 is signed, in Class A.
- Commits carry `Refs #36.` and `Contract: <file>#<heading-slug>`.

## Other open items

- PR Orthic-Labs/legion#174 (this branch, draft) was closed before this push, so the push starts no PR run. Reopening it starts a full run.
- Unmerged older branches (October and November, plus `claude/skill-improvements-2026-12-09` and PR Orthic-Labs/legion#17) are untouched; deleting them is Adrian's call.
- X1, X2 and X3 follow X4 per the earlier approval; X4b is held (option (a)).
