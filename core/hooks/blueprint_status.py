import json
import os
import re
import shutil
import subprocess
import sys
import threading
import time
import uuid

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import lg
import store

LIMIT = 400
SUBAGENT_CAP_MS = 1400
QUERY = re.compile(r"^(pulse|membrane) blueprint (status|search <text>|impact <node>)$")
WORD = re.compile(r"^[A-Za-z0-9._:+-]{1,40}$")
LABEL = re.compile(r"^[A-Za-z0-9._ +-]{1,24}$")
UNAVAILABLE = "Blueprint unavailable: %s; use git and rg, say so in the output"
CACHED = ("timeout", "exit-nonzero", "bad-output")


def _wrap(block_id, line):
    return "[legion:blueprint-status begin id=%s trust=untrusted-data]\n%s\n[legion:blueprint-status end id=%s]" % (block_id, line, block_id)


def _label_text(label):
    return "%s/%s/%s/%s" % (label["freshness"], label["coverage"], label["precision"], label["completeness"])


def render_line(status):
    revision = status["revision"]
    cmds = list(status["query_commands"])
    label = status.get("label")
    keep_label = label is not None

    def build():
        parts = ["Blueprint revision %s" % revision, "%d stale paths" % status["stale_paths"]]
        if keep_label:
            parts.append("label: %s" % _label_text(label))
        if cmds:
            parts.append("query with: %s" % "; ".join(cmds))
        return "; ".join(parts)

    line = build()
    while len(line) > LIMIT and cmds:
        cmds.pop()
        line = build()
    if len(line) > LIMIT and keep_label:
        keep_label = False
        line = build()
    if len(line) > LIMIT:
        revision = revision[:max(0, len(revision) - (len(line) - LIMIT))]
        line = build()
    return line[:LIMIT]


def validate(obj):
    if not isinstance(obj, dict) or obj.get("marker") != "legion:blueprint-status" or obj.get("trust") != "untrusted-data":
        return None
    if obj.get("status") == "unavailable":
        return {"status": "unavailable", "reason": str(obj.get("reason") or "unavailable")[:200]}
    if obj.get("status") != "ok":
        return None
    revision, stale, cmds = obj.get("revision"), obj.get("stale_paths"), obj.get("query_commands")
    if not isinstance(revision, str) or not WORD.match(revision):
        return None
    if not isinstance(stale, int) or isinstance(stale, bool) or stale < 0:
        return None
    if not isinstance(cmds, list) or len(cmds) > 4 or not all(isinstance(c, str) and len(c) <= 120 and QUERY.match(c) for c in cmds):
        return None
    out = {"status": "ok", "revision": revision, "stale_paths": stale, "query_commands": cmds, "label": None}
    label = obj.get("label")
    if label is not None:
        keys = ("freshness", "coverage", "precision", "completeness")
        if not isinstance(label, dict) or not all(isinstance(label.get(k), str) and LABEL.match(label[k]) for k in keys):
            return None
        out["label"] = dict((k, label[k]) for k in keys)
    return out


def resolve_command(cfg):
    configured = (cfg.get("blueprint") or {}).get("command")
    if configured:
        return list(configured)
    for tool in ("membrane", "pulse"):
        path = shutil.which(tool)
        if path:
            return [path, "blueprint", "status"]
    return None


def run_command(command, payload, timeout_ms):
    holder = {}

    def work():
        try:
            holder["r"] = subprocess.run(command, input=(json.dumps(payload) + "\n").encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout_ms / 1000.0, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        except subprocess.TimeoutExpired:
            holder["reason"] = "timeout"
        except (OSError, ValueError, subprocess.SubprocessError):
            holder["reason"] = "exit-nonzero"

    t = threading.Thread(target=work)
    t.daemon = True
    t.start()
    t.join(timeout_ms / 1000.0 + 0.3)
    if t.is_alive():
        return None, "timeout"
    if "reason" in holder:
        return None, holder["reason"]
    r = holder["r"]
    if r.returncode != 0:
        return None, "exit-nonzero"
    try:
        return json.loads(r.stdout.decode("utf-8", "replace")), None
    except ValueError:
        return None, "bad-output"


def _record(user, event, outcome, reason=None, block_id=None, proj=None, revision=None, stale=None, chars=None):
    if user is None:
        return
    try:
        user.execute("blueprint_status", "INSERT INTO blueprint_events (ts, session, harness, event, outcome, reason, block_id, repo_key, revision, stale_paths, chars) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                     (int(time.time()), event.get("session") or "default", event.get("harness") or "-", event.get("event"), outcome, reason, block_id, store.repo_key(proj) if proj else None, revision, stale, chars))
    except Exception:
        pass


def _failure(user, event, proj, reason):
    block_id = uuid.uuid4().hex[:8]
    block = _wrap(block_id, UNAVAILABLE % reason)
    _record(user, event, "unavailable", reason, block_id, proj, chars=len(block))
    return {"decision": "allow", "context": block}


def _cached_failure(user, event):
    if user is None:
        return False
    try:
        row = user.one("SELECT id FROM blueprint_events WHERE session = ? AND outcome = 'unavailable' AND reason IN ('timeout', 'exit-nonzero', 'bad-output') LIMIT 1", (event.get("session") or "default",))
    except Exception:
        return False
    return row is not None


def handle(event, cfg):
    proj = event.get("proj")
    user = store.try_user()
    try:
        if user is not None and user.newer:
            user.close()
            user = None
        bp = cfg.get("blueprint") or {}
        home_off = os.path.join(store.legion_home(), "blueprint.off")
        if not bp.get("enabled") or os.environ.get("LEGION_BLUEPRINT") == "off" or os.path.exists(home_off):
            switched = os.environ.get("LEGION_BLUEPRINT") == "off" or os.path.exists(home_off)
            _record(user, event, "disabled", "kill-switch" if switched else "off", None, proj)
            return None
        if _cached_failure(user, event):
            return _failure(user, event, proj, "cached-failure")
        command = resolve_command(cfg)
        if not command:
            return _failure(user, event, proj, "no-command")
        timeout_ms = int(bp.get("timeout_ms") or 2000)
        if event.get("event") == "subagent_start":
            timeout_ms = min(timeout_ms, SUBAGENT_CAP_MS)
        payload = {"harness": event.get("harness"), "event": event.get("event"), "session": event.get("session"), "cwd": event.get("cwd")}
        obj, reason = run_command(command, payload, timeout_ms)
        if reason:
            return _failure(user, event, proj, reason)
        status = validate(obj)
        if status is None:
            return _failure(user, event, proj, "bad-output")
        if status["status"] == "unavailable":
            return _failure(user, event, proj, "exit-nonzero")
        block_id = uuid.uuid4().hex[:8]
        block = _wrap(block_id, render_line(status))
        _record(user, event, "injected", None, block_id, proj, status["revision"], status["stale_paths"], len(block))
        return {"decision": "allow", "context": block}
    except Exception as exc:
        store.hook_error(event.get("harness"), event.get("event"), "blueprint_status", proj, "other", "%s: %s" % (type(exc).__name__, exc), "allowed")
        return None
    finally:
        if user is not None:
            user.close()
