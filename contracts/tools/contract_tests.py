#!/usr/bin/env python3
import argparse
import copy
import hashlib
import importlib.util
import json
import os
import pathlib
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import traceback

sys.dont_write_bytecode = True

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
CONTRACTS = os.path.join(REPO, "contracts")
FIX = os.path.join(CONTRACTS, "fixtures")
LEDGER_HEADER = "path,status,lane,action,dest,source,note"
SELF_REL = "contracts/tools/contract_tests.py"

HARNESSES = ("claude", "codex", "agy", "muse", "coderight")
EVENTS = (
    "session_start", "prompt", "pre_tool", "post_tool", "post_tool_batch",
    "stop", "pre_compact", "post_compact", "subagent_start", "model_switch",
)
TOOL_KINDS = ("shell", "edit", "write", "patch", "web", "mcp", "other", "none")
EDIT_OPS = ("edit", "write", "add", "update", "delete")
DECISIONS = ("allow", "ask", "deny", "halt")
ASK_CODES = ("destroys_uncommitted", "rewrites_pushed", "deletes_unpushed_branch", "gate_rule")
STOP_KINDS = ("integrity", "verification", "named_skill", "progress", "designer", "cleanup", "drift", "complexity")
STOP_MODULES = ("stop_verify", "named_skill", "progress", "designer")
DOMAINS = ("core", "engineering", "design", "writing", "research", "marketing", "operations")
TIERS = ("always", "domain", "paths", "user-only", "alias")
TOP_KEYS = (
    "name", "description", "disable-model-invocation", "paths", "allowed-tools",
    "argument-hint", "context", "agent", "metadata",
)
LEGION_KEYS = (
    "domain", "tier", "triggers", "roles", "alias_of", "version", "effects", "host_requirements", "phone_capable",
)
LIBRARY_KEYS = ("version", "effects", "host_requirements", "phone_capable")
ALIASES = {"debugger": "debug", "dispatch": "build", "tasklist": "plan", "delivery": "commit", "gotchas": "learn"}
ROLE_IDS = (
    "legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle",
    "council", "sentry", "arcane", "guard",
)
LG_TOOLS = (
    "lg-verify", "lg-task", "lg-install", "lg-guard", "lg-orders", "lg-decide", "lg-doctor",
    "lg-designer", "lg-qa", "lg-council", "lg-foundation", "lg-brand-identity", "lg-seo", "lg-mobile-build", "lg-route",
)
KIND_OF_ROLE = {"council": "workflow", "sentry": "workflow", "arcane": "module", "guard": "module"}
AGENT_KINDS = ("agent", "workflow", "module")
ROUTE_ROLES = ("legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle", "council", "sentry")
WORK_DOMAINS = ("engineering", "design", "writing", "research", "marketing", "operations", "other")
CONDITION_KEYS = ("domain", "critical_path", "failure")
INTENTS = ("design", "do")
RISKS = ("L0", "L1", "L2", "L3")
TOOL_CLASSES = ("read", "search", "edit", "shell", "git_read", "git_write", "web", "delegate")
TOOL_NAMES = {
    "read": ["Read"], "search": ["Grep", "Glob"], "edit": ["Edit", "Write"], "shell": ["Bash"],
    "git_read": ["Bash"], "git_write": ["Bash"], "web": ["WebFetch", "WebSearch"], "delegate": ["Agent"],
}
VERIFY_TOKENS = ("independent-review", "evidence-before-completion", "scope-bound", "risk-gate")
LOCKED = ["doctrine", "verification", "required_skills", "ceiling"]
SCHEMA_ROLE_KEYS = (
    "schema", "id", "kind", "revision", "name", "summary", "lifecycle", "modes", "extendable", "extends", "locked",
    "verification", "model_requirements", "tools", "isolation", "triggers", "can", "cannot", "escalation",
    "output_words", "required_skills", "conditional_skills", "projection",
)
MODEL_REQ_KEYS = ("reasoning", "tier", "vision", "context_tokens", "tool_schema")
TOOL_SCHEMAS = ("basic", "standard", "advanced")
NEUTRAL_TERMS = (
    "build", "builds", "compile", "test", "tests", "cargo", "git", "commit", "push", "merge", "branch",
    "install", "lint", "repository", "diff", "patch", "worktree", "rustright", "npm", "pytest",
)
VENDOR_RE = re.compile(
    r"\b(claude|gpt|gemini|opus|sonnet|haiku|kimi|glm|qwen|deepseek|llama|mistral|mimo|minimax|grok)\b", re.I,
)
VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
KEBAB_RE = re.compile(r"^[a-z][a-z0-9-]*$")
CLAUSE_RE = re.compile(
    r"^(intent=(design|do)|risk(=|>=)L[0-3]|domain=(engineering|design|writing|research|marketing|operations|other)"
    r"|critical_path=(true|false)|failure=(true|false))$"
)
CODE_EXT = (".js", ".mjs", ".cjs", ".ts", ".py", ".sh", ".ps1", ".cmd")
MODELS = ("frontier-judgment", "balanced-executor", "mechanical-cheap", "deliberation")
ISOLATIONS = ("none", "fresh-context", "seat")
CARD_SECTIONS = ("Identity", "Authority", "Triggers", "Method", "Output contract")
RUNGS = ("R0", "R1", "R2", "R3")
RESULTS = ("pass", "fail", "blocked", "not-run", "pending")
RUNG_SOURCES = ("command", "verdict", "receipt", "ci", "seam")
ISSUERS = ("legion", "gate", "broker", "ci", "self")
STATES = (
    "active", "implemented", "verifying", "awaiting-run", "verified",
    "pending-acceptance", "complete", "failed", "blocked", "halted",
)
LIFECYCLE_ENDPOINTS = ("verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run")
FIX_RE = re.compile(r"^(?:[^@\s]+@)?[0-9a-f]{7,40}$")
ISSUE_RE = re.compile(r"^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+$")
HEX_RE = re.compile(r"^[0-9a-f]+$")
RECEIPT_PLACEHOLDERS = (
    "{receipt}", "{public_key}", "{key_id}", "{host}", "{broker_digest}",
    "{nonce}", "{request_digest}", "{job_id}",
)

NOT_TYPED_PREFIXES = (
    "[Pulse Chat", "Another Claude session sent a message", "<cross-session-message",
    "<task-notification>", "<system-reminder>", "<side-sessions-event>", "<scheduled-task",
    "<ci-monitor-event>", "Stop hook feedback:", "[SYSTEM NOTIFICATION",
)
NOT_TYPED_MARKERS = ("Generate 0 to 3 hyperpersonalized suggestions",)
OPENERS = (
    "from now on", "always", "never", "no more", "every time",
    "standing rule", "pass this to all", "all chats",
)
QUOTE_MARKS = ('"', "\u201c", "'")
WARNING_RE = r"^Standing orders are [0-9]+ bytes, over the 4096 byte budget; consolidate them\.$"

FORBIDDEN_STOP_TEXT = re.compile(
    r"\brightkit-host-gate\b|\brun-batch\.sh\b|\bcargo\b|\bxcodebuild\b|\brustright\b"
    r"|\brun\s+(?:the\s+|a\s+|your\s+)?(?:full\s+)?(?:gate|build|tests?|compile)\b",
    re.I,
)

EXPENSIVE = [
    r"\bcargo\s+(build|test|check|clippy|run|nextest)\b",
    r"\b(npm|pnpm|yarn|bun)\s+(run\s+)?(build|test|typecheck|lint|e2e)\b",
    r"\bnpx\s+(tsc|jest|vitest|playwright|cypress)\b",
    r"(^|[;&|]\s*|\s)(pytest|tox|nox)\b|\bpython3?\s+-m\s+pytest\b",
    r"\b(mvn|gradle|gradlew|bazel|buck2?|xcodebuild|dotnet\s+(build|test))\b",
    r"\bswift\s+(build|test)\b",
    r"\bdocker\s+(build|compose\s+build)\b",
    r"\bmake\b",
]
VERIFY_IGNORE = [
    "*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
    "node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
]
CRITICAL_PATHS = [
    "**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**",
    "**/*.entitlements", "**/payments/**", "**/billing/**",
]
EDITS_PROTECT = [".env", ".env.*", "*.pem", "*.key", "id_rsa*", ".git/*"]
EDITS_NOTE = [
    "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "poetry.lock", "uv.lock", "go.sum",
]
SQUEEZE_EXEMPT = [
    r"^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b",
    r"#\s*no-squeeze",
    "LEGION_NO_SQUEEZE=1",
]
DECIDE_BACKENDS = "off|auto|scaledown|subq|typesafe|openrouter|scaledown-or|cloudflare|systemone"

SCHEMA = [
    ("verify.commands", "list", []),
    ("verify.timeout_s", "int", 900),
    ("verify.autodetect", "bool", False),
    ("verify.ignore", "liststr", VERIFY_IGNORE),
    ("ladder.mode", "enum:local|managed", "local"),
    ("ladder.freshness_s", "int", 86400),
    ("ladder.R0.source", "enum:commands|verdict", "commands"),
    ("ladder.R0.verdict_file", "str?", None),
    ("ladder.R0.cmd", "str?", None),
    ("ladder.R1.source", "enum:seam", "seam"),
    ("ladder.R2.source", "enum:commands|receipt", "commands"),
    ("ladder.R3.source", "enum:commands|receipt", "commands"),
    ("ladder.R2.cmd", "str?", None),
    ("ladder.R3.cmd", "str?", None),
    ("ladder.R3.ci_cmd", "str?", None),
    ("push.policy", "enum:by_depth|r3", "by_depth"),
    ("push.qualification", "enum:local|ci", "local"),
    ("receipt.verify_cmd", "liststr?", None),
    ("receipt.pins", "obj?", None),
    ("receipt.glob", "str?", None),
    ("seam.provider", "enum:manifest|blueprint", "manifest"),
    ("seam.timeout_ms", "int", 2000),
    ("budget.turn_calls", "int", 30),
    ("budget.dedupe", "bool", True),
    ("budget.dedupe_ttl_h", "num", 12),
    ("budget.expensive", "liststr", EXPENSIVE),
    ("budget.dedupe_inputs", "liststr", []),
    ("budget.dedupe_env", "liststr", []),
    ("loops.enabled", "bool", True),
    ("loops.repeat_n", "int", 3),
    ("loops.window", "int", 12),
    ("loops.hard_stop_after", "int", 3),
    ("loops.task_nudge_n", "int", 5),
    ("loops.task_halt_n", "int", 8),
    ("loops.task_ttl_h", "num", 72),
    ("checks.enabled", "bool", True),
    ("checks.weakening", "bool", True),
    ("checks.freeze", "bool", True),
    ("checks.gates", "bool", True),
    ("checks.cleanup", "bool", True),
    ("checks.suppressions", "bool", True),
    ("checks.drift", "bool", True),
    ("checks.complexity", "bool", True),
    ("checks.max_new_files", "int", 3),
    ("checks.max_items", "int", 8),
    ("stop_verify.enabled", "bool", True),
    ("stop_verify.require_full", "bool", True),
    ("stop_verify.require_commands", "bool", True),
    ("gate.enabled", "bool", True),
    ("gate.rules", "list", []),
    ("gate.require_verified_delivery", "bool", True),
    ("gate.protected_branches", "liststr", ["main", "master", "production", "prod", "release"]),
    ("gate.secret_scan_on_commit", "bool", True),
    ("gate.raw_build_owner", "enum:auto|legion|build-control-policy", "auto"),
    ("gate.use_model", "bool", False),
    ("gate.deny_p", "num", 0.85),
    ("gate.ask_p", "num", 0.55),
    ("edits.protect", "liststr", EDITS_PROTECT),
    ("edits.note", "liststr", EDITS_NOTE),
    ("approvals.ttl_s", "int", 900),
    ("interrupt.policy", "enum:minimal|none", "minimal"),
    ("run_halt.scope", "enum:repo_kind", "repo_kind"),
    ("run_halt.enforced_by", "enum:legion|check-app", "legion"),
    ("run_halt.submit", "list", []),
    ("signer.command", "liststr?", None),
    ("signer.mode", "enum:unsigned|signed", "unsigned"),
    ("blueprint.enabled", "bool", False),
    ("blueprint.command", "liststr?", None),
    ("blueprint.timeout_ms", "int", 2000),
    ("conditions.source", "str?", None),
    ("depth.critical_paths", "liststr", CRITICAL_PATHS),
    ("router.enabled", "bool", True),
    ("router.use_model", "bool", False),
    ("router.shadow", "bool", True),
    ("router.min_p", "num", 0.70),
    ("ports.orders", "bool", True),
    ("ports.named_skill", "bool", True),
    ("ports.progress", "bool", True),
    ("ports.designer", "bool", True),
    ("ports.skill_records", "bool", True),
    ("ports.orders_budget_bytes", "int", 4096),
    ("squeeze.enabled", "bool", True),
    ("squeeze.max_chars", "int", 6000),
    ("squeeze.head", "int", 25),
    ("squeeze.tail", "int", 60),
    ("squeeze.exempt", "liststr", SQUEEZE_EXEMPT),
    ("screen.enabled", "bool", True),
    ("screen.min_chars", "int", 400),
    ("screen.flag_p", "num", 0.80),
    ("compact.auto_handoff", "bool", True),
    ("model_switch.warn_over_usd", "num", 0.50),
    ("decide.backend", "enum:" + DECIDE_BACKENDS, "off"),
    ("decide.shadow", "bool", True),
    ("decide.local_only", "bool", False),
    ("cognition.enabled", "bool", True),
    ("update.check", "bool", True),
    ("update.auto_apply", "bool", False),
    ("update.channel", "enum:stable|development", "stable"),
    ("update.pin", "str", ""),
    ("update.source", "str", ""),
    ("decide.commit_classifier", "enum:on|off", "off"),
    ("decide.commit_corpus", "str", ""),
    ("decide.long_backend", "str", "subq"),
    ("decide.long_context_chars", "int", 90000),
    ("decide.model", "str?", None),
    ("decide.timeout_s", "num", 6.0),
    ("decide.hook_timeout_s", "num", 1.5),
    ("decide.cache_ttl_s", "int", 604800),
    ("decide.breaker_failures", "int", 3),
    ("decide.breaker_cooldown_s", "int", 600),
    ("decide.max_items_per_call", "int", 48),
    ("decide.max_chars_per_item", "int", 3500),
    ("land.health_cmd", "str", ""),
]
SCHEMA_KEYS = dict((k, (t, d)) for k, t, d in SCHEMA)
LEAF_OBJECTS = ("receipt.pins",)
REMOVED_KEYS = (
    "verify.receipt", "edits.ask", "decide.mode", "model_switch.ask_over_usd", "stop_verify.use_model",
    "loops.model_every", "squeeze.semantic", "squeeze.semantic_over_chars", "squeeze.semantic_timeout_s",
)

PATH_TABLE = [
    ("C:\\Users\\a\\repo\\.legion\\state\\x.json", "C:/Users/a/repo", ".legion/state/x.json", ("posix", "win32")),
    ("src\\..\\.legion\\config.json", "C:/Users/a/repo", ".legion/config.json", ("posix", "win32")),
    (".\\a//b/../c", "/r", "a/c", ("posix",)),
    ("C:\\Users\\a\\repo\\.legion.\\config.json", "C:/Users/a/repo", ".legion/config.json", ("win32",)),
    ("/c/Users/a/repo/x", "C:/Users/a/repo", "x", ("win32",)),
    ("/r/../etc/passwd", "/r", None, ("posix",)),
    ("\\\\srv\\share\\repo\\x\\..\\y", "//srv/share/repo", "y", ("win32",)),
    ("//?/UNC/srv/share/repo/y", "//srv/share/repo", "y", ("win32",)),
    ("\\\\SRV\\Share\\repo\\Y", "//srv/share/repo", "Y", ("win32",)),
    ("\\\\srv\\share\\other\\y", "C:/Users/a/repo", None, ("win32",)),
    ("//?/C:/Users/a/repo/x", "C:/Users/a/repo", "x", ("win32",)),
    ("a/./b/../../c", "/r", "c", ("posix",)),
    ("/r", "/r", ".", ("posix",)),
    ("/r/src/", "/r", "src", ("posix",)),
    ("C:\\Users\\a\\repo\\x.txt::$DATA", "C:/Users/a/repo", "x.txt", ("win32",)),
]
POLICY_PREFIXES = (".legion/config.json", ".legion/tasks", ".legion/state")


class Report(object):
    def __init__(self):
        self.passed = 0
        self.failed = 0

    def ok(self, rule, label):
        self.passed += 1
        print("%s ok %s" % (rule, label))

    def fail(self, rule, label, detail=""):
        self.failed += 1
        print("%s FAIL %s%s" % (rule, label, (": " + detail) if detail else ""))

    def check(self, rule, label, cond, detail=""):
        if cond:
            self.ok(rule, label)
        else:
            self.fail(rule, label, detail)

    def info(self, text):
        print("info " + text)


R = Report()


def load_source(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


LEDGER_TOOL = load_source("check_ledger", os.path.join(HERE, "check_ledger.py"))
BUDGETS = load_source("check_budgets", os.path.join(HERE, "check_budgets.py"))


def sha(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def is_int(x):
    return isinstance(x, int) and not isinstance(x, bool)


def is_num(x):
    return isinstance(x, (int, float)) and not isinstance(x, bool)


def is_str_list(x):
    return isinstance(x, list) and all(isinstance(i, str) for i in x)


def is_hex(x, n=None):
    return isinstance(x, str) and bool(HEX_RE.match(x)) and (n is None or len(x) == n)


def canon(obj):
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def fx_text(rel):
    with open(os.path.join(FIX, *rel.split("/")), encoding="utf-8", newline="") as f:
        return f.read()


def fx_json(rel):
    return json.loads(fx_text(rel))


def fx_jsonl(rel):
    return [json.loads(line) for line in fx_text(rel).split("\n") if line.strip()]


def load(rule, rel, kind):
    try:
        value = {"json": fx_json, "jsonl": fx_jsonl, "text": fx_text}[kind](rel)
    except Exception as exc:
        R.fail(rule, "%s loads" % rel, str(exc))
        return None
    R.ok(rule, "%s loads" % rel)
    return value


def contract_text(prefix):
    for name in sorted(os.listdir(CONTRACTS)):
        if name.startswith(prefix + "-") and name.endswith(".md"):
            with open(os.path.join(CONTRACTS, name), encoding="utf-8") as f:
                return f.read()
    raise IOError("no contract " + prefix)


def md_section(text, title):
    m = re.search(r"^(#{2,3}) " + re.escape(title) + r"\s*$", text, re.M)
    if not m:
        raise ValueError("no section " + title)
    rest = text[m.end():]
    nxt = re.search(r"^#{2,%d} " % len(m.group(1)), rest, re.M)
    return rest[:nxt.start()] if nxt else rest


def md_fences(text, lang):
    return re.findall(r"```" + lang + r"\n(.*?)```", text, re.S)


def md_table(text, header_first):
    lines = text.split("\n")
    rows = []
    start = None
    for i, line in enumerate(lines):
        if line.startswith("| " + header_first):
            start = i + 2
            break
    if start is None:
        raise ValueError("no table " + header_first)
    for line in lines[start:]:
        if not line.startswith("|"):
            break
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        rows.append(cells)
    return rows


def split_flow(text):
    items, cur, depth, quote = [], "", 0, None
    for ch in text:
        if quote:
            cur += ch
            if ch == quote:
                quote = None
        elif ch in "\"'":
            quote = ch
            cur += ch
        elif ch == "[":
            depth += 1
            cur += ch
        elif ch == "]":
            depth -= 1
            cur += ch
        elif ch == "," and depth == 0:
            items.append(cur.strip())
            cur = ""
        else:
            cur += ch
    if cur.strip():
        items.append(cur.strip())
    return items


def parse_scalar(v):
    v = v.strip()
    if v == "" or v in ("null", "~"):
        return None
    if v == "true":
        return True
    if v == "false":
        return False
    if re.match(r"^-?[0-9]+$", v):
        return int(v)
    if v[0] == '"':
        return json.loads(v)
    if v[0] == "'":
        if len(v) < 2 or not v.endswith("'"):
            raise ValueError("unterminated quote: " + v)
        return v[1:-1].replace("''", "'")
    if v[0] == "[":
        if not v.endswith("]"):
            raise ValueError("unterminated list: " + v)
        return [parse_scalar(x) for x in split_flow(v[1:-1])]
    if ": " in v or " #" in v or v.endswith(":"):
        raise ValueError("unquoted scalar needs quotes: " + v)
    return v


def parse_yaml(text):
    root = {}
    stack = [(-1, root)]
    for raw in text.split("\n"):
        if not raw.strip():
            continue
        if "\t" in raw:
            raise ValueError("tab in frontmatter")
        indent = len(raw) - len(raw.lstrip(" "))
        m = re.match(r"^([A-Za-z0-9_-]+):(?:\s+(.*))?$", raw.strip())
        if not m:
            raise ValueError("bad frontmatter line: " + raw.strip())
        while stack[-1][0] >= indent:
            stack.pop()
        parent = stack[-1][1]
        key, rest = m.group(1), m.group(2)
        if key in parent:
            raise ValueError("duplicate key " + key)
        if rest is None or rest.strip() == "":
            child = {}
            parent[key] = child
            stack.append((indent, child))
        else:
            parent[key] = parse_scalar(rest)
    return root


def split_doc(text):
    front, body = BUDGETS.split_frontmatter(text)
    return front, body


def add_to(v, rule, msg):
    v.setdefault(rule, []).append(msg)


def check_skill(text, folder, kind="library"):
    v = {}
    front, body = split_doc(text)
    if not front.strip():
        add_to(v, "C02-R02", "no frontmatter")
        return v
    try:
        fm = parse_yaml(front)
    except ValueError as exc:
        add_to(v, "C02-R02", "frontmatter does not parse: %s" % exc)
        return v
    name = fm.get("name")
    if not isinstance(name, str) or name != folder or not re.match(r"^[a-z0-9-]+$", name):
        add_to(v, "C02-R01", "name %r is not folder %r in [a-z0-9-]" % (name, folder))
    desc = fm.get("description")
    meta = fm.get("metadata")
    legion = meta.get("legion") if isinstance(meta, dict) else None
    if not isinstance(desc, str) or not desc:
        add_to(v, "C02-R02", "description missing")
    if not isinstance(legion, dict):
        add_to(v, "C02-R02", "metadata.legion missing")
        legion = {}
    for key in ("domain", "tier"):
        if key not in legion:
            add_to(v, "C02-R02", "metadata.legion.%s missing" % key)
    for key in fm:
        if key not in TOP_KEYS:
            add_to(v, "C02-R03", "top-level key %s" % key)
    types = (
        ("disable-model-invocation", lambda x: isinstance(x, bool)),
        ("paths", is_str_list),
        ("allowed-tools", is_str_list),
        ("argument-hint", lambda x: isinstance(x, str)),
        ("context", lambda x: isinstance(x, str)),
        ("agent", lambda x: isinstance(x, str)),
    )
    for key, fn in types:
        if key in fm and not fn(fm[key]):
            add_to(v, "C02-R03", "%s has the wrong type" % key)
    for tool in fm.get("allowed-tools") or []:
        if tool.startswith("lg-"):
            if tool not in LG_TOOLS:
                add_to(v, "C02-R03", "allowed-tools %s is not an lg tool" % tool)
        elif not re.match(r"^([A-Z][A-Za-z0-9_]*(\(.*\))?|mcp__[A-Za-z0-9_-]+__[A-Za-z0-9_*-]+)$", tool):
            add_to(v, "C02-R03", "allowed-tools %s is not a tool name" % tool)
    for key in legion:
        if key not in LEGION_KEYS:
            add_to(v, "C02-R04", "metadata.legion.%s" % key)
    if "domain" in legion and legion["domain"] not in DOMAINS:
        add_to(v, "C02-R04", "domain %r" % (legion["domain"],))
    tier = legion.get("tier")
    if "tier" in legion and tier not in TIERS:
        add_to(v, "C02-R04", "tier %r" % (tier,))
    if "triggers" in legion and not is_str_list(legion["triggers"]):
        add_to(v, "C02-R04", "triggers")
    if "roles" in legion and (not is_str_list(legion["roles"]) or any(r not in ROLE_IDS for r in legion["roles"])):
        add_to(v, "C02-R04", "roles")
    if "alias_of" in legion and not isinstance(legion["alias_of"], str):
        add_to(v, "C02-R04", "alias_of")
    if isinstance(desc, str):
        limit = 200 if tier == "always" else 140
        if len(desc) > limit:
            add_to(v, "C02-R05", "description %d characters, limit %d" % (len(desc), limit))
    size = len(body.encode("utf-8"))
    if size > BUDGETS.LIMITS["skill_body"]:
        add_to(v, "C02-R06", "body %d bytes" % size)
    dmi = fm.get("disable-model-invocation")
    alias_of = legion.get("alias_of")
    if tier == "alias":
        if dmi is not True:
            add_to(v, "C02-R07", "alias without disable-model-invocation")
        if ALIASES.get(name) != alias_of or alias_of is None:
            add_to(v, "C02-R07", "alias %r of %r is not in the alias set" % (name, alias_of))
        elif body.strip() != "Alias of `legion:%s`. Load that skill." % alias_of:
            add_to(v, "C02-R07", "alias body is not the one line")
    elif alias_of is not None:
        add_to(v, "C02-R07", "alias_of on a tier that is not alias")
    paths = fm.get("paths")
    if tier == "paths" and not (isinstance(paths, list) and paths):
        add_to(v, "C02-R08", "tier paths without a paths list")
    for p in paths if is_str_list(paths) else []:
        if p.startswith("/"):
            add_to(v, "C02-R08", "path %s has a leading slash" % p)
    if tier == "user-only" and dmi is not True:
        add_to(v, "C02-R09", "user-only without disable-model-invocation")
    if kind == "library":
        for key in LIBRARY_KEYS:
            if key not in legion:
                add_to(v, "C02-R12", "metadata.legion.%s missing" % key)
        if "version" in legion and not (isinstance(legion["version"], str) and VERSION_RE.match(legion["version"])):
            add_to(v, "C02-R12", "version is not MAJOR.MINOR.PATCH")
        for key in ("effects", "host_requirements"):
            vals = legion.get(key)
            if key in legion and not (is_str_list(vals) and all(KEBAB_RE.match(x) for x in vals)):
                add_to(v, "C02-R12", "%s is not a list of lowercase hyphenated strings" % key)
        if "phone_capable" in legion and not isinstance(legion["phone_capable"], bool):
            add_to(v, "C02-R12", "phone_capable is not a boolean")
        if legion.get("phone_capable") is True and (
            "process-exec" in (legion.get("effects") or []) or legion.get("host_requirements")
        ):
            add_to(v, "C02-R14", "phone_capable with process-exec or a host requirement")
    else:
        for key in LIBRARY_KEYS:
            if key in legion:
                add_to(v, "C02-R13", "agent command carries metadata.legion.%s" % key)
    return v


def card_frontmatter(fm, stem):
    v = {}
    name = fm.get("name")
    if name not in ROLE_IDS or name != stem:
        add_to(v, "C03-R01", "name %r is not role id %r" % (name, stem))
    required = (
        "name", "kind", "summary", "model", "tools", "isolation", "modes",
        "triggers", "can", "cannot", "escalation",
    )
    for key in required:
        if key not in fm:
            add_to(v, "C03-R02", "missing key %s" % key)
    expect_kind = KIND_OF_ROLE.get(name, "agent")
    if "kind" in fm and fm["kind"] != expect_kind:
        add_to(v, "C03-R02", "kind %r, expected %r" % (fm["kind"], expect_kind))
    summary = fm.get("summary")
    if "summary" in fm and (not isinstance(summary, str) or len(summary) > 200):
        add_to(v, "C03-R02", "summary is not a string of at most 200 characters")
    if "isolation" in fm and fm["isolation"] not in ISOLATIONS:
        add_to(v, "C03-R02", "isolation %r" % (fm["isolation"],))
    for key in ("tools", "modes", "triggers", "can", "cannot"):
        if key in fm and not is_str_list(fm[key]):
            add_to(v, "C03-R02", "%s is not a list of strings" % key)
    expect_modes = ["light", "deep"] if name == "oracle" else []
    if "modes" in fm and fm["modes"] != expect_modes:
        add_to(v, "C03-R08", "modes %r, expected %r" % (fm["modes"], expect_modes))
    if "model" in fm and fm["model"] not in MODELS:
        add_to(v, "C03-R03", "model %r is not a capability tier" % (fm["model"],))
    esc = fm.get("escalation")
    if "escalation" in fm and (
        not isinstance(esc, dict)
        or set(esc) != set(("max_rounds", "requires_new_evidence"))
        or esc.get("max_rounds") != 1
        or not is_int(esc.get("max_rounds"))
        or esc.get("requires_new_evidence") is not True
    ):
        add_to(v, "C03-R06", "escalation is not the fixed value")
    return v


def check_card(text, stem):
    front, body = split_doc(text)
    try:
        fm = parse_yaml(front)
    except ValueError as exc:
        return {"C03-R02": ["frontmatter does not parse: %s" % exc]}
    v = card_frontmatter(fm, stem)
    size = len(body.encode("utf-8"))
    if size > BUDGETS.LIMITS["role_card_body"]:
        add_to(v, "C03-R04", "body %d bytes" % size)
    heads = re.findall(r"^## (.+?)\s*$", body, re.M)
    if tuple(heads) != CARD_SECTIONS:
        add_to(v, "C03-R04", "sections %r" % (heads,))
        return v
    parts = re.split(r"^## .+$", body, flags=re.M)[1:]
    sections = dict(zip(CARD_SECTIONS, parts))
    sentences = re.findall(r"[^.!?]+[.!?]", sections["Identity"].strip())
    if len(sentences) > 3:
        add_to(v, "C03-R05", "identity has %d sentences" % len(sentences))
    bullets = [l for l in sections["Method"].split("\n") if re.match(r"^\s*[-*] ", l)]
    if len(bullets) > 8:
        add_to(v, "C03-R05", "method has %d bullets" % len(bullets))
    if not re.search(r"\b[0-9]+\s+words\b", sections["Output contract"]):
        add_to(v, "C03-R04", "output contract has no word cap")
    return v


def sha_bytes(data):
    return hashlib.sha256(data).hexdigest()


def manifest_digest(files):
    text = ""
    for f in sorted(files, key=lambda f: f["path"].encode("utf-8")):
        text += f["path"] + "\0" + f["sha256"] + "\n"
    return sha(text)


def version_tuple(s):
    return tuple(int(x) for x in s.split("."))


def section_text(text, title):
    m = re.search(r"^## " + re.escape(title) + r"\s*$", text, re.M)
    if not m:
        return None
    rest = text[m.end():]
    nxt = re.search(r"^## ", rest, re.M)
    return (rest[:nxt.start()] if nxt else rest).strip()


def when_ok(s):
    return isinstance(s, str) and bool(s) and all(CLAUSE_RE.match(c) for c in s.split(" and "))


def escalation_ok(esc):
    return (
        isinstance(esc, dict)
        and set(esc) == set(("max_rounds", "requires_new_evidence"))
        and is_int(esc.get("max_rounds"))
        and esc.get("max_rounds") == 1
        and esc.get("requires_new_evidence") is True
    )


def neutral_hits(texts):
    hits = []
    for text in texts:
        for term in NEUTRAL_TERMS:
            if re.search(r"\b" + re.escape(term) + r"\b", text, re.I):
                hits.append(term)
    return sorted(set(hits))


def neutral_texts(fm, soul, doctrine):
    texts = [soul or "", doctrine or "", str(fm.get("summary") or "")]
    for key in ("triggers", "can", "cannot"):
        value = fm.get(key)
        if isinstance(value, list):
            texts.extend(x for x in value if isinstance(x, str))
    return texts


def check_skill_refs(fm, known):
    v = {}
    req = fm.get("required_skills") or {}
    cond = fm.get("conditional_skills") or {}
    if not isinstance(req, dict) or not isinstance(cond, dict):
        add_to(v, "C03-R11", "the skill references are not maps")
        return v
    for sid, ver in req.items():
        if not (isinstance(ver, str) and VERSION_RE.match(ver)):
            add_to(v, "C03-R11", "required %s has version %r" % (sid, ver))
        elif known is not None and (sid not in known or version_tuple(ver) > version_tuple(known[sid])):
            add_to(v, "C03-R11", "required %s %s is not in the library" % (sid, ver))
    for sid, spec in cond.items():
        if not isinstance(spec, dict) or set(spec) != set(("version", "when")):
            add_to(v, "C03-R11", "conditional %s needs version and when" % sid)
            continue
        if not (isinstance(spec["version"], str) and VERSION_RE.match(spec["version"])):
            add_to(v, "C03-R11", "conditional %s has version %r" % (sid, spec["version"]))
        elif known is not None and (sid not in known or version_tuple(spec["version"]) > version_tuple(known[sid])):
            add_to(v, "C03-R11", "conditional %s %s is not in the library" % (sid, spec["version"]))
        if not when_ok(spec["when"]):
            add_to(v, "C03-R11", "conditional %s has the when clause %r" % (sid, spec["when"]))
        if sid in req:
            add_to(v, "C03-R11", "%s is both required and conditional" % sid)
    if fm.get("kind") == "module" and (req or cond):
        add_to(v, "C03-R11", "a module has no skills")
    return v


def check_agent(fm, name):
    v = {}
    for key in SCHEMA_ROLE_KEYS:
        if key not in fm:
            add_to(v, "C03-R02", "missing key %s" % key)
    for key in fm:
        if key not in SCHEMA_ROLE_KEYS:
            add_to(v, "C03-R02", "unknown key %s" % key)
    if fm.get("schema") != 3 or not is_int(fm.get("schema")):
        add_to(v, "C03-R02", "schema is not 3")
    if name not in ROLE_IDS or fm.get("id") != "legion:%s" % name:
        add_to(v, "C03-R01", "id %r is not legion:%s" % (fm.get("id"), name))
    expect_kind = KIND_OF_ROLE.get(name, "agent")
    if fm.get("kind") != expect_kind:
        add_to(v, "C03-R09", "kind %r, expected %r" % (fm.get("kind"), expect_kind))
    rev = fm.get("revision")
    if not is_int(rev) or rev < 1:
        add_to(v, "C03-R02", "revision is not an integer of at least 1")
    for key, limit in (("name", 60), ("summary", 200)):
        val = fm.get(key)
        if not isinstance(val, str) or not val or len(val) > limit:
            add_to(v, "C03-R02", "%s is not a string of at most %d characters" % (key, limit))
    if fm.get("lifecycle") not in ("task", "persistent", "both"):
        add_to(v, "C03-R02", "lifecycle %r" % (fm.get("lifecycle"),))
    expect_modes = ["light", "deep"] if name == "oracle" else []
    if fm.get("modes") != expect_modes:
        add_to(v, "C03-R08", "modes %r, expected %r" % (fm.get("modes"), expect_modes))
    if fm.get("extendable") is not (expect_kind == "agent"):
        add_to(v, "C03-R12", "extendable is not %r" % (expect_kind == "agent",))
    if fm.get("extends") is not None:
        add_to(v, "C03-R12", "a catalog role extends nothing")
    expect_locked = LOCKED if expect_kind == "agent" else []
    if fm.get("locked") != expect_locked:
        add_to(v, "C03-R12", "locked is %r, expected %r" % (fm.get("locked"), expect_locked))
    ver = fm.get("verification")
    if not (is_str_list(ver) and all(x in VERIFY_TOKENS for x in ver)):
        add_to(v, "C03-R02", "verification has a token outside the vocabulary")
    mr = fm.get("model_requirements")
    if not isinstance(mr, dict) or set(mr) != set(MODEL_REQ_KEYS):
        add_to(v, "C03-R02", "model_requirements has the wrong keys")
    else:
        if not is_int(mr["reasoning"]) or not 0 <= mr["reasoning"] <= 3:
            add_to(v, "C03-R02", "reasoning is not 0 to 3")
        if mr["tier"] not in MODELS:
            add_to(v, "C03-R03", "tier %r is not a capability tier" % (mr["tier"],))
        if not isinstance(mr["vision"], bool):
            add_to(v, "C03-R02", "vision is not a boolean")
        if not is_int(mr["context_tokens"]) or mr["context_tokens"] < 1:
            add_to(v, "C03-R02", "context_tokens is not a positive integer")
        if mr["tool_schema"] not in TOOL_SCHEMAS:
            add_to(v, "C03-R02", "tool_schema %r" % (mr["tool_schema"],))
    tools = fm.get("tools")
    if not (is_str_list(tools) and all(x in TOOL_CLASSES for x in tools)):
        add_to(v, "C03-R02", "tools has a class outside the list")
    if fm.get("isolation") not in ISOLATIONS:
        add_to(v, "C03-R02", "isolation %r" % (fm.get("isolation"),))
    for key in ("triggers", "can", "cannot"):
        if key in fm and not is_str_list(fm[key]):
            add_to(v, "C03-R02", "%s is not a list of strings" % key)
    if "escalation" in fm and not escalation_ok(fm["escalation"]):
        add_to(v, "C03-R06", "escalation is not the fixed value")
    if not is_int(fm.get("output_words")) or fm.get("output_words", 0) < 1:
        add_to(v, "C03-R02", "output_words is not a positive integer")
    proj = fm.get("projection")
    if not isinstance(proj, dict) or set(proj) != set(("harness_agents",)) or not is_str_list(proj.get("harness_agents")):
        add_to(v, "C03-R09", "projection is not {harness_agents: [...]}")
    elif expect_kind == "module" and proj["harness_agents"]:
        add_to(v, "C03-R09", "a module projects as a harness agent")
    return v


def check_soul(text):
    v = {}
    heads = re.findall(r"^## (.+?)\s*$", text, re.M)
    if heads != ["Identity", "Voice", "Boundaries"]:
        add_to(v, "C03-R13", "sections %r" % (heads,))
    size = len(text.encode("utf-8"))
    if size > BUDGETS.LIMITS["soul"]:
        add_to(v, "C03-R13", "SOUL.md is %d bytes" % size)
    sentences = re.findall(r"[^.!?]+[.!?]", section_text(text, "Identity") or "")
    if len(sentences) > 3:
        add_to(v, "C03-R05", "identity has %d sentences" % len(sentences))
    return v


def check_doctrine(text, words):
    v = {}
    heads = re.findall(r"^## (.+?)\s*$", text, re.M)
    if heads[:2] != ["Method", "Output contract"]:
        add_to(v, "C03-R14", "sections start %r" % (heads[:2],))
    bullets = [l for l in (section_text(text, "Method") or "").split("\n") if re.match(r"^\s*[-*] ", l)]
    if len(bullets) > 8:
        add_to(v, "C03-R05", "method has %d bullets" % len(bullets))
    m = re.search(r"\b([0-9]+)\s+words\b", section_text(text, "Output contract") or "")
    if not m:
        add_to(v, "C03-R14", "output contract has no word cap")
    elif int(m.group(1)) != words:
        add_to(v, "C03-R14", "word cap %s differs from output_words %s" % (m.group(1), words))
    return v


def flow_list(items):
    return "[" + ", ".join(items) + "]"


def render_card(fm, soul, doctrine):
    name = fm["id"].split(":", 1)[1]
    tools = []
    for cls in fm["tools"]:
        for tool in TOOL_NAMES[cls]:
            if tool not in tools:
                tools.append(tool)
    front = [
        "name: " + name, "kind: " + fm["kind"], "summary: " + fm["summary"],
        "model: " + fm["model_requirements"]["tier"], "tools: " + flow_list(tools),
        "isolation: " + fm["isolation"], "modes: " + flow_list(fm["modes"]),
        "triggers: " + flow_list(fm["triggers"]), "can: " + flow_list(fm["can"]),
        "cannot: " + flow_list(fm["cannot"]),
        "escalation:", "  max_rounds: 1", "  requires_new_evidence: true",
    ]
    body = [
        "## Identity\n" + section_text(soul, "Identity"),
        "## Authority\nCan: " + "; ".join(fm["can"]) + ". Cannot: " + "; ".join(fm["cannot"]) + ".",
        "## Triggers\nAttach when: " + "; ".join(fm["triggers"]) + ".",
        "## Method\n" + section_text(doctrine, "Method"),
        "## Output contract\n" + section_text(doctrine, "Output contract"),
    ]
    return "---\n" + "\n".join(front) + "\n---\n" + "\n\n".join(body) + "\n"


def extends_cycle(defs, start):
    seen = []
    cur = start
    while cur is not None:
        if cur in seen:
            return True
        seen.append(cur)
        ref = (defs.get(cur) or {}).get("extends")
        cur = ref.split("@", 1)[0] if isinstance(ref, str) else None
    return False


def check_extension(base, ext, base_digest, revisions):
    v = {}
    ref = ext.get("extends")
    m = re.match(r"^([a-z]+:[A-Za-z0-9._-]+)@([0-9]+)$", ref) if isinstance(ref, str) else None
    if not m:
        add_to(v, "C03-R12", "extends is not <base id>@<revision>")
        return v
    if m.group(1) != base.get("id") or revisions.get(m.group(1)) != int(m.group(2)):
        add_to(v, "C03-R12", "extends names a base or a revision the catalog does not list")
    if ext.get("kind") != base.get("kind"):
        add_to(v, "C03-R12", "kind differs from the base")
    if ext.get("doctrine") not in ("inherit", base_digest):
        add_to(v, "C03-R12", "the doctrine is replaced")
    base_req = base.get("required_skills") or {}
    ext_req = ext.get("required_skills") or {}
    for sid, ver in base_req.items():
        if sid not in ext_req or version_tuple(ext_req[sid]) < version_tuple(ver):
            add_to(v, "C03-R12", "required skill %s removed or lowered" % sid)
    if not set(base.get("verification") or []) <= set(ext.get("verification") or []):
        add_to(v, "C03-R12", "a verification requirement is dropped")
    if not set(ext.get("tools") or []) <= set(base.get("tools") or []):
        add_to(v, "C03-R12", "the tool ceiling is widened")
    if not set(base.get("locked") or []) <= set(ext.get("locked") or []):
        add_to(v, "C03-R12", "a locked item is unlocked")
    if not set(ext.get("modes") or []) <= set(base.get("modes") or []):
        add_to(v, "C03-R12", "a mode is added")
    bm = base.get("model_requirements") or {}
    em = ext.get("model_requirements") or {}
    if em.get("reasoning", -1) < bm.get("reasoning", 0) or em.get("context_tokens", 0) < bm.get("context_tokens", 0):
        add_to(v, "C03-R12", "model requirements are lowered")
    if bm.get("vision") and not em.get("vision"):
        add_to(v, "C03-R12", "vision is dropped")
    rank = {"basic": 0, "standard": 1, "advanced": 2}
    if rank.get(em.get("tool_schema"), -1) < rank.get(bm.get("tool_schema"), 0):
        add_to(v, "C03-R12", "the tool-schema class is lowered")
    return v


def check_catalog_manifest(m, sources):
    v = {}
    if not isinstance(m, dict) or set(m) != set(("schema", "package", "compat", "entries")) or m.get("schema") != 1:
        add_to(v, "C03-R16", "manifest keys")
        return v
    pkg = m["package"]
    if set(pkg) != set(("kind", "name", "version", "source_commit", "stand_in")) or pkg.get("kind") != "agent-catalog":
        add_to(v, "C03-R16", "package keys")
    if set(m["compat"]) != set(("manifest_schema", "min_host_schema")):
        add_to(v, "C03-R16", "compat keys")
    ids = []
    for e in m["entries"]:
        if set(e) != set(("id", "kind", "revision", "digest", "modes", "files")):
            add_to(v, "C03-R16", "entry keys")
            continue
        ids.append(e["id"])
        name = e["id"].split(":", 1)[1] if ":" in e["id"] else ""
        if not e["id"].startswith("legion:") or name not in ROLE_IDS:
            add_to(v, "C03-R01", "entry id %r" % (e["id"],))
        if e["kind"] != KIND_OF_ROLE.get(name, "agent"):
            add_to(v, "C03-R09", "entry %s has kind %r" % (e["id"], e["kind"]))
        if not is_int(e["revision"]) or e["revision"] < 1:
            add_to(v, "C03-R16", "entry %s revision" % e["id"])
        if [f.get("role") for f in e["files"]] != ["agent", "soul", "doctrine"]:
            add_to(v, "C03-R16", "entry %s files are not agent, soul, doctrine" % e["id"])
        for f in e["files"]:
            if set(f) != set(("role", "path", "sha256", "size")) or not is_hex(f["sha256"], 64) or not is_int(f["size"]):
                add_to(v, "C03-R16", "file keys of %s" % e["id"])
                continue
            data = sources.get(f["path"]) if sources else None
            if data is not None and (sha_bytes(data) != f["sha256"] or len(data) != f["size"]):
                add_to(v, "C03-R16", "file %s does not match its hash" % f["path"])
        if e["digest"] != manifest_digest(e["files"]):
            add_to(v, "C03-R16", "entry %s digest does not follow the formula" % e["id"])
    if ids != sorted(ids):
        add_to(v, "C03-R16", "entries are not sorted by id")
    return v


def check_revisions(prev, new):
    v = {}
    old = dict((e["id"], e) for e in prev.get("entries") or [])
    for e in new.get("entries") or []:
        o = old.get(e["id"])
        if o is None:
            continue
        if e["revision"] < o["revision"]:
            add_to(v, "C03-R16", "%s revision is lowered" % e["id"])
        if e["revision"] == o["revision"] and e["digest"] != o["digest"]:
            add_to(v, "C03-R16", "%s changed with the same revision" % e["id"])
    return v


LIB_ENTRY_KEYS = (
    "id", "version", "path", "digest", "domain", "tier", "description", "paths", "triggers", "roles",
    "disable_model_invocation", "effects", "host_requirements", "phone_capable", "files",
)


def library_entry(text, folder, files):
    front, body = split_doc(text)
    fm = parse_yaml(front)
    lg = fm["metadata"]["legion"]
    return {
        "id": fm["name"], "version": lg["version"], "path": "library/%s/%s" % (lg["domain"], folder),
        "digest": manifest_digest(files), "domain": lg["domain"], "tier": lg["tier"],
        "description": fm["description"], "paths": fm.get("paths", []), "triggers": lg.get("triggers", []),
        "roles": lg.get("roles", []), "disable_model_invocation": fm.get("disable-model-invocation", False),
        "effects": lg["effects"], "host_requirements": lg["host_requirements"],
        "phone_capable": lg["phone_capable"], "files": files,
    }


def check_library_manifest(m):
    v = {}
    if not isinstance(m, dict) or set(m) != set(("schema", "package", "compat", "skills")) or m.get("schema") != 1:
        add_to(v, "C02-R10", "manifest keys")
        return v
    pkg = m["package"]
    if set(pkg) != set(("kind", "name", "version", "source_commit", "visibility", "stand_in")) or pkg.get("kind") != "skill-library":
        add_to(v, "C02-R10", "package keys")
    if set(m["compat"]) != set(("manifest_schema", "min_host_schema")):
        add_to(v, "C02-R10", "compat keys")
    ids = []
    for s in m["skills"]:
        if set(s) != set(LIB_ENTRY_KEYS):
            add_to(v, "C02-R10", "skill entry keys")
            continue
        ids.append(s["id"])
        if s["domain"] not in DOMAINS or s["tier"] not in TIERS:
            add_to(v, "C02-R04", "%s domain or tier" % s["id"])
        if s["path"] != "library/%s/%s" % (s["domain"], s["id"]):
            add_to(v, "C02-R10", "%s path" % s["id"])
        if s["digest"] != manifest_digest(s["files"]):
            add_to(v, "C02-R10", "%s digest does not follow the formula" % s["id"])
        if s["phone_capable"] and ("process-exec" in s["effects"] or s["host_requirements"]):
            add_to(v, "C02-R14", "%s is phone capable with process-exec or a host requirement" % s["id"])
        for f in s["files"]:
            rel = f["path"]
            if os.path.splitext(rel)[1] in CODE_EXT and not (rel.startswith("assets/") or "/assets/" in rel):
                add_to(v, "C02-R15", "%s holds the executable file %s" % (s["id"], rel))
    if ids != sorted(ids) or len(set(ids)) != len(ids):
        add_to(v, "C02-R01", "skills are not sorted and unique")
    return v


def check_route(r):
    v = {}
    if not isinstance(r, dict) or set(r) != set(("role", "intent", "risk", "conditions", "why", "tier_used", "abstained")):
        add_to(v, "C07-R17", "route keys")
        return v
    if r["role"] is not None and r["role"] not in ROUTE_ROLES:
        add_to(v, "C07-R17", "role %r" % (r["role"],))
    if (r["role"] is None) is not (r["abstained"] is True):
        add_to(v, "C07-R17", "role null and abstained disagree")
    if r["intent"] not in INTENTS or r["risk"] not in RISKS:
        add_to(v, "C07-R17", "intent or risk")
    c = r["conditions"]
    if not isinstance(c, dict) or set(c) != set(CONDITION_KEYS):
        add_to(v, "C07-R17", "conditions are not exactly %r" % (CONDITION_KEYS,))
    elif c["domain"] not in WORK_DOMAINS or not isinstance(c["critical_path"], bool) or not isinstance(c["failure"], bool):
        add_to(v, "C07-R17", "condition values")
    if not isinstance(r["why"], str) or len(r["why"]) > 200:
        add_to(v, "C07-R17", "why")
    if r["tier_used"] not in (0, 1) or not isinstance(r["abstained"], bool):
        add_to(v, "C07-R17", "tier_used or abstained")
    return v


def check_route_row(row):
    v = {}
    if not isinstance(row, dict) or set(row) != set(("prompt", "role", "intent", "risk", "conditions")):
        add_to(v, "C07-R11", "row keys")
        return v
    probe = dict(row)
    probe.update({"why": "label", "tier_used": 0, "abstained": row.get("role") is None})
    probe.pop("prompt")
    for rule, errs in check_route(probe).items():
        add_to(v, rule, "; ".join(errs))
    c = row["conditions"]
    if isinstance(c, dict) and c.get("critical_path") is True and row["risk"] not in ("L2", "L3"):
        add_to(v, "C07-R11", "a critical-path prompt labelled below L2")
    return v


def check_rules_json(r):
    v = {}
    if not isinstance(r, dict) or r.get("schema") != 2 or set(r) != set(
        ("schema", "roles", "domains", "intent", "explicit", "events", "depth")
    ):
        add_to(v, "C07-R02", "rules keys")
        return v
    roles = r["roles"]
    if not (is_str_list(roles) and all(x in ROUTE_ROLES for x in roles)):
        add_to(v, "C07-R02", "roles")
    if r["domains"] != list(WORK_DOMAINS):
        add_to(v, "C07-R02", "domains")
    for cmd, role in r["explicit"].items():
        if role not in (roles or []):
            add_to(v, "C07-R02", "explicit %s targets %r" % (cmd, role))
    if set(r["intent"]) != set(INTENTS):
        add_to(v, "C07-R02", "intent tables")
    if set(r["depth"]) != set(("l0_max_files", "l0_max_changed_lines", "l2_min_packages", "l3_min_packages")):
        add_to(v, "C07-R02", "depth keys")
    return v


def report_validation(label, violations, rules, expected):
    ns = rules[0][:3]
    if expected is None:
        for rule in rules:
            R.check(rule, "%s valid" % label, rule not in violations, "; ".join(violations.get(rule, [])[:3]))
        return
    for rule in sorted(expected):
        R.check(rule, "%s invalid for %s" % (label, rule), rule in violations, "violation not detected")
    extra = sorted(set(violations) - set(expected))
    R.check(ns + "-R10", "%s has no unexpected violations" % label, not extra, ", ".join(extra))


def ref_kind(name):
    n = (name or "").lower()
    if not n:
        return "none"
    if n in ("bash", "shell", "run_command", "exec_command", "local_shell", "run_shell_command", "powershell", "shell_command"):
        return "shell"
    if n == "apply_patch":
        return "patch"
    if n in ("edit", "multiedit", "edit_file", "notebookedit", "replace", "str_replace"):
        return "edit"
    if n in ("write", "write_file", "create_file"):
        return "write"
    if n in ("webfetch", "websearch", "web_fetch", "web_search", "search_web"):
        return "web"
    if n.startswith("mcp__") or n.startswith("mcp_") or n == "call_mcp_tool":
        return "mcp"
    return "other"


def slash(p):
    return (p or "").replace("\\", "/")


def ref_abs(path, proj):
    p = slash(path)
    if p.startswith("/") or re.match(r"^[A-Za-z]:/", p):
        return p
    return slash(proj).rstrip("/") + "/" + p


def ref_rel(abs_path, proj):
    base = slash(proj).rstrip("/") + "/"
    if abs_path.startswith(base):
        return abs_path[len(base):], False
    return "", True


def ref_patch_edits(text, proj):
    out, cur = [], None
    for line in (text or "").split("\n"):
        m = re.match(r"^\*\*\* (Add|Update|Delete) File: (.+)$", line)
        if m:
            cur = {"path": m.group(2).strip(), "old": [], "new": [], "op": m.group(1).lower()}
            out.append(cur)
            continue
        if cur is None or line.startswith("*** ") or line.startswith("@@"):
            continue
        if line.startswith("+"):
            cur["new"].append(line[1:])
        elif line.startswith("-"):
            cur["old"].append(line[1:])
    items = []
    for e in out:
        full = ref_abs(e["path"], proj)
        rel, outside = ref_rel(full, proj)
        items.append({
            "path": rel, "abs": full, "outside": outside,
            "old": "\n".join(e["old"]), "new": "\n".join(e["new"]), "op": e["op"],
        })
    return items


def ref_normalize(harness, event, raw):
    cwd = slash(raw.get("cwd"))
    sid = re.sub(r"[^A-Za-z0-9_-]", "", raw.get("session_id") or "")[:40] or "default"
    ev = {"v": 1, "harness": harness, "event": event, "session": sid, "cwd": cwd, "proj": cwd}
    if event in ("pre_tool", "post_tool"):
        name = raw.get("tool_name") or ""
        ti = raw.get("tool_input") or {}
        kind = ref_kind(name)
        command = None
        if kind == "shell":
            command = ti.get("command") or ti.get("cmd") or ""
            if isinstance(command, list):
                command = " ".join(str(c) for c in command)
        ev["tool"] = {
            "name": name, "kind": kind, "input": ti, "command": command,
            "output": None, "output_obj": None, "exit_code": None,
        }
        if kind == "patch":
            ev["edits"] = ref_patch_edits(ti.get("command") or ti.get("patch") or ti.get("input") or "", cwd)
    if event == "stop":
        ev["final_message"] = raw.get("last_assistant_message") if "last_assistant_message" in raw else None
    ev["stop_reentry"] = bool(raw.get("stop_hook_active"))
    return ev


def is_posix_path(p):
    return "\\" not in p


def check_event(ev):
    v = {}
    if not isinstance(ev, dict):
        return {"C04-R01": ["not an object"]}
    allowed = (
        "v", "harness", "event", "session", "cwd", "proj", "prompt", "tool", "calls", "edits",
        "final_message", "stop_reentry", "trigger", "source", "transcript_path", "extra", "stop_results",
    )
    for key in ev:
        if key not in allowed:
            add_to(v, "C04-R01", "unknown field %s" % key)
    if not is_int(ev.get("v")) or ev.get("v") != 1:
        add_to(v, "C04-R01", "v is not 1")
    if ev.get("harness") not in HARNESSES:
        add_to(v, "C04-R01", "harness %r" % (ev.get("harness"),))
    name = ev.get("event")
    if name not in EVENTS:
        add_to(v, "C04-R01", "event %r" % (name,))
    if not isinstance(ev.get("session"), str) or not re.match(r"^[A-Za-z0-9_-]{1,40}$", ev["session"]):
        add_to(v, "C04-R01", "session")
    for key in ("cwd", "proj"):
        if not isinstance(ev.get(key), str) or not ev[key]:
            add_to(v, "C04-R02", "%s missing" % key)
        elif not is_posix_path(ev[key]):
            add_to(v, "C04-R02", "%s has a backslash" % key)
    if isinstance(ev.get("cwd"), str) and isinstance(ev.get("proj"), str):
        if not (ev["cwd"] == ev["proj"] or ev["cwd"].startswith(ev["proj"].rstrip("/") + "/")):
            add_to(v, "C04-R02", "cwd is not inside proj")
    if not isinstance(ev.get("stop_reentry"), bool):
        add_to(v, "C04-R01", "stop_reentry is not a boolean")
    if "prompt" in ev and (name != "prompt" or not isinstance(ev["prompt"], str)):
        add_to(v, "C04-R01", "prompt only on the prompt event, as a string")
    if name == "prompt" and not isinstance(ev.get("prompt"), str):
        add_to(v, "C04-R01", "prompt event without prompt")
    if "final_message" in ev and (name != "stop" or not (ev["final_message"] is None or isinstance(ev["final_message"], str))):
        add_to(v, "C04-R01", "final_message only on stop, string or null")
    if "trigger" in ev and (name not in ("pre_compact", "post_compact") or ev["trigger"] not in ("manual", "auto")):
        add_to(v, "C04-R01", "trigger")
    if "source" in ev and (name != "session_start" or ev["source"] not in ("startup", "resume", "clear", "compact")):
        add_to(v, "C04-R01", "source")
    tool = ev.get("tool")
    if name in ("pre_tool", "post_tool") and not isinstance(tool, dict):
        add_to(v, "C04-R01", "%s without tool" % name)
    if "tool" in ev and name not in ("pre_tool", "post_tool"):
        add_to(v, "C04-R01", "tool on %s" % name)
    if isinstance(tool, dict):
        for key in ("name", "kind", "input", "command", "output", "output_obj", "exit_code"):
            if key not in tool:
                add_to(v, "C04-R01", "tool.%s missing" % key)
        for key in tool:
            if key not in ("name", "kind", "input", "command", "output", "output_obj", "exit_code",
                           "tool_use_id", "failure", "is_error", "interrupted"):
                add_to(v, "C04-R01", "tool.%s unknown" % key)
        if not isinstance(tool.get("name"), str):
            add_to(v, "C04-R01", "tool.name")
        if tool.get("kind") not in TOOL_KINDS:
            add_to(v, "C04-R01", "tool.kind %r" % (tool.get("kind"),))
        if not isinstance(tool.get("input"), dict):
            add_to(v, "C04-R01", "tool.input")
        if (tool.get("kind") == "shell") != isinstance(tool.get("command"), str):
            add_to(v, "C04-R01", "tool.command is a string exactly for shell")
        if not (tool.get("output") is None or isinstance(tool.get("output"), str)):
            add_to(v, "C04-R01", "tool.output")
        if not (tool.get("exit_code") is None or is_int(tool.get("exit_code"))):
            add_to(v, "C04-R01", "tool.exit_code")
        if tool.get("kind") in ("edit", "write", "patch") and not isinstance(ev.get("edits"), list):
            add_to(v, "C04-R01", "edit kind without edits")
    if "edits" in ev:
        if not isinstance(ev["edits"], list):
            add_to(v, "C04-R01", "edits")
        else:
            for item in ev["edits"]:
                for key in ("path", "abs", "outside", "old", "new", "op"):
                    if key not in item:
                        add_to(v, "C04-R01", "edits item missing %s" % key)
                for key in item:
                    if key not in ("path", "abs", "outside", "old", "new", "op", "append", "moved_to"):
                        add_to(v, "C04-R01", "edits item key %s" % key)
                if item.get("op") not in EDIT_OPS:
                    add_to(v, "C04-R01", "edits op %r" % (item.get("op"),))
                if not isinstance(item.get("outside"), bool):
                    add_to(v, "C04-R01", "edits outside")
                elif item["outside"] != (item.get("path") == ""):
                    add_to(v, "C04-R01", "edits path is empty exactly when outside")
                for key in ("path", "abs"):
                    if not isinstance(item.get(key), str) or "\\" in item[key]:
                        add_to(v, "C04-R01", "edits %s is not a slash path" % key)
    if "stop_results" in ev:
        if name != "stop" or not isinstance(ev["stop_results"], list):
            add_to(v, "C04-R48", "stop_results only on stop, as a list")
        else:
            for item in ev["stop_results"]:
                if not isinstance(item, dict) or set(item) - set(("module", "reopen", "reason", "kind", "bp_condition")) or set(("module", "reopen", "reason", "kind")) - set(item):
                    add_to(v, "C04-R48", "stop_results item keys")
                    continue
                if item["module"] not in STOP_MODULES or not isinstance(item["reopen"], bool) or not isinstance(item["reason"], str) or item["kind"] not in STOP_KINDS:
                    add_to(v, "C04-R48", "stop_results item values")
                if "bp_condition" in item and not isinstance(item["bp_condition"], str):
                    add_to(v, "C04-R50", "bp_condition")
    if "calls" in ev and name != "post_tool_batch":
        add_to(v, "C04-R01", "calls only on post_tool_batch")
    return v


def check_decision(d, full):
    errs = []
    if not isinstance(d, dict):
        return ["not an object"]
    allowed = ("decision", "reason", "context", "user_message", "replace_output", "code")
    for key in d:
        if key not in allowed:
            errs.append("unknown key %s" % key)
    if full:
        for key in ("decision", "reason", "context", "user_message", "replace_output"):
            if key not in d:
                errs.append("missing %s" % key)
    dec = d.get("decision")
    if "decision" in d and dec not in DECISIONS:
        errs.append("decision %r" % (dec,))
    for key in ("reason", "context", "user_message"):
        if key in d and not isinstance(d[key], str):
            errs.append("%s is not a string" % key)
    if dec in ("deny", "ask", "halt") and not (isinstance(d.get("reason"), str) and d["reason"]):
        errs.append("%s without a reason" % dec)
    if dec == "allow" and d.get("reason"):
        errs.append("allow with a reason")
    if dec == "ask" and d.get("code") not in ASK_CODES:
        errs.append("ask with code %r" % (d.get("code"),))
    if "code" in d and not isinstance(d["code"], str):
        errs.append("code is not a string")
    return errs


def check_stop_result(d):
    errs = []
    if not isinstance(d, dict):
        return ["not an object"]
    for key in d:
        if key not in ("reopen", "reason", "kind"):
            errs.append("unknown key %s" % key)
    if not isinstance(d.get("reopen"), bool):
        errs.append("reopen is not a boolean")
    if d.get("reopen") and not (isinstance(d.get("reason"), str) and d["reason"]):
        errs.append("reopen without a reason")
    if "kind" in d and d["kind"] not in STOP_KINDS:
        errs.append("kind %r" % (d["kind"],))
    return errs


def ref_typed(prompt):
    text = prompt.lstrip()
    if not text:
        return False
    if any(text.startswith(p) for p in NOT_TYPED_PREFIXES):
        return False
    return not any(m in text for m in NOT_TYPED_MARKERS)


REF_EMBEDDED = re.compile(r"<(cross-session-message|pasted_content|task-notification|system-reminder|side-sessions-event|scheduled-task|ci-monitor-event)\b[^>]*>.*?(</\1>|\Z)|^\s*\[Pulse Chat\b.*\Z", re.S | re.M)


def ref_strip_embedded(prompt):
    return REF_EMBEDDED.sub("", prompt)


def ref_strip_quoted(prompt):
    out, fenced = [], False
    for line in ref_strip_embedded(prompt).split("\n"):
        s = line.strip()
        if s.startswith("```"):
            fenced = not fenced
            continue
        if fenced or s.startswith(">"):
            continue
        out.append(line)
    return "\n".join(out)


def ref_is_order(prompt):
    for clause in re.split(r"(?<=[.!?\n;:])", ref_strip_quoted(prompt)):
        c = clause.strip()
        low = c.lower()
        if low.startswith("please "):
            low = low[7:]
        if not low or c[:1] in QUOTE_MARKS or low[:1] in QUOTE_MARKS:
            continue
        if any(low.startswith(o) for o in OPENERS) and not c.endswith("?") and not low.startswith("never mind"):
            return True
    return False


def ref_drops(prompt):
    m = re.search(r"\bdrop\s+(?:standing\s+)?orders?\s+(#?[0-9]+(?:\s*(?:,|and|&)\s*#?[0-9]+)*)", prompt, re.I)
    return [int(x) for x in re.findall(r"[0-9]+", m.group(1))] if m else []


def ref_classify(prompt):
    if not ref_typed(prompt):
        return {"typed": False, "order": None, "drop": []}
    dropped = ref_drops(prompt)
    if dropped:
        return {"typed": True, "order": None, "drop": dropped}
    if prompt.lstrip().startswith("/order "):
        return {"typed": True, "order": prompt.lstrip()[7:].strip()[:2000], "drop": []}
    if ref_is_order(prompt):
        return {"typed": True, "order": ref_strip_embedded(prompt).strip()[:2000], "drop": []}
    return {"typed": True, "order": None, "drop": []}


def ref_lexical(p, unc=False):
    m = re.match(r"^//([^/]+)/([^/]+)(/.*)?$", p) if unc else None
    if m:
        prefix, rest = "//" + m.group(1) + "/" + m.group(2), m.group(3) or "/"
    else:
        m = re.match(r"^([A-Za-z]:)(/.*)?$", p)
        if m:
            prefix, rest = m.group(1), m.group(2) or "/"
        else:
            prefix, rest = "", p
    segs = []
    for s in rest.split("/"):
        if s in ("", "."):
            continue
        if s == "..":
            if segs:
                segs.pop()
            continue
        segs.append(s)
    return prefix, segs


def ref_prep(path, plat):
    p = slash(path)
    if plat == "win32":
        if p.startswith("//?/UNC/"):
            p = "//" + p[8:]
        elif p.startswith("//?/"):
            p = p[4:]
        m = re.match(r"^/mnt/([A-Za-z])(/.*)?$", p) or re.match(r"^/([A-Za-z])(/.*)?$", p)
        if m:
            p = m.group(1) + ":" + (m.group(2) or "/")
        m = re.match(r"^([A-Za-z]):", p)
        if m:
            p = m.group(1).lower() + p[1:]
    return p


def ref_norm_path(path, proj, plat, real=False):
    p = ref_prep(path, plat)
    base = ref_prep(proj, plat)
    if not (p.startswith("/") or re.match(r"^[A-Za-z]:/", p)):
        p = base.rstrip("/") + "/" + p
    unc = plat == "win32" and p.startswith("//")
    prefix, segs = ref_lexical(p, unc)
    bprefix, bsegs = ref_lexical(base, plat == "win32" and base.startswith("//"))
    if plat == "win32":
        segs = [s.split(":")[0].rstrip(". ") for s in segs]
        segs = [s for s in segs if s]
        bsegs = [s.split(":")[0].rstrip(". ") for s in bsegs]
    fold = (lambda s: s.lower()) if plat in ("win32", "darwin") else (lambda s: s)
    if fold(prefix) != fold(bprefix) or [fold(s) for s in segs[:len(bsegs)]] != [fold(s) for s in bsegs]:
        raise ValueError("outside the repository")
    rest = segs[len(bsegs):]
    text = "/".join(rest) if rest else "."
    if real and not unc:
        target = prefix + "/" + "/".join(segs)
        if os.path.exists(target):
            return ref_norm_path(os.path.realpath(target), proj, plat)
    return text


def deep_merge(base, over):
    out = copy.deepcopy(base)
    for key, value in over.items():
        if isinstance(value, dict) and isinstance(out.get(key), dict):
            out[key] = deep_merge(out[key], value)
        else:
            out[key] = copy.deepcopy(value)
    return out


def ref_policy_digest(cfg):
    receipt = cfg.get("receipt")
    if isinstance(receipt, dict):
        receipt = dict((k, v) for k, v in receipt.items() if k != "pins")
    obj = {
        "depth.critical_paths": (cfg.get("depth") or {}).get("critical_paths"),
        "gate.rules": (cfg.get("gate") or {}).get("rules"),
        "ladder": cfg.get("ladder"),
        "push": cfg.get("push"),
        "receipt": receipt,
        "verify.commands": (cfg.get("verify") or {}).get("commands"),
    }
    return sha(json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False))


def ref_repo_key(common_dir, plat):
    p = slash(common_dir)
    if plat == "win32":
        m = re.match(r"^([A-Za-z]):", p)
        if m:
            p = m.group(1).lower() + p[1:]
    p = p.rstrip("/") or "/"
    if plat in ("win32", "darwin"):
        p = p.lower()
    return sha(p)[:16]


def ref_is_protected(rel):
    key = rel.lower() if sys.platform in ("win32", "darwin") else rel
    for p in POLICY_PREFIXES:
        if key == p or key.startswith(p + "/"):
            return True
    import fnmatch
    last = key.rsplit("/", 1)[-1]
    for pat in EDITS_PROTECT:
        target = key if "/" in pat else last
        if fnmatch.fnmatchcase(target, pat):
            return True
    return False


def ref_dedupe_key(kind, input_digest, env_digest):
    return sha(kind + "\0" + input_digest + "\0" + env_digest)[:32]


def ref_r3(has_receipt, verify_ok=None, bound=None, payload_ok=None, submitted=False):
    if not has_receipt:
        if submitted:
            return ("pending", "no-receipt", "self", False)
        return ("not-run", "no-receipt", "self", False)
    if not verify_ok:
        return ("not-run", "receipt-unverified", "self", False)
    if not bound:
        return ("not-run", "unbound", "broker", True)
    if payload_ok:
        return ("pass", None, "broker", True)
    return ("fail", "run-failed", "broker", True)


def ref_payload_ok(p):
    try:
        return (
            p["result"]["status"] == "SUCCEEDED"
            and p["result"]["exitCode"] == 0
            and p["descendants"]["status"] == "tree-contained"
            and p["inputBoundary"]["status"] in ("intact", "unrequested")
        )
    except (KeyError, TypeError):
        return False


def ref_r0(verdict, head, dirty):
    if dirty:
        return ("not-run", "dirty-tree")
    ok = (
        verdict.get("status") == "pass"
        and verdict.get("commit") == head
        and all(s.get("status") == "pass" for s in verdict.get("scans", []))
    )
    return ("pass", None) if ok else ("fail", None)


def check_evidence(rec):
    v = {}
    fields = (
        "id", "task_id", "revision", "tree", "criteria_digest", "policy_digest", "env_digest", "rungs",
        "ts", "freshness_s", "issuer", "issuer_verified", "artifact_hash", "highest_rung", "status", "invalidated_at",
    )
    for key in fields:
        if key not in rec:
            add_to(v, "C05-R08", "missing %s" % key)
    for key in rec:
        if key not in fields:
            add_to(v, "C05-R08", "unknown field %s" % key)
    typed = (
        ("id", is_int), ("task_id", lambda x: isinstance(x, str) and x), ("revision", lambda x: is_hex(x)),
        ("tree", lambda x: is_hex(x)), ("criteria_digest", lambda x: is_hex(x, 64)),
        ("policy_digest", lambda x: is_hex(x, 64)), ("env_digest", lambda x: is_hex(x, 64)),
        ("ts", is_int), ("freshness_s", is_int), ("issuer_verified", lambda x: isinstance(x, bool)),
        ("artifact_hash", lambda x: x is None or is_hex(x, 64)),
        ("highest_rung", lambda x: is_int(x) and -1 <= x <= 3), ("status", lambda x: isinstance(x, str)),
        ("invalidated_at", lambda x: x is None or is_int(x)),
    )
    for key, fn in typed:
        if key in rec and not fn(rec[key]):
            add_to(v, "C05-R08", "%s has the wrong type or value" % key)
    rungs = rec.get("rungs")
    if rec.get("issuer") not in ISSUERS:
        add_to(v, "C05-R01", "issuer %r" % (rec.get("issuer"),))
    if not isinstance(rungs, dict) or tuple(sorted(rungs)) != RUNGS:
        add_to(v, "C05-R01", "rungs keys")
        return v
    rung_keys = (
        "result", "reason", "source", "issuer", "issuer_verified", "receipt_path", "job_id", "started_at", "ended_at",
    )
    for name in RUNGS:
        r = rungs[name]
        for key in rung_keys:
            if key not in r:
                add_to(v, "C05-R08", "%s.%s missing" % (name, key))
        if r.get("result") not in RESULTS:
            add_to(v, "C05-R01", "%s.result %r" % (name, r.get("result")))
        if r.get("source") not in RUNG_SOURCES or r.get("issuer") not in ISSUERS:
            add_to(v, "C05-R01", "%s source or issuer" % name)
        if r.get("result") == "pass" and (r.get("issuer") == "self" or r.get("issuer_verified") is not True):
            add_to(v, "C05-R12", "%s passes with issuer %s verified=%s" % (name, r.get("issuer"), r.get("issuer_verified")))
        if r.get("result") == "pending" and r.get("reason") != "no-receipt":
            add_to(v, "C05-R13", "%s pending without no-receipt" % name)
        if r.get("result") == "not-run" and r.get("issuer_verified") is True and r.get("reason") not in ("unbound",):
            add_to(v, "C05-R12", "%s not-run claims a verified issuer" % name)
    passed = [i for i, name in enumerate(RUNGS) if rungs[name].get("result") == "pass"]
    top = max(passed) if passed else -1
    if rec.get("highest_rung") != top:
        add_to(v, "C05-R01", "highest_rung %r but the highest pass is %d" % (rec.get("highest_rung"), top))
    if top >= 0:
        if rec.get("issuer") != rungs[RUNGS[top]].get("issuer") or rec.get("issuer_verified") != rungs[RUNGS[top]].get("issuer_verified"):
            add_to(v, "C05-R12", "record issuer is not the issuer of the highest proven rung")
        m = re.match(r"^verified@R([0-3])(?:, ((?:R[0-3] ?)+) not run)?$", rec.get("status") or "")
        listed = sorted(m.group(2).split()) if m and m.group(2) else []
        r1_na = rungs["R1"].get("result") == "not-run" and rungs["R1"].get("reason") == "unavailable"
        waiting = sorted(
            n for n in RUNGS
            if rungs[n].get("result") in ("not-run", "pending") and int(n[1]) != top and not (n == "R1" and r1_na)
        )
        if not m or int(m.group(1)) != top:
            add_to(v, "C05-R01", "status text %r" % (rec.get("status"),))
        elif "R1" in listed and r1_na:
            add_to(v, "C05-R28", "status lists R1 although it is unavailable and not applicable")
        elif not set(listed) <= set(waiting):
            add_to(v, "C05-R01", "status lists a rung that has a result")
    return v


def satisfies(rec, required, need_verified):
    for name in required:
        r = rec["rungs"][name]
        if r["result"] != "pass":
            return False
        if need_verified and not r["issuer_verified"]:
            return False
    return True


def evidence_valid(rec, current, now):
    keys = ("revision", "tree", "criteria_digest", "policy_digest", "env_digest")
    return now <= rec["ts"] + rec["freshness_s"] and all(rec[k] == current[k] for k in keys)


def relevant_edit(path, inputs, ignore):
    import fnmatch
    for pat in ignore:
        if fnmatch.fnmatchcase(path, pat):
            return False
    return path in inputs if inputs is not None else True


def check_after_failure(rec):
    v = {}
    required = ("type", "repo_key", "kind", "failure_run_id", "failed_commit", "issue", "root_cause", "class", "status")
    for key in required:
        if key not in rec:
            add_to(v, "C05-R20", "missing %s" % key)
    if rec.get("type") != "after_failure":
        add_to(v, "C05-R20", "type")
    if not is_int(rec.get("failure_run_id")):
        add_to(v, "C05-R20", "failure_run_id")
    if not isinstance(rec.get("issue"), str) or not ISSUE_RE.match(rec["issue"]):
        add_to(v, "C05-R20", "issue reference")
    cause = rec.get("root_cause")
    if not isinstance(cause, str) or not 1 <= len(cause) <= 2000:
        add_to(v, "C05-R20", "root_cause length")
    if rec.get("status") not in ("open", "accepted", "rejected"):
        add_to(v, "C05-R20", "status")
    cls = rec.get("class")
    if cls == "static":
        if not rec.get("static_check_id"):
            add_to(v, "C05-R20", "static without static_check_id")
    elif cls == "no-static-check":
        if rec.get("no_static_class") not in ("JOB_GAP", "STOP", "CACHE_MISS"):
            add_to(v, "C05-R20", "no_static_class")
        if not is_str_list(rec.get("receipts")) or not rec.get("receipts"):
            add_to(v, "C05-R20", "receipts")
        fix = rec.get("fix_commit")
        if not isinstance(fix, str) or not FIX_RE.match(fix) or fix == rec.get("failed_commit"):
            add_to(v, "C05-R20", "fix_commit")
    else:
        add_to(v, "C05-R20", "class %r" % (cls,))
    return v


def run_record_row(rec):
    row = {
        "type": rec["type"], "repo_key": rec["repo_key"], "kind": rec["kind"], "run_id": rec.get("failure_run_id"),
        "commit_sha": rec.get("failed_commit"), "issue": rec.get("issue"), "root_cause": rec.get("root_cause"),
        "class": rec.get("class"), "static_check_id": rec.get("static_check_id"),
        "no_static_class": rec.get("no_static_class"), "fix_commit": rec.get("fix_commit"),
        "status": rec.get("status"), "created_at": 1764844800,
    }
    if rec.get("receipts") is not None:
        row["receipts_json"] = canon(rec["receipts"])
    return row


def flatten(obj, prefix=""):
    out = {}
    for key, value in obj.items():
        dotted = prefix + key
        if isinstance(value, dict) and dotted not in LEAF_OBJECTS and value:
            out.update(flatten(value, dotted + "."))
        else:
            out[dotted] = value
    return out


def type_ok(tag, value):
    if tag == "bool":
        return isinstance(value, bool)
    if tag == "int":
        return is_int(value)
    if tag == "num":
        return is_num(value)
    if tag == "str":
        return isinstance(value, str)
    if tag == "str?":
        return value is None or isinstance(value, str)
    if tag == "list":
        return isinstance(value, list)
    if tag == "liststr":
        return is_str_list(value)
    if tag == "liststr?":
        return value is None or is_str_list(value)
    if tag == "obj?":
        return value is None or isinstance(value, dict)
    if tag.startswith("enum:"):
        return value in tag[5:].split("|")
    return False


def check_config(cfg):
    v = {}
    flat = flatten(cfg)
    for key, value in flat.items():
        if "rerun" in key.lower():
            add_to(v, "C08-R03", "rerun waiver key %s" % key)
        elif key in REMOVED_KEYS or any(key.startswith(r + ".") for r in REMOVED_KEYS):
            add_to(v, "C08-R03", "removed key %s" % key)
        elif key not in SCHEMA_KEYS:
            if value == {} and any(k.startswith(key + ".") for k in SCHEMA_KEYS):
                continue
            add_to(v, "C08-R02", "unknown key %s" % key)
        elif not type_ok(SCHEMA_KEYS[key][0], value):
            add_to(v, "C08-R02", "%s has the wrong type or value" % key)
    if "rerun" in json.dumps(cfg).lower():
        add_to(v, "C08-R03", "rerun appears in the config")
    get = lambda k: flat.get(k, SCHEMA_KEYS[k][1])
    if get("ladder.mode") == "managed":
        if get("ladder.R0.source") != "verdict" or not get("ladder.R0.verdict_file"):
            add_to(v, "C08-R04", "managed needs R0 verdict with a verdict_file")
        if get("ladder.R2.source") != "receipt" or get("ladder.R3.source") != "receipt":
            add_to(v, "C08-R04", "managed needs receipt sources for R2 and R3")
        if get("verify.autodetect") is not False:
            add_to(v, "C08-R04", "managed has autodetect off")
    cmd = get("receipt.verify_cmd")
    if cmd is not None:
        used = set(re.findall(r"\{[a-z_]+\}", " ".join(cmd)))
        if not used <= set(RECEIPT_PLACEHOLDERS):
            add_to(v, "C08-R05", "unknown placeholders %s" % sorted(used - set(RECEIPT_PLACEHOLDERS)))
        if cmd and cmd[0] != "rustright":
            add_to(v, "C08-R05", "verify_cmd does not run rustright")
    if get("run_halt.scope") != "repo_kind":
        add_to(v, "C08-R07", "run_halt.scope")
    if get("run_halt.enforced_by") not in ("legion", "check-app"):
        add_to(v, "C08-R08", "run_halt.enforced_by")
    if get("signer.mode") not in ("unsigned", "signed"):
        add_to(v, "C08-R09", "signer.mode")
    pins = get("receipt.pins")
    if isinstance(pins, dict):
        if set(pins) != set(("public_key", "key_id", "host", "broker_digest")) or not all(isinstance(x, str) and x for x in pins.values()):
            add_to(v, "C08-R05", "pins keys")
        elif not is_hex(pins["public_key"]) or not is_hex(pins["broker_digest"]) or pins["key_id"] != hashlib.sha256(bytes.fromhex(pins["public_key"])).hexdigest():
            add_to(v, "C05-R12", "key_id is not the sha256 of the public key")
    return v


def default_cfg():
    cfg = {}
    for key, tag, default in SCHEMA:
        node = cfg
        parts = key.split(".")
        for part in parts[:-1]:
            node = node.setdefault(part, {})
        node[parts[-1]] = copy.deepcopy(default)
    return cfg


def new_db(ddl):
    con = sqlite3.connect(":memory:", isolation_level=None)
    con.execute("PRAGMA foreign_keys=ON")
    con.executescript(ddl)
    return con


def raises(con, sql, args=()):
    con.execute("SAVEPOINT t")
    try:
        con.execute(sql, args)
    except sqlite3.Error as exc:
        con.execute("ROLLBACK TO t")
        con.execute("RELEASE t")
        return str(exc)
    con.execute("ROLLBACK TO t")
    con.execute("RELEASE t")
    return None


def insert_dict(con, table, row):
    cols = ",".join('"%s"' % c for c in row)
    marks = ",".join("?" for _ in row)
    con.execute('INSERT INTO %s (%s) VALUES (%s)' % (table, cols, marks), list(row.values()))


def raises_row(con, table, row):
    cols = ",".join('"%s"' % c for c in row)
    marks = ",".join("?" for _ in row)
    return raises(con, "INSERT INTO %s (%s) VALUES (%s)" % (table, cols, marks), list(row.values()))


def c05_transitions():
    text = md_section(contract_text("C05"), "Shape: lifecycle")
    pairs = set()
    for cells in md_table(text, "From | To"):
        froms = re.findall(r"`([^`]+)`", cells[0])
        to = re.findall(r"`([^`]+)`", cells[1])
        if cells[0].strip() == "none":
            froms = [None]
        for f in froms:
            pairs.add((f, to[0]))
    return pairs


def life_path(pairs, target):
    queue = [(None, [])]
    seen = set([None])
    while queue:
        state, path = queue.pop(0)
        if state == target:
            return path
        for a, b in sorted(pairs, key=lambda p: (p[0] or "", p[1])):
            if a == state and b not in seen:
                seen.add(b)
                queue.append((b, path + [(a, b)]))
    return None


def life_insert_sql():
    return "INSERT INTO lifecycle (task_id, from_state, to_state, blocker, writer, ts) VALUES ('t1', ?, ?, ?, 'lg-verify', 1764844800)"


def seed_task(con, task_id="t1", active=1):
    con.execute(
        "INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES (?, 'demo', ?, ?, 1764844800)",
        (task_id, active, sha("[]")),
    )


def reach(con, pairs, state):
    for a, b in life_path(pairs, state) or []:
        con.execute(life_insert_sql(), (a, b, "waiting on a key" if b == "blocked" else None))


def lane_rows_ok(rows):
    problems = []
    lanes = ["L%02d" % i for i in range(15)] + ["INT"]
    paths, dests = {}, {}
    survivors = set(r["path"] for r in rows if r["action"] in ("keep", "edit"))
    for r in rows:
        if r["lane"] not in lanes:
            problems.append("unknown lane %s" % r["lane"])
        pair = (r["status"], r["action"])
        ok = (
            (r["status"] == "existing" and r["action"] in ("keep", "edit", "move", "delete"))
            or pair == ("new", "create")
            or pair == ("generated", "generate")
        )
        if not ok:
            problems.append("invalid pair %s/%s for %s" % (pair[0], pair[1], r["path"]))
        if r["action"] == "move" and not r["dest"]:
            problems.append("move without dest: %s" % r["path"])
        if r["action"] != "move" and r["dest"]:
            problems.append("dest on a non-move row: %s" % r["path"])
        for field in ("path", "dest"):
            if "<" in r[field] or "*" in r[field]:
                problems.append("placeholder in %s" % r[field])
        if r["path"] in paths:
            problems.append("duplicate path %s" % r["path"])
        paths[r["path"]] = True
        if r["dest"]:
            key = r["dest"].lower()
            if key in dests:
                problems.append("destination used twice: %s" % r["dest"])
            dests[key] = True
            if r["dest"] in survivors:
                problems.append("move target is a surviving file: %s" % r["dest"])
        if r["action"] == "create" and r["path"] in survivors:
            problems.append("create target is a surviving file: %s" % r["path"])
        if r["action"] == "generate" and r["lane"] != "INT":
            problems.append("generate row outside INT: %s" % r["path"])
    return problems


def part_a_examples():
    c08 = contract_text("C08")
    names = set()
    for line in md_section(c08, "Shape: keys").split("\n"):
        if line.startswith("| `"):
            for tok in re.findall(r"`([^`]+)`", line.split("|")[1]):
                if re.match(r"^[a-z_]+(\.[A-Za-z0-9_]+)+$", tok):
                    names.add(tok)
    R.check(
        "C08-R02", "the key table of this runner is exactly the key tables of C08", names == set(SCHEMA_KEYS),
        "only in C08 %s; only here %s" % (sorted(names - set(SCHEMA_KEYS))[:4], sorted(set(SCHEMA_KEYS) - names)[:4]),
    )
    example = json.loads(md_fences(md_section(c08, "Shape: managed-repository example"), "json")[0])
    fixture = fx_json("config/managed-repo.json")
    fe, ff = flatten(example), flatten(fixture)
    R.check("C08-R04", "the managed fixture has the keys of the C08 managed example", set(fe) == set(ff), "differ: %s" % sorted(set(fe) ^ set(ff))[:4])
    same = [k for k in fe if k in ff and "<" not in json.dumps(fe[k]) and fe[k] != ff[k]]
    R.check("C08-R04", "the managed fixture keeps every non-placeholder value of the example", not same, ", ".join(same[:4]))
    c05 = contract_text("C05")
    ev = json.loads(md_fences(md_section(c05, "Shape: evidence record"), "json")[0])
    valid = fx_json("evidence/valid.json")
    R.check("C05-R08", "evidence fixtures have the keys of the C05 example", set(ev) == set(valid) and set(ev["rungs"]["R0"]) == set(valid["rungs"]["R0"]), "differ %s" % sorted(set(ev) ^ set(valid)))
    for key in ("criteria_digest", "policy_digest", "env_digest"):
        ev[key] = sha(key)
    errs = check_evidence(ev)
    R.check("C05-R08", "the C05 example record is valid under the record rules", errs == {}, str(errs))
    af = json.loads(md_fences(md_section(c05, "Shape: after-failure, plan-failure and intent records"), "json")[0])
    fxa = fx_json("runs/after-failure-record.json")
    R.check("C05-R20", "the after-failure fixture has the keys of the C05 example", set(af) == set(fxa), "differ %s" % sorted(set(af) ^ set(fxa)))
    R.check("C05-R20", "the C05 after-failure example is valid under the record rules", check_after_failure(af) == {}, str(check_after_failure(af)))
    c04 = contract_text("C04")
    event = json.loads(md_fences(md_section(c04, "Shape: normalized event"), "json")[0])
    fxe = fx_json("events/normalized-pre-tool.json")
    R.check("C04-R01", "the pre_tool fixture has the keys of the C04 event example", set(event) == set(fxe) and set(event["tool"]) == set(fxe["tool"]), "differ %s" % sorted(set(event) ^ set(fxe)))
    R.check("C04-R01", "the C04 event example is valid under the event rules", check_event(event) == {}, str(check_event(event)))
    decision = json.loads(md_fences(md_section(c04, "Shape: decision"), "json")[0])
    R.check("C04-R03", "the C04 decision example is valid", check_decision(decision, True) == [], str(check_decision(decision, True)))
    stop = md_fences(md_section(c04, "Shape: stop arbiter"), "json")
    R.check("C04-R16", "the C04 stop module example is valid", check_stop_result(json.loads(stop[0])) == [], "")
    R.check("C04-R03", "the C04 arbiter reopen example is valid", check_decision(json.loads(stop[1]), True) == [], str(check_decision(json.loads(stop[1]), True)))


def part_a_ledger(lane):
    try:
        rows = LEDGER_TOOL.load()
    except Exception as exc:
        R.fail("C01-R02", "ledger loads", str(exc))
        return None
    with open(LEDGER, encoding="utf-8") as f:
        header = f.readline().rstrip("\r\n")
    R.check("C01-R02", "ledger header is exact", header == LEDGER_HEADER, header)
    problems = lane_rows_ok(rows)
    R.check("C01-R02", "%d ledger rows are consistent" % len(rows), not problems, "; ".join(problems[:3]))
    R.check(
        "C01-R13", "generate rows belong to INT",
        all(r["lane"] == "INT" for r in rows if r["action"] == "generate"),
    )
    hook_rows = [r for r in rows if r["path"].startswith(LEDGER_TOOL.LAST) and r["action"] == "delete"]
    R.check("C01-R09", "legion-hook delete rows are L09's", bool(hook_rows) and all(r["lane"] == "L09" for r in hook_rows))
    l00 = [r for r in rows if r["lane"] == "L00" and r["action"] == "create"]
    missing = [r["path"] for r in l00 if not os.path.exists(os.path.join(REPO, *r["path"].split("/")))]
    R.check("C01-R03", "every L00 row exists in the tree", not missing, ", ".join(missing[:3]))
    on_disk = set()
    for dirpath, dirs, files in os.walk(FIX):
        for name in files:
            on_disk.add(os.path.relpath(os.path.join(dirpath, name), REPO).replace(os.sep, "/"))
    wanted = set(r["path"] for r in l00 if r["path"].startswith("contracts/fixtures/"))
    R.check(
        "C01-R03", "fixture files are exactly the L00 fixture rows", on_disk == wanted,
        "extra %s missing %s" % (sorted(on_disk - wanted)[:2], sorted(wanted - on_disk)[:2]),
    )
    own = [r for r in rows if r["lane"] == "L01" and r["action"] == "create"]
    foreign = [r for r in rows if r["lane"] != "L01" and r["action"] == "create"]
    if own and foreign:
        fine = LEDGER_TOOL.check_lane(rows, "L01", [("A", own[0]["path"])])
        refused = LEDGER_TOOL.check_lane(rows, "L01", [("A", foreign[0]["path"]), ("D", own[0]["path"])])
        R.check("C01-R03", "a lane may add its own path", fine == [], "; ".join(fine))
        R.check("C01-R03", "a lane may not add another lane's path or delete a created one", len(refused) == 2, "; ".join(refused))
    hook = LEDGER_TOOL.HOOK
    order = [hook.find(s) for s in ('"py -3"', "python python3")]
    R.check(
        "C01-R06", "pre-commit hook requires LEGION_LANE and runs the lane check",
        "LEGION_LANE" in hook and '--staged --lane "$LEGION_LANE"' in hook,
    )
    R.check("C10-R08", "pre-commit hook tries py -3, python, python3 in order", order[0] >= 0 and order[1] > order[0])
    tree_paths = set()
    for r in rows:
        if r["action"] in ("keep", "edit", "create", "generate"):
            tree_paths.add(r["path"])
        elif r["action"] == "move":
            tree_paths.add(r["dest"])
    with_hook = tree_paths | set(r["path"] for r in hook_rows)
    original = LEDGER_TOOL.git
    try:
        LEDGER_TOOL.git = lambda *a: "\0".join(sorted(with_hook)) + "\0"
        strict = LEDGER_TOOL.check_final(rows, "x", False)
        deferred = LEDGER_TOOL.check_final(rows, "x", True)
        LEDGER_TOOL.git = lambda *a: "\0".join(sorted(tree_paths - set([sorted(tree_paths)[0]]))) + "\0"
        lacking = LEDGER_TOOL.check_final(rows, "x", True)
    finally:
        LEDGER_TOOL.git = original
    hook_errors = [e for e in strict if any(e.endswith(r["path"]) for r in hook_rows)]
    R.check(
        "C01-R09", "final check refuses the hook files unless deferred",
        len(strict) == len(hook_errors) and len([e for e in strict if e.startswith("still present (delete)")]) == len(hook_rows) and deferred == [],
        "%d strict, %d deferred errors" % (len(strict), len(deferred)),
    )
    R.check("C01-R08", "final check reports a missing path", any(e.startswith("missing") for e in lacking))
    if lane:
        lanes = set(r["lane"] for r in rows)
        R.check("C01-R03", "lane %s has ledger rows" % lane, lane in lanes)
    return rows


def part_a_skills():
    valid = load("C02-R02", "skills/valid-skill.md", "text")
    invalid = load("C02-R02", "skills/invalid-skill.md", "text")
    rules = ["C02-R%02d" % i for i in range(1, 10)] + ["C02-R12", "C02-R14"]
    if valid is not None:
        report_validation("skills/valid-skill.md", check_skill(valid, "example-skill"), rules, None)
        m = re.search(r"^description: (.*)$", valid, re.M)
        R.check("C02-R05", "valid skill is an always skill over 140 and within 200", 140 < len(m.group(1)) <= 200)
        for label, old, new, rule in (
            ("renamed folder", "name: example-skill", "name: other-skill", "C02-R01"),
            ("unknown top-level key", "name: example-skill", "kind: x\nname: example-skill", "C02-R03"),
            ("alias without alias_of", "tier: always", "tier: alias", "C02-R07"),
            ("paths tier without paths", "tier: always", "tier: paths", "C02-R08"),
            ("user-only without disable", "tier: always", "tier: user-only", "C02-R09"),
            ("missing tier", "    tier: always\n", "", "C02-R02"),
            ("missing version", "    version: 1.0.1\n", "", "C02-R12"),
            ("version of two parts", "version: 1.0.1", "version: 1.0", "C02-R12"),
            ("effects not lowercase hyphenated", "effects: [source-read]", "effects: [Source_Read]", "C02-R12"),
            ("phone capable with a host requirement", "phone_capable: false", "phone_capable: true", "C02-R14"),
        ):
            R.check(rule, "mutation %s is refused" % label, rule in check_skill(valid.replace(old, new, 1), "example-skill"))
        R.check("C02-R13", "an agent command that carries a library key is refused", "C02-R13" in check_skill(valid, "example-skill", "command"))
    if invalid is not None:
        expected = ["C02-R01", "C02-R03", "C02-R04", "C02-R05", "C02-R06", "C02-R08", "C02-R12"]
        report_validation("skills/invalid-skill.md", check_skill(invalid, "bad-skill"), rules, expected)
    stubs = [b for b in md_fences(contract_text("C02"), "yaml") if "name: debugger" in b]
    if stubs:
        R.check("C02-R07", "the C02 alias stub example is valid", check_skill(stubs[0], "debugger", "command") == {}, str(check_skill(stubs[0], "debugger", "command")))
        with_key = stubs[0].replace("    alias_of: debug\n", "    alias_of: debug\n    version: 1.0.1\n", 1)
        R.check("C02-R13", "an alias stub that carries a library key is refused", "C02-R13" in check_skill(with_key, "debugger", "command"))
    R.check(
        "C02-R06", "skill body limit is 6144 bytes in check_budgets",
        BUDGETS.LIMITS["skill_body"] == 6144,
    )


def part_a_library():
    manifest = load("C02-R10", "skills/library-manifest.json", "json")
    valid = load("C02-R10", "skills/valid-skill.md", "text")
    if manifest is None:
        return
    errs = check_library_manifest(manifest)
    R.check("C02-R10", "the library manifest fixture is valid", errs == {}, str(errs))
    entry = manifest["skills"][0]
    if valid is not None:
        data = valid.encode("utf-8")
        R.check(
            "C02-R10", "the fixture entry lists the skill file with its hash and size",
            entry["files"] == [{"path": "SKILL.md", "sha256": sha_bytes(data), "size": len(data)}],
        )
        R.check(
            "C02-R10", "the fixture entry is the entry derived from the skill file",
            entry == library_entry(valid, "example-skill", entry["files"]),
        )
    blocks = md_fences(md_section(contract_text("C02"), "Shape: library manifest"), "json")
    if blocks:
        example = json.loads(blocks[0])
        R.check(
            "C02-R10", "the C02 manifest example has the keys of the fixture",
            set(example) == set(manifest) and set(example["package"]) == set(manifest["package"])
            and set(example["compat"]) == set(manifest["compat"]) and set(example["skills"][0]) == set(entry),
            "differ",
        )
    else:
        R.fail("C02-R10", "the C02 manifest example is found")
    def mutate(fn):
        copy_m = copy.deepcopy(manifest)
        fn(copy_m)
        return check_library_manifest(copy_m)
    def bad_digest(m):
        m["skills"][0]["digest"] = sha("other")
    def executable(m):
        files = m["skills"][0]["files"] + [{"path": "scripts/run.py", "sha256": sha("x"), "size": 1}]
        m["skills"][0]["files"] = files
        m["skills"][0]["digest"] = manifest_digest(files)
    def asset_script(m):
        files = m["skills"][0]["files"] + [{"path": "assets/run.py", "sha256": sha("x"), "size": 1}]
        m["skills"][0]["files"] = files
        m["skills"][0]["digest"] = manifest_digest(files)
    def phone(m):
        m["skills"][0]["phone_capable"] = True
    def duplicate(m):
        m["skills"].append(copy.deepcopy(m["skills"][0]))
    def bad_path(m):
        m["skills"][0]["path"] = "library/design/example-skill"
    def extra_key(m):
        m["skills"][0]["provenance"] = "imported"
    for label, fn, rule in (
        ("a digest off the formula", bad_digest, "C02-R10"),
        ("an executable outside assets", executable, "C02-R15"),
        ("a phone-capable skill with a host requirement", phone, "C02-R14"),
        ("a duplicate skill id", duplicate, "C02-R01"),
        ("a path off the domain folder", bad_path, "C02-R10"),
        ("an unknown entry key", extra_key, "C02-R10"),
    ):
        R.check(rule, "mutation %s is refused" % label, rule in mutate(fn))
    R.check("C02-R15", "a script under assets is allowed", "C02-R15" not in mutate(asset_script))
    R.check(
        "C02-R10", "the manifest digest follows the formula: sorted by path, NUL, hash, line feed",
        manifest_digest([{"path": "b", "sha256": "2"}, {"path": "a", "sha256": "1"}]) == sha("a\x001\nb\x002\n"),
    )


def part_a_roles():
    card = load("C03-R02", "roles/valid-card.md", "text")
    rules = ["C03-R%02d" % i for i in range(1, 9)]
    if card is not None:
        report_validation("roles/valid-card.md", check_card(card, "alchemist"), rules, None)
        for label, old, new, rule in (
            ("vendor model", "model: mechanical-cheap", "model: sonnet", "C03-R03"),
            ("missing key", "isolation: fresh-context\n", "", "C03-R02"),
            ("wrong name", "name: alchemist", "name: mage", "C03-R01"),
            ("escalation two rounds", "max_rounds: 1", "max_rounds: 2", "C03-R06"),
            ("modes on a non-oracle", "modes: []", "modes: [light]", "C03-R08"),
            ("section order", "## Authority", "## Method", "C03-R04"),
            ("long body", "## Triggers", "## Triggers\n" + ("padding line for the size limit\n" * 50), "C03-R04"),
            ("four sentences", "Reports what changed and nothing more.", "Reports. One. Two. Three.", "C03-R05"),
        ):
            changed = card.replace(old, new, 1)
            R.check(rule, "mutation %s is refused" % label, rule in check_card(changed, "alchemist"))
        bullets = card.replace("- Re-read each change after making it.", "\n".join("- extra bullet %d" % i for i in range(6)), 1)
        R.check("C03-R05", "mutation nine method bullets is refused", "C03-R05" in check_card(bullets, "alchemist"))
    R.check("C03-R04", "role card body limit is 1536 bytes in check_budgets", BUDGETS.LIMITS["role_card_body"] == 1536)
    R.check("C03-R13", "SOUL.md limit is 1024 bytes in check_budgets", BUDGETS.LIMITS["soul"] == 1024)
    agent_t = load("C03-R02", "roles/valid-agent.yaml", "text")
    soul = load("C03-R13", "roles/valid-soul.md", "text")
    doctrine = load("C03-R14", "roles/valid-doctrine.md", "text")
    ext_t = load("C03-R12", "roles/extension-valid.yaml", "text")
    cat = load("C03-R16", "roles/catalog-manifest.json", "json")
    lib = load("C02-R10", "skills/library-manifest.json", "json")
    known = dict((s["id"], s["version"]) for s in (lib or {}).get("skills", []))
    known["build"] = "1.0.1"
    known["meeting-notes"] = "1.0.1"
    if agent_t is None or soul is None or doctrine is None:
        return
    fm = parse_yaml(agent_t)
    arules = ["C03-R01", "C03-R02", "C03-R03", "C03-R06", "C03-R08", "C03-R09", "C03-R11", "C03-R12"]
    found = check_agent(fm, "alchemist")
    for rule, errs in check_skill_refs(fm, known).items():
        found.setdefault(rule, []).extend(errs)
    report_validation("roles/valid-agent.yaml", found, arules, None)
    for label, old, new, rule in (
        ("schema 2", "schema: 3", "schema: 2", "C03-R02"),
        ("wrong id", "id: legion:alchemist", "id: legion:mage", "C03-R01"),
        ("vendor tier", "tier: mechanical-cheap", "tier: sonnet", "C03-R03"),
        ("reasoning out of range", "reasoning: 1", "reasoning: 9", "C03-R02"),
        ("a tool class outside the list", "tools: [read, search, edit]", "tools: [read, Bash]", "C03-R02"),
        ("escalation two rounds", "max_rounds: 1", "max_rounds: 2", "C03-R06"),
        ("modes on a non-oracle", "modes: []", "modes: [light]", "C03-R08"),
        ("kind workflow on an agent", "kind: agent", "kind: workflow", "C03-R09"),
        ("not extendable", "extendable: true", "extendable: false", "C03-R12"),
        ("fewer locked items", "locked: [doctrine, verification, required_skills, ceiling]", "locked: [doctrine]", "C03-R12"),
        ("unknown top-level key", "schema: 3", "schema: 3\nrole_color: red", "C03-R02"),
    ):
        changed = parse_yaml(agent_t.replace(old, new, 1))
        R.check(rule, "mutation %s is refused" % label, rule in check_agent(changed, "alchemist"))
    for label, old, new in (
        ("a when clause outside the grammar", 'when: "domain=engineering"', 'when: "mood=happy"'),
        ("a skill outside the library", "  build:", "  unknown-skill:"),
        ("a version above the library", "version: 1.0.1", "version: 9.0.0"),
    ):
        changed = parse_yaml(agent_t.replace(old, new, 1))
        R.check("C03-R11", "mutation %s is refused" % label, "C03-R11" in check_skill_refs(changed, known))
    both = copy.deepcopy(fm)
    both["required_skills"] = {"build": "1.0.1"}
    R.check("C03-R11", "mutation a skill both required and conditional is refused", "C03-R11" in check_skill_refs(both, known))
    R.check("C03-R11", "a when clause with an and is accepted", when_ok("domain=engineering and risk>=L2"))
    R.check("C03-R11", "a when clause with a bad level is refused", not when_ok("risk>=L9"))
    R.check("C03-R13", "valid-soul.md is valid", check_soul(soul) == {}, str(check_soul(soul)))
    R.check("C03-R13", "a SOUL.md with a further section is refused", "C03-R13" in check_soul(soul + "\n## Extra\nx\n"))
    R.check("C03-R13", "a SOUL.md over 1024 bytes is refused", "C03-R13" in check_soul(soul + ("padding line for the limit\n" * 40)))
    R.check(
        "C03-R05", "a SOUL.md identity of four sentences is refused",
        "C03-R05" in check_soul(soul.replace("Reports what changed and nothing more.", "Reports. One. Two.", 1)),
    )
    R.check("C03-R14", "valid-doctrine.md is valid", check_doctrine(doctrine, fm["output_words"]) == {}, str(check_doctrine(doctrine, fm["output_words"])))
    R.check("C03-R14", "a word cap that differs from output_words is refused", "C03-R14" in check_doctrine(doctrine, 150))
    R.check("C03-R14", "a doctrine that does not start with Method is refused", "C03-R14" in check_doctrine(doctrine.replace("## Method", "## Intro", 1), 120))
    R.check(
        "C03-R05", "a doctrine method of eleven bullets is refused",
        "C03-R05" in check_doctrine(doctrine.replace("- Re-read each change after making it.", "\n".join("- extra %d" % i for i in range(6)), 1), 120),
    )
    texts = neutral_texts(fm, soul, doctrine)
    R.check("C03-R10", "the valid role files hold no engineering term", neutral_hits(texts) == [], str(neutral_hits(texts)))
    R.check("C03-R10", "a doctrine that says to run the build is refused", "build" in neutral_hits(neutral_texts(fm, soul, doctrine.replace("Change only what the assignment owns.", "Run the build.", 1))))
    R.check("C03-R10", "a skill id or a when clause is not read as role text", "build" not in neutral_hits(neutral_texts(fm, soul, doctrine)))
    R.check("C03-R03", "no role file names a vendor or a model", not any(VENDOR_RE.search(x) for x in (agent_t, soul, doctrine)))
    if card is not None:
        rendered = render_card(fm, soul, doctrine)
        R.check("C03-R15", "the card fixture is the card rendered from the three files", rendered == card, "differs")
        R.check("C03-R15", "rendering twice gives the same bytes", render_card(fm, soul, doctrine) == rendered)
        R.check("C03-R04", "the rendered card is valid", check_card(rendered, "alchemist") == {}, str(check_card(rendered, "alchemist")))
    blocks = [b for b in md_fences(contract_text("C03"), "yaml") if b.startswith("schema: 3")]
    if blocks:
        example = parse_yaml(blocks[0])
        R.check("C03-R02", "the C03 agent.yaml example is valid", check_agent(example, "alchemist") == {}, str(check_agent(example, "alchemist")))
        R.check("C03-R02", "the C03 agent.yaml example is the agent.yaml fixture", example == fm)
    cards = [b for b in md_fences(contract_text("C03"), "yaml") if b.startswith("name: alchemist")]
    if cards:
        cfm = parse_yaml(cards[0])
        R.check("C03-R02", "the C03 card example is valid", card_frontmatter(cfm, "alchemist") == {}, str(card_frontmatter(cfm, "alchemist")))
    if cat is not None:
        sources = {}
        for entry in cat["entries"]:
            for f in entry["files"]:
                sources[f["path"]] = {
                    "agent": agent_t, "soul": soul, "doctrine": doctrine,
                }[f["role"]].encode("utf-8")
        errs = check_catalog_manifest(cat, sources)
        R.check("C03-R16", "the catalog manifest fixture is valid", errs == {}, str(errs))
        def cmut(fn):
            m = copy.deepcopy(cat)
            fn(m)
            return check_catalog_manifest(m, sources)
        def cdigest(m):
            m["entries"][0]["digest"] = sha("other")
        def chash(m):
            m["entries"][0]["files"][1]["sha256"] = sha("other")
        def corder(m):
            m["entries"][0]["files"].reverse()
        def ckind(m):
            m["entries"][0]["kind"] = "module"
        def cdup(m):
            m["entries"].append(copy.deepcopy(m["entries"][0]))
            m["entries"][1]["id"] = "legion:alchemist-specialist"
            m["entries"][0], m["entries"][1] = m["entries"][1], m["entries"][0]
        def cid(m):
            m["entries"][0]["id"] = "legion:mage"
        for label, fn, rule in (
            ("a digest off the formula", cdigest, "C03-R16"),
            ("a file hash that differs from the file", chash, "C03-R16"),
            ("files out of order", corder, "C03-R16"),
            ("a kind off the table", ckind, "C03-R09"),
            ("entries out of order", cdup, "C03-R16"),
            ("an id outside the ten", cid, "C03-R01"),
        ):
            R.check(rule, "mutation %s is refused" % label, rule in cmut(fn))
        same = copy.deepcopy(cat)
        same["entries"][0]["digest"] = sha("changed")
        R.check("C03-R16", "a changed digest with an unchanged revision is refused", "C03-R16" in check_revisions(cat, same))
        bumped = copy.deepcopy(same)
        bumped["entries"][0]["revision"] = 2
        R.check("C03-R16", "a changed digest with a higher revision is allowed", check_revisions(cat, bumped) == {})
        lowered = copy.deepcopy(bumped)
        lowered["entries"][0]["revision"] = 0
        R.check("C03-R16", "a lowered revision is refused", "C03-R16" in check_revisions(cat, lowered))
        if ext_t is not None:
            base = fm
            ext = parse_yaml(ext_t)
            revs = dict((e["id"], e["revision"]) for e in cat["entries"])
            digest = cat["entries"][0]["digest"]
            errs = check_extension(base, ext, digest, revs)
            for rule, more in check_skill_refs(ext, known).items():
                errs.setdefault(rule, []).extend(more)
            R.check("C03-R12", "the extension fixture is valid", errs == {}, str(errs))
            R.check("C03-R12", "an extension that names the base digest as its doctrine is valid", check_extension(base, dict(ext, doctrine=digest), digest, revs) == {})
            for label, old, new in (
                ("a revision the catalog does not list", "legion:alchemist@1", "legion:alchemist@2"),
                ("a base the catalog does not list", "legion:alchemist@1", "legion:mage@1"),
                ("a replaced doctrine", "doctrine: inherit", "doctrine: abc"),
                ("a widened tool ceiling", "tools: [read, search]", "tools: [read, search, edit, shell]"),
                ("a dropped verification token", "verification: [scope-bound, evidence-before-completion, independent-review]", "verification: [scope-bound]"),
                ("an added mode", "modes: []", "modes: [light]"),
                ("a lowered reasoning requirement", "reasoning: 2", "reasoning: 0"),
                ("a lowered context requirement", "context_tokens: 64000", "context_tokens: 1000"),
                ("a changed kind", "kind: agent", "kind: workflow"),
                ("an unlocked item", "locked: [doctrine, verification, required_skills, ceiling]", "locked: [doctrine]"),
            ):
                changed = parse_yaml(ext_t.replace(old, new, 1))
                R.check("C03-R12", "mutation %s is refused" % label, "C03-R12" in check_extension(base, changed, digest, revs))
            lowered_req = copy.deepcopy(base)
            lowered_req["required_skills"] = {"build": "1.0.1"}
            R.check("C03-R12", "a removed base required skill is refused", "C03-R12" in check_extension(lowered_req, ext, digest, revs))
            R.check("C03-R12", "an extends chain that returns to an agent is refused", extends_cycle({"a": {"extends": "b@1"}, "b": {"extends": "a@1"}}, "a"))
            R.check("C03-R12", "an extends chain that ends is accepted", not extends_cycle({"a": {"extends": "b@1"}, "b": {"extends": None}}, "a"))


def part_a_router():
    rows = load("C07-R11", "router/prompts-sample.jsonl", "jsonl")
    if rows is not None:
        bad = []
        for i, row in enumerate(rows):
            for rule, errs in check_route_row(row).items():
                bad.append("row %d %s %s" % (i + 1, rule, "; ".join(errs)))
        R.check("C07-R11", "the labelled prompt sample is valid", not bad, "; ".join(bad[:3]))
        R.check("C07-R11", "the sample has no skill key", all("skill" not in json.dumps(r) for r in rows))
        R.check("C07-R11", "the sample has every routed role", set(r["role"] for r in rows if r["role"]) == set(ROUTE_ROLES))
        R.check("C07-R11", "the sample has both intents and every risk", set(r["intent"] for r in rows) == set(INTENTS) and set(r["risk"] for r in rows) == set(RISKS))
        R.check("C07-R11", "the sample has a row that needs no role", any(r["role"] is None for r in rows))
        sample = copy.deepcopy(rows[1])
        sample["conditions"]["critical_path"] = True
        R.check("C07-R11", "a critical-path prompt labelled below L2 is refused", "C07-R11" in check_route_row(sample))
        sample = copy.deepcopy(rows[1])
        sample["skill"] = "build"
        R.check("C07-R11", "a labelled row that names a skill is refused", "C07-R11" in check_route_row(sample))
        sample = copy.deepcopy(rows[1])
        sample["conditions"]["mood"] = "happy"
        R.check("C07-R17", "a condition outside the three is refused", "C07-R17" in check_route_row(sample))
    blocks = md_fences(contract_text("C07"), "json")
    if len(blocks) >= 3:
        route = json.loads(blocks[0])
        R.check("C07-R17", "the C07 route example is valid", check_route(route) == {}, str(check_route(route)))
        R.check("C07-R17", "the C07 function example route is valid", check_route(json.loads(blocks[2])) == {}, str(check_route(json.loads(blocks[2]))))
        rj = json.loads(blocks[1])
        R.check("C07-R02", "the C07 rules.json example is valid", check_rules_json(rj) == {}, str(check_rules_json(rj)))
        bad_rules = copy.deepcopy(rj)
        bad_rules["explicit"]["/build"] = "build"
        R.check("C07-R02", "an explicit command that targets a skill is refused", "C07-R02" in check_rules_json(bad_rules))
        old_schema = copy.deepcopy(rj)
        old_schema["schema"] = 1
        R.check("C07-R02", "rules.json schema 1 is refused", "C07-R02" in check_rules_json(old_schema))
        for label, fn in (
            ("a skill key", lambda r: r.update({"skill": "build"})),
            ("a condition key outside the three", lambda r: r["conditions"].update({"mood": "x"})),
            ("a role outside the list", lambda r: r.update({"role": "arcane"})),
            ("an intent outside the two", lambda r: r.update({"intent": "plan"})),
            ("a risk outside L0 to L3", lambda r: r.update({"risk": "L4"})),
            ("a null role that did not abstain", lambda r: r.update({"role": None, "abstained": False})),
        ):
            changed = copy.deepcopy(route)
            fn(changed)
            R.check("C07-R17", "mutation %s is refused" % label, "C07-R17" in check_route(changed))
    else:
        R.fail("C07-R17", "the C07 contract holds three json examples")


def part_a_events():
    raw_pre = load("C04-R01", "events/claude-pre-tool.json", "json")
    raw_stop = load("C04-R01", "events/claude-stop.json", "json")
    raw_codex = load("C04-R01", "events/codex-pre-tool.json", "json")
    pairs = (
        ("normalized-pre-tool.json", "pre_tool", "claude", raw_pre),
        ("normalized-stop.json", "stop", "claude", raw_stop),
    )
    for name in (
        "normalized-pre-tool.json", "normalized-stop.json", "normalized-stop-awaiting-run.json",
        "normalized-prompt.json", "normalized-subagent-start.json", "normalized-post-compact.json", "windows-edit.json",
    ):
        ev = load("C04-R01", "events/" + name, "json")
        if ev is None:
            continue
        errs = check_event(ev)
        R.check("C04-R01", "events/%s has the normalized shape" % name, "C04-R01" not in errs, "; ".join(errs.get("C04-R01", [])[:3]))
        R.check("C04-R02", "events/%s has cwd and proj as slash paths" % name, "C04-R02" not in errs, "; ".join(errs.get("C04-R02", [])))
    for name, event, harness, raw in pairs:
        if raw is None:
            continue
        got = ref_normalize(harness, event, raw)
        want = json.loads(fx_text("events/" + name))
        want.pop("stop_results", None)
        R.check("C04-R01", "events/%s is the normalization of its raw payload, before the dispatcher adds stop_results" % name, got == want, "expected %s" % json.dumps(got)[:160])
    if raw_codex is not None:
        got = ref_normalize("codex", "pre_tool", raw_codex)
        errs = check_event(got)
        ops = [e["op"] for e in got.get("edits", [])]
        R.check("C04-R01", "events/codex-pre-tool.json normalizes to a patch with two edits", got["tool"]["kind"] == "patch" and ops == ["update", "add"] and not errs, str(errs))
    for label, raw in (("claude-pre-tool", raw_pre), ("claude-stop", raw_stop), ("codex-pre-tool", raw_codex)):
        if raw is not None:
            need = ("session_id", "cwd", "hook_event_name") + (("tool_name", "tool_input") if "tool" in label else ())
            R.check("C04-R01", "events/%s carries the harness field names" % label, all(k in raw for k in need))
    ev = load("C04-R01", "events/normalized-pre-tool.json", "json")
    if ev is not None:
        for label, mutate, rule in (
            ("missing v", lambda e: e.pop("v"), "C04-R01"),
            ("unknown harness", lambda e: e.update(harness="gemini"), "C04-R01"),
            ("unknown event", lambda e: e.update(event="pre_tools"), "C04-R01"),
            ("missing stop_reentry", lambda e: e.pop("stop_reentry"), "C04-R01"),
            ("backslash cwd", lambda e: e.update(cwd="C:\\Users\\a\\repo"), "C04-R02"),
            ("proj not an ancestor of cwd", lambda e: e.update(proj="/other"), "C04-R02"),
            ("shell without command", lambda e: e["tool"].update(command=None), "C04-R01"),
        ):
            copy_ = copy.deepcopy(ev)
            mutate(copy_)
            R.check(rule, "mutation %s is refused" % label, rule in check_event(copy_))
    decisions = (
        {"decision": "deny", "reason": "[legion rule] push needs R3 on this tree; lifecycle: awaiting-run (verified@R0, R3 not run).", "context": "", "user_message": "", "replace_output": None, "code": "push_policy"},
        {"decision": "allow", "reason": "", "context": "", "user_message": "", "replace_output": None},
        {"decision": "ask", "reason": "Deletes uncommitted work.", "context": "", "user_message": "", "replace_output": None, "code": "destroys_uncommitted"},
    )
    for d in decisions:
        R.check("C04-R03", "decision %s example is valid" % d["decision"], check_decision(d, True) == [], "; ".join(check_decision(d, True)))
    bad_ask = dict(decisions[2], code="anything_else")
    R.check("C04-R04", "an ask with another code is refused", bool(check_decision(bad_ask, True)))
    R.check("C04-R03", "a deny without a reason is refused", bool(check_decision(dict(decisions[0], reason=""), True)))
    R.check("C04-R16", "stop module result example is valid", check_stop_result({"reopen": True, "reason": "Tests weakened: tests/a_test.py lost 2 assertions.", "kind": "integrity"}) == [])
    text = contract_text("C04")
    honest = re.search(r"The test is this pattern, ported from `stop_verify.HONEST`: `([^`]+)`", text)
    if honest:
        try:
            pat = re.compile(honest.group(1), re.I)
            ok = bool(pat.search("tests are still failing")) and bool(pat.search("not verified")) and not pat.search("Done.")
            R.check("C04-R18", "the honest-failure pattern compiles and separates honest from plain messages", ok)
        except re.error as exc:
            R.fail("C04-R18", "the honest-failure pattern compiles", str(exc))
    else:
        R.fail("C04-R18", "the honest-failure pattern is in the contract", "not found")
    stop_states = set(re.findall(r"`([a-z-]+)`", re.search(r"3\. The lifecycle state is (.+)", text).group(1)))
    c05 = contract_text("C05")
    stop_states_c05 = set(re.findall(r"`([a-z-]+)`", re.search(r"A session may stop in (.+?) without a reopen", c05).group(1)))
    R.check("C04-R18", "C04 and C05 list the same stoppable lifecycle states", stop_states == stop_states_c05 == set(LIFECYCLE_ENDPOINTS), "%s vs %s" % (sorted(stop_states), sorted(stop_states_c05)))
    for label, message, ok in (
        ("the contract's verification reopen text", "Verification: tree 9f2c1a is not verified (lifecycle: implemented). Report each check as pass, fail, blocked or not-run.", True),
        ("a state report", "Lifecycle: awaiting-run; verified@R0, R3 not run.", True),
        ("lg-verify --status", "Check lg-verify --status for the lifecycle.", True),
        ("run the gate", "Run the full gate before you stop.", False),
        ("cargo test", "Please run cargo test again.", False),
        ("a ladder command", "Run rightkit-host-gate --to check now.", False),
    ):
        R.check("C04-R19", "stop text scan on %s" % label, (FORBIDDEN_STOP_TEXT.search(message) is None) == ok)
    k1 = ref_dedupe_key("gate:compile", sha("inputs"), sha("env"))
    R.check("C04-R30", "dedupe key is 32 hex of sha256(kind NUL inputs NUL env)", is_hex(k1, 32) and k1 == sha("gate:compile\0" + sha("inputs") + "\0" + sha("env"))[:32])
    R.check("C04-R30", "dedupe key moves with the inputs and with the toolchain", k1 != ref_dedupe_key("gate:compile", sha("other"), sha("env")) and k1 != ref_dedupe_key("gate:compile", sha("inputs"), sha("env2")))


def part_a_paths():
    edit = load("C04-R14", "events/windows-edit.json", "json")
    for plat in ("posix", "win32"):
        for raw, proj, want, plats in PATH_TABLE:
            if plat not in plats:
                continue
            p = "linux" if plat == "posix" else "win32"
            try:
                got = ref_norm_path(raw, proj, p)
            except ValueError:
                got = None
            R.check("C04-R14", "path table %s on %s" % (raw, plat), got == want, "got %r" % (got,))
    if edit is None:
        return
    raw_path = edit["tool"]["input"]["file_path"]
    proj = edit["proj"]
    naive = slash(raw_path)
    R.check("C04-R14", "windows-edit: a prefix test on the raw path misses the policy file", not naive.startswith(proj + "/.legion/"))
    for plat in ("linux", "win32"):
        rels = [ref_norm_path(raw_path, proj, plat)] + [ref_norm_path(e["abs"], proj, plat) for e in edit["edits"]] + [ref_norm_path(e["path"], proj, plat) for e in edit["edits"]]
        R.check("C04-R14", "windows-edit: every path form normalizes to a protected path on %s" % plat, all(r == ".legion/config.json" and ref_is_protected(r) for r in rels), str(rels))
    R.check("C04-R14", "windows-edit: a path outside the repository raises ValueError", ref_norm_path_raises("/etc/passwd", "C:/Users/a/repo"))
    R.check("C04-R14", "step 6 compares case-insensitively on darwin and win32 and keeps the original case", ref_norm_path("/R/Src/X", "/r", "darwin") == "Src/X" and ref_norm_path_raises("/R/x", "/r") and ref_norm_path("C:/USERS/a/Repo/Y", "c:/users/a/repo", "win32") == "Y")
    R.check("C04-R14", "step 2: a UNC path stays a UNC path and its server and share are compared case-folded", ref_norm_path("//SRV/SHARE/repo/x", "//srv/share/repo", "win32") == "x" and ref_norm_path_raises("//srv/share2/repo/x", "//srv/share/repo", "win32"))
    with tempfile.TemporaryDirectory() as tmp:
        root = os.path.realpath(tmp)
        proj = root + "/repo"
        outside = root + "/outside"
        os.makedirs(proj + "/src")
        os.makedirs(outside)
        with open(outside + "/x", "w") as f:
            f.write("x")
        os.makedirs(proj + "/real")
        try:
            os.symlink(outside, proj + "/src/link")
            os.symlink(proj + "/real", proj + "/src/inner")
            linked = True
        except (OSError, NotImplementedError, AttributeError):
            linked = False
        if linked:
            plain = ref_norm_path("src/link/x", proj, "linux")
            R.check("C04-R54", "norm_path without real is lexical: a symlink out of the repository is not followed", plain == "src/link/x", plain)
            R.check("C04-R54", "norm_path with real=True raises ValueError when the real path leaves the repository", ref_raises_real("src/link/x", proj))
            R.check("C04-R54", "norm_path with real=True accepts a symlink that stays inside and returns the real remainder", ref_norm_path("src/inner", proj, "linux", True) == "real")
            R.check("C04-R54", "norm_path with real=True returns the lexical text for a target that does not exist", ref_norm_path("src/new.txt", proj, "linux", True) == "src/new.txt")
        else:
            R.info("symlinks are not available here; the real=True rows were skipped")
    R.check("C04-R54", "a UNC path is never resolved: real=True returns the step 8 text with no filesystem call", ref_norm_path("//srv/share/repo/y", "//srv/share/repo", "win32", True) == "y")


def ref_raises_real(path, proj):
    try:
        ref_norm_path(path, proj, "linux", True)
    except ValueError:
        return True
    return False


def ref_norm_path_raises(path, proj, plat="linux"):
    try:
        ref_norm_path(path, proj, plat)
    except ValueError:
        return True
    return False


def part_a_orders():
    texts = contract_text("C04")
    section = md_section(texts, "Shape: standing orders")
    starts = [re.findall(r"`([^`]+)`", c[0])[0] for c in md_table(section, "Starts with")]
    contains = [re.findall(r"`([^`]+)`", c[0])[0] for c in md_table(section, "Contains")]
    R.check("C04-R33", "the reference prefixes are the contract's table", tuple(starts) == NOT_TYPED_PREFIXES, str(starts))
    R.check("C04-R33", "the reference marker is the contract's table", tuple(contains) == NOT_TYPED_MARKERS, str(contains))
    orders = load("C04-R34", "orders/orders.jsonl", "jsonl")
    nots = load("C04-R33", "orders/not-orders.jsonl", "jsonl")
    if orders is None or nots is None:
        return
    shape_ok = all(sorted(r) == ["expect", "id", "input"] for r in orders + nots)
    R.check("C04-R33", "orders fixtures are {id, input, expect} lines", shape_ok)
    R.check("C04-R33", "case ids are unique", len(set(r["id"] for r in orders + nots)) == len(orders + nots))
    next_id, live, dropped, texts_by_id = 1, {}, set(), {}
    bad = []
    for r in orders:
        if "prompt" not in r["input"]:
            continue
        got = ref_classify(r["input"]["prompt"])
        exp = r["expect"]
        if got["drop"]:
            if exp.get("drop") != got["drop"] or exp.get("order") is not False:
                bad.append(r["id"])
            for i in got["drop"]:
                if i not in texts_by_id:
                    bad.append(r["id"] + " drops an id that no earlier order has")
                dropped.add(i)
            next_id += 1
        elif got["order"] is not None:
            if exp.get("order") is not True or exp.get("order_text") != got["order"]:
                bad.append(r["id"])
            texts_by_id[next_id] = got["order"]
            next_id += 1
        else:
            bad.append(r["id"] + " is not an order")
        if exp.get("prompt_recorded") is not True:
            bad.append(r["id"] + " prompt_recorded")
    R.check("C04-R33", "every orders.jsonl prompt is a typed standing order or a drop under the contract rules", not bad, "; ".join(bad[:3]))
    delivery = [r for r in orders if "event" in r["input"]]
    live_ids = sorted(i for i in texts_by_id if i not in dropped)
    R.check("C04-R34", "the delivery case names the live and dropped ids the prompts produce", len(delivery) == 1 and delivery[0]["expect"]["live_order_ids"] == live_ids and delivery[0]["expect"]["dropped_order_ids"] == sorted(dropped), "%s %s" % (live_ids, sorted(dropped)))
    total = sum(len(texts_by_id[i].encode("utf-8")) for i in live_ids)
    R.check("C04-R34", "the live orders total %d bytes, over the 4096 byte budget" % total, total > 4096)
    R.check("C04-R34", "an order over 2000 characters is in the fixture and is cut to 2000", any(len(r["input"].get("prompt", "")) > 2000 and len(r["expect"].get("order_text", "")) == 2000 for r in orders))
    R.check("C04-R34", "the delivery warning pattern matches the contract line", re.search(WARNING_RE, "Standing orders are 5980 bytes, over the 4096 byte budget; consolidate them.", re.M) is not None and delivery[0]["expect"]["warning_pattern"] == WARNING_RE)
    bad = []
    for r in nots:
        got = ref_classify(r["input"]["prompt"])
        if got["typed"] != r["expect"]["prompt_recorded"] or got["order"] is not None or got["drop"] or r["expect"]["order"] is not False:
            bad.append(r["id"])
    R.check("C04-R33", "no not-orders prompt is an order under the contract rules", not bad, "; ".join(bad))
    ids = [r["id"] for r in nots]
    for needed in (
        "codex-suggestion-prompt", "scheduled-task-prompt", "pulse-chat-relay", "cross-session-message-with-pulse-relay",
        "another-claude-session-sent-a-message", "task-notification", "file-chunk-relayed-over-pulse", "quoted-the-user-said-block",
    ):
        R.check("C04-R33", "not-orders has the case %s" % needed, needed in ids)
    for needed in ("fenced-block", "clause-starting-with-a-quote-mark", "question-with-opener", "never-mind"):
        R.check("C04-R35", "not-orders has the case %s" % needed, needed in ids)
    quoted = next(r for r in nots if r["id"] == "quoted-the-user-said-block")["input"]["prompt"]
    R.check("C04-R35", "the quoted block holds an opener that only the quote rule hides", any(l.strip().startswith("> from now on") for l in quoted.split("\n")))
    gate = load("C04-R32", "gate/false-positives.jsonl", "jsonl")
    if gate is None:
        return
    R.check("C04-R32", "gate fixtures are {id, input, expect} lines", all(sorted(r) == ["expect", "id", "input"] for r in gate))
    allow = [r for r in gate if r["expect"]["decision"] == "allow"]
    deny = [r for r in gate if r["expect"]["decision"] == "deny"]
    R.check("C04-R32", "the four 3 Dec commands are present and expect allow", set(["shell-builtin-test", "heredoc-quoting-a-clippy-command", "issue-body-naming-cargo-deny", "script-with-test-in-its-name"]) <= set(r["id"] for r in allow))
    expensive = default_cfg()["budget"]["expensive"]
    R.check("C04-R05", "every deny case names a code, except a build admission, which C04 gives no code", all(r["expect"].get("code") or (ref_matching(expensive, r["input"]["command"]) is not None and r["input"].get("module") is None) for r in deny) and len(deny) >= 4)
    quoted = [r for r in allow if r["input"].get("module") is None and re.search(r"cargo (build|test|clippy)", r["input"]["command"])]
    matching = [r for r in deny if r["input"].get("module") is None and ref_matching(expensive, r["input"]["command"]) is not None]
    R.check("C04-R47", "the false-positive cases that name a build command match no command word, and each has a paired case that still does", len(quoted) >= 4 and all(ref_matching(expensive, r["input"]["command"]) is None for r in quoted) and len(matching) >= 3, "%d quoted, %d matching" % (len(quoted), len(matching)))
    R.check("C04-R47", "the 3 Dec cat heredoc and echo cases are present", all(any(r["id"] == i for r in gate) for i in ("heredoc-quoting-a-build-command", "echo-quoting-a-build-command")) and any("bash -c" in r["input"]["command"] and r["expect"]["decision"] == "deny" for r in gate))
    R.check("C04-R32", "every case has a command and a module of bash_gate or run_halt", all(isinstance(r["input"].get("command"), str) and r["input"].get("module") in (None, "bash_gate", "run_halt") for r in gate))
    halt = [r for r in gate if r["input"].get("module") == "run_halt"]
    r0cmd = load("C08-R19", "config/managed-repo.json", "json")["ladder"]["R0"]["cmd"]
    after = set(r["input"]["after_run"] for r in halt)
    failed_kinds = dict((a, (load("C14-R18", a, "json") or {}).get("kind")) for a in after)
    R.check("C04-R27", "every run_halt case names a failed run fixture that exists and is a failure", all(failed_kinds.values()) and all((load("C14-R18", a, "json") or {}).get("status") == "failed" for a in after), str(failed_kinds))
    checks_after = [r for r in halt if r["expect"]["decision"] == "allow"]
    R.check("C04-R27", "a Class A check after a failed run is allowed, writes no runs row, and is no submission", len(checks_after) >= 2 and all(ref_submission(r["input"]["command"], r0cmd) is None and r["expect"].get("runs_added") == 0 for r in checks_after))
    R.check("C04-R27", "one of the allowed checks is the exact ladder.R0.cmd of the managed fixture", any(r["input"]["command"] == r0cmd for r in checks_after))
    halted = [r for r in halt if r["expect"]["decision"] == "deny"]
    R.check("C04-R22", "the paired case: a submission of the failed kind after the failure is denied with code run_halt as an events row", bool(halted) and all(r["expect"].get("code") == "run_halt" and r["expect"].get("event") == "run_halt_deny" and r["expect"].get("runs_added") == 0 and ref_submission(r["input"]["command"], r0cmd) == failed_kinds[r["input"]["after_run"]] for r in halted), str([ref_submission(r["input"]["command"], r0cmd) for r in halted]))
    plain = [r for r in gate if r["id"] == "class-a-check-is-allowed"]
    R.check("C04-R27", "bash_gate has the plain --to check case expecting allow", len(plain) == 1 and ref_submission(plain[0]["input"]["command"], r0cmd) is None)
    heredoc = next(r for r in gate if r["id"] == "heredoc-quoting-a-clippy-command")["input"]["command"]
    R.check("C04-R32", "the heredoc case would match the built-in cargo pattern if the quoted text were not removed", re.search(EXPENSIVE[0], heredoc) is not None)


def part_a_evidence():
    valid = load("C05-R08", "evidence/valid.json", "json")
    self_issued = load("C05-R08", "evidence/self-issued.json", "json")
    asynchronous = load("C05-R08", "evidence/receipt-async.json", "json")
    rules = ["C05-R01", "C05-R08", "C05-R12", "C05-R13"]
    if valid is not None:
        report_validation("evidence/valid.json", check_evidence(valid), rules, None)
    if asynchronous is not None:
        report_validation("evidence/receipt-async.json", check_evidence(asynchronous), rules, None)
    if self_issued is not None:
        v = check_evidence(self_issued)
        R.check("C05-R08", "evidence/self-issued.json has every field", "C05-R08" not in v, "; ".join(v.get("C05-R08", [])))
        R.check("C05-R12", "evidence/self-issued.json is invalid for the issuer rule", "C05-R12" in v)
    if valid is not None and self_issued is not None and asynchronous is not None:
        R.check("C05-R05", "a verified R3 satisfies a push at L2", satisfies(valid, ["R3"], True))
        R.check("C05-R12", "a self-issued R3 never satisfies a push that needs a verified issuer", not satisfies(self_issued, ["R3"], True))
        R.check("C05-R13", "a pending R3 satisfies nothing", not satisfies(asynchronous, ["R3"], False) and satisfies(asynchronous, ["R0"], True))
        R.check("C05-R13", "a missing receipt is pending or not-run, never fail or pass", asynchronous["rungs"]["R3"]["result"] == "pending" and asynchronous["rungs"]["R2"]["result"] == "not-run")
        cur = dict((k, valid[k]) for k in ("revision", "tree", "criteria_digest", "policy_digest", "env_digest"))
        R.check("C05-R09", "evidence is valid inside its window with unchanged digests", evidence_valid(valid, cur, valid["ts"] + 10))
        R.check("C05-R09", "evidence is invalid after the window", not evidence_valid(valid, cur, valid["ts"] + valid["freshness_s"] + 1))
        for key in cur:
            changed = dict(cur, **{key: "0" * len(cur[key])})
            R.check("C05-R09", "evidence is invalid when %s changed" % key, not evidence_valid(valid, changed, valid["ts"] + 10))
        R.check("C05-R03", "valid.json R0 is a gate verdict pass issued by gate", valid["rungs"]["R0"]["source"] == "verdict" and valid["rungs"]["R0"]["issuer"] == "gate")
        R.check("C05-R11", "valid.json R3 has a receipt path and a job id and no time-of-write field", valid["rungs"]["R3"]["receipt_path"] and valid["rungs"]["R3"]["job_id"])
    ignore = VERIFY_IGNORE
    R.check("C05-R10", "an edit to a markdown file or docs does not invalidate", not relevant_edit("README.md", None, ignore) and not relevant_edit("docs/a/b.txt", None, ignore))
    R.check("C05-R10", "an edit to an affected input or to any path with no seam does invalidate", relevant_edit("src/a.py", ["src/a.py"], ignore) and relevant_edit("src/a.py", None, ignore) and not relevant_edit("src/b.py", ["src/a.py"], ignore))
    cases = (
        ("verified, bound, passing", ref_r3(True, True, True, True), ("pass", None, "broker", True)),
        ("verified, bound, failed run", ref_r3(True, True, True, False), ("fail", "run-failed", "broker", True)),
        ("verified, not bound", ref_r3(True, True, False, True), ("not-run", "unbound", "broker", True)),
        ("verify_cmd exits non-zero", ref_r3(True, False), ("not-run", "receipt-unverified", "self", False)),
        ("no receipt, a submitted row", ref_r3(False, submitted=True), ("pending", "no-receipt", "self", False)),
        ("no receipt, no row", ref_r3(False), ("not-run", "no-receipt", "self", False)),
    )
    for label, got, want in cases:
        R.check("C05-R12", "R3 table row: %s" % label, got == want, str(got))
    payload = {"result": {"status": "SUCCEEDED", "exitCode": 0}, "descendants": {"status": "tree-contained"}, "inputBoundary": {"status": "unrequested"}}
    R.check("C05-R12", "a payload is judged ok only when all four fields say so", ref_payload_ok(payload) and not ref_payload_ok(dict(payload, result={"status": "FAILED", "exitCode": 1})) and not ref_payload_ok(dict(payload, descendants={"status": "escaped"})))
    verdict = {"status": "pass", "commit": "abc", "scans": [{"id": "AA18", "status": "pass"}]}
    R.check("C05-R03", "R0 passes only on a passing verdict for HEAD on a clean tree", ref_r0(verdict, "abc", False) == ("pass", None) and ref_r0(verdict, "abd", False)[0] == "fail" and ref_r0(verdict, "abc", True) == ("not-run", "dirty-tree") and ref_r0(dict(verdict, scans=[{"id": "AA18", "status": "fail"}]), "abc", False)[0] == "fail")
    af = load("C05-R20", "runs/after-failure-record.json", "json")
    afn = load("C05-R20", "runs/after-failure-no-static-check.json", "json")
    failed = load("C05-R20", "runs/broker-failed.json", "json")
    for label, rec in (("after-failure-record.json", af), ("after-failure-no-static-check.json", afn)):
        if rec is not None:
            errs = check_after_failure(rec)
            R.check("C05-R20", "runs/%s is a valid after-failure record" % label, "C05-R20" not in errs, "; ".join(errs.get("C05-R20", [])))
    if af is not None:
        for label, mutate in (
            ("no issue", lambda r: r.pop("issue")),
            ("issue that is not a reference", lambda r: r.update(issue="2014")),
            ("static without a scan id", lambda r: r.pop("static_check_id")),
            ("empty root cause", lambda r: r.update(root_cause="")),
        ):
            c = copy.deepcopy(af)
            mutate(c)
            R.check("C05-R20", "after-failure mutation %s is refused" % label, "C05-R20" in check_after_failure(c))
    if afn is not None:
        for label, mutate in (
            ("unknown no-static class", lambda r: r.update(no_static_class="OTHER")),
            ("no receipts", lambda r: r.update(receipts=[])),
            ("fix commit is the failed commit", lambda r: r.update(fix_commit=r["failed_commit"])),
            ("fix commit that is not a sha", lambda r: r.update(fix_commit="the fix")),
            ("fix commit in another repository with no sha", lambda r: r.update(fix_commit="/w/rustright@")),
        ):
            c = copy.deepcopy(afn)
            mutate(c)
            R.check("C05-R20", "no-static-check mutation %s is refused" % label, "C05-R20" in check_after_failure(c))
        for label, fix in (("a sha in this repository", afn["fix_commit"]), ("<repo>@<sha> for another repository", "/Volumes/D/claude/rustright@" + afn["fix_commit"]), ("<repo>@<sha> for a sibling directory", "rustright@" + afn["fix_commit"][:12])):
            c = copy.deepcopy(afn)
            c["fix_commit"] = fix
            R.check("C05-R20", "fix_commit %s is accepted" % label, "C05-R20" not in check_after_failure(c), fix)
    if failed is not None and af is not None and afn is not None:
        same = all(r["repo_key"] == failed["repo_key"] and r["kind"] == failed["kind"] and r["failed_commit"] == failed["commit_sha"] and r["failure_run_id"] == failed["id"] for r in (af, afn))
        R.check("C04-R22", "both after-failure records scope to the failed run in runs/broker-failed.json", same)
        R.check("C04-R22", "the failed run is a failure whatever the error: status failed with a non-zero exit", failed["status"] == "failed" and failed["exit_code"] not in (0, None))
        R.check("C04-R30", "the failed run carries a 32 hex dedupe key", is_hex(failed["dedupe_key"], 32))
    pairs = c05_transitions()
    R.check("C05-R15", "the C05 transition table has %d pairs over the ten states" % len(pairs), bool(pairs) and all(b in STATES for a, b in pairs) and all(a is None or a in STATES for a, b in pairs), str(len(pairs)))


def part_a_policy_digest():
    managed = fx_json("config/managed-repo.json")
    cfg = deep_merge(default_cfg(), managed)
    digest = ref_policy_digest(cfg)
    for name in ("valid", "self-issued", "receipt-async"):
        rec = fx_json("evidence/%s.json" % name)
        R.check("C05-R09", "evidence/%s.json policy_digest is the digest of the managed repository's merged config" % name, rec["policy_digest"] == digest, "%s vs %s" % (rec["policy_digest"], digest))
    other = lambda mutate: ref_policy_digest(mutate(copy.deepcopy(cfg)))
    def with_key(c, path, value):
        node = c
        for part in path[:-1]:
            node = node.setdefault(part, {})
        node[path[-1]] = value
        return c
    R.check("C05-R09", "policy_digest changes with push.qualification, ladder, verify.commands, gate.rules and depth.critical_paths", all(other(lambda c, a=a, b=b: with_key(c, a, b)) != digest for a, b in (
        (("push", "qualification"), "ci"), (("ladder", "mode"), "local"), (("verify", "commands"), [{"name": "x", "cmd": "y", "rung": 2, "compiles": False}]),
        (("gate", "rules"), [{"id": "r"}]), (("depth", "critical_paths"), ["x/**"]),
    )))
    R.check("C05-R09", "policy_digest ignores receipt.pins and every key outside the six inputs", other(lambda c: with_key(c, ("receipt", "pins"), {"a": "b"})) == digest and other(lambda c: with_key(c, ("budget", "dedupe_ttl_h"), 99)) == digest)
    R.check("C05-R09", "policy_digest is sha256 of sorted-key compact JSON with ensure_ascii false and a missing key null", ref_policy_digest({}) == sha('{"depth.critical_paths":null,"gate.rules":null,"ladder":null,"push":null,"receipt":null,"verify.commands":null}') and ref_policy_digest({"ladder": {"é": 1}}) == sha('{"depth.critical_paths":null,"gate.rules":null,"ladder":{"é":1},"push":null,"receipt":null,"verify.commands":null}'))


def part_a_config():
    cfg = load("C08-R02", "config/managed-repo.json", "json")
    rules = ["C08-R02", "C08-R03", "C08-R04", "C08-R05", "C08-R07", "C08-R08", "C08-R09", "C05-R12"]
    if cfg is not None:
        report_validation("config/managed-repo.json", check_config(cfg), rules, None)
        base = copy.deepcopy(cfg)
        mutations = (
            ("local R0 under managed", lambda c: c["ladder"]["R0"].update(source="commands"), "C08-R04"),
            ("managed without verdict_file", lambda c: c["ladder"]["R0"].update(verdict_file=None), "C08-R04"),
            ("receipt source commands", lambda c: c["ladder"]["R3"].update(source="commands"), "C08-R04"),
            ("a rerun waiver key", lambda c: c["budget"].update(LEGION_RERUN=True), "C08-R03"),
            ("a removed key", lambda c: c["verify"].update(receipt={"file": "x"}), "C08-R03"),
            ("unknown placeholder", lambda c: c["receipt"]["verify_cmd"].append("{shell}"), "C08-R05"),
            ("wrong scope", lambda c: c["run_halt"].update(scope="repo"), "C08-R07"),
            ("wrong signer mode", lambda c: c["signer"].update(mode="maybe"), "C08-R09"),
            ("unknown key", lambda c: c["gate"].update(invented=True), "C08-R02"),
            ("wrong type", lambda c: c["push"].update(policy=1), "C08-R02"),
            ("key id that is not the sha256 of the key", lambda c: c["receipt"]["pins"].update(key_id="0" * 64), "C05-R12"),
        )
        for label, mutate, rule in mutations:
            c = copy.deepcopy(base)
            mutate(c)
            R.check(rule, "config mutation %s is refused" % label, rule in check_config(c))
    d = default_cfg()
    R.check("C08-R02", "the defaults table yields a valid config", check_config(d) == {}, str(check_config(d)))
    R.check("C08-R06", "budget.expensive default has the eight built-in patterns", len(d["budget"]["expensive"]) == 8 and all(re.compile(p) for p in d["budget"]["expensive"]))
    R.check("C08-R17", "blueprint is off by default with a 2000 ms deadline", d["blueprint"]["enabled"] is False and d["blueprint"]["timeout_ms"] == 2000)


def part_a_db():
    c14 = contract_text("C14")
    ddls = md_fences(md_section(c14, "Shape: repository DDL"), "sql")
    udls = md_fences(md_section(c14, "Shape: user DDL"), "sql")
    if not ddls or not udls:
        R.fail("C14-R04", "C14 has the repository and user DDL", "fenced sql blocks not found")
        return
    try:
        con = new_db(ddls[0])
        user = new_db(udls[0])
    except sqlite3.Error as exc:
        R.fail("C14-R04", "the C14 DDL loads into sqlite3", str(exc))
        return
    R.ok("C14-R04", "the C14 repository and user DDL load into sqlite3 %s" % sqlite3.sqlite_version)
    tables = set(r[0] for r in con.execute("SELECT name FROM sqlite_master WHERE type='table'"))
    utables = set(r[0] for r in user.execute("SELECT name FROM sqlite_master WHERE type='table'"))
    R.check("C14-R15", "orders and prompts exist only in the user store", not (tables & set(["orders", "orders_seen", "prompts"])) and set(["orders", "orders_seen", "prompts", "hook_errors", "blueprint_events"]) <= utables)
    pairs = c05_transitions()
    seeded = set(con.execute("SELECT from_state, to_state FROM lifecycle_allowed").fetchall())
    R.check("C14-R08", "lifecycle_allowed seeds equal the C05 transition table", seeded == pairs, "only in C14 %s; only in C05 %s" % (sorted(seeded - pairs, key=str)[:3], sorted(pairs - seeded, key=str)[:3]))
    wrong = []
    for frm in [None] + list(STATES):
        db = new_db(ddls[0])
        seed_task(db)
        reach(db, pairs, frm) if frm else None
        for to in STATES:
            err = raises(db, life_insert_sql(), (frm, to, "waiting on a key" if to == "blocked" else None))
            if (err is None) != ((frm, to) in pairs):
                wrong.append("%s->%s" % (frm, to))
        db.close()
    R.check("C05-R15", "the database accepts exactly the C05 pairs over all 110 (from, to) combinations", not wrong, ", ".join(wrong[:5]))
    db = new_db(ddls[0])
    seed_task(db)
    reach(db, pairs, "verified")
    R.check("C14-R08", "a permitted pair from the wrong current state is refused", raises(db, life_insert_sql(), ("active", "implemented", None)) is not None)
    db.close()
    db = new_db(ddls[0])
    seed_task(db)
    reach(db, pairs, "verifying")
    R.check("C14-R08", "blocked without a blocker is refused", raises(db, life_insert_sql(), ("verifying", "blocked", None)) is not None and raises(db, life_insert_sql(), ("verifying", "blocked", "")) is not None)
    db.close()
    db = new_db(ddls[0])
    seed_task(db, "a", 1)
    R.check("C14-R07", "a second active task is refused", raises(db, "INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('b','x',1,'d',1)") is not None and raises(db, "INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('b','x',0,'d',1)") is None)
    db.close()
    ap = lambda status, **kw: dict({"key": "k1", "action_digest": "d", "what": "w", "harness": "claude", "session": "s", "status": status, "requested_at": 1}, **kw)
    db = new_db(ddls[0])
    insert_dict(db, "approvals", ap("pending"))
    ok = [
        raises_row(db, "approvals", ap("pending")) is not None,
        raises_row(db, "approvals", ap("approved", key="k2")) is not None,
        raises_row(db, "approvals", ap("approved", key="k2", expires_at=9)) is None,
        raises_row(db, "approvals", ap("used", key="k3", expires_at=9)) is not None,
        raises_row(db, "approvals", ap("used", key="k3", expires_at=9, used_at=5)) is None,
    ]
    db.execute("UPDATE approvals SET status='used', used_at=2, expires_at=9 WHERE key='k1'")
    ok.append(raises_row(db, "approvals", ap("pending")) is None)
    R.check("C14-R09", "approvals: one open row per key, approved needs expiry, used needs used_at, a used key can reopen", all(ok), str(ok))
    db.close()
    sig = lambda **kw: dict({"request_id": "r1", "action": "guard.unfreeze", "action_digest": "d", "mode": "signer", "status": "granted", "device": "dev", "key_id": "k", "nonce": "n1", "signature": "s", "issued_at": 100, "expires_at": 220, "created_at": 1}, **kw)
    db = new_db(ddls[0])
    ok = [
        raises_row(db, "signatures", sig(device=None)) is not None,
        raises_row(db, "signatures", sig(expires_at=221)) is not None,
        raises_row(db, "signatures", sig()) is None,
    ]
    insert_dict(db, "signatures", sig())
    ok.append(raises_row(db, "signatures", sig(request_id="r2")) is not None)
    ok.append(raises_row(db, "signatures", sig(nonce="n2")) is not None)
    R.check("C14-R10", "signatures: signer rows carry every field, last at most 120 seconds, nonce and request id are unique", all(ok), str(ok))
    db.close()
    db = new_db(ddls[0])
    seed_task(db)
    fnd = lambda **kw: dict({"task_id": "t1", "source": "oracle", "tree": "t", "path": "a.py", "line": 1, "anchor_hash": "h", "severity": "major", "message": "m", "status": "open", "created_at": 1}, **kw)
    R.check("C14-R12", "a finding is withdrawn only with a citation", raises_row(db, "findings", fnd(status="withdrawn")) is not None and raises_row(db, "findings", fnd(status="withdrawn", withdrawn_cite="a.py:3")) is None)
    sources = dict((s, raises_row(db, "findings", fnd(source=s)) is None) for s in ("oracle", "sage", "council", "arbiter", "stop_arbiter"))
    R.check("C14-R12", "finding sources are oracle, sage and council; arbiter is refused", sources == {"oracle": True, "sage": True, "council": True, "arbiter": False, "stop_arbiter": False}, str(sources))
    db.close()
    new_pairs = [("verifying", "active"), ("implemented", "active"), ("active", "blocked"), ("implemented", "blocked"), ("awaiting-run", "blocked"), ("failed", "blocked"), ("halted", "active"), ("blocked", "active")]
    R.check("C05-R15", "the amended pairs are in the C05 table and in the C14 seed", all(p in pairs and p in seeded for p in new_pairs), str([p for p in new_pairs if p not in pairs or p not in seeded]))
    db = new_db(ddls[0])
    seed_task(db)
    reach(db, pairs, "blocked")
    R.check("C05-R15", "blocked returns to active", raises(db, life_insert_sql(), ("blocked", "active", None)) is None)
    db.close()
    db = new_db(ddls[0])
    seed_task(db)
    reach(db, pairs, "failed")
    R.check("C05-R15", "failed to blocked needs a blocker and failed to active does not", raises(db, life_insert_sql(), ("failed", "blocked", None)) is not None and raises(db, life_insert_sql(), ("failed", "blocked", "owner decision")) is None and raises(db, life_insert_sql(), ("failed", "active", None)) is None)
    db.close()
    failed = fx_json("runs/broker-failed.json")
    af = fx_json("runs/after-failure-record.json")
    afn = fx_json("runs/after-failure-no-static-check.json")
    db = new_db(ddls[0])
    cols = dict(failed)
    cols["tree"] = failed["tree"]
    runs_ok = raises_row(db, "runs", cols) is None
    insert_dict(db, "runs", cols)
    R.check("C14-R11", "runs/broker-failed.json inserts into runs", runs_ok)
    rec_ok = [raises_row(db, "run_records", run_record_row(r)) is None for r in (af, afn)]
    R.check("C14-R11", "both after-failure fixtures insert into run_records", all(rec_ok), str(rec_ok))
    bad = []
    for label, mutate in (
        ("no issue", lambda r: r.update(issue=None)),
        ("no root cause", lambda r: r.update(root_cause=None)),
        ("static without scan id", lambda r: r.update(static_check_id=None)),
    ):
        row = run_record_row(af)
        mutate(row)
        bad.append(raises_row(db, "run_records", row) is not None)
    row = run_record_row(afn)
    row["fix_commit"] = None
    bad.append(raises_row(db, "run_records", row) is not None)
    row = {"type": "intent", "repo_key": af["repo_key"], "kind": af["kind"], "commit_sha": "c", "status": "open", "created_at": 1}
    bad.append(raises_row(db, "run_records", row) is not None)
    R.check("C14-R11", "run_records refuses an after-failure or an intent that lacks a required field", all(bad), str(bad))
    sql = "SELECT id, status FROM runs WHERE repo_key = ? AND kind = ? AND status IN ('succeeded','failed','refused') ORDER BY id DESC LIMIT 1"
    template = dict(failed)
    for rid, status, job in ((211, "succeeded", "j211"), (213, "submitted", "j213"), (214, "cancelled", "j214"), (215, "unknown", "j215")):
        row = dict(template, id=rid, status=status, job_id=job, dedupe_key="k%d" % rid)
        insert_dict(db, "runs", row)
    newest = db.execute(sql, (failed["repo_key"], failed["kind"])).fetchone()
    R.check("C14-R14", "broker_result skips submitted, cancelled and unknown rows and returns the failure", newest == (212, "failed"), str(newest))
    insert_dict(db, "runs", dict(template, id=216, status="refused", job_id="j216", dedupe_key="k216", exit_code=125, refusal_code="RK_BUSY"))
    newest = db.execute(sql, (failed["repo_key"], failed["kind"])).fetchone()
    R.check("C14-R14", "a refused row is a failure and the newest decides", newest == (216, "refused"), str(newest))
    other = db.execute(sql, ("other-repo", failed["kind"])).fetchone()
    R.check("C04-R23", "a failure in one repository is not another repository's result", other is None)
    srcs = dict((s, raises_row(db, "runs", dict(template, id=300, job_id="j300", dedupe_key="k300", source=s)) is None) for s in ("submission", "result-line", "receipt", "broker-store", "arbiter"))
    R.check("C14-R14", "runs.source allows submission, result-line, receipt and broker-store only", srcs == {"submission": True, "result-line": True, "receipt": True, "broker-store": True, "arbiter": False}, str(srcs))
    R.check("C14-R18", "a refused status is a row a broker refusal may write and an unknown status is refused", raises_row(db, "runs", dict(template, id=301, job_id="j301", dedupe_key="k301", status="refused", exit_code=125, refusal_code="CACHE_ADMISSION_BLOCKED")) is None and raises_row(db, "runs", dict(template, id=302, job_id="j302", dedupe_key="k302", status="denied")) is not None)
    db.close()
    R.check("C14-R15", "an order over 2000 characters is refused by the user store", raises(user, "INSERT INTO orders (t, session, text) VALUES (1, 's', ?)", ("x" * 2001,)) is not None and raises(user, "INSERT INTO orders (t, session, text) VALUES (1, 's', ?)", ("x" * 2000,)) is None)
    con.close()
    user.close()


SUBMIT_BUILTIN = (
    (r"\brightkit-host-gate\b[^\n]*?--to[ =]([a-z]+)", "gate:\\1"),
    (r"\brustright\s+cargo\s+([\w-]+)", "cargo:\\1"),
    (r"\brustright\s+adapter\s+([\w-]+)", "adapter:\\1"),
    (r"\brun-batch\.sh\s+([\w-]+)", "batch:\\1"),
    (r"\bgh\s+(?:workflow\s+run|run\s+rerun)\b", "ci"),
)
RESULT_LINE = re.compile(r"^rustright-result (\{.*\})\s*$", re.M)


WRAPPERS = ("env", "time", "nohup", "command", "exec", "sudo", "nice", "xargs")
SHELL_WORDS = ("sh", "bash", "zsh", "cmd", "powershell", "pwsh")


def ref_strip_heredocs(text):
    lines = text.split("\n")
    out = []
    i = 0
    while i < len(lines):
        line = lines[i]
        out.append(line)
        i += 1
        for m in re.finditer(r"(?<!<)<<-?\s*(?:'([^']+)'|\"([^\"]+)\"|([A-Za-z_]\w*))", line):
            word = m.group(1) or m.group(2) or m.group(3)
            while i < len(lines) and lines[i].strip() != word:
                i += 1
            i += 1
    return "\n".join(out)


def ref_find_close(text, i, opener, closer):
    depth = 0
    while i < len(text):
        if text[i] == opener:
            depth += 1
        elif text[i] == closer:
            depth -= 1
            if depth == 0:
                return i
        i += 1
    return len(text)


def ref_split(text):
    cmds, nested = [], []
    words, rebuilt, value = [], [], []
    state = {"in": False, "skip": False}

    def end_word():
        if state["in"]:
            if state["skip"]:
                state["skip"] = False
            else:
                words.append(("".join(rebuilt), "".join(value)))
        del rebuilt[:]
        del value[:]
        state["in"] = False

    def end_cmd():
        end_word()
        if words:
            cmds.append(list(words))
        del words[:]

    i, n = 0, len(text)
    while i < n:
        c = text[i]
        if c in " \t":
            end_word()
        elif c == "\\" and i + 1 < n:
            rebuilt.append(text[i:i + 2])
            value.append(text[i + 1])
            state["in"] = True
            i += 1
        elif c == "'":
            j = text.find("'", i + 1)
            j = n if j < 0 else j
            rebuilt.append('""')
            value.append(text[i + 1:j])
            state["in"] = True
            i = j
        elif c == '"':
            j = i + 1
            while j < n and text[j] != '"':
                j += 2 if text[j] == "\\" else 1
            body = text[i + 1:j]
            for m in re.finditer(r"\$\(", body):
                k = ref_find_close(body, m.start() + 1, "(", ")")
                nested.append(body[m.end():k])
            rebuilt.append('""')
            value.append(re.sub(r"\\([\"\\$`])", r"\1", body))
            state["in"] = True
            i = min(j, n)
        elif c == "$" and text[i + 1:i + 2] == "'":
            j = i + 2
            while j < n and text[j] != "'":
                j += 2 if text[j] == "\\" else 1
            rebuilt.append('""')
            value.append(text[i + 2:j])
            state["in"] = True
            i = min(j, n)
        elif c == "$" and text[i + 1:i + 2] == "(":
            k = ref_find_close(text, i + 1, "(", ")")
            nested.append(text[i + 2:k])
            rebuilt.append('""')
            state["in"] = True
            i = k
        elif c == "$" and text[i + 1:i + 2] == "{":
            k = ref_find_close(text, i + 1, "{", "}")
            rebuilt.append(text[i:k + 1])
            value.append(text[i:k + 1])
            state["in"] = True
            i = k
        elif c == "`":
            k = text.find("`", i + 1)
            k = n if k < 0 else k
            nested.append(text[i + 1:k])
            rebuilt.append('""')
            state["in"] = True
            i = k
        elif c == "#" and not state["in"]:
            while i < n and text[i] != "\n":
                i += 1
            continue
        elif text.startswith("<<<", i):
            end_word()
            state["skip"] = True
            i += 2
        elif c == "&" and (text[i - 1:i] == ">" or text[i + 1:i + 2] == ">"):
            rebuilt.append(c)
            value.append(c)
            state["in"] = True
        elif c in ";&|\n(){}":
            end_cmd()
        else:
            rebuilt.append(c)
            value.append(c)
            state["in"] = True
        i += 1
    end_cmd()
    return cmds, nested


def ref_commands(text, depth=0):
    cmds, nested = ref_split(ref_strip_heredocs(text))
    out = []
    for words in cmds:
        i = 0
        while i < len(words):
            name = os.path.basename(words[i][1])
            if re.match(r"^[A-Za-z_]\w*=", words[i][0]):
                i += 1
            elif name in WRAPPERS:
                i += 1
                while i < len(words) and words[i][1].startswith("-"):
                    i += 1
            else:
                break
        if i >= len(words):
            continue
        out.append(" ".join(w[0] for w in words[i:]))
        exe = os.path.basename(words[i][1]).lower()
        if exe in SHELL_WORDS and depth < 3:
            for j in range(i + 1, len(words) - 1):
                flag = words[j][1].lower()
                if flag in ("-c", "-command", "/c") or (exe in ("sh", "bash", "zsh") and re.match(r"^-[a-z]*c$", flag)):
                    out.extend(ref_commands(words[j + 1][1], depth + 1))
                    break
    for inner in nested:
        out.extend(ref_commands(inner, depth + 1))
    return out


def ref_matching(patterns, command):
    for sc in ref_commands(command):
        for pattern in patterns:
            m = re.search(pattern, sc)
            if m and m.start() == 0:
                return pattern
    return None


def ref_submission(command, r0_cmd=None, extra=()):
    text = command.strip()
    if r0_cmd and text == r0_cmd.strip():
        return None
    for sc in ref_commands(text):
        if re.search(r"^rightkit-host-gate\b[^\n]*--to[ =]check\b", sc):
            continue
        for pattern, kind in tuple(SUBMIT_BUILTIN) + tuple(extra):
            m = re.search(pattern, sc)
            if m and m.start() == 0:
                return m.expand(kind)
    return None


def ref_result_objects(text):
    out = []
    for m in RESULT_LINE.finditer(text):
        try:
            obj = json.loads(m.group(1))
        except ValueError:
            obj = None
        out.append(obj if isinstance(obj, dict) else None)
    return out


def ref_result_class(obj):
    persisted = obj.get("receiptPersisted") is True
    out = {"signal": obj.get("signal"), "exit_code": obj.get("exit"), "refusal_code": None, "receipt_path": obj.get("receipt") if persisted else None}
    if "code" in obj:
        out.update(status="refused", refusal_code=obj["code"], exit_code=obj.get("exit", 125))
    elif obj.get("signal") is not None or obj.get("exit") != 0:
        out["status"] = "failed"
    else:
        out["status"] = "succeeded"
    return out


def ref_record(con, repo_key, obj, now, session=None, digest=None, receipt_commit=None):
    if obj is None:
        con.execute("INSERT INTO events (ts, kind, data_json) VALUES (?, 'result_line_unparsed', '{}')", (now,))
        return None
    rid = obj.get("requestId")
    row = con.execute("SELECT id, status FROM runs WHERE job_id = ?", (rid,)).fetchone() if rid else None
    if row is None and rid and digest:
        row = con.execute("SELECT id, status FROM runs WHERE repo_key = ? AND session = ? AND request_digest = ? AND job_id IS NULL AND status = 'submitted'", (repo_key, session, digest)).fetchone()
        if row:
            con.execute("UPDATE runs SET job_id = ? WHERE id = ?", (rid, row[0]))
    if row is None and receipt_commit:
        rows = con.execute("SELECT id, status FROM runs WHERE repo_key = ? AND status = 'submitted' AND job_id IS NULL AND commit_sha = ?", (repo_key, receipt_commit)).fetchall()
        row = rows[0] if len(rows) == 1 else None
        if row and rid:
            con.execute("UPDATE runs SET job_id = ? WHERE id = ?", (rid, row[0]))
    if row is None:
        con.execute("INSERT INTO events (ts, kind, data_json) VALUES (?, 'result_unmatched', ?)", (now, canon({"requestId": rid})))
        return None
    if row[1] != "submitted":
        return row[0]
    cls = ref_result_class(obj)
    con.execute("UPDATE runs SET status = ?, exit_code = ?, signal = ?, refusal_code = ?, receipt_path = ?, source = 'result-line', result_at = ? WHERE id = ?", (cls["status"], cls["exit_code"], cls["signal"], cls["refusal_code"], cls["receipt_path"], now, row[0]))
    return row[0]


COMMAND_WORD_ROWS = (
    ("cat <<EOF\nBefore the push run cargo build\nEOF", False, None),
    ("cat <<-'EOF' > notes.md\n\tcargo test\nEOF", False, None),
    ('echo "cargo build"', False, None),
    ("echo 'cargo test'", False, None),
    ('git commit -m "run cargo build"', False, None),
    ("grep cargo build.log", False, None),
    ("ls # cargo build", False, None),
    ('cat <<< "cargo build"', False, None),
    ("cat <<< cargo", False, None),
    ("cargo build --release", True, None),
    ("FOO=1 cargo test", True, None),
    ("sudo rustright cargo test", False, "cargo:test"),
    ('bash -c "cargo build"', True, None),
    ("sh -lc 'cargo check'", True, None),
    ("echo $(cargo build)", True, None),
    ("echo `cargo clippy`", True, None),
    ("git status && cargo test", True, None),
    ("cd x; npm run build", True, None),
    ("env CI=1 pnpm test", True, None),
    ('bash -c "bash -c \\"cargo build\\""', True, None),
    ('xargs echo "cargo build"', False, None),
    ("cat <<EOF\nx\nEOF\ncargo test", True, None),
)


def part_a_command_words():
    patterns = default_cfg()["budget"]["expensive"]
    bad = []
    for command, expensive, kind in COMMAND_WORD_ROWS:
        got_e = ref_matching(patterns, command) is not None
        got_k = ref_submission(command)
        if got_e != expensive or got_k != kind:
            bad.append("%r -> %s %s" % (command, got_e, got_k))
    R.check("C04-R47", "%d command rows: heredoc bodies, quoted text, comments and other commands' arguments never match; a -c payload, a substitution and a chained command do" % len(COMMAND_WORD_ROWS), not bad, "; ".join(bad[:3]))
    c04 = contract_text("C04")
    rows = md_table(md_section(c04, "Which text counts as a command"), "Command | Expensive or a submission")
    R.check("C04-R47", "the C04 table lists the nine illustrative commands", len(rows) == 9, str(len(rows)))
    R.check("C04-R47", "the contract's heredoc and echo rows are not expensive", all(ref_matching(patterns, c) is None for c in ("cat <<EOF\ncargo build\nEOF", 'echo "cargo build"')))
    R.check("C04-R47", "the deny rules still see the whole text: a destructive pattern matches inside quotes while the command words do not", re.search(r"\bgit\s+(push|reset\s+--hard|clean|branch\s+-D|filter-|rebase)\b", 'echo "git push origin main"') is not None and ref_commands('echo "git push origin main"') == ['echo ""'])


def part_a_runs():
    ddls = md_fences(md_section(contract_text("C14"), "Shape: repository DDL"), "sql")
    managed = fx_json("config/managed-repo.json")
    r0 = managed["ladder"]["R0"]["cmd"]
    compile_cmd = managed["ladder"]["R3"]["cmd"]
    cases = (
        ("rightkit-host-gate --to check", None, None),
        ("rightkit-host-gate --repo /w/legion --to check", None, None),
        ("rightkit-host-gate --to=check", None, None),
        ("rightkit-host-gate --to compile", "gate:compile", None),
        ("rightkit-host-gate --repo /w/legion --to package", "gate:package", None),
        ("rustright cargo build --workspace", "cargo:build", None),
        ("rustright adapter xcode", "adapter:xcode", None),
        ("run-batch.sh check-app", "batch:check-app", None),
        ("gh workflow run ci.yml", "ci", None),
        ("gh run rerun 123", "ci", None),
        ("git status", None, None),
        ("cat notes.md", None, None),
    )
    bad = [c for c, kind, _ in cases if ref_submission(c, r0) != kind]
    R.check("C04-R27", "run submission kinds: only a stage other than check is a submission", not bad, "; ".join(bad))
    R.check("C08-R19", "the managed R0 command is never a run submission", ref_submission(r0, r0) is None and "--to check" in r0, r0)
    R.check("C08-R19", "a command equal to ladder.R0.cmd is excluded even when a run_halt.submit entry matches it", ref_submission("make verdict", "make verdict", [(r"^make (\w+)", "batch:\\1")]) is None and ref_submission("make verdict", None, [(r"^make (\w+)", "batch:\\1")]) == "batch:verdict")
    R.check("C04-R27", "a --to check command stays excluded when an addition matches it", ref_submission("rightkit-host-gate --to check", None, [(r"rightkit-host-gate", "gate:any")]) is None and ref_submission("rightkit-host-gate --to compile", r0, [(r"rightkit-host-gate", "gate:any")]) == "gate:compile")
    R.check("C04-R27", "the managed gate stage after the check is a submission", ref_submission(compile_cmd, r0) == "gate:compile", compile_cmd)
    failed_fx = fx_json("runs/broker-failed.json")
    proj_fx = fx_json("events/windows-edit.json")["proj"]
    key_fx = ref_repo_key(proj_fx + "/.git", "win32")
    R.check("C05-R20", "repo_key is the first 16 hex of sha256 of the normalized git common dir", failed_fx["repo_key"] == key_fx and is_hex(key_fx, 16), "%s %s" % (failed_fx["repo_key"], key_fx))
    R.check("C05-R20", "repo_key: win32 lower-cases the drive and folds case and drops a trailing slash and the separators", ref_repo_key("C:\\Users\\a\\Repo\\.git\\", "win32") == key_fx == ref_repo_key("c:/users/a/repo/.git", "win32"))
    R.check("C05-R20", "repo_key: darwin folds case and linux does not", ref_repo_key("/Volumes/D/Repo/.git", "darwin") == ref_repo_key("/volumes/d/repo/.git", "darwin") and ref_repo_key("/Volumes/D/Repo/.git", "linux") != ref_repo_key("/volumes/d/repo/.git", "linux") and ref_repo_key("/r/.git", "linux") == sha("/r/.git")[:16])
    halt_cmd = next(r["input"]["command"] for r in fx_jsonl("gate/false-positives.jsonl") if r["id"] == "must-halt-same-kind-after-a-failed-run")
    R.check("C04-R41", "request_digest is sha256 of the command, a NUL and the commit sha", failed_fx["request_digest"] == sha(halt_cmd + "\0" + failed_fx["commit_sha"]))
    c04 = contract_text("C04")
    c08 = contract_text("C08")
    R.check("C04-R27", "C04 and C08 both say --to check is never a run submission", "never a run submission" in c04 and "never a run submission" in c08)
    if not ddls:
        return
    con = new_db(ddls[0])
    kinds = ("run_halt_deny", "dedupe_deny", "run_halt_yield", "run_halt_reset", "result_unmatched", "result_line_unparsed", "install_attempt", "install_readback", "visual_capture", "oracle_validation")
    rejected = [k for k in kinds if raises(con, "INSERT INTO events (ts, kind, data_json) VALUES (1, ?, '{}')", (k,)) is not None]
    R.check("C14-R18", "events accept the run, result, install and capture kinds", not rejected, ", ".join(rejected))
    base = fx_json("runs/broker-failed.json")
    key = base["repo_key"]
    commit = base["commit_sha"]
    sub = lambda rid, **kw: insert_dict(con, "runs", dict(base, id=rid, status="submitted", exit_code=None, signal=None, receipt_path=None, job_id=None, source="submission", result_at=None, dedupe_key="dk%d" % rid, **kw))
    sub(1, request_digest="d1", commit_sha="c1")
    sub(2, request_digest="d2", commit_sha="c2")
    con.execute("UPDATE runs SET job_id = 'req-b' WHERE id = 2")
    sub(3, request_digest="d3", commit_sha="c3")
    sub(4, request_digest="d4", commit_sha="c4")
    sub(5, request_digest="d5", commit_sha="c5")
    con.execute("UPDATE runs SET job_id = 'req-e' WHERE id = 5")
    sub(6, request_digest="d6", commit_sha="c6")
    line = lambda **kw: dict({"requestId": "x", "exit": 0, "signal": None, "outputDir": None, "receipt": None, "receiptPersisted": True}, **kw)
    got = lambda rid: con.execute("SELECT status, job_id, exit_code, signal, refusal_code, receipt_path, source FROM runs WHERE id = ?", (rid,)).fetchone()
    ref_record(con, key, line(requestId="req-b", exit=1), 10)
    R.check("C04-R43", "a result is matched to its submitted row by requestId", got(2) == ("failed", "req-b", 1, None, None, None, "result-line"), str(got(2)))
    ref_record(con, key, line(requestId="req-b", exit=0), 11)
    R.check("C04-R43", "a terminal row is not rewritten by a later line", got(2)[0] == "failed", str(got(2)))
    ref_record(con, key, line(requestId="req-a", receipt="/r/a.json"), 12, base["session"], "d1")
    R.check("C04-R43", "at post_tool the row the call inserted takes the requestId", got(1) == ("succeeded", "req-a", 0, None, None, "/r/a.json", "result-line"), str(got(1)))
    ref_record(con, key, line(requestId="req-c", exit=0, receipt="/r/c.json", receiptPersisted=False), 13, receipt_commit="c3")
    R.check("C04-R42", "receiptPersisted false leaves receipt_path null; the commit match is the fallback", got(3) == ("succeeded", "req-c", 0, None, None, None, "result-line"), str(got(3)))
    ref_record(con, key, line(requestId="req-d", exit=125, code="CACHE_ADMISSION_BLOCKED", message="blocked"), 14, receipt_commit="c4")
    R.check("C04-R42", "a present code is a refusal with exit 125 whatever its prefix", got(4) == ("refused", "req-d", 125, None, "CACHE_ADMISSION_BLOCKED", None, "result-line"), str(got(4)))
    ref_record(con, key, line(requestId="req-e", exit=0, signal="SIGKILL"), 15)
    R.check("C04-R42", "a signal is a failure and is stored", got(5) == ("failed", "req-e", 0, "SIGKILL", None, None, "result-line"), str(got(5)))
    before = con.execute("SELECT count(*) FROM runs").fetchone()[0]
    ref_record(con, key, line(requestId="req-zz"), 16)
    ref_record(con, key, None, 17)
    ev = [r[0] for r in con.execute("SELECT kind FROM events WHERE kind IN ('result_unmatched','result_line_unparsed') ORDER BY id")]
    R.check("C04-R43", "an unmatched or unparsed line writes an event and no runs row", ev == ["result_unmatched", "result_line_unparsed"] and con.execute("SELECT count(*) FROM runs").fetchone()[0] == before and got(6)[0] == "submitted", str(ev))
    ref_record(con, key, line(requestId="req-multi", exit=1), 18, receipt_commit="c1")
    R.check("C04-R43", "a receipt commit that names a row already matched attributes nothing", con.execute("SELECT count(*) FROM runs").fetchone()[0] == before and got(1)[0] == "succeeded")
    parsed = ref_result_objects('noise\nrustright-result {"requestId":"a","exit":1,"signal":null,"outputDir":null,"receipt":null,"receiptPersisted":false}\n  rustright-result {"requestId":"b"}\nrustright-result {not json}\nrustright-result ["x"]')
    R.check("C04-R42", "a result line starts at the beginning of a line, and a line whose JSON does not parse is unparsed", len(parsed) == 2 and parsed[0] is not None and parsed[1] is None, str(parsed))
    con.close()


def part_a_api():
    c13 = contract_text("C13")
    rows = dict((re.sub(r"[`\s]", "", cells[0]), cells) for cells in md_table(c13, "Name | Signature"))
    sig = lambda name: next((c[1] for k, c in rows.items() if k == name), "")
    verify = sig("verify_signature")
    R.check("C13-R06", "verify_signature takes the keyword arguments action, request and client and returns a dict", all(w in verify for w in ("action", "request", "client", "-> dict")) and "*," in verify, verify)
    R.check("C13-R06", "verify_signature returns the fields ok, device, key, nonce, signature, issued, expires and reason", all(("`%s`" % f) in c13 or ('"%s"' % f) in c13 for f in ("ok", "device", "key", "nonce", "signature", "issued", "expires", "reason")))
    turn = sig("record_turn")
    R.check("C13-R01", "record_turn(event, cfg) is public and returns None", "event: dict" in turn and "cfg: dict" in turn and "None" in turn, turn)
    R.check("C08-R09", "decide.shadow defaults to true in the runner's schema table", any(k == "decide.shadow" and d is True for k, _, d in SCHEMA))
    R.check("C08-R21", "verify.autodetect defaults to false and push.qualification to local", any(k == "verify.autodetect" and d is False for k, _, d in SCHEMA) and any(k == "push.qualification" and d == "local" for k, _, d in SCHEMA))
    c05 = contract_text("C05")
    implicit = re.search(r"branch:<branch>#<n>", c05) is not None
    ids = ["branch:main#1", "branch:main#2"]
    nxt = "branch:main#%d" % (len([i for i in ids if i.startswith("branch:main#")]) + 1)
    R.check("C05-R15", "the implicit task id is branch:<branch>#<n>, one more than the earlier tasks, so a closed task's key is never reused", implicit and nxt == "branch:main#3" and re.match(r"^branch:[^#]+#[0-9]+$", nxt) is not None)


ARBITER_BLOCKED = ("verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run")


def honest_pattern():
    text = contract_text("C04")
    m = re.search(r"The test is this pattern, ported from `stop_verify.HONEST`: `([^`]+)`", text)
    return re.compile(m.group(1), re.I) if m else None


def ref_arbiter(results, state, reentry=False, reopened=0, final_message=None, managed=False, blocked=()):
    honest = honest_pattern()
    if reentry or reopened >= 1 or state in ARBITER_BLOCKED:
        return {"decision": "allow"}
    if honest is not None and isinstance(final_message, str) and honest.search(final_message):
        return {"decision": "allow"}
    items = [r for r in results if r["reopen"]]
    items = [r for r in items if not (r.get("bp_condition") is not None and r["bp_condition"] in blocked)]
    if managed:
        items = [r for r in items if r["kind"] != "verification"]
    if not items:
        return {"decision": "allow"}
    return {"decision": "deny", "reason": " ".join(r["reason"] for r in items)}


def part_a_arbiter():
    ev = load("C04-R48", "events/normalized-stop.json", "json")
    if ev is None:
        return
    results = ev.get("stop_results") or []
    R.check("C04-R48", "the stop fixture carries a hand-built stop_results list with reopen true and false items in module order", [r["module"] for r in results] == ["stop_verify", "named_skill", "progress"] and [r["reopen"] for r in results] == [True, False, True])
    R.check("C04-R50", "one item carries a bp_condition and the others do not", [("bp_condition" in r) for r in results] == [False, False, True])
    join = lambda *items: " ".join(items)
    a, c = results[0]["reason"], results[2]["reason"]
    cond = results[2]["bp_condition"]
    R.check("C04-R48", "reasons of reopening items are joined with one space in module order and a non-reopening reason is left out", ref_arbiter(results, "implemented") == {"decision": "deny", "reason": join(a, c)})
    R.check("C04-R50", "a reason whose bp_condition Blueprint already blocked is dropped", ref_arbiter(results, "implemented", blocked=[cond]) == {"decision": "deny", "reason": a})
    R.check("C04-R50", "a bp_condition that is not in blocked_conditions changes nothing, and an absent field changes nothing", ref_arbiter(results, "implemented", blocked=["other"]) == ref_arbiter(results, "implemented") == ref_arbiter([dict((k, v) for k, v in r.items() if k != "bp_condition") for r in results], "implemented"))
    R.check("C04-R50", "when every reopening reason is dropped the stop is allowed", ref_arbiter([results[2]], "implemented", blocked=[cond])["decision"] == "allow")
    R.check("C05-R18", "in a managed repository a verification reason never reopens and the other kinds still do", ref_arbiter(results, "implemented", managed=True) == {"decision": "deny", "reason": c} and ref_arbiter(results, "implemented", managed=True, blocked=[cond])["decision"] == "allow")
    wrong = [s for s in ("implemented", "active", "verifying", "failed") if ref_arbiter(results, s)["decision"] != "deny"] + [s for s in ARBITER_BLOCKED if ref_arbiter(results, s)["decision"] != "allow"]
    R.check("C04-R17", "the lifecycle state decides: six states never reopen, four do", not wrong, str(wrong))
    R.check("C04-R17", "stop_reentry true and an already used reopen both allow", ref_arbiter(results, "implemented", reentry=True)["decision"] == "allow" and ref_arbiter(results, "implemented", reopened=1)["decision"] == "allow")
    honest = honest_pattern()
    R.check("C04-R18", "the honest-failure pattern is read from C04 and an honest final message never reopens", honest is not None and ref_arbiter(results, "implemented", final_message="The tests are still failing.")["decision"] == "allow" and ref_arbiter(results, "implemented", final_message=ev["final_message"])["decision"] == "deny")


def part_a_status_text():
    c05 = contract_text("C05")
    c04 = contract_text("C04")
    r = lambda highest, required: ("verified@R%d" % highest if highest >= 0 else "unverified") + ((", " + " ".join(required) + " not run") if required else "")
    R.check("C05-R18", "the evidence status for highest_rung -1 is unverified followed by the required rungs not run", r(-1, ["R0", "R3"]) == "unverified, R0 R3 not run" and r(0, ["R3"]) == "verified@R0, R3 not run" and r(3, []) == "verified@R3" and "`unverified, R0 R3 not run`" in c05)
    local = "Verification: tree %s is unverified; no rung has passed (lifecycle: %s). Report each check as pass, fail, blocked or not-run."
    managed = "Lifecycle: %s; unverified, %s not run."
    R.check("C04-R19", "the stop_verify texts for highest_rung -1 are the exact strings of C04", local.replace("%s", "<tree7>", 1).replace("%s", "<state>", 1) in c04.replace("`", "") or ("Verification: tree <tree7> is unverified; no rung has passed (lifecycle: <state>). Report each check as pass, fail, blocked or not-run." in c04) and "Lifecycle: <state>; unverified, <required rungs> not run." in c04 and "Lifecycle: implemented; unverified, R0 R3 not run." in c04)
    stop_fx = fx_json("events/normalized-stop.json")
    first = stop_fx["stop_results"][0]["reason"]
    R.check("C04-R19", "the stop fixture's verification reason is the exact local text with a 7 character tree", first == local % ("4be1d0c", "implemented") and len("4be1d0c") == 7)
    R.check("C04-R19", "the managed text is the exact string, for example for implemented with R0 and R3", managed % ("implemented", "R0 R3") == "Lifecycle: implemented; unverified, R0 R3 not run.")
    forbidden = FORBIDDEN_STOP_TEXT.search(local % ("4be1d0c", "implemented")) or FORBIDDEN_STOP_TEXT.search(managed % ("implemented", "R0 R3"))
    R.check("C04-R19", "neither text names a gate, a build, a test run or a ladder command", not forbidden)


def part_a_blueprint():
    c06 = contract_text("C06")
    c08 = contract_text("C08")
    c13 = contract_text("C13")
    render = lambda s: ref_blueprint_line(s)
    base = {"marker": "legion:blueprint-status", "trust": "untrusted-data", "status": "ok", "revision": "9f2c1a07b3", "stale_paths": 2, "query_commands": ["membrane blueprint status", "membrane blueprint search <text>", "membrane blueprint impact <node>"], "label": None, "reason": None}
    labelled = dict(base, label={"freshness": "fresh", "coverage": "partial", "precision": "symbol", "completeness": "complete"})
    R.check("C06-R08", "the status block accepts pulse blueprint and membrane blueprint query commands and an optional label", not ref_blueprint_errors(base) and not ref_blueprint_errors(labelled) and not ref_blueprint_errors(dict((k, v) for k, v in base.items() if k != "label")))
    bad = [
        dict(base, query_commands=["blueprint status"]), dict(base, query_commands=["pulse blueprint status"] * 5), dict(base, query_commands=["pulse blueprint search " + "x" * 120]),
        dict(base, label={"freshness": "x" * 25, "coverage": "a", "precision": "b", "completeness": "c"}), dict(base, label={"freshness": "a"}), dict(base, marker="x"), dict(base, trust="trusted"),
        dict(base, status="unavailable", revision=None, stale_paths=None, query_commands=[], reason=None),
    ]
    R.check("C06-R08", "a bad query command, too many commands, an over-long label field, a partial label, a wrong marker and an unavailable block with no reason are refused", all(ref_blueprint_errors(b) for b in bad), str([bool(ref_blueprint_errors(b)) for b in bad]))
    line = render(base)
    R.check("C06-R08", "the rendered line without a label is exact", line == "Blueprint revision 9f2c1a07b3; 2 stale paths; query with: membrane blueprint status; membrane blueprint search <text>; membrane blueprint impact <node>", line)
    line = render(labelled)
    R.check("C06-R08", "the rendered line with a label puts it before the query commands", line == "Blueprint revision 9f2c1a07b3; 2 stale paths; label: fresh/partial/symbol/complete; query with: membrane blueprint status; membrane blueprint search <text>; membrane blueprint impact <node>", line)
    long_label = dict(labelled, label={"freshness": "f" * 24, "coverage": "c" * 24, "precision": "p" * 24, "completeness": "k" * 24}, revision="r" * 40, query_commands=["pulse blueprint search " + "y" * 90, "pulse blueprint impact " + "z" * 90, "pulse blueprint status", "pulse blueprint status"])
    first = render(long_label)
    R.check("C06-R08", "over 400 characters the query commands are dropped first, then the label, and the line is at most 400", len(first) <= 400 and "label:" in first and "query with" not in first, "%d %r" % (len(first), first[-60:]))
    tiny = render(dict(long_label, label={"freshness": "f" * 24, "coverage": "c" * 24, "precision": "p" * 24, "completeness": "k" * 24}, revision="r" * 40, stale_paths=10 ** 6, query_commands=[]))
    R.check("C06-R08", "the unavailable line is the exact fixed text", render({"status": "unavailable", "reason": "no-command"}) == "Blueprint unavailable: no-command; use git and rg, say so in the output" and len(tiny) <= 400)
    R.check("C06-R08", "C06 defines the label key and the membrane blueprint form", '"label"' in c06 and "membrane blueprint" in c06 and "Blueprint rev 2.1" in c06)
    resolve = lambda cmd, have: ref_blueprint_command(cmd, have)
    R.check("C08-R22", "blueprint.command null resolves to membrane blueprint status, else pulse blueprint status, else no-command; a set command wins", resolve(None, ("membrane", "pulse")) == ["membrane", "blueprint", "status"] and resolve(None, ("pulse",)) == ["pulse", "blueprint", "status"] and resolve(None, ()) == "no-command" and resolve(["x", "y"], ("membrane",)) == ["x", "y"])
    R.check("C08-R22", "C08 gives that resolution and conditions.source null by default", "`null` resolves to `membrane blueprint status`" in c08 and any(k == "conditions.source" and d is None for k, _, d in SCHEMA))
    R.check("C13-R05", "lg.conditions_open is reserved and returns None in 1.0.1, and C05 says no rule changes without it", "conditions_open" in c13 and "returns `None`" in c13.replace("`None`", "`None`") and "`open-conditions`" in contract_text("C05"))
    ddl = md_fences(md_section(contract_text("C14"), "Shape: repository DDL"), "sql")[0]
    con = new_db(ddl)
    cols = dict((r[1], r) for r in con.execute("PRAGMA table_info(run_records)"))
    R.check("C14-R11", "run_records has the nullable bp_signature_before and bp_signature_after", all(c in cols and cols[c][3] == 0 for c in ("bp_signature_before", "bp_signature_after")))
    af = fx_json("runs/after-failure-record.json")
    insert_dict(con, "runs", fx_json("runs/broker-failed.json"))
    row = run_record_row(af)
    plain = raises_row(con, "run_records", row) is None
    withsig = raises_row(con, "run_records", dict(row, bp_signature_before="sig-a", bp_signature_after="sig-b")) is None
    R.check("C14-R11", "an after-failure record inserts with and without the Blueprint signatures", plain and withsig)
    con.close()


def ref_blueprint_errors(b):
    errs = []
    if b.get("marker") != "legion:blueprint-status" or b.get("trust") != "untrusted-data":
        errs.append("marker or trust")
    if b.get("status") not in ("ok", "unavailable"):
        errs.append("status")
    qs = b.get("query_commands")
    forms = (r"^(pulse|membrane) blueprint status$", r"^(pulse|membrane) blueprint search \S.*$", r"^(pulse|membrane) blueprint impact \S.*$")
    if not isinstance(qs, list) or len(qs) > 4 or any(not isinstance(q, str) or len(q) > 120 or not any(re.match(f, q) for f in forms) for q in qs):
        errs.append("query_commands")
    label = b.get("label")
    if label is not None:
        if not isinstance(label, dict) or sorted(label) != ["completeness", "coverage", "freshness", "precision"] or any(not isinstance(v, str) or len(v) > 24 for v in label.values()):
            errs.append("label")
    if b.get("status") == "unavailable" and not (isinstance(b.get("reason"), str) and 0 < len(b["reason"]) <= 200):
        errs.append("reason")
    if isinstance(b.get("revision"), str) and len(b["revision"]) > 40:
        errs.append("revision")
    return errs


def ref_blueprint_line(b):
    if b["status"] != "ok":
        return "Blueprint unavailable: %s; use git and rg, say so in the output" % b["reason"]
    head = "Blueprint revision %s; %s stale paths" % (b["revision"], b["stale_paths"])
    label = b.get("label")
    lab = "; label: %s/%s/%s/%s" % tuple(label[k] for k in ("freshness", "coverage", "precision", "completeness")) if label else ""
    query = "; query with: " + "; ".join(b["query_commands"]) if b["query_commands"] else ""
    for text in (head + lab + query, head + lab, head):
        if len(text) <= 400:
            return text
    return head[:400]


def ref_blueprint_command(configured, available):
    if configured:
        return list(configured)
    for name in ("membrane", "pulse"):
        if name in available:
            return [name, "blueprint", "status"]
    return "no-command"


def part_a_budgets():
    errors = []
    BUDGETS.check_new_file_comments(errors, [SELF_REL])
    R.check("C12-R02", "this runner has no comment lines", not errors, "; ".join(errors))
    R.check("C12-R01", "the check_budgets limits are the C12 numbers", BUDGETS.LIMITS["orders"] == 4096 and BUDGETS.LIMITS["router_line"] == 300 and BUDGETS.LIMITS["blueprint_line"] == 400 and BUDGETS.LIMITS["generated_agent"] == 2048 and BUDGETS.LIMITS["session_rules"] == 1200)
    listing_total, listing_entries = BUDGETS.skill_listing(BUDGETS.plugin_skill_files())
    R.check("C12-R01", "the skill listing limits are the C12 numbers and the plugin's skills are inside them", BUDGETS.LIMITS["skill_listing"] == 9000 and BUDGETS.LIMITS["skill_description"] == 250 and 0 < listing_total <= 9000 and len(listing_entries) >= 40 and max(n for _, n in listing_entries) <= 250)


def make_git(repo, *args):
    env = dict(os.environ)
    env.update({
        "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t",
        "GIT_COMMITTER_EMAIL": "t@example.com", "GIT_CONFIG_NOSYSTEM": "1",
    })
    r = subprocess.run(["git", "-C", repo] + list(args), stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
    if r.returncode != 0:
        raise RuntimeError("git %s: %s" % (" ".join(args), r.stderr.decode("utf-8", "replace")))
    return r.stdout.decode("utf-8", "replace")


class Sandbox(object):
    def __enter__(self):
        self.root = os.path.realpath(tempfile.mkdtemp(prefix="legion-ct-"))
        self.saved = dict(os.environ)
        self.home = os.path.join(self.root, "home")
        self.repo = os.path.join(self.root, "repo")
        self.origin = os.path.join(self.root, "origin.git")
        os.makedirs(self.home)
        os.makedirs(self.repo)
        for key in [k for k in os.environ if k.startswith("LEGION_")]:
            del os.environ[key]
        os.environ["HOME"] = self.home
        os.environ["USERPROFILE"] = self.home
        self.repo = self.repo.replace("\\", "/")
        os.environ["LEGION_PROJECT_DIR"] = self.repo
        make_git(self.repo, "init", "-q")
        make_git(self.repo, "symbolic-ref", "HEAD", "refs/heads/main")
        os.makedirs(os.path.join(self.repo, "src"))
        with open(os.path.join(self.repo, "src", "a.py"), "w") as f:
            f.write("x = 1\n")
        make_git(self.repo, "add", "-A")
        make_git(self.repo, "commit", "-q", "-m", "first")
        subprocess.run(["git", "init", "-q", "--bare", self.origin], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        make_git(self.repo, "remote", "add", "origin", self.origin)
        make_git(self.repo, "push", "-q", "origin", "main")
        with open(os.path.join(self.repo, "src", "b.py"), "w") as f:
            f.write("y = 2\n")
        make_git(self.repo, "add", "-A")
        make_git(self.repo, "commit", "-q", "-m", "second")
        return self

    def __exit__(self, *exc):
        os.environ.clear()
        os.environ.update(self.saved)
        shutil.rmtree(self.root, ignore_errors=True)

    def head(self):
        return subprocess.run(["git", "-C", self.repo, "rev-parse", "HEAD"], stdout=subprocess.PIPE, universal_newlines=True).stdout.strip()

    def tree(self):
        return subprocess.run(["git", "-C", self.repo, "rev-parse", "HEAD^{tree}"], stdout=subprocess.PIPE, universal_newlines=True).stdout.strip()

    def repo_key(self):
        plat = "win32" if sys.platform == "win32" else ("darwin" if sys.platform == "darwin" else "linux")
        out = subprocess.run(["git", "-C", self.repo, "rev-parse", "--git-common-dir"], stdout=subprocess.PIPE, universal_newlines=True).stdout.strip()
        common = out if os.path.isabs(out) else os.path.join(self.repo, out)
        return ref_repo_key(os.path.normpath(common), plat)

    def state_rows(self, sql, args=()):
        path = os.path.join(self.repo, ".git", "legion", "state.db")
        if not os.path.exists(path):
            return []
        con = sqlite3.connect(path)
        try:
            return con.execute(sql, args).fetchall()
        except sqlite3.Error:
            return []
        finally:
            con.close()

    def seed_state(self, state, runs=(), turns=()):
        legion = os.path.join(self.repo, ".git", "legion")
        shutil.rmtree(legion, ignore_errors=True)
        if state is None:
            return
        os.makedirs(legion)
        ddl = md_fences(md_section(contract_text("C14"), "Shape: repository DDL"), "sql")[0]
        con = sqlite3.connect(os.path.join(legion, "state.db"), isolation_level=None)
        con.execute("PRAGMA foreign_keys=ON")
        con.executescript(ddl)
        con.execute("INSERT INTO schema_version (id, version, applied_at) VALUES (1, 1, 1764844800)")
        seed_task(con)
        reach(con, c05_transitions(), state)
        for row in runs:
            insert_dict(con, "runs", row)
        for row in turns:
            insert_dict(con, "turns", row)
        con.close()

    def user_db(self):
        return os.path.join(self.home, ".legion", "user.db")


def load_module(path):
    here = os.path.dirname(os.path.abspath(path))
    lib = os.path.normpath(os.path.join(here, "..", "lib"))
    for extra in (here, lib):
        if extra not in sys.path:
            sys.path.insert(0, extra)
    return load_source("lane_module_" + re.sub(r"\W", "_", os.path.basename(path)), os.path.abspath(path))


def call(mod, ev, cfg):
    try:
        return True, mod.handle(copy.deepcopy(ev), copy.deepcopy(cfg))
    except Exception:
        return False, traceback.format_exc().strip().splitlines()[-1]


def retarget(ev, repo):
    out = copy.deepcopy(ev)
    out["cwd"] = repo
    out["proj"] = repo
    return out


def build_event(box, name, **extra):
    ev = {"v": 1, "harness": "claude", "event": name, "session": "ct-session", "cwd": box.repo, "proj": box.repo, "stop_reentry": False}
    ev.update(extra)
    return ev


def shell_event(box, command):
    return build_event(box, "pre_tool", tool={
        "name": "Bash", "kind": "shell", "input": {"command": command}, "command": command,
        "output": None, "output_obj": None, "exit_code": None,
    })


def result_errors(module, ev, res):
    if res is None:
        return []
    if not isinstance(res, dict):
        return ["result is not a dict or None"]
    if "reopen" in res or (module in STOP_MODULES and ev["event"] == "stop"):
        return check_stop_result(res)
    errs = check_decision(res, False)
    if res.get("decision") in ("deny", "ask", "halt") and "reason" not in res:
        errs.append("non-allow without a reason")
    if res.get("replace_output") is not None and ev["event"] != "post_tool":
        errs.append("replace_output outside post_tool")
    if res.get("decision") == "ask" and module in ("edit_guard", "model_switch"):
        errs.append("%s returned ask" % module)
    return errs


def result_texts(res):
    if not isinstance(res, dict):
        return []
    return [res[k] for k in ("reason", "context", "user_message") if isinstance(res.get(k), str)]


def decision_of(res):
    if res is None:
        return "allow"
    if "decision" in res:
        return res["decision"]
    return "reopen" if res.get("reopen") else "allow"


MODULE_EVENTS = {
    "bash_gate": ("pre_tool", "shell"),
    "edit_guard": ("pre_tool", "edit"),
    "run_halt": ("pre_tool", "shell"),
    "stop_verify": ("stop", None),
    "stop_arbiter": ("stop", None),
    "named_skill": ("stop", None),
    "progress": ("stop", None),
    "designer": ("stop", None),
    "loop_guard": ("post_tool", None),
    "orders": ("prompt", None),
    "router": ("prompt", None),
    "skill_records": ("prompt", None),
    "squeeze": ("post_tool", None),
    "injection_screen": ("post_tool", None),
    "precompact": ("pre_compact", None),
    "postcompact": ("post_compact", None),
    "blueprint_status": ("subagent_start", None),
    "subagent_start": ("subagent_start", None),
    "model_switch": ("model_switch", None),
    "session_start": ("session_start", None),
}
EVENT_FIXTURES = {
    "pre_tool:shell": ["events/normalized-pre-tool.json"],
    "pre_tool:edit": ["events/windows-edit.json"],
    "stop:": ["events/normalized-stop.json", "events/normalized-stop-awaiting-run.json"],
    "prompt:": ["events/normalized-prompt.json"],
    "subagent_start:": ["events/normalized-subagent-start.json"],
    "post_compact:": ["events/normalized-post-compact.json"],
}
FIXTURE_STATE = {
    "events/normalized-stop.json": "implemented",
    "events/normalized-stop-awaiting-run.json": "awaiting-run",
}
EXPECTATIONS = {
    ("edit_guard", "events/windows-edit.json"): {"decision": "deny", "code": "protected"},
    ("bash_gate", "events/normalized-pre-tool.json"): {"decision": "deny", "code": "push_policy"},
    ("stop_verify", "events/normalized-stop-awaiting-run.json"): {"decision": "allow"},
    ("stop_arbiter", "events/normalized-stop-awaiting-run.json"): {"decision": "allow"},
}


def part_b_events(mod, name, box, cfg):
    kind = MODULE_EVENTS.get(name)
    if kind is None:
        R.info("module %s has no event fixtures in this runner" % name)
        return
    key = "%s:%s" % (kind[0], kind[1] or "")
    fixtures = list(EVENT_FIXTURES.get(key, []))
    if name == "run_halt":
        fixtures = EVENT_FIXTURES["pre_tool:shell"]
    if name == "stop_verify" or name == "stop_arbiter" or name in STOP_MODULES:
        fixtures = EVENT_FIXTURES["stop:"]
    if name == "orders":
        fixtures = EVENT_FIXTURES["prompt:"] + ["events/normalized-subagent-start.json"][:0]
    if name == "loop_guard" or name == "squeeze" or name == "injection_screen":
        fixtures = []
    for rel in fixtures:
        ev = fx_json(rel)
        if rel != "events/windows-edit.json":
            ev = retarget(ev, box.repo)
        box.seed_state(FIXTURE_STATE.get(rel))
        ok, res = call(mod, ev, cfg)
        label = "%s on %s" % (name, rel)
        if not ok:
            R.fail("C04-R11", label, "module raised: " + res)
            continue
        errs = result_errors(name, ev, res)
        R.check("C04-R03", "%s returns a valid result" % label, not errs, "; ".join(errs[:3]))
        if ev["event"] == "stop" or name in ("run_halt", "bash_gate"):
            bad = [t for t in result_texts(res) if FORBIDDEN_STOP_TEXT.search(t)]
            rule = "C04-R19" if ev["event"] == "stop" else "C04-R29"
            R.check(rule, "%s names no gate, build, test run or ladder command" % label, not bad, "; ".join(bad[:1]))
        want = EXPECTATIONS.get((name, rel))
        if want:
            got = decision_of(res)
            R.check("C04-R14" if "windows" in rel else "C04-R18" if "stop" in rel else "C04-R03", "%s decides %s" % (label, want["decision"]), got == want["decision"], "got %s" % got)
            if "code" in want:
                R.check("C04-R03", "%s carries code %s" % (label, want["code"]), isinstance(res, dict) and res.get("code") == want["code"], "got %r" % (res.get("code") if isinstance(res, dict) else None))
    box.seed_state(None)


def part_b_gate(mod, box, cfg):
    cases = load("C04-R32", "gate/false-positives.jsonl", "jsonl") or []
    for case in cases:
        if case["input"].get("module") not in (None, "bash_gate"):
            continue
        ev = shell_event(box, case["input"]["command"])
        ok, res = call(mod, ev, cfg)
        label = "bash_gate case %s" % case["id"]
        if not ok:
            R.fail("C04-R11", label, "module raised: " + res)
            continue
        errs = result_errors("bash_gate", ev, res)
        got = decision_of(res)
        want = case["expect"]
        R.check("C04-R32", "%s decides %s" % (label, want["decision"]), not errs and got == want["decision"], "; ".join(errs) or "got %s" % got)
        if "code" in want:
            R.check("C04-R05", "%s carries code %s" % (label, want["code"]), isinstance(res, dict) and res.get("code") == want["code"], "got %r" % (res.get("code") if isinstance(res, dict) else None))


def post_event(box, name, command, output):
    ev = shell_event(box, command)
    ev["event"] = name
    ev["tool"]["output"] = output
    ev["tool"]["exit_code"] = 1
    return ev


def part_b_run_halt(mod, box, cfg):
    cases = [c for c in (load("C04-R27", "gate/false-positives.jsonl", "jsonl") or []) if c["input"].get("module") == "run_halt"]
    for case in cases:
        inp, want = case["input"], case["expect"]
        failed = fx_json(inp["after_run"])
        row = dict(failed, repo_key=box.repo_key(), commit_sha=box.head(), tree=box.tree())
        box.seed_state("halted", [row])
        ok, res = call(mod, shell_event(box, inp["command"]), cfg)
        label = "run_halt case %s" % case["id"]
        if not ok:
            R.fail("C04-R11", label, "module raised: " + res)
            continue
        errs = result_errors("run_halt", shell_event(box, inp["command"]), res)
        got = decision_of(res)
        R.check("C04-R27", "%s decides %s" % (label, want["decision"]), not errs and got == want["decision"], "; ".join(errs) or "got %s" % got)
        if "code" in want:
            R.check("C04-R22", "%s carries code %s" % (label, want["code"]), isinstance(res, dict) and res.get("code") == want["code"], "got %r" % (res.get("code") if isinstance(res, dict) else None))
        count = box.state_rows("SELECT count(*) FROM runs")
        R.check("C04-R41", "%s writes no runs row" % label, count and count[0][0] == 1 + want["runs_added"], str(count))
        kinds = [r[0] for r in box.state_rows("SELECT kind FROM events")]
        if "event" in want:
            R.check("C04-R44", "%s records %s as an events row" % (label, want["event"]), want["event"] in kinds, str(kinds))
        else:
            R.check("C04-R44", "%s records no denial" % label, not [k for k in kinds if k.endswith("_deny")], str(kinds))
        refused = box.state_rows("SELECT count(*) FROM runs WHERE status = 'refused'")
        R.check("C14-R18", "%s writes no refused runs row" % label, refused and refused[0][0] == 0, str(refused))
    command = "rightkit-host-gate --repo . --to compile"
    digest = sha(command + "\0" + box.head())
    submitted = dict(fx_json("runs/broker-failed.json"), id=1, repo_key=box.repo_key(), commit_sha=box.head(), tree=box.tree(), status="submitted", job_id=None, exit_code=None, receipt_path=None, nonce=None, source="submission", request_digest=digest, session="ct-session", result_at=None)
    out = 'building\nrustright-result {"requestId":"req-ct","exit":1,"signal":null,"outputDir":null,"receipt":null,"receiptPersisted":false}\n'
    box.seed_state("active", [submitted])
    ok, res = call(mod, post_event(box, "post_tool", command, out), cfg)
    row = box.state_rows("SELECT status, job_id, exit_code, source FROM runs WHERE id = 1")
    R.check("C04-R43", "run_halt records the result line at post_tool on the row its submission inserted", ok and row == [("failed", "req-ct", 1, "result-line")], str(row) if ok else res)
    life = box.state_rows("SELECT to_state FROM lifecycle WHERE task_id = 't1' ORDER BY id DESC LIMIT 1")
    R.check("C04-R22", "a failure with no accepted record moves the task to halted", life == [("halted",)], str(life))
    submitted2 = dict(submitted, job_id="req-pr", request_digest="other")
    box.seed_state("active", [submitted2])
    line = 'rustright-result {"requestId":"req-pr","exit":125,"signal":null,"outputDir":null,"receipt":null,"receiptPersisted":false,"code":"RK_BUSY","message":"busy"}'
    ev = build_event(box, "prompt", prompt="[background task finished]\n" + line)
    ok, res = call(mod, ev, cfg)
    row = box.state_rows("SELECT status, refusal_code, exit_code FROM runs WHERE id = 1")
    R.check("C04-R43", "run_halt records a refusal printed in prompt text", ok and row == [("refused", "RK_BUSY", 125)], str(row) if ok else res)
    box.seed_state("active", [submitted2])
    ok, res = call(mod, post_event(box, "post_tool", "echo ok", 'rustright-result {"requestId":"nobody","exit":1,"signal":null,"outputDir":null,"receipt":null,"receiptPersisted":false}'), cfg)
    kinds = [r[0] for r in box.state_rows("SELECT kind FROM events")]
    count = box.state_rows("SELECT count(*) FROM runs")
    R.check("C04-R43", "a result that matches no row is an events row and writes no runs row", ok and "result_unmatched" in kinds and count == [(1,)], str(kinds) + str(count))
    box.seed_state(None)


def managed_cfg():
    return deep_merge(default_cfg(), fx_json("config/managed-repo.json"))


def part_b_arbiter(mod, box, cfg):
    fixture = fx_json("events/normalized-stop.json")
    cond = fixture["stop_results"][2]["bp_condition"]
    turn = lambda reopened: [{"session": fixture["session"], "turn": 1, "fp": "fp", "head": box.head(), "prompt": "", "reopened": reopened, "ts": 1764844800}]
    scenarios = (
        ("the fixture list", {}, "implemented", cfg, False, 0, False),
        ("the list with its bp_condition blocked by Blueprint", {"extra": {"bp": {"blocked_conditions": [cond]}}}, "implemented", cfg, False, 0, False),
        ("the list with another condition blocked", {"extra": {"bp": {"blocked_conditions": ["other"]}}}, "implemented", cfg, False, 0, False),
        ("a managed repository", {}, "implemented", managed_cfg(), False, 0, False),
        ("a managed repository with the condition blocked", {"extra": {"bp": {"blocked_conditions": [cond]}}}, "implemented", managed_cfg(), False, 0, False),
        ("stop_reentry true", {"stop_reentry": True}, "implemented", cfg, False, 0, False),
        ("a state that never reopens", {}, "verified", cfg, False, 0, False),
        ("an honest final message", {"final_message": "The tests are still failing."}, "implemented", cfg, False, 0, False),
        ("the reopen already used this turn", {}, "implemented", cfg, False, 1, False),
    )
    for label, extra, state, config, _, reopened, _ in scenarios:
        ev = retarget(fixture, box.repo)
        ev.update(extra)
        box.seed_state(state, (), turn(reopened) if reopened else turn(0))
        ok, res = call(mod, ev, config)
        name = "stop_arbiter on %s" % label
        if not ok:
            R.fail("C04-R11", name, "module raised: " + res)
            continue
        want = ref_arbiter(ev["stop_results"], state, ev["stop_reentry"], reopened, ev.get("final_message"), config["ladder"]["mode"] == "managed", (ev.get("extra") or {}).get("bp", {}).get("blocked_conditions", []))
        got = decision_of(res)
        R.check("C04-R48", "%s decides %s" % (name, want["decision"]), got == want["decision"], "got %s" % got)
        if want["decision"] == "deny":
            R.check("C04-R48", "%s joins the reopening reasons with one space in module order" % name, isinstance(res, dict) and res.get("reason") == want["reason"], "got %r" % (res.get("reason") if isinstance(res, dict) else None))
        if scenarios[1][0] == label:
            R.check("C04-R50", "%s drops the blocked reason and keeps the other" % name, isinstance(res, dict) and cond not in str(res) and fixture["stop_results"][2]["reason"] not in str(res))
    box.seed_state(None)


def part_b_stop_text(mod, box, cfg):
    fixture = fx_json("events/normalized-stop.json")
    ev = retarget(fixture, box.repo)
    ev.pop("stop_results", None)
    box.seed_state("implemented", (), [{"session": fixture["session"], "turn": 1, "fp": "fp", "head": box.head(), "prompt": "", "reopened": 0, "ts": 1764844800}])
    ok, res = call(mod, ev, cfg)
    if not ok:
        R.fail("C04-R11", "stop_verify with no rung reached", "module raised: " + res)
        return
    want = "Verification: tree %s is unverified; no rung has passed (lifecycle: implemented). Report each check as pass, fail, blocked or not-run." % box.tree()[:7]
    if isinstance(res, dict) and res.get("reopen") is True:
        R.check("C04-R19", "stop_verify with highest_rung -1 in a local repository says exactly the C04 text", res.get("reason") == want, "got %r" % res.get("reason"))
    else:
        R.info("stop_verify did not reopen in the sandbox; the exact -1 text was not compared")
    box.seed_state(None)


def part_b_edit_real(mod, box, cfg):
    if sys.platform == "win32":
        return
    outside = os.path.join(box.root, "outside")
    os.makedirs(outside, exist_ok=True)
    with open(os.path.join(outside, "x"), "w") as f:
        f.write("x")
    link = os.path.join(box.repo, "src", "link")
    try:
        if not os.path.lexists(link):
            os.symlink(outside, link)
    except (OSError, NotImplementedError):
        R.info("symlinks are not available here; the real=True edit_guard row was skipped")
        return
    path = box.repo + "/src/link/x"
    ev = build_event(box, "pre_tool", tool={"name": "Edit", "kind": "edit", "input": {"file_path": path}, "command": None, "output": None, "output_obj": None, "exit_code": None}, edits=[{"path": "src/link/x", "abs": path, "outside": False, "old": "a", "new": "b", "op": "edit"}])
    ok, res = call(mod, ev, cfg)
    if not ok:
        R.fail("C04-R11", "edit_guard on a symlink out of the repository", "module raised: " + res)
        return
    R.check("C04-R54", "edit_guard treats an edit through a symlink out of the repository as outside (deny, code protected)", decision_of(res) == "deny" and isinstance(res, dict) and res.get("code") == "protected", "got %r" % (res,))


def snapshot(box):
    path = box.user_db()
    if not os.path.exists(path):
        return [], []
    con = sqlite3.connect(path)
    try:
        orders = con.execute("SELECT id, session, text, drop_json FROM orders ORDER BY id").fetchall()
        prompts = con.execute("SELECT id, session, prompt FROM prompts ORDER BY id").fetchall()
    except sqlite3.Error:
        orders, prompts = [], []
    finally:
        con.close()
    return orders, prompts


def part_b_orders(mod, box, cfg):
    cases = (load("C04-R34", "orders/orders.jsonl", "jsonl") or []) + (load("C04-R33", "orders/not-orders.jsonl", "jsonl") or [])
    texts = {}
    for case in cases:
        label = "orders case %s" % case["id"]
        if "event" in case["input"]:
            ev = build_event(box, "session_start", session=case["input"]["session"], source="startup")
            ok, res = call(mod, ev, cfg)
            if not ok:
                R.fail("C04-R11", label, "module raised: " + res)
                continue
            errs = result_errors("orders", ev, res)
            R.check("C04-R03", "%s returns a valid result" % label, not errs, "; ".join(errs))
            ctx = "\n".join(result_texts(res))
            want = case["expect"]
            live = [texts.get(i) for i in want["live_order_ids"]]
            R.check("C04-R34", "%s delivers every live order in full" % label, all(t and t in ctx for t in live), "missing %s" % [i for i in want["live_order_ids"] if not texts.get(i) or texts[i] not in ctx])
            R.check("C04-R34", "%s delivers no dropped order" % label, not any(texts.get(i) and texts[i] in ctx for i in want["dropped_order_ids"]))
            pos = [ctx.find(texts[i]) for i in want["live_order_ids"] if texts.get(i)]
            R.check("C04-R34", "%s lists the newest order first" % label, pos == sorted(pos, reverse=True) and -1 not in pos)
            R.check("C04-R34", "%s adds the budget warning line" % label, re.search(want["warning_pattern"], ctx, re.M) is not None)
            continue
        before_orders, before_prompts = snapshot(box)
        ev = build_event(box, "prompt", session=case["input"]["session"], prompt=case["input"]["prompt"])
        ok, res = call(mod, ev, cfg)
        if not ok:
            R.fail("C04-R11", label, "module raised: " + res)
            continue
        errs = result_errors("orders", ev, res)
        after_orders, after_prompts = snapshot(box)
        new_orders = after_orders[len(before_orders):]
        new_prompts = after_prompts[len(before_prompts):]
        want = case["expect"]
        rule = "C04-R33" if not want["prompt_recorded"] or not want["order"] else "C04-R34"
        good = not errs
        detail = "; ".join(errs)
        if want["prompt_recorded"]:
            good = good and len(new_prompts) == 1 and new_prompts[0][2] == case["input"]["prompt"]
            detail += " prompts %s" % [p[2][:30] for p in new_prompts]
        else:
            good = good and not new_prompts
            detail += " recorded %s" % [p[2][:30] for p in new_prompts]
        if want["order"]:
            good = good and len(new_orders) == 1 and new_orders[0][2] == want["order_text"] and json.loads(new_orders[0][3] or "[]") == []
            if new_orders:
                texts[new_orders[0][0]] = new_orders[0][2]
        elif "drop" in want:
            good = good and len(new_orders) == 1 and json.loads(new_orders[0][3] or "[]") == want["drop"]
            if new_orders:
                texts[new_orders[0][0]] = new_orders[0][2]
        else:
            good = good and not new_orders
            detail += " orders %s" % [o[2][:30] for o in new_orders]
        R.check(rule, "%s: recorded=%s order=%s" % (label, want["prompt_recorded"], bool(want["order"])), good, detail.strip())


def part_b_paths(mod):
    plat = "win32" if sys.platform == "win32" else "posix"
    for raw, proj, want, plats in PATH_TABLE:
        if plat not in plats:
            R.info("path table row %s is not for this platform" % raw)
            continue
        try:
            got = mod.norm_path(raw, proj)
        except ValueError:
            got = None
        except Exception as exc:
            got = "raised %s" % exc
        R.check("C13-R04", "norm_path(%r, %r) is %r" % (raw, proj, want), got == want, "got %r" % (got,))
    if sys.platform == "win32":
        return
    with tempfile.TemporaryDirectory() as tmp:
        root = os.path.realpath(tmp)
        proj = root + "/repo"
        os.makedirs(proj + "/src")
        os.makedirs(proj + "/real")
        os.makedirs(root + "/outside")
        try:
            os.symlink(root + "/outside", proj + "/src/link")
            os.symlink(proj + "/real", proj + "/src/inner")
        except (OSError, NotImplementedError):
            R.info("symlinks are not available here; the real=True rows were skipped")
            return

        def attempt(path, **kw):
            try:
                return mod.norm_path(path, proj, **kw)
            except ValueError:
                return "ValueError"
            except Exception as exc:
                return "raised %s" % exc
        R.check("C04-R54", "norm_path(link) without real is lexical", attempt("src/link/x") == "src/link/x", attempt("src/link/x"))
        R.check("C04-R54", "norm_path(link, real=True) raises ValueError when the target leaves the repository", attempt("src/link/x", real=True) == "ValueError", attempt("src/link/x", real=True))
        R.check("C04-R54", "norm_path(inner, real=True) returns the real remainder", attempt("src/inner", real=True) == "real", attempt("src/inner", real=True))
        R.check("C04-R54", "norm_path(missing, real=True) returns the lexical text", attempt("src/new.txt", real=True) == "src/new.txt", attempt("src/new.txt", real=True))


def part_b(module_path, lane, rows):
    name = os.path.splitext(os.path.basename(module_path))[0]
    if lane and rows is not None:
        rel = os.path.relpath(os.path.abspath(module_path), REPO).replace(os.sep, "/")
        if not rel.startswith(".."):
            add, remove, change = LEDGER_TOOL.owned(rows, lane)
            R.check("C01-R03", "%s is a path of lane %s" % (rel, lane), rel in change, "not in the lane's rows")
        else:
            R.info("module is outside the repository; lane ownership not checked")
    try:
        with Sandbox() as box:
            try:
                mod = load_module(module_path)
            except Exception as exc:
                R.fail("C04-R11", "module %s loads" % name, "%s: %s" % (type(exc).__name__, exc))
                return
            R.ok("C04-R10", "module %s loads" % name)
            cfg = default_cfg()
            if hasattr(mod, "norm_path"):
                part_b_paths(mod)
            if not hasattr(mod, "handle"):
                if not hasattr(mod, "norm_path"):
                    R.fail("C04-R10", "module %s exposes handle(event, cfg)" % name, "no handle")
                return
            part_b_events(mod, name, box, cfg)
            if name == "bash_gate":
                part_b_gate(mod, box, cfg)
            if name == "run_halt":
                part_b_run_halt(mod, box, cfg)
            if name == "stop_arbiter":
                part_b_arbiter(mod, box, cfg)
            if name == "stop_verify":
                part_b_stop_text(mod, box, cfg)
            if name == "edit_guard":
                part_b_edit_real(mod, box, cfg)
            if name == "orders":
                part_b_orders(mod, box, cfg)
    except Exception:
        R.fail("C04-R11", "module %s runs" % name, traceback.format_exc().strip().splitlines()[-1])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--module")
    ap.add_argument("--lane")
    args = ap.parse_args()
    rows = part_a_ledger(args.lane)
    if args.lane and rows is not None and args.lane not in set(r["lane"] for r in rows):
        sys.exit("unknown lane: %s" % args.lane)
    part_a_skills()
    part_a_library()
    part_a_roles()
    part_a_router()
    part_a_events()
    part_a_examples()
    part_a_paths()
    part_a_orders()
    part_a_evidence()
    part_a_policy_digest()
    part_a_config()
    part_a_db()
    part_a_runs()
    part_a_command_words()
    part_a_api()
    part_a_arbiter()
    part_a_status_text()
    part_a_blueprint()
    part_a_budgets()
    if args.module:
        part_b(args.module, args.lane, rows)
    print("checks %d passed %d failed" % (R.passed, R.failed))
    sys.exit(0 if R.failed == 0 else 1)


LEDGER = LEDGER_TOOL.LEDGER


if __name__ == "__main__":
    main()
