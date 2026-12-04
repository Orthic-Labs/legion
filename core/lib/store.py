REPO_DDL = """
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
  result_at INTEGER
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
"""

USER_DDL = """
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
"""

import hashlib
import json
import os
import re
import sqlite3
import subprocess
import sys
import time

MIGRATIONS = {1: REPO_DDL}
USER_MIGRATIONS = {1: USER_DDL}

ANY = None
WRITERS = {
    "schema_version": {"store"},
    "tasks": {"lg-task", "stop_verify", "edit_guard"},
    "lifecycle": {"lg-task", "lg-verify", "stop_verify", "post_tool", "loop_guard", "run_halt", "record_turn", "lg-guard"},
    "lifecycle_allowed": {"store"},
    "evidence": {"lg-verify"},
    "rungs": {"lg-verify"},
    "failures": {"loop_guard", "lg-guard"},
    "approvals": {"pre_tool", "lg-guard", "lg-verify"},
    "findings": {"lg-task"},
    "events": ANY,
    "runs": {"run_halt"},
    "run_records": {"lg-task", "run_halt"},
    "signatures": {"lg-guard", "lg-task"},
    "guards": {"lg-guard"},
    "turns": {"record_turn", "stop_arbiter", "loop_guard"},
    "loop_calls": {"loop_guard"},
    "orders": {"orders", "lg-orders"},
    "orders_seen": {"orders", "lg-orders"},
    "prompts": {"orders"},
    "hook_errors": {"dispatcher"},
    "blueprint_events": {"blueprint_status"},
}
RETENTION_TABLES = ("events", "loop_calls", "turns", "prompts")
RETENTION_WRITER = "retention"
RETENTION_DAYS = 30

_WRITE_RE = re.compile(r"^\s*(?:INSERT(?:\s+OR\s+\w+)?\s+INTO|REPLACE\s+INTO|UPDATE(?:\s+OR\s+\w+)?|DELETE\s+FROM)\s+([A-Za-z_]\w*)", re.I)
_VERB_RE = re.compile(r"^\s*(\w+)", re.I)


class StoreError(Exception):
    pass


class WriterError(StoreError):
    pass


def canon(obj):
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def sha256(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def home():
    return os.path.expanduser("~")


def legion_home():
    return os.path.join(home(), ".legion")


def slash(path):
    return (path or "").replace("\\", "/")


def platform_name():
    if sys.platform == "win32":
        return "win32"
    if sys.platform == "darwin":
        return "darwin"
    return "linux"


def normalized_abs(path):
    p = slash(os.path.abspath(path)) if path else ""
    if platform_name() == "win32":
        m = re.match(r"^([A-Za-z]):", p)
        if m:
            p = m.group(1).lower() + p[1:]
    p = p.rstrip("/") or "/"
    if platform_name() in ("win32", "darwin"):
        p = p.lower()
    return p


def git_run(args, cwd, timeout=5):
    try:
        r = subprocess.run(["git"] + list(args), cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout)
    except (OSError, ValueError, subprocess.SubprocessError):
        return None
    if r.returncode != 0:
        return None
    return r.stdout.decode("utf-8", "replace")


_COMMON_CACHE = {}


def git_common_dir(proj):
    if proj in _COMMON_CACHE:
        return _COMMON_CACHE[proj]
    out = git_run(["rev-parse", "--git-common-dir"], proj)
    common = ""
    if out and out.strip():
        raw = out.strip()
        common = raw if os.path.isabs(raw) else os.path.join(proj, raw)
        common = os.path.normpath(common)
    _COMMON_CACHE[proj] = common
    return common


def repo_key(proj):
    common = git_common_dir(proj)
    if not common:
        return None
    return sha256(normalized_abs(common))[:16]


def repo_db_path(proj):
    common = git_common_dir(proj)
    if common:
        return os.path.join(common, "legion", "state.db")
    return os.path.join(legion_home(), "nogit", sha256(normalized_abs(proj))[:16], "state.db")


def user_db_path():
    return os.path.join(legion_home(), "user.db")


def _private_dir(path):
    try:
        os.makedirs(path, exist_ok=True)
    except OSError:
        raise StoreError("cannot create " + path)
    try:
        os.chmod(path, 0o700)
    except OSError:
        pass


def _touch_private(path):
    if os.path.exists(path):
        return
    try:
        fd = os.open(path, os.O_CREAT | os.O_RDWR, 0o600)
        os.close(fd)
    except OSError:
        pass


def _statements(ddl):
    buf = ""
    for line in ddl.splitlines(True):
        buf += line
        if sqlite3.complete_statement(buf):
            text = buf.strip()
            buf = ""
            if text:
                yield text
    if buf.strip():
        yield buf.strip()


def _version(con):
    try:
        row = con.execute("SELECT version FROM schema_version WHERE id = 1").fetchone()
    except sqlite3.Error:
        return 0
    return int(row[0]) if row else 0


class Store(object):
    def __init__(self, con, path, kind, newer=False):
        self.con = con
        self.path = path
        self.kind = kind
        self.newer = newer

    def rows(self, sql, args=()):
        return [dict(r) for r in self.con.execute(sql, args).fetchall()]

    def one(self, sql, args=()):
        row = self.con.execute(sql, args).fetchone()
        return dict(row) if row is not None else None

    def scalar(self, sql, args=(), default=None):
        row = self.con.execute(sql, args).fetchone()
        return row[0] if row is not None and row[0] is not None else default

    def _check(self, writer, sql):
        m = _WRITE_RE.match(sql)
        if m is None:
            if writer == "store":
                return
            verb = _VERB_RE.match(sql)
            raise WriterError("statement refused for writer %s: %s" % (writer, (verb.group(1) if verb else "")))
        table = m.group(1).lower()
        if table not in WRITERS:
            raise WriterError("unknown table " + table)
        allowed = WRITERS[table]
        if allowed is ANY:
            if sql.lstrip().upper().startswith("DELETE") and writer != RETENTION_WRITER:
                raise WriterError("%s may not delete from %s" % (writer, table))
            return
        if writer in allowed:
            return
        if writer == RETENTION_WRITER and table in RETENTION_TABLES and sql.lstrip().upper().startswith("DELETE"):
            return
        raise WriterError("%s may not write %s" % (writer, table))

    def execute(self, writer, sql, args=()):
        self._check(writer, sql)
        if self.newer:
            raise StoreError("database is newer than this code; opened read-only")
        self.con.execute("BEGIN IMMEDIATE")
        try:
            cur = self.con.execute(sql, args)
            last = cur.lastrowid
            count = cur.rowcount
            self.con.execute("COMMIT")
        except Exception:
            self._rollback()
            raise
        return last if last else count

    def transaction(self, writer):
        return _Tx(self, writer)

    def _rollback(self):
        try:
            self.con.execute("ROLLBACK")
        except sqlite3.Error:
            pass

    def close(self):
        try:
            self.con.close()
        except sqlite3.Error:
            pass


class _Tx(object):
    def __init__(self, store, writer):
        self.store = store
        self.writer = writer
        self.last = None

    def __enter__(self):
        if self.store.newer:
            raise StoreError("database is newer than this code; opened read-only")
        self.store.con.execute("BEGIN IMMEDIATE")
        return self

    def execute(self, sql, args=()):
        self.store._check(self.writer, sql)
        cur = self.store.con.execute(sql, args)
        self.last = cur.lastrowid
        return cur

    def rows(self, sql, args=()):
        return self.store.rows(sql, args)

    def one(self, sql, args=()):
        return self.store.one(sql, args)

    def scalar(self, sql, args=(), default=None):
        return self.store.scalar(sql, args, default)

    def __exit__(self, kind, value, trace):
        if kind is None:
            try:
                self.store.con.execute("COMMIT")
            except sqlite3.Error:
                self.store._rollback()
                raise
        else:
            self.store._rollback()
        return False


def _migrate(con, migrations):
    latest = max(migrations)
    version = _version(con)
    if version == latest:
        return "ok"
    if version > latest:
        return "newer"
    con.execute("BEGIN IMMEDIATE")
    try:
        version = _version(con)
        if version > latest:
            con.execute("ROLLBACK")
            return "newer"
        for target in sorted(migrations):
            if target <= version:
                continue
            for stmt in _statements(migrations[target]):
                con.execute(stmt)
            con.execute("INSERT OR REPLACE INTO schema_version (id, version, applied_at) VALUES (1, ?, ?)", (target, int(time.time())))
        con.execute("COMMIT")
    except Exception:
        try:
            con.execute("ROLLBACK")
        except sqlite3.Error:
            pass
        raise
    return "ok"


def _open(path, kind, migrations):
    _private_dir(os.path.dirname(path))
    _touch_private(path)
    con = sqlite3.connect(path, timeout=5.0, isolation_level=None)
    con.row_factory = sqlite3.Row
    try:
        con.execute("PRAGMA busy_timeout=5000")
        con.execute("PRAGMA journal_mode=WAL")
        con.execute("PRAGMA synchronous=NORMAL")
        con.execute("PRAGMA foreign_keys=ON")
        state = _migrate(con, migrations)
        newer = state == "newer"
        if newer:
            con.execute("PRAGMA query_only=ON")
    except Exception:
        con.close()
        raise
    return Store(con, path, kind, newer)


def open_repo(proj):
    store = _open(repo_db_path(proj), "repo", MIGRATIONS)
    if store.newer:
        hook_error("-", "-", "store", proj, "other", "schema-newer: " + store.path, "allowed")
    return store


def open_user():
    return _open(user_db_path(), "user", USER_MIGRATIONS)


def try_repo(proj):
    try:
        return open_repo(proj)
    except (sqlite3.Error, OSError, StoreError):
        return None


def existing_repo(proj):
    if not os.path.exists(repo_db_path(proj)):
        return None
    return try_repo(proj)


def try_user():
    try:
        return open_user()
    except (sqlite3.Error, OSError, StoreError):
        return None


def hook_error(harness, event, module, repo, op_class, error, outcome):
    row = (int(time.time()), harness or "-", event or "-", module or "-", repo, op_class or "other", str(error)[:2000], outcome)
    try:
        st = open_user()
    except Exception:
        _log_line("%s %s %s %s %s" % (row[0], module, event, op_class, str(error)[:300].replace("\n", " ")))
        return False
    try:
        if st.newer:
            return False
        st.execute("dispatcher", "INSERT INTO hook_errors (ts, harness, event, module, repo, op_class, error, outcome) VALUES (?, ?, ?, ?, ?, ?, ?, ?)", row)
        return True
    except Exception:
        _log_line("%s %s %s %s %s" % (row[0], module, event, op_class, str(error)[:300].replace("\n", " ")))
        return False
    finally:
        st.close()


def _log_line(text):
    try:
        _private_dir(legion_home())
        with open(os.path.join(legion_home(), "hook-errors.log"), "a", encoding="utf-8") as f:
            f.write(text + "\n")
    except OSError:
        pass


def append_event(proj, kind, data, session=None, harness=None, task_id=None):
    st = try_repo(proj)
    if st is None:
        return False
    try:
        if st.newer:
            return False
        st.execute("events", "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, ?, ?)", (int(time.time()), kind, session, harness, task_id, canon(data if data is not None else {})))
        return True
    except (sqlite3.Error, StoreError):
        return False
    finally:
        st.close()


def apply_retention(repo, user, now=None):
    cutoff = int(now if now is not None else time.time()) - RETENTION_DAYS * 86400
    spec = ((repo, "events", "ts"), (repo, "loop_calls", "ts"), (repo, "turns", "ts"), (user, "prompts", "t"))
    removed = 0
    for st, table, col in spec:
        if st is None or st.newer:
            continue
        try:
            removed += max(0, st.execute(RETENTION_WRITER, "DELETE FROM %s WHERE %s < ?" % (table, col), (cutoff,)))
        except (sqlite3.Error, StoreError):
            continue
    return removed
