import hashlib
import json
import os
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import orders

UI_EXTENSIONS = (".tsx", ".jsx", ".vue", ".svelte", ".css", ".scss", ".html")
MAX_CONTENT_BYTES = 512 * 1024
SHELL_TOOLS = ("bash", "shell", "shell_command", "powershell")
GIT_TIMEOUT_S = 1.5


def _ext(path):
    return os.path.splitext(path.replace("\\", "/"))[1].lower()


def is_ui(path, abs_path=None):
    ext = _ext(path)
    if ext in UI_EXTENSIONS:
        return True
    if ext not in (".swift", ".kt"):
        return False
    target = abs_path or path
    try:
        if os.path.getsize(target) > MAX_CONTENT_BYTES:
            return False
        with open(target, encoding="utf-8", errors="replace") as handle:
            text = handle.read()
    except OSError:
        return False
    return "View" in text if ext == ".swift" else "@Composable" in text


def skill_arg(event):
    inputs = orders.tool_of(event).get("input")
    raw = inputs.get("skill") if isinstance(inputs, dict) else None
    return raw.strip().lower().lstrip("/") if isinstance(raw, str) else ""


def is_capture(event):
    tool = orders.tool_of(event)
    name = (tool.get("name") or "").lower()
    if name == "skill":
        arg = skill_arg(event)
        return arg.endswith("audit-visual") or arg == "qa" or arg.endswith(":qa")
    if "screenshot" in name:
        return True
    inputs = tool.get("input") if isinstance(tool.get("input"), dict) else {}
    action = inputs.get("action")
    if isinstance(action, str) and action.lower() == "screenshot":
        return True
    if name in SHELL_TOOLS or tool.get("kind") == "shell":
        command = orders.command_of(event).lower()
        return "screencapture" in command or "screenshot" in command
    return False


def status_paths(proj):
    out = orders.git(
        proj, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "-z", "--no-renames",
        "--untracked-files=all", timeout=GIT_TIMEOUT_S)
    if out is None:
        return None, set()
    head = None
    paths = set()
    parts = out.decode("utf-8", "replace").split("\0")
    i = 0
    while i < len(parts):
        part = parts[i]
        i += 1
        if part.startswith("# branch.oid "):
            head = part[len("# branch.oid "):]
        elif part.startswith("1 "):
            paths.add(part.split(" ", 8)[8])
        elif part.startswith("2 "):
            paths.add(part.split(" ", 9)[9])
            if i < len(parts) and parts[i]:
                paths.add(parts[i])
            i += 1
        elif part.startswith("u "):
            paths.add(part.split(" ", 10)[10])
        elif part.startswith("? "):
            paths.add(part[2:])
    return head, paths


def turn_row(st, session):
    rows = orders.rows_of(
        st, "SELECT head, files_json FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", (session,))
    if not rows:
        return None
    try:
        files = json.loads(rows[0][1] or "{}")
    except ValueError:
        files = {}
    return rows[0][0], files if isinstance(files, dict) else {}


def blob_hashes(proj, names):
    present = [n for n in names if os.path.isfile(os.path.join(proj, n))]
    hashes = {n: "deleted" for n in names if n not in present}
    if present:
        out = orders.git(
            proj, "hash-object", "--stdin-paths", input="\n".join(present).encode("utf-8"), timeout=GIT_TIMEOUT_S)
        values = out.decode("utf-8", "replace").split() if out else []
        if len(values) == len(present):
            hashes.update(dict(zip(present, values)))
        else:
            for name in present:
                hashes[name] = "unhashed"
    return hashes


def changed_ui(proj, session, st):
    row = turn_row(st, session)
    if row is None:
        return [], ""
    turn_head, before = row
    head, names = status_paths(proj)
    if head and turn_head and head != turn_head:
        out = orders.git(proj, "diff", "--name-only", "-z", turn_head, head, timeout=GIT_TIMEOUT_S)
        if out:
            names.update(n for n in out.decode("utf-8", "replace").split("\0") if n)
    ui = sorted(n for n in names if is_ui(n, os.path.join(proj, n)))
    if not ui:
        return [], ""
    now = blob_hashes(proj, ui)
    files = [n for n in ui if before.get(n) != now[n]]
    digest = hashlib.sha1("\n".join("%s\t%s" % (n, now[n]) for n in files).encode("utf-8")).hexdigest()
    return files, digest


def reminder(name, loaded):
    load = "" if loaded else "Load legion:designer if it is not loaded. "
    return "Legion designer: you changed UI in %s. %sRender and capture the changed state, then critique it before calling it done." % (
        name, load)


def _events(st, kind, limit=500):
    rows = orders.rows_of(st, "SELECT data_json FROM events WHERE kind = ? ORDER BY id DESC LIMIT %d" % limit, (kind,))
    return [orders.data_of(raw) for (raw,) in rows]


def _post(event):
    proj = orders.proj_of(event)
    session = orders.session_of(event)
    capture = is_capture(event)
    edits = event.get("edits")
    ui_edits = []
    if isinstance(edits, list):
        for edit in edits:
            if not isinstance(edit, dict) or edit.get("op") == "delete" or edit.get("outside"):
                continue
            path = edit.get("path") or ""
            if path and is_ui(path, edit.get("abs") or path):
                ui_edits.append(path)
    if not capture and not ui_edits:
        return None
    st = orders.repo_open(proj)
    if st is None:
        return None
    try:
        digest = changed_ui(proj, session, st)[1] if capture else ""
        seen = set(d.get("path") for d in _events(st, "ui_edit") if d.get("session") == session) if ui_edits else set()
        loaded = ui_edits and any(
            d.get("session") == session and (d.get("skill") or "").endswith("designer")
            for d in _events(st, "skill_call"))
    finally:
        st.close()
    if capture:
        orders.emit(proj, "visual_capture", {"session": session, "ui_digest": digest, "t_ms": int(time.time() * 1000)})
    notes = []
    for path in ui_edits:
        if path in seen:
            continue
        seen.add(path)
        orders.emit(proj, "ui_edit", {"session": session, "path": path})
        notes.append(os.path.basename(path))
    if not notes:
        return None
    return {"context": reminder(", ".join(notes), bool(loaded))}


def _result(reopen=False, reason=""):
    return {"reopen": reopen, "reason": reason, "kind": "designer"}


def _stop(event):
    proj = orders.proj_of(event)
    st = orders.repo_open(proj)
    if st is None:
        return _result()
    try:
        files, digest = changed_ui(proj, orders.session_of(event), st)
        if not files:
            return _result()
        if any(d.get("ui_digest") == digest for d in _events(st, "visual_capture", 200)):
            return _result()
    finally:
        st.close()
    return _result(
        True,
        "Recorded: the turn changed %d UI files; no rendered capture of them is recorded." % len(files),
    )


def handle(event, cfg):
    if not orders.port(cfg, "designer"):
        return None
    name = event.get("event")
    if name == "post_tool":
        return _post(event)
    if name == "stop":
        return _stop(event)
    return None
