import os
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
LIB = os.path.normpath(os.path.join(HERE, "..", "lib"))
ROUTER = os.path.normpath(os.path.join(HERE, "..", "router"))

FAILURE_WINDOW_S = 3600
_CACHE = {}


def _load():
    if "mod" not in _CACHE:
        for path in (LIB, ROUTER):
            if path not in sys.path:
                sys.path.insert(0, path)
        import classify as router
        import lg
        _CACHE["mod"] = (router, lg)
    return _CACHE["mod"]


def _enabled(cfg):
    router = (cfg or {}).get("router")
    if not isinstance(router, dict):
        return True
    return bool(router.get("enabled", True))


def facts_for(proj):
    router, lg = _load()
    facts = {"failure": False, "task_depth": 0, "paths": []}
    try:
        task = lg.active_task(proj)
    except Exception:
        task = {}
    if task:
        depth = task.get("depth")
        if isinstance(depth, int) and not isinstance(depth, bool):
            facts["task_depth"] = depth
        scope = task.get("scope")
        if isinstance(scope, list):
            facts["paths"] = [p for p in scope if isinstance(p, str)]
    try:
        import store
        st = store.existing_repo(proj)
    except Exception:
        st = None
    if st is not None:
        try:
            key = lg._task_key(proj, task)
            row = st.one("SELECT COUNT(*) AS c FROM failures WHERE task_key = ? AND last_ts >= ?", (key, int(time.time()) - FAILURE_WINDOW_S))
            facts["failure"] = bool(row and row["c"])
        except Exception:
            pass
        finally:
            st.close()
    return facts


def route_for(prompt, proj, cfg, ask=None, trace=None, use_facts=True):
    router, lg = _load()
    rules = router.load_rules()
    facts = facts_for(proj) if use_facts else None
    return router.classify(prompt, cfg, rules, facts=facts, ask=ask, trace=trace)


def record(proj, route, session=None, harness=None, shadow=None):
    router, lg = _load()
    data = dict(route)
    if session:
        data["session"] = session
    if harness:
        data["harness"] = harness
    lg.record_event(proj, "route", data)
    if shadow:
        lg.record_event(proj, "route_shadow", {"role": shadow.get("role"), "p": shadow.get("p"), "tier0_role": route.get("role"), "session": session})


def silent(route):
    cond = route.get("conditions") or {}
    return route.get("role") is None and route.get("risk") == "L0" and not cond.get("critical_path") and not cond.get("failure")


def handle(event, cfg):
    if event.get("event") != "prompt" or not _enabled(cfg):
        return None
    prompt = event.get("prompt")
    if not isinstance(prompt, str) or not prompt.strip():
        return None
    router, lg = _load()
    if not router.is_typed(prompt):
        return None
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    trace = {}
    route = route_for(prompt, proj, cfg, trace=trace)
    try:
        record(proj, route, session=event.get("session"), harness=event.get("harness"), shadow=trace.get("tier1") if (cfg.get("router") or {}).get("shadow", True) else None)
    except Exception:
        pass
    if silent(route):
        return None
    return {"context": router.route_line(route)}
