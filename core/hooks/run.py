#!/usr/bin/env python3
import importlib
import json
import os
import re
import sys
import threading
import time

HOOKS_DIR = os.path.dirname(os.path.realpath(__file__))
LIB_DIR = os.path.normpath(os.path.join(HOOKS_DIR, "..", "lib"))
sys.path.insert(0, LIB_DIR)
sys.path.insert(0, HOOKS_DIR)

HOOKS = (
    "session_start", "prompt", "pre_invocation", "pre_tool", "post_tool", "post_web", "post_tool_batch", "post_batch", "stop",
    "pre_compact", "post_compact", "subagent_start", "model_switch",
)
FILES = {"squeeze": "post_tool", "router": "prompt_router"}
MANDATORY = frozenset(["bash_gate", "edit_guard", "stop_verify", "stop_arbiter", "loop_guard", "run_halt"])
CORE = frozenset(["session_start", "record_turn", "subagent_start", "model_switch", "pre_tool", "pre_invocation"])
STOP_MODULES = ("stop_verify", "named_skill", "progress", "designer")
ORDER = {
    "session_start": ["session_start", "orders", "blueprint_status"],
    "prompt": ["record_turn", "run_halt", "orders", "named_skill", "skill_records", "router"],
    "pre_tool_shell": ["bash_gate", "run_halt", "skill_records"],
    "pre_tool_edit": ["edit_guard"],
    "post_tool": ["run_halt", "skill_records", "progress", "designer", "loop_guard", "squeeze", "injection_screen"],
    "post_tool_batch": ["loop_guard"],
    "stop": list(STOP_MODULES),
    "pre_compact": ["precompact"],
    "post_compact": ["postcompact"],
    "subagent_start": ["subagent_start", "blueprint_status"],
    "model_switch": ["model_switch"],
}
TIMEOUTS = {
    "session_start": 10, "prompt": 8, "pre_tool_shell": 8, "pre_tool_edit": 5, "post_tool": 10, "post_web": 6, "post_tool_batch": 5,
    "stop": 20, "pre_compact": 15, "post_compact": 10, "subagent_start": 3, "model_switch": 5, "pre_invocation": 8,
}
DESTRUCTIVE = re.compile(r"\bgit\s+(push|reset\s+--hard|clean|branch\s+-D|filter-|rebase)\b|\brm\s+-\w*r|Remove-Item\b.*-Recurse|\b(rd|rmdir|del)\s+/s", re.I)
OPTIONAL_OFF = "LEGION_HOOK_OFF"


def _off():
    return set(x.strip() for x in os.environ.get(OPTIONAL_OFF, "").split(",") if x.strip())


def _toplevel(path):
    import subprocess
    try:
        r = subprocess.run(["git", "rev-parse", "--show-toplevel"], cwd=path, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=3)
        text = r.stdout.decode("utf-8", "replace").strip()
        return text.replace("\\", "/") if r.returncode == 0 and text else None
    except Exception:
        return None


def _hook_kind(event):
    tool = event.get("tool") or {}
    return tool.get("kind")


def classify_op(event, cfg):
    name = event.get("event")
    if name == "stop":
        return "claim"
    tool = event.get("tool") or {}
    kind = tool.get("kind")
    if kind == "shell":
        cmd = tool.get("command") or ""
        try:
            import checks
            entries = checks.parse_shell(cmd)
            if checks.is_class_a(" ".join(e["text"] for e in entries[:1]), cfg, cmd) or any(
                    re.search(r"^rightkit-host-gate\b[^\n]*--to[ =]check\b", e["text"]) for e in entries):
                return "class_a"
            if DESTRUCTIVE.search(cmd):
                return "destructive"
            if checks.submission_kind(cmd, cfg, entries) or checks.expensive_index(cfg, entries) is not None:
                return "build"
        except Exception:
            if DESTRUCTIVE.search(cmd):
                return "destructive"
        return "read"
    if kind in ("edit", "write", "patch"):
        try:
            import checks
            for e in event.get("edits") or []:
                state, _rel = checks.path_state(e.get("abs") or e.get("path") or "", event.get("proj") or "", cfg)
                if state in ("policy", "protected", "escape"):
                    return "protected_edit"
        except Exception:
            return "protected_edit"
        return "edit"
    return "read"


def fallback(event, cfg, op_class):
    if event.get("event") == "pre_tool" and op_class in ("destructive", "build", "protected_edit"):
        return {"decision": "deny", "reason": "[legion] a mandatory hook module failed; %s operations are refused until it is repaired (lg-doctor lists the error)." % op_class.replace("_", " "), "code": "hook_failure"}
    return {}


def _call(name, event, cfg, handle_name="handle"):
    file = FILES.get(name, name)
    mod = importlib.import_module(file)
    fn = getattr(mod, handle_name, None)
    if fn is None:
        raise AttributeError("%s has no %s" % (file, handle_name))
    return fn(event, cfg)


OP_NAMES = {"protected_edit": "protected-edit", "claim": "verify", "class_a": "verify"}


def _record_failure(event, name, exc, op_class, outcome):
    op_class = OP_NAMES.get(op_class, op_class)
    try:
        import store
        store.hook_error(event.get("harness"), event.get("event"), name, event.get("proj"), op_class, "%s: %s" % (type(exc).__name__, exc), outcome)
    except Exception:
        pass


def _hook_key(hook, event):
    if hook == "pre_tool":
        return "pre_tool_edit" if _hook_kind(event) in ("edit", "write", "patch") else "pre_tool_shell"
    return hook


def run_pre_tool(event, cfg, deadline_at):
    key = _hook_key("pre_tool", event)
    results = []
    op_class = None
    off = _off()
    for name in ORDER[key]:
        if name not in MANDATORY and name in off:
            continue
        if time.time() > deadline_at:
            break
        try:
            res = _call(name, event, cfg)
        except Exception as exc:
            op_class = op_class or classify_op(event, cfg)
            _record_failure(event, name, exc, op_class, "denied" if name in MANDATORY else "allowed")
            if name in MANDATORY:
                res = fallback(event, cfg, op_class)
            else:
                res = None
        if res:
            results.append(res)
            if res.get("decision") in ("deny", "halt"):
                break
    return results


def _convert_ask(event, cfg, merged):
    import harness
    if merged.get("decision") != "ask":
        return merged
    policy = (cfg.get("interrupt") or {}).get("policy") or "minimal"
    if harness.CAN_ASK.get(event.get("harness"), False) and policy != "none":
        return merged
    import pre_tool
    return pre_tool.convert_ask(event, cfg, merged)


def run_stop(event, cfg, deadline_at):
    results = []
    off = _off()
    for name in ORDER["stop"]:
        if name != "stop_verify" and name in off:
            continue
        if time.time() > deadline_at:
            break
        try:
            file = FILES.get(name, name)
            mod = importlib.import_module(file)
            if hasattr(mod, "handle_all"):
                got = mod.handle_all(event, cfg)
            else:
                one = mod.handle(event, cfg)
                got = [one] if one else []
        except Exception as exc:
            _record_failure(event, name, exc, "claim", "unverified" if name in MANDATORY else "allowed")
            continue
        for item in got or []:
            if isinstance(item, dict) and "reopen" in item:
                entry = {"module": name, "reopen": bool(item.get("reopen")), "reason": item.get("reason") or "", "kind": item.get("kind")}
                if "bp_condition" in item:
                    entry["bp_condition"] = item["bp_condition"]
                results.append(entry)
    event["stop_results"] = results
    try:
        import stop_arbiter
        return [stop_arbiter.handle(event, cfg)]
    except Exception as exc:
        _record_failure(event, "stop_arbiter", exc, "claim", "unverified")
        return []


def run_generic(hook, event, cfg, deadline_at):
    key = hook
    names = list(ORDER.get(key, []))
    results = []
    off = _off()
    for name in names:
        if name not in MANDATORY and name not in CORE and name in off:
            continue
        if time.time() > deadline_at:
            break
        if name == "loop_guard" and key == "post_tool" and event.get("harness") == "claude":
            continue
        try:
            if name == "record_turn":
                import lg
                lg.record_turn(event, cfg)
                continue
            res = _call(name, event, cfg)
        except Exception as exc:
            _record_failure(event, name, exc, "squeeze" if name == "squeeze" else "other", "allowed")
            continue
        if res:
            results.append(res)
            if isinstance(res, dict) and res.get("decision") in ("deny", "halt"):
                break
    return results


def dispatch(hook, event, cfg, deadline_at):
    canonical = event["event"]
    if hook == "pre_invocation":
        results = []
        try:
            res = _call("pre_invocation", event, cfg)
            if res:
                results.append(res)
        except Exception as exc:
            _record_failure(event, "pre_invocation", exc, "other", "allowed")
        if event.pop("_new_prompt", False):
            results.extend(run_generic("prompt", event, cfg, deadline_at))
        return results
    if canonical == "pre_tool":
        return run_pre_tool(event, cfg, deadline_at)
    if canonical == "stop":
        return run_stop(event, cfg, deadline_at)
    return run_generic(canonical, event, cfg, deadline_at)


def _emit(harness_name, canonical, decision, lock, state):
    import harness
    with lock:
        if state["done"]:
            return
        state["done"] = True
        text, _code = harness.render(harness_name, canonical, decision)
        if text:
            sys.stdout.write(text)
            sys.stdout.flush()


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if len(argv) < 2 or argv[1] not in HOOKS:
        sys.stderr.write("usage: run.py <harness> <event>\n")
        return 0
    harness_name, hook = argv[0], argv[1]
    started = time.time()
    lock = threading.Lock()
    state = {"done": False}
    canonical = hook
    event = {"event": hook, "harness": harness_name}
    cfg = {}
    try:
        import harness
        import lg
        canonical = harness.canonical_event(hook)
        try:
            text = sys.stdin.read()
            raw = json.loads(text) if text.strip() else {}
        except Exception:
            raw = {}
        event = harness.normalize(harness_name, hook, raw)
        cwd = event.get("cwd") or os.getcwd()
        proj = _toplevel(cwd) or cwd.replace("\\", "/")
        os.environ["LEGION_PROJECT_DIR"] = proj
        event["proj"] = proj
        event["cwd"] = event.get("cwd") or proj
        cfg = lg.load_config(proj)
        key = _hook_key(canonical, event) if canonical == "pre_tool" else ("post_web" if hook == "post_web" else canonical)
        timeout = TIMEOUTS.get(key, TIMEOUTS.get(canonical, 8))
        budget = max(1.0, timeout - 1.0)
        deadline_at = started + budget

        def on_deadline():
            with lock:
                if state["done"]:
                    return
            op_class = classify_op(event, cfg)
            _record_failure(event, "dispatcher", TimeoutError("deadline of %.0f s passed" % budget), op_class, "denied" if op_class in ("destructive", "build", "protected_edit") else "allowed")
            _emit(harness_name, canonical, fallback(event, cfg, op_class), lock, state)
            sys.stdout.flush()
            os._exit(0)

        timer = threading.Timer(budget, on_deadline)
        timer.daemon = True
        timer.start()
        results = dispatch(hook, event, cfg, deadline_at - 0.2)
        merged = harness.merge(results)
        if canonical == "pre_tool":
            merged = _convert_ask(event, cfg, merged)
        timer.cancel()
        _emit(harness_name, canonical, merged, lock, state)
    except SystemExit:
        raise
    except BaseException as exc:
        _record_failure(event, "dispatcher", exc, "other", "allowed")
        try:
            _emit(harness_name, canonical, {}, lock, state)
        except Exception:
            pass
    return 0


if __name__ == "__main__":
    sys.exit(main())
