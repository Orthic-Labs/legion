import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import named_skill
import orders

LOG_FILE = "skill-starts.jsonl"
SHELL_TOOLS = ("bash", "shell", "shell_command", "powershell")
NUDGE_WINDOW_S = 120

DEBUGGER_NUDGE = "Legion: a command failed. Load legion:debugger with the Skill tool and find the root cause before the next attempt."
COMMIT_NUDGE = "Legion: this is a git commit. Use legion:commit (load it with the Skill tool) for the review, verify and commit workflow."

CHECK_SUBCOMMANDS = ("build", "test", "check", "clippy", "nextest", "bench")
NODE_TOOLS = ("pnpm", "npm", "yarn", "bun")
ALWAYS_CHECK = ("xcodebuild", "gradle", "gradlew", "gate", "run-batch.sh", "rightkit-host-gate")


def telemetry_path():
    return os.path.join(os.path.expanduser("~"), ".legion", "telemetry", LOG_FILE)


def slash_skill(prompt, known):
    text = prompt.lstrip()
    if text.startswith("<command-name>"):
        word = text[len("<command-name>"):].split("</command-name>", 1)[0]
    else:
        parts = text.split()
        word = parts[0] if parts else ""
    word = word.strip()
    if not word.startswith("/"):
        return None
    name = word[1:].lower()
    if name.startswith("legion:"):
        return name if len(name) > len("legion:") else None
    if name and ":" not in name and "/" not in name:
        full = "legion:" + name
        if known(full):
            return full
    return None


def tool_skill(event, known):
    tool = orders.tool_of(event)
    if tool.get("name") != "Skill":
        return None, None
    inputs = tool.get("input") if isinstance(tool.get("input"), dict) else {}
    raw = inputs.get("skill")
    if not isinstance(raw, str) or not raw.strip():
        return None, None
    name = raw.strip().lower().lstrip("/")
    if name.startswith("legion:"):
        return name, (name if len(name) > len("legion:") else None)
    full = "legion:" + name
    return name, (full if ":" not in name and known(full) else None)


def _known(full):
    return full in named_skill.catalog()


def log_start(event, skill):
    path = telemetry_path()
    os.makedirs(os.path.dirname(path), exist_ok=True)
    line = json.dumps({
        "ts": orders.now(),
        "skill": skill,
        "host": event.get("harness") or "claude",
        "cwd": event.get("cwd") or "",
        "session": orders.session_of(event),
    }, separators=(",", ":"))
    with open(path, "a", encoding="utf-8") as handle:
        handle.write(line + "\n")


def is_check_command(words):
    prog, rest = orders.program(words)
    if prog == "cargo":
        return orders.subcommand(rest) in CHECK_SUBCOMMANDS
    if prog in NODE_TOOLS:
        return any(w.lower().startswith(("test", "build")) for w in rest)
    if prog == "swift":
        return orders.subcommand(rest) in ("build", "test")
    return prog in ALWAYS_CHECK


def commit_loaded(proj, session):
    rows = orders.repo_rows(proj, "SELECT data_json FROM events WHERE kind = 'skill_call' ORDER BY id DESC LIMIT 400")
    for (raw,) in rows:
        data = orders.data_of(raw)
        if data.get("session") == session and (data.get("skill") or "").endswith("commit"):
            return True
    return False


def recently_nudged(proj, session):
    rows = orders.repo_rows(proj, "SELECT ts, data_json FROM events WHERE kind = 'commit_nudged' ORDER BY id DESC LIMIT 20")
    stamp = orders.now()
    for ts, raw in rows:
        if orders.data_of(raw).get("session") == session and stamp - ts <= NUDGE_WINDOW_S:
            return True
    return False


def commit_nudge(event):
    command = orders.command_of(event)
    if not command or not any(orders.is_git_commit(w) for w in orders.shell_commands(command)):
        return None
    proj = orders.proj_of(event)
    session = orders.session_of(event)
    if commit_loaded(proj, session) or recently_nudged(proj, session):
        return None
    orders.emit(proj, "commit_nudged", {"session": session})
    return {"context": COMMIT_NUDGE}


def _post(event):
    tool = orders.tool_of(event)
    name = tool.get("name") or ""
    if name == "Skill":
        failed = isinstance(tool.get("exit_code"), int) and tool["exit_code"] != 0
        raw, skill = tool_skill(event, _known)
        if failed or raw is None:
            return None
        proj = orders.proj_of(event)
        orders.emit(proj, "skill_call", {"session": orders.session_of(event), "skill": raw})
        if skill:
            log_start(event, skill)
        return None
    if name.lower() not in SHELL_TOOLS and tool.get("kind") != "shell":
        return None
    command = orders.command_of(event)
    if not command:
        return None
    commands = orders.shell_commands(command)
    if orders.failed_run(event) and any(is_check_command(w) for w in commands):
        return {"context": DEBUGGER_NUDGE}
    if tool.get("exit_code") in (None, 0) and any(orders.is_git_commit(w) for w in commands):
        return commit_nudge(event)
    return None


def _prompt(event):
    prompt = event.get("prompt")
    if not isinstance(prompt, str) or not orders.typed(prompt):
        return None
    skill = slash_skill(prompt, _known)
    if skill:
        log_start(event, skill)
    return None


def handle(event, cfg):
    if not orders.port(cfg, "skill_records"):
        return None
    name = event.get("event")
    if name == "prompt":
        return _prompt(event)
    if name == "post_tool":
        return _post(event)
    if name == "pre_tool":
        return commit_nudge(event)
    return None
