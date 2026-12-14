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

def _runs_outcome(con):
    have = set(r[1] for r in con.execute("PRAGMA table_info(runs)"))
    for name, ddl in (("outcome", "outcome TEXT CHECK (outcome IS NULL OR outcome IN ('pass','code-failure','infrastructure','refused','cancelled'))"), ("reason", "reason TEXT")):
        if name not in have:
            try:
                con.execute("ALTER TABLE runs ADD COLUMN " + ddl)
            except sqlite3.OperationalError as exc:
                if "duplicate column" not in str(exc):
                    raise


ENTRIES_DDL = """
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
"""


def _evidence_entries(con):
    for stmt in ENTRIES_DDL.split(";"):
        if stmt.strip():
            con.execute(stmt)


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
    "evidence_entries": {"lg-verify", "post_tool", "lg-guard"},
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


MEMO = {"on": False, "git": {}, "wt": {}, "disk": {}, "idx": {}}
MEMO_VERBS = frozenset(["rev-parse", "symbolic-ref", "ls-files", "diff", "merge-base", "rev-list", "status", "ls-tree", "show-ref", "log"])
CACHED_VERBS = ("diff", "ls-files", "status", "merge-base", "rev-list", "log")
RACY_NS = 2000000000
ITEM_LIMIT = 262144
IMM_LIMIT = 300
PLAIN = re.compile(r"^[A-Za-z0-9_./+,=@%^~-]+$")


def enable_memo():
    first = not MEMO["on"]
    MEMO["on"] = True
    MEMO["git"].clear()
    MEMO["wt"].clear()
    MEMO["disk"].clear()
    MEMO["idx"].clear()
    if first:
        import atexit
        atexit.register(flush_cache)


def _stat_token(path):
    try:
        s = os.stat(path)
    except OSError:
        return "-"
    return "%d:%d" % (s.st_size, s.st_mtime_ns)


def _decode(raw):
    return raw.decode("utf-8", "replace")


def _code_token():
    token = MEMO.get("code")
    if token is None:
        here = os.path.dirname(os.path.abspath(__file__))
        parts = []
        try:
            names = sorted(n for n in os.listdir(here) if n.endswith(".py"))
        except OSError:
            names = []
        for n in names:
            parts.append(n + _stat_token(os.path.join(here, n)))
        parts.append(_stat_token(os.path.join(here, "..", "router", "classify.py")))
        token = hashlib.sha1("|".join(parts).encode("utf-8")).hexdigest()
        MEMO["code"] = token
    return token


def wt_state(cwd):
    memo = MEMO["wt"]
    if cwd in memo:
        return memo[cwd]
    state = None
    try:
        state = _wt_build(cwd)
    except (OSError, ValueError, subprocess.SubprocessError):
        state = None
    memo[cwd] = state
    return state


def _wt_build(cwd):
    facts = repo_facts(cwd)
    if not facts or slash(os.path.realpath(cwd)) != facts["top"]:
        return None
    r = subprocess.run(["git", "--no-optional-locks", "status", "--porcelain=v2", "--branch", "-z", "--no-renames", "--untracked-files=all"],
                       cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=15, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    if r.returncode != 0:
        return None
    raw = r.stdout
    tracked, untracked, head = [], [], ""
    for rec in raw.split(b"\0"):
        if not rec:
            continue
        kind = rec[:1]
        if rec.startswith(b"# branch.oid "):
            head = _decode(rec[13:])
        elif kind == b"1":
            f = rec.split(b" ", 8)
            tracked.append((_decode(f[1]), _decode(f[8])))
        elif kind == b"u":
            f = rec.split(b" ", 10)
            tracked.append(("UU", _decode(f[10])))
        elif kind == b"?":
            untracked.append(_decode(rec[2:]))
        elif kind == b"2":
            return None
    now = time.time_ns()
    h = hashlib.sha1()
    h.update(raw)
    h.update(_code_token().encode("utf-8"))
    racy = False
    top = facts["top"]
    for path in sorted(set(p for _, p in tracked) | set(untracked)):
        try:
            s = os.lstat(os.path.join(top, path))
            token = "%d:%d" % (s.st_size, s.st_mtime_ns)
            if now - s.st_mtime_ns < RACY_NS:
                racy = True
        except OSError:
            token = "-"
        h.update(("\0" + path + "\0" + token).encode("utf-8", "replace"))
    common = facts["common"]
    for extra in (facts["index"], os.path.join(common, "config"), os.path.join(common, "packed-refs"), os.path.join(common, "info", "exclude")):
        h.update(("\0" + _stat_token(extra)).encode("utf-8"))
    return {"key": h.hexdigest(), "racy": racy, "tracked": sorted(tracked, key=lambda e: e[1]), "untracked": sorted(untracked),
            "head": head if _is_sha(head) else facts["head"], "top": top, "common": common, "index": facts["index"]}


def _cache_path(state):
    return os.path.join(state["common"], "legion", "gitcache.json")


def _disk(state):
    path = _cache_path(state)
    data = MEMO["disk"].get(path)
    if data is None:
        data = {"key": "", "items": {}, "imm": {}, "dirty": False}
        text = _read_file(path)
        if text:
            try:
                loaded = json.loads(text)
                if isinstance(loaded, dict):
                    data["key"] = str(loaded.get("key") or "")
                    data["items"] = loaded.get("items") if isinstance(loaded.get("items"), dict) else {}
                    data["imm"] = loaded.get("imm") if isinstance(loaded.get("imm"), dict) else {}
            except ValueError:
                pass
        MEMO["disk"][path] = data
    if data["key"] != state["key"]:
        data["key"] = state["key"]
        data["items"] = {}
        data["dirty"] = True
    return data


def flush_cache():
    for path, data in list(MEMO["disk"].items()):
        if not data.get("dirty"):
            continue
        tmp = "%s.%d" % (path, os.getpid())
        try:
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(tmp, "w", encoding="utf-8") as f:
                json.dump({"key": data["key"], "items": data["items"], "imm": data["imm"]}, f)
            os.replace(tmp, path)
            data["dirty"] = False
        except (OSError, ValueError):
            try:
                os.remove(tmp)
            except OSError:
                pass


def wt_cached(cwd, name, compute):
    state = wt_state(cwd) if MEMO["on"] else None
    if state is None or state["racy"]:
        return compute()
    data = _disk(state)
    key = "x:" + name
    if key in data["items"]:
        return data["items"][key]
    value = compute()
    if value:
        try:
            if len(json.dumps(value)) <= ITEM_LIMIT:
                data["items"][key] = value
                data["dirty"] = True
        except (TypeError, ValueError):
            pass
    return value


def _resolve_any(state, name):
    if _is_sha(name):
        return name
    if name == "HEAD":
        return state["head"]
    for prefix in ("refs/heads/", "refs/remotes/", "refs/tags/", ""):
        sha = resolve_ref(state["common"], prefix + name)
        if sha:
            return sha
    return ""


def _imm_key(state, args):
    parts = [args[0]]
    for a in args[1:]:
        if a.startswith("-"):
            parts.append(a)
            continue
        for tok in re.split(r"(\.{2,3})", a):
            if not tok or re.fullmatch(r"\.{2,3}", tok):
                parts.append(tok)
                continue
            sha = _resolve_any(state, tok)
            if not sha:
                return None
            parts.append(sha)
    return "\0".join(parts)


def _index_files(state):
    key = (state["common"], _stat_token(state["index"]))
    if key in MEMO["idx"]:
        return MEMO["idx"][key]
    files = None
    if not state["racy"]:
        stored = _disk(state)["items"].get("i:files")
        if stored is not None:
            files = [f for f in stored.split("\0") if f]
    if files is None:
        r = subprocess.run(["git", "ls-files", "-z"], cwd=state["top"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        files = [_decode(f) for f in r.stdout.split(b"\0") if f] if r.returncode == 0 else None
        if files is not None and not state["racy"]:
            text = "\0".join(files)
            if len(text) <= ITEM_LIMIT:
                data = _disk(state)
                data["items"]["i:files"] = text
                data["dirty"] = True
    MEMO["idx"][key] = files
    return files


def _plain(paths):
    return all(PLAIN.match(p) for p in paths)


def _staged(state):
    return any(xy[0] != "." for xy, _ in state["tracked"])


def _v1_lines(state, untracked_all):
    paths = [p for _, p in state["tracked"]] + state["untracked"]
    if not _plain(paths):
        return None
    entries = ["%s %s" % (xy.replace(".", " "), p) for xy, p in state["tracked"]]
    if untracked_all:
        return entries + ["?? " + p for p in state["untracked"]]
    files = _index_files(state)
    if files is None:
        return None
    dirs = set()
    for f in files:
        i = f.rfind("/")
        while i > 0:
            d = f[:i]
            if d in dirs:
                break
            dirs.add(d)
            i = d.rfind("/")
    seen = []
    shown = set()
    for p in state["untracked"]:
        parts = p.split("/")
        shown_path = p
        for i in range(1, len(parts)):
            if "/".join(parts[:i]) not in dirs:
                shown_path = "/".join(parts[:i]) + "/"
                break
        if shown_path not in shown:
            shown.add(shown_path)
            seen.append(shown_path)
    return entries + ["?? " + p for p in seen]


def _derive(state, args):
    verb = args[0]
    rest = list(args[1:])
    if verb == "ls-files" and rest == ["--others", "--exclude-standard"]:
        if not _plain(state["untracked"]):
            return None
        return "".join(p + "\n" for p in state["untracked"])
    if verb == "ls-files" and rest == ["-co", "--exclude-standard", "-z"]:
        files = _index_files(state)
        if files is None:
            return None
        return "".join(p + "\0" for p in state["untracked"] + files)
    if verb == "diff" and len(rest) == 2 and rest[0] == "--name-only" and not rest[1].startswith("-"):
        if _staged(state):
            return None
        names = set(p for _, p in state["tracked"])
        target = _resolve_any(state, rest[1])
        if not target:
            return None
        if target != state["head"]:
            between = git_run(["diff", "--name-only", target, state["head"]], state["top"], timeout=30)
            if between is None:
                return None
            names.update(n for n in between.splitlines() if n)
        if not _plain(names):
            return None
        return "".join(p + "\n" for p in sorted(names))
    if verb == "status" and rest in (["--porcelain", "--untracked-files=all"], ["--porcelain=v1", "--untracked-files=all"]):
        lines = _v1_lines(state, True)
        return None if lines is None else "".join(x + "\n" for x in lines)
    if verb == "status" and rest in (["--porcelain"], ["--porcelain", "--untracked-files=normal"], ["--porcelain=v1"]):
        lines = _v1_lines(state, False)
        return None if lines is None else "".join(x + "\n" for x in lines)
    if verb == "status" and rest in (["--porcelain=v1", "-z", "--untracked-files=all"], ["--porcelain", "-z", "--untracked-files=all"]):
        entries = ["%s %s" % (xy.replace(".", " "), p) for xy, p in state["tracked"]] + ["?? " + p for p in state["untracked"]]
        return "".join(x + "\0" for x in entries)
    return None


def _is_imm(args):
    if args[0] in ("merge-base", "rev-list", "log"):
        return True
    if args[0] == "diff" and "--" not in args:
        return len([a for a in args[1:] if not a.startswith("-")]) == 2
    return False


def _cached_git(args, cwd):
    verb = args[0]
    if verb not in CACHED_VERBS:
        return None, False
    state = wt_state(cwd)
    if state is None:
        return None, False
    if _is_imm(args):
        ikey = _imm_key(state, args)
        if ikey is None:
            return None, False
        imm = _disk(state)["imm"]
        if ikey in imm:
            return imm[ikey], True
        return None, False
    derived = _derive(state, args)
    if derived is not None:
        return derived, True
    if state["racy"]:
        return None, False
    items = _disk(state)["items"]
    key = "g:" + "\0".join(args)
    if key in items:
        return items[key], True
    return None, False


def _cache_store(args, cwd, out):
    if out is None or args[0] not in CACHED_VERBS:
        return
    state = wt_state(cwd)
    if state is None or len(out) > ITEM_LIMIT:
        return
    data = _disk(state)
    if _is_imm(args):
        ikey = _imm_key(state, args)
        if ikey is None:
            return
        if len(data["imm"]) >= IMM_LIMIT:
            data["imm"].clear()
        data["imm"][ikey] = out
    else:
        if state["racy"]:
            return
        data["items"]["g:" + "\0".join(args)] = out
    data["dirty"] = True


def _canon(args, cwd):
    if args[0] != "diff" or "--" in args:
        return args
    pos = [i for i in range(1, len(args)) if not args[i].startswith("-")]
    if len(pos) != 1 or not _is_sha(args[pos[0]]):
        return args
    state = wt_state(cwd)
    if state is not None and args[pos[0]] == state["head"]:
        out = list(args)
        out[pos[0]] = "HEAD"
        return out
    return args


def git_run(args, cwd, timeout=5):
    key = None
    if MEMO["on"] and args and args[0] in MEMO_VERBS:
        args = _canon(args, cwd)
        key = (cwd, tuple(args))
        if key in MEMO["git"]:
            return MEMO["git"][key]
        out, hit = _cached_git(args, cwd)
        if hit:
            MEMO["git"][key] = out
            return out
    try:
        r = subprocess.run(["git"] + list(args), cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except (OSError, ValueError, subprocess.SubprocessError):
        return None
    out = r.stdout.decode("utf-8", "replace") if r.returncode == 0 else None
    if key is not None:
        MEMO["git"][key] = out
        _cache_store(args, cwd, out)
    return out


def _read_file(path):
    try:
        with open(path, "rb") as f:
            return f.read().decode("utf-8", "replace")
    except OSError:
        return None


def _is_sha(text):
    return bool(text) and len(text) in (40, 64) and all(c in "0123456789abcdef" for c in text)


def resolve_ref(common, name, depth=0):
    if depth > 5:
        return ""
    text = _read_file(os.path.join(common, *name.split("/")))
    if text is not None:
        text = text.strip()
        if text.startswith("ref:"):
            return resolve_ref(common, text[4:].strip(), depth + 1)
        return text if _is_sha(text) else ""
    packed = _read_file(os.path.join(common, "packed-refs"))
    if packed:
        needle = " " + name
        for line in packed.splitlines():
            if line.endswith(needle) and not line.startswith(("#", "^")):
                sha = line.split(" ", 1)[0]
                return sha if _is_sha(sha) else ""
    return ""


def repo_facts(start):
    if os.environ.get("GIT_DIR") or os.environ.get("GIT_WORK_TREE") or os.environ.get("GIT_COMMON_DIR"):
        return None
    try:
        d = os.path.realpath(start)
    except (OSError, ValueError):
        return None
    while True:
        dotgit = os.path.join(d, ".git")
        gitdir = None
        if os.path.isdir(dotgit):
            gitdir = dotgit
        elif os.path.isfile(dotgit):
            text = _read_file(dotgit) or ""
            if text.startswith("gitdir:"):
                target = text[7:].strip()
                gitdir = target if os.path.isabs(target) else os.path.normpath(os.path.join(d, target))
        if gitdir and os.path.isfile(os.path.join(gitdir, "HEAD")):
            break
        parent = os.path.dirname(d)
        if parent == d:
            return None
        d = parent
    common = gitdir
    link = _read_file(os.path.join(gitdir, "commondir"))
    if link and link.strip():
        c = link.strip()
        common = os.path.normpath(c if os.path.isabs(c) else os.path.join(gitdir, c))
    if os.path.isdir(os.path.join(common, "reftable")):
        return None
    config = _read_file(os.path.join(common, "config")) or ""
    if "worktree" in config or "bare = true" in config or "objectformat" in config.lower():
        return None
    head_text = (_read_file(os.path.join(gitdir, "HEAD")) or "").strip()
    if head_text.startswith("ref:"):
        ref = head_text[4:].strip()
        branch = ref[len("refs/heads/"):] if ref.startswith("refs/heads/") else ref
        sha = resolve_ref(common, ref)
        if not sha:
            branch = ""
    else:
        sha = head_text if _is_sha(head_text) else ""
        branch = "HEAD" if sha else ""
    return {"top": slash(d), "gitdir": gitdir, "common": common, "index": os.path.join(gitdir, "index"), "head": sha, "branch": branch}


def toplevel(start):
    facts = repo_facts(start)
    if facts:
        return facts["top"]
    out = git_run(["rev-parse", "--show-toplevel"], start, timeout=2)
    return slash(out.strip()) if out and out.strip() else None


_COMMON_CACHE = {}


def git_common_dir(proj):
    if proj in _COMMON_CACHE:
        return _COMMON_CACHE[proj]
    facts = repo_facts(proj)
    common = ""
    if facts:
        common = os.path.normpath(facts["common"])
    else:
        out = git_run(["rev-parse", "--git-common-dir"], proj)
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
        elif kind == "repo":
            _runs_outcome(con)
            _evidence_entries(con)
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


def hook_error_repo(repo):
    if not repo:
        return repo
    try:
        return slash(os.path.realpath(repo))
    except (OSError, ValueError):
        return repo


def hook_error(harness, event, module, repo, op_class, error, outcome):
    row = (int(time.time()), harness or "-", event or "-", module or "-", hook_error_repo(repo), op_class or "other", str(error)[:2000], outcome)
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
