# C14: State store

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §10; `IMPLEMENTATION-PLAN.md` §3 (C14) and §4 (L01); the final plan (changes 3, 4, 7, 12); tightloop 1.2.0, read only (`lib/tl.py` state helpers, `hooks/pre_tool.py`, `hooks/loop_guard.py`, `hooks/bash_gate.py`); `engine/bins/legion-hook/src/words.rs` at `ee742afb`. C04 owns the behavior, C05 the records, C08 the keys, C13 the function names.

Lines marked "(defined here)" are not in a source. Lines marked "not verified" are open (see the end).

## Shape: stores

Runtime state is SQLite, opened by the Go store in `internal/state`. The Python `store.py`, which used Python's standard library, was retired on 18 December 2026. No locking code, no persistent process.

| Store | Path | Holds |
| --- | --- | --- |
| Repository | `<git-common-dir>/legion/state.db`, so every worktree and agent of the repository shares it. `lg.state_db(proj)` returns it | tasks, lifecycle, evidence, rungs, failures, approvals, findings, events, runs, run_records, signatures, guards, turns, loop_calls |
| User | `~/.legion/user.db` on every platform, Windows included. `lg.user_db()` returns it | orders, orders_seen, prompts, hook_errors, blueprint_events |

A directory that is not in a git repository uses `~/.legion/nogit/<first 16 hex of sha256 of the normalized path>/state.db` (defined here).

On every connection (defined here): `PRAGMA journal_mode=WAL`, `PRAGMA busy_timeout=5000`, `PRAGMA synchronous=NORMAL`, `PRAGMA foreign_keys=ON`. Writes run in `BEGIN IMMEDIATE`. The files are created with mode `0600` where the platform has one. Skills stay Markdown, configuration stays JSON, logs stay files.

A column named `*_json` holds canonical JSON text (sorted keys, no spaces). Times are integer Unix seconds. `repo_key` is defined in C05.

## Shape: repository DDL

```sql
CREATE TABLE schema_version (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL,
  applied_at INTEGER NOT NULL
);

CREATE TABLE tasks (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
  active INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0,1)),
  implicit INTEGER NOT NULL DEFAULT 0 CHECK (implicit IN (0,1)),
  criteria_json TEXT NOT NULL DEFAULT '[]',
  criteria_digest TEXT NOT NULL,
  scope_json TEXT NOT NULL DEFAULT '[]',
  depth INTEGER NOT NULL DEFAULT 0 CHECK (depth BETWEEN 0 AND 3),
  created_at INTEGER NOT NULL,
  closed_at INTEGER,
  closed_state TEXT
);
CREATE UNIQUE INDEX tasks_one_active ON tasks(active) WHERE active = 1;

CREATE TABLE evidence (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT NOT NULL REFERENCES tasks(id),
  revision TEXT NOT NULL,
  tree TEXT NOT NULL,
  criteria_digest TEXT NOT NULL,
  policy_digest TEXT NOT NULL,
  env_digest TEXT NOT NULL,
  highest_rung INTEGER NOT NULL DEFAULT -1 CHECK (highest_rung BETWEEN -1 AND 3),
  status TEXT NOT NULL,
  issuer TEXT NOT NULL CHECK (issuer IN ('legion','gate','broker','ci','self')),
  issuer_verified INTEGER NOT NULL CHECK (issuer_verified IN (0,1)),
  artifact_hash TEXT,
  ts INTEGER NOT NULL,
  freshness_s INTEGER NOT NULL,
  invalidated_at INTEGER
);
CREATE INDEX evidence_task ON evidence(task_id, id);
CREATE INDEX evidence_tree ON evidence(tree);

CREATE TABLE rungs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
  rung INTEGER NOT NULL CHECK (rung BETWEEN 0 AND 3),
  result TEXT NOT NULL CHECK (result IN ('pass','fail','blocked','not-run','pending')),
  reason TEXT,
  source TEXT NOT NULL CHECK (source IN ('command','verdict','receipt','ci','seam')),
  issuer TEXT NOT NULL CHECK (issuer IN ('legion','gate','broker','ci','self')),
  issuer_verified INTEGER NOT NULL CHECK (issuer_verified IN (0,1)),
  receipt_path TEXT,
  job_id TEXT,
  started_at INTEGER,
  ended_at INTEGER,
  UNIQUE (evidence_id, rung)
);

CREATE TABLE lifecycle_allowed (
  from_state TEXT,
  to_state TEXT NOT NULL
);
INSERT INTO lifecycle_allowed (from_state, to_state) VALUES
  (NULL,'active'),
  ('active','implemented'), ('active','verifying'), ('implemented','verifying'),
  ('verifying','verified'), ('verifying','awaiting-run'), ('verifying','failed'), ('verifying','blocked'), ('verifying','active'),
  ('awaiting-run','verified'), ('awaiting-run','failed'), ('awaiting-run','active'),
  ('implemented','active'),
  ('verified','active'), ('pending-acceptance','active'), ('failed','active'),
  ('active','blocked'), ('implemented','blocked'), ('awaiting-run','blocked'), ('failed','blocked'),
  ('active','halted'), ('implemented','halted'), ('verifying','halted'), ('awaiting-run','halted'), ('failed','halted'),
  ('halted','active'), ('blocked','active'),
  ('verified','pending-acceptance'), ('verified','complete'), ('pending-acceptance','complete');

CREATE TABLE lifecycle (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT NOT NULL REFERENCES tasks(id),
  from_state TEXT,
  to_state TEXT NOT NULL CHECK (to_state IN ('active','implemented','verifying','awaiting-run','verified','pending-acceptance','complete','failed','blocked','halted')),
  reason TEXT NOT NULL DEFAULT '',
  blocker TEXT,
  evidence_id INTEGER REFERENCES evidence(id),
  writer TEXT NOT NULL,
  ts INTEGER NOT NULL
);
CREATE INDEX lifecycle_task ON lifecycle(task_id, id);
CREATE VIEW lifecycle_now AS
  SELECT l.* FROM lifecycle l
  JOIN (SELECT task_id, MAX(id) AS mid FROM lifecycle GROUP BY task_id) m ON l.id = m.mid;
CREATE TRIGGER lifecycle_pair BEFORE INSERT ON lifecycle
WHEN NOT EXISTS (SELECT 1 FROM lifecycle_allowed a WHERE a.from_state IS NEW.from_state AND a.to_state = NEW.to_state)
BEGIN SELECT RAISE(ABORT, 'lifecycle transition refused'); END;
CREATE TRIGGER lifecycle_from BEFORE INSERT ON lifecycle
WHEN NEW.from_state IS NOT (SELECT to_state FROM lifecycle_now WHERE task_id = NEW.task_id)
BEGIN SELECT RAISE(ABORT, 'lifecycle from-state is not the current state'); END;
CREATE TRIGGER lifecycle_blocker BEFORE INSERT ON lifecycle
WHEN NEW.to_state = 'blocked' AND (NEW.blocker IS NULL OR NEW.blocker = '')
BEGIN SELECT RAISE(ABORT, 'blocked needs a named blocker'); END;

CREATE TABLE failures (
  task_key TEXT NOT NULL,
  sig TEXT NOT NULL,
  n INTEGER NOT NULL DEFAULT 1,
  sessions_json TEXT NOT NULL DEFAULT '[]',
  attempts_json TEXT NOT NULL DEFAULT '[]',
  sample TEXT NOT NULL DEFAULT '',
  first_ts INTEGER NOT NULL,
  last_ts INTEGER NOT NULL,
  PRIMARY KEY (task_key, sig)
);

CREATE TABLE approvals (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  key TEXT NOT NULL,
  action_digest TEXT NOT NULL,
  what TEXT NOT NULL,
  why TEXT NOT NULL DEFAULT '',
  harness TEXT NOT NULL,
  session TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('pending','approved','used','expired')),
  requested_at INTEGER NOT NULL,
  approved_at INTEGER,
  expires_at INTEGER,
  used_at INTEGER,
  CHECK (status <> 'used' OR used_at IS NOT NULL),
  CHECK (status NOT IN ('approved','used') OR expires_at IS NOT NULL)
);
CREATE UNIQUE INDEX approvals_open ON approvals(key) WHERE status IN ('pending','approved');

CREATE TABLE findings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT REFERENCES tasks(id),
  source TEXT NOT NULL CHECK (source IN ('oracle','sage','council')),
  tree TEXT NOT NULL,
  path TEXT NOT NULL,
  line INTEGER NOT NULL CHECK (line >= 1),
  anchor_hash TEXT NOT NULL,
  severity TEXT NOT NULL CHECK (severity IN ('blocker','major','minor','note')),
  message TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','withdrawn','fixed')),
  withdrawn_cite TEXT,
  created_at INTEGER NOT NULL,
  CHECK (status <> 'withdrawn' OR withdrawn_cite IS NOT NULL)
);
CREATE INDEX findings_task ON findings(task_id, status);

CREATE TABLE events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  kind TEXT NOT NULL,
  session TEXT,
  harness TEXT,
  task_id TEXT,
  data_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX events_kind ON events(kind, ts);

CREATE TABLE runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  repo_key TEXT NOT NULL,
  kind TEXT NOT NULL,
  job_id TEXT,
  dedupe_key TEXT NOT NULL,
  commit_sha TEXT,
  tree TEXT,
  status TEXT NOT NULL CHECK (status IN ('submitted','succeeded','failed','refused','cancelled','unknown')),
  exit_code INTEGER,
  signal TEXT,
  refusal_code TEXT,
  receipt_path TEXT,
  nonce TEXT,
  request_digest TEXT,
  source TEXT NOT NULL CHECK (source IN ('submission','result-line','receipt','broker-store')),
  session TEXT,
  submitted_at INTEGER NOT NULL,
  result_at INTEGER,
  outcome TEXT CHECK (outcome IS NULL OR outcome IN ('pass','code-failure','infrastructure','refused','cancelled')),
  reason TEXT
);
CREATE INDEX runs_scope ON runs(repo_key, kind, id);
CREATE INDEX runs_tree ON runs(tree);
CREATE INDEX runs_dedupe ON runs(dedupe_key);
CREATE UNIQUE INDEX runs_job ON runs(job_id) WHERE job_id IS NOT NULL;

CREATE TABLE run_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  type TEXT NOT NULL CHECK (type IN ('intent','after_failure','plan_failure')),
  repo_key TEXT NOT NULL,
  kind TEXT NOT NULL,
  task_id TEXT,
  run_id INTEGER REFERENCES runs(id),
  commit_sha TEXT,
  purpose TEXT CHECK (purpose IN ('compile','package','install','app-behaviour','cache')),
  predictions_json TEXT,
  issue TEXT,
  root_cause TEXT,
  class TEXT CHECK (class IN ('static','no-static-check')),
  static_check_id TEXT,
  no_static_class TEXT CHECK (no_static_class IN ('JOB_GAP','STOP','CACHE_MISS')),
  receipts_json TEXT,
  fix_commit TEXT,
  bp_signature_before TEXT,
  bp_signature_after TEXT,
  status TEXT NOT NULL CHECK (status IN ('open','accepted','rejected','consumed')),
  reject_reason TEXT,
  session TEXT,
  created_at INTEGER NOT NULL,
  resolved_at INTEGER,
  CHECK (type <> 'intent' OR (purpose IS NOT NULL AND commit_sha IS NOT NULL)),
  CHECK (type <> 'after_failure' OR (run_id IS NOT NULL AND issue IS NOT NULL AND root_cause IS NOT NULL AND class IS NOT NULL AND commit_sha IS NOT NULL)),
  CHECK (type <> 'after_failure' OR class <> 'static' OR static_check_id IS NOT NULL),
  CHECK (type <> 'after_failure' OR class <> 'no-static-check' OR (no_static_class IS NOT NULL AND receipts_json IS NOT NULL AND fix_commit IS NOT NULL)),
  CHECK (type <> 'plan_failure' OR (run_id IS NOT NULL AND static_check_id IS NOT NULL))
);
CREATE INDEX run_records_scope ON run_records(repo_key, kind, type, status);

CREATE TABLE signatures (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  request_id TEXT NOT NULL UNIQUE,
  action TEXT NOT NULL,
  action_digest TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('signer','terminal')),
  status TEXT NOT NULL CHECK (status IN ('requested','granted','refused','expired','consumed')),
  device TEXT,
  key_id TEXT,
  nonce TEXT UNIQUE,
  signature TEXT,
  issued_at INTEGER,
  expires_at INTEGER,
  consumed_at INTEGER,
  args_json TEXT NOT NULL DEFAULT '{}',
  created_at INTEGER NOT NULL,
  CHECK (mode <> 'signer' OR status NOT IN ('granted','consumed') OR (device IS NOT NULL AND key_id IS NOT NULL AND nonce IS NOT NULL AND signature IS NOT NULL AND issued_at IS NOT NULL AND expires_at IS NOT NULL AND expires_at - issued_at <= 120))
);

CREATE TABLE guards (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  set_by TEXT NOT NULL,
  ts INTEGER NOT NULL
);

CREATE TABLE turns (
  session TEXT NOT NULL,
  turn INTEGER NOT NULL,
  fp TEXT NOT NULL,
  head TEXT,
  files_json TEXT NOT NULL DEFAULT '{}',
  prompt TEXT NOT NULL DEFAULT '',
  reopened INTEGER NOT NULL DEFAULT 0 CHECK (reopened IN (0,1)),
  nudges INTEGER NOT NULL DEFAULT 0,
  last_nudge_seq INTEGER NOT NULL DEFAULT -99,
  turn_calls INTEGER NOT NULL DEFAULT 0,
  halted INTEGER NOT NULL DEFAULT 0 CHECK (halted IN (0,1)),
  task_nudged_json TEXT NOT NULL DEFAULT '[]',
  ts INTEGER NOT NULL,
  PRIMARY KEY (session, turn)
);

CREATE TABLE loop_calls (
  session TEXT NOT NULL,
  seq INTEGER NOT NULL,
  tool TEXT NOT NULL,
  input_hash TEXT NOT NULL,
  result_hash TEXT NOT NULL,
  err_sig TEXT,
  descr TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  PRIMARY KEY (session, seq)
);
```

`guards` keys (defined here): `freeze` (directory), `careful` (`on`), `plan` (path), `config_digest` (C08-R18). `lifecycle_allowed` holds exactly the pairs of C05's table, so the database refuses any other transition whichever module writes.

## Shape: user DDL

```sql
CREATE TABLE schema_version (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL,
  applied_at INTEGER NOT NULL
);

CREATE TABLE orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  t INTEGER NOT NULL,
  session TEXT NOT NULL,
  text TEXT NOT NULL CHECK (length(text) <= 2000),
  drop_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE orders_seen (
  session TEXT PRIMARY KEY,
  last_id INTEGER NOT NULL,
  ts INTEGER NOT NULL
);

CREATE TABLE prompts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  t INTEGER NOT NULL,
  session TEXT NOT NULL,
  cwd TEXT NOT NULL DEFAULT '',
  prompt TEXT NOT NULL
);
CREATE INDEX prompts_session ON prompts(session, id);

CREATE TABLE hook_errors (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  harness TEXT NOT NULL,
  event TEXT NOT NULL,
  module TEXT NOT NULL,
  repo TEXT,
  op_class TEXT NOT NULL,
  error TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('denied','allowed','unverified','lost'))
);
CREATE INDEX hook_errors_ts ON hook_errors(ts);

CREATE TABLE blueprint_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  session TEXT NOT NULL,
  harness TEXT NOT NULL,
  event TEXT NOT NULL CHECK (event IN ('session_start','subagent_start')),
  outcome TEXT NOT NULL CHECK (outcome IN ('injected','unavailable','disabled')),
  reason TEXT,
  block_id TEXT,
  repo_key TEXT,
  revision TEXT,
  stale_paths INTEGER,
  chars INTEGER
);
CREATE INDEX blueprint_session ON blueprint_events(session, ts);
```

`orders.drop_json` holds the ids a drop record removes; a row with a non-empty `drop_json` is a drop, not an order (`words.rs`). A live order is one no later drop names that applies to it: a drop written by the owner terminal `legion orders` or with no `repo` applies to any order; any other drop applies only to an order of its own `session` and `repo` (an order with no `repo` matches on session alone). `orders.repo` is the repository scope key (the git common dir's key, else the project path's key). Orders and drops are delivered and dropped only within their own session and repository. A typed prompt is kept in `prompts` only when it became an order or a drop record, cut to 2000 characters. `hook_errors.op_class` is C04's operation class (`read`, `recommend`, `squeeze`, `protected-edit`, `edit`, `build`, `destructive`, `verify`, `other`; defined here). `blueprint_events.block_id` is the 8 hex of the markers (C04); a row with outcome `unavailable` and reason `timeout`, `exit-nonzero` or `bad-output` is the session's negative cache. Pulse's use measure counts `block_id` against the queries it sees; Legion supplies the rows.

## Shape: migration

`schema_version` holds one row. `store.py`, retired on 18 December 2026, was the only code that opened a database and carried `MIGRATIONS`, a map from version number to DDL text; the Go store (`internal/state/store.go`, `repo_schema.go`, `user_schema.go`) now does. Version `1` is the DDL above.

1. On open, read `version` (0 when the table is absent).
2. Equal to the latest: proceed.
3. Newer than the latest: open with `PRAGMA query_only=ON`, record `schema-newer` in `hook_errors`, and write nothing. Never downgrade.
4. Older: `BEGIN IMMEDIATE`, read `version` again (another process may have migrated while this one waited), apply each missing migration in order, `UPDATE schema_version` after each, `COMMIT`. A failure rolls back to the old version and is a hook error.
5. In 1.0.x a migration only adds: `CREATE TABLE`, `CREATE INDEX`, `ALTER TABLE ... ADD COLUMN` with a default. Nothing is dropped or renamed.

Retention (defined here): at `session_start`, `events`, `loop_calls`, `turns` and `prompts` older than 30 days are deleted. `runs`, `run_records`, `signatures`, `evidence`, `rungs`, `findings`, `failures` and `orders` are never deleted by retention; `failures` is read with the `loops.task_ttl_h` window.

## Shape: writers

`store.py` (retired on 18 December 2026; successor `internal/state/writers.go`) takes a writer name on every write and refuses a table that writer does not own. Reads are open to every module. The writer names are the module, CLI or core handler names of C04, C05 and C08.

| Table | May write |
| --- | --- |
| `schema_version` | migrations of `internal/state` (`store.py`, retired on 18 December 2026) |
| `tasks` | `legion task`; `stop_verify` (the implicit task, and `depth`); `edit_guard` (`depth`, at the first edit) |
| `lifecycle` | `legion task`, `legion verify`, `stop_verify`, `post_tool` handlers that invalidate evidence, `loop_guard`, `run_halt`, `record_turn` (`blocked` to `active`), `legion guard` (failure reset) |
| `evidence`, `rungs` | `legion verify` |
| `failures` | `loop_guard`; `legion guard` (delete, on a failure reset) |
| `approvals` | the `pre_tool` dispatcher (`pending`, `used`); `legion guard` (`approved`); `legion verify` (a `pending` row with `what` `tier3`; reserved, defined here, Blueprint rev 2.1) |
| `findings` | `legion task` (`finding add`, `finding withdraw`, as C05 lists them; sources `oracle`, `sage`, `council`; defined here) |
| `events` | every module, through `lg.record_event` (append only) |
| `runs` | `run_halt` (the recorder, at `pre_tool`, `post_tool` and `prompt`, and `lg.broker_result` when it called the broker's store, all under that writer) |
| `run_records` | `legion task` (`intent`, `after-failure`, as `open`); `run_halt` (`accepted`, `rejected`, `consumed`, and `plan_failure` rows). `legion task after-failure` calls `run_halt`'s verifier in-process and that call writes under the writer name `run_halt`, so the record is accepted or rejected at once |
| `signatures` | `legion guard`, `legion task` |
| `guards` | `legion guard` |
| `turns` | `record_turn` (create); `stop_arbiter` (`reopened`); `loop_guard` (counters) |
| `loop_calls` | `loop_guard` |
| `orders`, `orders_seen` | `orders`; `legion orders` (drop records) |
| `prompts` | `orders` |
| `hook_errors` | the dispatcher |
| `blueprint_events` | `blueprint_status` |

The agent writes no table directly. A shell command that writes to `state.db` or `user.db` is denied (C08).

`runs` statuses (defined here): `submitted` (inserted at the `pre_tool` allow of a submission), `succeeded`, `failed`, `cancelled`, `unknown`, and `refused`. `refused` means the broker or the check app refused the request and printed a code (`RK_*` or another refusal code; C04). Legion's own denials, `run_halt` and `dedupe`, are never `runs` rows: they are `events` rows only (kinds `run_halt_deny` and `dedupe_deny`), so a denial cannot start the dedupe window.

`lg.broker_result(proj, kind)` (C13) reads `runs` first: the newest row of the repository and kind whose `status` is `succeeded`, `failed` or `refused`; `submitted`, `cancelled` and `unknown` rows are skipped. When a `submitted` row has no result and is newer than that row, it then consults the broker's own durable store once (C04, run_halt step 2): `rustright status <job_id>` for a row that has a `job_id`, else one `rustright list`, filtered to the row's commit. A terminal answer is written to that `runs` row with `source` `broker-store` and read back; there is no polling and no second read. `succeeded` returns `{"result":"pass",...}`; `failed` and `refused` return `{"result":"fail",...}`, with `commit`, `job_id`, `tree`, `receipt` and `code` where the row has them.

Example, the read `run_halt` makes once at a submission:

```sql
SELECT id, status, commit_sha, job_id FROM runs
WHERE repo_key = ? AND kind = ? AND status IN ('succeeded','failed','refused')
ORDER BY id DESC LIMIT 1;
```

Example, a refused transition (a `verified` task cannot go to `failed`):

```sql
INSERT INTO lifecycle (task_id, from_state, to_state, writer, ts)
VALUES ('20261204-1030-fix-parser', 'verified', 'failed', 'legion verify', 1764844800);
```

The trigger `lifecycle_pair` raises `lifecycle transition refused`.

## Rules

- C14-R01. The repository store is `<git-common-dir>/legion/state.db` and the user store is `~/.legion/user.db`, on every platform.
- C14-R02. Every connection sets WAL, `busy_timeout=5000`, `synchronous=NORMAL` and `foreign_keys=ON`. Writes use `BEGIN IMMEDIATE`.
- C14-R03. A write that cannot take the lock within the event's deadline (C04) is a module failure and follows the failure table. No module retries in a loop.
- C14-R04. The DDL above is schema version 1. `store.py` (retired on 18 December 2026; successor `internal/state`) creates it from nothing and migrates an older database in one transaction.
- C14-R05. A database with a newer version than the code is opened read-only and never written or downgraded.
- C14-R06. A migration in 1.0.x only adds.
- C14-R07. At most one task has `active = 1`.
- C14-R08. The database refuses a lifecycle row whose pair is not in `lifecycle_allowed`, whose `from_state` is not the task's current state, or that enters `blocked` without a blocker.
- C14-R09. An approval is single use. `pending` goes to `approved` and `approved` to `used`; a `used` or `expired` row is never reused. At most one open row per `key`. `expires_at` is set when it is approved (`approvals.ttl_s`).
- C14-R10. A `signer` signature row in state `granted` or `consumed` has its device, key, nonce, signature and times, and `expires_at - issued_at` at most 120. `nonce` and `request_id` are unique, so a signature is accepted once.
- C14-R11. An after-failure record has an issue, a root cause, a class and a failed commit, a scan id when the class is `static`, and a no-static class, receipts and a fix commit when it is `no-static-check`. An intent has a purpose and a commit. The database refuses a row that lacks them.
- C14-R12. A finding is withdrawn only with a citation (`withdrawn_cite`).
- C14-R13. Only the writers in the table write a table. `store.py` (retired on 18 December 2026; successor `internal/state/writers.go`) refuses another writer's write.
- C14-R14. `lg.broker_result` reads `runs`, skips `submitted`, `cancelled` and `unknown` rows, and when a `submitted` row has no result it makes one read of the broker's store (`rustright status <job_id>` or `rustright list`) and records what it finds. It never polls.
- C14-R18. `runs.status` `refused` means a broker or check-app refusal that printed a code. Legion's own `run_halt` and `dedupe` denials are `events` rows and are never `runs` rows.
- C14-R15. Standing orders and prompt records are stored only in the user database, never in the repository store.
- C14-R16. Retention deletes `events`, `loop_calls`, `turns` and `prompts` older than 30 days, and no other table.
- C14-R17. A migration from an empty database and a migration from a version-1 fixture produce the same schema text in `sqlite_master`.

## Amendment of 6 December 2026: the Go gate

Adrian approved the 6 December documents (`docs/plans/2026-12-06-legion-reform/`) as the shape Legion is changed to (Orthic-Labs/legion#159). Items are added here, dated and numbered; nothing above is rewritten. The old gate's commands stay recognised until cutover, so both gates are seen during qualification.

- 6D-1. `runs` gains `outcome` (`pass`, `code-failure`, `infrastructure`, `refused`, `cancelled`, or null for old rows) and `reason`. An existing store gains them when it is opened, without a new schema version, so an older installed copy of Legion that shares the store keeps reading and writing it; a new store has them from the DDL above.
- 6D-2. The Go gate's infrastructure failure is `status` `failed` with `outcome` `infrastructure`, not a new status, so the status check of version 1 holds. A row read from the gate's result file has `source` `broker-store`: the result file is the gate's store.

## Amendment of 15 December 2026: Cognition V1

Adrian approved the frozen scope of Cognition V1 (`docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, section 13) on 15 December 2026. Items are added here, dated and numbered; nothing above is rewritten.

- 15D-1 (E14-38). The repository store gains one table, a child of `evidence`:

  ```sql
  CREATE TABLE IF NOT EXISTS evidence_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    evidence_id INTEGER REFERENCES evidence(id) ON DELETE CASCADE,
    owner TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('criterion','slice')),
    entry TEXT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN ('baseline','verify')),
    command_sha TEXT NOT NULL,
    result TEXT NOT NULL CHECK (result IN ('pass','fail','blocked','not-run')),
    exit_code INTEGER,
    reason TEXT,
    inputs_sha TEXT NOT NULL,
    issuer TEXT NOT NULL CHECK (issuer IN ('legion','gate','broker','ci','self')),
    expected_fail INTEGER NOT NULL DEFAULT 0 CHECK (expected_fail IN (0,1)),
    stale_at INTEGER,
    ts INTEGER NOT NULL
  );
  CREATE INDEX IF NOT EXISTS evidence_entries_entry ON evidence_entries(kind, owner, entry, id);
  ```

  `evidence_id` is null for a baseline row and for a slice row, which belong to no evidence record. Like `runs.outcome` (6D-1) the table is created when a store is opened, without a new schema version, so an older installed copy that shares the store keeps working. The Go store (`internal/state/repo_schema.go`) creates it; the Python store (`core/lib/store.py`) did too until its retirement on 18 December 2026.
- 15D-2. Writers of `evidence_entries`: `legion verify` (inserts), `post_tool` and `legion guard` (set `stale_at` only). The allow-list in `internal/state/writers.go` carries the three names; the Python allow-list in `core/lib/store.py` carried the same three until its retirement on 18 December 2026.
- 15D-3 (E14-41). A Cognition intervention is an `events` row of kind `cognition` (C04 15D-8). No table and no column is added for it.

## Not verified

- The SQLite version on either host. The DDL uses partial indexes (3.8), triggers and views, and avoids `STRICT` (3.37) and upsert (3.24). Python 3.9's bundled SQLite was not checked (retired on 18 December 2026: no Python opens the store).
- WAL mode on the Dell's volume. Not tested.
- Contention. `busy_timeout=5000` equals the `pre_tool` edit hook's 5 second timeout (C04 wiring), and the dispatcher's deadline is one second less, so under a lock the dispatcher's deadline fires first and the failure table applies. No contention was measured, and the pair is a conflict to settle if it occurs.
- Blueprint rev 2.1: `bp_signature_before`, `bp_signature_after` and the `tier3` approval row are reserved and written by nothing in 1.0.1.
- That the git common directory is writable by every agent and worktree. Under a sandbox that forbids writes to `.git/`, the store falls back to a module failure.
- The `op_class` values and the `lifecycle_allowed` seed were checked against C05's table by reading, not by a test.
- That the DDL parses on the SQLite of both hosts. It was parsed once in memory on the author's host (SQLite 3.53.4), with the lifecycle transitions of this contract inserted; no host's own Python was used (the Python store was retired on 18 December 2026).
- The `rustright status` and `rustright list` output shape: the RESULT event's `id`, `status` and `exitCode` were read in `cli.rs` tests, not run against a broker.
