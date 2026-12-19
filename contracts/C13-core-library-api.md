# C13: Core library API

Retired on 18 December 2026: the Python core library `core/lib` (`lg.py` and `scaledown.py`) was deleted, and this contract describes that library as it was. Its function groups now live in Go: repository paths, config and the state database in `internal/state` (`ProjectRoot`, `GitCommonDir`, `CfgGet`, `UserDBPath`); `save_full_log` and `squeeze` in `internal/repoctx` (`SaveFullLog`, `Squeeze`); `decide` in `internal/decide` (`Decide`); the signer in `internal/lifecycle/signer.go` (`SignerMode`, `VerifySignature`); the ScaleDown client in `internal/scaledown` (`Classify`); the turn snapshot in `internal/hooks` (`livePromptRecordTurn`); `active_task` in `internal/lifecycle` (`Store.ActiveTask`); the rest in `internal/{hooks,state,evidence,ladder,lifecycle,repoctx,seam,scaledown,decide,lgtask}`. Each rule below states its successor, or that it was retired.

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `IMPLEMENTATION-PLAN.md` §3 (C13), `ARCHITECTURE.md` §10, §11, the final plan (changes 3, 7, 10; section 4 L04), the tightloop source read only (`lib/tl.py`, lines cited below), and `engine/bins/legion-hook/src/classify.rs`.

The module is `core/lib/lg.py`. Its port source is tightloop's `lib/tl.py`. The ScaleDown client is a separate module, `core/lib/scaledown.py`. Nothing here is run; the signatures are read from source.

Lines marked "(defined here)" are not in the base plan. Lines marked "not verified" are open.

## Shape: import style

Retired on 18 December 2026: the Python import by `sys.path.insert(0, <core/lib>)` and `import lg`, with no `__init__.py` or packages, and the Python 3.9 floor (`ARCHITECTURE.md` §3, §11). Go code imports the `internal/...` packages by module path.

## Shape: public names

| Name | Signature | Source | Status |
| --- | --- | --- | --- |
| `project_root` | `(cwd: str \| None = None) -> str` | `tl.py:114` `project_dir` | renamed |
| `git_common_dir` | `(proj: str \| None = None) -> str` | `tl.py:252` `common_git_dir` | renamed |
| `load_config` | `(proj: str \| None = None) -> dict` | `tl.py:154` | ported |
| `cfg_get` | `(cfg: dict, dotted: str, default=None)` | none | new (defined here: dotted-path lookup; returns `default` when any segment is missing) |
| `state_db` | `(proj: str \| None = None) -> str` | none | new (C14: path to the repository state database) |
| `user_db` | `() -> str` | none | new (C14: `~/.legion/user.db`) |
| `worktree_tree` | `(proj: str \| None = None, ignore: list \| None = None) -> str` | `tl.py:270` | ported |
| `worktree_fingerprint` | `(proj: str \| None = None, code_only: bool = True) -> str` | `tl.py:309` | ported |
| `save_full_log` | `(text: str, proj: str \| None = None, prefix: str = "bash") -> str` | `tl.py:632` | ported |
| `squeeze` | `(text: str, max_chars: int = 6000, head: int = 25, tail: int = 60) -> tuple[str, dict]` | `tl.py:543` | ported; the tuple return is from source (defined here) |
| `active_task` | `(proj: str \| None = None) -> dict` | `tl.py:435` | ported; the empty-case value is not verified |
| `record_event` | `(proj: str \| None, kind: str, data: dict) -> None` | `tl.py:181` `log_event(kind, proj, **data)` | renamed and changed to take `data` as a dict (defined here) |
| `decide` | `(state, questions: dict, *, timeout: float \| None = None, hook: bool = False, cfg: dict \| None = None, label: str = "") -> dict \| None` | `tl.py:795` `ask(state, questions, ...)` | renamed; see Shape: decide |
| `norm_path` | `(path: str, proj: str, *, real: bool = False) -> str` | none | new (defined here; `real=True` is step 9 of C04's path rules: it resolves the real path of an existing non-UNC target and raises `ValueError` when it leaves `proj`) |
| `resolve_python` | `() -> list[str]` | none | new (C10-R08); retired on 18 December 2026, no successor |
| `signer_mode` | `(cfg: dict) -> "unsigned" \| "signed"` | none | new (defined here) |
| `verify_signature` | `(action_digest: str, cfg: dict, *, action: str = "", request: str = "", client: str = "") -> dict` | none | new (defined here; the keyword arguments are the fields C08's signer protocol sends) |
| `broker_result` | `(proj: str, kind: str) -> dict \| None` | none | new (defined here) |
| `conditions_open` | `(proj: str, branch: str) -> dict \| None` | none | reserved (defined here; Blueprint rev 2.1): returns `None` in 1.0.1 (C05) |
| `record_turn` | `(event: dict, cfg: dict) -> None` | `tl.record_turn`, called from `prompt_router.py` | ported; owned by L01 (the turn snapshot at `prompt`, C04, C14 `turns`); the signature is not verified |

`lg.py` exposed exactly these names (retired on 18 December 2026; see the note at the top). Anything else was private, with a leading underscore.

## Shape: scaledown

`core/lib/scaledown.py` (retired on 18 December 2026; successor `Classify` in `internal/scaledown`) is a separate module, not part of `lg.py`. It exposed one function:

```python
scaledown.classify(labels: list[str], text: str) -> list[tuple[str, float]]
```

It is the ScaleDown Classify client, ported from `engine/bins/legion-hook/src/classify.rs` before L09 deletes that file (defined here; L04 owns the module). It returns one `(label, score)` tuple per label. It makes no decision: C07 decides what to do with the scores.

Host: not verified. The code calls `api.scaledown.xyz` (`classify.rs:23`, `tl.py:929`). ScaleDown's docs say `api.scaledown.ai` (`classify.rs:3`). The host is not settled here.

The key: not verified for Classify. The Python source reads `SCALEDOWN_API_KEY` or `DECISIONS_API_KEY` for its Decisions calls (`tl.py:932`).

## Shape: decide

Ported from tightloop's `ask(state, questions, ...)` at `lib/tl.py:795`, and renamed. The Python `decide` was retired on 18 December 2026; its successor is `Decide` in `internal/decide/decide.go`. Its real keyword arguments are `timeout`, `hook`, `cfg` and `label`. The backend is not a keyword: `ask` picks it from the config with `resolve_backend(cfg)`.

- `state`: a string, or any JSON-serializable object.
- `questions`: `{qid: question}`. Each question has a `type` (`choice`, `score` or `noul`) and, where used, `criteria` and `legend`.
- Returns `{qid: answer}` for each question whose answer normalizes, or `None`. An answer is a dict with `type` and its fields: `choice` and `p` for `choice`, `score`, `level` and `index` for `score`, and `p` for `noul`. Each also carries `probs` and `confidence` where the source sets them.
- With `hook=True`, it never raises. It returns `None` when no backend is configured, when the circuit breaker is open, on a failed request, and in shadow mode (`decide.shadow` true, C08, where a fresh answer is logged but not returned). tightloop's `decide.mode` is removed; `decide.shadow` is the only key `decide` reads.
- Outside hook mode, the same failures raise `DecideError`.
- `label` names the call in the usage log.

## Shape: signer

`signer_mode(cfg)` returns the value of C08's explicit `signer.mode` (`"unsigned"` or `"signed"`), and `"unsigned"` when the key is absent or invalid (defined here). The Python `signer_mode` was retired on 18 December 2026; its successor is `SignerMode` in `internal/lifecycle/signer.go`. A `signed` mode whose `signer.command` is null or does not work is still `signed`: it fails closed and never falls back to `unsigned`, so every rule change is refused (C08).

`verify_signature(action_digest, cfg, *, action, request, client)` runs the optional external signer with C08's protocol object on standard input and returns a dict, not a bool: `{"ok": bool, "device": str | None, "key": str | None, "nonce": str | None, "signature": str | None, "issued": int | None, "expires": int | None, "reason": str | None}`. `ok` is true only when the command exits `0` and its JSON reports `ok` true, and the other fields are the ones it printed. No signer, a failing command, bad output or an expired window gives `ok` false with a `reason` and every other field null (defined here: fail closed). The caller records `device`, `key`, `nonce` and `signature` in `signatures` (C14). The Python `verify_signature` was retired on 18 December 2026; its successor is `VerifySignature` in `internal/lifecycle/signer.go`.

## Shape: broker result

`broker_result(proj, kind)` (Python; retired on 18 December 2026, and no Go reader is named in this contract) returns the recorded result for the repository and run kind, or None when there is none (defined here). It reads the `runs` table (C14). When a `submitted` row of that repository and kind has no result, it also makes one read of the broker's own durable store: `rustright status <job_id>` for a row with a `job_id`, otherwise one `rustright list` filtered to the row's commit, with a deadline of 2000 ms, and records what it finds in `runs` with `source` `broker-store`. It never polls (C04, run_halt step 2). Its dict has at least:

```python
{"result": "pass" | "fail", "commit": "<sha>"}
```

Other keys are `job_id`, `tree`, `receipt` and `code` where the row has them (C14). A refusal, a signal or a non-zero exit is `"fail"`; a cancelled result is not returned. The broker store's output format is not verified.

## Rules

- C13-R01. Retired on 18 December 2026: the import with `sys.path.insert(0, <core/lib>)`, and the rule of no package and no `__init__.py`. Go code imports `internal/...` packages by module path.
- C13-R02. Retired on 18 December 2026: `lg.py` exposed exactly the public names above, and `scaledown.py` exposed only `classify`; underscore names were private. The Go successors are the exported names of the packages in the note at the top.
- C13-R03. Retired on 18 December 2026: the Python rule of the standard library only and no pip dependency. The Go successors are in the note at the top.
- C13-R04. Retired on 18 December 2026 as Python `norm_path`; the path rules are in `internal/hooks/edit_paths.go` (no Go function of that name). `norm_path` returned a repository-relative path with `/` separators on every platform. A path outside `proj` raises `ValueError` (defined here). With `real=True` it also raises when the existing target's real path is outside `proj`; a UNC path is never resolved.
- C13-R05. Retired on 18 December 2026: `resolve_python` tried `py -3`, `python`, `python3` in that order, returned the first that runs `-c ""`, and returned the argv prefix (C10-R08). No successor: the launchers run the installed Go binary with no interpreter.
- C13-R06. (Python names retired on 18 December 2026; successors `SignerMode` and `VerifySignature`, `internal/lifecycle/signer.go`.) `signer_mode` is C08's `signer.mode`, `unsigned` until a signer is enrolled on the host. `verify_signature` returns a dict with `ok` false in unsigned mode and on any failure; in `signed` mode with no working command it fails closed. Rule changes need the signer in signed mode, and run from the terminal in unsigned mode (final plan, change 7).
- C13-R07. (Python `scaledown.classify`, retired on 18 December 2026; successor `Classify` in `internal/scaledown`.) `scaledown.classify` is a client. It makes no routing decision, and no routine hook calls it. Its only caller is the commit classifier, the tool `legion decide` (C07-R07, C07-R14).
- C13-R08. (Python `broker_result`, retired on 18 December 2026.) `broker_result` is read once, when the next run is submitted (final plan, change 3). The read may include one read of the broker's store for a submitted row with no result; it never polls.
- C13-R09. Retired on 18 December 2026 as the Python `squeeze`; its successor is `Squeeze` in `internal/repoctx/squeeze.go`, which returns the text and `SqueezeStats`. The Python `squeeze` returned `(text, stats)`, and its stats dict was the one tightloop returns.
- C13-R10. A new file has no comment lines (C12-R02).

## Example

Retired on 18 December 2026: the Python example `lg.norm_path("engine\\crates\\x.rs", "/repo")`, which returned `engine/crates/x.rs` on Windows. It showed the separator rule only.

## Amendment of 6 December 2026: the Go gate

Adrian approved the 6 December documents (`docs/plans/2026-12-06-legion-reform/`) as the shape Legion is changed to (Orthic-Labs/legion#159). Items are added here, dated and numbered; nothing above is rewritten. The old gate's commands stay recognised until cutover, so both gates are seen during qualification.

- 6D-1. (Retired on 18 December 2026: the Python `lg.broker_result` and `lg.gate_outcome`; no Go successor is named in this contract.) `lg.broker_result(proj, kind)` returns `outcome` and `reason` when the row has them. For a `gate:` row with a job id, where `gate` is on `PATH`, its one read is `gate status <job> --json` in place of `rustright status`. `lg.gate_outcome(obj)` maps a gate reply or result to `{status, outcome, reason, job_id}`, or `None` while pending.

## Not verified

- Host: `api.scaledown.xyz` in code, `api.scaledown.ai` in docs. Host not verified.
- `active_task` returns for "no task": not read.
- The signer command. C08 owns it and the real signer's Legion approval kind does not exist (C08).
- The output of `rustright status <id>` and `rustright list`, and the broker's key names beyond the result line. They were read from `cli.rs` tests, not run.
- Blueprint rev 2.1: `conditions_open` is reserved and returns `None`; its real shape is not specified by the pack.
- The signature of `record_turn` (the Python `record_turn`, retired on 18 December 2026). `tl.record_turn` was not available to read; the shape here is defined here.
