# C05: Evidence and lifecycle

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §9; `IMPLEMENTATION-PLAN.md` §3 (C05) and §4 (L03); the final plan (changes 2 to 6, 7, 8 and the CI line of section 4); tightloop 1.2.0, read only (`lib/evidence.py`, `bin/tl-verify`, `bin/tl-task`); `rustright/crates/rustright-cli/src/verify.rs` and `docs/contracts/attested-runs.md` §6 (`verify-receipt`); `rustright-broker/src/job_service/attestation.rs:3-5`; `rustright/docs/BROKER-CONTRACT.md` (the Class A verdict and `rustright-result`). C04 owns the hooks, C08 the config keys, C14 the tables.

Lines marked "(defined here)" are not in a source. Lines marked "not verified" are open (see the end).

## Shape: rungs

| Rung | Proves | Managed repository (`ladder.mode` `managed`) | Local repository (`ladder.mode` `local`) |
| --- | --- | --- | --- |
| R0 | Deterministic checks that compile nothing | The gate's Class A verdict from `rightkit-host-gate --to check`, read by Legion. Legion runs no scanner of its own and starts no gate. `--to check` is never a run submission (C04-R27), so it can always be run, including after a failed run | `verify.commands` with `rung` 0 (diff hygiene, secrets, format check, linters, config validation) |
| R1 | Fast diagnostics on affected files | `seam.diagnostics`; an unavailable provider is `not-run (unavailable)`, which is not applicable, not a missing requirement | the same |
| R2 | Focused tests on affected scope | A broker receipt for the affected tests | `verify.commands` with `rung` 2 |
| R3 | Full integration or release verification | The full gate run through the broker, read as a receipt; or, for a push, a CI qualification run verified for the pushed tree | `verify.commands` with `rung` 3 |

Rules of the ladder:

- Anything that compiles goes through the broker at any rung (`ARCHITECTURE.md` §9). In a managed repository `legion verify` starts no compiling command (below).
- A rung that cannot run is `not-run`, never a pass.
- An R1 whose reason is `unavailable` (the default manifest provider has nothing for the diff) is not applicable at every depth: it is not required, it never blocks `verified`, and the status does not list it (defined here).
- Status names the highest rung proven. Its text is `verified@R<n>`, then `, R<m> R<k> not run` listing each required rung with no result, for example `verified@R0, R3 not run`. A rung that is not applicable is not listed. When no rung has passed (`highest_rung` `-1`) the status is `unverified`, then `, R<m> R<k> not run` for each required rung, for example `unverified, R0 R3 not run` (defined here).
- R0 in a managed repository is the verdict of `rightkit.class-a-verdict/1` (`{schema, commit, tree, repoKey, workspace, status, scans:[{id, status}]}`): it passes when `status` is `pass`, every `scans[].status` is `pass`, `commit` is `HEAD` and the working tree has no change outside `verify.ignore`. A dirty tree has no verdict: R0 is `not-run`, reason `dirty-tree` (defined here; the gate's `check --worktree` mode is retired). The file is `ladder.R0.verdict_file` (C08).
- For a commit (`--for commit`) a managed repository requires the secret scan and the staged-scope check, and not R0, because no verdict can exist for a commit that has not been made (defined here).

## Shape: required evidence

| Depth (C07) | Completion requires | Push requires, `push.policy` `by_depth` |
| --- | --- | --- |
| L0 docs or non-code | R0 on changed files | the same |
| L1 localized code | R0, and R1 (when applicable) and R2 on affected scope, where each has a provider | the same |
| L2 substantial | R0 to R3 | R3 on the pushed tree |
| L3 critical | R0 to R3, and an Oracle deep completion validation for the tree | R3 on the pushed tree, issuer verified |

`push.policy` is `by_depth` or `r3`. `r3` requires R3 on the pushed tree for every push. The table above is for `push.qualification` `local`; `ci` is below. A repository may tighten the policy and never loosen it below `by_depth`: tightening is `legion guard config set push.policy r3` run by the owner, and needs no signature; loosening it needs one (C08). The agent cannot edit the config (C04). Push depth is the highest depth among the commits being pushed. An Oracle validation is an `events` row of kind `oracle_validation` with `data.tree` and `data.verdict` equal to `pass` (defined here; the Oracle skill's writer is not verified).

`push.qualification` (C08; defined here; changes the plan's "CI counts as R3 for a push") is `local` (default) or `ci`:

- `local`: an L2 or L3 push needs R3 verified locally (a broker receipt) on the pushed tree before the push, as the table says.
- `ci`, for public CI-qualified repositories, where a CI qualification run cannot exist before the push: the push needs R0 on the pushed commit and the commit's tree identity (the tree being pushed equals the tree the R0 verdict names). R3 is the CI qualification run for the pushed tree (`ladder.R3.ci_cmd`, C08), verified, and it is required before delivery. Until it is verified the lifecycle is `awaiting-run`.

Enforcement: the `pre-push` git hook and the `git push` rule of `bash_gate` check the push requirement (R0 and tree identity under `ci`; R3 under `local`). Delivery commands (`gh pr merge`, `gh release create`, the publish commands, an install; the set `DELIVERY` of C04) are refused when R3 is not verified for the pushed tree, under both modes. A repository on L0 or L1 has no R3 requirement in either mode.

Adrian must confirm `push.qualification`; see Not verified.

## Shape: evidence record

One record per `legion verify` evaluation (`evidence` and `rungs` tables, C14).

| Field | Type | Rule |
| --- | --- | --- |
| `id` | integer | Required. |
| `task_id` | string | Required. |
| `revision` | string | Required. `HEAD` sha. |
| `tree` | string | Required. The working-tree id (`worktree_tree`, C13). |
| `criteria_digest` | string | Required. sha256 hex of the canonical JSON of the task's criteria `[{id, text, cmd}]` sorted by `id`. |
| `policy_digest` | string | Required. sha256 hex of the UTF-8 bytes of the canonical JSON (sorted keys at every level, separators `,` and `:` with no spaces, `ensure_ascii` false) of this object, read from the merged config (C08), a missing key being `null` (defined here): `{"depth.critical_paths": <depth.critical_paths>, "gate.rules": <gate.rules>, "ladder": <ladder, the whole object>, "push": <push, the whole object, so push.policy and push.qualification are inside it>, "receipt": <receipt without its `pins` key>, "verify.commands": <verify.commands>}`. No other key is an input. |
| `env_digest` | string | Required. The `env_digest` of C04's dedupe key. |
| `rungs` | object | Required. Keys `R0` to `R3`; each value below. A rung not evaluated has `result` `not-run`. |
| `ts` | integer | Required. Unix seconds. |
| `freshness_s` | integer | Required. `ladder.freshness_s`. |
| `issuer` | enum | Required. Issuer of the highest proven rung: `legion`, `gate`, `broker`, `ci`, `self`. |
| `issuer_verified` | boolean | Required. True only when the issuer's own verifier confirmed it. |
| `artifact_hash` | string or null | Required. sha256 of a build artifact when a build produced one. |
| `highest_rung` | integer | Required. `-1` when none. |
| `status` | string | Required. The status text above. |
| `invalidated_at` | integer or null | Required. Set when a bound input changed. |

Rung object: `result` (`pass`, `fail`, `blocked`, `not-run`, `pending`), `reason` (string or null, for example `unavailable`, `dirty-tree`, `no-receipt`, `unbound`, `receipt-unverified`, `managed-no-compile`), `source` (`command`, `verdict`, `receipt`, `ci`, `seam`), `issuer`, `issuer_verified`, `receipt_path` (string or null), `job_id` (string or null), `started_at`, `ended_at` (integers or null).

Issuers: `legion` for a command `legion verify` ran itself in a local repository; `gate` for a Class A verdict; `broker` for a signed receipt; `ci` for a CI qualification run; `self` for anything the verifier could not confirm.

A record is valid while `now <= ts + freshness_s` and `revision`, `tree`, `criteria_digest`, `policy_digest` and `env_digest` equal the current values. An edit that touches an affected path (below) invalidates the rungs that covered it and moves the task to `active`.

A relevant edit is an edit to a path in `seam.affected(...)["inputs"]` for the rung, or, when the seam is unavailable, to any path not matched by `verify.ignore`. An edit to `*.md` or `docs/**` (the ignore defaults) does not invalidate.

Example:

```json
{"id":41,"task_id":"20261204-1030-fix-parser","revision":"9f2c1a07b3","tree":"4be1d0c9a2","criteria_digest":"c1f0…","policy_digest":"77ab…","env_digest":"0e92…","rungs":{"R0":{"result":"pass","reason":null,"source":"verdict","issuer":"gate","issuer_verified":true,"receipt_path":null,"job_id":null,"started_at":1764844700,"ended_at":1764844700},"R1":{"result":"not-run","reason":"unavailable","source":"seam","issuer":"self","issuer_verified":false,"receipt_path":null,"job_id":null,"started_at":null,"ended_at":null},"R2":{"result":"not-run","reason":"no-receipt","source":"receipt","issuer":"self","issuer_verified":false,"receipt_path":null,"job_id":null,"started_at":null,"ended_at":null},"R3":{"result":"pending","reason":"no-receipt","source":"receipt","issuer":"self","issuer_verified":false,"receipt_path":null,"job_id":null,"started_at":null,"ended_at":null}},"ts":1764844800,"freshness_s":86400,"issuer":"gate","issuer_verified":true,"artifact_hash":null,"highest_rung":0,"status":"verified@R0, R2 R3 not run","invalidated_at":null}
```

Illustrative. Hashes are shortened.

## Shape: asynchronous receipts

`legion verify` reads receipts. In a managed repository it starts no compiling command and no broker job, and it never waits.

Lookup by tree, in order:

1. `runs` rows (C14) whose `tree` equals the current tree and whose `receipt_path` is set, newest first.
2. Files matching `receipt.glob` (C08), when set, whose verified payload binds the current tree.

There is no test of a file's modification time, and no timeout on a queued build. A receipt written before the session verifies the same way as one written during it.

Verification calls `receipt.verify_cmd` (C08). The command it names is `rustright verify-receipt`:

```text
rustright verify-receipt --receipt <file|-> --public-key <hex> --key-id <hex> --host <name> --broker-digest <hex> --nonce <hex> --request-digest <hex> --job-id <id>
```

Source behavior: it is offline, reads the receipt (a bare receipt, or a `STATUS` reply holding it under `receipt`), never calls the broker, and takes every pin from its flags, never from the receipt. Exit `0` prints `{"ok":true,"payload":{...}}`. Exit `1` prints `{"ok":false,"code":"legacy|schema|malformed|alg|pin|key|signature|host|runtime|job|nonce|request","message":"..."}`; a usage error also exits `1`, with a message on stderr. It checks the schema, the algorithm, that the pinned key id is the sha256 of the pinned public key, the signature, the host, the broker digest, the job id, the nonce and the request digest. What the payload says is the caller's to judge.

Legion fills the flags: `--public-key`, `--key-id`, `--host`, `--broker-digest` from `receipt.pins` (C08); `--nonce`, `--request-digest`, `--job-id` from the `runs` row, or from the receipt's own `provenance.payload` (`nonce`, `requestDigest`, `jobId`) when the receipt was found by `receipt.glob` and has no row. In that second case those three checks confirm only that the receipt is consistent with itself; the signature, the key pin, the host and the broker digest are the checks that bind it to this host (defined here).

Judging the payload (defined here): R3 is `pass` only when the command exits `0` and `payload.result.status` is `SUCCEEDED`, `payload.result.exitCode` is `0`, `payload.descendants.status` is `tree-contained`, `payload.inputBoundary.status` is `intact` or `unrequested`, and the receipt binds the current tree: `payload.gate.tree` when the signed payload carries it, otherwise the `runs.tree` recorded when the run was observed. A receipt bound to the tree whose `result.status` is not `SUCCEEDED` is R3 `fail`.

| Situation | R3 result | `reason` | `issuer`, `issuer_verified` |
| --- | --- | --- | --- |
| Verified, judged ok, bound | `pass` | null | `broker`, true |
| Verified, bound, run failed | `fail` | `run-failed` | `broker`, true |
| Verified, tree not bound | `not-run` | `unbound` | `broker`, true |
| `verify_cmd` exits non-zero | `not-run` | `receipt-unverified` | `self`, false |
| No receipt, a `runs` row for the tree is `submitted` | `pending` | `no-receipt` | `self`, false |
| No receipt, no row | `not-run` | `no-receipt` | `self`, false |

A missing receipt is `not-run`. It is never `fail` and never `pass`. A receipt the broker cannot verify is recorded `self`, `issuer_verified` false, and never satisfies a push that requires issuer verification. The same table applies to R2 receipts.

CI as R3 under `push.qualification` `ci`: `ladder.R3.ci_cmd` (C08) prints one JSON line `{"ok":true,"tree":"<tree>","run":"<id>","verified":true}` and exits `0` when the CI qualification run for the pushed tree is verified. The rung's `source` is `ci` and `issuer` is `ci` (defined here). It is required before delivery, not before the push.

The limit, stated plainly: every build job can read the broker's signing key (`rustright-broker/src/job_service/attestation.rs:3-5`; the broker's own document calls it trusted local-key provenance, "not a boundary against a hostile job"). A verified receipt therefore stops accidents, not a determined agent. Hooks are not a sandbox either (`ARCHITECTURE.md` §8).

## Shape: lifecycle

States: `active`, `implemented`, `verifying`, `awaiting-run`, `verified`, `pending-acceptance`, `complete`, `failed`, `blocked`, `halted`. They are stored hyphenated (the architecture's diagram writes `pending_acceptance`).

| State | Meaning |
| --- | --- |
| `active` | Work in progress, or evidence invalidated |
| `implemented` | A turn changed files; verification not started |
| `verifying` | `legion verify` is evaluating (lasts one invocation) |
| `awaiting-run` | A broker run is submitted, or required, and not yet reported |
| `verified` | Every rung the depth requires passed with the required issuer |
| `pending-acceptance` | Verified; manual criteria remain |
| `complete` | Verified and no manual criteria, or all confirmed |
| `failed` | A required rung failed |
| `blocked` | A named blocker (`blocker` text required) |
| `halted` | The loop guard halted the run, or `run_halt` found a failed run without an accepted after-failure record |

A session may stop in `blocked`, `halted`, `pending-acceptance`, `awaiting-run`, `verified` and `complete`. Stopping is not completing.

Transitions (every other pair is refused):

| From | To | Trigger | Writer |
| --- | --- | --- | --- |
| none | `active` | `legion task new`; or the first stop that finds a changed tree with no active task, which creates the implicit task `branch:<branch>#<n>`, where `<n>` is one more than the number of earlier tasks with that prefix, so a closed task's key is never reused (defined here) | `legion task`, `stop_verify` |
| `active` | `implemented` | A turn ends with a diff against its start | `stop_verify` |
| `active`, `implemented` | `verifying` | `legion verify` starts | `legion verify` |
| `verifying` | `verified` | Every required rung is `pass` with the required issuer | `legion verify` |
| `verifying` | `awaiting-run` | A required broker rung is `pending` or `not-run` for `no-receipt`, and no required rung failed | `legion verify` |
| `verifying` | `failed` | A required rung is `fail` | `legion verify` |
| `verifying` | `active` | A required rung is `not-run` for a reason other than `no-receipt` (`dirty-tree`, `unavailable` where the rung is required, `unbound`, `receipt-unverified`, `managed-no-compile`) and no required rung failed (defined here) | `legion verify` |
| `active`, `implemented`, `verifying`, `awaiting-run`, `failed` | `blocked` | A named blocker | `legion task block` |
| `awaiting-run` | `verified` | `legion verify` reads a verified, bound, passing receipt and no other required rung is open | `legion verify` |
| `awaiting-run` | `failed` | A result or receipt bound to the tree reports failure | `legion verify`, `run_halt` |
| `implemented`, `verifying`, `awaiting-run`, `verified`, `pending-acceptance`, `halted`, `blocked` | `active` | A relevant edit | `stop_verify`, `post_tool` |
| `failed` | `active` | A relevant edit (repair) | `stop_verify`, `post_tool` |
| `active`, `implemented`, `verifying`, `awaiting-run`, `failed` | `halted` | The loop guard halts, or `run_halt` records a failed run with no accepted after-failure record | `loop_guard`, `run_halt` |
| `halted` | `active` | `run_halt` accepts an after-failure record for the halting run (`legion task after-failure` runs `run_halt`'s verifier in-process and the move is at once); or the owner resets failures (`guard.reset_failures`, signer, C08), which also releases a `run_halt` halt | `run_halt`, `legion guard` |
| `blocked` | `active` | A new human turn | `record_turn` |
| `verified` | `pending-acceptance` | Manual criteria are unconfirmed | `legion verify` |
| `verified` | `complete` | No manual criteria | `legion verify` |
| `pending-acceptance` | `complete` | The owner confirms every manual criterion | `legion task confirm` |

`complete` is terminal; the task closes with `legion task close`. `awaiting-run` is entered when a broker run is submitted or required and not yet reported, and left by a verified receipt (`verified`), a failed result (`failed`), a blocker (`blocked`), a halt (`halted`) or a relevant edit (`active`). No hook message tells the agent to run the gate; R3 is demanded only at the push boundary (C04, push policy).

An implicit task has no criteria, and its depth is `depth_from_diff`.

## Shape: after-failure, plan-failure and intent records

Stored in `run_records` (C14). `repo_key` is always, and only, the first 16 hex characters of the sha256 of the UTF-8 text of the normalized absolute path printed by `git rev-parse --git-common-dir` run in the repository (defined here). Normalized: made absolute, `/` separators, no trailing `/`, the drive letter lower-cased on `win32`, and the text case-folded before hashing on `win32` and `darwin`. The gate's verdict carries its own `repoKey`; neither the gate contract nor the broker contract states how it is derived, so Legion does not reuse it, and it is kept only in the evidence payload.

After-failure record, written by `legion task after-failure`:

| Field | Type | Rule |
| --- | --- | --- |
| `type` | literal | `after_failure`. |
| `repo_key`, `kind` | string | Required. The scope (C04). |
| `failure_run_id` | integer | Required. `runs.id` of the failed run. |
| `failed_commit` | string | Required. The commit the run failed on. |
| `issue` | string | Required. An issue reference matching `^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+$`. |
| `root_cause` | string | Required. 1 to 2000 characters. |
| `class` | enum | Required. `static` or `no-static-check`. |
| `static_check_id` | string | Required when `class` is `static`. The Class A scan id. |
| `no_static_class` | enum | Required when `class` is `no-static-check`: `JOB_GAP`, `STOP`, `CACHE_MISS`. |
| `receipts` | list of string | Required for `no-static-check`. Receipt paths. |
| `fix_commit` | string | Required for `no-static-check`. A sha in this repository, or `<repo>@<sha>` for a fix made in another repository (the gate, the broker). It is verified where it lives (C04). |
| `status` | enum | `open`, `accepted`, `rejected`. Set by Legion's own verification (C04). |

Plan-failure record (R3: a failure a static check could have caught is recorded against the plan, not only fixed). Written by `run_halt` when a static-class after-failure record is accepted: `type` `plan_failure`, `repo_key`, `kind`, `task_id`, `failure_run_id`, `failed_commit`, `static_check_id`, `recorded_by` (`run_halt`), `created_at`.

Reserved fields (defined here; Blueprint rev 2.1): `bp_signature_before` and `bp_signature_after`, optional strings, not read in 1.0.1.

Intent record (R1), written by `legion task intent`. It is for a run submission only. A Class A check (`rightkit-host-gate --to check`) is not a submission and needs no intent: `type` `intent`, `repo_key`, `kind`, `commit`, `purpose` (`compile`, `package`, `install`, `app-behaviour`, `cache`), `predictions` (object `acN` to `pass` or `fail`, optional). Consumed by one submission.

Example:

```json
{"type":"after_failure","repo_key":"3d9a41f20b7c55e1","kind":"gate:compile","failure_run_id":212,"failed_commit":"c098aec","issue":"bogusyogi/rightkit#2014","root_cause":"AA18 reads a path the gate does not copy into the snapshot","class":"static","static_check_id":"AA18","status":"accepted"}
```

Illustrative.

## Shape: reserved Blueprint interfaces

Defined here; Blueprint rev 2.1. None of this runs in 1.0.1 and none of it ships before Blueprint's gates 01 and 02 and its managed-mode qualification. Each rule applies only when its source is present; when absent, the lifecycle and every rule above are unchanged.

1. Conditions source. `lg.conditions_open(proj, branch)` (C13) returns `None` in 1.0.1, and otherwise `{"source":"blueprint","open":[{"id":"<id>","rank":<int>,"text":"<text>"}]}`. C08 key `conditions.source` is `null` by default. When the source is present, the move into `verified` (from `verifying`, which is the move from `implemented`) and the move `verified` to `complete` (and `pending-acceptance` to `complete`) need zero open conditions on the task's repository and branch. Open conditions make a required evaluation not satisfied: `legion verify` records `not-run` with reason `open-conditions`, and the task goes `verifying` to `active` (C05-R28). No new transition is needed.
2. Blueprint's stop endings map to the lifecycle. `resolved` changes nothing (the lifecycle follows evidence and conditions). `blocked` moves the task to `blocked`, with Blueprint's blocker text as the blocker (a named blocker is required). `unverified` moves the task to `awaiting-run` when a required check is pending or queued (a `runs` row `submitted`, or a Tier 3 approval request open), because the state is waiting on a run, and otherwise to `implemented`, because nothing has been started.
3. Tier 3 at milestones. A Tier 3 request is a compile through RustRight and needs Adrian's approval. Legion records it as an `approvals` row (C14) with `what` `tier3`, `key` `tier3:<repo_key>:<tree>` and `status` `pending`, and the task is `awaiting-run`. It is approved only by `legion guard approve` in Adrian's terminal. No message tells the agent to run it; the text states the fact, `Lifecycle: awaiting-run; Tier 3 verification is awaiting approval.` (C04-R19).
4. `exact` is never required. Until Blueprint's work order 07.2 issues certificates, Legion acts only on conditions of rank 4 and above, and no acceptance depends on an `exact` answer or a certificate. Blueprint refuses every `exact` request until then.
5. Anti-loop. Blueprint's rule of three unchanged attempts covers edit attempts, and `run_halt` covers broker runs; both stand. An after-failure record may carry `bp_signature_before` and `bp_signature_after` (Blueprint's failure signatures of the failed attempt and of the fix). When both are present and differ, they are accepted as the proof that the evidence changed. They never replace a required field.

## Shape: criteria

Only the owner confirms a manual criterion or amends criteria, through the signer modes of C08. An agent's attempt is refused (exit 6) and recorded as an `events` row of kind `owner_action_refused`. A changed criterion changes `criteria_digest` and invalidates the evidence.

## Shape: CLI

`legion verify [--rung N] [--status] [--list] [--affected] [--for push|commit] [--json]`

| Form | Does |
| --- | --- |
| no flag | Evaluates every rung the task's depth requires, records the evidence, updates the lifecycle, prints one line per rung |
| `--rung N` | Evaluates rung `N` only. Recorded as partial; it never moves the task to `verified` |
| `--status` | Prints the last evidence, its freshness and the lifecycle. Evaluates nothing, starts nothing |
| `--for push`, `--for commit` | With `--status` or alone: answers whether the evidence that context requires is satisfied (git hooks call this) |
| `--list` | Prints the rungs, their sources and commands. Starts nothing |
| `--affected` | Prints `seam.affected` for the current diff as JSON |
| `--json` | Machine-readable output (defined here) |

There is no `--force`, and no flag skips dedupe or a rung. An unknown flag exits `2`.

Exit codes (defined here): `0` the requested rungs, or the context's evidence, are satisfied; `1` a required rung failed; `2` usage error; `3` nothing is configured to evaluate; `4` not satisfied and nothing failed (a rung is `not-run` or `pending`, or the issuer is unverified). A git hook refuses on `1` and `4`.

`legion task`

| Form | Who | Does |
| --- | --- | --- |
| `new "<title>" --accept "<text> [:: <cmd>]"... [--scope <glob>]...` | agent | Creates and activates a task; a criterion with a command is a check (`ac1`, `ac2`, ...), one without is manual |
| `new ... --replace` | owner | Replaces the active task |
| `show [--json]`, `list` | anyone | Prints |
| `confirm <acN>...` | owner | Confirms manual criteria |
| `amend [--accept ...] [--drop acN] [--scope <glob>]` | owner | Changes criteria or scope |
| `close` | agent | Closes a `complete` task |
| `close --force`, `off` | owner | Closes without completion; deactivates |
| `finding add --source <oracle\|sage\|council> --path <p> --line <n> --severity <s> "<text>"`, `finding withdraw <id> --cite <path:line>` | agent | Anchored review findings; a finding is withdrawn only by citing the line that disproves it (defined here) |
| `block "<blocker>"` | agent | `active`, `implemented`, `verifying`, `awaiting-run` or `failed` to `blocked` (defined here) |
| `intent --for <purpose> --kind <K> [--predict acN=pass\|fail]... [--repo <owner/name> --sha <expected_sha>]` | agent | Writes the R1 intent record (defined here). With `--repo` and `--sha` (both) the record belongs to that repository and commit, which is what a `gh workflow run --repo <owner/name> -f expected_sha=<sha>` dispatch is keyed to, instead of the checkout's `HEAD` |
| `after-failure --run <id> --cancelled --issue <ref> --cause "<text>"` | agent | Closes a run that was submitted and then cancelled: the run becomes `cancelled` (outcome `cancelled`) and stops blocking an identical request. It writes no after-failure record and refuses a run that has a result (exit `7`) |
| `after-failure --run <id> --issue <ref> --cause "<text>" (--static <scan id> \| --no-static JOB_GAP\|STOP\|CACHE_MISS --receipt <path>... --fix <sha\|repo@sha>)` | agent | Writes the after-failure record and calls `run_halt`'s verifier in-process under writer `run_halt` (C04, C14); accepted, it moves `halted` to `active` at once |

Exit codes (defined here): `0` done; `1` refused by state (for example `close` on a task that is not `complete`); `2` usage; `3` no active task; `6` owner action refused (not an owner context, or the signer declined); `7` record not accepted by Legion's verification. The verifier runs inside `legion task after-failure`, so the answer is immediate: `0` accepted, `7` rejected with the reason printed.

## Rules

- C05-R01. The rungs are R0 to R3 as the table says. A rung with no result is `not-run`, never `pass`.
- C05-R02. In a managed repository R0 is read from the gate's Class A verdict. Legion runs no static scanner there and starts no gate.
- C05-R03. R0 passes only on a verdict with `status` `pass`, every scan `pass`, `commit` equal to `HEAD`, and a clean tree outside `verify.ignore`. A dirty tree is `not-run`, reason `dirty-tree`.
- C05-R04. In a managed repository `legion verify` starts no compiling command and no broker job. A rung sourced `command` whose command compiles is `not-run`, reason `managed-no-compile`.
- C05-R05. The required evidence for completion and push is the table by depth. Depth comes from the diff (C07).
- C05-R06. `push.policy` is `by_depth` or `r3`. The value can be tightened by the owner without a signature, and loosened only with one. `push.qualification` is `local` or `ci`; `local` to `ci` is a loosening change (C08).
- C05-R07. Under `push.qualification` `ci` a push needs R0 and the tree identity, and R3 is a CI qualification run verified for the pushed tree, required before delivery (`gh pr merge`, `gh release create`, a publish command, an install). Under `local` R3 is a local broker receipt required before the push. Enforcement: `pre-push` and the `git push` rule of `bash_gate` for the push, `bash_gate` for delivery commands.
- C05-R08. An evidence record has every field of the record table. Missing fields are a schema error.
- C05-R09. Evidence is invalid when `revision`, `tree`, `criteria_digest`, `policy_digest` or `env_digest` changed, or when `ts + freshness_s` has passed.
- C05-R10. A relevant edit invalidates the rungs that covered it and moves the task to `active`. An edit matched by `verify.ignore` does not.
- C05-R11. Receipts are found by tree. There is no modification-time test, no timeout on a queued build, and no wait.
- C05-R12. A receipt is verified only by `receipt.verify_cmd`. A file an agent wrote, or a receipt the command does not accept, is `self` with `issuer_verified` false and never satisfies an issuer-verified requirement.
- C05-R13. A missing receipt is `not-run`, or `pending` when a `runs` row for the tree is `submitted`. It is never `fail` and never `pass`.
- C05-R14. The contract states its limit: a verified receipt stops accidents, not a determined agent, because every build job can read the broker's signing key.
- C05-R15. The lifecycle transitions are exactly the table. `transition(task, to, reason)` refuses every other pair; a test enumerates the pairs.
- C05-R16. `awaiting-run` is entered when a broker run is submitted or required and not yet reported. A session may stop in it, and the stop reports `verified@R0, R3 not run` or the equivalent. It is left only by a verified receipt, a failed result or a relevant edit.
- C05-R17. A session may stop in `blocked`, `halted`, `pending-acceptance`, `awaiting-run`, `verified` and `complete` without a reopen (C04-R18).
- C05-R18. In a managed repository `stop_verify` never reopens a turn for missing verification. It reports the state in `user_message`. In a local repository it may reopen once, by C04's rules, naming only `legion verify` and `legion verify --status`.
- C05-R19. `halted` follows a failed run with no accepted after-failure record, or a loop-guard halt. An accepted after-failure record moves a `run_halt` halt to `active`; the owner's failure reset (`guard.reset_failures`, a signed rule change) moves a loop-guard halt to `active` and releases a `run_halt` halt.
- C05-R20. An after-failure record has the fields above. A static-class record is accepted only when the gate's verdict on `failed_commit` lists the named scan as `fail`. A no-static-check record is accepted only when its receipts verify and `fix_commit` either descends from `failed_commit` in this repository, or is `<repo>@<sha>` and exists in that repository (`git cat-file -e`) with that repository's own `legion verify --status` showing R0 `pass` for it (C04).
- C05-R21. Accepting a static-class record writes a plan-failure record.
- C05-R22. A submission needs an unconsumed intent record. The purpose is one of the five values.
- C05-R23. Only the owner confirms a manual criterion, amends criteria, closes with `--force`, deactivates a task or replaces one. An agent's attempt exits `6` and writes `owner_action_refused`.
- C05-R24. `legion verify` has the flags above and exit codes `0` to `4`. It has no `--force`; any unknown flag exits `2`.
- C05-R25. `legion task` has the forms above and exit codes `0`, `1`, `2`, `3`, `6`, `7`.
- C05-R26. (defined here) When no repository file and no user file sets any `ladder` key, `legion verify` evaluates R0 only, from `verify.commands` with `rung` 0, reports every other rung as `n/a (unavailable)`, and the evidence required at every depth is R0 only.
- C05-R27. (defined here) In a local repository `legion verify` starts no command marked `compiles` and none matching `budget.expensive` unless the repository's own `.legion/config.json` sets `ladder.mode` to `"local"` (C08-R21). Such a command is `not-run`, reason `local-not-enabled`.
- C05-R28. (defined here) A required rung that is `not-run` for a reason other than `no-receipt` moves a `verifying` task to `active`, so no state is a dead end. An unavailable R1 is not applicable and never blocks `verified`.
- C05-R29. (Reserved; defined here; Blueprint rev 2.1.) With a conditions source present, `verified` and `complete` need zero open conditions on the repository and branch; Blueprint's stop endings map as the reserved section says; a Tier 3 request is an approval request in `awaiting-run`, and `exact` is never required. With the source absent nothing changes.

## Amendment of 6 December 2026: the Go gate

Adrian approved the 6 December documents (`docs/plans/2026-12-06-legion-reform/`) as the shape Legion is changed to (Orthic-Labs/legion#159). Items are added here, dated and numbered; nothing above is rewritten. The old gate's commands stay recognised until cutover, so both gates are seen during qualification.

- 6D-1. A Go gate `code-failure` with no accepted after-failure record moves the task to `halted`. Two `infrastructure` results in a row for one repository and kind move it to `blocked` (blocker `infrastructure: <reason>`). Nothing else from the gate changes the state.
- 6D-2. R2 and R3 on the Go gate need a signed receipt under the existing `rustright.provenance.v1` contract and verifier (G7). Until the gate's `HANDOFF.md` item 2 lands, every R2 and R3 from a Go gate run is `not-run` (or `pending` while a run is submitted) with reason `no-receipt`. `result.json` and an instant `pass` are never R2 or R3.
- 6D-3. R0 on the Go gate is the verdict at `<GATE_HOME>/verdicts/<repoKey>/<commit>.json` (schema `rightkit.class-a-verdict/1`, as line 23), found through `gate verdict-path`.

## Amendment of 15 December 2026: Cognition V1

Adrian approved the frozen scope of Cognition V1 (`docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, section 13) on 15 December 2026. Items are added here, dated and numbered; nothing above is rewritten. The evidence record and its four rungs are unchanged.

- 15D-1 (E14-38). Proof is kept per entry in `evidence_entries`, a child table of `evidence` (C14 15D-1). A row has `kind` (`criterion` or `slice`), `owner` (the task id, or the plan path), `entry` (the criterion id or the slice id), `phase` (`baseline` or `verify`), `command_sha` (SHA-256 of the trimmed command; `manual` for a manual slice), `result` (`pass`, `fail`, `blocked`, `not-run`), `exit_code` (null when unknown), `reason`, `inputs_sha`, `issuer`, `expected_fail` and `stale_at`. Only `legion verify` inserts rows. The edit hook and plan activation only set `stale_at`.
- 15D-2 (E14-38). Criteria. `legion verify` writes one `verify` row per criterion of the active task, under the evidence record of that run, with `inputs_sha` the tree it ran against. A criterion is proven only by its own latest row being `pass` for the current tree and the criterion's current command, or, for a criterion with no command, by the owner's confirmation. A pass of another criterion, of a rung or of the whole run proves nothing about it. The ladder decides `verified` as before, with one addition: a criterion whose command exited 0 and ran no test keeps the task `active` (15D-3). `legion verify` prints one line per criterion.
- 15D-3 (E14-38; safeguard 3). Results stay truthful. A command that could not be started has no exit code: the column stays null and the result is `blocked` or `not-run`, never `pass` or `fail`. An exit of 124, 126 or 127, or a negative one, is the command not running to a verdict: `blocked`, with the code kept. A command that exits 0 and whose output says no test ran is `not-run` with reason `the command ran no test`, and the task stays `active`. The no-test patterns are the runners' own words: `[no tests to run]`, `[no test files]`, `running 0 tests`, `collected 0 items`, `no tests ran`, `Ran 0 tests`; they are ignored when the same output also shows a test that ran. Any other output is taken as the command's own verdict.
- 15D-4 (E14-38). Baseline. `legion verify --baseline [--expect-fail <criterion>]…` runs each criterion's command before the work and writes `baseline` rows; it writes no evidence record, moves no lifecycle state and never refuses. `expected_fail` is stored as 1 only when the criterion was named and the command really failed with an exit code of its own (not a harness failure): the declared red is the recorded failure, not a broken harness. A later `legion verify` prints the change per criterion (`ac1: fail at baseline, pass now`). The loop guard reads these rows for C04 15D-4.
- 15D-5 (E14-39). Slices. An active plan's slice table (`legion guard plan`, guard key `plan_slices`) gives each slice the state `proven`, `ready` or `waiting`, derived and never stored. `proven`: its latest `slice` row is `pass`, is not stale, and carries the slice's current command and inputs digest. `ready`: not proven and every prerequisite is proven. `waiting`: a prerequisite has no current pass. The inputs digest covers what the slice consumes and nothing else: the content of its `files` and `needs`, the repository's root manifests and lockfiles (`go.mod`, `go.sum`, `Cargo.toml`, `Cargo.lock`, `rust-toolchain`, `rust-toolchain.toml`, `package.json`, `package-lock.json`, `pnpm-lock.yaml`), and each prerequisite's command and inputs digest. So a change to a consumed input, to a prerequisite's proof, to the command or to that configuration unproves the slice and, through the digest, every slice that depends on it; an edit to a file no slice consumes, or to a slice further down, unproves nothing above it. `legion guard plan status` prints the states with the reason for each; `legion verify` and the stop recompute the digests from the files, and the edit guard reads the stored rows only (C04 15D-10).
- 15D-6 (E14-39; safeguard 1). `legion verify --slice <id>` runs the slice's verify command and writes its row. It refuses, and records nothing, when a prerequisite has no current pass (`slice S2 cannot be verified yet: S1 has no current pass (ready; legion verify --slice S1). Nothing was recorded.`). One exception keeps Rust builds batched: unproven prerequisites that name the same verify command as the slice are one verification boundary. One run of that command, on a pass, writes a row for each of them in dependency order and then for the slice; on a failure only the slice's row is written. No compile is required between slices that share a compile-dependent command, and a prerequisite whose command is expensive does not block edits to its dependents (C04 15D-10). A Class A verdict (R0) is static evidence and is never a slice's or a criterion's pass. A manual slice is proven with `legion verify --slice <id> --confirm` at a terminal only.
- 15D-7 (E14-40). Inputs are checked where they enter. `legion guard plan <file>` refuses to activate a plan with a slice table unless a task is active, was not created implicitly, and has at least one acceptance criterion; it refuses a slice that writes outside the task's scope; and it applies the plan check of E14-29 (every criterion proved by a slice, no unknown criterion). Re-activating a changed plan marks stale each stored pass whose command or inputs digest no longer matches. `legion task` starts no supervised job for a criterion that only waiting slices prove (C04 15D-14).
- 15D-9. Repairs after the one integration review of 15 December.
  - 15D-3: a command that could not be started has no exit code; the column is null and no code is invented.
  - 15D-5: the files of a slice are the repository's tracked files and its untracked files that are not ignored (`git ls-files -co --exclude-standard`), so `node_modules`, `target` and other ignored build output neither hide a source file nor change a digest. A file named exactly is always included. The first 5000 files of a slice are hashed by content and any beyond that by size and time. In a pattern, `**` matches any number of directories at any position.
  - 15D-6: a prerequisite whose command is compile-dependent and cannot start in this repository (a managed repository, or local compiles not enabled) is not proven by `legion verify --slice`: its run is recorded `blocked` with no exit code, it is proven at the integrated verification boundary, and it does not refuse the verification of a slice that depends on it. The dependent's pass is recorded and the dependent is `proven`, its reason naming the prerequisite that is proven at the compile boundary, so nothing further down waits on a compile that cannot run here. The compile-dependent slice itself stays `ready` until it has a pass of its own. The note about it goes to standard error, so `--json` output stays one object.
- 15D-8. Not covered: the Python path (`core/lib`, and the Python `bin/lg-verify`), retired on 18 December 2026, created the table and wrote no entry; a repository served by it had rung evidence only. Nothing here has run on the Mac or the Dell.

## Not verified

- Which field of the full signed receipt carries the gate tree. The source names `gate {commit, tree}` in the publication claim (attested-runs §4); the full payload lists `request.workspace` and `workspaceRoot`. Until read from a real receipt, binding uses `payload.gate.tree` when present and the `runs.tree` Legion recorded otherwise.
- The on-disk path of Class A verdicts and of receipts. `ladder.R0.verdict_file` and `receipt.glob` are the repository's settings.
- The value of `--host`, `--broker-digest`, `--key-id` and `--public-key` for either host. Each host's enrollment is RightKit's verifier's, not Legion's.
- That `rightkit-host-gate --to check` is the whole Class A for every repository. The gate contract's `--to check|compile|package` stages were read, not run.
- Which command is a repository's R3. The managed example in C08 uses `rightkit-host-gate --to compile`; the full gate run's stage name is the repository's.
- That the Oracle skill writes `oracle_validation`.
- Blueprint rev 2.1 (read in `bp-final-rev2`, packages 03 to 06 and `02-architecture.md` lines 255 to 270): the whole reserved section is defined here. The conditions source's real shape, the id and rank fields, how a stop ending reaches Legion, and Blueprint's failure-signature format are not specified in the pack. Which of `awaiting-run` and `implemented` an `unverified` ending is was chosen here and is not Blueprint's.
- That Adrian accepts `push.qualification` `ci` (defined here; changes the plan's "CI counts as R3 for a push"): R0 and the tree identity gate the push and the CI R3 gates delivery. `local` is the default until he confirms.
- Whether `rustright` accepts `--fix <repo>@<sha>` verification as described: Legion's `git cat-file -e` and the other repository's `legion verify --status` were not run.
- No receipt was verified and no `legion verify` was run. Nothing in this contract was executed.
- `policy_digest`: `ladder` and `push` are hashed as whole objects, so unset subkeys depend on each implementation's defaults, and the merge rule for lists and nulls is unstated. The fixtures use a recursive dict merge in which lists replace. L01 fixes the rule.
- `repo_key`: whether the git common dir is symlink-resolved before hashing is unstated. The fixtures use it as printed, made absolute.
- 15D-10 (corrects the `blocked` row of the stop rule; C05-R17). Found by the installed qualification: a task that was edited and then blocked with `legion task block` was reopened at stop. The stop check treated `blocked` as stale whenever the turn had a diff, because a block carries no evidence row to compare the tree with, so it moved the task back to `implemented`. `legion task block` now writes the reason `blocked at tree <tree>`, and the stop check keeps `blocked` while the working tree is that tree. A change made after the blocker was named is not covered: the tree differs, the task returns to `active`, and the stop is checked as before. A block written by another writer (for example `infrastructure: <reason>` from the gate) carries no tree and behaves as before. Go only; the Python hooks, retired on 18 December 2026, were not changed.
- 15D-11 (15D-3 on Windows; safeguard 3). Found by the first run on Windows: a criterion command the command interpreter cannot find was recorded as `fail`, because `cmd.exe` reports it with exit 1 and a message where a POSIX shell exits 127. On Windows the ladder now records exit 127 when the interpreter exits 9009, or exits 1 and says the name "is not recognized as an internal or external command". So a missing command is `blocked` there as it is elsewhere, and a declared failure is not satisfied by it. Not covered: a Windows display language whose message differs; such a machine still gets `fail` for exit 1.
- 15D-12 (tree identity; safeguard 2). Found by the first run on macOS and reproduced on Linux: a change that kept a file's size and was made in the same second as Legion's last look at the tree was never seen, so proof and a named blocker stayed "current" for content they did not cover. Legion builds the tree in a private copy of the git index, and git decides which files to re-read from the time the index was written; the copy was stamped with the time of the copy, so git trusted the file. The copy now keeps the index's own time, as the Python original did (`shutil.copy2`, retired on 18 December 2026). `TestWorktreeTreeSeesASameSizeChangeMadeInTheSameSecond` fails without it.

## Amendment of 15 December 2026: repairs after the owner's review

Adrian reviewed head `b24b0073` (pull request 182) on 15 December 2026 and found two defects in the proof rules of this contract. The items below correct the items they name. Each has a test that fails on `b24b0073` and passes now (`internal/lgtask/verify_invariant_test.go`, `cmd/lg-hook/completion_invariant_test.go`).

- 15R-1 (corrects 15D-2; E14-38 item 3, E14-39 item 7, E14-40). Current proof of every acceptance criterion is a condition of completion, and it is checked apart from the rungs. 15D-2 said "the ladder decides `verified` as before, with one addition". That was narrower than the approved rule: a task whose depth requires only R0 became `complete` on an unrelated green R0 while its criterion had never run, and a legacy configuration dropped the criterion entries altogether.
  - `legion verify` reaches `verified` only when the required rungs pass and every criterion that has a command has a `pass` of its own for the tree of that run. A criterion with no command is the owner's to confirm, as before (`pending-acceptance`).
  - When the required rungs pass and they did not start a criterion's command (the depth requires less than R2, or the configuration is legacy), `legion verify` runs that command on its own and records its result. The start rule is unchanged: a criterion's command is compile-dependent, so it does not start in a managed repository (`managed-no-compile`) or in one that has not set `ladder.mode` to `local` (`local-not-enabled`); its result is then `blocked` with no exit code.
  - The outcome follows the criteria. A criterion that failed makes the outcome `failed`, reason `criterion failed: ac1 (fail: exit 1)`, exit 1. A criterion that is `blocked` or `not-run` makes it `active`, reason `criterion not proven: ac1 (blocked: local-not-enabled)`, exit 4. `legion verify` prints the list on a line `not proven: …`.
  - `legion task close` does not trust the lifecycle state alone. It refuses a `complete` task when a criterion with a command has no `pass` of its own on the tree of the task's latest evidence record, and says to run `legion verify` or to close with `--force` (the owner's, as before).
  - The stop checks the same thing apart from the rungs (C04 15R-1). An honest report still ends the turn, recorded `unverified`; nothing here reopens a turn more than once.
  - Consequence, stated and not worked around: where a criterion's command cannot start, the task does not reach `verified` through `legion verify`. The ways on are the existing ones: the repository enables local runs, the criterion is written without a command and the owner confirms it, or the owner closes the task with `--force`. A receipt for the tree does not prove a criterion, because it is not that criterion's own entry.
- 15R-2 (corrects 15D-2, 15D-3 and 15D-6; safeguard 2). A command that changes what it checked proves nothing.
  - The runner compares the tree before and after a rung's commands (`changed-during-run`). That verdict is now kept for each entry: a criterion or slice command that exited 0 while the tree changed is `not-run`, reason `the tree changed while the command ran`, with its exit code kept. Before this the per-entry result read the exit code alone and stored `pass`.
  - A slice's proof is bound to the inputs checked before the run. `legion verify --slice` takes the inputs digest of the slice, and of every slice that shares its verify command in the same boundary, before the command starts, and stores that digest with the row. It takes the digests again afterwards. If any differs, no row is a `pass`: the slice's row is `not-run`, reason `the inputs of S1 changed while the command ran`, and the slices sharing the command get no row. This also covers an input the tree does not hold, such as a file named exactly that git ignores.
  - Not covered, unchanged: a file the tree identity ignores by design (`verify.ignore`: documentation, build output) can be changed by a criterion's command without being seen, because a criterion's inputs are the tree.

## Amendment of 19 December 2026: evidence is no longer required to push or to stop

Owner decision of 19 December 2026; the record and the evidence are in C04 (items 19D-1 to 19D-12).

- 19E-1. A push is decided by the gate's stored result for the tip it sends (C04 19D-1). The push column of the depth table, `push.policy` (C05-R06) and the Oracle validation of an L3 push are no longer read at a push. `push.qualification` is still read: under `ci` the stored preflight is enough.
- 19E-2. `legion verify --status --for push` and `--for commit` no longer answer from a rung record. They run the pre-push and pre-commit decisions of C04 19D-3.
- 19E-3. Nothing reads a rung, a depth or a lifecycle state to allow an edit or to end a turn. `legion verify`, the rung record, criterion and slice proof and the lifecycle stay as they are for a task that asks for proof.
- 19E-4. An L3 task no longer needs an `oracle_validation` record to reach `verified` or to satisfy `legion verify --status`. Nothing in Legion ever wrote that record ("Not verified" above admitted it), so an L3 tree could not be verified at all and, before C04 19D-1, could not be pushed. An Oracle review of an L3 change stays a matter of the role rules; it is not read from the store.
- 19E-5. C05-R18 is superseded. `stop_verify` never reopens a turn for missing verification in either ladder mode, and the arbiter has no managed-repository exemption (C04 19D-6, 19D-13). The managed-mode wording above no longer describes a reopen.
