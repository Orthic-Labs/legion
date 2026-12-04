import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import orders

SHELL_TOOLS = ("bash", "shell", "shell_command", "powershell")
FALLBACK_WINDOW_S = 600

INSTALL_TARGETS = (
    "/applications/",
    "program files",
    "appdata",
    ".local/bin",
    "/usr/local/bin",
    ".cargo/bin",
)
COPIERS = ("cp", "mv", "ditto", "rsync", "install", "copy", "xcopy", "robocopy", "copy-item", "move-item")
INSTALLERS = ("installer", "msiexec", "right-ctl")
READS = ("version", "shasum", "sha256", "get-filehash", "b3sum", "codesign -dv")
WHERE = (
    "/applications/",
    "program files",
    "appdata",
    "right-ctl",
    "legion --version",
    "installed",
    ".local/bin",
    "/usr/local/bin",
)
PRINTERS = ("echo", "printf")
HEDGES = ("will", "ll", "not", "if", "once", "after", "before", "until", "no", "nothing", "never", "without")
SENTENCE_END = re.compile(r"[.!?;]")
TOKEN = re.compile(r"[^\W_]+", re.UNICODE)

ATTEMPT_REASON = "Recorded: an install command ran this turn; no read-back of the installed version is recorded."
WARNING = "The message says installed; no read-back is recorded."


def _flat(words):
    return " ".join(words).replace("\\", "/").lower()


def is_install(words):
    prog, rest = orders.program(words)
    flat = _flat(rest)
    if prog in INSTALLERS:
        return True
    if prog == "cargo" and orders.subcommand(rest) == "install":
        return True
    if prog == "adb" and orders.subcommand(rest) == "install":
        return True
    if prog == "xcrun" and "simctl" in rest and "install" in rest:
        return True
    if prog in COPIERS:
        return any(t in flat for t in INSTALL_TARGETS)
    return False


def is_readback(words):
    prog, rest = orders.program(words)
    if prog in PRINTERS or not prog:
        return False
    flat = _flat(words)
    return any(r in flat for r in READS) and any(w in flat for w in WHERE)


def says_installed(message):
    fenced = False
    for line in message.lower().splitlines():
        if line.lstrip().startswith("```"):
            fenced = not fenced
        if fenced:
            continue
        for sentence in SENTENCE_END.split(line):
            tokens = TOKEN.findall(sentence)
            if "installed" not in tokens:
                continue
            if "n't" in sentence or any(t in HEDGES for t in tokens):
                continue
            return True
    return False


def _post(event):
    tool = orders.tool_of(event)
    if tool.get("kind") != "shell" and (tool.get("name") or "").lower() not in SHELL_TOOLS:
        return None
    command = orders.command_of(event)
    if not command or orders.failed_run(event):
        return None
    commands = orders.shell_commands(command)
    session = orders.session_of(event)
    proj = orders.proj_of(event)
    if any(is_install(w) for w in commands):
        orders.emit(proj, "install_attempt", {"session": session})
    if any(is_readback(w) for w in commands):
        orders.emit(proj, "install_readback", {"session": session})
    return None


def turn_start(st, session):
    rows = orders.rows_of(st, "SELECT ts FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", (session,))
    if rows:
        return rows[0][0]
    return orders.now() - FALLBACK_WINDOW_S


def _result(reopen=False, reason=""):
    return {"reopen": reopen, "reason": reason, "kind": "progress"}


def _stop(event):
    proj = orders.proj_of(event)
    session = orders.session_of(event)
    attempt = None
    readback = None
    st = orders.repo_open(proj)
    if st is not None:
        try:
            rows = orders.rows_of(
                st,
                "SELECT id, kind, data_json FROM events WHERE kind IN ('install_attempt', 'install_readback') "
                "AND ts >= ? ORDER BY id DESC LIMIT 200",
                (turn_start(st, session),),
            )
        finally:
            st.close()
        for row_id, kind, raw in rows:
            if orders.data_of(raw).get("session") != session:
                continue
            if kind == "install_readback" and readback is None:
                readback = row_id
            if kind == "install_attempt" and attempt is None:
                attempt = row_id
            if attempt is not None and readback is not None:
                break
    if attempt is not None and (readback is None or readback < attempt):
        return _result(True, ATTEMPT_REASON)
    message = event.get("final_message")
    if isinstance(message, str) and readback is None and says_installed(message):
        return _result(False, WARNING)
    return _result()


def handle(event, cfg):
    if not orders.port(cfg, "progress"):
        return None
    name = event.get("event")
    if name == "post_tool":
        return _post(event)
    if name == "stop":
        return _stop(event)
    return None
