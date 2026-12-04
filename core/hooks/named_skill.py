import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import orders

PLUGINS = ("legion", "pulse", "egm")
PREFIXES = ("legion:", "pulse:", "egm:")
NEGATIONS = ("no", "not", "never", "without", "skip", "stop", "avoid")
MAX_NAMED = 4
DISABLED = re.compile(r"^disable-model-invocation:\s*true\s*$", re.M)
EDGE = re.compile(r"^[^\w/:\-]+|[^\w/:\-]+$")


def plugin_root():
    root = os.environ.get("CLAUDE_PLUGIN_ROOT") or os.environ.get("LEGION_PLUGIN_ROOT")
    return root or os.path.dirname(os.path.dirname(HERE))


def config_dir():
    configured = os.environ.get("CLAUDE_CONFIG_DIR")
    if configured:
        return configured
    return os.path.join(os.path.expanduser("~"), ".claude")


def _frontmatter(text):
    if not text.startswith("---"):
        return ""
    return text[3:].split("\n---", 1)[0]


def _skill_dirs(root):
    found = []
    try:
        entries = sorted(os.listdir(root))
    except OSError:
        return found
    for entry in entries:
        if entry.startswith(("_", ".")):
            continue
        folder = os.path.join(root, entry)
        if os.path.isfile(os.path.join(folder, "SKILL.md")):
            found.append(folder)
            continue
        try:
            subs = sorted(os.listdir(folder))
        except OSError:
            continue
        for sub in subs:
            if os.path.isfile(os.path.join(folder, sub, "SKILL.md")):
                found.append(os.path.join(folder, sub))
    return found


def _add(found, plugin, root):
    for folder in _skill_dirs(root):
        try:
            with open(os.path.join(folder, "SKILL.md"), encoding="utf-8", errors="replace") as handle:
                head = handle.read(4096)
        except OSError:
            continue
        if not head or DISABLED.search(_frontmatter(head)):
            continue
        found.append("%s:%s" % (plugin, os.path.basename(folder).lower()))


def catalog():
    found = []
    _add(found, "legion", os.path.join(plugin_root(), "skills"))
    cache = os.path.join(config_dir(), "plugins", "cache")
    try:
        markets = sorted(os.listdir(cache))
    except OSError:
        markets = []
    for market in markets:
        base = os.path.join(cache, market)
        try:
            plugins = sorted(os.listdir(base))
        except OSError:
            continue
        for plugin in plugins:
            name = plugin.lower()
            if name not in PLUGINS:
                continue
            folder = os.path.join(base, plugin)
            try:
                versions = [os.path.join(folder, v) for v in os.listdir(folder)]
            except OSError:
                continue
            if not versions:
                continue
            newest = max(versions, key=lambda p: (_mtime(p), p))
            _add(found, name, os.path.join(newest, "skills"))
    return sorted(set(found))


def _mtime(path):
    try:
        return os.path.getmtime(path)
    except OSError:
        return 0.0


def negated(words, index):
    for word in words[max(0, index - 3):index]:
        if word in NEGATIONS or word.endswith("n't") or word.endswith("n’t"):
            return True
    return False


def candidates(prompt):
    words = [EDGE.sub("", w.lower()) for w in prompt.split()]
    found = []
    for index, word in enumerate(words):
        prefixed = word.startswith(PREFIXES)
        if word.startswith("/"):
            spec = word[1:]
        elif prefixed or (index + 1 < len(words) and words[index + 1] == "skill"):
            spec = word
        else:
            continue
        if not spec or negated(words, index):
            continue
        found.append(spec)
    return found


def detect(prompt, names=None):
    specs = candidates(prompt)
    if not specs:
        return []
    names = catalog() if names is None else names
    found = []
    for spec in specs:
        if spec in names:
            hit = spec
        else:
            options = [full for full in names if full.endswith(":" + spec)]
            hit = min(options, key=lambda full: not full.startswith("legion:")) if options else None
        if hit and hit not in found:
            found.append(hit)
        if len(found) >= MAX_NAMED:
            break
    return found


def named(prompt, harness="claude"):
    lower = prompt.lower()
    if harness != "claude" or not ("skill" in lower or "/" in lower or ":" in lower):
        return []
    text = prompt.lstrip()
    body = text
    if text.startswith(("/", "<")):
        parts = text.split(None, 1)
        body = parts[1] if len(parts) > 1 else ""
    return detect(body)


def called(calls, name):
    for call in calls:
        arg = (call or "").strip().lstrip("/").lower()
        if arg and (arg == name or name.endswith(":" + arg)):
            return True
    return False


def _prompt(event):
    prompt = event.get("prompt")
    if not isinstance(prompt, str) or not orders.typed(prompt):
        return None
    skills = named(prompt, event.get("harness") or "claude")
    orders.emit(orders.proj_of(event), "skill_named", {
        "session": orders.session_of(event),
        "harness": event.get("harness") or "claude",
        "skills": skills,
    })
    return None


def _result(reopen=False, reason=""):
    return {"reopen": reopen, "reason": reason, "kind": "named_skill"}


def _off(cfg):
    listed = os.environ.get("LEGION_HOOK_OFF", "")
    return "skill_records" in [x.strip() for x in listed.split(",")] or not orders.port(cfg, "skill_records")


def _stop(event, cfg):
    if event.get("stop_reentry") or _off(cfg):
        return _result()
    proj = orders.proj_of(event)
    session = orders.session_of(event)
    rows = orders.repo_rows(
        proj,
        "SELECT id, kind, data_json FROM events WHERE kind IN ('skill_named', 'skill_named_checked', 'skill_call') "
        "ORDER BY id DESC LIMIT 400",
    )
    calls = []
    checked = set()
    marker = None
    for row_id, kind, raw in rows:
        data = orders.data_of(raw)
        if data.get("session") != session:
            continue
        if kind == "skill_call":
            calls.append(data.get("skill") or "")
        elif kind == "skill_named_checked":
            checked.add(data.get("named_id"))
        else:
            marker = (row_id, data)
            break
    if marker is None or marker[0] in checked:
        return _result()
    skills = [s for s in marker[1].get("skills") or [] if isinstance(s, str)]
    if not skills:
        return _result()
    orders.emit(proj, "skill_named_checked", {"session": session, "named_id": marker[0]})
    missing = [s for s in skills if not called(calls, s)]
    if not missing:
        return _result()
    return _result(
        True,
        "You named skill %s. If Adrian asked for it, call it with the Skill tool; if he only mentioned it, say so and finish."
        % ", ".join(missing),
    )


def handle(event, cfg):
    if not orders.port(cfg, "named_skill"):
        return None
    name = event.get("event")
    if name == "prompt":
        return _prompt(event)
    if name == "stop":
        return _stop(event, cfg)
    return None
