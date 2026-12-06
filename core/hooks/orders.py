import json
import os
import re
import sqlite3
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
LIB = os.path.normpath(os.path.join(HERE, "..", "lib"))

WRITER = "orders"
ORDER_MAX = 2000
DEFAULT_BUDGET = 4096

NOT_TYPED_PREFIXES = (
    "[Pulse Chat",
    "Another Claude session sent a message",
    "<cross-session-message",
    "<task-notification>",
    "<system-reminder>",
    "<side-sessions-event>",
    "<scheduled-task",
    "<ci-monitor-event>",
    "Stop hook feedback:",
    "[SYSTEM NOTIFICATION",
)
NOT_TYPED_MARKERS = ("Generate 0 to 3 hyperpersonalized suggestions",)
OPENERS = (
    "from now on",
    "always",
    "never",
    "no more",
    "every time",
    "standing rule",
    "pass this to all",
    "all chats",
)
QUOTE_MARKS = ('"', "“", "'")

HEADER_START = "Adrian's standing orders, his own words recorded by the hook, each holding until he drops it:"
HEADER_PROMPT = "New standing orders Adrian typed in another chat, his own words; follow them from now on:"

DROP_RE = re.compile(
    r"\bdrop\s+(?:standing\s+)?orders?\s+(#?[0-9]+(?:\s*(?:,|and|&)\s*#?[0-9]+)*)",
    re.I,
)
CLAUSE_END = re.compile(r"(?<=[.!?\n;:])")

WRAPPERS = ("env", "time", "nohup", "command", "exec", "sudo", "nice", "xargs")
SHELLS = ("sh", "bash", "zsh", "dash", "cmd", "powershell", "pwsh")
HEREDOC = re.compile(r"<<-?[ \t]*(['\"]?)([A-Za-z_][A-Za-z0-9_]*)\1[^\n]*\n.*?\n[ \t]*\2[ \t]*(?=\n|$)", re.S)

_CACHE = {}


def _lg():
    if "lg" not in _CACHE:
        if LIB not in sys.path:
            sys.path.insert(0, LIB)
        import lg
        _CACHE["lg"] = lg
    return _CACHE["lg"]


def _store():
    if "store" not in _CACHE:
        if LIB not in sys.path:
            sys.path.insert(0, LIB)
        import store
        _CACHE["store"] = store
    return _CACHE["store"]


def now():
    return int(time.time())


def port(cfg, name):
    ports = (cfg or {}).get("ports")
    if not isinstance(ports, dict):
        return True
    return bool(ports.get(name, True))


def session_of(event):
    return event.get("session") or "default"


def proj_of(event):
    return event.get("proj") or event.get("cwd") or os.getcwd()


def user_store():
    return _store().open_user()


def repo_open(proj):
    return _store().try_repo(proj)


def rows_of(st, sql, args=()):
    try:
        return [tuple(row.values()) for row in st.rows(sql, args)]
    except sqlite3.Error:
        return []


def repo_rows(proj, sql, args=()):
    st = repo_open(proj)
    if st is None:
        return []
    try:
        return rows_of(st, sql, args)
    finally:
        st.close()


def emit(proj, kind, data):
    try:
        lg = _lg()
    except ImportError:
        _store().append_event(proj, kind, data, session=data.get("session"), harness=data.get("harness"))
        return
    lg.record_event(proj, kind, data)


def typed(prompt):
    text = prompt.lstrip()
    if not text:
        return False
    if any(text.startswith(p) for p in NOT_TYPED_PREFIXES):
        return False
    return not any(m in text for m in NOT_TYPED_MARKERS)


EMBEDDED = re.compile(r"<(cross-session-message|pasted_content|task-notification|system-reminder|side-sessions-event|scheduled-task|ci-monitor-event)\b[^>]*>.*?(</\1>|\Z)|^\s*\[Pulse Chat\b.*\Z", re.S | re.M)


def strip_embedded(prompt):
    return EMBEDDED.sub("", prompt)


def strip_quoted(prompt):
    out = []
    fenced = False
    for line in strip_embedded(prompt).split("\n"):
        s = line.strip()
        if s.startswith("```"):
            fenced = not fenced
            continue
        if fenced or s.startswith(">"):
            continue
        out.append(line)
    return "\n".join(out)


def is_order(prompt):
    if not any(o in strip_embedded(prompt).lower() for o in OPENERS):
        return False
    for clause in CLAUSE_END.split(strip_quoted(prompt)):
        c = clause.strip()
        low = c.lower()
        if low.startswith("please "):
            low = low[7:]
        if not low or c[:1] in QUOTE_MARKS or low[:1] in QUOTE_MARKS:
            continue
        if any(low.startswith(o) for o in OPENERS) and not c.endswith("?") and not low.startswith("never mind"):
            return True
    return False


def drop_ids(prompt):
    m = DROP_RE.search(prompt)
    return [int(x) for x in re.findall(r"[0-9]+", m.group(1))] if m else []


def classify(prompt):
    if not typed(prompt):
        return {"typed": False, "order": None, "drop": []}
    dropped = drop_ids(prompt)
    if dropped:
        return {"typed": True, "order": None, "drop": dropped}
    text = prompt.lstrip()
    if text.startswith("/order "):
        return {"typed": True, "order": text[7:].strip()[:ORDER_MAX], "drop": []}
    if is_order(prompt):
        return {"typed": True, "order": strip_embedded(prompt).strip()[:ORDER_MAX], "drop": []}
    return {"typed": True, "order": None, "drop": []}


def data_of(raw):
    try:
        value = json.loads(raw or "{}")
    except ValueError:
        return {}
    return value if isinstance(value, dict) else {}


def _ids(raw):
    try:
        value = json.loads(raw or "[]")
    except ValueError:
        return []
    return [i for i in value if isinstance(i, int)] if isinstance(value, list) else []


def live_orders(st):
    rows = [(r["id"], r["session"], r["text"], r["drop_json"]) for r in st.rows(
        "SELECT id, session, text, drop_json FROM orders ORDER BY id")]
    dropped = set()
    for row in rows:
        dropped.update(_ids(row[3]))
    return rows, [r for r in rows if not _ids(r[3]) and r[0] not in dropped]


def budget_of(cfg):
    value = ((cfg or {}).get("ports") or {}).get("orders_budget_bytes", DEFAULT_BUDGET)
    return value if isinstance(value, int) and value > 0 else DEFAULT_BUDGET


def render(header, shown, budget):
    ordered = sorted(shown, key=lambda r: r[0], reverse=True)
    lines = [header] + ["#%d: %s" % (r[0], r[2]) for r in ordered]
    total = sum(len(r[2].encode("utf-8")) for r in ordered)
    if total > budget:
        lines.append("Standing orders are %d bytes, over the %d byte budget; consolidate them." % (total, budget))
    return "\n".join(lines)


def deliver(st, session, startup, budget):
    rows, live = live_orders(st)
    if not rows:
        return ""
    newest = rows[-1][0]
    seen_row = st.one("SELECT last_id FROM orders_seen WHERE session = ?", (session,))
    seen = seen_row["last_id"] if seen_row else 0
    if seen_row is None or seen != newest:
        st.execute(WRITER, "INSERT OR REPLACE INTO orders_seen (session, last_id, ts) VALUES (?, ?, ?)", (session, newest, now()))
    shown = [r for r in live if startup or (r[0] > seen and r[1] != session)]
    if not shown:
        return ""
    return render(HEADER_START if startup else HEADER_PROMPT, shown, budget)


def _start(event, cfg):
    st = user_store()
    try:
        text = deliver(st, session_of(event), True, budget_of(cfg))
    finally:
        st.close()
    return {"context": text} if text else None


def _prompt(event, cfg):
    prompt = event.get("prompt")
    if not isinstance(prompt, str) or not typed(prompt):
        return None
    session = session_of(event)
    verdict = classify(prompt)
    st = user_store()
    try:
        stamp = now()
        with st.transaction(WRITER) as tx:
            tx.execute(
                "INSERT INTO prompts (t, session, cwd, prompt) VALUES (?, ?, ?, ?)",
                (stamp, session, event.get("cwd") or "", prompt))
            if verdict["drop"]:
                tx.execute(
                    "INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, ?)",
                    (stamp, session, prompt.strip()[:ORDER_MAX], json.dumps(verdict["drop"], separators=(",", ":"))))
            elif verdict["order"]:
                tx.execute(
                    "INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, '[]')",
                    (stamp, session, verdict["order"]))
        text = deliver(st, session, False, budget_of(cfg))
    finally:
        st.close()
    return {"context": text} if text else None


def handle(event, cfg):
    if not port(cfg, "orders"):
        return None
    name = event.get("event")
    if name == "session_start":
        return _start(event, cfg)
    if name == "prompt":
        return _prompt(event, cfg)
    return None


def _strip_heredocs(text):
    return HEREDOC.sub("", text)


def shell_commands(text, depth=0):
    text = _strip_heredocs(text or "")
    commands = []
    words = []
    buf = []
    quote = None
    started = False
    i = 0
    n = len(text)

    def end_word():
        if started:
            words.append("".join(buf))
        del buf[:]

    def end_command():
        if words:
            commands.append(list(words))
        del words[:]

    while i < n:
        ch = text[i]
        if quote:
            if ch == quote:
                quote = None
            elif ch == "\\" and quote == '"' and i + 1 < n and text[i + 1] in '"\\$`':
                i += 1
                buf.append(text[i])
            else:
                buf.append(ch)
            i += 1
            continue
        if ch in "'\"":
            quote = ch
            started = True
        elif ch == "#" and not started:
            while i < n and text[i] != "\n":
                i += 1
            continue
        elif ch in " \t\r":
            end_word()
            started = False
        elif ch in ";&|\n()`":
            end_word()
            started = False
            end_command()
        else:
            buf.append(ch)
            started = True
        i += 1
    end_word()
    end_command()
    if depth < 2:
        extra = []
        for cmd in commands:
            prog, rest = program(cmd)
            if prog in SHELLS:
                for j, w in enumerate(rest):
                    if w.lower() in ("-c", "-command", "/c") and j + 1 < len(rest):
                        extra.extend(shell_commands(rest[j + 1], depth + 1))
                        break
        commands.extend(extra)
    return commands


def program(words):
    i = 0
    while i < len(words):
        w = words[i]
        low = w.lower()
        if re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", w) or low in WRAPPERS:
            i += 1
            continue
        break
    if i >= len(words):
        return "", []
    name = words[i].replace("\\", "/").rsplit("/", 1)[-1].lower()
    for suffix in (".exe", ".cmd", ".bat"):
        if name.endswith(suffix):
            name = name[: -len(suffix)]
    return name, words[i + 1:]


def subcommand(rest):
    for w in rest:
        if not w.startswith(("-", "+")):
            return w.lower()
    return None


def is_git_commit(words):
    prog, rest = program(words)
    if prog != "git":
        return False
    it = iter(rest)
    for w in it:
        if w in ("-c", "-C", "--git-dir", "--work-tree", "--namespace"):
            next(it, None)
        elif w.startswith("-"):
            continue
        else:
            return w == "commit"
    return False


def git(proj, *args, **kw):
    flags = 0x08000000 if sys.platform == "win32" else 0
    try:
        r = subprocess.run(
            ["git", "-C", proj] + list(args),
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            input=kw.get("input"),
            timeout=kw.get("timeout", 3),
            creationflags=flags,
        )
    except (OSError, subprocess.SubprocessError):
        return None
    if r.returncode != 0:
        return None
    return r.stdout


def tool_of(event):
    tool = event.get("tool")
    return tool if isinstance(tool, dict) else {}


def command_of(event):
    command = tool_of(event).get("command")
    return command if isinstance(command, str) else ""


def failed_run(event):
    tool = tool_of(event)
    code = tool.get("exit_code")
    if isinstance(code, int) and code != 0:
        return True
    output = tool.get("output")
    if isinstance(output, str) and "rustright-result" in output:
        for m in re.finditer(r"^rustright-result (\{.*\})\s*$", output, re.M):
            try:
                obj = json.loads(m.group(1))
            except ValueError:
                continue
            if obj.get("code") or obj.get("signal") or (isinstance(obj.get("exit"), int) and obj["exit"] != 0):
                return True
    return False


def audit(st):
    rows = st.rows("SELECT id, t, session, text, drop_json FROM orders ORDER BY id")
    _all, live = live_orders(st)
    ids = set(r[0] for r in live)
    out = []
    for r in rows:
        if r["id"] not in ids:
            continue
        text = r["text"]
        if text.startswith("/order "):
            continue
        verdict = classify(text)
        if not verdict["typed"]:
            out.append((r["id"], r["t"], r["session"], "not typed words", text))
        elif verdict["order"] is None:
            out.append((r["id"], r["t"], r["session"], "no order under the current rules", text))
    return out


def _cli_audit(st):
    found = audit(st)
    if not found:
        print("every live order is a typed order under the current rules")
        return 0
    for number, stamp, session, why, text in found:
        print("#%d (%s, session %s): %s: %s" % (number, time.strftime("%Y-%m-%d %H:%M", time.localtime(stamp)), session, why, text[:160].replace("\n", " ")))
    print("Only the owner drops an order: say 'drop order N' in a chat.")
    return 1


def _cli_list(st, cfg, everything):
    rows, live = live_orders(st)
    shown = rows if everything else live
    if not shown:
        print("no standing orders")
        return 0
    dropped = {}
    for r in rows:
        for i in _ids(r[3]):
            dropped[i] = r[0]
    out = []
    for r in sorted(shown, key=lambda x: x[0], reverse=True):
        if _ids(r[3]):
            out.append("#%d: [drop of %s] %s" % (r[0], ", ".join("#%d" % i for i in _ids(r[3])), r[2]))
        elif r[0] in dropped:
            out.append("#%d: [dropped by #%d] %s" % (r[0], dropped[r[0]], r[2]))
        else:
            out.append("#%d: %s" % (r[0], r[2]))
    print("\n".join(out))
    total = sum(len(r[2].encode("utf-8")) for r in live)
    budget = budget_of(cfg)
    if total > budget:
        print("Standing orders are %d bytes, over the %d byte budget; consolidate them." % (total, budget))
    return 0


def _cli_show(st, number):
    row = st.one("SELECT id, t, session, text, drop_json FROM orders WHERE id = ?", (number,))
    if row is None:
        print("no order #%d" % number, file=sys.stderr)
        return 3
    rows, live = live_orders(st)
    status = "live" if any(r[0] == number for r in live) else "dropped"
    if _ids(row["drop_json"]):
        status = "drop record"
    when = time.strftime("%Y-%m-%d %H:%M:%S", time.localtime(row["t"]))
    print("#%d (%s) session %s at %s" % (row["id"], status, row["session"], when))
    print(row["text"])
    return 0


def drop_orders(st, ids, session="lg-orders"):
    rows, live = live_orders(st)
    live_ids = set(r[0] for r in live)
    missing = [i for i in ids if i not in live_ids]
    if missing:
        return missing
    text = "drop order%s %s" % ("s" if len(ids) > 1 else "", " and ".join("#%d" % i for i in ids))
    st.execute(
        "lg-orders",
        "INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, ?)",
        (now(), session, text, json.dumps(ids, separators=(",", ":"))))
    return []


def cli(argv, cfg=None):
    cfg = cfg or {}
    args = list(argv)
    everything = False
    if "--all" in args:
        everything = True
        args.remove("--all")
    verb = args[0] if args else "list"
    rest = args[1:]
    if verb in ("-h", "--help", "help"):
        print("lg-orders list [--all] | show N | audit | drop N [N ...]")
        return 0
    ids = []
    if verb == "drop":
        if not (sys.stdin.isatty() and sys.stdout.isatty()):
            print("lg-orders drop runs from your own terminal; say 'drop order N' in a chat instead.", file=sys.stderr)
            return 2
        try:
            ids = [int(x.lstrip("#")) for x in rest]
        except ValueError:
            ids = []
        if not ids:
            print("drop takes order numbers", file=sys.stderr)
            return 2
    st = user_store()
    try:
        if verb == "list":
            return _cli_list(st, cfg, everything)
        if verb == "audit":
            return _cli_audit(st)
        if verb == "show":
            try:
                number = int(rest[0].lstrip("#"))
            except (IndexError, ValueError):
                print("show takes an order number", file=sys.stderr)
                return 2
            return _cli_show(st, number)
        if verb == "drop":
            missing = drop_orders(st, ids)
            if missing:
                print("not live: " + ", ".join("#%d" % i for i in missing), file=sys.stderr)
                return 3
            print("dropped " + ", ".join("#%d" % i for i in ids))
            return 0
    finally:
        st.close()
    print("unknown verb %s; try lg-orders help" % verb, file=sys.stderr)
    return 2
