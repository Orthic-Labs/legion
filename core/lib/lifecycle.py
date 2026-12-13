from __future__ import annotations

import contextlib
import hashlib
import json
import os
import re
import sqlite3
import sys
import time
import uuid

_HERE = os.path.dirname(os.path.abspath(__file__))
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

STATES = (
    "active", "implemented", "verifying", "awaiting-run", "verified",
    "pending-acceptance", "complete", "failed", "blocked", "halted",
)
STOPPABLE = ("blocked", "halted", "pending-acceptance", "awaiting-run", "verified", "complete")

TABLE = frozenset([
    (None, "active"),
    ("active", "implemented"),
    ("active", "verifying"), ("implemented", "verifying"),
    ("verifying", "verified"), ("verifying", "awaiting-run"), ("verifying", "failed"), ("verifying", "active"),
    ("active", "blocked"), ("implemented", "blocked"), ("verifying", "blocked"), ("awaiting-run", "blocked"),
    ("failed", "blocked"),
    ("awaiting-run", "verified"), ("awaiting-run", "failed"),
    ("implemented", "active"), ("awaiting-run", "active"), ("verified", "active"),
    ("pending-acceptance", "active"), ("halted", "active"), ("blocked", "active"), ("failed", "active"),
    ("active", "halted"), ("implemented", "halted"), ("verifying", "halted"), ("awaiting-run", "halted"),
    ("failed", "halted"),
    ("verified", "pending-acceptance"), ("verified", "complete"), ("pending-acceptance", "complete"),
])

SETTLE_VIA = ("active", "implemented", "verifying", "awaiting-run", "verified")

OWNERS = {
    "schema_version": ("store",),
    "tasks": ("lg-task", "stop_verify", "edit_guard"),
    "lifecycle": ("lg-task", "lg-verify", "stop_verify", "post_tool", "loop_guard", "run_halt", "record_turn",
                  "lg-guard"),
    "evidence": ("lg-verify",),
    "rungs": ("lg-verify",),
    "failures": ("loop_guard", "lg-guard"),
    "approvals": ("pre_tool", "lg-guard", "lg-verify"),
    "findings": ("lg-task",),
    "events": ("lg",),
    "runs": ("run_halt",),
    "run_records": ("lg-task", "run_halt"),
    "signatures": ("lg-guard", "lg-task"),
    "guards": ("lg-guard",),
    "turns": ("record_turn", "stop_arbiter", "loop_guard"),
    "loop_calls": ("loop_guard",),
}

OWNER_ACTIONS = {
    "task.confirm": "lg-task confirm",
    "task.amend": "lg-task amend",
    "task.close_force": "lg-task close --force",
    "task.off": "lg-task off",
    "task.replace": "lg-task new --replace",
}


class Refused(Exception):
    pass


class StoreError(Exception):
    pass


def _lg():
    import lg
    return lg


def canonical(obj) -> str:
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def sha256(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def criteria_digest(criteria) -> str:
    items = [{"id": c["id"], "text": c.get("text", ""), "cmd": c.get("cmd")}
             for c in sorted(criteria or [], key=lambda c: c["id"])]
    return sha256(canonical(items))


def allowed(frm, to) -> bool:
    return (frm, to) in TABLE


def route(frm, to):
    if frm == to:
        return []
    queue = [(frm, [])]
    seen = {frm}
    while queue:
        state, path = queue.pop(0)
        for a, b in sorted(TABLE, key=lambda p: (p[0] or "", p[1])):
            if a != state or b in seen:
                continue
            if b == to:
                return path + [b]
            if b in SETTLE_VIA:
                seen.add(b)
                queue.append((b, path + [b]))
    return None


def _has_schema(path: str) -> bool:
    con = sqlite3.connect(path)
    try:
        return con.execute("SELECT 1 FROM sqlite_master WHERE name = 'lifecycle_allowed'").fetchone() is not None
    except sqlite3.Error:
        return False
    finally:
        con.close()


def _ensure_schema(path: str, proj: str | None = None) -> None:
    if os.path.exists(path) and _has_schema(path):
        return
    os.makedirs(os.path.dirname(path) or ".", exist_ok=True)
    try:
        import store
    except ImportError:
        raise StoreError("the state store is not initialised and store.py is not importable")
    attempts = []
    if callable(getattr(store, "open_repo", None)):
        attempts.append(lambda: store.open_repo(proj or _lg().project_root()))
    for name in ("ensure_schema", "migrate", "open_db", "connect"):
        fn = getattr(store, name, None)
        if callable(fn):
            attempts.append(lambda fn=fn: fn(path))
    for attempt in attempts:
        try:
            res = attempt()
            if hasattr(res, "close"):
                res.close()
        except Exception:
            continue
        if os.path.exists(path) and _has_schema(path):
            return
    raise StoreError("the state store is not initialised and store.py has no usable initialiser")


class Store(object):
    def __init__(self, path: str, writer: str):
        self.path = path
        self.writer = writer
        self._depth = 0
        self.con = sqlite3.connect(path, timeout=5.0, isolation_level=None)
        self.con.row_factory = sqlite3.Row
        for pragma in ("journal_mode=WAL", "busy_timeout=5000", "synchronous=NORMAL", "foreign_keys=ON"):
            try:
                self.con.execute("PRAGMA " + pragma).fetchall()
            except sqlite3.Error:
                pass

    def close(self) -> None:
        try:
            self.con.close()
        except sqlite3.Error:
            pass

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.close()

    @contextlib.contextmanager
    def tx(self):
        if self._depth:
            self._depth += 1
            try:
                yield self
            finally:
                self._depth -= 1
            return
        self.con.execute("BEGIN IMMEDIATE")
        self._depth = 1
        try:
            yield self
        except BaseException:
            self._depth = 0
            self.con.execute("ROLLBACK")
            raise
        else:
            self._depth = 0
            self.con.execute("COMMIT")

    def rows(self, sql: str, args=()) -> list:
        return [dict(r) for r in self.con.execute(sql, args).fetchall()]

    def row(self, sql: str, args=()):
        r = self.con.execute(sql, args).fetchone()
        return dict(r) if r is not None else None

    def _allow(self, table: str) -> None:
        if table not in OWNERS:
            raise StoreError("unknown table %s" % table)
        if self.writer not in OWNERS[table]:
            raise StoreError("writer %s may not write %s" % (self.writer, table))

    def insert(self, table: str, row: dict) -> int:
        self._allow(table)
        cols = list(row)
        for c in cols:
            if not re.match(r"^[a-z_]+$", c):
                raise StoreError("bad column %s" % c)
        sql = "INSERT INTO %s (%s) VALUES (%s)" % (table, ",".join(cols), ",".join("?" for _ in cols))
        with self.tx():
            cur = self.con.execute(sql, [row[c] for c in cols])
            return cur.lastrowid

    def update(self, table: str, sets: dict, where: str, args=()) -> int:
        self._allow(table)
        cols = list(sets)
        for c in cols:
            if not re.match(r"^[a-z_]+$", c):
                raise StoreError("bad column %s" % c)
        sql = "UPDATE %s SET %s WHERE %s" % (table, ",".join("%s = ?" % c for c in cols), where)
        with self.tx():
            return self.con.execute(sql, [sets[c] for c in cols] + list(args)).rowcount


def db_path(proj: str | None = None) -> str:
    return _lg().state_db(proj)


def open_store(proj: str | None = None, writer: str = "lg-verify") -> Store:
    path = db_path(proj)
    _ensure_schema(path, proj)
    return Store(path, writer)


def _normalize_key_path(path: str, platform: str) -> str:
    p = (path or "").replace("\\", "/")
    if platform == "win32":
        m = re.match(r"^([A-Za-z]):", p)
        if m:
            p = m.group(1).lower() + p[1:]
    p = p.rstrip("/") or "/"
    if platform in ("win32", "darwin"):
        p = p.lower()
    return p


def repo_key(proj: str | None = None) -> str:
    proj = proj or _lg().project_root()
    common = _lg().git_common_dir(proj) or proj
    common = os.path.normpath(common if os.path.isabs(common) else os.path.join(proj, common))
    platform = "win32" if sys.platform == "win32" else ("darwin" if sys.platform == "darwin" else "linux")
    return sha256(_normalize_key_path(common, platform))[:16]


def now() -> int:
    return int(time.time())


def _task(row):
    if row is None:
        return None
    d = dict(row)
    d["criteria"] = json.loads(d.pop("criteria_json") or "[]")
    d["scope"] = json.loads(d.pop("scope_json") or "[]")
    return d


def get_task(st: Store, tid: str):
    return _task(st.row("SELECT * FROM tasks WHERE id = ?", (tid,)))


def active_task(st: Store):
    return _task(st.row("SELECT * FROM tasks WHERE active = 1"))


def list_tasks(st: Store) -> list:
    return [_task(r) for r in st.rows("SELECT * FROM tasks ORDER BY created_at, id")]


def state_of(st: Store, tid: str):
    r = st.row("SELECT to_state FROM lifecycle_now WHERE task_id = ?", (tid,))
    return r["to_state"] if r else None


def history(st: Store, tid: str) -> list:
    return st.rows("SELECT * FROM lifecycle WHERE task_id = ? ORDER BY id", (tid,))


SUPERVISED = "supervised task created/"


def dispatch_requested(turn):
    prompt = (turn or {}).get("prompt") or ""
    return bool(re.match(r"^\s*/(?:legion:)?(?:dispatch(?!\s+guide\b)|build(?=.*\b(?:parallel|supervised)\b))(?:\s|$)",
                         prompt, re.I | re.S))


def dispatch_marker(turn):
    # Bind creation to a specific prompt, even when several arrive in one second.
    return SUPERVISED + (sha256(canonical([turn["session"], turn["turn"]])) if turn else "cli")


def supervised(st, tid):
    return bool(st.rows("SELECT 1 FROM lifecycle WHERE task_id = ? AND from_state IS NULL AND reason LIKE ?",
                        (tid, SUPERVISED + "%")))


def require_supervision(st, tid):
    if supervised(st, tid):
        import supervision
        state = supervision.status(st, tid)["state"]
        if state != "passed":
            raise Refused("supervision %s prevents completion. Inspect lg-task supervision." % state)


def transition(task, to: str, reason: str = "", *, proj: str | None = None, writer: str = "lg-verify",
               blocker: str | None = None, evidence_id: int | None = None, store: Store | None = None):
    tid = task["id"] if isinstance(task, dict) else task
    own = store is None
    st = store or open_store(proj, writer)
    try:
        with st.tx():
            cur = st.row("SELECT to_state FROM lifecycle_now WHERE task_id = ?", (tid,))
            frm = cur["to_state"] if cur else None
            if not allowed(frm, to):
                raise Refused("lifecycle transition refused: %s to %s" % (frm or "none", to))
            if to in ("verified", "pending-acceptance", "complete"):
                require_supervision(st, tid)
            if to == "blocked" and not blocker:
                raise Refused("blocked needs a named blocker")
            try:
                st.insert("lifecycle", {
                    "task_id": tid, "from_state": frm, "to_state": to, "reason": reason or "",
                    "blocker": blocker, "evidence_id": evidence_id, "writer": st.writer, "ts": now(),
                })
            except sqlite3.IntegrityError as exc:
                raise Refused(str(exc))
        return frm
    finally:
        if own:
            st.close()


def create_task(st: Store, *, tid: str, title: str, criteria: list, scope: list, implicit: bool = False,
                depth: int = 0, supervised: bool = False) -> dict:
    with st.tx():
        reason = "implicit task" if implicit else "task created"
        if not implicit:
            turn = st.row("SELECT session, turn, prompt FROM turns ORDER BY rowid DESC LIMIT 1")
            if supervised or dispatch_requested(turn):
                if not criteria:
                    raise Refused("supervision requires an --accept criterion for each job")
                reason = dispatch_marker(turn)
        st.insert("tasks", {
            "id": tid, "title": title, "status": "open", "active": 1, "implicit": 1 if implicit else 0,
            "criteria_json": canonical(criteria), "criteria_digest": criteria_digest(criteria),
            "scope_json": canonical(scope), "depth": depth, "created_at": now(),
        })
        st.insert("lifecycle", {
            "task_id": tid, "from_state": None, "to_state": "active",
            "reason": reason,
            "blocker": None, "evidence_id": None,
            "writer": st.writer, "ts": now(),
        })
    return get_task(st, tid)


def implicit_key(st: Store, branch: str) -> str:
    prefix = "branch:%s#" % (branch or "detached")
    rows = st.rows("SELECT id FROM tasks WHERE substr(id, 1, ?) = ?", (len(prefix), prefix))
    return "%s%d" % (prefix, len(rows) + 1)


def ensure_implicit_task(st: Store, branch: str, depth: int = 0) -> dict:
    cur = active_task(st)
    if cur:
        return cur
    key = implicit_key(st, branch)
    return create_task(st, tid=key, title=key, criteria=[], scope=[], implicit=True, depth=depth)


def deactivate(st: Store, tid: str) -> None:
    st.update("tasks", {"active": 0}, "id = ?", (tid,))


def close_task(st: Store, tid: str, closed_state: str) -> None:
    st.update("tasks", {"status": "closed", "active": 0, "closed_at": now(), "closed_state": closed_state},
              "id = ?", (tid,))


def set_criteria(st: Store, tid: str, criteria: list, scope: list) -> None:
    st.update("tasks", {"criteria_json": canonical(criteria), "criteria_digest": criteria_digest(criteria),
                        "scope_json": canonical(scope)}, "id = ?", (tid,))


def parse_criterion(spec: str, index: int) -> dict:
    text, _, cmd = spec.partition(" :: ")
    return {"id": "ac%d" % index, "text": text.strip(), "cmd": cmd.strip() or None}


def manual_open(task: dict | None) -> list:
    if not task:
        return []
    return [c for c in task.get("criteria", []) if not c.get("cmd") and not c.get("confirmed")]


def action_digest(action: str, proj: str, args: dict, before, after) -> str:
    obj = {"v": 1, "action": action, "repo_key": repo_key(proj), "args": args,
           "before": sha256(before) if before is not None else None,
           "after": sha256(after) if after is not None else None}
    return sha256(canonical(obj))


def _terminal() -> bool:
    try:
        return bool(sys.stdin.isatty() and sys.stdout.isatty())
    except Exception:
        return False


def owner_authorize(st: Store, proj: str, cfg: dict, action: str, args: dict | None = None, before=None,
                    after=None) -> tuple:
    if action not in OWNER_ACTIONS:
        return False, "unknown owner action %s" % action
    lg = _lg()
    args = args or {}
    digest = action_digest(action, proj, args, before, after)
    mode = lg.signer_mode(cfg)
    request = uuid.uuid4().hex
    base = {"request_id": request, "action": action, "action_digest": digest, "args_json": canonical(args),
            "created_at": now()}
    if mode == "signed":
        st.insert("signatures", dict(base, mode="signer", status="requested"))
        client = "legion:%s" % repo_key(proj)
        try:
            res = lg.verify_signature(digest, cfg, action=action, request=request, client=client)
        except Exception as exc:
            res = {"ok": False, "reason": "signer failed: %s" % exc}
        if not isinstance(res, dict) or not res.get("ok"):
            st.update("signatures", {"status": "refused"}, "request_id = ?", (request,))
            reason = res.get("reason") if isinstance(res, dict) else None
            return False, "the owner signer declined%s" % (": " + reason if reason else "")
        try:
            st.update("signatures", {
                "status": "consumed", "device": res.get("device"), "key_id": res.get("key"),
                "nonce": res.get("nonce"), "signature": res.get("signature"), "issued_at": res.get("issued"),
                "expires_at": res.get("expires"), "consumed_at": now(),
            }, "request_id = ?", (request,))
        except sqlite3.IntegrityError as exc:
            st.update("signatures", {"status": "refused"}, "request_id = ?", (request,))
            return False, "the signature was not accepted: %s" % exc
        return True, "signed"
    if not _terminal():
        st.insert("signatures", dict(base, mode="terminal", status="refused"))
        return False, "not an owner context: %s runs only from the owner's terminal (rule changes unsigned)" % \
            OWNER_ACTIONS[action]
    st.insert("signatures", dict(base, mode="terminal", status="consumed", consumed_at=now()))
    return True, "terminal"
