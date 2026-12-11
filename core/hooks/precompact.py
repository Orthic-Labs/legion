import json
import os
import subprocess
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store

INSTRUCTIONS = """Compaction rules (legion):
- Keep verbatim: the user's original request and every explicit constraint or preference they stated.
- Keep: decisions made and WHY; approaches that failed and why (so they are not retried); exact file paths, function names and commands that worked; the current plan step and remaining steps; open questions.
- Keep the latest lifecycle state and evidence status (`lg-verify --status`) and the uncommitted-work state.
- Drop: file contents that can be re-read, raw tool output, exploratory dead-end reading, pleasantries.
- End with a 'Next action' line."""


def recent_events(proj, hours=6, limit=15):
    st = store.existing_repo(proj)
    if st is None:
        return []
    try:
        rows = st.rows("SELECT kind, data_json FROM events WHERE ts >= ? ORDER BY id DESC LIMIT 400", (int(time.time()) - hours * 3600,))
    except Exception:
        return []
    finally:
        st.close()
    out = []
    for r in reversed(rows):
        try:
            d = json.loads(r["data_json"])
        except ValueError:
            d = {}
        k = r["kind"]
        if k == "loop":
            out.append("loop-guard trip #%s: %s" % (d.get("nudge"), d.get("reason")))
        elif k == "gate" and d.get("decision") in ("deny", "ask"):
            out.append("command %s: %s" % (d.get("decision"), str(d.get("cmd"))[:100]))
        elif k == "stop_unverified":
            out.append("stop-gate pushed back: %s" % ", ".join(d.get("reasons") or []))
        elif k == "run_halt_deny":
            out.append("run refused: %s" % str(d.get("reason") or d.get("code") or "")[:100])
        elif k == "edit" and d.get("decision") not in (None, "ok", "allow"):
            out.append("edit %s: %s" % (d.get("decision"), ", ".join(d.get("paths") or [])[:100]))
    return out[-limit:]


def snapshot(proj, event):
    freeze = checks.guard_value(proj, "freeze")
    plan = checks.guard_value(proj, "plan")
    careful = checks.guard_value(proj, "careful")
    open_items = []
    if plan:
        try:
            with open(os.path.join(proj, plan), encoding="utf-8", errors="replace") as f:
                open_items = [ln.strip() for ln in f if "[ ]" in ln][:12]
        except OSError:
            pass
    st = store.existing_repo(proj)
    prompt = ""
    if st is not None:
        try:
            turn = lg._latest_turn(st, event.get("session") or "default")
            prompt = (turn or {}).get("prompt") or ""
        finally:
            st.close()
    task = lg.active_task(proj)
    parts = [
        "## Snapshot (written automatically before context compaction; no model involved)",
        "- trigger: %s" % (event.get("trigger") or "auto"),
        "- guards: freeze=%s careful=%s active plan=%s" % (freeze or "off", "on" if careful else "off", plan or "none"),
    ]
    if task:
        parts.append("- task %s: %s (lifecycle: %s)" % (task["id"], task["title"], task.get("state") or "none"))
    if prompt:
        parts.append("- last user request: %s" % prompt[:300])
    if open_items:
        parts.append("## Open plan items\n" + "\n".join("- %s" % x for x in open_items))
    events = recent_events(proj)
    if events:
        parts.append("## Recent legion events (dead ends and pushbacks: do not repeat them)\n" + "\n".join("- %s" % x for x in events))
    parts.append("## Next action\nRe-read the plan and this file, check `lg-verify --status`, then continue with the first open item. Fill in Goal / Decisions / Dead ends with `lg-handoff <slug>` at the next boundary.")
    try:
        path = checks.write_handoff(proj, "auto-compact", "\n".join(parts))
    except Exception:
        tool = os.path.join(os.path.dirname(lg._PLUGIN_ROOT), "bin", "lg-handoff")
        env = dict(os.environ)
        env["LEGION_PROJECT_DIR"] = proj
        r = subprocess.run([sys.executable, tool, "auto-compact"], input="\n".join(parts).encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, cwd=proj, env=env, timeout=10, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        path = r.stdout.decode("utf-8", "replace").strip()
    store.append_event(proj, "auto_handoff", {"path": path, "method": "snapshot"}, session=event.get("session"), harness=event.get("harness"))
    return path


def handle(event, cfg):
    proj = event["proj"]
    path = None
    if lg._is_git(proj) and (cfg.get("compact") or {}).get("auto_handoff", True):
        try:
            path = snapshot(proj, event)
        except Exception as exc:
            store.hook_error(event.get("harness"), "pre_compact", "precompact", proj, "other", "%s: %s" % (type(exc).__name__, exc), "allowed")
    if event.get("harness") == "claude":
        return {"context": INSTRUCTIONS + (("\n- A resumable snapshot was saved to %s; mention it in the summary." % path) if path else "")}
    return None
