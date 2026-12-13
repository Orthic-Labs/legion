"""Single-use supervision for explicitly selected local worker commands.

Hooks only inspect receipts. Only the foreground supervise command runs a plan.
"""
import concurrent.futures as futures
import hashlib
import json
import math
from pathlib import Path
import sys
import threading
import time

import lifecycle


def _directory(st, tid):
    return Path(st.path).parent / "supervision" / hashlib.sha256(tid.encode()).hexdigest()


def _artifact(root, name):
    path = root / name
    if not name or Path(name).anchor or ".." in Path(name).parts or ":" in name:
        raise ValueError("expected a project-relative artifact")
    if path.resolve() != path or not path.is_relative_to(root) or path == root:
        raise ValueError("artifact must stay inside project without links")
    if ".git" in (p.lower() for p in path.parts):
        raise ValueError("artifact may not be git metadata")
    return path


def _digest(root, name):
    path = _artifact(root, name)
    if not path.exists():
        return None
    if not path.is_file() or path.stat().st_size > 4 * 1024 * 1024:
        raise ValueError("expected a small regular evidence file")
    data = path.read_bytes()
    return hashlib.sha256(data).hexdigest() if data.strip() else None


def _current(st, tid):
    row = st.rows("SELECT criteria_json, criteria_digest, scope_json FROM tasks WHERE id=? AND active=1",
                  (tid,))[0]
    return {"task": tid, "criteria": row["criteria_digest"], "scope": json.loads(row["scope_json"]),
            "ids": [c["id"] for c in json.loads(row["criteria_json"])]}


def status(st, tid):
    directory = _directory(st, tid)
    if not directory.exists():
        return {"state": "pending", "task": tid}
    try:
        record = json.loads((directory / "status.json").read_text(encoding="utf-8"))
        if not all(record[k] == v for k, v in _current(st, tid).items()):
            raise ValueError("task changed")
        if record["state"] == "running" and time.time() >= record["deadline"]:
            record["state"] = "expired"
        if record["state"] == "passed":
            import lg
            root = Path(lg.project_root()).resolve()
            if str(root) != record["root"] or set(record["proof"]) != set(record["ids"]):
                raise ValueError("wrong project or incomplete proof")
            for proof in record["proof"].values():
                if not proof["sha256"] or _digest(root, proof["artifact"]) != proof["sha256"]:
                    raise ValueError("evidence changed")
        return record
    except (OSError, ValueError, KeyError, IndexError, TypeError, AttributeError, RuntimeError):
        return {"state": "stale", "task": tid}


def _seconds(n):
    if type(n) not in (int, float) or not math.isfinite(n) or n <= 0:
        raise ValueError("positive finite seconds required")
    return n


def _validate(plan, task, root):
    if plan["task"] != task["task"]:
        raise ValueError("wrong task")
    _seconds(plan["deadline"])
    if _seconds(plan.get("interval", 900)) < 0.1:
        raise ValueError("checkpoint interval too short")
    if type(plan["slots"]) != int or not 1 <= plan["slots"] <= 64:
        raise ValueError("expected 1 to 64 slots")
    jobs = plan["jobs"]
    if not jobs or sorted(j["id"] for j in jobs) != sorted(task["ids"]):
        raise ValueError("cover every acceptance criterion exactly once")
    seen = set()
    for j in jobs:
        _seconds(j["timeout"])
        path = _artifact(root, j["artifact"])
        key = str(path).casefold()
        if key in seen:
            raise ValueError("duplicate artifact")
        seen.add(key)
        if not isinstance(j["workers"], list) or not j["workers"]:
            raise ValueError("missing workers")
        for cmd in [*j["workers"], j["verify"]]:
            if (not isinstance(cmd, list) or not cmd or not all(isinstance(s, str) for s in cmd)
                    or not Path(cmd[0]).is_absolute() or not Path(cmd[0]).is_file()
                    or Path(cmd[0]).suffix.lower() in (".cmd", ".bat")):
                raise ValueError("expected argv array with absolute executable")
        if j["verify"] in j["workers"]:
            raise ValueError("worker cannot be its own verifier")


def _attempt(root, job, index, end, cancelled):
    import owned_worker
    deadline = min(end, time.monotonic() + job["timeout"])
    name = job["artifact"]
    try:
        before = _digest(root, name)
        rc = owned_worker.run(job["workers"][index], root, deadline, cancelled)
        if rc:
            return None, "worker exit %s" % rc
        after = _digest(root, name)
        if not after or before == after:
            return None, "missing or unchanged evidence"
        rc = owned_worker.run(job["verify"], root, deadline, cancelled)
        if rc or after != _digest(root, name):
            return None, "verification failed (exit %s)" % rc
        if time.monotonic() >= deadline:
            return None, "timeout"
        return {"artifact": name, "sha256": after}, ""
    except TimeoutError:
        return None, "timeout"
    except InterruptedError:
        return None, "cancelled"


def _save(directory, record):
    temp = directory / "next.json"
    temp.write_text(json.dumps(record), encoding="utf-8")
    temp.replace(directory / "status.json")


def _run(st, root, directory, plan, record):
    from collections import deque
    end = time.monotonic() + (plan["deadline"] - time.time())
    interval = plan.get("interval", 900)
    check = time.monotonic() + interval
    queue = deque((j, 0) for j in plan["jobs"])
    active = {}
    stop = threading.Event()
    pause = directory / "pause"

    def cancelled():
        return stop.is_set() or pause.exists() or time.time() >= plan["deadline"]

    def event(kind, **details):
        entry = dict(event=kind, at=time.time(), **details)
        record["events"].append(entry)
        _save(directory, record)
        if kind == "checkpoint":
            print(json.dumps(entry), file=sys.stderr, flush=True)

    def interrupted():
        if time.monotonic() >= end or time.time() >= plan["deadline"]:
            return "expired"
        if pause.exists():
            return "paused"
        task = lifecycle.active_task(st)
        if (not task or task["id"] != record["task"] or task["criteria_digest"] != record["criteria"]
                or task["scope"] != record["scope"]
                or lifecycle.state_of(st, task["id"]) not in ("active", "implemented", "verifying")):
            return "cancelled"

    def schedule(pool):
        nonlocal check
        while queue or active:
            reason = interrupted()
            if reason:
                return reason
            while queue and len(active) < plan["slots"] and not cancelled():
                j, index = queue.popleft()
                event("started", id=j["id"], attempt=index+1)
                active[pool.submit(_attempt, root, j, index, end, cancelled)] = (j, index)
            now = time.monotonic()
            if now >= check:
                event("checkpoint", active=[j["id"] for j, _ in active.values()],
                      queued=len(queue), passed=list(record["proof"]))
                check = now + interval
            done, _ = futures.wait(active, timeout=max(0, min(0.2, check-now, end-now)),
                                   return_when=futures.FIRST_COMPLETED)
            for f in done:
                j, index = active.pop(f)
                try:
                    proof, why = f.result()
                except (OSError, ValueError, RuntimeError) as exc:
                    # Never start a replacement if process cleanup is uncertain.
                    event("failed", id=j["id"], reason=type(exc).__name__)
                    continue
                if proof:
                    record["proof"][j["id"]] = proof
                    event("passed", id=j["id"], attempt=index+1)
                elif not cancelled() and index+1 < len(j["workers"]):
                    queue.appendleft((j, index+1))
                    event("reassigned", id=j["id"], attempt=index+2, reason=why)
                else:
                    event("failed", id=j["id"], reason=why)
        return "passed" if len(record["proof"]) == len(plan["jobs"]) else "failed"

    event("registered")
    with futures.ThreadPoolExecutor(max_workers=plan["slots"]) as pool:
        try:
            result = schedule(pool)
        finally:
            stop.set()
    with st.tx():
        record["state"] = interrupted() or result
        event(record["state"])


def command(st, proj, args):
    task = lifecycle.active_task(st)
    if not task or not lifecycle.supervised(st, task["id"]):
        raise lifecycle.Refused("no active supervised task")
    tid = task["id"]
    directory = _directory(st, tid)
    try:
        if args.cmd == "supervise":
            plan = json.loads(Path(args.plan).read_text(encoding="utf-8-sig"))
            root = Path(proj).resolve()
            with st.tx():
                record = _current(st, tid)
                _validate(plan, record, root)
                # Exclusive claim survives a crash, deadline or pause.
                directory.mkdir(parents=True, exist_ok=False)
                record.update(root=str(root), deadline=plan["deadline"], events=[], proof={}, state="running")
                _save(directory, record)
            try:
                _run(st, root, directory, plan, record)
            except BaseException:
                record["state"] = "failed"
                _save(directory, record)
                raise
        elif args.pause:
            with st.tx():
                current = status(st, tid)
                if current["state"] in ("running", "pending"):
                    directory.mkdir(parents=True, exist_ok=True)
                    (directory / "pause").touch()
                    if current["state"] == "pending":
                        _save(directory, dict(_current(st, tid), state="paused"))
        result = status(st, tid)
    except FileExistsError as exc:
        raise lifecycle.Refused("supervision already claimed, restart refused") from exc
    except (OSError, ValueError, KeyError, IndexError, TypeError, OverflowError, RuntimeError) as exc:
        raise lifecycle.Refused("supervision refused: %s" % exc) from exc
    print(json.dumps(result))
    return 0 if result["state"] == "passed" else 1
