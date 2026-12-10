import json
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store

PREFIX = "[legion rule] "


def _out(reason, code, context=""):
    return {"decision": "deny", "reason": PREFIX + reason, "context": context, "code": code}


def _lane_scope():
    raw = os.environ.get("LEGION_LANE_SCOPE") or ""
    if raw:
        return [g.strip() for g in raw.replace("\n", ",").split(",") if g.strip()]
    return None


def _worker_scope(proj, task):
    env = _lane_scope()
    if env:
        return env
    row = checks.guard_value(proj, "lane")
    if row:
        try:
            parsed = json.loads(row)
            if isinstance(parsed, list):
                return [g for g in parsed if isinstance(g, str)]
        except ValueError:
            return [g.strip() for g in row.replace("\n", ",").split(",") if g.strip()]
    if os.environ.get("LEGION_WORKER") and task and task.get("scope"):
        return [g for g in task["scope"] if isinstance(g, str)]
    return None


def _in_scope(rel, scope):
    for g in scope:
        g = g.replace("\\", "/")
        if checks.under(rel, g.rstrip("*").rstrip("/")) and g.endswith(("*", "/")):
            return True
        if rel == g or lg._glob_match(rel, g):
            return True
    return False


def _weakened(e, rel, task):
    if not checks.TEST_PATH.search(rel):
        return None
    new, old = e.get("new") or "", e.get("old") or ""
    if e.get("op") == "write" and e.get("append"):
        old = ""
    n_old, n_new = len(checks.ASSERT.findall(old)), len(checks.ASSERT.findall(new))
    if e.get("op") == "delete":
        if not old or n_old:
            return "Deletes the test file `%s`." % rel
        return None
    if n_new < n_old:
        return "This edit removes %d assertion(s) from the test `%s`; weakening a test to get a pass is not a fix." % (n_old - n_new, rel)
    if len(checks.TEST_SKIP.findall(new)) > len(checks.TEST_SKIP.findall(old)):
        return "This edit adds a skip or only marker to the test `%s`." % rel
    taut_new = sum(1 for ln in new.split("\n") if checks.is_tautology(ln))
    taut_old = sum(1 for ln in old.split("\n") if checks.is_tautology(ln))
    if taut_new > taut_old:
        return "This edit adds an assertion that cannot fail to the test `%s`." % rel
    return None


def _check_one(e, proj, cfg, freeze, scope, task, notes):
    target = e.get("abs") or e.get("path") or ""
    if not target:
        return None
    state, rel = checks.path_state(target, proj, cfg)
    if state in ("policy", "protected"):
        return _out("`%s` is protected: it holds Legion's state or policy, or secrets, or version-control internals. Ask the owner to change it." % rel, "protected")
    if state == "frozen":
        return _out(checks.frozen_reason(rel, proj), "frozen_path")
    if state == "escape":
        return _out("`%s` resolves outside the repository through a link, and links are not followed for edits. Ask the owner." % (e.get("path") or target), "protected")
    if state == "external" or rel is None:
        return None
    if freeze and not checks.under(rel, freeze) and not rel.startswith(".legion/"):
        return _out("Edits are frozen to `%s/`. `%s` is outside it; ask the owner before widening scope." % (freeze.rstrip("/"), rel), "frozen")
    if scope is not None and not _in_scope(rel, scope):
        return _out("`%s` is outside this assignment's scope (%s). Report it to the lead instead of editing it." % (rel, ", ".join(scope[:4])), "scope")
    why = _weakened(e, rel, task)
    if why and not checks.task_names_path(task, rel):
        return _out(why + " Restore it, or have the task name this change.", "test_weakened")
    new, old = e.get("new") or "", e.get("old") or ""
    if len(checks.SUPPRESS.findall(new)) > len(checks.SUPPRESS.findall(old)):
        notes.append("adds a lint or type suppression to `%s`: only acceptable with a reason stated in your reply" % rel)
    if checks.GATE_PATH.search(rel):
        notes.append("`%s` is CI or quality-gate configuration: say in your reply why it must change" % rel)
    elif checks.LOCKFILE.search(rel) or any(lg._glob_match(rel, p) for p in (cfg.get("edits") or {}).get("note") or []):
        notes.append("`%s` is a lockfile: regenerate it with the package manager rather than editing it by hand" % rel)
    return None


def _raise_depth(proj, cfg, edits, task, notes):
    if not task:
        return
    top = 0
    for e in edits:
        try:
            rel = lg.norm_path(e.get("abs") or e.get("path") or "", proj)
        except ValueError:
            continue
        top = max(top, checks.edit_depth(rel, cfg))
    if top >= 3 and int(task.get("depth") or 0) < 3:
        st = store.existing_repo(proj)
        if st is not None:
            try:
                st.execute("edit_guard", "UPDATE tasks SET depth = 3 WHERE id = ?", (task["id"],))
            except Exception:
                pass
            finally:
                st.close()
        notes.append("this edit touches a critical path (L3); get a design call before going further")


def handle(event, cfg):
    edits = event.get("edits") or []
    if not edits:
        return None
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    freeze = checks.guard_value(proj, "freeze")
    task = lg.active_task(proj)
    scope = _worker_scope(proj, task)
    notes = []
    for e in [x for e in edits for x in (e, {"path": e["moved_to"], "op": "write"} if e.get("moved_to") else None) if x]:
        res = _check_one(e, proj, cfg, freeze, scope, task, notes)
        if res:
            try:
                store.append_event(proj, "edit", {"decision": "deny", "code": res["code"], "path": (e.get("path") or "")[:200]},
                                   session=event.get("session"), harness=event.get("harness"))
            except Exception:
                pass
            return res
    _raise_depth(proj, cfg, edits, task, notes)
    if notes:
        return {"context": "legion: this edit " + " and ".join(notes) + "."}
    return None
