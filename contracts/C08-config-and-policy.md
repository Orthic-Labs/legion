# C08: Config and policy

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §8, §9, §12; `IMPLEMENTATION-PLAN.md` §3 (C08); the final plan (changes 2, 3, 7, 8, 12 and L04); tightloop 1.2.0, read only (`lib/tl.py` `DEFAULTS`, `tl.config.example.json`, `docs/examples/managed-repo.config.json`, `hooks/edit_guard.py`, `lib/checks.py`); `rightkit/crates/rightkit-owner-approvals/src/approval_sig.rs` lines 1 to 50. C10 owns the rename map. C04, C05 and C14 own the behavior behind these keys.

Lines marked "(defined here)" are not in a source. Lines marked "not verified" are open (see the end).

## Shape: files and merge

| File | Path | Notes |
| --- | --- | --- |
| Defaults | in `lg.py` | Strict. A key missing from every file has this value |
| User config | `~/.legion/config.json` | On every platform, Windows included (tightloop used `~/.config/tightloop/config.json`; C10-R09 moves it) |
| Repository config | `<repo>/.legion/config.json` | Committed. Wins over the user file |

Merge is a deep merge of objects; a list in a later file replaces the earlier list. A file that is not valid JSON is ignored whole, counted in `hook_errors`, and reported by `legion doctor` and at `session_start`. An unknown key is ignored and reported by `legion doctor`. The merged config is cached per process.

Renames from tightloop (C10): `tl-` to `lg-`, `.tl/` to `.legion/`, `TL_` to `LEGION_`, `tightloop:` to `legion:`.

## Shape: keys

Every key, its type, its default and its meaning. A dotted name is a path into the object. "Protected" is explained in the policy section.

### verify

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `verify.commands` | list of `{name, cmd, rung, compiles}` | `[]` | Local checks. `name` string; `cmd` string; `rung` integer 0 to 3, default `2`; `compiles` boolean, default `true` (defined here). In a managed repository a `compiles: true` command is never started by `legion verify` (C05). A command with `compiles: true`, or one matching `budget.expensive`, is started in a local repository only when `<repo>/.legion/config.json` itself sets `ladder.mode` to `"local"`; the default `"local"` does not count (defined here) |
| `verify.timeout_s` | integer | `900` | Timeout of one local command. Never applies to a broker run |
| `verify.autodetect` | boolean | `false` | Detect commands from the repository's manifests (defined here; tightloop's default was `true`). A detected command is marked `compiles: true`, so the spawn limit of `verify.commands` applies to it |
| `verify.ignore` | list of glob | `["*.md","*.rst","docs/**","LICENSE*","CHANGELOG*",".coverage",".coverage.*","*.log","node_modules/**","dist/**","build/**","target/**","coverage/**","**/__pycache__/**","*.pyc"]` | Paths that are not inputs to verification. An edit to one does not invalidate evidence |

`verify.receipt` (tightloop's file-and-mtime receipt) is removed; `receipt` below replaces it.

### ladder, push, receipt, seam

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `ladder.mode` | `"local"` or `"managed"` | `"local"` | `managed`: `legion verify` starts no compiling command and reads the gate and the broker (C05). Protected |
| `ladder.freshness_s` | integer | `86400` | Evidence freshness window. Protected |
| `ladder.R0.source` | `"commands"` or `"verdict"` | `"commands"` | `verdict` reads the Class A verdict (managed) |
| `ladder.R0.verdict_file` | string or null | `null` | Path of the verdict, repository-relative or absolute; `{commit}` and `{tree}` are replaced. Required when `source` is `verdict` |
| `ladder.R0.cmd` | string or null | `null` | The command that produces the verdict, for `legion verify --list` and the owner. Never started by `legion verify` |
| `ladder.R1.source` | `"seam"` | `"seam"` | Diagnostics from the seam (C06) |
| `ladder.R2.source` | `"commands"` or `"receipt"` | `"commands"` | `receipt` reads a broker receipt |
| `ladder.R3.source` | `"commands"` or `"receipt"` | `"commands"` | `receipt` reads a broker receipt |
| `ladder.R2.cmd`, `ladder.R3.cmd` | string or null | `null` | As `R0.cmd`: documentation for the owner |
| `ladder.R3.ci_cmd` | string or null | `null` | Prints `{"ok":true,"tree":...,"run":...,"verified":true}` and exits `0` when a CI qualification run is verified for the pushed tree. It is R3 when `push.qualification` is `ci`, and is required before delivery (C05) |
| `push.policy` | `"by_depth"` or `"r3"` | `"by_depth"` | C05. Protected |
| `push.qualification` | `"local"` or `"ci"` | `"local"` | `local`: an L2 or L3 push needs R3 verified locally on the pushed tree before the push. `ci`, for public CI-qualified repositories: the push needs R0 and the commit's tree identity only; R3 is a CI qualification run verified for the pushed tree, required before delivery (`gh pr merge`, `gh release create`, a publish command, an install; C04 `DELIVERY`). Protected (defined here; changes the plan's "CI counts as R3 for a push"; Adrian must confirm) |
| `receipt.verify_cmd` | list of string or null | `null` | Argument vector, no shell. Placeholders `{receipt}`, `{public_key}`, `{key_id}`, `{host}`, `{broker_digest}`, `{nonce}`, `{request_digest}`, `{job_id}`. `null`: no receipt can be verified, every receipt is `self` |
| `receipt.pins` | `{public_key, key_id, host, broker_digest}` or null | `null` | This host's enrolled pins, strings (hex, hex, host name, hex). Protected |
| `receipt.glob` | string or null | `null` | Where to look for receipts by tree besides the `runs` table |
| `seam.provider` | `"manifest"` or `"blueprint"` | `"manifest"` | C06 |
| `seam.timeout_ms` | integer | `2000` | Deadline of a provider call |

### budget, loops, checks, stop_verify

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `budget.turn_calls` | integer | `30` | Nudge to re-check scope every N tool calls without a human message; `0` is off |
| `budget.dedupe` | boolean | `true` | Refuse an expensive command or run with the same dedupe key (C04). Protected |
| `budget.dedupe_ttl_h` | number | `12` | Hours a result blocks an identical run. Protected |
| `budget.expensive` | list of regex | built-in (below) | Commands subject to dedupe |
| `budget.dedupe_inputs` | list of string | `[]` | Extra files, repository-relative or absolute, folded into the input digest (defined here). A fix made outside the repository (the gate or the broker) changes the key only if a version file of it is listed here |
| `budget.dedupe_env` | list of string | `[]` | Names of environment variables folded into the environment digest (defined here) |
| `loops.enabled` | boolean | `true` | Loop guard |
| `loops.repeat_n` | integer | `3` | Same failure from different attempts, for failures outside the broker. It is not a threshold for broker runs. One batch of parallel calls that hit one failure is one attempt, and a hook refusal stops counting once the same tool passes after it (legion#178) |
| `loops.window` | integer | `12` | Calls examined |
| `loops.hard_stop_after` | integer | `3` | Trip count that halts the run |
| `loops.task_nudge_n`, `loops.task_halt_n` | integer | `5`, `8` | Same failure across sessions on one task |
| `loops.task_ttl_h` | number | `72` | Failure ledger lifetime |
| `checks.enabled`, `checks.weakening`, `checks.freeze`, `checks.gates`, `checks.cleanup`, `checks.suppressions`, `checks.drift`, `checks.complexity` | boolean | `true` | Diff checks at stop (C04). Protected |
| `checks.max_new_files`, `checks.max_items` | integer | `3`, `8` | Limits of the checks |
| `stop_nudge.enabled` | boolean | `true` | The stop nudge (C04 24D-1) |
| `stop_verify.enabled` | boolean | `true` | Protected |
| `stop_verify.require_full` | boolean | `true` | Only a full evaluation counts. Protected |
| `stop_verify.require_commands` | boolean | `true` | A changed tree with nothing configured to verify it is reported. Protected |

Built-in `budget.expensive`, from `bash_gate.DEFAULT_EXPENSIVE` with `tl-verify` renamed: `\bcargo\s+(build|test|check|clippy|run|nextest)\b`, `\b(npm|pnpm|yarn|bun)\s+(run\s+)?(build|test|typecheck|lint|e2e)\b`, `\bnpx\s+(tsc|jest|vitest|playwright|cypress)\b`, `(^|[;&|]\s*|\s)(pytest|tox|nox)\b|\bpython3?\s+-m\s+pytest\b`, `\b(mvn|gradle|gradlew|bazel|buck2?|xcodebuild|dotnet\s+(build|test))\b`, `\bswift\s+(build|test)\b`, `\bdocker\s+(build|compose\s+build)\b`, `\bmake\b`. `legion verify` is not in the list. No Go command is in the list (amended 14 Dec 2026, 14D-1 below).

### gate, edits, approvals

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `gate.enabled` | boolean | `true` | Protected |
| `gate.rules` | list of `{match, decision, reason, owner}` | `[]` | The repository's own rules, checked after the built-in deny list. `match` regex; `decision` `deny` or `ask`; `owner` optional `"build"` (defined here): the entry is a raw-build refusal, skipped where `build-control-policy` owns it. An `ask` carries code `gate_rule` (C04). Protected |
| `gate.require_verified_delivery` | boolean | `true` | Delivery commands need the evidence C05 requires. Protected |
| `gate.protected_branches` | list of string | `["main","master","production","prod","release"]` | Force push to one is `deny`. Protected |
| `gate.secret_scan_on_commit` | boolean | `true` | Protected |
| `gate.raw_build_owner` | `"auto"`, `"legion"`, `"build-control-policy"` | `"auto"` | Who refuses raw builds (C04). Protected |
| `gate.use_model` | boolean | `false` | The gray-zone model. No effect while `decide.backend` is `off`. Tightloop's default was `true` (defined here) |
| `gate.deny_p`, `gate.ask_p` | number | `0.85`, `0.55` | Model thresholds; `ask_p` yields `allow` with context, since C04 permits no model-driven `ask` |
| `edits.protect` | list of glob | `[".env",".env.*","*.pem","*.key","id_rsa*",".git/*"]` | Paths an edit tool may not write. The policy files below are protected in addition. Protected |
| `edits.note` | list of glob | `["package-lock.json","pnpm-lock.yaml","yarn.lock","Cargo.lock","poetry.lock","uv.lock","go.sum"]` | An edit is allowed with a context note. Replaces tightloop's `edits.ask` (defined here; C04 permits no edit `ask`) |
| `approvals.ttl_s` | integer | `900` | Lifetime of an approval after it is granted. Protected |
| `interrupt.policy` | `"minimal"` or `"none"` | `"minimal"` | `minimal`: the four `ask` cases of C04. `none`: those become `deny`. Protected |

`gate.use_model`, `gate.deny_p` and `gate.ask_p` are inert until a decision backend is on (`decide.backend`).

### run_halt, signer, blueprint

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `run_halt.scope` | `"repo_kind"` | `"repo_kind"` | The only value. A failure halts only the same repository and run kind (C04) |
| `run_halt.enforced_by` | `"legion"` or `"check-app"` | `"legion"` | `legion`: the hook refuses (C04). `check-app`: set once `run-batch.sh check-app` reports that it enforces the after-failure rule; Legion then records the failure, sets the task `halted`, and refuses nothing. Protected |
| `run_halt.submit` | list of `{match, kind}` | `[]` | Additions to the built-in submission patterns of C04. `match` regex; `kind` string, `\1` is a capture group. A command that produces the R0 verdict is never a submission, whatever matches: `gate preflight`, and any command equal to `ladder.R0.cmd`, are excluded after matching (defined here). The built-in `gate:build`, `gate:package`, `gate:ci` and `gate:remote` entries do not cover `gate preflight`. Protected |
| `signer.command` | list of string or null | `null` | The signer executable and fixed arguments. Optional and external, so the core stays stdlib-only. Protected |
| `signer.mode` | `"unsigned"` or `"signed"` | `"unsigned"` | See the policy section. Protected |
| `blueprint.enabled` | boolean | `false` | The Blueprint status module (C04). Off until the SubagentStart spike has run |
| `blueprint.command` | list of string or null | `null` | A command whose stdout is one JSON object of C06's shape. `null` resolves to `membrane blueprint status` when `membrane` is on `PATH`, else `pulse blueprint status`, and gives reason `no-command` only when neither is found (defined here; Blueprint rev 2.1) |
| `conditions.source` | `null` or `"blueprint"` | `null` | Reserved (defined here; Blueprint rev 2.1). `"blueprint"` makes `legion verify` read open Blueprint conditions (C05). Nothing reads it in 1.0.1: `lg.conditions_open` returns `None`, so the lifecycle is unchanged |
| `blueprint.timeout_ms` | integer | `2000` | The deadline |

### the rest

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `depth.critical_paths` | list of glob | `["**/migrations/**","**/auth/**","**/signing/**","**/entitlements/**","**/*.entitlements","**/payments/**","**/billing/**"]` | A path that raises depth to L3 (C07). The defaults are a starting set (defined here); data deletion and concurrency code are named per repository. Protected |
| `router.enabled` | boolean | `true` | The router module |
| `router.use_model` | boolean | `false` | Tier 1 (C07-R05). Tightloop's default was `true` (defined here) |
| `router.shadow` | boolean | `true` | Tier 1 logs and does not act (defined here) |
| `router.min_p` | number | `0.70` | |
| `ports.orders`, `ports.named_skill`, `ports.progress`, `ports.designer`, `ports.skill_records` | boolean | `true` | No effect: nothing reads them, and the named-skill module is gone (amendment of 22 December 2026) |
| `ports.orders_budget_bytes` | integer | `4096` | The order budget (C12). Past it, a warning, never a cut |
| `squeeze.enabled` | boolean | `true` | |
| `squeeze.max_chars`, `squeeze.head`, `squeeze.tail` | integer | `6000`, `25`, `60` | |
| `squeeze.exempt` | list of regex | `["^\\s*(cat|bat|less|head|tail|sed\\s+-n|awk|jq|yq|git\\s+(show|diff|blame)|lg-)\\b","#\\s*no-squeeze","LEGION_NO_SQUEEZE=1"]` | Commands that print content on purpose |
| `screen.enabled`, `screen.min_chars`, `screen.flag_p` | boolean, integer, number | `true`, `400`, `0.80` | The injection screen |
| `compact.auto_handoff` | boolean | `true` | `precompact` writes a handoff from local facts. It makes no network call (defined here) |
| `model_switch.warn_over_usd` | number | `0.50` | Renamed from `ask_over_usd`: the warning threshold; `model_switch` never asks (C04) |
| `decide.backend` | string | `"off"` | `off`, `auto`, `scaledown`, `subq`, `typesafe`, `openrouter`, `scaledown-or`, `cloudflare`, `systemone` (tightloop's list). `scaledown` serves the commit classifier only (C07-R07) |
| `decide.commit_classifier` | string | `"off"` | `on` runs the commit classifier after every commit, which sends the diff and corpus rows to ScaleDown; it also needs `decide.commit_corpus` and a ScaleDown key. `off` makes no external call (C07-R14) |
| `decide.commit_corpus` | string | `""` | Path to the approved corpus file the commit classifier compares a commit with. Empty means none, and the classifier refuses to run (C07-R14) |
| `decide.shadow` | boolean | `true` | Calls the model and logs, acts on rules only. Replaces tightloop's `mode` `shadow` or `active` (defined here) |
| `decide.local_only` | boolean | `false` | `true` keeps every decision request on this machine: only `systemone` at a loopback address is used, the long-context move is off, an oversized request is refused, and no proxy or redirect to another host is followed. `LEGION_DECIDE_LOCAL_ONLY=1` turns it on and cannot turn it off (added 14 Dec 2026, 14D-2 below) |
| `cognition.enabled` | boolean | `true` | `false` turns off what Cognition V1 adds in the hooks: the grounding line, the plan-order refusal and stop finding, the unproven-criteria list at the stop, and the carry-over at compaction (C04, amendment of 15 December). The loop guard, the evidence table and `legion verify` are not affected. |
| `update.check` | boolean | `true` | At a session start, when the last check of the published release is more than 24 hours old, the hook starts `legion update --check --background` as a separate program and does not wait for it. `false`, or `LEGION_UPDATE_CHECK=0`, starts nothing. Read from the user file only (15R-1 below) |
| `update.auto_apply` | boolean | `false` | `true` lets that background check install a newer release. Off unless the user turns it on. Read from the user file only |
| `update.channel` | string | `"stable"` | `stable`: the newest full release. `development`: the newest release, pre-releases included. Read from the user file only |
| `update.pin` | string | `""` | A version such as `1.0.1`. When set, `legion update` and the background check use exactly that release and no other. Read from the user file only |
| `update.source` | string | `""` | The address releases are read from in place of this repository's GitHub releases: `https`, or `http` on this machine's loopback address. Read from the user file only |
| `decide.long_backend`, `decide.long_context_chars`, `decide.model`, `decide.timeout_s`, `decide.hook_timeout_s`, `decide.cache_ttl_s`, `decide.breaker_failures`, `decide.breaker_cooldown_s`, `decide.max_items_per_call`, `decide.max_chars_per_item` | as tightloop | `"subq"`, `90000`, `null`, `6.0`, `1.5`, `604800`, `3`, `600`, `48`, `3500` | Ported unchanged |
| `land.health_cmd` | string | `""` | Ported unchanged |

Removed keys. A config that sets one is invalid and `legion doctor` reports it:

- Any rerun waiver: no variable, token, flag or key buys a rerun (`LEGION_RERUN`, `# rerun`, and tightloop's `TL_RERUN`). `bash_gate.RERUN_OK` is not ported.
- `loops.repeat_n` as the threshold for broker runs. Broker runs have no count; one failure halts the next submission (C04).
- `verify.receipt`, `edits.ask`, `decide.mode`, `model_switch.ask_over_usd`.
- `stop_verify.use_model`, `loops.model_every`, `squeeze.semantic`, `squeeze.semantic_over_chars`, `squeeze.semantic_timeout_s`: the final plan keeps ScaleDown out of the stop, loop and squeeze hooks. Setting one to enable a model call is invalid.

Environment (defined here, from C10): `LEGION_PROJECT_DIR` (set by `run.py` from the payload), `LEGION_HOOK_OFF`, `LEGION_BLUEPRINT`, `LEGION_NO_SQUEEZE`, `LEGION_DECIDE_BACKEND`, `LEGION_LANE`.

## Shape: managed-repository example

RightKit's gate and RustRight's broker are the only definition of done. Angle-bracket values are this host's enrollment and the repository's own paths.

```json
{
  "verify": {
    "autodetect": false,
    "commands": [],
    "ignore": ["*.md", "docs/**", ".gate/**"]
  },
  "ladder": {
    "mode": "managed",
    "freshness_s": 86400,
    "R0": {"source": "verdict", "cmd": "gate preflight .", "verdict_file": "<verdict directory>/{commit}.json"},
    "R1": {"source": "seam"},
    "R2": {"source": "receipt"},
    "R3": {"source": "receipt", "cmd": "gate build . --workspace root", "ci_cmd": null}
  },
  "push": {"policy": "by_depth", "qualification": "local"},
  "receipt": {
    "verify_cmd": ["rustright", "verify-receipt", "--receipt", "{receipt}", "--public-key", "{public_key}", "--key-id", "{key_id}", "--host", "{host}", "--broker-digest", "{broker_digest}", "--nonce", "{nonce}", "--request-digest", "{request_digest}", "--job-id", "{job_id}"],
    "pins": {"public_key": "<hex>", "key_id": "<hex>", "host": "<host name>", "broker_digest": "<hex>"},
    "glob": "<receipt directory>/*.json"
  },
  "gate": {"raw_build_owner": "build-control-policy", "rules": []},
  "run_halt": {"scope": "repo_kind", "enforced_by": "legion"},
  "budget": {"dedupe": true, "dedupe_inputs": [], "dedupe_env": []},
  "signer": {"command": null, "mode": "unsigned"}
}
```

Autodetect is off. R0 is the gate's Class A verdict from `gate preflight`, read and not rerun. R3 is `gate build` through the broker, read as a receipt. Raw `cargo`, `xcodebuild` and `npm run build` are refused by `build-control-policy`, so `gate.rules` is empty; Legion records the event. The `cmd` entries are documentation: `legion verify` starts none of them.

## Shape: protected policy

Three classes of path are protected. Every path is normalized first (C04).

| Class | Paths | An edit tool or shell write by the agent |
| --- | --- | --- |
| Policy | `.legion/config.json`, `.legion/tasks/**`, `.legion/state/**`, `<git-common-dir>/legion/**`, `~/.legion/**` | `deny`, code `protected`, always, including when a mandatory module fails |
| Secrets and VCS | `edits.protect` | `deny`, code `protected` |
| Gate config | CI and lint config: `checks.GATE_PATH` (`.github/workflows/`, `.gitlab-ci.yml`, `.circleci/`, `.pre-commit-config.yaml`, `.husky/`, `lefthook.yml`, `.eslintrc*`, `eslint.config.*`, `ruff.toml`, `mypy.ini`, `tsconfig*.json`, `clippy.toml`, `deny.toml`, `pytest.ini`, `tox.ini`, and the other files of that pattern) | `allow` with a context note; `deny` when a mandatory module fails (C04) |

`.legion/tasks/<id>.json` is the committed projection of a task contract that `legion task` writes (defined here; C10-R09 lists tasks under `.legion/`). Its digest equals `tasks.criteria_digest`; `legion doctor` compares them.

The agent cannot loosen policy. Only the owner changes a protected key or file, through `legion guard config set <key> <json>` and `legion guard config unset <key>`, run from a terminal. A change is loosening unless it is strictly tighter by these rules (defined here):

- A boolean protected key changing from `true` to `false`, where `true` is the strict value.
- A list removing an entry (`gate.protected_branches`, `gate.rules`, `edits.protect`, `depth.critical_paths`, `run_halt.submit`), or `verify.ignore` gaining one.
- A number moving to the permissive side: `budget.dedupe_ttl_h`, `loops.repeat_n`, `loops.hard_stop_after`, `loops.task_nudge_n`, `loops.task_halt_n` and `ladder.freshness_s` and `approvals.ttl_s` increasing, except `budget.dedupe_ttl_h`, where decreasing loosens.
- An enum moving to the weaker value: `push.policy` `r3` to `by_depth`; `interrupt.policy` `none` to `minimal`; `ladder.mode` `managed` to `local`; `push.qualification` `local` to `ci`; `run_halt.enforced_by` `legion` to `check-app`; `gate.raw_build_owner` `legion` to `build-control-policy`; any change of a `ladder.*.source`.
- Any change to `receipt.pins`, `receipt.verify_cmd` or `signer.command`: trust moves to a different key or command.

Keys outside the protected set (`router`, `ports`, `squeeze`, `screen`, `compact`, `model_switch`, `decide`, `blueprint`, `seam`, `land`) are preferences. The agent still cannot write the file, and the owner changes them without a signature.

### Signer modes

The signer is an optional external command (`signer.command`). The core never verifies a signature itself; it runs the command and trusts its exit, so the core stays stdlib-only (C13 `verify_signature` returns a dict whose `ok` is true only when the command confirms).

`unsigned` (the default, until a signer is enrolled on the host):

- The rule-change actions below run only from the owner's terminal: standard input and output are a terminal, and the command is not run through an agent tool (C04 denies the agent's attempt).
- Every `session_start` says `rule changes unsigned`, in this line: `legion: rule changes unsigned (no signer is enrolled on this host; rule changes run only from the owner's terminal)`. `legion doctor` prints the same words.

`signed` (once a signer is enrolled on this host; the setting is per host, in `~/.legion/config.json`):

- An unsigned rule change is refused on that host, from a terminal too.
- Each rule-change action needs a signature over its action digest, and `legion guard` runs the signer to get it.
- Going back to `unsigned` is itself a rule change (`signer.unsign`) and needs a signature.
- `legion guard signer enroll` moves `unsigned` to `signed` only after one successful signing round trip with the configured command. Enrolling needs no signature, since none can yet be given.
- A `signed` mode whose `signer.command` is null or fails refuses every rule change (fail closed).

Signer protocol (defined here). The command receives one JSON object on standard input:

```json
{"v":1,"kind":"legion","request":"<request id>","action":"guard.unfreeze","action_digest":"<sha256 hex>","client":"legion:<repo_key>","expires_in":120}
```

It prints one JSON line and exits `0` only when the owner approved and the signer's engine verified the signature:

```json
{"ok":true,"signature":"<hex>","device":"<device id>","key":"<key id>","nonce":"<hex>","issued":1764844800,"expires":1764844860}
```

or `{"ok":false,"reason":"<text>"}` with a non-zero exit. Legion records the fields in `signatures` (C14).

What a signature must cover, taken from `approval_sig.rs` (wire format v1: UTF-8 lines joined by `\n`, no trailing newline; ECDSA P-256 over SHA-256, or RSA for Windows Hello):

```text
pulse.approval.v1
kind:legion
request:<request id>
action:<action digest>
client:legion:<repo_key>
device:<registered device id>
key:<key id>
nonce:<32 to 64 hex characters, fresh per signature>
issued:<unix seconds>
expires:<unix seconds>
```

- The request id binds the signature to one request.
- The action digest is the sha256 of the canonical JSON (sorted keys, no spaces) of `{"v":1,"action":"<action id>","repo_key":"<repo_key>","args":{...},"before":"<sha256 of the current value or null>","after":"<sha256 of the new value or null>"}`. It binds the exact change.
- The device and key identify the enrolled signer.
- The nonce is accepted once (`signatures.nonce` is unique); a replay is refused.
- `expires - issued` is at most 120 seconds, and `issued` may not be more than 60 seconds in the future.

The Legion approval kind does not exist in the crate yet. `approval_sig.rs` accepts the kinds `approve`, `unlock`, `enroll`, `revoke`, `recover`, `device` and `settings`; no `legion`. It needs a new approval kind in `rightkit-owner-approvals` and a new request type in Pulse (master v6, E11), both unbuilt and unapproved. A Windows Hello approval has never been measured on a real round trip. Until then `signed` mode cannot be enrolled with the real signer.

### Rule-change actions

These need the signer in `signed` mode, and the owner's terminal in `unsigned` mode:

| Action id | What |
| --- | --- |
| `config.loosen` | A loosening change to a protected key, by the rules above |
| `receipt.change` | Any change to `receipt.pins` or `receipt.verify_cmd` |
| `guard.unfreeze` | `legion guard unfreeze` |
| `guard.careful_off` | `legion guard careful off` |
| `guard.plan_off` | `legion guard plan off` |
| `guard.reset_failures` | `legion guard reset-failures [all]` (also clears a loop-guard halt, and releases a `run_halt` halt for the scope it names: the failed run's records are marked reset and later submissions are judged from the next result; defined here) |
| `task.amend` | `legion task amend` |
| `task.confirm` | `legion task confirm` |
| `task.close_force` | `legion task close --force` |
| `task.off` | `legion task off` |
| `task.replace` | `legion task new --replace` |
| `signer.unsign` | `signed` to `unsigned`, or a change of `signer.command` |
| `hooks.rollback` | `legion install git --rollback`, and uninstalling Legion's hooks |

Builds, runs, commits and pushes never need the signer. Neither do `legion guard approve` (a single-use approval of one destructive command, C04), `legion task intent`, `legion task after-failure`, tightening a key, or any preference key.

## Rules

- C08-R01. The config is the three-file merge above. A later file overrides an earlier one; lists are replaced.
- C08-R02. Every key has the type and default in the tables. A value of another type is invalid and ignored for that key, reported by `legion doctor`.
- C08-R03. A removed key, and any rerun waiver, is invalid. No environment variable, token in a command or flag buys a rerun (C10-R11).
- C08-R04. `ladder.mode` `managed` requires `ladder.R0.source` `verdict` with a `verdict_file`, and `receipt` as the source of R2 and R3. Anything else is invalid.
- C08-R05. `receipt.verify_cmd` is an argument vector with the placeholders above, run without a shell. `null` means no receipt verifies.
- C08-R06. `budget.expensive` has the built-in default when empty or absent.
- C08-R07. `run_halt.scope` is `repo_kind`. Any other value is invalid.
- C08-R08. With `run_halt.enforced_by` `check-app`, Legion records and sets the task `halted` and refuses nothing (C04-R28). The value is set only after the owner confirms the tool reports that it enforces the rule.
- C08-R09. `signer.mode` is `unsigned` or `signed`. In `unsigned` mode every `session_start` and `legion doctor` says `rule changes unsigned`.
- C08-R10. The policy files, the secrets and VCS paths, and every protected key are denied to the agent's edit tools and shell writes, on every platform (C04-R14).
- C08-R11. A signature covers the fields of the wire format above. The action digest binds the exact change; the nonce is accepted once; the lifetime is at most 120 seconds.
- C08-R12. A signature, once consumed, is never reused. `signatures.nonce` is unique.
- C08-R13. In `signed` mode an unsigned rule change is refused, and moving to `unsigned` needs a signature.
- C08-R14. The rule-change actions are exactly the list above. No build, run, commit or push is among them.
- C08-R15. A loosening change is one the rules above classify so. A tightening change, and a change to a preference key, needs no signature.
- C08-R16. `gate.rules` entries marked `owner: "build"` are skipped where `build-control-policy` owns raw-build refusal (C04-R32).
- C08-R17. `blueprint.enabled` is `false` by default and `blueprint.timeout_ms` is `2000`.
- C08-R18. In `signed` mode a change to a protected file made outside the signer is detected by a digest mismatch (`guards` row `config_digest`, C14) and reported at `session_start` and by `legion doctor`. It is not prevented.
- C08-R19. A command that produces the R0 verdict (`gate preflight`, or `ladder.R0.cmd`) is never a run submission, so Class A can always run, including after a failed run (C04-R27).
- C08-R20. `push.qualification` is `local` or `ci`. `ci` moves R3 from the push to delivery for L2 and L3 and changes nothing for L0 and L1. Moving from `local` to `ci` is a loosening change.
- C08-R21. `verify.autodetect` is `false` by default. `legion verify` starts a command marked `compiles` or matching `budget.expensive` in a local repository only when the repository's own file sets `ladder.mode` to `"local"`.
- C08-R22. (Reserved; defined here; Blueprint rev 2.1.) `conditions.source` is `null` or `"blueprint"`. With the source absent, or `lg.conditions_open` returning `None`, no rule of C05 changes.

## Amendment of 6 December 2026: the Go gate

Adrian approved the 6 December documents (`docs/plans/2026-12-06-legion-reform/`) as the shape Legion is changed to (Orthic-Labs/legion#159). Items are added here, dated and numbered; nothing above is rewritten. The old gate's commands stay recognised until cutover, so both gates are seen during qualification.

- 6D-1. Managed example for the Go gate: `"R0": {"source": "verdict", "cmd": "gate preflight ."}` and `"R3": {"source": "receipt", "cmd": "gate build . --workspace root"}`; `receipt.verify_cmd` is unchanged until the gate's item 2.
- 6D-2. `push.qualification` `ci` is confirmed for public repositories qualified by hosted CI (G8): `ladder.R3.ci_cmd` reports the `gate ci` workflow run for the pushed tree. `local` stays the default for private repositories.
- 6D-3. `run_halt.submit` additions sit beside the built-in `gate build` pattern of C04 6D-1.

## Amendment of 14 December 2026: the engineering foundation

Adrian approved decisions D1, D2 and D3 of `docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md` in chat on 14 December 2026. Items are added here, dated and numbered.

- 14D-1. The built-in `budget.expensive` has eight patterns. The Go pattern (`go build`, `go test -c`, `go test -o`) is removed: Go commands run directly (C04 14D-1). C08-R21 follows the list, so `legion verify` starts a Go command in a managed repository as it starts any other command that compiles nothing under Rust.
- 14D-2. `decide.local_only` is added (E14-19). With it on, the decision client refuses, before any connection, every backend but `systemone` at a loopback address (`127.0.0.0/8`, `::1`, `localhost`), refuses a request longer than `decide.long_context_chars` instead of moving it to `decide.long_backend`, ignores proxy settings and refuses a redirect or a dial to another host. In hook mode the refusal is a skip. The Go client implements it (`internal/decide/localonly.go`); the Python reference `lg.decide` sends nothing at all while the setting is on.

## Amendment of 15 December 2026: Cognition V1

Adrian approved the frozen scope of Cognition V1 (`docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, section 13) on 15 December 2026.

- 15D-1. `cognition.enabled` is added, default `true` (the row in the keys table). `false` switches off C04 items 15D-8 to 15D-14: the grounding line, the `plan_order` refusal and the plan-order stop finding, the list of unproven criteria in the verification reason, the carry-over at compaction, the subagent line and the `cognition` event rows. It does not switch off the failure event, the loop guard, the evidence entries or `legion verify`. It is an ordinary key: a repository or a user may set it, and no environment variable overrides it.
- 15D-2. Whether a slice's verify command is compile-dependent is read from `budget.expensive`, the same list the gate boundary uses (C05 15D-6). No new key.

## Amendment of 15 December 2026: repairs after the owner's review

Adrian reviewed head `b24b0073` (pull request 182) on 15 December 2026 and found the update part of the packaging specification (P11, E14-54) unfinished. The item below adds the settings it needs.

- 15R-1 (E14-54; C04 15R-4; C10 15R-12). Four keys are added under `update` (the rows in the keys table): `update.check`, `update.auto_apply`, `update.channel` and `update.pin`.
  - They are read from the user file `~/.legion/config.json` and from nowhere else. A repository's `.legion/config.json` may carry them, and they are ignored there: a repository must not be able to make a machine install software or change the release it follows. C08-R02 still lists them, because the five key tables carry every key.
  - `LEGION_UPDATE_CHECK` set to `0`, `off`, `false` or `no` turns the check off for that process. It cannot turn the check on, and there is no environment variable for `update.auto_apply`.
  - A value of the wrong type, a channel that is neither `stable` nor `development`, and a pin that is not a version are ignored, and the default applies.
  - `update.pin` is the version without a leading `v`; a leading `v` is accepted and dropped. With a pin set, `legion update` and the background check read release `v<pin>` and no other, and they install it even when it is older than the installed release. `--release`, `LEGION_VERSION`, `LEGION_RELEASE` and `--channel` on the command line come before the pin.
  - Proven by `internal/updatecheck/updatecheck_test.go` (the settings and their defaults) and `internal/legioncli/update_background_test.go` (the channel, the pin, automatic apply on and off).
- 15R-2 (E14-54; C04 15R-6; C10 15R-15). One key is added under `update`: `update.source`.
  - It is read from the user file `~/.legion/config.json` only, as the four keys of 15R-1 are, and is the only way to point the background check at another address: the background check reads no release address from the environment.
  - A value that is not an `https` address, or `http` on `localhost`, `127.0.0.0/8` or `::1`, or that carries a user name, a query or a fragment, is ignored and the default applies.
  - `legion setup status` shows it as `updateSettings.source` when it is set.
  - Proven by `internal/updatecheck/updatecheck_test.go` (`TestTheSourceIsHTTPSOrThisMachine`) and `internal/legioncli/update_background_test.go`.

## Not verified

- The Legion approval kind does not exist (above), so `signed` mode is untested against the real signer. The signer protocol here is Legion's side only; a test uses a stub command, which proves Legion's handling and nothing about Pulse.
- Whether an agent's Bash tool allocates a terminal. The "terminal only" test (standard input and output are a terminal) is a detection, and the hook's denial is the other half (C04). Not checked on any harness.
- The command and paths in the managed example. `gate preflight` and `gate build` are commands of the current gate; the verdict and receipt directories and the workspace ids are the repository's. The pins are the host's.
- That `run-batch.sh check-app` reports enforcement. It is unbuilt (master v6, E3); the switch is the owner's.
- Whether `~/.legion/` protection is enforceable for edits made through a harness that does not call the hook.
- The defaults of `depth.critical_paths`. The base plan lists categories, not globs.
- That Adrian accepts `push.qualification`. It is defined here, and it changes the plan's "CI counts as R3 for a push": with `ci`, a push needs R0 and the tree identity, and R3 gates delivery. Until he confirms, `local` is the only default.
- Whether the exclusion of `gate preflight` from run submissions matches how the gate and the broker treat a static check. It follows Adrian's standing order that Class A checks may always run; the gate contract was not run.
- Blueprint rev 2.1: `conditions.source` and the `blueprint.command` resolution are defined here. The pack names `membrane blueprint` and `pulse blueprint` commands, not a conditions endpoint or a mode switch.
- Nothing was run.

## Amendment of 22 December 2026: settings without effect

Follows owner decisions L6 to L9 (C04 22D). `gate.rules`, `gate.protected_branches`, `gate.raw_build_owner`, `run_halt.scope`, `run_halt.enforced_by` and `run_halt.submit` are accepted and decide nothing, so an existing configuration still loads. C08-R08 and C08-R16 no longer apply. `legion doctor` warns for each file that sets one: the rule belongs in the host's own permission settings (`settings.json`, `config.toml`). `gate.enabled`, `gate.require_verified_delivery` and `gate.secret_scan_on_commit` still govern git's own hooks.

The same holds for settings of parts that are gone or that the Go port never read: `gate.use_model`, `gate.deny_p`, `gate.ask_p`, `stop_verify.require_full`, `stop_verify.require_commands`, `budget.turn_calls`, `budget.dedupe`, `budget.dedupe_ttl_h`, `budget.dedupe_inputs`, `loops.repeat_n`, `loops.window`, `loops.hard_stop_after`, `ports.*`, `screen.flag_p`, `conditions.source` and `land.health_cmd`. They load and change nothing, and `legion doctor` says so. A test compares that list with the code.
