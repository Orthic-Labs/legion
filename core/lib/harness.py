import json
import os
import re

HARNESSES = ("claude", "codex", "agy", "muse", "coderight")
EVENTS = (
    "session_start", "prompt", "pre_tool", "post_tool", "post_tool_batch", "stop", "pre_compact",
    "post_compact", "subagent_start", "model_switch",
)
EVENT_ALIASES = {"post_web": "post_tool", "post_batch": "post_tool_batch", "pre_invocation": "prompt"}
CAN_ASK = {"claude": True, "muse": True, "codex": False, "agy": False, "coderight": True}

SHELL_TOOLS = {"bash", "shell", "run_command", "exec_command", "local_shell", "run_shell_command", "powershell", "shell_command"}
EDIT_TOOLS = {"edit", "multiedit", "edit_file", "notebookedit", "replace", "str_replace"}
WRITE_TOOLS = {"write", "write_file", "create_file"}
PATCH_TOOLS = {"apply_patch"}
WEB_TOOLS = {"webfetch", "websearch", "web_fetch", "web_search", "search_web"}

HOOK_EVENT_NAMES = {
    "session_start": "SessionStart", "prompt": "UserPromptSubmit", "pre_tool": "PreToolUse", "post_tool": "PostToolUse",
    "post_tool_failure": "PostToolUseFailure",
    "post_tool_batch": "PostToolBatch", "stop": "Stop", "pre_compact": "PreCompact", "post_compact": "PostCompact",
    "subagent_start": "SubagentStart", "model_switch": "PreModelSwitch",
}
SEVERITY = {"allow": 0, "ask": 1, "deny": 2, "halt": 3}
_DRIVE = re.compile(r"^[A-Za-z]:[\\/]")


def canonical_event(name):
    return EVENT_ALIASES.get(name, name)


def kind_of(name):
    n = (name or "").lower()
    if not n:
        return "none"
    if n in SHELL_TOOLS:
        return "shell"
    if n in PATCH_TOOLS:
        return "patch"
    if n in EDIT_TOOLS:
        return "edit"
    if n in WRITE_TOOLS:
        return "write"
    if n in WEB_TOOLS:
        return "web"
    if n.startswith("mcp__") or n.startswith("mcp_") or n == "call_mcp_tool":
        return "mcp"
    return "other"


def slash(path):
    return (path or "").replace("\\", "/")


def _is_abs(path):
    return path.startswith("/") or path.startswith("\\") or bool(_DRIVE.match(path))


def _abs(path, proj):
    if not path:
        return ""
    p = slash(path)
    if _is_abs(p):
        return p
    return slash(os.path.normpath(os.path.join(proj or "", p))) if proj else p


def _read(path, limit=400000):
    try:
        if os.path.getsize(path) > limit:
            return ""
        with open(path, encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return ""


def parse_apply_patch(text, proj):
    out = []
    cur = None
    for line in (text or "").split("\n"):
        m = re.match(r"^\*\*\* (Add|Update|Delete) File: (.+)$", line)
        if m:
            cur = {"path": _abs(m.group(2).strip(), proj), "old": [], "new": [], "op": m.group(1).lower()}
            out.append(cur)
            continue
        m = re.match(r"^\*\*\* Move to: (.+)$", line)
        if m and cur is not None:
            cur["moved_to"] = _abs(m.group(1).strip(), proj)
            continue
        if cur is None or line.startswith("*** ") or line.startswith("@@"):
            continue
        if line.startswith("+"):
            cur["new"].append(line[1:])
        elif line.startswith("-"):
            cur["old"].append(line[1:])
    for e in out:
        e["old"], e["new"] = "\n".join(e["old"]), "\n".join(e["new"])
        if e["op"] == "delete":
            e["old"] = _read(e["path"])
    return out


def response_text(resp):
    if resp is None:
        return ""
    if isinstance(resp, str):
        return resp
    if isinstance(resp, dict):
        parts = []
        for k in ("stdout", "stderr", "output", "content", "result", "error", "text"):
            v = resp.get(k)
            if isinstance(v, str) and v:
                parts.append(v)
            elif isinstance(v, list):
                parts.extend(x.get("text", "") if isinstance(x, dict) else str(x) for x in v)
        if parts:
            return "\n".join(parts)
    try:
        return json.dumps(resp, default=str)
    except (TypeError, ValueError):
        return str(resp)


_EXIT_LINE = re.compile(r"^Exit code (-?[0-9]+)$")


def exit_code_from_text(text):
    first = (text or "").split("\n", 1)[0].rstrip("\r ")
    m = _EXIT_LINE.match(first)
    return int(m.group(1)) if m else None


def exit_code_of(resp):
    if isinstance(resp, str):
        return exit_code_from_text(resp)
    if isinstance(resp, dict):
        for key in ("exit_code", "exitCode", "returncode"):
            v = resp.get(key)
            if isinstance(v, int) and not isinstance(v, bool):
                return v
    return None


def error_flag(call, resp):
    for src in (call, resp):
        if isinstance(src, dict):
            for key in ("is_error", "isError"):
                if isinstance(src.get(key), bool):
                    return src[key]
            if src.get("interrupted") is True:
                return True
    return None


def _raw_edits(kind, name, ti, proj):
    n = (name or "").lower()
    if kind == "patch":
        return parse_apply_patch(ti.get("command") or ti.get("patch") or ti.get("input") or "", proj)
    if kind == "write":
        path = _abs(ti.get("file_path") or ti.get("path") or ti.get("Path") or ti.get("TargetFile") or "", proj)
        content = ti.get("content") or ti.get("Content") or ti.get("CodeContent") or ""
        return [{"path": path, "old": _read(path), "new": content, "op": "write", "append": bool(ti.get("Append") or ti.get("append"))}]
    if kind == "edit":
        path = _abs(ti.get("file_path") or ti.get("path") or ti.get("Path") or ti.get("notebook_path") or ti.get("TargetFile") or "", proj)
        if n == "multiedit" or isinstance(ti.get("edits"), list):
            old = "\n".join(str(e.get("old_string") or e.get("find") or "") for e in ti.get("edits") or [])
            new = "\n".join(str(e.get("new_string") or e.get("replace") or "") for e in ti.get("edits") or [])
            return [{"path": path, "old": old, "new": new, "op": "edit"}]
        old = ti.get("old_string") or ti.get("find") or ti.get("Target") or ti.get("TargetContent") or ""
        new = ti.get("new_string") or ti.get("replace") or ti.get("Replacement") or ti.get("ReplacementContent") or ti.get("new_source") or ""
        return [{"path": path, "old": old, "new": new, "op": "edit"}]
    return []


def _finish_edits(raw_edits, proj):
    import lg
    out = []
    for e in raw_edits:
        absolute = slash(e.get("path") or "")
        try:
            rel = lg.norm_path(absolute, proj) if absolute else ""
            outside = False
        except ValueError:
            rel, outside = "", True
        item = {"path": rel, "abs": absolute, "outside": outside, "old": e.get("old") or "", "new": e.get("new") or "", "op": e.get("op") or "edit"}
        if "append" in e:
            item["append"] = bool(e["append"])
        if e.get("moved_to"):
            item["moved_to"] = slash(e["moved_to"])
        out.append(item)
    return out


def payload_cwd(harness, raw):
    raw = raw if isinstance(raw, dict) else {}
    if harness == "agy":
        ws = raw.get("workspacePaths") or []
        return slash((ws[0] if ws else None) or raw.get("cwd") or os.environ.get("LEGION_PROJECT_DIR") or os.environ.get("CLAUDE_PROJECT_DIR") or os.getcwd())
    return slash(raw.get("cwd") or os.environ.get("CLAUDE_PROJECT_DIR") or os.environ.get("LEGION_PROJECT_DIR") or os.getcwd())


def _session(raw_id):
    return re.sub(r"[^A-Za-z0-9_-]", "", raw_id or "default")[:40] or "default"


def _tool_input(value):
    if isinstance(value, dict):
        return value
    if isinstance(value, str):
        try:
            parsed = json.loads(value)
            if isinstance(parsed, dict):
                return parsed
        except ValueError:
            pass
        return {"command": value}
    return {}


def normalize(harness, event, raw, proj=None):
    raw = raw if isinstance(raw, dict) else {}
    event = canonical_event(event)
    if harness == "coderight":
        ev = dict(raw)
        ev.setdefault("v", 1)
        ev["harness"] = "coderight"
        ev["event"] = canonical_event(ev.get("event") or event)
        ev.setdefault("session", "default")
        ev.setdefault("cwd", payload_cwd("coderight", raw))
        ev.setdefault("stop_reentry", False)
        if proj:
            ev["proj"] = proj
        return ev
    cwd = payload_cwd(harness, raw)
    ev = {"v": 1, "harness": harness, "event": event, "cwd": cwd, "stop_reentry": False}
    if proj:
        ev["proj"] = proj
    base = proj or cwd
    if harness == "agy":
        ev["session"] = _session(raw.get("conversationId"))
        tc = raw.get("toolCall") or {}
        name = tc.get("name") or ""
        ti = _tool_input(tc.get("args"))
        kind = kind_of(name)
        if kind != "none" or "toolCall" in raw:
            command = (ti.get("CommandLine") or ti.get("command") or "") if kind == "shell" else None
            ev["tool"] = {"name": name, "kind": kind, "input": ti, "command": command or None, "output": raw.get("error") or None, "output_obj": None, "exit_code": None}
            if kind in ("edit", "write", "patch"):
                ev["edits"] = _finish_edits(_raw_edits(kind, name, ti, base), base)
        if event == "prompt":
            ev["prompt"] = raw.get("lastUserInput") or ""
        if event == "stop":
            ev["final_message"] = None
        ev["stop_reentry"] = bool(raw.get("continuationActive"))
        if raw.get("transcriptPath"):
            ev["transcript_path"] = raw.get("transcriptPath")
        return ev
    ev["session"] = _session(raw.get("session_id") or os.environ.get("MUSE_SESSION_ID"))
    if "tool_name" in raw or event in ("pre_tool", "post_tool"):
        name = raw.get("tool_name") or ""
        ti = _tool_input(raw.get("tool_input"))
        kind = kind_of(name)
        command = None
        if kind == "shell":
            command = ti.get("command") or ti.get("cmd") or ""
            if isinstance(command, list):
                command = " ".join(str(x) for x in command)
        resp = raw.get("tool_response")
        ev["tool"] = {
            "name": name, "kind": kind, "input": ti, "command": command,
            "output": response_text(resp) if "tool_response" in raw else None,
            "output_obj": resp, "exit_code": exit_code_of(resp),
        }
        if raw.get("tool_use_id"):
            ev["tool"]["tool_use_id"] = raw["tool_use_id"]
        if event == "post_tool" and raw.get("hook_event_name") == "PostToolUseFailure":
            text = raw.get("error") if isinstance(raw.get("error"), str) else ""
            ev["tool"].update({"output": text, "output_obj": None, "exit_code": exit_code_from_text(text),
                               "is_error": True, "interrupted": raw.get("is_interrupt") is True, "failure": True})
        if kind in ("edit", "write", "patch"):
            ev["edits"] = _finish_edits(_raw_edits(kind, name, ti, base), base)
    if event == "prompt":
        ev["prompt"] = raw.get("prompt") or ""
    if event == "stop":
        ev["final_message"] = (raw.get("last_assistant_message") or "") if "last_assistant_message" in raw else None
    if event == "post_tool_batch":
        calls = []
        for c in raw.get("tool_calls") or []:
            if not isinstance(c, dict):
                continue
            cn = c.get("tool_name") or ""
            resp = c.get("tool_response")
            call = {"name": cn, "kind": kind_of(cn), "input": c.get("tool_input"), "output": response_text(resp), "exit_code": exit_code_of(resp)}
            if c.get("tool_use_id"):
                call["tool_use_id"] = c["tool_use_id"]
            flag = error_flag(c, resp)
            if flag is not None:
                call["is_error"] = flag
            calls.append(call)
        ev["calls"] = calls
    ev["stop_reentry"] = bool(raw.get("stop_hook_active"))
    if raw.get("trigger") in ("manual", "auto"):
        ev["trigger"] = raw["trigger"]
    if event == "session_start" and raw.get("source") in ("startup", "resume", "clear", "compact"):
        ev["source"] = raw["source"]
    if raw.get("transcript_path"):
        ev["transcript_path"] = raw["transcript_path"]
    if event == "model_switch":
        ev["extra"] = dict((k, raw.get(k)) for k in ("estimated_cache_write_usd", "prompt_cache_warm", "context_tokens", "to_model", "source") if k in raw)
    return ev


def blank_decision():
    return {"decision": "allow", "reason": "", "context": "", "user_message": "", "replace_output": None}


def fill_decision(partial):
    out = blank_decision()
    if isinstance(partial, dict):
        for key in ("decision", "reason", "context", "user_message", "replace_output", "code"):
            if key in partial and partial[key] is not None:
                out[key] = partial[key]
        if "replace_output" in partial:
            out["replace_output"] = partial["replace_output"]
    if out["decision"] not in SEVERITY:
        out["decision"] = "allow"
    return out


def merge(results):
    merged = blank_decision()
    contexts, messages = [], []
    for res in results:
        d = fill_decision(res)
        if d["context"]:
            contexts.append(d["context"])
        if d["user_message"]:
            messages.append(d["user_message"])
        if d["replace_output"] is not None:
            merged["replace_output"] = d["replace_output"]
        if SEVERITY[d["decision"]] > SEVERITY[merged["decision"]]:
            merged["decision"] = d["decision"]
            merged["reason"] = d["reason"]
            if "code" in d:
                merged["code"] = d["code"]
    merged["context"] = "\n".join(contexts)
    merged["user_message"] = "\n".join(messages)
    return merged


def _dump(obj):
    return json.dumps(obj, ensure_ascii=False)


def _hso(event, **kw):
    d = {"hookEventName": HOOK_EVENT_NAMES.get(event, event)}
    d.update(dict((k, v) for k, v in kw.items() if v not in (None, "")))
    return {"hookSpecificOutput": d}


def _replace_text(value):
    if isinstance(value, dict):
        return value.get("stdout") or response_text(value)
    return value if isinstance(value, str) else response_text(value)


def render(harness, event, decision):
    d = fill_decision(decision)
    event = canonical_event(event)
    if harness == "coderight":
        return _dump(d), 0
    if harness == "agy":
        return _render_agy(event, d), 0
    if harness == "claude":
        return _render_claude(event, d), 0
    return _render_codex_muse(harness, event, d), 0


def _stop_reason(d):
    return d["reason"]


def _render_claude(event, d):
    ctx, msg = d["context"], d["user_message"]
    if d["decision"] == "halt":
        out = {"continue": False, "stopReason": d["reason"] or "halted"}
        if msg:
            out["systemMessage"] = msg
        return _dump(out)
    if event == "session_start":
        if msg:
            out = {"systemMessage": msg}
            out.update(_hso(event, additionalContext=ctx))
            return _dump(out)
        return (ctx + "\n") if ctx else ""
    if event == "pre_compact":
        return (ctx + "\n") if ctx else ""
    if event == "post_compact":
        return _dump({"systemMessage": msg}) if msg else ""
    if event == "pre_tool":
        out = {}
        if d["decision"] in ("deny", "ask"):
            out = _hso(event, permissionDecision=d["decision"], permissionDecisionReason=d["reason"], additionalContext=ctx)
        elif ctx:
            out = _hso(event, additionalContext=ctx)
        if msg:
            out["systemMessage"] = msg
        return _dump(out) if out else ""
    if event == "post_tool":
        out = {}
        if d["replace_output"] is not None:
            out = _hso(event, updatedToolOutput=d["replace_output"], additionalContext=ctx)
        elif ctx:
            out = _hso(event, additionalContext=ctx)
        if msg:
            out["systemMessage"] = msg
        return _dump(out) if out else ""
    if event == "stop":
        if d["decision"] == "deny":
            return _dump({"decision": "block", "reason": d["reason"]})
        return _dump({"systemMessage": msg}) if msg else ""
    out = _hso(event, additionalContext=ctx) if ctx else {}
    if msg:
        out["systemMessage"] = msg
    return _dump(out) if out else ""


def _render_codex_muse(harness, event, d):
    ctx, msg = d["context"], d["user_message"]
    if d["decision"] == "halt":
        return _dump({"continue": False, "stopReason": d["reason"] or "halted"})
    if event in ("session_start", "prompt", "subagent_start"):
        out = _hso(event, additionalContext=ctx) if ctx else {}
        if msg:
            out["systemMessage"] = msg
        return _dump(out)
    if event == "pre_tool":
        decision = d["decision"]
        if decision == "ask" and harness == "codex":
            decision = "deny"
        if decision in ("deny", "ask"):
            return _dump(_hso(event, permissionDecision=decision, permissionDecisionReason=d["reason"], additionalContext=ctx))
        return _dump(_hso(event, additionalContext=ctx) if ctx else {})
    if event in ("post_tool", "post_tool_batch"):
        if d["replace_output"] is not None:
            text = _replace_text(d["replace_output"])
            return _dump({"decision": "block", "reason": text + (("\n\n" + ctx) if ctx else "")})
        return _dump(_hso("post_tool", additionalContext=ctx) if ctx else {})
    if event == "stop":
        if d["decision"] == "deny":
            return _dump({"decision": "block", "reason": d["reason"]})
        return _dump({"systemMessage": msg} if msg else {})
    return "{}"


def _render_agy(event, d):
    ctx = d["context"]
    if event == "pre_tool":
        if d["decision"] in ("deny", "ask"):
            return _dump({"decision": "deny" if d["decision"] == "ask" else d["decision"], "reason": d["reason"]})
        return "{}"
    if event in ("session_start", "prompt"):
        if d["decision"] == "halt":
            return _dump({"terminationBehavior": "terminate", "injectSteps": [{"errorMessage": {"userMessage": d["reason"] or "halted"}}]})
        text = "\n".join(x for x in (ctx, d["user_message"]) if x)
        return _dump({"injectSteps": [{"systemMessage": {"systemMessage": text}}]} if text else {})
    if event == "stop":
        return _dump({"decision": "continue", "reason": d["reason"]} if d["decision"] == "deny" else {})
    return "{}"
