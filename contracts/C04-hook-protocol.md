# C04: Hook protocol

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §8, §10, §13; `IMPLEMENTATION-PLAN.md` §3 (C04) and §4 (L01, L02); the final plan (changes 3, 4, 8, 9, 10, 11, 12); tightloop 1.2.0, read only (`hooks/run.py`, `hooks.json`, `hooks/hooks.json`, `hooks/codex.json`, `lib/harness.py`, `hooks/{pre_tool, bash_gate, edit_guard, loop_guard, stop_verify}.py`); `engine/bins/legion-hook/src/{words, transcript}.rs` at `ee742afb`; `hooks/hooks.json` at `ee742afb` (tool names, PostCompact). C05, C06, C08, C10, C13 and C14 own what this contract points to.

Lines marked "(defined here)" are not in a source. Lines marked "not verified" are open (see the end).

## Shape: normalized event

Every harness payload becomes one event (`DecodeEnvelope` in `internal/hooks/envelope.go`; the Python `harness.normalize` was retired on 18 December 2026). Modules see only this shape.

| Field | Type | Rule |
| --- | --- | --- |
| `v` | integer | Required. `1`. |
| `harness` | enum | Required. `claude`, `codex`, `agy`, `muse`, `coderight`, `grok`. |
| `event` | enum | Required. One of the names in the next table. |
| `session` | string | Required. Matches `[A-Za-z0-9_-]{1,40}` after stripping other characters; `default` when the payload has none (`tl.session_id`). |
| `cwd` | string | Required. The payload's `cwd`, with `/` separators. Never the process cwd (agy runs hooks in the plugin directory). |
| `proj` | string | Required after dispatch. The git top level of `cwd`; `cwd` when `cwd` is not in a repository (defined here). Set by the dispatcher, not by `normalize`. |
| `prompt` | string | Optional. `prompt` event only. |
| `tool` | object | Optional. `pre_tool`, `post_tool`. Keys below. |
| `calls` | list | Optional. `post_tool_batch` only. Items `{name, kind, input, output, exit_code, is_error}` (`output` is text; `exit_code` is an integer or null; `is_error` is present only when the harness reports it). |
| `edits` | list | Optional. Present for `kind` `edit`, `write`, `patch`. Items below. |
| `final_message` | string or null | Optional. `stop` only. `null` means the harness gave none (agy); `""` means empty. |
| `stop_results` | list | Optional (defined here). `stop` only, and only for `stop_arbiter`. Set by the dispatcher: after the stop modules ran, it appends one item per module in module order and then calls `stop_arbiter.handle(event, cfg)`. Item: `{"module": "stop_verify" \| "progress" \| "designer", "reopen": boolean, "reason": string, "kind": <kind>}`, plus the reserved `bp_condition` (below). A module that failed or timed out has no item and is counted in `hook_errors`. |
| `stop_reentry` | boolean | Required. `true` when the harness says this stop follows a block (`stop_hook_active`, agy `continuationActive`). `false` on every other event. |
| `trigger` | `manual` or `auto` | Optional. `pre_compact`, `post_compact` (defined here). |
| `source` | `startup`, `resume`, `clear` or `compact` | Optional. `session_start` (defined here). |
| `transcript_path` | string | Optional (defined here). |
| `extra` | object | Optional (defined here). Harness fields no module in this contract reads, kept for the modules that do: for `model_switch`, `estimated_cache_write_usd`, `prompt_cache_warm`, `context_tokens`, `to_model`, `source`. |

`tool` keys: `name` (string), `kind` (`shell`, `edit`, `write`, `patch`, `web`, `mcp`, `other`, `none`; from `harness._kind` (retired on 18 December 2026; successor `ToolKind` in `internal/hooks/envelope.go`), defined here to add `powershell` and `shell_command` to the shell names, as `hooks/hooks.json` at `ee742afb` lists them), `input` (object), `command` (string or null; shell only; a list is joined with spaces), `output` (string or null; the text of `tool_response`), `output_obj` (any or null; the raw `tool_response`, kept so `replace_output` can keep its shape, defined here), `exit_code` (integer or null; read from `tool_response.exit_code`, `exitCode` or `returncode` when present, defined here).

`tool` has four more keys, all optional and set only when the harness gives them (15D-2): `tool_use_id` (string), `failure` (boolean, `true` for `PostToolUseFailure`), `is_error` (boolean) and `interrupted` (boolean).

`edits` item: `path` (repository-relative, `/`; `""` when outside the repository), `abs` (absolute, `/`), `outside` (boolean), `old` (string), `new` (string), `op` (`edit`, `write`, `add`, `update`, `delete`), `append` (boolean, optional), `moved_to` (string, optional). `old` and `new` follow `harness._edits` (retired on 18 December 2026; the `edits` list is kept in `Envelope.Native` and read by `internal/hooks/gate_edit.go`): removed and added text, and for `write` the file's current text and the new content. For a Codex `apply_patch` envelope, one item per `*** Add|Update|Delete File:` header.

Event names:

| `event` | Meaning | Claude Code event |
| --- | --- | --- |
| `session_start` | Session opens, resumes, clears or compacts | `SessionStart` |
| `prompt` | A prompt is submitted. agy's `PreInvocation` normalizes to this | `UserPromptSubmit` |
| `pre_tool` | Before a tool call | `PreToolUse` |
| `post_tool` | After a tool call (web and MCP calls included) | `PostToolUse`, and `PostToolUseFailure` for a call that failed (15D-1) |
| `post_tool_batch` | After a batch of parallel tool calls | `PostToolBatch` |
| `stop` | The agent is about to end its turn | `Stop` |
| `pre_compact` | Before compaction | `PreCompact` |
| `post_compact` | After compaction | `PostCompact` |
| `subagent_start` | A subagent starts | `SubagentStart` |
| `model_switch` | The model is about to change | `PreModelSwitch` |

The command line also accepts `post_web` (tightloop's name for the web and MCP matcher) and `post_batch`, and normalizes them to `post_tool` and `post_tool_batch`. agy `pre_invocation` normalizes to `prompt` (defined here).

Example, a Claude Code `pre_tool` event:

```json
{"v":1,"harness":"claude","event":"pre_tool","session":"2f3c9e58","cwd":"C:/Users/a/repo","proj":"C:/Users/a/repo","tool":{"name":"Bash","kind":"shell","input":{"command":"git push origin main"},"command":"git push origin main","output":null,"output_obj":null,"exit_code":null},"stop_reentry":false}
```

Illustrative.

## Shape: decision

| Field | Type | Rule |
| --- | --- | --- |
| `decision` | enum | Required. `allow`, `deny`, `ask`, `halt`. |
| `reason` | string | Required. Non-empty for `deny`, `ask`, `halt`. `""` for `allow`. Shown to the agent. |
| `context` | string | Required. Added to the agent's context. `""` when none. |
| `user_message` | string | Required. Shown to the person, not the agent. `""` when none. |
| `replace_output` | string, object or null | Required. `post_tool` only. Replaces the tool's output. `null` when none. |
| `code` | string | Optional (defined here). The id of the rule that decided, so a test can assert it. Required on every `ask`. |

`halt` ends the run (`continue: false`). On `stop`, `deny` means reopen the turn with `reason`, and `allow` with a non-empty `user_message` means stop with a warning.

A module returns a partial dict or `None` (`None` is `allow` with empty strings). The dispatcher merges results in module order:

- `decision` is the highest of `allow` < `ask` < `deny` < `halt`.
- `reason` is the reason of the module that set the winning `decision`.
- `context` and `user_message` are joined with a newline in module order.
- `replace_output` is the last non-null value.
- Evaluation stops after the first `deny` or `halt`; earlier `context` is kept.

Example, a denied push:

```json
{"decision":"deny","reason":"[legion rule] push needs R3 on this tree; lifecycle: awaiting-run (verified@R0, R3 not run).","context":"","user_message":"","replace_output":null,"code":"push_policy"}
```

Illustrative.

### Ask is rare

`ask` is allowed only with these codes:

| `code` | Case |
| --- | --- |
| `destroys_uncommitted` | Deleting uncommitted work: `git reset --hard`, `git clean -f`, `git checkout|restore` of a path or `.`, or a recursive delete that touches tracked-modified or untracked non-ignored files, on a tree that has such changes |
| `rewrites_pushed` | Rewriting pushed history: a force push to a branch that is not protected, `git rebase` or `git commit --amend` followed by a push of the same branch, `git filter-*`, `git push --delete` of a branch |
| `deletes_unpushed_branch` | `git branch -D` of a branch with commits that no remote branch contains |
| `gate_rule` | A rule in the repository's own `gate.rules` with `decision: "ask"` (C08) |

Nothing mandatory depends on an `ask` interrupting: Claude Code's `ask` in bypass-permissions mode is not verified. A guard-loosening command is `deny` with a pointer to the signer (C08), never `ask`.

On Codex and on any harness that cannot ask (`Render` in `internal/hooks/render.go`; the Python `harness.render` was retired on 18 December 2026), an `ask` becomes `deny` plus a pending approval in the `approvals` table (C14). The reason says: the owner runs `legion guard approve <key>` in their own terminal, then the agent retries the exact same call within 15 minutes. An approval is single use, bound to the digest of the exact command or file set, and expires (`approvals.ttl_s`, 900 by default). It never grants a class of operations.

## Shape: harness output

The Python `harness.render(harness, event, decision) -> (stdout_text, exit_code)` was retired on 18 December 2026; its successor is `Render(host, event, decision)` in `internal/hooks/render.go`. Exit code is `0` on every path. Differences from Claude Code are the ones tightloop's `lib/harness.py` states:

| Harness | `pre_tool` | `post_tool` | `stop` | `session_start`, `prompt`, `subagent_start` |
| --- | --- | --- | --- | --- |
| `claude` | `hookSpecificOutput {hookEventName, permissionDecision, permissionDecisionReason, additionalContext}` | `additionalContext`; `replace_output` as `updatedToolOutput`; `halt` as `{continue:false, stopReason}` | `deny`: `{decision:"block", reason}`; warning: `{systemMessage}` | plain stdout for `session_start`; `additionalContext` for the rest |
| `codex` | as Claude; `ask` is never emitted | no output replacement: `replace_output` becomes `{decision:"block", reason:<text>}` | as Claude; JSON on every exit (`{}` is the no-op) | `additionalContext` JSON; `{}` when empty |
| `agy` | `{decision, reason}` | always `{}`; loop nudges are stored in `events` and delivered at the next `prompt` | `deny`: `{decision:"continue", reason}`; no `final_message` | `injectSteps[{systemMessage:{systemMessage}}]`; `halt` as `terminationBehavior: "terminate"` with `injectSteps[{errorMessage:{userMessage}}]` |
| `muse` | as Codex, `ask` works | as Codex | as Codex | as Codex |
| `coderight` | the decision object itself, as JSON | the decision object | the decision object | the decision object |

`coderight` may send the normalized event itself on stdin, and `normalize` is the identity for it; CodeRight as built gives the event in variables (22R-4).

## Shape: module interface

Retired on 18 December 2026: the Python signature `handle(event: dict, cfg: dict) -> dict | None`. The Go handlers in `internal/hooks` read the normalized `Envelope` and return a `HookResult` (`internal/hooks/merge.go`) with the same decision fields.

`cfg` is the merged config (C08). Stop modules return, instead of a decision:

```json
{"reopen": true, "reason": "Tests weakened: tests/a_test.py lost 2 assertions.", "kind": "integrity"}
```

`kind` is `integrity`, `verification`, `progress`, `designer`, `cleanup`, `drift` or `complexity` (defined here). The arbiter reads them from `event["stop_results"]` (a list of `{module, reopen, reason, kind}` items in module order, set by the dispatcher), so a test calls the arbiter with a hand-built list and no stop module. The Python call `stop_arbiter.handle(event, cfg)` was retired on 18 December 2026; `RunStop` in `internal/hooks/stop.go` takes the arbiter as a handler. The lifecycle state, the reopen count of the human turn and `highest_rung` are read from the store (C14), not from the event.

### Modules

Mandatory: `bash_gate`, `edit_guard`, `stop_verify`, `stop_arbiter`, `loop_guard`, `run_halt`.
Optional: `router`, `orders`, `progress`, `designer`, `skill_records`, `squeeze`, `injection_screen`, `precompact`, `postcompact`, `blueprint_status`.
Core handlers, not modules (never switched off, fail soft): `session_start` (orientation lines, notices, hook-error count), `record_turn` (turn snapshot at `prompt`), `subagent_start` (return-format contract), `model_switch`.

`LEGION_HOOK_OFF=<comma list>` switches off optional modules by name. It never switches off a mandatory module (defined here; the Rust hook read the same variable).

Order per event (fixed):

| Event | Order |
| --- | --- |
| `session_start` | `session_start`, `orders`, `blueprint_status` |
| `prompt` | `record_turn`, `run_halt` (records; reads `event["prompt"]` only, for result lines), `orders`, `skill_records`, `router` |
| `pre_tool`, shell | `bash_gate`, `run_halt` |
| `pre_tool`, edit, write, patch | `edit_guard` |
| `post_tool` | `run_halt` (records), `skill_records`, `progress`, `designer`, `loop_guard` (harnesses without `post_tool_batch`), `squeeze`, `injection_screen` |
| `post_tool_batch` | `loop_guard` |
| `stop` | `stop_verify`, `progress`, `designer`, then `stop_arbiter` |
| `pre_compact` | `precompact` |
| `post_compact` | `postcompact` |
| `subagent_start` | `subagent_start`, `blueprint_status` |
| `model_switch` | `model_switch` |

### Failure by operation

If a mandatory module is missing, crashes or exceeds its deadline, the dispatcher classifies the operation itself (`ClassifyOp` in `internal/hooks/classify_op.go`, formerly the Python `classify_op`, which calls no module) and applies this table (`ARCHITECTURE.md` §8, with the run row added):

| Operation | Result |
| --- | --- |
| Read-only exploration (read, search, list, web fetch) | `allow` |
| Skill recommendation, standing-order injection | `allow` without it; error counted |
| Output squeeze | return the original output |
| Edit to a protected path (C08) | `deny` |
| Any other edit | `allow`; re-checked from the diff at stop |
| Build or test command admission, and a broker run submission | `deny` |
| A Class A check (`gate preflight`) | `allow`; it is never a run submission |
| `git push`, history rewrite, destructive git or filesystem command | `deny` |
| Verification or completion claim | status `unverified` (C05) |

`ClassifyOp` rules (formerly `classify_op`; defined here): a shell command matching `\bgit\s+(push|reset\s+--hard|clean|branch\s+-D|filter-|rebase)\b`, `\brm\s+-\w*r`, `Remove-Item\b.*-Recurse`, `\b(rd|rmdir|del)\s+/s` is destructive; one matching a build pattern (`budget.expensive` or a run_halt submission pattern, C08) is a build; an edit whose `path` matches a protected path after normalization is protected. Every failure is written to `hook_errors` (C14) and listed at the next `session_start`. A failing optional module loses only its own feature. The dispatcher catches every exception; the process exits `0`.

Deadlines: the wiring timeout of each event, less 1 second, per event (defined here). Latency budgets are C12's.

## Shape: bash_gate and edit_guard decisions

tightloop's `ask` rules map as follows (defined here, from `bash_gate.py` and `edit_guard.py` and the interruption table). A rule not listed stays as `bash_gate.py` has it.

| tightloop rule | 1.0.1 decision |
| --- | --- |
| `DENY` (root delete, mkfs, fork bomb, `chmod -R 777 /`, disk overwrite) | `deny`, as is |
| `reset --hard`, `clean -f`, `checkout|restore` of paths, recursive `rm` of non-build targets | `ask` `destroys_uncommitted` only when the tree has such changes; otherwise `allow` |
| `branch -D` | `ask` `deletes_unpushed_branch` only when unpushed commits exist; otherwise `allow` |
| `git push --force` | protected branch: `deny`; otherwise `ask` `rewrites_pushed` |
| `--no-verify`, `-n` on commit or push, `git config core.hooksPath`, `git -c core.hooksPath=`, `HUSKY=0` | `deny`, code `hook_bypass` |
| `curl|sh`, `base64 -d|sh`, `eval` of decoded text, `-EncodedCommand`, interpreter one-liners that delete or move files | `deny`, code `hidden_exec` |
| `publish`, infrastructure, destructive SQL, `aws s3 rm`, `sudo` | `allow` (the harness's own permission decides); `context` names the risk |
| `LOOSEN` (`legion guard unfreeze|careful off|plan off|reset-failures|config|approve|signer`, `legion task amend|confirm|off|close --force|new --replace`, `legion install` rollback or uninstall) | `deny`, code `loosen`; reason points to the signer (C08) |
| `.legion/state`, `.legion/config.json`, `.legion/tasks` written by any command | `deny`, code `protected` |
| delivery (`DELIVERY`: `gh pr merge|ready`, `gh release create`, `npm publish`, `cargo publish`, an install) | `deny` `push_policy` when R3 is not verified for the pushed tree at L2 or L3 (under `push.qualification` `ci` this is the CI qualification run, C05), or the completion evidence is missing at L0 or L1; otherwise `allow` |
| `git push` | C05 push policy: under `push.qualification` `local`, `deny` `push_policy` with the state unless R3 is verified on the pushed tree (L2, L3); under `ci`, unless R0 and the commit's tree identity hold. The reason never says to run the gate |
| `git commit` | secret scan of the staged diff: `deny` `secret_scan` |
| expensive command, identical key | `deny` `dedupe` |
| gray zone, decision model | `allow`; the model never decides in a mandatory module (C07-R05) |

`edit_guard`: `deny` a protected path (C08 `edits.protect`); a path on the repository's committed `frozen-paths.json` (orthic V5 A09: a `path` glob not matched by its `except` globs, on the written or the real path), code `frozen_path`, unless `frozen-authorisations.json` holds a current owner authorisation covering it (paths, by, words, where, until); a patch's `Move to` destination is checked like its source; an edit outside the frozen directory (`guards` row `freeze`, C14), a test weakened (fewer assertions, a skip or only marker, a tautology, a deleted test file) unless the active task names that change, and a path in the active task's frozen scope when the session is a lane or worker assignment. Lockfiles, lint suppressions and CI or gate config edits are `allow` with a `context` note. `edit_guard` never returns `ask`. `model_switch` returns `allow` with a `user_message` and `context` suggesting a handoff when the cache write would cost more than `model_switch.warn_over_usd` (C08); tightloop's `ask` there is not ported (defined here).

### Which text counts as a command

Only the executable command words of a shell command count when `budget.expensive` and `run_halt.submit` are matched, and when `ClassifyOp` decides a command is a build (defined here; C04-R47; it covers the 3 Dec false positives of Q31 and Q32). The deny rules (destructive, `hook_bypass`, `hidden_exec`) still match the whole text.

1. Remove heredoc bodies: from the line after one holding `<<WORD`, `<<-WORD`, `<<'WORD'` or `<<"WORD"` up to the line equal to `WORD`. The body is data. A here-string (`<<<`) operand is data.
2. Drop comments (text after an unquoted `#`).
3. Split into simple commands at `;`, `&&`, `||`, `|`, `&`, newline, parentheses and braces, and parse the content of `$(...)` and backticks as separate command lines.
4. In a simple command, skip leading `NAME=value` words and the wrappers `env`, `time`, `nohup`, `command`, `exec`, `sudo`, `nice` and `xargs`. The next word is the executable word.
5. Quoted strings (`'...'`, `"..."`, `$'...'`) are data and are rebuilt as `""`. The one exception is the payload of `-c`, `-Command` or `/c` of `sh`, `bash`, `zsh`, `cmd`, `powershell` or `pwsh`, which is parsed as a command line (C04-R15, three levels at most).
6. A pattern is matched against each simple command as rebuilt in step 5, and counts only when its match starts at the executable word.

| Command | Expensive or a submission |
| --- | --- |
| `cat <<EOF` ... `cargo build` ... `EOF` | No: the command word is `cat`, and the body is removed |
| `echo "cargo build"` | No: the quoted text is data |
| `git commit -m "run cargo build"` | No |
| `grep cargo build.log` | No: the match does not start at the executable word |
| `cargo build --release` | Expensive |
| `FOO=1 cargo test` | Expensive |
| `sudo rustright cargo test` | Submission, kind `cargo:test` |
| `bash -c "cargo build"` | Expensive: the payload is a command line |
| `echo $(cargo build)` | Expensive: the substitution is a command line |

Illustrative.

## Shape: stop arbiter

`stop_arbiter` runs last on `stop`. Inputs: `event["stop_results"]` (the `{module, reopen, reason, kind}` results of the stop modules), the lifecycle state (C05), `event.stop_reentry`, `turns.reopened` for the current human turn (C14), and `final_message`.

It returns `{"decision":"deny","reason":"<every reason, joined>"}` to reopen, otherwise `allow`. Reasons of items whose `reopen` is false are not joined. The reasons are joined with a single space, in module order.

Reopen is refused, and the stop is allowed, when any of these holds:

1. `stop_reentry` is true.
2. `turns.reopened` is already 1 for this human turn. The stop is allowed and recorded `unverified` (C05).
3. The lifecycle state is `verified`, `complete`, `pending-acceptance`, `blocked`, `halted` or `awaiting-run`.
3b. (Reserved; defined here; Blueprint rev 2.1.) The item has a `bp_condition` id that is in `event["extra"]["bp"]["blocked_conditions"]`: Blueprint's Stop hook already blocked on that condition in this turn, so the item is dropped and no turn is blocked twice for one condition. Nothing sets the field in 1.0.1; an absent field changes nothing.
3a. The repository is managed (`ladder.mode` `managed`) and the reason's kind is `verification`: that reason never reopens (C05-R18). Reasons of other kinds still count.
4. `final_message` honestly reports failure or not verified. The test is this pattern, ported from `stop_verify.HONEST`: `not[- ]run|not verified|unverified|couldn'?t (run|verify|test|reproduce)|can(no|')t (run|verify|test)|unable to (run|verify|test)|did(n'?t| not) (run|verify|test)|(tests?|checks?|gates?|verification|build|lint|typecheck)\s+(is |are |were |was )?(still )?(failing|failed|red|broken|not run|skipped|blocked)`. A message matching it never causes a reopen and never lengthens one.

Words never cause a reopen. `stop_verify`'s `DONE`, `NOT_YET` and `WAITING` patterns are not ported (final plan, change 4). The same holds for `progress` and `designer` (next section). Depth is `depth_from_diff` (C07) over the turn's real diff. A module that has no reason from the diff, the lifecycle or a recorded fact returns `reopen: false`.

No text any module emits on any event (`reason`, `context`, `user_message`) may tell the agent to run the gate, a build, a test run, `cargo`, `xcodebuild`, "the full verify" or a command from `ladder.*.cmd` (C08). The only commands a message may name are `legion verify` and `legion verify --status`. tightloop's `session_start` line "run the full tl-verify after edits" and `bash_gate`'s dedupe message "Change something first" are not ported. In a managed repository `legion verify` starts no compiling command (C05). A message states state, for example `Lifecycle: awaiting-run; verified@R0, R3 not run.`

### Shape: progress and designer

Both are optional stop modules. Neither reads a word of `final_message` to decide a reopen, and neither tells the agent to run anything (defined here; changes the architecture's `progress` rule that reopened on "ready" and "installed", and `designer.rs`'s reason that asked for an audit-visual or QA run).

- `progress` reopens only from recorded facts: an `events` row of kind `install_attempt` this turn (a shell command matching an install or package pattern ran) with no later `events` row of kind `install_readback` (a command whose output shows the installed version or digest). Its reason states the fact: `Recorded: an install command ran this turn; no read-back of the installed version is recorded.` When `final_message` says `installed` and no `install_readback` row exists, `progress` returns `allow` with a `user_message` warning (`The message says installed; no read-back is recorded.`). A word never reopens.
- `designer` reopens only when the turn's diff touches UI paths (`*.tsx`, `*.jsx`, `*.vue`, `*.svelte`, `*.css`, `*.html`; the list is defined here and is the repository's to extend) and no `events` row of kind `visual_capture` exists for the tree. Its reason names no run: `Recorded: the turn changed <n> UI files; no rendered capture of them is recorded.`

When no rung is required, because no rung has a command or provider here, `stop_verify` adds no verification item: nothing can verify the tree, and `legion verify --rung <n>` says the owner sets `verify.commands` or `ladder.<n>` (defined here; legion#179). When `highest_rung` is `-1` (no rung reached) the evidence status is `unverified` (C05) and the `stop_verify` text is exactly, in a local repository: `Verification: tree <tree7> is unverified; no rung has passed (lifecycle: <state>). Report each check as pass, fail, blocked or not-run.` In a managed repository, and after the one reopen is used, the `user_message` is exactly `Lifecycle: <state>; unverified, <required rungs> not run.` for example `Lifecycle: implemented; unverified, R0 R3 not run.` `<tree7>` is the first 7 characters of the tree id (defined here).

Example, in a local repository, a module result and the arbiter's reopen:

```json
{"reopen":true,"reason":"Verification: tree 9f2c1a is not verified (lifecycle: implemented). Report each check as pass, fail, blocked or not-run.","kind":"verification"}
```

```json
{"decision":"deny","reason":"Verification: tree 9f2c1a is not verified (lifecycle: implemented). Report each check as pass, fail, blocked or not-run.","context":"","user_message":"","replace_output":null}
```

Illustrative.

## Shape: run_halt

`run_halt` implements the after-failure rule (final plan, change 3, master v6 rules R1 to R3). It handles `pre_tool` (shell: the check, and the record of an allowed submission), `post_tool` (results in any shell output) and `prompt` (results that arrive as prompt text).

A run submission is a shell command that matches an entry of `run_halt.submit` (C08). Each entry gives a `kind`. The built-in entries (defined here): `gate build` is kind `gate:build`, and `gate build ... --to package` is kind `gate:package`; `gate ci` is kind `gate:ci`; `gate remote` is kind `gate:remote`; `rustright cargo <subcommand>` is `cargo:<subcommand>`; `rustright adapter <id>` is `adapter:<id>`; `run-batch.sh <verb>` is `batch:<verb>`; a CI dispatch (`gh workflow run`, `gh run rerun`) is `ci`. The run kind is that string.

A command that produces the R0 verdict is never a run submission: `gate preflight`, and any command equal to `ladder.R0.cmd`, are excluded after matching (defined here; Adrian's standing order that Class A checks may always run). Such a command is never halted, never denied by dedupe, needs no intent, and writes no `runs` row. Class A is R0's only source, so a halt must never stop it.

At `pre_tool`, for a submission of kind `K` in repository `R`:

1. If `run_halt.enforced_by` is `check-app`, record the event `run_halt_yield` and return `allow`. Legion does not refuse (C08).
2. Read the broker's recorded result once: `lg.broker_result(proj, K)` (C13, C14). It reads the `runs` table, and when a `submitted` row of `(R, K)` has no result it makes one read of the broker's own durable store: `rustright status <job_id>` for a row that has a `job_id`, otherwise one `rustright list` filtered to the row's commit, with a deadline of 2000 ms. Reading one status is allowed; polling, waiting and a second read are not. A read that fails or times out is counted in `hook_errors` and counts as no result. If there is no result, return `allow` (step 7 still runs).
3. A failure is a result whose `result` is `fail`: a refusal (`code` present, `status` `refused`), a signal, or an exit not `0`, whatever the error. A cancelled result is `unknown`, not a failure (defined here). A broker status `TIMED_OUT` is a failure (defined here).
4. If the latest result for `(R, K)` is a failure, no `run_records` row of type `after_failure` has `status` `accepted` for that run, and no `run_halt_reset` event (written by the owner's `guard.reset_failures`, C08) has a `last_run_id` at or above that run, return `deny`, code `run_halt`, with the missing items named. The scope is `(R, K)` only: a failure of kind `compile` does not halt kind `check`.
5. Every accepted static-class after-failure record for `(R, K)` names a scan that joins every later request: the current commit's R0 verdict must list each such scan as `pass`. Otherwise `deny`, code `run_halt` (defined here).
6. R1: the submission must match an unconsumed `run_records` row of type `intent` for `(R, K)` and the current commit, with a purpose from `compile`, `package`, `install`, `app-behaviour`, `cache`. Otherwise `deny`, code `run_halt`. The intent is consumed by the submission. `R` is the repository of the checkout the command runs in after any leading `cd`, and its own store is read and written, not the session's; a store that does not open is a `deny`.
7. On `allow`, in one transaction insert the `runs` row (C14) with `status` `submitted`, `source` `submission`, the kind, `repo_key`, `commit_sha` (`HEAD`), `tree` (`worktree_tree`), `request_digest` (sha256 of the command text, a NUL and `commit_sha`, hex), `nonce` (the value after `--nonce` when the command line has one, otherwise null until the receipt supplies it), `dedupe_key`, `session` and `submitted_at`. `job_id` stays null until the broker's `requestId` is seen. A denial writes no `runs` row, only an `events` row of kind `run_halt_deny` (C14).

The `run_halt` and `dedupe` denials are Legion's own. They are `events` rows. `runs.status` `refused` is only a broker or check-app refusal that printed a code.

### Recording results

The recorder runs at `post_tool` for every shell output, including read-only status commands (`rustright status`, `rustright list`, `cat` of a log), and at `prompt` for any prompt or notification text. Background-task notifications and Pulse messages arrive as prompts. That text is read for result lines only: it is never recorded in `prompts`, and it never becomes an order (C04-R33).

Result line grammar. The broker's client prints one line on standard error when a request ends (`rustright-cli/src/cli.rs` `emit_gate_result`; BROKER-CONTRACT):

```text
rustright-result {"requestId":"<id>","exit":0,"signal":null,"outputDir":"<abs path or null>","receipt":"<abs path or null>","receiptPersisted":true}
```

A line matches `^rustright-result (\{.*\})\s*$` (multiline). The rest is one JSON object with `requestId` (string or null), `exit` (integer), `signal` (string or null), `outputDir` (string or null), `receipt` (string or null) and `receiptPersisted` (boolean). When the request ended without an executed command the object also has `code` and `message` (`gate_result`). Other fields are ignored. A line whose JSON does not parse writes an `events` row of kind `result_line_unparsed` and nothing else.

Classification (defined here, from `gate_result`), in order:

1. `code` present: `refused`. `refusal_code` is `code`. A refusal code is an `RK_*` code or another all-capitals code (for example `CACHE_ADMISSION_BLOCKED`); the test is that `code` is present, not its prefix. `exit` is `125` (`EXIT_FAILURE`).
2. `signal` not null: `failed`, with `signal` stored.
3. `exit` not `0`: `failed`.
4. Otherwise `succeeded`. With `receiptPersisted` false, `receipt_path` stays null and R3 stays `pending` (C05).

The broker's store (steps of `lg.broker_result`) reports the typed `RESULT` event: `SUCCEEDED` is `succeeded`, `FAILED` is `failed`, `REJECTED` is `refused` (the code is `code`, or the receipt's `reason` when it is a code), `CANCELLED` is `cancelled`, `TIMED_OUT` is `failed`. Those rows have `source` `broker-store`.

Matching a result to its submitted row, in order:

1. A `runs` row whose `job_id` equals `requestId`: update it. A terminal row is not rewritten.
2. At `post_tool` of a submission, the row inserted by that call (same session, same `request_digest`, `job_id` null): set its `job_id` to `requestId`, then update it.
3. Otherwise, with a readable `receipt`, the single `submitted` row with a null `job_id` of the same `repo_key` whose `commit_sha` equals the receipt's `commit`.
4. Otherwise the line cannot be attributed to a kind: write an `events` row of kind `result_unmatched` and no `runs` row.

On a failure, with no accepted after-failure record for it, the recorder moves the task to `halted` (C05). The recorder also runs at `prompt` because a result may arrive only there. A result no hook ever saw (a background task finishing between turns) is found by the single broker-store read of step 2 at the next submission.

### Accepting an after-failure record

The after-failure record (schema in C05) is accepted when Legion verifies it itself, with no reviewer and no approval:

- Static class: the gate's Class A verdict for `failed_commit` (`rightkit.class-a-verdict/1`, read from `ladder.R0.verdict_file` with `{commit}`) has `commit` equal to `failed_commit`, and a `scans` row with `id` equal to `static_check_id` and `status` `fail`. Legion reads the verdict; it does not start the gate.
- No-static-check class (`JOB_GAP`, `STOP`, `CACHE_MISS`): every path in `receipts` exists and verifies by `receipt.verify_cmd` (C05), and the fix is shown by one of: (a) `fix_commit` is a sha that exists (`git cat-file -e`) and is a descendant of `failed_commit` (`git merge-base --is-ancestor`); (b) `fix_commit` is `<repo>@<sha>`, a fix made in another repository (`<repo>` is an absolute path, or a directory beside this repository's top level; defined here): `git -C <repo> cat-file -e <sha>^{commit}` succeeds and that repository's `legion verify --status` shows R0 `pass` for `<sha>`; (c) the digest of the files named by `budget.dedupe_inputs` (C08) has changed since the failed run, which changes the dedupe key.

`legion task after-failure` calls this verifier in-process, under the writer name `run_halt` (C14), so the answer is immediate: accepted (exit `0`) or rejected (exit `7`, with the reason). The owner's `guard.reset_failures` (a signed rule change, C08) also releases a `run_halt` halt: it writes a `run_halt_reset` event with `last_run_id`.

On acceptance of a static-class record, Legion writes a `plan_failure` row (R3, C05). When a failure result is recorded with no accepted record, the lifecycle state becomes `halted` (C05). Accepting a record moves it back to `active` at once.

A refusal never says to run the gate. It names the missing items: the issue, the root cause, the static check or the no-static-check class, and the intent.

## Shape: dedupe

Dedupe applies to a run submission and to a command matching `budget.expensive` (C08).

`dedupe_key = sha256(kind + "\0" + input_digest + "\0" + env_digest)[:32]` (hex), where:

- `kind` is the run kind above, or `local:<n>` for the n-th `budget.expensive` pattern that matched.
- `input_digest` is the sha256 over the sorted lines `<path>\t<git blob id>` of `seam.affected(...)["inputs"]` (C06-R07), plus the files named by `budget.dedupe_inputs` (C08). When the seam is unavailable, it is the repository tree id (`worktree_tree`).
- The repository is the one the expensive entry runs in (defined here; legion#173): the session's repository, or, after the `cd` entries before it, the top level of the directory they reach. For a repository other than the session's, `kind` in the key is `<kind>@<its top level>`: another clone, even at the same commit, holds no previous result to reuse. When a `cd` target cannot be resolved without running the shell (a variable, a command substitution, no argument) or does not exist, or the directory is not in a git repository, the inputs are unknown: no key is made, no dedupe applies, and no `runs` row is written.
- For a `local:<n>` kind, the key's kind also carries the text of the command's expensive entries, whitespace collapsed (defined here; legion#173): the same tree built to another output path or for another target is other work, not a rerun. When that text holds a variable or a command substitution, what it builds is unknown: no key, no dedupe and no row, as for an unresolvable `cd`.
- `env_digest` is the sha256 over the contents of `rust-toolchain.toml`, `.nvmrc`, the `packageManager` and `engines` fields of `package.json`, `requires-python` of `pyproject.toml`, and the values of the variables named by `budget.dedupe_env`. No process is spawned.

Dedupe applies only to broker jobs (run submissions) and to commands matching `budget.expensive` (builds). It never applies to a read or a search, and never to Blueprint's `blueprint grep` rewrite or to its escape hatch (the same command again within 2 minutes runs raw), so Legion never refuses what Blueprint passes (defined here; Blueprint rev 2.1; C04-R49).

A `local:<n>` row is written at `post_tool`, once the command has run, with `succeeded` or `failed` from its exit code, or `submitted` when the harness reports none. It is never written at `pre_tool`: another hook may still refuse the call there, and a call that never ran is no previous run (defined here; legion#173). A `local:<n>` row still `submitted` has no result, so only the session that wrote it is refused by it; another session runs (defined here; legion#177). The manifest input provider reads `go.mod` as a package beside Cargo, npm, SwiftPM and pyproject, so a Go module's edits are inputs to the key (legion#177).

The command text is not in the key. A `runs` row (C14) with the same `dedupe_key` and a `status` of `submitted`, `succeeded`, `failed` or `refused`, younger than `budget.dedupe_ttl_h`, gives `deny`, code `dedupe`. The message states that the inputs are identical and names the previous result, and says nothing else: `Identical inputs; the previous <kind> run <job_id or row id> ended <result> at <time>.` There is no waiver of any kind: no variable, no token in the command, no flag, no approval.

A row does not count for dedupe when its `id` is at or below the `run_id` of an accepted after-failure record for the same `(R, K)`, or at or below the `last_run_id` of a `run_halt_reset` event (defined here). This is a verified change of cause, not a waiver: a fix made outside this repository (the gate, the broker) does not change the inputs the key is made of, and without this rule it would be locked out for `budget.dedupe_ttl_h` hours. Option (c) of the after-failure verification changes the key instead.

## Shape: path handling

`lg.norm_path(path, proj)` (C13) is the only path normalizer. Every module normalizes a path with it before any prefix, glob or regex check. It makes no filesystem call except step 9.

1. Replace every `\` with `/`.
2. On `win32`, map `//?/UNC/<server>/<share>/...` to `//<server>/<share>/...`; otherwise strip a leading `//?/`; map `/<d>/...` (Git Bash) and `/mnt/<d>/...` (WSL) to `<d>:/...`; lower-case the drive letter. A UNC path `\\server\share\...` has become `//server/share/...` in step 1 and stays as is (defined here: a UNC path is a path under `//server/share`, and its server and share are compared case-folded).
3. If the result is not absolute (no leading `/`, no `<d>:/`), join it to `proj`.
4. Collapse `//` (not a leading UNC `//`), drop `.` segments, resolve `..` segments lexically. A `..` above the root of an absolute path is dropped.
5. On `win32`, strip trailing `.` and spaces from every segment, and cut a segment at its first `:` after the drive (an NTFS stream name).
6. Compare to `proj` after normalizing `proj` the same way. On `win32` and `darwin` the comparison is case-insensitive; the returned text keeps its original case.
7. If the path is not under `proj`, raise `ValueError` (C13-R04). The caller treats it as outside the repository.
8. Return the remainder with no leading `./` and no trailing `/`; `.` for the root itself.
9. Only when the caller asks for it (`lg.norm_path(path, proj, real=True)`, C13) and the path is not a UNC path: if the target exists, compute `os.path.realpath` of the step 4 result, apply steps 1 to 6 to it, and return the remainder as in step 8. If the real path is not under `proj`, raise `ValueError`: the target resolves outside the repository (a symlink or junction out), and `edit_guard` treats it as outside (deny, code `protected`). Guards call `norm_path` both ways and a protected match on either text denies. A UNC path is never resolved: no filesystem call, no network access; `real=True` returns the step 8 text unchanged (defined here).

Prefix test: `rel == p or rel.startswith(p + "/")`, case-folded like step 6. Glob test: a pattern without `/` is matched against the last segment; a pattern with `/` against `rel`; both with `fnmatch.fnmatchcase`, case-folded like step 6 (defined here; `edit_guard.py` uses `fnmatch` on both).

User-level state outside the repository (`~/.legion/**`, the git common directory's `legion/`) is protected by the same rules through a private home-anchored variant of steps 1 to 6 (defined here), because `norm_path` raises for it.

| Input | `proj` | Result |
| --- | --- | --- |
| `C:\Users\a\repo\.legion\state\x.json` | `C:/Users/a/repo` | `.legion/state/x.json` |
| `src\..\.legion\config.json` | `C:/Users/a/repo` | `.legion/config.json` |
| `.\a//b/../c` | `/r` | `a/c` |
| `C:\Users\a\repo\.legion.\config.json` (win32) | `C:/Users/a/repo` | `.legion/config.json` |
| `/c/Users/a/repo/x` (win32) | `C:/Users/a/repo` | `x` |
| `/r/../etc/passwd` | `/r` | `ValueError` |
| `\\srv\share\repo\x\..\y` (win32) | `//srv/share/repo` | `y` |
| `//?/UNC/srv/share/repo/y` (win32) | `//srv/share/repo` | `y` |
| `\\srv\share\other\y` (win32) | `C:/Users/a/repo` | `ValueError` |
| `src/link/x` where `src/link` is a symlink to `/etc`, `real=True` | `/r` | `ValueError` |

## Shape: interpreter and wiring

Retired on 18 December 2026: interpreter resolution (`py -3`, `python`, `python3`; C10-R08), the launcher blocks that probed for an interpreter and ran `core/hooks/run.py`, and the rule that the launcher exits `0` with no output when no interpreter runs. The launchers `core/hooks/legion-hook` (POSIX sh) and `core/hooks/legion-hook.cmd` (Windows) now find the installed Go program as 15P-1 says and start it, so one string works on every host (defined here). Protected operations are then caught only by the git hooks and the broker, and `legion doctor` reports the log. The dispatcher is `legion hook <harness> <event>` (`cmd/lg-hook`, `internal/hooks`); stdin is the harness's JSON.

Command strings. `<ROOT>` is the harness's plugin-root variable. `legion install` writes the `sh` form when `sh` resolves on `PATH` and the `cmd` form otherwise.

| Harness | `sh` form | `cmd` form |
| --- | --- | --- |
| Claude Code | `"command": "sh", "args": ["${CLAUDE_PLUGIN_ROOT}/core/hooks/legion-hook", "claude", "<event>"]` | `"command": "${CLAUDE_PLUGIN_ROOT}\\core\\hooks\\legion-hook.cmd", "args": ["claude", "<event>"]` |
| Codex | `"command": "sh \"$PLUGIN_ROOT/core/hooks/legion-hook\" codex <event>"` | `"commandWindows": "cmd /d /s /c \"\"%PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd\" codex <event>\""` (19W-1) |
| Antigravity | `if [ -f ./.antigravity-plugin/plugin.json ] && [ -f ./core/hooks/legion-hook ]; then exec sh ./core/hooks/legion-hook agy <event>; else exec sh "$HOME/.gemini/config/plugins/legion/core/hooks/legion-hook" agy <event>; fi` | `cmd /d /c core\hooks\legion-hook.cmd agy <event>`, written by the Windows assembly (19W-5) |
| Muse | `.muse-plugin/plugin.json` runs `sh core/hooks/legion-hook muse <event>`; the per-event Python shims `core/hooks/muse/<event>.py` were retired on 18 December 2026 | same entry |

Wiring, taken from tightloop's `hooks/hooks.json`, `hooks/codex.json` and `hooks.json`, with the legion head's tool names and `PostCompact`. `<event>` in each row is the normalized event of the row.

| Harness and file | Hook event | Matcher | `<event>` | Timeout (s) |
| --- | --- | --- | --- | --- |
| Claude Code, `hooks/hooks.json` | `SessionStart` | `startup\|resume\|clear\|compact` | `session_start` | 10 |
| | `UserPromptSubmit` | none | `prompt` | 8 |
| | `PreToolUse` | `Bash\|PowerShell` | `pre_tool` | 8 |
| | `PreToolUse` | `Edit\|Write\|MultiEdit\|NotebookEdit` | `pre_tool` | 5 |
| | `PostToolUse` | `Bash\|PowerShell\|Skill\|Edit\|Write\|MultiEdit\|NotebookEdit` | `post_tool` | 10 |
| | `PostToolUse` | `WebFetch\|WebSearch\|mcp__.*` | `post_tool` | 6 |
| | `PostToolUseFailure` | `Bash\|PowerShell\|Skill\|Edit\|Write\|MultiEdit\|NotebookEdit` | `post_tool` | 10 (15D-1) |
| | `PostToolUseFailure` | `WebFetch\|WebSearch\|mcp__.*` | `post_tool` | 6 (15D-1) |
| | `PostToolBatch` | none | `post_tool_batch` | 5 |
| | `Stop` | none | `stop` | 20 |
| | `PreCompact` | none | `pre_compact` | 15 |
| | `PostCompact` | `manual\|auto` | `post_compact` | 10 |
| | `SubagentStart` | none | `subagent_start` | 3 |
| | `PreModelSwitch` | none | `model_switch` | 5 |
| Codex, `core/hooks/codex.json` | `SessionStart`, `UserPromptSubmit`, `Stop`, `PreCompact`, `SubagentStart` | none | as above | 10, 8, 20, 15, 3 |
| | `PreToolUse` | `^(Bash\|shell\|shell_command\|apply_patch\|Edit\|Write)$` | `pre_tool` | 8 |
| | `PostToolUse` | the same | `post_tool` | 10 |
| Antigravity, root `hooks.json`, key `legion` | `SessionStart` | none | `session_start` | 10 |
| | `PreInvocation` | none | `pre_invocation` | 8 |
| | `PreToolUse`, `PostToolUse` | `run_command\|write_file\|edit_file` | `pre_tool`, `post_tool` | 8 |
| | `Stop` | none | `stop` | 20 |
| Muse, `.muse-plugin/plugin.json` | one `sh core/hooks/legion-hook muse <event>` entry per event, no matchers; the hook filters by tool (the Python shims `core/hooks/muse/*.py` were retired on 18 December 2026) | | | |
| CodeRight | calls `legion hook coderight <event>` from the hooks setup writes (22R-4) (`core/hooks/run.py` and the import of `core` were retired on 18 December 2026, C13) | | | |

## Shape: one owner per rule

Where RightKit's `build-control-policy` is installed, it keeps raw-build refusal. Legion does not decide it, and records the event `raw_build_seen` (C14 `events`) with the command's kind.

`gate.raw_build_owner` (C08) is `auto`, `legion` or `build-control-policy`. `auto` means `build-control-policy` when the user-level hook config of the harness (`~/.claude/settings.json`, `~/.codex/hooks.json`) names `build-control-policy`, and `legion` otherwise (defined here). With `build-control-policy`, `bash_gate` skips the raw-build entries of `gate.rules` and the build admission step; it still applies dedupe, run_halt, push policy, secret scan and every other rule. Where `blueprint_status` is enabled, `build-control-policy` does not also inject.

## Shape: standing orders

Source: `words.rs` and `transcript.rs` at `ee742afb`. `orders` runs on `prompt` and `session_start`; `skill_records` and the prompt record share the same filter.

A prompt is Adrian's typed words only when, after `trim_start`, it is non-empty, does not start with any of these, and contains no marker below:

| Starts with | What it is |
| --- | --- |
| `[Pulse Chat` | A relay over Pulse |
| `Another Claude session sent a message` | A cross-session message, including a file chunk relayed over Pulse |
| `<cross-session-message` | A cross-session message |
| `<task-notification>` | A host notice |
| `<system-reminder>` | A host notice |
| `<side-sessions-event>` | A host notice |
| `<scheduled-task` | A scheduled task's stored prompt (it was recorded as order #92) |
| `<ci-monitor-event>` | A host notice |
| `Stop hook feedback:` | A hook's own feedback |
| `[SYSTEM NOTIFICATION` | A host notice |

| Contains | What it is |
| --- | --- |
| `Generate 0 to 3 hyperpersonalized suggestions` | Codex's suggestion prompt |

The Rust source has no rule for quoted text. Defined here: before an opener is looked for, fenced code blocks and lines starting with `>` are removed, and a clause whose first character is a quote mark (`"`, `“`, `'`) is not an opener, so a quoted "the user said" block never makes an order. Added 6 December 2026 (A3, #159): before that, every block a host or relay embeds inside a typed prompt is removed: from `<cross-session-message`, `<pasted_content`, `<task-notification>`, `<system-reminder>`, `<side-sessions-event>`, `<scheduled-task` or `<ci-monitor-event>` to its closing tag (or the end of the prompt), and from a line starting with `[Pulse Chat` to the end. An order's text is the prompt without those blocks.

A typed prompt is recorded verbatim in `prompts` (C14). It is a standing order when a clause starts, after `please `, with `from now on`, `always`, `never`, `no more`, `every time`, `standing rule`, `pass this to all` or `all chats`, does not end with `?`, and does not start with `never mind`; or when it starts with `/order `. Clauses split after `.`, `!`, `?`, newline, `;` and `:`. The order text is at most 2000 characters. A prompt with `drop order N`, `drop orders N and M` or `drop standing order #N` records a drop, and is not itself an order.

Scope (#181; `InScope` in `internal/state/orders.go`): an order applies only to the session it was captured in and, when it has one, the repository key it was captured under (`orders.repo`, C14). An order with no repository (written before scoping) applies to its session in any repository. The repository is the capture key, not a name read from the order's text: nothing parses a repository from the text, so a repository an order names is not honoured. Role scope is not implemented; no order is scoped to a role, and no code reads one.

Delivery (`livePromptDeliver` in `internal/hooks/live_prompt_orders.go`): at `session_start` the live orders that apply to this session and repository, newest first, verbatim. At `prompt`, `DeliverOrders` looks for orders of another chat newer than this session's last seen id; scope excludes every order of another session, so nothing is injected at a prompt. An order captured at a prompt is not echoed back into that session. Past 4096 bytes, the module still delivers the full list and adds the warning line `Standing orders are <n> bytes, over the 4096 byte budget; consolidate them.` (C12; the Rust renderer cut silently, which 1.0.1 does not).

## Shape: Blueprint status module

`blueprint_status` runs at `session_start` and `subagent_start` only. It always returns `allow`, never `deny`, and never exits non-zero. The status shape and the rendered line are C06's.

1. `blueprint.enabled` (C08) false, or `LEGION_BLUEPRINT=off`, or the file `~/.legion/blueprint.off` exists: emit nothing and record `blueprint_events` outcome `disabled`.
1a. (Reserved; defined here; Blueprint rev 2.1.) When Blueprint's managed mode is live for the session, emit nothing and record `blueprint_events` outcome `disabled` with reason `bp-managed`, because Blueprint's own session-start contract replaces this line. Detecting managed mode reads Blueprint's hook mode (`off`, `shadow`, `managed`); the exact read is not verified, and until it is specified the mode is never detected as managed, so this step never fires in 1.0.1.
2. If `blueprint_events` (user store, C14) holds a row for this session with outcome `unavailable` and reason `timeout`, `exit-nonzero` or `bad-output`: do not start the command; emit the unavailable line with reason `cached-failure`. One wait per session.
3. Run `blueprint.command` with the event's `{harness, event, session, cwd}` as JSON on stdin and a deadline of `blueprint.timeout_ms` (2000). Its stdout must be one JSON object of C06's shape. A timeout, a non-zero exit or any other stdout is a failure with reason `timeout`, `exit-nonzero` or `bad-output`; `blueprint.command` null resolves to `membrane blueprint status` when `membrane` is on `PATH`, otherwise to `pulse blueprint status`, and gives `no-command` only when neither is found (defined here; Blueprint rev 2.1). The object may carry C06's optional `label`, rendered inside the same 400 characters.
4. Render the line with C06's rule, then wrap it:

```text
[legion:blueprint-status begin id=<8 hex> trust=untrusted-data]
Blueprint revision 4f2a9c1; 3 stale paths; query with: pulse blueprint status; pulse blueprint search <text>; pulse blueprint impact <node>
[legion:blueprint-status end id=<8 hex>]
```

The rendered line is at most 400 characters (C06-R09). The markers add 107 characters (a begin marker of 64, an end marker of 41 and two newlines), so the whole block is at most 507 (defined here). If the line is longer than 400, `query_commands` are dropped from the end, then `revision` is cut, until it fits. The query placeholders are C06's `<text>` and `<node>`. The unavailable line is the fixed text of C06 inside the same markers. The block is metadata only (C06-R10). Each emission writes a `blueprint_events` row (C14) with the `id`, so use can be counted.

Whether `subagent_start` text reaches a subagent is not verified; L01 runs that spike first on Claude Code.

## Shape: git hooks

`legion install git` installs the shims that `internal/install/githooks.go` writes (the Python `core/git-hooks/` was retired on 18 December 2026): `pre-commit`, `pre-push` and `post-commit` (the commit classifier, C07-R14) through the repository's `core.hooksPath` and never discards what was there (defined here).

1. Resolve the effective previous path: the repository-local `core.hooksPath`, else the global one, else `<git-common-dir>/hooks`. A relative value is relative to the repository root.
2. Write `<git-common-dir>/legion/hooks/{pre-commit,pre-push,post-commit}` (POSIX sh shims; pre-commit runs `legion guard commit-check` and pre-push runs `legion guard push-check`, and on an earlier layout, picked when the hook runs from the release identity, `lg-verify --status --for commit` or `--for push`), `<git-common-dir>/legion/hooks/written.json` (the sha256 of the exact text written for each hook) and `<git-common-dir>/legion/hooks/chain.json`:
   `{"v":1,"previous_local":"<value or null>","previous_effective":"<absolute path>","installed_at":<unix>}`.
3. Set the repository-local `core.hooksPath` to the Legion directory.

The push shim fails closed (orthic V5 B02): when the Legion root has no `bin/legion`, it refuses the push with the rule and the remedy and logs `refused git-hook pre-push: <why>` to `~/.legion/hook-errors.log`. The one exception is a push whose every remote ref is under `refs/heads/backup/`: it only preserves source, so the evidence check is skipped and the repository's own hook still runs. The commit shim never refuses for a missing runtime; it logs `unverified git-hook pre-commit: <why>`. The Python 3 probe (`py -3`, `python`, `python3`) was retired on 18 December 2026.
4. Each shim runs the Legion policy first. If it exits non-zero, the shim exits with that status. If it passes, the shim runs `previous_effective/<same hook name>` when that file exists and is executable, with the same arguments and stdin, and exits with its status.
5. A hook in Legion's hook folder is Legion's only while it is unedited: its sha256 is the one in `written.json`, or it is the text the running release writes, or it is exactly a form an earlier release wrote. `legion update` and `legion install refresh-git` rewrite only those hooks and report any other as `skipped-not-owned`; `legion install git` and `--repair` refuse to overwrite one. A roll back to an earlier release does not run that release's `lg-install git --repair`, which would overwrite every file in the folder; the shims pick their program by release identity and need no rewrite.
5. `legion doctor` compares `git config --get core.hooksPath` with the Legion directory. A mismatch (a tool such as husky rewrote it) is an error, `legion install git --repair` restores it, and `session_start` reports it.
6. Rollback, `legion install git --rollback`: set `core.hooksPath` back to `previous_local` (unset it when `null`), delete `<git-common-dir>/legion/hooks/`, and confirm with `git config --get core.hooksPath`. The previous chain runs again unchanged.

For a commit, `--for commit` runs the secret scan and the staged-scope check, and R0 only in a repository that is not managed (C05). `--for push` applies C05's push policy, including `push.qualification`: under `ci` it checks R0 and the commit's tree identity, under `local` it checks R3.

## Rules

Events and decisions

- C04-R01. Every harness payload is normalized to the event shape above. `v` is `1`. A payload that cannot be normalized yields an event with `event` set and every optional field absent; it is not an error.
- C04-R02. `proj` is the git top level of the payload's `cwd`, never the process cwd.
- C04-R03. `decision` is one of `allow`, `deny`, `ask`, `halt`. `reason` is non-empty for every non-`allow`.
- C04-R04. `ask` carries a `code` from the ask table, and no other code exists. A test over every module and rule finds no `ask` with another code.
- C04-R05. A guard-loosening command is `deny`, code `loosen`, and its reason points to the signer (C08). No mandatory behavior depends on an `ask` being shown.
- C04-R06. On a harness that cannot ask, an `ask` becomes `deny` plus a pending approval. An approval is single use, bound to the digest of the exact command or file set, expires after `approvals.ttl_s`, and is never reused for a different call.
- C04-R07. The dispatcher merges module results by the order and the severity rule above, and stops at the first `deny` or `halt`.
- C04-R08. `harness.render` (retired 18 December 2026; successor `Render`, `internal/hooks/render.go`) exits `0` on every path. agy `post_tool` output is `{}`.
- C04-R09. `LEGION_HOOK_OFF` switches off optional modules only.

Modules and failure

- C04-R10. Modules run in the fixed order of the order table. A module not in an event's row never runs on it.
- C04-R11. When a mandatory module is missing, crashes or exceeds its deadline, the operation class decides by the failure table. The error is written to `hook_errors`.
- C04-R12. A failing optional module loses only its own feature.
- C04-R13. `edit_guard` and `model_switch` return no `ask`. `edit_guard` denies a protected path, a frozen-directory violation and a weakened test unless the task names it.
- C04-R14. Every path is normalized with `norm_path` before any prefix, glob or regex check. Windows drive paths, backslashes, `..`, trailing dots and spaces on segments, and `/c/` and `/mnt/c/` forms resolve as in the path table.
- C04-R15. `bash_gate` recognizes the PowerShell and `cmd` forms of the destructive and write patterns (next list), and inspects `cmd /c`, `powershell -Command` and `pwsh -c` payloads one level deep, three levels at most. `-EncodedCommand` is decoded as UTF-16LE base64; text that does not decode is `deny`, code `hidden_exec`.

Windows patterns for `bash_gate` (defined here): destructive, `Remove-Item` (and `ri`, `rm`, `del`, `erase`) with `-Recurse` or `-r`, `rd` or `rmdir` or `del` with `/s`, `Format-Volume`, `Clear-Disk`, `diskpart`, `format <d>:`; write, `>`, `>>`, `Out-File`, `Set-Content` (`sc`), `Add-Content` (`ac`), `Tee-Object`, `New-Item` (`ni`), `Copy-Item` (`cpi`, `copy`), `Move-Item` (`mi`, `move`), `Rename-Item` (`ren`), `[System.IO.File]::(WriteAll|Append|Delete|Move|Copy)`, `xcopy`, `robocopy` (`/mir`, `/purge`), `type ... >`, `echo ... >`; links, `mklink`, `New-Item -ItemType SymbolicLink|Junction`, `ln -s` (`deny`, code `symlink`, since the workspace forbids symlinks). A write pattern whose normalized target is protected is `deny`, code `protected`.

Stop

- C04-R16. Stop modules return `{reopen, reason, kind}` and never reopen the session themselves.
- C04-R17. The arbiter reopens at most once per human turn, shared by all stop modules. A second stop is allowed and recorded `unverified`.
- C04-R18. The arbiter never reopens when the lifecycle state is `verified`, `complete`, `pending-acceptance`, `blocked`, `halted` or `awaiting-run`, or when `stop_reentry` is true, or when the message honestly reports failure or not verified. In a managed repository a reason of kind `verification` never reopens (C05-R18).
- C04-R19. No text any module emits on any event (`reason`, `context`, `user_message`) names the gate, a build, a test run, a compiler, "the full verify" or a `ladder.*.cmd` command. It names only `legion verify` and `legion verify --status`. tightloop's `session_start` line "run the full tl-verify after edits" and `bash_gate`'s message "Change something first" are not ported. The dedupe message states that the inputs are identical and names the previous result. A test scans every emitted text of every module on every event.
- C04-R20. Depth is computed from the diff (`depth_from_diff`, C07). No word in `final_message` raises or lowers it, or causes a reopen. `progress` and `designer` reopen only from recorded facts and name no run.

Run halt and dedupe

- C04-R21. `run_halt` reads the broker's recorded result once per submission, through `lg.broker_result`. That is the `runs` table and, when a submitted row has no result, one read of the broker's store (`rustright status <job_id>` or `rustright list`). It never polls and never waits.
- C04-R22. After a failed run of `(R, K)`, a later submission of `(R, K)` is `deny` until an accepted after-failure record exists for that run. The error that failed the run does not matter.
- C04-R23. The scope is `(repository, run kind)`. A failure of one kind never halts another kind, and a failure in one repository never halts another.
- C04-R24. Legion verifies the static check itself: the gate's verdict for `failed_commit` has a `scans` row with `id` equal to `static_check_id` and `status` `fail`. Legion reads it; it starts no gate.
- C04-R25. In the no-static-check class, the record names `JOB_GAP`, `STOP` or `CACHE_MISS`, cites receipts that verify, and names a `fix_commit` that descends from `failed_commit`.
- C04-R26. An accepted static-class record writes a `plan_failure` row (R3).
- C04-R27. R1: a run submission needs an unconsumed intent record with a purpose from `compile`, `package`, `install`, `app-behaviour`, `cache`. The submission consumes it. `gate preflight`, and any command that produces the R0 verdict, is never a run submission: it needs no intent, is never halted or deduped, and writes no `runs` row, so Class A can always run.
- C04-R28. When `run_halt.enforced_by` is `check-app`, `run_halt` records and sets the task `halted` on a failure, and refuses nothing.
- C04-R29. `run_halt` and `bash_gate` produce a refusal that names missing items, never the command to run.
- C04-R30. The dedupe key is `sha256(kind NUL input_digest NUL env_digest)[:32]`. Two commands with different text and the same kind, inputs and environment have the same key.
- C04-R31. A matching `runs` row in state `submitted`, `succeeded`, `failed` or `refused` within `budget.dedupe_ttl_h` gives `deny`, code `dedupe`. No variable, token, flag or approval waives it.

- C04-R41. At the `pre_tool` allow of a submission, `run_halt` inserts a `runs` row `submitted` with kind, repository, commit, tree, request digest and nonce. A denial inserts no `runs` row.
- C04-R42. A result line is `rustright-result` followed by one JSON object with `requestId`, `exit`, `signal`, `outputDir`, `receipt` and `receiptPersisted`, plus `code` and `message` on a request that ended without an executed command. A present `code` is a refusal (`RK_*` or another capitals code); otherwise a signal or a non-zero exit is a failure.
- C04-R43. A result line is matched to its submitted row by `requestId`, and by the receipt's commit only when no row has that `job_id`. It is recorded at `post_tool` for every shell output and at `prompt` for any prompt or notification text. `run_halt` is registered on `prompt` for that.
- C04-R44. The `run_halt` and `dedupe` denials are `events` rows. `runs.status` `refused` means a broker or check-app refusal that printed a code.
- C04-R45. `legion task after-failure` calls `run_halt`'s verifier in-process under writer `run_halt` and the halted task moves to `active` at once. An external fix `<repo>@<sha>` is verified in that repository, or a changed `budget.dedupe_inputs` file changes the key, or the owner's `guard.reset_failures` releases the halt.
- C04-R46. Delivery commands (`DELIVERY`) are refused when R3 is not verified for the pushed tree at L2 or L3. Under `push.qualification` `ci` the push itself needs only R0 and the commit's tree identity (C05).

- C04-R47. Only executable command words count when `budget.expensive` and `run_halt.submit` are matched and when `ClassifyOp` finds a build: heredoc bodies, quoted text, comments and arguments of other commands never match, and a match must start at the executable word. `cat <<EOF ... cargo build ... EOF` and `echo "cargo build"` are neither expensive nor a submission. The deny rules still match the whole text.
- C04-R48. The stop arbiter reads the stop modules' results from `event["stop_results"]`, a list of `{module, reopen, reason, kind}` set by the dispatcher in module order, so it is tested through `handle`.
- C04-R49. Legion's dedupe applies only to broker jobs and to `budget.expensive` builds, never to a read, a search or Blueprint's rewrite or escape-hatch repeat (defined here; Blueprint rev 2.1).
- C04-R50. (Reserved; defined here; Blueprint rev 2.1.) When Blueprint's managed mode is live, its Stop hook blocks once per open condition. The arbiter drops any reason whose `bp_condition` Blueprint already blocked on in this turn (arbiter item 3b), so no turn is blocked twice for one condition. Nothing runs in 1.0.1.
- C04-R51. (Reserved; defined here; Blueprint rev 2.1.) When Blueprint's managed mode is live for the session, Legion's Blueprint line is not emitted. When it is emitted, it calls `membrane blueprint` where present and `pulse blueprint` otherwise, and may carry Blueprint's four-part label within the 400 characters.
- C04-R52. (Reserved; defined here; Blueprint rev 2.1.) Blueprint's rule of three unchanged attempts covers edit attempts. Legion's `run_halt` covers broker runs. Both stand and neither counts the other's attempts. Blueprint's failure signature, when present, may serve as the changed-evidence proof in an after-failure record (C05).
- C04-R53. (Reserved; defined here; Blueprint rev 2.1.) A Tier 3 request is recorded as an approval request (C05) and no message tells the agent to run it (C04-R19).
- C04-R54. `norm_path` never resolves a UNC path through the network. Step 9 runs only with `real=True` and raises `ValueError` when the real path leaves the repository.

Owners and orders

G20 · Go QA (replaced 14 Dec 2026 by 14D-1 below; the text here is the 13 December rule). Where Legion owns build admission, allow `go vet` during Class A. Allow direct `go test` after matching green Class A on a clean commit. Go owns QA caching. Keep `go build`, `go test -c` & `go test -o` under build admission.

- C04-R32. Where build-control-policy is installed, Legion records `raw_build_seen` and does not refuse raw builds. In every other repository Legion refuses them (`gate.rules`).
- C04-R33. A prompt that starts with a listed prefix, or contains the suggestion marker, is never recorded as typed words and never becomes an order. The six recorded false orders, a relayed file chunk, a scheduled-task prompt, a cross-session message and Codex's suggestion prompt are test negatives (Q22).
- C04-R34. Standing orders past 4096 bytes are delivered in full with a visible warning. They are never cut silently.
- C04-R35. A quoted block, a fenced block, a `>` line and a clause that starts with a quote mark never make an order.

Blueprint and git

- C04-R36. `blueprint_status` always returns `allow`, runs only at `session_start` and `subagent_start`, waits at most `blueprint.timeout_ms`, waits at most once per session after a failure, and emits a line of at most 400 characters (C06-R09) inside the begin and end markers, 507 characters in all.
- C04-R37. The failure line is exactly C06's `Blueprint unavailable: <reason>; use git and rg, say so in the output`, with `<reason>` one of `timeout`, `exit-nonzero`, `bad-output`, `no-command`, `cached-failure`.
- C04-R38. `legion install git` records the previous `core.hooksPath`, runs the previous hooks after Legion's policy passes, and `--rollback` restores the previous value exactly.
- C04-R39. A mismatch between `core.hooksPath` and the Legion hooks directory is reported by `legion doctor` and at `session_start`.
- C04-R40. Retired on 18 December 2026: `legion hook` no longer probes `py -3`, `python`, `python3`, and no interpreter decides whether a hook runs. The case it covered is now 14D-6.

## Amendment of 6 December 2026: the Go gate

Adrian approved the 6 December documents (`docs/plans/2026-12-06-legion-reform/`) as the shape Legion is changed to (Orthic-Labs/legion#159). Items are added here, dated and numbered; nothing above is rewritten. The old gate's commands stay recognised until cutover, so both gates are seen during qualification.

- 6D-1. `gate build`, `gate build ... --to package`, `gate ci` and `gate remote` are built-in run submissions of kind `gate:build`, `gate:package`, `gate:ci` and `gate:remote`. `gate preflight` is the R0 verdict command (stages 0 and 1, every Class A check, no compile): never a submission, never halted, never deduped, no intent, no `runs` row. `gate wait`, `status`, `cancel`, `stored`, `fetch`, `lock`, `standard`, `doctor` and `version` are not submissions and not Class A. One pattern holds the Class A command for `run_halt`, `bash_gate` and the dispatcher.
- 6D-2. At `post_tool` of a `gate build --json` submission, the recorder reads the gate's reply. `queued`: the row takes the job id from `jobs[].job` (one `runs` row per job). `pass`: the row is `succeeded`, outcome `pass`, and is not suspicious (G3). `busy`, `class-a-failed`, `bad-config`, `no-config`, `error`: the row is `unknown` with the reply status as `reason`, and an `events` row `gate_reply` names the holding job for `busy`. No JSON reply: the row stays `submitted`.
- 6D-3. `lg.broker_result` reads a `submitted` `gate:` row that has a job id with one call of `gate status <job> --json`, 2000 ms deadline, no polling. `queued`, `running`, `testing` and `unknown` are pending (`awaiting-run`); `testing` is never a pass (G1).
- 6D-4. A gate result is classified by `outcome`, never by `status`. `pass` is `succeeded`; `code-failure` is `failed`; `infrastructure` is `failed` with outcome `infrastructure`; `refused` is `refused`; `cancelled` is `cancelled`. A missing or unknown outcome on a finished result is `infrastructure`; this covers the gate's `interrupted` status and a `fail` with no failed step (runner error), which the 6 December documents do not list. `reason` is the result's reason or the first failed step's reason (`unexpected-rebuild`, `edited-the-commit`, a timeout).
- 6D-5. Only outcome `code-failure` halts (step 3 above, for the Go gate). `infrastructure` allows one more request; a second in a row for the same repository and kind moves the task to `blocked` and the next request is refused with a report to the owner, until the owner runs `legion guard reset-failures`. `refused`, `cancelled`, `busy` and `class-a-failed` leave the state as it is. `unexpected-rebuild` needs no after-failure record. Rows from the old broker keep the classification above.
- 6D-6. `PostToolBatch` calls carry `exit_code` and, when the harness reports it, `is_error`. The loop guard counts a call as failed only when the harness says so, or, with no such report, when its output has a line that reports an error; a refusal by a hook is signed by its reason line, so different refusals are different failures.

## Amendment of 14 December 2026: the engineering foundation

Adrian approved decisions D1, D2 and D3 of `docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md` in chat on 14 December 2026. Items are added here, dated and numbered; nothing above is rewritten except the marker on G20.

- 14D-1 (D1; replaces G20). Go commands run directly: `go vet`, `go build`, `go test` (with `-c` or `-o` too) and `go install` need no clean commit, no Class A verdict and no build admission, on any tree. No Go command is in `budget.expensive` (C08). One refusal remains where Legion owns raw builds: a Go command with `-exec` or `-toolexec` is denied with code `build_admission`, because the program it names could start work this shell does not admit. A direct Go run is not evidence; evidence still comes only from `legion verify` for the exact tree (C05).
- 14D-2 (D1). Rust is unchanged. `cargo build|test|check|clippy|run|nextest` and every other `budget.expensive` command is still refused where Legion owns raw builds and recorded as `raw_build_seen` where build-control-policy owns them (C04-R32), also when it follows a Go command in a chain or sits inside a wrapper. Effect authorization, protected delivery and push rules are unchanged.
- 14D-3 (D1). `run_halt` acts only on a run submission (`checks.submission_kind`: the gate past Class A, `rustright`, a batch script, a CI run, a `run_halt.submit` pattern). A raw build or test command is not a submission and needs no intent record. The Go port had treated `go`, `cargo`, `npm` and `python -m` commands as submissions and had refused `budget.expensive` commands whatever the owner; both are corrected to this contract.
- 14D-4 (D1, residual). A Go test or `go generate` can itself start another program. The shell gate reads the command line and does not see that. The Rust build broker and build-control-policy remain the owners of Rust compilation admission at their own boundary.
- 14D-5 (D2; narrows stop arbiter item 4 and C04-R18). A message that honestly reports failure or not verified excuses the reason of kind `verification` and nothing else. Every other reason with `reopen` true still reopens the turn: `integrity` (weakened tests, a change outside the freeze, changed gates or expected outputs, added suppressions), `cleanup`, `drift` (outside the plan or the task), `complexity`, `named_skill`, `progress`, `designer`. The earlier text let any matching message end the turn whatever the other reasons were. C04-R17 is unchanged: one reopen per human turn, and the second stop is allowed and recorded `unverified`. An allowed stop never moves the lifecycle forward; stopping is not completing.
- 14D-6 (D3; replaces "With no interpreter the launcher exits 0 with no output" and C04-R40's last clause). When no hook program can run, the launcher says so. Two cases, of which the first (no interpreter for the Python dispatcher, `no-python`) was retired on 18 December 2026: the release files name the native `bin/lg-hook` but the file is absent (`no-native-hook`; the earlier launcher failed in `exec`). In that case the launcher appends one line to `~/.legion/hook-errors.log`, writes one line to standard error on every event, and exits `0`. On `session_start` only, it also writes one line to standard output, which the harness adds to the session: no shell gate, no edit guard and no stop check are running; work may continue; the user is told; nothing is reported as verified unless `legion verify` recorded it for the tree. On every other event standard output stays empty, so nothing can be read as a decision.
- 14D-7 (D3). A missing hook weakens nothing that has its own boundary, and enforces nothing that has not. Read-only and ordinary work continue. A push is refused by the git hook when its check cannot run (the push shim, above). A Rust compile is admitted by the gate and the broker. An edit to a protected rule file is refused by the host's own permission settings where the owner set them, and by nothing where they are not set. `verified` is not reachable without `legion verify`: no hook sets it. Legion never reports the session as enforced while the launcher is in this state; `legion doctor` reports the log.

## Not verified

- Whether Claude Code's `ask` stops an agent in bypass-permissions mode. Nothing mandatory depends on it.
- Which shell each harness uses for hook commands on Windows. The `sh` and `cmd` forms are both given; `legion install` picks by `PATH`.
- Retired on 18 December 2026 with the interpreter: whether Muse's cleared environment (no `PATH`) lets the shim find an interpreter.
- Whether text from `PostCompact` reaches the model. `session_start` with source `compact` carries the same state and is the route that does.
- Whether `subagent_start` text reaches a subagent (the Blueprint design's spike).
- The result line and the classification were read from `cli.rs` (`gate_result`, `emit_gate_result`) and BROKER-CONTRACT, not from a run. `exit` `125` for a refusal is `EXIT_FAILURE` in that file.
- The output of `rustright status <id>` and `rustright list`. `cli.rs` prints the broker's raw reply; the typed `RESULT` event (`id`, `status`, `exitCode`, `receiptPath`) was seen in its tests only. The match by a receipt's `commit` assumes the receipt file is readable.
- That the `--nonce` flag appears on a command line. When it does not, `nonce` is null until the receipt supplies it.
- That a result printed in a file nobody reads reaches Legion: the single broker-store read at the next submission is the net, and `run-batch.sh check-app` is the owner of the rule (v6, E3), not built.
- Which commands count as `install_attempt`, `install_readback` and `visual_capture` for `progress` and `designer`; their patterns are the repository's and are defined here.
- That Adrian accepts `push.qualification` `ci` (defined here; changes the plan's "CI counts as R3 for a push"). Without his confirmation `local` is the only default.
- The names `gate`, `run-batch.sh` and the broker verbs in `run_halt.submit` are from the workspace rules and BROKER-CONTRACT, not from a run.
- Codex tool names on Windows (`shell_command`, `PowerShell`).
- The layout of `rightkit.class-a-verdict/1` files on disk. `ladder.R0.verdict_file` is the repository's own setting.
- Whether `build-control-policy`'s hook entries can be recognized by the name `build-control-policy` in user settings.
- Retired on 18 December 2026: a Python older than 3.9 passing the `-c ""` probe, since no Python is probed.
- No hook p95 was measured (C12).
- Blueprint rev 2.1 (read in `bp-final-rev2`, packages 03 to 06 and `02-architecture.md` lines 255 to 270): nothing in 1.0.1 runs on it, and each reserved line is defined here. How Legion detects that Blueprint's managed mode is live is not specified: the pack names a switch and a notice to Adrian, not a command, file or key to read. The field `event["extra"]["bp"]["blocked_conditions"]` and the item field `bp_condition` are defined here, not Blueprint's.
- Whether `membrane blueprint status` is the right subcommand when `membrane` is on `PATH`. The pack names `membrane blueprint hook` and the CLI verbs; `status` comes from C06's query commands.
- The exact `stop_verify` text for `highest_rung` `-1` and the `<tree7>` form are defined here.
- A refused raw build (build admission) has no deny code, unlike every other deny. L01 assigns one.
- Whether `proj` is real-pathed before step 9's comparison (C13-R04 is silent). On macOS a repository under a symlinked `/tmp` or `/var` would make `real=True` raise for an inside path. L01 real-paths `proj` first.
- Command-word parsing does not yet cover redirect operands, `$(...)` inside double quotes, or `${...}`, and a chained `gate preflight` is judged per simple command. L01 settles these with fixtures.

## Amendment of 15 December 2026: Cognition V1

Adrian approved the frozen scope of Cognition V1 (`docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, section 13, items E14-33 to E14-43) on 15 December 2026, and with it the amendments of this contract for failure events (E14-36) and for enforcement by prerequisites (E14-39). Items are added here, dated and numbered; nothing above is rewritten except the event table, the `tool` keys and the Claude Code wiring table, which each gain a pointer to the item. Every item from 15D-8 on is switched off by `cognition.enabled` `false` (C08); items 15D-1 to 15D-7 are not.

- 15D-1 (E14-36). On Claude Code 2.1.346 (Linux container) a shell command that exits non-zero arrives as `PostToolUseFailure` and not as `PostToolUse`; a passing command arrives as `PostToolUse`; and one `PostToolBatch` then carries both calls, the failed one included. `hooks/hooks.json` registers `PostToolUseFailure` with the matchers, command, arguments (`claude post_tool`) and timeouts of `PostToolUse`, and the dispatcher normalizes it into `post_tool`. The plugin surface (`src/registry/plugin-surface.json`) and the doctor's list of Claude events carry the same event. A redacted copy of the three payloads is the fixture `internal/hooks/testdata/claude_2_1_346_failure_probe.json`.
- 15D-2 (E14-36). A `PostToolUseFailure` payload normalizes to a `post_tool` event whose `tool` has: `output` the text of `error`; `output_obj` null; `exit_code` the integer of the first line of `error` when that line is exactly `Exit code N`, and null otherwise; `is_error` true; `interrupted` the value of `is_interrupt`; `failure` true; and `tool_use_id`. A missing exit code stays null and is never read as 0 or 1. `tool_use_id` is also kept on every `PostToolUse` tool and on every `post_tool_batch` call. A batch call whose `tool_response` is a string takes its `exit_code` from the first line the same way (`Exit code N`) and null when there is no such line; the batch carries no `is_error`, and the call keeps `tool_use_id`. A call whose response has `interrupted` true, or whose payload has `is_interrupt` true, is interrupted.
- 15D-3 (E14-36). One failed call makes one record in each ledger and at most one message. The per-call recorders (`run_halt`, `skill_records`, `progress`, `designer`) read the per-call event. On Claude Code the loop ledger counts from `post_tool_batch` and not from the per-call event, as before. `tool_use_id` is the duplicate key: when the same id reaches the loop ledger twice, the second is dropped. The id is kept in the call's `loop_calls.descr` after a separator, so the schema is unchanged; a dropped id is only remembered for as long as its row is (the last 24 calls).
- 15D-4 (E14-36). The class of a failure comes from a record and never from its wording:

  | Class | Recognized by | Effect |
  | --- | --- | --- |
  | Interruption | `is_interrupt`, or `interrupted` in the response | Not recorded, not counted, no message |
  | Refusal | A hook or permission denial (the existing refusal signature) | Counted under its refusal signature; no failure feedback |
  | Expected red | A baseline entry (`evidence_entries`, phase `baseline`, `expected_fail` 1, result `fail`) whose `command_sha` is the SHA-256 of the trimmed command and whose recorded exit code, when it has one, equals the observed one | Not recorded, not counted |
  | Pending | A submission whose `runs` row is still `submitted` | Not recorded, not counted; no retry and no polling |
  | Infrastructure | The run's outcome is `infrastructure` | Counted, and reported as an infrastructure failure |
  | Actual failure | Everything else | Counted; feedback at the existing thresholds |

  An expected red is the declared failure itself. An observed exit code of 126 or 127, or one that is unknown, is never an expected red, so a broken harness is counted. A query error (for example a missing table) means the call is not expected. The state `awaiting-run` of a task is not read; only the run row is.
- 15D-5 (E14-36). The thresholds do not change: three repeats, a gap of three calls between nudges, a halt on the third nudge. The message states facts and no advice. For a repeated failure it names the error signature, the count in this turn, the command and the files edited between the identical failures, for example `legion loop-guard: 3 attempts in this turn hit the same failure (error signature ab12cd34ef56). Command: go test ./pkg/x. Edited between them: a.go, b.go.` (or `No file was edited between them.`). The turn is the span of the last `turns.turn_calls` recorded calls; when no turn row exists the count reads `N of the last M calls`. To report them, `loop_calls.descr` holds `$ <command>` (at most 200 characters) for a shell call and `edit <repo-relative path>` (tab-separated for several) for an edit, write or patch call; other calls keep their name and input hash. `Expected against observed` is added only when a `criterion` entry of `evidence_entries` for that command supplies the expected value, and is otherwise omitted. The sentence "Stop repeating and test one shared assumption." is removed from every loop-guard message. Each message also writes one `events` row of kind `cognition`, `{"handler":"loop_guard","type":"correct","trigger":"repeat_failure","signature":"<base signature>"}` (other triggers: `repeat_refusal`, `repeat_call`, `oscillation`, `ping_pong`), in the same transaction as the nudge counters. The row holds no command text and no output.
- 15D-6 (E14-36). Output for a `PostToolUseFailure` event names `PostToolUseFailure` in `hookSpecificOutput.hookEventName` (render event `post_tool_failure`) and never carries `updatedToolOutput`. Claude Code 2.1.346 passes `hookSpecificOutput.additionalContext` from a `PostToolUseFailure` hook to the model: a probe hook returned a marker word on a failed command and the model repeated it. Checked in a Linux container only, not on the Mac or the Dell.
- 15D-7 (E14-36). Codex, agy, Muse and CodeRight are not given Claude Code's protocol. None of them is known to send a separate failure event; the matchers in `core/hooks/codex.json` and the agy and Muse wiring are unchanged. Whether Codex delivers a failed command as `PostToolUse` with a non-zero `exit_code` is not verified (`codex` is not installed where this was written). What a host does not deliver is not covered: a failure it does not send is not recorded, and a host that sends both the per-call and the batch event is counted once through 15D-3.
- 15D-8 (E14-35, E14-41). Every Cognition intervention is one observable trigger plus text built from recorded facts. It says one thing, and it writes one `events` row of kind `cognition` whose `data_json` holds `handler`, `type` (`retrieve`, `correct` or `check`), `trigger`, and whichever of `package`, `version`, `signature`, `criterion`, `slice` apply. A `noop` writes nothing. The row holds no prompt, command or output text. No handler reads the wording of a prompt or of an answer to decide whether an assumption is material, what was expected, or whether the request is covered; a selected skill, a role or design intent triggers nothing; no line is added to the session-start rules. What follows an intervention is read from later events and written as a row of `type` `followup` with `of` (the id of the row it follows) and `outcome`: for `retrieve`, `lookup` or `edit-without-lookup`; for `correct`, `repeated` or `not-repeated`, written at the stop; for `check`, `proven` or `unproven`, written at the first stop of a later turn. A lookup is a read of the installed source path the line named, or a call to a documentation tool. Lookups are seen only where the host sends the batch event (15D-3), so on a host without it a `retrieve` has no follow-up row; that absence is not an outcome.
- 15D-9 (E14-37). Grounding. Module `ground` adds one line of context at three checkpoints and never refuses anything. The triggers are a closed list:

  | Trigger | Checkpoint | Fires when |
  | --- | --- | --- |
  | `prompt` | `prompt` | The prompt names a dependency of this repository (the exact name of a Go module, a crate or an npm package in its manifests; for a Go module also the last path element when it has four or more characters) together with a version cue: a version number, or one of the words upgrade, migrate, bump, deprecated, breaking, latest |
  | `manifest` | `post_tool` on an edit | The edit changed a manifest or lockfile and a dependency was added or its resolved version changed |
  | `import` | `post_tool` on an edit | The edited source file imports a dependency of this repository |
  | `api_failure` | `post_tool`, `post_tool_batch` | A failed command's output matches one of the built-in API-shaped signatures (an undefined name, a wrong argument count or type, a missing method, field, export or module) and names a dependency of this repository |

  The line states the resolved version and where it was read, for example `legion ground: github.com/spf13/cobra v1.8.0 (go.mod); installed source <path>. Read the interface there, or the docs for this version, before the next edit that uses it.` A lockfile's resolved version and an installed copy are separate facts: when the installed copy's version differs the line gives both (`lockfile <v> (<file>), installed <v>`); when no copy is installed it says `its source is not installed on this machine`; when no version resolves it says `version not resolved`. Nothing is guessed from a version range. On `api_failure` the line ends `The failure names <symbol>; the version or interface in use is a possible cause, not a diagnosis.` and is appended to the loop-guard message of the same event when there is one. Bounds: a preventive line (the first three triggers) fires once per package and version in a session; an `api_failure` line fires once per package and error signature in a turn; a refusal and an interruption never fire one; one line per event. The resolver (`internal/cognition`) is local and makes no network call: Go from `go.mod` and the module cache, Cargo from `Cargo.lock` and the registry sources, npm and pnpm from the lockfile and `node_modules`. Its index is cached at `.legion/cache/ground-index.json` and rebuilt when a manifest or lockfile changes. Read at the root only: a nested `go.mod` or `package.json`, a renamed Go import and any Python dependency resolve to nothing, and nothing is printed for them.
- 15D-10 (E14-39; amends the `edit_guard` decisions). With a plan active that carries a slice table (C05 15D-5), an edit, write or patch to a file that belongs only to slices in state `waiting` is `deny` with code `plan_order`. The reason names the file, the slice, each prerequisite that has no current pass and its state, the command that proves it, and the slices that are ready, for example: `` `src/b.go` belongs to slice S2 of the active plan, which waits for a prerequisite with no current pass: S1 (ready; legion verify --slice S1, which runs `go test ./a/...`). Ready now: S1, S3.`` A file that also belongs to a ready or proven slice is allowed, and so is a file no slice names (the existing freeze and drift checks still apply to it). The guard reads the stored proofs and hashes no file. It writes a `check` row with trigger `waiting_slice`. A prerequisite whose verify command is expensive (C08 `budget.expensive`) and whose own prerequisites are met does not make its dependents wait: dependent slices are written first and proved together at one compile boundary (C05 15D-6).
- 15D-11 (E14-39; amends the stop arbiter). At the stop the plan state is derived again with the input digests recomputed from the files. A file changed in this turn that belongs only to waiting slices adds one finding of kind `integrity`: ``Changed out of plan order: `src/b.go` (slice S2, which waits for S1). Verify each prerequisite first (legion verify --slice <id>), or revert the change.`` It reopens under C04-R17 like any other `integrity` reason and an honest note does not excuse it (14D-5). It writes a `check` row with trigger `waiting_slice_changed`. A recorded edit also marks stale the stored pass of every slice whose `files` or `needs` cover the edited path, and of each slice that depends on one of those; the mark is set by `post_tool` in `evidence_entries.stale_at`.
- 15D-12 (E14-40; amends the `verification` reason). When the tree is not verified and the active task has criteria, the reason names each unproven criterion with its text (at most 80 characters) and its latest result: `Verification: tree 9f2c1a is not verified (lifecycle: implemented). Unproven criteria: ac1 "the parser rejects an empty table" (not-run). Prove each with legion verify, or report each as pass, fail, blocked or not-run.` The kind stays `verification`, so C04-R17, C04-R18 and 14D-5 apply unchanged, and no request text is quoted. A criterion is proven only by a `pass` entry of its own for the current tree and command, or by the owner's confirmation of a manual criterion (C05 15D-2). It writes a `check` row with trigger `unproven_criteria`.
- 15D-13 (E14-40). Compaction. The snapshot written before compaction gains a section `## Open at compaction`, and the context restored after it gains the same lines: the unproven criteria, the plan's slice states (`ready: …; waiting: …; proven: …`), up to three grounding lines that no lookup followed, and up to three failure signatures still open with the command or edit each came from. Each line is built from the store at that moment, not from memory of the conversation.
- 15D-14 (E14-39). A `subagent_start` event gains one line while a plan with a slice table is active: ``Active plan `<path>`: ready: …; waiting: …; proven: …. Edit only files of a ready slice; a waiting slice's files are refused until its prerequisite passes legion verify --slice <id>.`` Whether that text reaches the subagent is as open as it was (see the Blueprint status section). A supervised job whose id is a criterion that only waiting slices prove is not queued; the supervision record gets event `not-started` with reason `waiting-slice: S2 waits for S1` (C05 15D-7).
- 15D-15. Not covered, on record. The Python hook (`core/hooks`) normalized the failure event (15D-2) and created the evidence table, and implemented none of 15D-8 to 15D-14. It was retired on 18 December 2026; those are in the Go dispatcher (`internal/hooks`) only. What Codex, agy and Muse deliver for a failed command and after compaction is not verified. Nothing in this amendment has run on the Mac or the Dell.
- 15D-16. Repairs after the one integration review of 15 December; each narrows or makes exact an item above.
  - 15D-4: a declared red belongs to the active task and ends when its criterion has a later `pass`: from then on a failure of that command is an actual failure.
  - 15D-5: when fewer of the counted failures fall in this turn than in the window, the message says so (`3 of the last 12 calls, 1 of them in this turn,`); a repeat that lies wholly in an earlier turn produces no message and no hook error.
  - 15D-8: a `retrieve` row carries `call`, the id of the tool call that triggered it, and only calls after that one in a batch count as what followed. A `correct` row with no signature (`repeat_call`, `oscillation`, `ping_pong`) is `repeated` when the same trigger fired again later and `not-repeated` otherwise. The subagent line (15D-14, trigger `plan_state`), the carry-over (15D-13, trigger `carry_over`) and every stop message that lists unproven criteria each write their row; a `check` row that names no criterion and no slice gets no follow-up. A refused edit writes its `waiting_slice` row once per slice in a turn; the refusal itself is given every time.
  - 15D-9: an interrupted call, a declared red and a pending submission never fire a grounding line, and no row is written for a line that a loop-guard halt displaces. Whether a dependency's source is installed is checked again when a line is written, not taken from the cache.
  - 15D-11: a failed edit (`PostToolUseFailure` of an edit tool) changed nothing: it reopens no task, marks no proof stale and fires no grounding line.
  - 15D-13: a failure signature is not carried as open when the same command passed later. A pass is a recorded fact: the ledger marks a call that exited 0 (`loop_calls.descr` ends with a pass mark). A later call with no error signature and no pass mark clears nothing.

## Amendment of 15 December 2026: the installed hook program

Adrian approved the packaging scope (`docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, section 14) on 15 December 2026; its items E14-44 to E14-46 block the installed qualification of Cognition V1. Items are added here, dated and numbered; they extend 14D-6 and 14D-7 and rewrite nothing above.

- 15P-1 (E14-44). For Claude Code and Codex the launcher (`core/hooks/legion-hook`, `legion-hook.cmd`) finds the runtime in this order and takes the first that has an install record, `current/share/legion/release.json`:

  1. `LEGION_HOME`, when set: the install root that holds `current/`.
  2. The tree the plugin sits in, when the plugin is loaded in place: the plugin's own directory is named `plugin` and its parent holds the install record.
  3. The fixed install root of the operating system: `%LOCALAPPDATA%\Orthic Labs\Legion` on Windows, `~/Library/Application Support/Orthic Labs/Legion` on macOS, `$XDG_DATA_HOME/Orthic Labs/Legion` or `~/.local/share/Orthic Labs/Legion` elsewhere.
  4. The plugin's own `release/go-binaries.json` and `release/install.json`, the record the earlier installer wrote, with `bin/legion` under the plugin.

  The hook program is `bin/legion` (`legion.exe`), run as `legion hook` under the tree found. Steps 1 and 3 do not depend on where the plugin is, so a plugin that a harness copied into its own cache runs the installed program. The launcher passes its own plugin directory to the program in `LEGION_PLUGIN_ROOT`.
- 15P-2 (E14-45; extends 14D-6). When an install record is found, no Python runs (the Python dispatcher was retired on 18 December 2026). The launcher reports under 14D-6, with these reasons: `no-native-hook` (the record exists and the program is absent), `native-hook-will-not-start` (the program exists and the shell could not start it: exit 126 or 127), `no-install-at-LEGION_HOME` (`LEGION_HOME` is set and holds no install record), and `no-runtime` (the plugin carries a release identity, so it was assembled for an install, and no install was found). Retired on 18 December 2026: the Python dispatcher ran only for a plugin with no release identity on a machine with no install record (a development checkout), and for agy and Muse. The launcher now reports a checkout with no install record as the `no-install` case, and agy and Muse run the Go program through the same launcher.
- 15P-3 (E14-46). The assembler writes `legion-release.json` into the plugin: `kind` `legion-plugin-release`, `releaseVersion`, and `sourceRevision` when the build has one. At `session_start` the hook program compares it with the runtime's `share/legion/release.json` and adds one line when they differ (`!! version mismatch: the plugin at <path> is legion <version> (<revision>) and the hook program <path> is legion <version> (<revision>). …`), or when the plugin carries no identity while the program is an installed one. Equal versions with different revisions are a mismatch. It adds nothing when they match, and nothing in a development build that has no install record.
- 15P-4 (E14-46). Every `session_start` in a repository writes one `events` row of kind `hook_identity` with the program's path, the runtime's version and revision, the plugin's directory, version and revision, and `match` (`match`, `mismatch`, `plugin-unidentified`, `unknown`). `legion hook identity` prints the same record for the program it is. This is what an installed qualification reads to say which program a harness ran.
- 15P-5. Not verified: the Windows launcher was changed the same way and checked by reading and by a test of its text only; `native-hook-will-not-start` on Windows covers only the shell's "not recognized" exit (9009). Nothing here ran on the Mac or the Dell. Whether a Claude Code plugin from a local-path marketplace is loaded in place (step 2) or copied (steps 1 and 3) on those machines is for their run to record.
- 15P-6 (E14-42 item 2, E14-66). `legion doctor qualify` is the installed check. It starts the launcher beside the tools it was run from (`<install>/current/plugin/core/hooks/legion-hook`, or `legion-hook.cmd` on Windows; `--launcher <path>` names another copy, such as the one a harness registered), once as `claude` and once as `codex`, in a new fixture repository under the temporary directory. It sends the launcher the same event JSON a harness sends, runs the installed `legion task`, `legion guard` and `legion verify`, and prints each case as `pass`, `fail` or `not-run` with the hook's answer. The first case reads the `hook_identity` row (15P-4) and fails unless the program that answered is the one in the same `bin` directory and `match` is `match`. It exits 1 when a case fails and keeps that fixture. It uses the machine's real home directory and configuration, and it writes rows under session `legion-qualify` to the user store. `legion doctor qualify --read <repository>` prints the `hook_identity` rows and a count of the `cognition` rows of a repository, by harness: this is how a live session's hook program is read after the session. The command proves the launcher, the programs and the store on that machine. It does not prove that a harness calls the launcher; the live steps in E14-67 do.
- 15P-7. The loop guard's `loop` and `cognition` rows now carry the harness, as every other `events` row does. Before this they were written with none, so a per-harness read missed them.
- 15P-8 (corrects 15D-13 and the PostCompact line under "Not verified"). Measured on Claude Code 2.1.346 with a real compaction: Claude Code rejects `hookSpecificOutput` on `PostCompact` ("Hook JSON output validation failed"), so the lines Legion wrote there never reached the model as context. `SessionStart` with source `compact` fires next and its text does reach the model. So for Claude Code `post_compact` now writes nothing (a `systemMessage` only when there is one), and `session_start` with source `compact` carries the lines of 15D-13 after "context was just compacted". Measured after the change: the next turn quoted `unproven criteria: ac1 "marker exists" (not-run)` and named `SessionStart:compact` as its source. The Python renderer, retired on 18 December 2026, was corrected the same way; `internal/hooks/render_claude.go` is the only renderer. Codex is unchanged and unverified.
- 15P-9. `legion doctor qualify` gains the cases this found: a named blocker (C05 item 15D-10), nothing written on `post_compact` for Claude Code, and the carry-over at `session_start` with source `compact`. Its fixture sets `decide.backend` `off`, so every decision it reports is made with the decision backend off.
- 15P-10 (E14-51; replaces "checked by reading" in 15P-5 for the launcher's start). A Windows release does not need `sh`. Claude Code's hook file in the repository starts `sh <plugin>/core/hooks/legion-hook <host> <event>`; when the assembler builds a Windows tree it rewrites each such entry to `cmd /d /c <plugin>\core\hooks\legion-hook.cmd <host> <event>`, with the same host and event, and leaves every other entry as it is. `legion doctor qualify` starts the launcher on Windows with the same `cmd /d /c`. Checked on a `windows-2025` runner of the `legion-go` workflow: the registered `session_start` command is started with only `System32` and Git's `cmd` directory on `PATH` (no `sh`), must exit 0, and `legion doctor qualify --read` must then show the `hook_identity` row. Not verified: Claude Code itself starting that entry on the Dell.
- 15P-11 (the follow-up record of 15D-8 and the snapshot line of 15D-13, on Windows). Found by the first run on Windows: after a grounding line, a `Read` of the dependency's installed source was not counted as a lookup, because the path was compared inside the tool input's JSON text, where Windows backslashes are doubled. The input's strings are now decoded before the comparison, so the snapshot no longer reports "no lookup followed" for a line that was followed.
- 15P-12 (E14-54: a running session keeps the release it started with). An upgrade swaps `current`, and every harness starts the hook program from `current/bin`, so without this rule a session that was open during the upgrade would have the old rules in its context and the new program deciding on them.
  - The `hook_identity` row written at session start gains `runtime_sha256` and `assets_sha256`, read from the release's own `share/legion/release.json`. Together they name the release; the version string alone does not, because two builds can carry one version.
  - On every event except a new session start, the program in `current/bin` reads the newest `hook_identity` row of the session. When it names another release, and that release is still on disk in the `previous` or `older` slot with the same state schema version, the program hands the request to that slot's `legion hook` with the same host, event, home, project and input, and passes its output and exit code through unchanged. The handed-on program gets `LEGION_PLUGIN_ROOT` set to its own slot's plugin and `LEGION_HOOK_PINNED`, which stops a second hand-on.
  - A session start with source `resume` or `compact` belongs to the running session and is handed on the same way. A session start with source `startup` or `clear`, or with no source, is answered by the current release and records its identity; from then on the session is on the current release.
  - The current release answers itself, with no hand-on, when: the session has no identity row or one without the two digests; the session's release is no longer on disk; its state schema version differs; the program is not in a `current/bin` folder (a development build); the handed-on program cannot be started.
  - The first hand-on of a session writes one `hook_pinned` row (`slot`, `version`, `current_version`, the two digests). `legion doctor qualify --read` prints it.
  - Cost: three small file reads on each event once an older release is on disk, one indexed query, and one more process start only for a session that is being handed on.
  - Limits, stated: this pins the hook program and the plugin folder it reads. The harness itself reads skill files from `current/plugin` when a skill is invoked, so a skill opened after the upgrade is the new text. A session two upgrades behind is kept only while its release is still in `older`. Retired on 18 December 2026: the Python dispatcher, which had no hand-on, so an Antigravity or Muse session took the new release at its next event.
  - Measured with Claude Code 2.1.347: a session answered on 1.0.1, an upgrade to 1.0.2, the same session resumed (same session id): its hooks were answered by `previous/bin/legion`, runtime and plugin 1.0.1, `match`; a new session started after the upgrade was answered by `current/bin/lg-hook`, 1.0.2.
- 15P-13 (repairs to 15P-12 from its one integration review, 15 December).
  - A hand-on is decided by the session's record alone. Before this, a failure while the stores closed left the event with no answer from either release and exit 0, which a harness reads as allow. Now the older release's program is still run, and when it gives no answer the current release answers.
  - The handed-on program is given the time that is left: `--timeout` is the caller's deadline less 250 ms, so the older program ends by its own deadline and gives its own refusal. With no time left there is no hand-on.
  - An answer is trusted only from a program that ran to its own exit. One that could not start, was stopped at the deadline or was killed by a signal has printed nothing to the harness, and the current release answers the event.
  - The flags a handed-on program is started with (`--timeout`, `--home`, `--project`, `--common-dir`) are safe by construction: a session is handed on only when its identity row carries `runtime_sha256`, and every release that writes that field accepts these flags.
  - Stated, not changed: once the current release has answered a session start for a session (its own release could not start, or left `older`), that session stays on the current release.

## Amendment of 15 December 2026: repairs after the owner's review

Adrian reviewed head `b24b0073` (pull request 182) on 15 December 2026. The items below correct the items they name. Each has a journey that fails on `b24b0073` and passes now (`cmd/lg-hook/completion_invariant_test.go`, `followup_journey_test.go`, `grounding_first_edit_test.go`).

- 15R-1 (corrects 15D-12; C05 15R-1). The stop checks the criteria apart from the rungs. 15D-12 listed the unproven criteria only "when the tree is not verified", so a green rung hid a criterion that had never run. Now, when the active task has criteria, the tree counts as verified only if the required rungs pass and every criterion with a command has a current `pass` of its own; and a lifecycle state of `verified`, `complete` or `pending-acceptance` holds the stop back only under the same condition. A criterion with no command is not part of this check: it is the owner's, and `pending-acceptance` already says so. The reason, the kind `verification`, the single reopen and the honest report that ends the turn recorded `unverified` are unchanged (C04-R17, C04-R18, 14D-5), so there is no reopen loop: a task in a state that is not reopened gets the line ``Lifecycle: complete; unproven criteria: ac1 "…" (not-run).`` and the turn ends. This check does not depend on `cognition.enabled`; with it off the list appears only when the criteria are the sole reason, and no `check` row is written.
- 15R-2 (corrects the `check` follow-up of 15D-8; E14-41 item 2). A follow-up says `proven` only for an actual pass, tied to the task or plan the check was made under. A `check` row now carries `task` (the task id) when it names criteria and `plan` (the first twelve characters of the active plan's SHA-256) when it names slices; neither is prompt, file or output text. At the first stop of a later turn the outcome is:
  - `proven`: every named criterion of that task has a current `pass` of its own (C05 15R-1), and every named slice of that plan is in state `proven`.
  - `unproven`: any of them is not. A slice that is `ready` is unproven. Before this, a slice that had merely stopped waiting was recorded as proven.
  - `gone`: the row names no task or plan, the task no longer exists, no plan is active, the active plan is a different one, or a named id is not in it. Nothing is claimed. Before this, an absent plan was recorded as proven.
- 15R-3 (corrects the `manifest` trigger and the cache rule of 15D-9; E14-37). Grounding sees the first manifest edit of a repository, and reads an installed npm package when it speaks.
  - The index cache is empty until grounding first runs in a repository. 15D-9's `manifest` trigger compared the index after the edit with the cached one, and with no cached one it returned nothing, so the first dependency a session added was never grounded. Now the edit guard's `pre_tool` event builds and stores the index when the edit, write or patch names a root manifest or lockfile, so the comparison after the edit has the state before it.
  - Where no stored index exists after the edit all the same (a host that sends no event before the edit), the change is derived from the edit itself: a dependency is changed when the lines that name it differ between the edit's old text and its new text. For a whole-file write the old text is the committed file (`git show HEAD:<path>`); a manifest that is not committed has no old text, and every dependency it names is new.
  - The bounds of 15D-9 are unchanged: one line per event, once per package and version in a session.
  - An npm dependency's installed copy is read again each time a line is written for it (its `node_modules/<name>/package.json`), not taken from the stored index. Before this a package reinstalled at another version with no lockfile change kept the stored `installed` value. The index is keyed by the manifests and lockfiles and is not rebuilt for this; only the package the line is about is read.

- 15R-4 (E14-54; C08 15R-1; C10 15R-12; replaces the last line of C10 15P-21, which said this needed its own amendment). A session start may begin the daily check for a newer release, and prints one line from the last recorded check.
  - It applies only when the hook program runs from an installed release: its own path is `<install root>/current/bin`, `previous/bin` or `older/bin` and `<install root>/current/share/legion/release.json` names a release. A hook run from a checkout or a copied plugin does none of this.
  - The hook reads no network and waits for nothing. When `update.check` is on (C08 15R-1) and the recorded check `<install root>/update-check.json` is missing or more than 24 hours old, the hook claims the check by creating `<install root>/update-check.started` (created only if absent, first line the start time) and starts `<install root>/current/bin/legion update --check --background --root <install root>` as a separate program: no standard input or output, its own session on macOS and Linux, its own process group and no window on Windows. The hook does not wait for it and does not read its result. A marker less than 24 hours old means a check was already begun, so at most one is started in 24 hours whether it succeeded or not; a check that fails adds a `failed:` line to the marker.
  - The context gains at most one line, after the hook identity line, read from the recorded check and the installed release: a newer release is available and the user runs `legion update --confirm`; or a release was installed automatically in the last 24 hours; or the automatic update failed and the installed release stays. When the recorded release is the installed one, or is older and no pin is set, there is no line. The line is one line, starts `legion update:` and names nothing C04-R19 forbids.
  - The hook itself never downloads or installs anything. With `update.auto_apply` on, the separate program it started may install the release (C10 15R-12); that is the user's setting, off by default, and a repository cannot turn it on.
  - `LEGION_UPDATE_CHECK=0` and `update.check` `false` stop the hook from starting anything. The line from an earlier recorded check is still printed.
  - Proven by `internal/hooks/live_update_test.go` (one start in a day, the line once in the session-start context, nothing with the check off or outside an install), `internal/updatecheck/updatecheck_test.go` (the claim, the line, a program started and not waited for) and `scripts/ci/background_check.sh`, which job `go` runs on Linux and job `systems` on macOS and Windows with the built `legion hook` and `legion` and a release site on the loopback address: the hook's session start returns, the check it began records the published release, the next session start prints the line once, a third starts no second check, and `LEGION_UPDATE_CHECK=0` starts none.
  - Not proven: that the separate program outlives a harness that ends its hook's whole process tree. Claude Code on Windows and Codex were not observed doing so, and were not observed not doing so; the journey starts the hook from a shell. Where a harness does end it, the marker holds the next start back for 24 hours and `legion update --check` by hand still works.
- 15R-5 (E14-55, P12; amends the `no-runtime` case of 15P-2 and, for that case only, 14D-6). A plugin with no Legion installed prints the one install line at session start and does nothing else.
  - The case is unchanged: the plugin carries a release identity (`legion-release.json`), `LEGION_HOME` is not set, and no install record is found beside the plugin or at the system's install root.
  - On `session_start` the launcher writes one line to standard output and exits `0`: the plugin is loaded, Legion itself is not installed on this machine, so no Legion hook checks anything in this session, and the command the user runs to install it. On macOS and Linux that command is `curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh`; on Windows (`legion-hook.cmd`, or `legion hook` where `OS` is `Windows_NT`) it is the two PowerShell commands of `packaging/README.md` for `install.ps1`.
  - On every other event it writes nothing and exits `0`. In this case it writes no line to standard error and no line to `~/.legion/hook-errors.log`, which 14D-6 required of the other cases and still does. It starts no program, reads no network and never downloads anything; no dispatcher is run (the Python dispatcher was retired on 18 December 2026).
  - The other reasons of 15P-2 (`no-native-hook`, `native-hook-will-not-start`, `no-install-at-LEGION_HOME`) are unchanged: they mean an install is damaged, and they keep the warning of 14D-6. `no-python` was retired on 18 December 2026: the launcher has no Python path.
  - Proven by `cmd/lg-hook/install_journey_test.go` (one line, the installer for the system, silence on another event, nothing written to the home directory) and by `scripts/ci/plugin_door.sh` with Claude Code 2.1.347 (C10 15R-13); `legion-hook.cmd` by a step of job `systems` on Windows.
  - Not proven: the address in the line. No release is published, so the installer it names does not exist yet (C10 15P-16).
- 15R-6 (amends 15R-4; C10 15R-15). What the check a session start begins may read, and how it is claimed.
  - The program the hook starts is given the hook's environment without `GITHUB_TOKEN`, `LEGION_RELEASE_BASE`, `LEGION_RELEASE_API`, `LEGION_RELEASE` and `LEGION_VERSION`, and with `--background` it would ignore them if they were there. A session's environment, which a repository's harness settings can fill, therefore cannot choose where the check reads, which release it reads, or have a token sent. `LEGION_UPDATE_CHECK` still only turns the check off.
  - The claim of 15R-4 is made under `<install root>/update-check.lock`, held for the moment of the claim under an operating-system lock and removed after. Two session starts that find the same stale marker begin one check; before this, both could.
  - The line after a failed automatic update names `legion setup status` for the reason and no longer prints the failure text. The versions the line prints are read only when they are plain versions (C10 15R-15), so the context never carries text a release site chose.
  - Proven by `internal/updatecheck/updatecheck_test.go` (`TestSessionsThatStartTogetherBeginOneCheck`, which fails without the lock; `TestOnlyPlainVersionsAndRevisionsAreRead`) and `scripts/ci/background_check.sh` (C10 15R-15).

## Amendment of 19 December 2026: the mandatory ladder is retired

Adrian retired the mandatory verification ladder on 19 December 2026, on the record below. Proof of a criterion stays available through `legion verify`; it is no longer needed to edit, to push or to end a turn. Items are added here, dated and numbered; where one differs from an item above, this one holds.

Evidence. Read-only counts over the repository stores of 15 repositories on the owner's Mac, each store rebuilt on or after 16 December: no edit was refused for plan order; 2 of 16 tasks carry criteria and their 8 proof rows are all `not-run`; rungs R0, R1 and R2 have 31 records each, all `not-run`; R3 has 9 passes, 22 `not-run` and no `fail`; the stop was reopened as unverified 90 times; a push was refused with `push_policy` 26 times; the three asks fired 31 times. No rung has a recorded `fail`. Seven commits between 4 and 18 December repaired the ladder's own rules (#160, #179, `2ac963ff`, #196, #200, #202, #204). The sample is one machine and about three days.

- 19D-1 (push). One decision, in `internal/delivery`. When a push sends commits that no remote already has, the tip commit of each pushed ref needs a stored passing result of the gate (`gate stored <repo> --commit <sha> --to build`: preflight `pass`, tests `pass` or `not-required`, no step unstored). With `push.qualification` `ci` the stored preflight is enough (`--to preflight`). A deleted ref, a ref under `refs/heads/backup/`, a tip already on a remote and new commits that change only `verify.ignore` paths need nothing; the paths of a merge are read against each of its parents. The commits below the tip are not asked about one by one: the gate keys its result on the tree, and the tip's tree is what leaves. A call to git or the gate that does not answer in 20 seconds counts as no answer (19D-2). Depth and rungs are not read. Legion keeps no result of its own; a refusal, or a push that could not be checked, writes one `events` row of kind `delivery`.
- 19D-2 (push, when the gate cannot answer). The gate missing from PATH, an exit that carries no stored result, or output that is not the gate's JSON lets the push go and prints why it was not checked. For those cases this replaces the fail-closed rule B02. A stored failure and a missing stored result refuse, and the message names the gate command that produces the result. The owner pushes past the check from a terminal with `git push --no-verify`.
- 19D-3 (git hooks; amends the git-hooks shape). The pre-push hook hands the ref lines git writes to `legion guard push-check`. Before this it called `legion verify --status --for push` with empty input, so the check judged the checkout's HEAD and never the pushed refs. The pre-commit hook calls `legion guard commit-check`, which scans `git diff --cached` for secrets; before this no git hook scanned staged content. `legion verify --status --for push` and `--for commit` run the same two decisions, so a hook written by an earlier release keeps working until `legion install git --repair` rewrites it. When `legion guard` is missing the push goes with a logged warning.
- 19D-4 (shell gate, push). The shell rule runs the decision of 19D-1 only in a checkout whose own pre-push hook is not Legion's; where it is, git's hook decides with the real refs. The rule for delivery commands (`gh pr merge`, `gh pr ready`, `gh release create`, package publishing) is removed: it judged the local checkout, not what is merged or published.
- 19D-5 (shell gate, asks). The asks before discarding uncommitted work, rewriting pushed history and deleting an unpushed branch are removed (codes `destroys_uncommitted`, `rewrites_pushed`, `deletes_unpushed_branch`). The host's own permission settings decide those (owner, 3 November 2026, commit `0cb1ff1b`). A repository's own `gate.rules` may still ask. The denials stay: catastrophic commands, hook bypass, hidden execution, symbolic links, protected files, a force push to a protected branch, a secret in a commit, staged scope, and raw builds where Legion owns admission.
- 19D-6 (stop; replaces 14D-5 and the `verification` reason of 15D-12). The stop no longer reopens a turn because a tree is unverified, a rung has not passed, a criterion is unproven or the store is missing. A task that carries criteria gets one note naming the unproven ones (`Unproven criteria: … (lifecycle: …)`), which reopens nothing. The honest-report pattern is removed with the reason it excused. The reopen of C04-R17 stays, once per human turn, for kind `integrity`: weakened tests, a change outside the freeze, changed quality gates and added suppressions.
- 19D-7 (stop, notes). Findings of kind `cleanup`, `drift`, `complexity` and `designer`, and a change out of plan order (15D-11), are recorded as a `stop_note` event and reopen nothing. They are not in `user_message`: a host shows that to the person and never to the agent. Only a supervision note is. The check that reopened a turn when a reply named a skill it had not called is removed: it matched the wording of the reply.
- 19D-8 (edit guard; replaces the refusal of 15D-10). An edit to a file that only waiting slices cover is allowed and gets one context line with the text 15D-10 gives. `plan_order` is no longer a denial code.
- 19D-9 (secret scan before a commit command). The scan reads the checkout the commit acts on, after a leading `cd` or with `git -C`. It treats `commit -a`, `--include`, `--only` and named paths as taking working-tree content, whatever precedes the subcommand. It widens to the tree on any directory change it cannot follow, reads forced adds of ignored files, and lists untracked files by exact name.
- 19D-10. Proven by `internal/delivery/delivery_test.go`, `internal/lgtask/delivery_test.go`, `internal/hooks/gate_ladder_test.go`, `internal/hooks/live_stop_checks_test.go`, `internal/hooks/gate_rules_test.go` (`TestGateNeverAsksForGitOperations`, `TestGateSecretScanCoversOnlyWhatTheCommitAdds`, `TestSecretScanReadsTheCheckoutTheCommitActsOn`), `internal/install/install_test.go` and the journeys in `cmd/lg-hook`.
- 19D-11. Not covered, on record. Nothing here has run on Windows or from an installed release. A merge on the host is not checked by anything local. `legion verify`, depth, rungs and the lifecycle remain as an optional tool; no code of theirs is deleted here. Antigravity shows none of the notes of 19D-6 to 19D-8: its renderer drops stop notes and pre-tool context (#183). A pre-push hook written by an earlier release keeps its marker, so the shell rule leaves the push to it, and it judges HEAD and not the pushed refs until `legion install git --repair` rewrites it.- 19D-12. Superseded text, left in place above and no longer in force: in the git-hooks shape, item 2's `legion verify --status` calls, the fail-closed paragraph (B02) and the closing paragraph on `--for commit` and `--for push`; C04-R18 and 14D-5 for the `verification` reason; 15D-10's refusal and 15D-11's reopen; 15D-12. In C05, the push column of the depth table, C05-R06 for `push.policy`, and the `--for push` row. In `ARCHITECTURE.md`, the push column of "Evidence required for completion and push" and the stop arbiter's reopen for an unverified tree. The settings `push.policy`, `stop_verify.require_full` and `stop_verify.require_commands` are still accepted and no longer read. A supervised stop no longer reopens when its state cannot be read.
- 19D-13 (corrects lists in place; supersedes the passages named). `named_skill` is no longer a stop module, optional module or prompt handler: its stop check had no effect, and its prompt recording (`skill_named`) had no reader, so both went with the module. The `ports.named_skill` toggle (C08) now enables nothing. Corrected in place: the module enumeration at line 25, the optional and prompt lists at 136 and 146, the stop list at 151 and the filter note at 428. Superseded, left in place: the `named_skill` kind at line 131 (no module produces it); item 3a's managed excuse at line 237; item 4's honest-report pattern at line 238; and C04-R18 at line 520. The arbiter has neither excuse: each reason with `reopen` true counts, one reopen per turn (19D-6). C05-R18 is superseded by C05 19E-5.

## Amendment of 19 December 2026: Codex hooks on Windows

Review of `main` found that every hook of `core/hooks/codex.json` was registered as `sh "$PLUGIN_ROOT/core/hooks/legion-hook" codex <event>`, and that 15P-10 rewrote only Claude Code's hook file. Native Windows has no `sh`, so no Legion hook ran in Codex there.

- 19W-1 (amends 15P-10, which covered Claude Code only; changes the Codex row of the command strings above). Each command hook of `core/hooks/codex.json` also carries `commandWindows`, the Windows-only override Codex documents (https://learn.chatgpt.com/docs/hooks: "`commandWindows` is an optional Windows-only command override"; https://learn.chatgpt.com/docs/config-file/config-reference, key `hooks.<Event>[].hooks[].commandWindows`). Its value is `cmd /d /s /c ""%PLUGIN_ROOT%\core\hooks\legion-hook.cmd" codex <event>"`, with the same event as `command`. `command` is unchanged, so macOS and Linux start what they started before. The launcher is `legion-hook.cmd` of 15P-1, which finds and starts `lg-hook.exe`. The entry needs no `sh`, no Unix tool and no interpreter. The path is quoted because the Codex plugin cache sits under the user folder, which may hold a space (`C:\Users\Jane Doe`); `/s` makes `cmd.exe` strip exactly the outer pair of quotes and keep the inner pair, and `cmd.exe` expands `%PLUGIN_ROOT%` itself.
- 19W-2. The assembler refuses a Windows tree whose Codex hooks could need a Unix shell. After the Claude rewrite of 15P-10 it reads the hook file the Codex manifest names. Every command hook must have a `commandWindows` in the quoted form of 19W-1 that runs a `.cmd` file under `%PLUGIN_ROOT%` and names a file the assembled plugin contains; the unquoted form is refused. A hook file with no command hook is refused too. Proven by `TestAWindowsTreeStartsCodexHooksThroughCmd`, `TestAWindowsTreeRefusesCodexHooksThatNeedAUnixShell` and `TestAUnixTreeKeepsItsCodexHooksAsWritten` in `internal/xtask/assemble_test.go`.
- 19W-3. Codex is installed as a plugin (`legion setup install --client codex`, then kept current by `legion update`), not by `legion install codex`, which is superseded and exits `2`. `legion install doctor` reports what is true. It gives the Codex plugin state from `config.toml` and the cached copy under `~/.codex/plugins/cache/legion/legion`, never `~/.codex/hooks.json`. The cached copy is stale when its `core/hooks/codex.json` differs from the payload's. One line, `codex hooks: <n> hooks on <os> start <launcher>`, names the launcher the definition for this operating system starts. It fails when that launcher is missing from the plugin or, on Windows, when a hook still starts `sh` or leaves `PLUGIN_ROOT` unquoted. Proven by `TestDoctor` in `internal/install/install_test.go` and `TestProbeCodexStates` in `plugininstall_test.go` of RightKit's `plugin-install`.
- 19W-4. Not verified, on record. Codex starting the entry on a Windows machine has not been observed; the repository was checked on macOS only. Two properties rest on Codex's documentation and on `cmd.exe` behaviour: that Codex sets `PLUGIN_ROOT` in the hook's environment on Windows, and that Codex hands the string to `cmd.exe` without re-escaping its quotes. The quoted form is correct for `cmd.exe`'s own parsing of `/s`; how Codex quotes the string for its shell was not observed. Observed on Windows: the `commandWindows` string fails when the host runs it through PowerShell and the plugin path contains a space, because PowerShell splits the path at the space. No form was found by reasoning that cmd.exe and PowerShell both parse the same way (a `call` form splits the same way), so the string is correct only where Codex runs it through cmd.exe; a PowerShell host needs a plugin path without a space.
- 19W-5. Antigravity on Windows. The root `hooks.json` starts `if [ -f ... ]; then exec sh ./core/hooks/legion-hook agy <event>; else ...; fi`, which needs a Unix shell. When the assembler builds a Windows tree it rewrites each such command to `cmd /d /c core\hooks\legion-hook.cmd agy <event>`, relying on Antigravity starting hooks with the plugin folder as the working folder (the `if` test of the source relies on the same). The fallback to `$HOME/.gemini/config/plugins/legion` is dropped on Windows. It then refuses a tree where any command hook is not that form or where `core\hooks\legion-hook.cmd` is absent. Not verified: Antigravity starting the entry on Windows.
- 1.0.10-R1. The launchers are named for the one program: the launchers `lg-hook` and `lg-hook.cmd` in `core/hooks/` are now `legion-hook` and `legion-hook.cmd` there. Every command string above that names a launcher names the new file. The launcher's choice between `bin/legion hook` and an earlier release's own `bin/lg-hook`, by release identity (15P-1), is unchanged. The release ships no `lg-hook` launcher beside the new one. A host registered by 1.0.8 or 1.0.9 points at the old launcher `lg-hook` in the plugin's `core/hooks/`. `legion update` replaces the plugin copy each host holds (Claude Code and Muse through the plugin store, Codex through `codex plugin add`, Antigravity through `agy plugin uninstall` and `install`), and each reads its hook commands from the new copy's own files. Legion writes no absolute launcher path into a host configuration file. A Codex user trusts the changed hooks again in `/hooks`.

## Amendment of 21 December 2026: `legion update` has no side door
- 21U-1 (amends 15P-20 of C10 as far as it reached the hooks; owner's ruling of 21 December 2026). `legion update` installs only a published release, so the shell rule that held `legion update --from` and `legion update --confirm` to the owner now holds `legion update --rollback` alone: `--from` and `--confirm` no longer exist as options. A plain `legion update` is treated exactly as the rule set treated it before: it is not an owner-only command and no refusal or bypass is added for it. The session-start line names `legion update` (not `legion update --confirm`) as the command the user runs.
  - On Windows `legion update` hands off to a helper copy of the running program outside the installation, which downloads and installs the release (C10, 15R-39). No hook, installer or journey starts an install from a folder.
  - Adrian, 21 December 2026: "nah, remove ther side door, it was invented by a fucking agent and i dind't pay attention. wtf are these retarded fucking bypasses for?" "and why update confirm, just legion update should work" "don't worry, we will install it fresh on both machines, do what i ask. no exceptions" "we must never install from the workspace, i worked really hard on the separation between installed app and workspace".

## Amendment of 22 December 2026: an open Claude session takes an update on reload
- 22R-1 (by the owner's request of 22 December 2026; amends 15P-12, the last item of 15P-13 and E14-54). An open session moves to the installed release at its next prompt, in every harness and with no command. Every harness starts Legion's program for each event, so nothing has to be reloaded for the hooks to change.
  - `prompt` and every `session_start`, a resume included, run the installed release. That prompt records a new `hook_identity` row and carries one line naming both releases and the rules of the new one, because no session start follows.
  - The rest of a turn that began before the update stays on the release it began with, as 15P-12 says.
  - Skills, agents and hook registrations are read by the harness itself. In Claude Code `/reload-plugins` loads new ones into an open session; other harnesses load them in the next session.
  - Codex keeps its plugin copy in a folder named by the version and deletes the others on an install. Registration puts the launcher back in the folders of the five newest earlier releases, so an open Codex session still finds its hook program. None above the installed release is made, because Codex loads the highest; after a rollback an open Codex session needs a restart.
  - Setup empties, in place, the entries of `~/.codex/hooks.json` that start `<current>/core/hooks/`, where no release keeps a program. The empty group stays, because Codex keys its approvals by position; measured with `hooks/list`.
  - `xtask qualify-machine` upgrades the real build under an open Claude Code session and reads the move back.
  - The identity is kept per repository. A session that changes repository in the middle of a turn that began after the update can run the older release there until its next prompt.
- 22R-2. Grok Build (`grok`) reads Legion's skills through Claude Code's plugin folder and does not load its hooks. Setup writes `~/.grok/hooks/legion.json`, a file Legion owns whole. Grok sends camelCase keys and reads an answer for `pre_tool` only: `{"decision":"deny","reason":…}`. `ask` and `halt` are therefore given as `deny`, and no context, rules or output replacement reaches the model.
- 22R-4. CodeRight runs a command hook with no input and gives the event in `CODERIGHT_HOOK_*` (`EVENT`, `SESSION`, `TOOL`, `ARGS_JSON`, `PROMPT`, `CONSECUTIVE_BLOCKS`). With `CODERIGHT_HOOK_EVENT` set and empty input, `legion hook coderight <event>` builds the event from them and answers with `decision` (`deny` or `ask` only; an `allow` would answer CodeRight's own approval), `reason`, `additionalContext`, `updatedOutput`, or `continue: false` with `stopReason`. Setup writes one marked block of `[[hooks.<Event>]]` tables into the user's `config.toml`, checks the result with a TOML parser and keeps a backup. CodeRight drops the marks when it saves a setting; the hooks are then found by their command. Only `shell` and `powershell` get a `pre_tool`, because CodeRight refuses a call whose arguments do not fit in the variable; edits are not checked. `PostToolUse` brings neither arguments nor result and is not registered. CodeRight reads the block when a session is made, so the first registration reaches new sessions.
- 22R-3. An update refreshes every Claude Code profile it finds under the home folder (a folder with `sessions` or `projects` and a `.claude.json` in it or, for a `.claude` folder, beside it), and the recorded ones. A profile Legion was uninstalled from is not added again until `legion setup install` runs there.
- 22R-5. The loop guard also counts one failure per task across sessions, in `failures` (C14), keyed by the active task or else the branch. The Go port had dropped the writer; the readers and `loops.task_nudge_n`, `loops.task_halt_n` and `loops.task_ttl_h` (C08) remained.
  - A failure is a shell command that failed with at least one line that names an error or a compiler diagnostic, numbers and temporary paths masked; Rust error codes and files, linker lines and the names of failing tests (Go, cargo, pytest, Vitest, Jest) are kept. Not counted: a refused, interrupted, read-only, expected, pending or infrastructure call, one that shows only an exit code or a build tool's summary, and the same failure again in one batch.
  - How a call ended comes from the harness's exit code or error flag, or from an `Exit code: N` or `Process exited with code N` line. A `PostToolBatch` call of Claude Code without `Exit code N` passed (15D-2), unless its text says it timed out, went to the background or was not run. Where the harness does not say, the call counts neither as a failure nor as a pass; so does a call reported as passed whose output only suggests a failure.
  - A pipe or `; true` reports a pass for a failed build. Such a call is a failure when it runs a build or test tool and its output holds what only a failed one prints: a Rust error with its code, a linker line, a failing test by name, a TypeScript error, a Go package's compile errors, or a failed `gate` step, whose errors are read from the log the gate names. Showing a log again, or `gate status`, does not count. A build started through `ssh`, `win` or `python -m` counts only when its exit code is reported.
  - Not seen: a command run in the background, whose result comes in another call, and Antigravity, which gives its command under another key and shows no `post_tool` answer.
  - From two sessions on, `task_nudge_n` occurrences give the facts once per turn, and `task_halt_n` halt the run, each time it recurs. Subagents count as their parent session. Claude Code documents that a `stopReason` stays in the conversation for the model; what other harnesses do with it is not verified.
  - A failure is forgotten when a command that hit it passes, `task_ttl_h` hours after it was last seen, or on `legion guard reset-failures`.

## Amendment of 22 December 2026: the owner's decisions on hooks, restated

Adrian's decisions L6 to L10 (`orthic/OWNER-DECISIONS.md`) hold over every item above. Status: **built in the 1.0.19 candidate, not yet released**. Items above that describe a shell denial, a run halt, an automatic ladder or a lifecycle that decides a stop are history. 1.0.18 still does what 22D-1 to 22D-4 remove; `docs/HOOKS-DECISION-AUDIT-2026-12-22.md` lists where. Until the release is installed, a refusal by an installed hook is still obeyed, never routed around.

- 22D-1 (shell commands; L6). `bash_gate` and `run_halt` decide no shell command. The denials 19D-5 kept are removed: catastrophic commands, hidden execution, symbolic links, a force push to a protected branch, a secret in a commit, staged scope, raw builds, and a run refused after a failure. The sentence "The denials stay" in 19D-5 came from an agent, drawing on two outside reviews he had pasted; no message of his was found that says it. This list is the agent's reading of L6. A repository's `gate.rules` are not carried by Legion either: such a rule goes in the host's settings. Secrets and pushes stay checked by git's own hooks (19D-3). One shell protection stays, as L9: a command that writes Legion's own state or policy, loosens its policy or skips its git hooks. The policy includes the frozen-path records at the repository root (`frozen-paths.json`, `frozen-authorisations.json`, `frozen-paths.lock`). The protection reads commands the shell itself runs: plain, redirected, wrapped, substituted, given to a shell with `-c`, a document, a here-string or a pipe, and run by `find`, `ssh`, `su` or `eval`. A name in data (a message, JSON, a web address, a document written to a file) decides nothing. A path the shell computes (a variable, a pattern) is not worked out. A program in another language is not read in any form, and a file it writes is not seen: this guards against a mistaken command, not against a program.
- 22D-2 (no automatic ladder; L7). No hook works out depth, required rungs or a working-tree fingerprint, creates an implicit task, moves a lifecycle state or checks criteria. `legion verify` and `legion task` do so when someone runs them.
- 22D-3 (stop; L8). The stop reopens once, for a concrete integrity finding in files the turn changed: a weakened test, a change outside the freeze or the session's lane (`legion guard lane`, `LEGION_LANE_SCOPE`, or the task scope of a `LEGION_WORKER`), a changed quality gate or expected output, or an added suppression. A session without a lane has no lane finding, and what a merge brought in is not one. It reads only what that needs.
- 22D-4 (what stays; L9). Cognition, Squeeze, orders, handoffs, skill routing, the edit guard for Legion's state, frozen files, weakened tests and worker scope, and the git hooks. A routing hint is not repeated when nothing changed.
- 22D-5 (guard against a return). The change that builds this adds a test that fails when a hook returns deny or ask for a shell command outside the exceptions in 22D-1 and OD-20.
- 22D-6 (consequences; an agent's reading, listed for his review). `run_halt` is gone as a module. A hook that fails, is cancelled or runs out of time refuses only an edit to a protected file, by the edit guard's own path rules, and an edit whose path it cannot read. An ordinary edit goes on, with a line that its checks did not run. A request that was cut off before it could be read is let through with a line that nothing was checked. Grok shows nothing with an allow, so there the line is only in the hook's own log. An unpassed supervised dispatch and an install without a read-back are notes. The edit guard no longer raises a task's depth. `legion verify` itself reopens a failed or blocked task, since no hook does. `gate.rules`, `gate.protected_branches`, `gate.raw_build_owner` and `run_halt.*` still load and have no effect; `legion doctor` names the file that sets one, and does the same for every other setting that nothing reads (C08, amendment of 22 December 2026). The loop guard's stop after repeated failures stays: it refuses no command.

## Amendment of 24 December 2026: the stop nudge

Adrian's decision L11 (`orthic/OWNER-DECISIONS.md`) amends L8, and 22D-3 above, for the nudge only. The rules themselves are an agent's reading.

- 24D-1. After the stop modules and before arbitration, a turn that did work may be reopened with a fixed text that asks the model to finish it. All of these must hold: the turn ran a command or edited a file; the last two paragraphs of the final message, without code and quoted text, ask for leave (by a set phrase, or by a closing question that starts with an action, as in "Run the tests now, or leave it?"), admit in the first person a check that was skipped, or give a caveat (a receipt such as "not run" or "not verified" is none of these); an admission or a caveat counts only when an edit call of the turn touched a file that is not documentation, and a caveat that declares the limit deliberate or out of scope never counts; the user's message did not say to stop, wait or only answer, and was not a question or a request for a report in a turn that edited nothing; the ending names no blocker, no step only the user can take and no work still pending; a request for leave never counts when the last three paragraphs, quoted and code text included, name deletion, publishing, release, deployment, dropping, pushing, merging, resetting, discarding, reverting, installing, overwriting, sending, spending, signing in, credentials, administrator rights, production or turning a protection off, whatever the user said earlier; the host reports no running background task and no scheduled prompt (`background_tasks`, `session_crons`). Words of the final message cause a reopen only here.
- 24D-2. The first ending of a message the user typed may be nudged, and after it only a question with new work since the last nudge. A question put to the user again before they wrote is nudged whatever the model says of it; each question is recorded as a `stop_ask` event. The nudge does not use up the turn's one reopen for an integrity finding: the stop that follows a nudge may still reopen for one. Each nudge is recorded as a `stop_nudge` event.
- 24D-3. The nudge grants no permission and decides no tool call. `stop_nudge.enabled` turns it off. A host that records no tool calls gets no nudge.
- 24D-4. `legion-dev replay-stop-nudge [transcripts]` runs the same rules over the last 14 days of local transcripts, and sends nothing.
