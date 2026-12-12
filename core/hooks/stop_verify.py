import json
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store

NO_REOPEN_STATES = ("verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run")
RESET_STATES = ("verifying", "awaiting-run", "verified", "pending-acceptance", "failed", "blocked")


def _item(reason, kind, reopen=True):
    return {"reopen": reopen, "reason": reason, "kind": kind}


def _section(label, entries, tail):
    return "%s: %s. %s" % (label, "; ".join(entries), tail)


def _integrity_items(f, cfg, task):
    ck = cfg.get("checks") or {}
    items = []
    weak = [w for w in f.get("weakening") or [] if not checks.task_names_path(task, w.split(":")[0])]
    if ck.get("weakening", True) and weak:
        items.append(_item(_section("Tests weakened", weak, "Restore them, or have the task name each change."), "integrity"))
    if ck.get("freeze", True) and f.get("freeze"):
        items.append(_item("Changed outside the frozen area `%s/`: %s. Revert those, or ask the owner to widen the freeze." % (f.get("_freeze"), ", ".join(f["freeze"])), "integrity"))
    if ck.get("gates", True) and f.get("gates"):
        items.append(_item(_section("Quality gates or expected outputs changed", f["gates"], "Say why each change is right, not just convenient."), "integrity"))
    if ck.get("suppressions", True) and f.get("suppressions"):
        items.append(_item(_section("Suppressions added", f["suppressions"], "Fix the cause or justify each."), "integrity"))
    return items


def _other_items(f, cfg):
    ck = cfg.get("checks") or {}
    items = []
    if ck.get("cleanup", True) and f.get("cleanup"):
        items.append(_item(_section("Cleanup", f["cleanup"], "Remove these, or say why each must stay."), "cleanup"))
    if ck.get("drift", True) and f.get("drift"):
        items.append(_item("Outside the active plan or task (%s): %s. Justify each in your reply or revert it." % (f.get("_plan"), ", ".join(f["drift"])), "drift"))
    if ck.get("complexity", True) and f.get("complexity"):
        items.append(_item(_section("Complexity added", f["complexity"], "Name the requirement each one serves, or remove it."), "complexity"))
    return items


def _state_current(st, task_id, proj, state):
    tree = lg.worktree_tree(proj)
    if not tree:
        return False
    row = st.one("SELECT evidence_id FROM lifecycle WHERE task_id = ? ORDER BY id DESC LIMIT 1", (task_id,))
    if row and row.get("evidence_id"):
        ev = st.one("SELECT tree, invalidated_at FROM evidence WHERE id = ?", (row["evidence_id"],))
        if ev and ev["tree"] == tree and not ev.get("invalidated_at"):
            return True
    if state != "awaiting-run":
        return False
    run = st.one("SELECT 1 AS ok FROM runs WHERE repo_key = ? AND tree = ? AND status = 'submitted' LIMIT 1", (store.repo_key(proj), tree))
    return bool(run)


def _sync_lifecycle(st, proj, cfg, turn_depth):
    task_id = checks.ensure_task(st, proj, "stop_verify", turn_depth)
    if not task_id:
        return None
    state = checks.lifecycle_state(st, task_id)
    if state in RESET_STATES and not _state_current(st, task_id, proj, state):
        checks.move(st, "stop_verify", task_id, "active", "a relevant edit changed the tree")
        state = "active"
    if state == "active":
        checks.move(st, "stop_verify", task_id, "implemented", "a turn ended with a diff against its start")
    try:
        st.execute("stop_verify", "UPDATE tasks SET depth = ? WHERE id = ? AND depth < ?", (turn_depth, task_id, turn_depth))
    except Exception:
        pass
    return task_id


def handle_all(event, cfg):
    sv = cfg.get("stop_verify") or {}
    if sv.get("enabled") is False:
        return []
    harness_name = event.get("harness")
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    if not lg._is_git(proj):
        return []
    st = store.existing_repo(proj)
    if st is None:
        return []
    try:
        if st.newer:
            return []
        turn = lg._latest_turn(st, event.get("session") or "default")
        if not turn:
            return []
        fp = lg.worktree_fingerprint(proj)
        before = json.loads(turn.get("files_json") or "{}")
        now = lg._worktree_snapshot(proj, turn.get("head"))
        touched = lg._touched_files(before, now, proj)
        ignore = cfg.get("verify", {}).get("ignore") or []
        relevant = [p for p in touched if not checks.ignored(p, ignore)]
        changed = (fp != turn.get("fp") or bool(touched))
        items = []
        task = lg.active_task(proj)
        if relevant or (changed and not touched):
            depth = checks.worktree_depth(proj, cfg)
            _sync_lifecycle(st, proj, cfg, depth)
            task = lg.active_task(proj)
        if not changed:
            return []
        ck = cfg.get("checks") or {}
        f = checks.analyze(proj, turn.get("head") or "", touched, cfg, before) if ck.get("enabled", True) else {}
        items.extend(_integrity_items(f, cfg, task))
        state = (task or {}).get("state")
        managed = (cfg.get("ladder") or {}).get("mode") == "managed"
        if sv.get("require_full", True) or sv.get("require_commands", True):
            depth = max(int((task or {}).get("depth") or 0), checks.worktree_depth(proj, cfg)) if task else checks.worktree_depth(proj, cfg)
            required = checks.required_rungs(cfg, depth, proj=proj)
            view = checks.evidence_view(proj, cfg)
            text = checks.status_text(view, required)
            verified = not required or (view["valid"] and all(checks.rung_passes(view, r) for r in required))
            if not verified and not (task and state in ("verified", "complete", "pending-acceptance") and view["valid"]):
                tree = lg.worktree_tree(proj) or ""
                if managed or state in NO_REOPEN_STATES or int(turn.get("reopened") or 0) >= 1:
                    items.insert(0, _item("Lifecycle: %s; %s." % (state or "none", text), "verification", False))
                elif view["highest"] < 0:
                    items.insert(0, _item("Verification: tree %s is unverified; no rung has passed (lifecycle: %s). Report each check as pass, fail, blocked or not-run." % (tree[:7], state or "none"), "verification"))
                else:
                    items.insert(0, _item("Verification: tree %s is not verified (lifecycle: %s). Report each check as pass, fail, blocked or not-run." % (tree[:7], state or "none"), "verification"))
        items.extend(_other_items(f, cfg))
        task = lg.active_task(proj)
        if task and any(i["kind"] != "verification" for i in items):
            if checks.lifecycle_state(st, task["id"]) in ("verified", "pending-acceptance"):
                checks.move(st, "stop_verify", task["id"], "active", "the diff checks found problems in this turn's edits")
                checks.move(st, "stop_verify", task["id"], "implemented", "a turn ended with a diff against its start")
        return items
    except Exception as exc:
        store.hook_error(harness_name, "stop", "stop_verify", proj, "other", "%s: %s" % (type(exc).__name__, exc), "unverified")
        return []
    finally:
        st.close()


def merge(items):
    if not items:
        return None
    opening = [i for i in items if i["reopen"]]
    if not opening:
        first = items[0]
        return {"reopen": False, "reason": first["reason"], "kind": first["kind"]}
    return {"reopen": True, "reason": " ".join(i["reason"] for i in opening), "kind": opening[0]["kind"]}


def handle(event, cfg):
    return merge(handle_all(event, cfg))
