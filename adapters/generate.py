#!/usr/bin/env python3
import argparse
import importlib.util
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(HERE)
TEMPLATES = os.path.join(HERE, "templates")

CARD_SECTIONS = ("Identity", "Authority", "Triggers", "Method", "Output contract")
KIND_OF_ROLE = {"council": "workflow", "sentry": "workflow", "arcane": "module", "guard": "module"}
HARNESS_AGENT_STEMS = (
    "alchemist", "alchemist-specialist", "council-seat", "oracle", "oracle-light", "scout", "sage", "sentry",
)
SCHEMA_ROLE_KEYS = (
    "schema", "id", "kind", "revision", "name", "summary", "lifecycle", "modes", "extendable", "extends", "locked",
    "verification", "model_requirements", "tools", "isolation", "triggers", "can", "cannot", "escalation",
    "output_words", "required_skills", "conditional_skills", "projection",
)
MODEL_REQ_KEYS = ("reasoning", "tier", "vision", "context_tokens", "tool_schema")
TIERS = ("frontier-judgment", "balanced-executor", "mechanical-cheap", "deliberation")
TOOL_CLASSES = ("read", "search", "edit", "shell", "git_read", "git_write", "web", "delegate")
TOOL_SCHEMAS = ("basic", "standard", "advanced")
ISOLATIONS = ("none", "fresh-context", "seat")
LIFECYCLES = ("task", "persistent", "both")
VERIFY_TOKENS = ("independent-review", "evidence-before-completion", "scope-bound", "risk-gate")
LOCKED = ["doctrine", "verification", "required_skills", "ceiling"]
CLAUSE_RE = re.compile(
    r"^(intent=(design|do)|risk(=|>=)L[0-3]|domain=(engineering|design|writing|research|marketing|operations|other)"
    r"|critical_path=(true|false)|failure=(true|false))$"
)
VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")

CLAUDE_TOOL_NAMES = {
    "read": ["Read"], "search": ["Grep", "Glob"], "edit": ["Edit", "Write"], "shell": ["Bash"],
    "git_read": ["Bash"], "git_write": ["Bash"], "web": ["WebFetch", "WebSearch"], "delegate": ["Agent"],
}


def load_claude_models():
    with open(os.path.join(REPO, "src", "config", "model-tiers.json"), encoding="utf-8") as f:
        tiers = json.load(f)["tiers"]
    missing = [t for t in TIERS if not isinstance(tiers.get(t, {}).get("hosts", {}).get("claude-code"), str)]
    if missing:
        sys.exit("src/config/model-tiers.json names no claude-code model for: " + ", ".join(missing))
    return {t: tiers[t]["hosts"]["claude-code"] for t in TIERS}


CLAUDE_MODEL_ALIAS = load_claude_models()
LIGHT_MODE_TIER = {"frontier-judgment": "balanced-executor", "deliberation": "balanced-executor"}
CODEX_EFFORT = {0: "low", 1: "low", 2: "medium", 3: "high"}

HOST_RULES_WRITE = (
    "Edit only the files the task names. Run no builds, tests, installs, generators or re-pins; "
    "the integration owner checks after each group. A failing test is reported, never changed. "
    "Make no commits, pushes or merges. Do not coordinate with other workers. "
    "Report changed paths and blockers."
)
HOST_RULES_READ = (
    "Read only. Run no builds, tests, installs or generators. Make no commits, pushes or merges."
)
AGENT_BUDGET = 2048
CARD_BODY_BUDGET = 1536
SOUL_BUDGET = 1024

CODEX_README = """# Codex plugin boundary

The Legion plugin for Codex carries the ten agent commands in `skills/` and the hooks in `core/hooks/codex.json`.
It starts no server and no background process.

Install the library skills and the generated agents with `lg-install codex --skills --agents`. Codex skips plugin
hooks until the user trusts the current hook definition in `/hooks`, and a changed definition needs trust again.

Codex has no `ask` answer. A command that needs approval is denied, and the user grants it from their own terminal
with `lg-guard approve`. The hook events and their matchers are in `contracts/C04-hook-protocol.md`.
"""


class GenerateError(Exception):
    def __init__(self, errors):
        Exception.__init__(self, "\n".join(errors))
        self.errors = errors


def load_manifest_module():
    path = os.path.join(REPO, "tools", "library", "manifest.py")
    spec = importlib.util.spec_from_file_location("legion_library_manifest", path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


M = load_manifest_module()


def is_int(x):
    return isinstance(x, int) and not isinstance(x, bool)


def read_norm(path):
    with open(path, "rb") as f:
        return M.normalize(f.read())


def section_text(text, title):
    m = re.search(r"^## " + re.escape(title) + r"\s*$", text, re.M)
    if not m:
        return None
    rest = text[m.end():]
    nxt = re.search(r"^## ", rest, re.M)
    return (rest[:nxt.start()] if nxt else rest).strip()


def flow_list(items):
    return "[" + ", ".join(items) + "]"


def scalar_safe(text):
    return (
        isinstance(text, str) and bool(text) and ": " not in text and " #" not in text
        and not text.endswith(":") and text[0] not in "\"'[" and "\n" not in text
    )


def item_safe(text):
    return scalar_safe(text) and "," not in text and "]" not in text


def read_role(root, name, errors):
    base = os.path.join(root, "roster", name)
    out = {"name": name, "files": [], "fm": None, "soul": "", "doctrine": ""}
    texts = {}
    for role, fname in (("agent", "agent.yaml"), ("soul", "SOUL.md"), ("doctrine", "DOCTRINE.md")):
        path = os.path.join(base, fname)
        rel = "roster/%s/%s" % (name, fname)
        if not os.path.isfile(path) or os.path.islink(path):
            errors.append("C03-R01 %s is missing" % rel)
            continue
        data = read_norm(path)
        texts[role] = data.decode("utf-8")
        out["files"].append({"role": role, "path": rel, "sha256": M.sha_hex(data), "size": len(data)})
    if len(out["files"]) != 3:
        return None
    try:
        out["fm"] = M.parse_yaml(texts["agent"])
    except ValueError as exc:
        errors.append("C03-R02 roster/%s/agent.yaml does not parse: %s" % (name, exc))
        return None
    out["soul"] = texts["soul"]
    out["doctrine"] = texts["doctrine"]
    out["digest"] = M.files_digest(out["files"])
    return out


def when_ok(s):
    return isinstance(s, str) and bool(s) and all(CLAUSE_RE.match(c) for c in s.split(" and "))


def validate_role(r, errors):
    name, fm = r["name"], r["fm"]

    def err(rule, msg):
        errors.append("%s roster/%s: %s" % (rule, name, msg))

    for key in SCHEMA_ROLE_KEYS:
        if key not in fm:
            err("C03-R02", "missing key %s" % key)
    for key in fm:
        if key not in SCHEMA_ROLE_KEYS:
            err("C03-R02", "unknown key %s" % key)
    if fm.get("schema") != 3 or not is_int(fm.get("schema")):
        err("C03-R02", "schema is not 3")
    if fm.get("id") != "legion:" + name:
        err("C03-R01", "id %r is not legion:%s" % (fm.get("id"), name))
    expect_kind = KIND_OF_ROLE.get(name, "agent")
    if fm.get("kind") != expect_kind:
        err("C03-R09", "kind %r, expected %r" % (fm.get("kind"), expect_kind))
    if not is_int(fm.get("revision")) or fm.get("revision", 0) < 1:
        err("C03-R02", "revision is not an integer of at least 1")
    for key, limit in (("name", 60), ("summary", 200)):
        val = fm.get(key)
        if not isinstance(val, str) or not val or len(val) > limit:
            err("C03-R02", "%s is not a string of at most %d characters" % (key, limit))
    if not scalar_safe(fm.get("summary")):
        err("C03-R15", "summary cannot be written as a card frontmatter scalar")
    if fm.get("lifecycle") not in LIFECYCLES:
        err("C03-R02", "lifecycle %r" % (fm.get("lifecycle"),))
    expect_modes = ["light", "deep"] if name == "oracle" else []
    if fm.get("modes") != expect_modes:
        err("C03-R08", "modes %r, expected %r" % (fm.get("modes"), expect_modes))
    if fm.get("extendable") is not (expect_kind == "agent"):
        err("C03-R12", "extendable is not %r" % (expect_kind == "agent",))
    if fm.get("extends") is not None:
        err("C03-R12", "a catalog role extends nothing")
    if fm.get("locked") != (LOCKED if expect_kind == "agent" else []):
        err("C03-R12", "locked is not the fixed value")
    ver = fm.get("verification")
    if not (isinstance(ver, list) and all(x in VERIFY_TOKENS for x in ver)):
        err("C03-R02", "verification has a token outside the vocabulary")
    mr = fm.get("model_requirements")
    if not isinstance(mr, dict) or set(mr) != set(MODEL_REQ_KEYS):
        err("C03-R02", "model_requirements has the wrong keys")
    else:
        if not is_int(mr["reasoning"]) or not 0 <= mr["reasoning"] <= 3:
            err("C03-R02", "reasoning is not 0 to 3")
        if mr["tier"] not in TIERS:
            err("C03-R03", "tier %r is not a capability tier" % (mr["tier"],))
        if not isinstance(mr["vision"], bool):
            err("C03-R02", "vision is not a boolean")
        if not is_int(mr["context_tokens"]) or mr["context_tokens"] < 1:
            err("C03-R02", "context_tokens is not a positive integer")
        if mr["tool_schema"] not in TOOL_SCHEMAS:
            err("C03-R02", "tool_schema %r" % (mr["tool_schema"],))
    tools = fm.get("tools")
    if not (isinstance(tools, list) and all(x in TOOL_CLASSES for x in tools)):
        err("C03-R02", "tools has a class outside the list")
    if fm.get("isolation") not in ISOLATIONS:
        err("C03-R02", "isolation %r" % (fm.get("isolation"),))
    for key in ("triggers", "can", "cannot"):
        val = fm.get(key)
        if not (isinstance(val, list) and val and all(item_safe(x) for x in val)):
            err("C03-R15", "%s is not a list of strings the card can write" % key)
    esc = fm.get("escalation")
    if not (isinstance(esc, dict) and set(esc) == set(("max_rounds", "requires_new_evidence"))
            and esc.get("max_rounds") == 1 and is_int(esc.get("max_rounds")) and esc.get("requires_new_evidence") is True):
        err("C03-R06", "escalation is not the fixed value")
    if not is_int(fm.get("output_words")) or fm.get("output_words", 0) < 1:
        err("C03-R02", "output_words is not a positive integer")
    proj = fm.get("projection")
    if not (isinstance(proj, dict) and set(proj) == set(("harness_agents",))
            and isinstance(proj.get("harness_agents"), list)
            and all(isinstance(x, str) for x in proj["harness_agents"])):
        err("C03-R09", "projection is not {harness_agents: [...]}")
    elif expect_kind == "module" and proj["harness_agents"]:
        err("C03-R09", "a module projects as a harness agent")
    for key in ("required_skills", "conditional_skills"):
        val = fm.get(key)
        if not isinstance(val, dict):
            err("C03-R11", "%s is not a map" % key)
    required = fm.get("required_skills")
    for sid, ver in required.items() if isinstance(required, dict) else []:
        if not (isinstance(ver, str) and VERSION_RE.match(ver)):
            err("C03-R11", "required skill %s has version %r" % (sid, ver))
        if isinstance(fm.get("conditional_skills"), dict) and sid in fm["conditional_skills"]:
            err("C03-R11", "%s is both required and conditional" % sid)
    if expect_kind == "module" and (fm.get("required_skills") or fm.get("conditional_skills")):
        err("C03-R11", "a module has no skills")
    for sid, spec in (fm.get("conditional_skills") or {}).items() if isinstance(fm.get("conditional_skills"), dict) else []:
        if not (isinstance(spec, dict) and set(spec) == set(("version", "when")) and when_ok(spec.get("when"))
                and isinstance(spec.get("version"), str) and VERSION_RE.match(spec["version"])):
            err("C03-R11", "conditional skill %s is not {version, when}" % sid)
    heads = re.findall(r"^## (.+?)\s*$", r["soul"], re.M)
    if heads != ["Identity", "Voice", "Boundaries"]:
        err("C03-R13", "SOUL.md sections %r" % (heads,))
    if len(r["soul"].encode("utf-8")) > SOUL_BUDGET:
        err("C03-R13", "SOUL.md is over %d bytes" % SOUL_BUDGET)
    heads = re.findall(r"^## (.+?)\s*$", r["doctrine"], re.M)
    if heads[:2] != ["Method", "Output contract"]:
        err("C03-R14", "DOCTRINE.md sections start %r" % (heads[:2],))
    m = re.search(r"\b([0-9]+)\s+words\b", section_text(r["doctrine"], "Output contract") or "")
    if not m or int(m.group(1)) != fm.get("output_words"):
        err("C03-R14", "the word cap of the output contract differs from output_words")
    for part, title in (("soul", "Identity"), ("doctrine", "Method"), ("doctrine", "Output contract")):
        if not section_text(r[part], title):
            err("C03-R13" if part == "soul" else "C03-R14", "section %s is empty" % title)


def resolve_tools(classes):
    out = []
    for cls in classes:
        for tool in CLAUDE_TOOL_NAMES[cls]:
            if tool not in out:
                out.append(tool)
    return out


def card_front(r):
    fm = r["fm"]
    return [
        "name: " + r["name"],
        "kind: " + fm["kind"],
        "summary: " + fm["summary"],
        "model: " + fm["model_requirements"]["tier"],
        "tools: " + flow_list(resolve_tools(fm["tools"])),
        "isolation: " + fm["isolation"],
        "modes: " + flow_list(fm["modes"]),
        "triggers: " + flow_list(fm["triggers"]),
        "can: " + flow_list(fm["can"]),
        "cannot: " + flow_list(fm["cannot"]),
        "escalation:",
        "  max_rounds: 1",
        "  requires_new_evidence: true",
    ]


def card_body(r):
    fm = r["fm"]
    sections = [
        "## Identity\n" + section_text(r["soul"], "Identity"),
        "## Authority\nCan: " + "; ".join(fm["can"]) + ". Cannot: " + "; ".join(fm["cannot"]) + ".",
        "## Triggers\nAttach when: " + "; ".join(fm["triggers"]) + ".",
        "## Method\n" + section_text(r["doctrine"], "Method"),
        "## Output contract\n" + section_text(r["doctrine"], "Output contract"),
    ]
    return "\n\n".join(sections) + "\n"


def render_card(r):
    return "---\n" + "\n".join(card_front(r)) + "\n---\n" + card_body(r)


def mode_for(stem, r):
    modes = r["fm"]["modes"]
    if not modes:
        return None
    for m in modes[:-1]:
        if stem == "%s-%s" % (r["name"], m):
            return m
    if stem == r["name"]:
        return modes[-1]
    return None


def tier_for(r, mode):
    tier = r["fm"]["model_requirements"]["tier"]
    if mode == "light":
        return LIGHT_MODE_TIER.get(tier, tier)
    return tier


def host_rules(r, mode):
    lines = []
    if mode:
        lines.append("Mode: %s." % mode)
    lines.append(HOST_RULES_WRITE if "edit" in r["fm"]["tools"] else HOST_RULES_READ)
    return "\n".join(lines)


def instructions(r, mode):
    return card_body(r) + "\n## Host rules\n" + host_rules(r, mode) + "\n"


def description_for(r, mode):
    text = r["fm"]["summary"]
    if mode:
        text += " Mode: %s." % mode
    return text


def render_claude_agent(r, stem, mode):
    front = [
        "---",
        "name: " + stem,
        "description: " + json.dumps(description_for(r, mode), ensure_ascii=False),
        "tools: " + ", ".join(resolve_tools(r["fm"]["tools"])),
        "model: " + CLAUDE_MODEL_ALIAS[tier_for(r, mode)],
        "---",
    ]
    return "\n".join(front) + "\n" + instructions(r, mode)


def toml_multiline(text):
    if "'''" not in text:
        return "'''\n" + text + "'''"
    return json.dumps(text, ensure_ascii=False)


def render_codex_agent(r, stem, mode):
    sandbox = "workspace-write" if "edit" in r["fm"]["tools"] else "read-only"
    lines = [
        "name = " + json.dumps(stem),
        "description = " + json.dumps(description_for(r, mode), ensure_ascii=False),
        "sandbox_mode = " + json.dumps(sandbox),
        "model_reasoning_effort = " + json.dumps(CODEX_EFFORT[r["fm"]["model_requirements"]["reasoning"]]),
        "developer_instructions = " + toml_multiline(instructions(r, mode)),
    ]
    return "\n".join(lines) + "\n"


def catalog_manifest(roles, version):
    entries = []
    for r in roles:
        entries.append({
            "id": r["fm"]["id"],
            "kind": r["fm"]["kind"],
            "revision": r["fm"]["revision"],
            "digest": r["digest"],
            "modes": r["fm"]["modes"],
            "files": r["files"],
        })
    entries.sort(key=lambda e: e["id"])
    return {
        "schema": 1,
        "package": {
            "kind": "agent-catalog",
            "name": "legion-agents",
            "version": version,
            "source_commit": None,
            "stand_in": "rightkit-schema-3",
        },
        "compat": {"manifest_schema": 1, "min_host_schema": None},
        "entries": entries,
    }


def check_revisions(prev, new, errors):
    old = dict((e["id"], e) for e in prev.get("entries") or [])
    for e in new["entries"]:
        o = old.get(e["id"])
        if o is None:
            continue
        if e["revision"] < o["revision"]:
            errors.append("C03-R16 %s: revision is lowered from %s to %s" % (e["id"], o["revision"], e["revision"]))
        if e["revision"] == o["revision"] and e["digest"] != o["digest"]:
            errors.append("C03-R16 %s: the files changed and the revision is still %s; raise revision in agent.yaml" % (
                e["id"], e["revision"]))


LIBRARY_SOURCE = "bogusyogi/pulse membrane/skill-library"
LOCK_REL = "adapters/plugin/library.lock.json"


def library_lock(library, library_bytes):
    return {
        "schema": 2,
        "kind": library["package"]["kind"],
        "name": library["package"]["name"],
        "source": LIBRARY_SOURCE,
        "library_version": library["package"]["version"],
        "manifest_sha256": M.sha_hex(library_bytes),
        "skills": len(library["skills"]),
        "entries": [
            {"id": s["id"], "version": s["version"], "digest": s["digest"], "domain": s["domain"], "path": s["path"]}
            for s in library["skills"]
        ],
    }


def product_version(root, fallback):
    path = os.path.join(root, "release", "version.json")
    if not os.path.isfile(path):
        return fallback
    with open(path, encoding="utf-8") as handle:
        version = json.load(handle).get("version")
    if not (isinstance(version, str) and VERSION_RE.match(version)):
        raise GenerateError(["release/version.json carries no version"])
    return version


def library_view(root, library_root=None):
    """The skill library as Legion sees it: (entries, version, lock bytes or None, manifest bytes or None, warnings).

    A tree that holds `library/` is read directly (a fixture, or the library's own source). `library_root` names the
    library's source elsewhere and re-pins the lock from it. Otherwise the committed lock is the only input: Legion
    does not carry the library.
    """
    source = library_root or root
    folder = os.path.join(source, "library")
    carried = os.path.isdir(folder) and (library_root is not None or not os.path.isfile(os.path.join(folder, ".projection.json")))
    if carried:
        try:
            library, warnings = M.build_manifest(source)
        except M.ManifestError as exc:
            raise GenerateError(exc.errors)
        data = current_bytes(source, "library/manifest.json") if library_root else None
        if library_root:
            if data is None:
                raise GenerateError(["C02-R10 %s has no library/manifest.json" % M.slash(source)])
            library = json.loads(data.decode("utf-8"))
            errors = []
            M.scan_commands(root, errors, dict((s["id"], s["path"]) for s in library["skills"]))
            if errors:
                raise GenerateError(sorted(set(errors)))
        else:
            data = M.render(library)
        lock = json_bytes(library_lock(library, data))
        entries = json.loads(lock.decode("utf-8"))["entries"]
        return entries, library["package"]["version"], lock, (None if library_root else data), warnings
    data = current_bytes(root, LOCK_REL)
    try:
        lock = json.loads(data.decode("utf-8")) if data else None
    except ValueError:
        lock = None
    if not isinstance(lock, dict) or lock.get("schema") != 2 or not isinstance(lock.get("entries"), list):
        raise GenerateError(["C02-R10 %s is missing or not a schema 2 lock; pin it with --library <library source>" % LOCK_REL])
    errors = []
    M.scan_commands(root, errors, dict((e["id"], e["path"]) for e in lock["entries"]))
    if errors:
        raise GenerateError(sorted(set(errors)))
    return lock["entries"], M.release_version(root), None, None, []


def json_bytes(obj):
    return (json.dumps(obj, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def fill(node, values):
    if isinstance(node, str):
        m = re.fullmatch(r"@([A-Z_]+)@", node)
        if m and m.group(1) in values:
            return values[m.group(1)]
        for key, val in values.items():
            if isinstance(val, str):
                node = node.replace("@%s@" % key, val)
        return node
    if isinstance(node, list):
        return [fill(x, values) for x in node]
    if isinstance(node, dict):
        return dict((k, fill(v, values)) for k, v in node.items())
    return node


def load_template(name):
    with open(os.path.join(TEMPLATES, name), "rb") as f:
        return json.loads(M.normalize(f.read()).decode("utf-8"))


def command_names(root):
    base = os.path.join(root, "skills")
    out = []
    for name in M.COMMANDS:
        if os.path.isfile(os.path.join(base, name, "SKILL.md")):
            out.append(name)
    return out


def generate(root, previous_catalog=None, library_root=None):
    errors = []
    roles = []
    for name in M.ROLE_NAMES:
        r = read_role(root, name, errors)
        if r is not None:
            validate_role(r, errors)
            roles.append(r)
    if errors:
        raise GenerateError(sorted(set(errors)))
    stems = {}
    for r in roles:
        for stem in r["fm"]["projection"]["harness_agents"]:
            if stem in stems:
                errors.append("C03-R09 harness agent %s is projected by two roles" % stem)
            stems[stem] = r
    if sorted(stems) != sorted(HARNESS_AGENT_STEMS):
        errors.append("C03-R09 harness agents are %s, expected %s" % (sorted(stems), sorted(HARNESS_AGENT_STEMS)))
    if errors:
        raise GenerateError(sorted(set(errors)))
    entries, version, lock_bytes, library_bytes, warnings = library_view(root, library_root)
    version = product_version(root, version)
    outputs = {}
    for r in roles:
        card = render_card(r)
        size = len(card_body(r).encode("utf-8"))
        if size > CARD_BODY_BUDGET:
            errors.append("C03-R04 adapters/cards/%s.md: body %d bytes, limit %d" % (r["name"], size, CARD_BODY_BUDGET))
        outputs["adapters/cards/%s.md" % r["name"]] = card.encode("utf-8")
    for stem in sorted(stems):
        r = stems[stem]
        mode = mode_for(stem, r)
        if r["fm"]["modes"] and mode is None:
            errors.append("C03-R08 harness agent %s has no mode of %s" % (stem, r["name"]))
            continue
        claude = render_claude_agent(r, stem, mode).encode("utf-8")
        codex = render_codex_agent(r, stem, mode).encode("utf-8")
        for rel, data in (("adapters/claude/agents/%s.md" % stem, claude), ("adapters/codex/agents/%s.toml" % stem, codex)):
            if len(data) > AGENT_BUDGET:
                errors.append("C12 %s: %d bytes, limit %d" % (rel, len(data), AGENT_BUDGET))
            outputs[rel] = data
    catalog = catalog_manifest(roles, version)
    if previous_catalog:
        check_revisions(previous_catalog, catalog, errors)
    if errors:
        raise GenerateError(sorted(set(errors)))
    outputs["adapters/catalog/manifest.json"] = json_bytes(catalog)
    if library_bytes is not None:
        outputs["library/manifest.json"] = library_bytes
    if lock_bytes is not None:
        outputs[LOCK_REL] = lock_bytes
    domains = [d for d in M.DOMAINS if any(s["domain"] == d for s in entries)]
    commands = command_names(root)
    muse = [{"id": s["id"], "path": s["path"] + "/SKILL.md"} for s in entries]
    muse += [{"id": c, "path": "skills/%s/SKILL.md" % c} for c in commands]
    muse.sort(key=lambda s: s["id"])
    values = {
        "VERSION": version,
        "CLAUDE_SKILLS": ["./skills/"],
        "CLAUDE_AGENTS": ["./adapters/claude/agents/%s.md" % s for s in sorted(stems)],
        "MUSE_SKILLS": muse,
    }
    for template, target in (
        ("claude-plugin.json", ".claude-plugin/plugin.json"),
        ("claude-marketplace.json", ".claude-plugin/marketplace.json"),
        ("codex-plugin.json", ".codex-plugin/plugin.json"),
        ("antigravity-plugin.json", ".antigravity-plugin/plugin.json"),
        ("agents-marketplace.json", ".agents/plugins/marketplace.json"),
        ("muse-plugin.json", ".muse-plugin/plugin.json"),
        ("package-manifest.json", "MANIFEST.package.json"),
    ):
        outputs[target] = json_bytes(fill(load_template(template), values))
    outputs[".codex-plugin/README.md"] = CODEX_README.encode("utf-8")
    return outputs, warnings


GENERATED_DIRS = ("adapters/cards", "adapters/claude/agents", "adapters/codex/agents")


def stale_files(root, outputs):
    stale = []
    for sub in GENERATED_DIRS:
        base = os.path.join(root, *sub.split("/"))
        if not os.path.isdir(base):
            continue
        for name in sorted(os.listdir(base)):
            rel = "%s/%s" % (sub, name)
            if os.path.isfile(os.path.join(base, name)) and rel not in outputs:
                stale.append(rel)
    return stale


def current_bytes(root, rel):
    path = os.path.join(root, *rel.split("/"))
    try:
        with open(path, "rb") as f:
            return f.read()
    except OSError:
        return None


def previous_catalog(root):
    data = current_bytes(root, "adapters/catalog/manifest.json")
    if data is None:
        return None
    try:
        return json.loads(data.decode("utf-8"))
    except ValueError:
        return None


def write_file(root, rel, data):
    path = os.path.join(root, *rel.split("/"))
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "wb") as f:
        f.write(data)
    os.replace(tmp, path)


def main(argv=None):
    ap = argparse.ArgumentParser(prog="generate.py")
    ap.add_argument("--root", default=REPO)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--library", default=None, help="the skill library's source; re-pins adapters/plugin/library.lock.json")
    a = ap.parse_args(argv)
    root = os.path.abspath(a.root)
    try:
        outputs, warnings = generate(root, previous_catalog(root), os.path.abspath(a.library) if a.library else None)
    except GenerateError as exc:
        for line in exc.errors:
            sys.stderr.write(line + "\n")
        sys.stderr.write("%d generator error(s)\n" % len(exc.errors))
        return 1
    if warnings:
        sys.stderr.write("rights not confirmed (C02-R16): %s\n" % ", ".join(warnings))
    stale = stale_files(root, outputs)
    changed = [rel for rel in sorted(outputs) if current_bytes(root, rel) != outputs[rel]]
    if a.check:
        for rel in changed:
            sys.stderr.write("out of date: %s\n" % rel)
        for rel in stale:
            sys.stderr.write("stale: %s\n" % rel)
        if changed or stale:
            return 1
        sys.stdout.write("generated files ok (%d)\n" % len(outputs))
        return 0
    for rel in changed:
        write_file(root, rel, outputs[rel])
    for rel in stale:
        os.remove(os.path.join(root, *rel.split("/")))
    sys.stdout.write("generated %d files, %d changed, %d removed\n" % (len(outputs), len(changed), len(stale)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
