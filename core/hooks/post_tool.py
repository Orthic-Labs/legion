import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store


def _edit_paths(event, cfg):
    paths = []
    for e in event.get("edits") or []:
        rel = e.get("path") or ""
        if not rel or e.get("outside"):
            continue
        if rel.startswith(".legion/") or checks.ignored(rel, cfg.get("verify", {}).get("ignore") or []):
            continue
        paths.append(rel)
        if e.get("moved_to"):
            try:
                paths.append(lg.norm_path(e["moved_to"], event.get("proj")))
            except ValueError:
                pass
    return paths


def reopen_on_edit(event, cfg):
    tool = event.get("tool") or {}
    if tool.get("kind") not in ("edit", "write", "patch"):
        return
    paths = _edit_paths(event, cfg)
    if not paths:
        return
    import evidence
    evidence.invalidate_on_edit(event["proj"], cfg, paths, writer="post_tool")


def squeeze(event, cfg):
    tool = event.get("tool") or {}
    if event.get("harness") == "agy" or tool.get("kind") != "shell":
        return None
    sq = cfg.get("squeeze") or {}
    if not sq.get("enabled", True):
        return None
    cmd = tool.get("command") or ""
    obj = tool.get("output_obj")
    if isinstance(obj, dict):
        if obj.get("isImage"):
            return None
        stdout = obj.get("stdout") or ""
        stderr = obj.get("stderr") or ""
        if not (stdout or stderr):
            stdout = tool.get("output") or ""
    else:
        stdout, stderr = tool.get("output") or "", ""
    limit = int(sq.get("max_chars") or 6000)
    if len(stdout) + len(stderr) <= limit:
        return None
    for rx in sq.get("exempt") or []:
        try:
            if re.search(rx, cmd):
                return None
        except re.error:
            continue
    full = stdout + ("\n[stderr]\n" + stderr if stderr else "")
    text, stats = lg.squeeze(full, limit, int(sq.get("head") or 25), int(sq.get("tail") or 60))
    if not stats.get("squeezed"):
        return None
    path = lg.save_full_log(full, event["proj"])
    text += "\n[legion: output squeezed %s to %s chars; full: %s (read ranges with sed -n 'A,Bp' or grep)]" % (format(stats["raw"], ","), format(stats["out"], ","), path)
    store.append_event(event["proj"], "squeeze", {"saved": stats["raw"] - stats["out"], "cmd": cmd[:120]}, session=event.get("session"), harness=event.get("harness"))
    if isinstance(obj, dict):
        replaced = dict(obj)
        replaced["stdout"], replaced["stderr"] = text, ""
        replaced.setdefault("interrupted", False)
        replaced.setdefault("isImage", False)
        return {"replace_output": replaced}
    return {"replace_output": text}


def handle(event, cfg):
    try:
        reopen_on_edit(event, cfg)
    except Exception as exc:
        store.hook_error(event.get("harness"), "post_tool", "post_tool", event.get("proj"), "other", "%s: %s" % (type(exc).__name__, exc), "allowed")
    return squeeze(event, cfg)
