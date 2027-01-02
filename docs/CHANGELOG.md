# Changelog

All notable changes to Legion are recorded here.

## [Unreleased]

## [1.0.42] — 2027-01-02

- Codex receives the ten-call completion reminder during work. A completed report no longer reopens just because the turn was long. Closing questions still get brief nudges, and integrity findings stay active.
- Test and Delivery are directly callable. Consolidated skill routing keeps test-first and regression guidance in Test.

## [1.0.41] — 2027-01-01

- Legion reads enrolled telemetry from Membrane. Reports preserve historical problem and recovery ordering without rebuilding a local telemetry database.

## [1.0.40] — 2027-01-01

- Consolidated engineering methods into the evidence-backed Architect, Workorder, Review and QA flow; preserved compatibility and specialist boundaries.
- Added bounded, explicitly authorized scratch Workorder and Arcane scheduling, interruption, recovery, cancellation and receipt handling. Live autonomous host delegation, general semantic skill loading and typed Gate/Pulse integration remain held; this release does not activate them.
- Corrected direct routing and stale-failure exclusions; general natural-language routing remains a measured limitation.
- Fixed Windows landing receipt replacement and native scheduler fixture teardown; focused native lifecycle and landing checks passed on both platforms at the recorded source revisions.
- Refreshed RightKit dependency locks through Gate and verified the previously timing-failed Windows launcher/hook cases in focused serial checks; full release qualification remains separate.


## [1.0.39] — 2026-12-31

- The stop nudge no longer makes an agent repeat its whole answer. Since 1.0.38 it said "give your full answer
  again", and an agent that had changed two sections copied the other 350 words with them. It now asks for the answer to
  the nudge itself, in a line or two: what the agent checked, what that showed and any question that still stands.
  An agent that kept working reports only what is new. A bare `Done.` stays ruled out.

- A handoff now has a "Standing orders" section, before "Done", for your own orders that outlive the handoff, each
  with its date and in your words. An order of 29 December was missing from a handoff, and the next chat worked
  against it.

## [1.0.38] — 2026-12-30

- The stop nudge no longer costs you the answer. It told an agent that was done to reply `Done.` without repeating
  its report, and the chat showed only that word. It now tells the agent to give its full answer again in the last
  reply, with the result, the evidence and the next step.

- `/audit` credits an app's runtime check from RightKit's Go journeys, and no longer from the retired `rightkit-qa`
  runner. An app is detected by its `journeys.toml`; `rightkit-qa.toml` and a `qa:browser` script no longer count.
  A journey is credited only when `qa-journeys verify` accepted its result for the audited commit. Legion keeps no
  copy of that rule. A run of an installed or signed build earns no credit.

## [1.0.37] — 2026-12-29

- The stop nudge no longer reads the agent's answer. Before, a reply that began with "No" or "Not done" got a second
  message, "you say you are not done, keep going", up to three times. Of 537 real replies to a stop hook, 2 came from
  an agent that had stopped early; the others were waiting on someone ("No change; waiting on …") or done, and the
  old rule pushed 119 of those. The first message is unchanged: it still asks "are you done?" and still tells an
  agent that stopped early to keep going.
- "Supervision is failed, so this work is not complete" now appears only in the chat that started the supervised task,
  and names the task. Before, one task left open put it under every reply of every chat working in that folder.

## [1.0.36] — 2026-12-29

- The stop nudge no longer guesses what an ending means. An agent that stops after ten or more tool calls, or on a
  question, is asked "are you done?" and told to check what you already approved. It goes on, or answers `Done.` or
  `Waiting:` with the reason. If it answers that it is not done, it is told to keep going.
- A question asked again before you have written gets "do not ask it again".
- The trained model behind the old nudge, and the commands `legion-dev train-stop-nudge` and `replay-stop-nudge`, are
  gone. On 2,887 labelled endings a closing question alone marks 80% of those that needed a push; the model caught 77%.
- Notes about code left in a turn (cleanup, added complexity, files outside the plan, missing captures or read-backs) no
  longer appear on your screen. They were written for the agent, which never received them. Legion records them as
  `stop_note` events. Findings that send the agent back to work are unchanged, and so are supervision notes.
- A setting the operating system provides, such as `LOCALAPPDATA` or `HOME`, no longer counts as a new config knob.
- A Python `except` that names the error it skips is no longer reported as swallowing it. A bare `except` still is.
- 1.0.35 was not released.

## [1.0.34] — 2026-12-28

- The stop nudge has a better model. It now weighs three outcomes (push on, the user's to answer, finished) and holds
  back when an ending looks like the user's. On 2,887 labelled endings, each judged by a model that had not seen its
  chat, 77% of its pushes are right and it catches 77% of the endings it should (before: 77% and 75%). Of 75 hard
  questions that are the user's, such as deleting or publishing, it wrongly pushes on 29 (before: 36).
- The model file is 197 KB (before: 262 KB). It still needs no server or network.
- `legion-dev train-stop-nudge` reads `label` (P, U or D) and an optional `weight` in place of `push`.

## [1.0.33] — 2026-12-27

- A small trained model now decides when the stop nudge fires, in place of a list of phrases. It was taught on 3,004
  labelled endings of real chats and judges whether a reply hands back something the agent should do or settle itself.
  It is a 262 KB file inside the program: no server, no network, and the same ending always gets the same answer.
- `legion-dev train-stop-nudge LABELS.jsonl --out internal/hooks/stop_nudge_model.bin` teaches it again from new labels.
- The nudge no longer stays quiet for a question while a background task runs, for the rest of a message once it had
  fired, after a message that was itself a question, or in a chat outside a repository. It fires again in the same
  message only for a new question that new work led to.
- The nudge may now follow a question about deleting or publishing. It grants nothing: its text still says to do nothing
  destructive, outward-facing or costly that the user's words do not cover.
- It works in Antigravity, whose stop hook sends a transcript instead of the final message.
- `legion doctor` says when Codex skips Legion's hooks because their definition changed since the user trusted it.

## [1.0.32] — 2026-12-27

- New skill `regression` and command `legion regression`: measure how many of a project's known past failures its checks
  would catch today. A register of failures is frozen first, then each check runs on the broken, fixed and current
  revisions in throwaway copies. A case counts only when its log shows the recorded failure on the broken revision and a
  real pass on the other two; version pins, partial, blocked and untested cases are listed beside the number (#288).

## [1.0.31] — 2026-12-26

- Telemetry: no journal file is removed any more. The 14-day clean-up of single runs in the database stays, but the
  journal is kept whole until Membrane confirms that it holds it. A journal file that is missing always shows as a gap.
- Telemetry keeps no text of a tool's output. Since 1.0.27 it kept a redacted excerpt of some failed builds and tests;
  now it keeps the program, exit code, size, checksum and the place of the full output. Excerpts in older records are ignored.
- With no run recorded, the report no longer says "No open problems" as if all were well.
- `legion telemetry export` shows the name of a repository again. 1.0.30 replaced it as if it were a folder on your disk.
- For development: `legion-dev telemetry-rows` and `telemetry-compare` compare what two readers hold, row by row. The
  cases that Membrane's reader must pass too are in RightKit's `rundb/parity`.

## [1.0.30] — 2026-12-25

- Telemetry is meant to reach every device in your Prana circle. This replaces "Telemetry stays on the machine" of
  1.0.24. Legion itself still sends nothing: Membrane will collect its files, and Prana will sync them.
- When a session that began under an older release hands a hook call to it, the hand-over is recorded, with that release's
  version and whether it answered. A hand-over is no run. If the older release hangs and this one answers, the call counts
  once. `legion telemetry` says how many calls are recorded nowhere and how many may be counted twice.
- A call that ran Gate keeps the run id that Gate printed, and `legion telemetry session <id>` shows it.
- A repository is named by its Git remote, so it has one name on every machine. One without a remote gets a random id in its
  Git folder. `--repo` takes a folder or a name. Two checkouts of one repository now count as one.
- Problems are kept per repository and device: a pass on one device does not clear a failure on another.
- On Linux a process is told apart by its boot too, so a number used again after a restart is not taken for a live run.
- The journal's format stays, with one new field, `parent_run_id`. The next sync brings a database of 1.0.28 or 1.0.29 up
  to date and keeps its rows.

## [1.0.29] — 2026-12-25
- Stop nudge: a chat that a schedule wakes is no longer let through when it ends on a question. It is nudged once, and
  again only after your next message. Work done in a connected tool such as the browser now counts as work, and
  "on hold only for your approval" and "Reply ... and I'll start" count as asking for leave.
- Telemetry: a stop that was not nudged now says why. `legion telemetry session <id>` shows it beside the stop, and
  `legion telemetry find stop_quiet` counts the reasons.
## [1.0.28] — 2026-12-25
- Telemetry, step 3: once a day `legion telemetry sync` removes journal files, single runs, actions, outputs and model
  calls older than 14 days, and problems that have been recovered for 14 days. It removes a journal file only when two
  snapshots of the database hold it. Daily totals and open problems stay. Nothing outside telemetry's own files is touched.
- `legion telemetry export <new folder>` writes the records with a manifest and a checksum. Absolute paths are replaced.
- `legion trace <transcript file or session id>` reads a named past session of Claude Code or Codex: which tools and
  programs ran, how each ended, which skills were called, where the history has gaps and what it cannot tell. It keeps no
  prompt, reply, argument or output, and its database is apart from the live one.
- A database of 1.0.24 to 1.0.27 is filled again from the journal by the next sync.
## [1.0.27] — 2026-12-25
- Telemetry, step 2: each run also records what Legion did (nudges, refusals, hints, loop stops), each output it
  shortened, and each question to a decision model. `legion telemetry skills` shows by harness which skills were asked
  for, hinted at, held back and called, and says "not observed" where no hook can see it. `legion telemetry find <text>`
  searches codes, reasons, examples and excerpts. Commands, paths of edited files and prompts are not taken over. The
  old records are still written. A database of 1.0.24 to 1.0.26 is brought up to date by the next sync.
## [1.0.26] — 2026-12-25
- Skills: a request that names the action is the yes to it. The designer, brand identity, SEO, calendar, invoice filing
  and blog skills no longer stop for a second one. They ask once before an outward or replacing step the request did not
  name. Designer's shape, craft and overdrive take the direction the request and the project make obvious, say which one,
  and build; they ask only when two directions are open and the wrong one would be thrown away.
## [1.0.25] — 2026-12-25
- What you ask for is approved with every step it needs. Every session start says so, and a handoff no longer tells the
  next session that your approvals are void: it says to check your words at their source and go on without asking again.
- Stop nudge: a turn is now also nudged when it asks leave to push, merge, release or install, and when it stops before
  one of these in a session where you asked for it. Questions about deleting, resetting, spending, writing to people,
  signing in, production or publishing an app are still left for you. It still fires at most once for each message of
  yours, gives no permission, and leaves turns alone that did no work or only answered a question.
- Edit guard: `expect_err(` and `unwrap_err(` count as assertions, so changing `.err().expect(` to `.expect_err(` is no
  longer refused, and removing one is.
- Stop checks: a file that only a branch switch changed is no longer reported as a weakened test, a changed gate, a
  suppression or a change outside the frozen area. What was edited or committed here still is.
## [1.0.24] — 2026-12-25
- Telemetry: Legion now records every hook run and every `legion` command on this machine, with its time, result and
  the checks that acted, failed or were slow. `legion telemetry` shows today, and `legion telemetry problems`,
  `slow` and `session <id>` show each fault once, the slowest checks and one session in order. `--since`, `--repo` and
  `--json` narrow or export an answer; `legion telemetry sync`, or `--sync` on a question, reads the newest records in.
- Telemetry stays on the machine and is never sent. Hooks only append to a file and never open the telemetry database.
  Error text has known kinds of secrets, command arguments and account names removed before it is stored; a secret of
  an unknown kind can remain. `LEGION_TELEMETRY=off` stops recording.
- Telemetry does not cover sessions that stay on an older release, or a hook that is killed before it has opened
  Legion's state.
## [1.0.23] — 2026-12-25

- Stop nudge: a closing question that starts with an action, such as "Run the tests now, or leave it?", now counts
  as asking for leave. "Reinstall", "uninstall" and "republish" count as risky, so those questions stay with you.
- Blueprint status: a missing program is no longer reported as a timeout on a busy machine.

## [1.0.22] — 2026-12-24

- Stop hook (L11): a turn that did work and then stopped to ask about ordinary work, admitted it had skipped a
  check or left a caveat on a code edit is nudged once to finish. A question about publishing, deleting, pushing, merging,
  resetting, installing, spending, sending or signing in is always left for you, whatever was said earlier, so an
  action you already approved may still be asked about again. `stop_nudge.enabled` turns it off.
- Audit: an accepted packet no longer closes a review obligation by itself; each needs its own bound evidence,
  and a reviewer can no longer mark one not applicable.
  Added workflow, test-shape, manifest and debt-marker leads.
- Packaging: references between library skills now resolve in the runtime copy as well as in the plugin.
- Designer: the guides no longer offer a `live` command that does not ship, and ask for a web search or a question round
  only when the project cannot answer.
- Review and commit: advisory notes no longer block a commit; dead flags and calls are removed.
- Skills: writing, architect and debug rewritten to fit their budgets; designer states a mode and tier before the
  first edit. A value parsed in two places is now handed from debug to architect.
- Runtime: shared skill budgets, links and dependencies are checked; status reports them; routing keeps contested
  design with Sage and screen polish with Designer.

## [1.0.21] — 2026-12-23

- Hooks (L6): Legion no longer blocks edits to ordinary paths outside the project root; workspace and filesystem permissions belong to the harness. Legion's own state, `.git` internals, frozen paths, test weakening, and worker scope remain protected even through external symlinks.
- Antigravity hooks & plugin: added `invocationNum` turn detection, `artifactDirectoryPath` envelope parsing, `"antigravity"` model tiers, and shared `pluginbundle` assembly emitting all 8 Antigravity `agents/*.md`, normalized `.antigravity-plugin/plugin.json`, flattened `.muse-plugin/plugin.json` skill paths, and enriched `plugin.json`.
- Audit: merged PR #262 (frozen lens guides, Tauri flow packing, dependency source provenance, root-cause summaries) plus resume invocation verification and withheld dropped-effect accounting.
- Triage: added durable SQLite swarm backlog triage loop (`legion triage`) with compact on-demand index, `attempt_id` fencing, dependency graph validation, single-writer read-before-write/readback, and 60-issue fault-injected qualification.

## [1.0.20] — 2026-12-23

- Research: `--domain`, `--sensitivity` and a repeated `--source-record` work, and a run whose sources were opened by
  the agent can reach `ok`. Independent sources are counted by who published them; two addresses of one site or two
  copies of one paper count once. Every run has an id, and a result that is not `ok` names each record and why.
- Research: `--step retraction` looks each DOI up live at Crossref and OpenAlex. It tells a retracted paper from the
  notice about it. "No notice found" needs both to answer; anything less is `unknown`, and `unknown` blocks a brief.
- Research: `--step citecheck` compares each claim with the passage it cites and lists what it did not judge.
- Research: the JSON `kind` is `legion-research` or `legion-research-step`.
- `setup` and `update` also show whether Codex has approved Legion's hooks. The installer for the harnesses is
  RightKit's shared one. An old hook that cannot be removed without moving another program's hook is reported.
- `legion setup status` offers only a newer or pinned release as an update; an old check could offer 1.0.14 to 1.0.19.
- Hooks: the time limit follows each harness's own registration, so the short ones end in time.
- Codex: one dead hook that must stay no longer keeps the others from being cleaned up.

## [1.0.19] — 2026-12-22

- Shell commands: Legion decides none. Its rules for builds, pushes, deletes, secrets in a commit and runs after a
  failure are removed; `settings.json` and `config.toml` decide. It still refuses a command that writes its own
  state, loosens its policy or skips its git hooks. A repository's `gate.rules` have no effect: move them to the
  host's settings. `legion doctor` names each file that sets them.
- End of turn: nothing works out depth, rungs, criteria or lifecycle. A turn is reopened once, only for a weakened
  test, a changed quality gate, an added suppression or a change outside its scope. The rest are notes.
- A hook that runs out of time refuses only an edit to a protected file; anything else goes on, and it says that its
  checks did not run.
- The frozen-path records at the repository root are protected as Legion's policy, on edits and in the shell. An
  agent could write itself an authorisation before.
- End of turn: a session with a lane is held to it, also for files a command changed.
- Git push: the check says whether the commit passed or was not checked. A repository without a gate step list
  went unchecked in silence.
- `legion doctor` names every setting that nothing reads.
- `legion verify` can be run again on a failed or blocked task, which reopens it.
- Skill routing: the same hint is not repeated in a session.
- End of turn: the checks start a fixed number of `git` programs, where they started up to three for each
  changed file. A turn that changed many files ran out of time on Windows and ended unchecked.
- Update: a Claude Code profile whose marketplace names an old folder is pointed at the installed release.
  Before, it kept its old Legion. Codex is found when it is not on PATH: the version it runs now,
  not one an earlier Codex left behind, also over SSH on Windows. When package families disagree and no single
  current executable can be selected, Legion reports that the intended Codex must be on PATH instead of guessing.
- `legion setup status` no longer lists `clientProjections`. They named folders Legion does not install into and
  called a current harness stale; `hosts` is the one answer.

## [1.0.18] — 2026-12-22

- Loop guard: the same failure is counted per task across sessions again. Once it has
  happened in two chats or more, a warning comes at the fifth time and a stop at the eighth, each
  with the commands that hit it. The Go port had lost the count.
- `gate build FOLDER` is judged on that folder's repository, as `cd FOLDER && gate build .` already is, and a
  checkout opened through a link has the same run records as the folder itself.
- `legion status` works on an installed release again: its catalog named two skill files that are not shipped.
- Audit: visual comparison works where the system's temporary folder is behind a link, as on every Mac.

## [1.0.17] — 2026-12-22

- Update: an open session moves to the installed Legion at its next message, in every harness; no restart and
  no command. That message carries the new rules. The turn that was running during the update finishes on the
  release it began with.
- Update: every Claude Code profile under the home folder is found and registered, not only the ones Legion
  was set up in. A profile Legion was uninstalled from stays without it.
- Codex: an open session keeps its hooks after an update; before, Codex deleted the folder they ran from.
  Setup also empties the hook entries an early Legion wrote to `~/.codex/hooks.json`, whose program is gone,
  and leaves the approvals of other hooks as they are. It says when Codex is holding Legion's hooks back until they are approved in `/hooks`.
- CodeRight: setup registers Legion's hooks in the user's `config.toml`, and Legion reads the events CodeRight
  gives a hook. It checks shell commands there, not file edits: CodeRight refuses an edit too large to hand to
  a hook.
- Grok Build: setup registers Legion's hooks. Grok can refuse a tool call; it gives a hook no way to send rules.
- Run records: a build started from one repository's session in another repository's checkout is judged on the
  intent recorded in that checkout. Before, it was always refused.

## [1.0.16] — 2026-12-22

- Audit: `legion audit tools fetch` downloads the pinned Biome and Oxlint, checks them against their pins and
  keeps them in the user's cache, where the audit finds them without a flag.
- Audit: the Go scanners find the module cache. Before, govulncheck failed on a project with dependencies
  unless `GOMODCACHE` was set.
- Audit: a stale copy of a scanner that comes first on `PATH` no longer hides a working one; the tool record
  counts the copies passed over. A launcher finds the engine beside it.
- Audit: a document that cites paths outside the tree gets one low finding that lists them, in place of a
  decision per citation. The SQL, SQLite, download and hover rules need a real statement, call or tag.
- Audit: reviewers do not read test samples, minified bundles or dated and archived records. The report counts
  them by reason, and the scanners still read them. A `corpus/` folder counts as a sample only among tests,
  benchmarks or evaluations.
- Audit: an unusable `.audit` folder is refused before the scanners run.

## [1.0.15] — 2026-12-22

- Audit: a manifest kept as test input (`fixtures/`, `testdata/`, `__fixtures__/`, `corpora/`) is no longer
  run as a project of the repository, so it cannot hold a required GAP. Blocking tool findings in fixtures and
  test files are listed at medium, with the original rating in the message. Secrets still block everywhere.
- Audit: the credential checks honor the repository's `.gitleaksignore`. Opening a path from the program's own
  command line is not path traversal. A Python project with no gate report, and a repository that uses no known
  framework, no longer hold a required GAP. A lone Python file that does not parse is a finding, not a tool failure.

## [1.0.14] — 2026-12-22

- Audit: the gitleaks digest filter reads the span gitleaks reports, so a pinned SHA-256 value beside its
  file name is no longer a secret. A check whose tool has nothing to read stays a visible GAP but is not
  required. Both were found by rerunning 1.0.13 on an application repository.
- Packaging: the local release is documented as the default, step by step; a CI release is only on request.

## [1.0.13] — 2026-12-22

- Audit verdict: a challenge may set a calibrated `severity` on a confirmed or uncertain group, and it
  replaces the lens severity in the verdict. An uncertain group holds the verdict at UNKNOWN only at high
  or critical. An unchallenged group still does.
- Audit and the gate: a stored build that failed is reported as failed, not as "not stored" (needs gate
  0.6.10 or later). `docs.contract` closes once its candidates are adjudicated. A GAP whose only cause is
  an optional input nobody supplied (a gate report, visual spec, SARIF, policy records, SBOM or
  provenance) is shown but not required.
- Audit scanners: the Tauri command check reads frontend code only and reports each command once.
  `publicKeyToken` is not a secret. The exfiltration check reads agent-facing files only. An OSV advisory
  with no score is medium. Gitleaks honors the repository's `.gitleaksignore` and skips pinned SHA-256
  digests. `container.iac` selects real IaC manifests. cargo-deny runs only with a `deny.toml`. jscpd
  skips legal notices. `legion audit tools` reports the qualification the audit itself uses.

## [1.0.12] — 2026-12-21

- `legion update` installs only a published release. It downloads the release, checks it against
  `SHA256SUMS` and installs it, with no `--confirm`. `--check` only reads and `--rollback` applies
  directly. `legion update --from`, the installers' `--archive`, `--sha256` and `--from-source`,
  `cloud-install.sh` and `qualify-machine --install` are removed: nothing installs from a checkout or
  a local build. On Windows the installed program hands off to a copy of itself, which downloads and
  installs the release.
- The ordinary audit runs through step 6 again on an application repository. A lens result with a
  rejected finding is refused whole, and the agent resubmits it. The loop guard counts each subagent
  on its own, so parallel reviewers no longer stop each other.
- The run-halt hook judges a run request on the checkout it runs in, not the session's.
- Audit: a missing tool is reported missing, not as a timeout on a busy machine.

## [1.0.11] — 2026-12-19

- Push check: a push needs the stored preflight, plus stored build and tests only for the workspaces the
  pushed files reach (the gate's own plan). A path every workspace reads, such as a shared lockfile, stays
  broad. A gate that cannot answer gives a visible "not checked", never a silent pass. The shell rule judges
  every ref a command names and defers only to an unedited Legion pre-push hook. Refs it cannot name
  (wildcards, `push.default=matching`, mirror or push-configured remotes) are "not checked". A commit only
  on a remote backup branch still needs its proof. `legion doctor` shows the gate's executable and home.
- Shell rules judge what runs: quoted data, comments and heredocs that feed no interpreter no longer cause
  refusals. Code handed to `sh -c`, `eval`, `ssh`, `win`, interpreters and unquoted heredoc expansions is
  read as code. Read-only `git config --get` lookups (including inside shell wrappers) are allowed; changes
  to `core.hooksPath` remain refused. `sqlite3 -readonly` reads are allowed. `.env.example` and `.env.template`
  are not protected. An invalid `gate.rules` pattern is a warning, and the built-in rules stay on. Custom
  rules now match executable text only.
- Update: `legion update` keeps Claude Code's recorded version separate from the runtime version loaded from
  `current`, refreshes when Claude's own record is stale or missing, and reports the upgrade incomplete if
  Claude's record stays stale or missing after a zero-exit refresh.
- Stop always renders its deadline warning. A newer repository store is read-only, reported once. Squeeze
  honours `squeeze.*` and works outside git. The loop guard counts in one transaction.

## [1.0.10]

- One program: `legion`. A release no longer builds, signs or ships `legion-hook` or `legion-mcp` as separate
  executables. `legion-dev` and `xtask` are build tools and are not signed or packaged.
- Release path: `go run ./cmd/xtask build-binaries --release`, then sign `legion` only, then `package-release --signed`,
  then `verify-release`. Install with `install.sh` or `install.ps1`, and update with `legion update`
  (`packaging/README.md`). The Rust release recipe in `right-release.config.mjs`, the macOS Swift installer and its
  test are retired. The Windows Inno installer and its xtask commands (`package-windows-installer`,
  `local-windows-development`) are deleted.
- Upgrade: an install of 1.0.9 or earlier must upgrade once, with `install.sh` or `install.ps1`, or with
  `<tree>/bin/legion update --from <tree> --confirm`. Its updater rejects the one-program layout, so automatic
  update on those installs fails until that upgrade is done (`packaging/README.md`, "Upgrading from 1.0.9 or earlier").

- Renamed command: `legion verify RUN` is now `legion audit verify RUN`. `legion verify --status` is unchanged.
- Git hooks follow the active release. A hook picks `legion guard commit-check` and `legion guard push-check`, or on an
  earlier layout `lg-verify --status --for commit|push`, from the release identity when it runs, so an update or a roll
  back needs no rewrite. `legion update` refreshes the hooks of this layout with `legion install refresh-git`; a roll back
  to an earlier release leaves them as they are and does not run that release's `lg-install git --repair`, which
  overwrites every file in the hook folder. A hook is Legion's only while it is unedited (`written.json` holds the sha256
  of what was written); an edited hook is reported as `skipped-not-owned` and kept.

## [1.0.1] — unreleased (lands as a tag on `main` after integration and qualification)

Base: `ee742afb` (0.3.23 plus 26 local commits) and tightloop 1.2.0. Migration steps and alias commands are in
`docs/legion-1.0/MIGRATION.md`. Capability successors are in `docs/legion-1.0/CAPABILITIES.md`.

- Engine: the engineering core is tightloop's Python code (Python 3.9+, standard library only), hardened and renamed
  (`lg-*` tools in `bin/`, `.legion/`, `LEGION_*`). The Rust engine stays for audit, comments and Apple extras. The Rust
  hook is deleted last, after hook latency is measured on the Mac and the Dell.
- Roles: ten roles, each in `roster/<role>/` as `agent.yaml`, `SOUL.md` and `DOCTRINE.md`. Role cards, harness agents and
  the agent catalog manifest are generated from them.
- Skills: domain and method skills are in `library/<domain>/<name>/` with `library/manifest.json`. Agent commands stay in
  `skills/<name>/`. Helper code moves to `tools/<name>/`. Old command names (`debugger`, `dispatch`, `tasklist`,
  `delivery`, `gotchas`) remain as alias stubs.
- Guard: failure behavior is set per operation. Evidence binds to the tree. Failed broker runs halt the next run for that
  repository and run kind until an after-failure record exists. Rule changes need the owner signer when one is enrolled.
- Removed: the ScaleDown stop review, the Oracle-receipt stop gate, the MCP server (`legion serve`), the portable Agent
  Plugin projection and `legion sweep`.
- Unified Agent Architecture R5.2 is applied as a proposal. Its section 18 rulings are unruled, and each line that depends
  on one is marked "assumed, pack recommendation; ruling pending".
- Pending: the Claude Code install command for 1.0.1, the hook latency measurement on both hosts, and qualification.

## [0.1.0-dev.0] — PR44 (full qualification)

- Added the full qualification runner (`scripts/qualify-release.mjs`) producing
  a versioned qualification bundle with an honest RELEASE/BLOCKED/
  INTERNAL_ONLY decision. (Note, added later: this script was subsequently
  removed from the repo and has no current equivalent path.)
- Added the signed/notarized/attested release pipeline outlines for macOS,
  Windows, Linux, Homebrew, and winget channels; every channel is gated by the
  publication policy guard.
- Completed the end-to-end security lifecycle: model → candidates → attack
  paths → independent adjudication → variants → evidence synthesis → report.
- Qualification at PR44 reports `BLOCKED`: one preserved baseline test
  (`tests/provider-architecture.test.mjs` binding verification) plus the
  closed publication policy. No false-clean claim is possible. (Note, added
  later: this test file was subsequently removed from the repo and has no
  current equivalent path.)

## [0.1.0-dev.0] — PR05

- Added canonical `@orthic-labs/legion` package manifest with `legion` binary.
- Added `bin/legion.mjs` CLI entrypoint with subcommands `init`, `doctor`, (removed in the native Rust cutover)
  `languages`, `providers`, `plan`, `audit`, `verify`, `explain`, `report`,
  `hooks`, `mcp`.
- Added stable exit taxonomy (0 pass, 1 policy fail, 2 incomplete, 3 internal,
  4 usage, 5 integrity) in `lib/errors.mjs`.
- Added public library surface `lib/index.mjs` exporting versioned core
  contracts.
- Existing top-level scripts remain compatibility entrypoints calling the same
  core surfaces during the deprecation window.

### PR00–PR04 (trust repair)

- Fixed out-of-band verification to compare a stable semantic projection
  instead of raw `facts.json` bytes (`PR01`).
- Centralized provider/security contracts and generated schemas (`PR02`).
- Enforced candidate-provider authority from the frozen plan record and
  replaced legacy prototype identity with Orthic Labs Legion (`PR03`).
- Added self-contained CI, publication guards, benchmark baseline, and
  standalone-checkout tests (`PR04`).
