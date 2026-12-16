#!/usr/bin/env python3
import argparse
import hashlib
import json
import os
import re
import sys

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
COMMANDS = ("alchemist", "oracle", "council", "watchdog", "wake", "debugger", "dispatch", "tasklist", "delivery", "gotchas")
ROLE_NAMES = (
    "legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle",
    "council", "sentry", "arcane", "guard",
)
LG_TOOLS = (
    "lg-brand-identity", "lg-ci", "lg-conflicts", "lg-council", "lg-ctx", "lg-decide", "lg-designer", "lg-doctor",
    "lg-files", "lg-foundation", "lg-guard", "lg-handoff", "lg-hotspots", "lg-hunks", "lg-install", "lg-mobile-build",
    "lg-orders", "lg-qa", "lg-risk", "lg-route", "lg-seo", "lg-squeeze", "lg-stats", "lg-task", "lg-verify",
)
VISIBILITIES = ("unconfirmed", "public", "private")
CODE_EXT = (".js", ".mjs", ".cjs", ".ts", ".py", ".sh", ".ps1", ".cmd")
SKIP_NAMES = (".DS_Store", "Thumbs.db")
SKIP_DIRS = ("__pycache__",)
SKIP_EXT = (".pyc",)
SKILL_BODY_LIMIT = 6144
VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
KEBAB_RE = re.compile(r"^[a-z][a-z0-9-]*$")
NAME_RE = re.compile(r"^[a-z0-9-]+$")
TOOL_RE = re.compile(r"^([A-Z][A-Za-z0-9_]*(\(.*\))?|mcp__[A-Za-z0-9_-]+__[A-Za-z0-9_*-]+)$")
DEFAULT_VERSION = "1.0.1"


class ManifestError(Exception):
    def __init__(self, errors):
        Exception.__init__(self, "\n".join(errors))
        self.errors = errors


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


def split_frontmatter(text):
    if not text.startswith("---"):
        return "", text
    end = text.find("\n---", 3)
    if end < 0:
        return "", text
    return text[3:end], text[end + 4:].lstrip("\n")


def is_text(data):
    return b"\0" not in data[:8000]


def normalize(data):
    if is_text(data):
        return data.replace(b"\r\n", b"\n")
    return data


def sha_hex(data):
    return hashlib.sha256(data).hexdigest()


def files_digest(files):
    text = ""
    for f in sorted(files, key=lambda f: f["path"].encode("utf-8")):
        text += f["path"] + "\0" + f["sha256"] + "\n"
    return sha_hex(text.encode("utf-8"))


def slash(path):
    return path.replace("\\", "/")


def read_bytes(path):
    with open(path, "rb") as f:
        return f.read()


def read_text(path):
    return normalize(read_bytes(path)).decode("utf-8")


def package_settings(root):
    try:
        with open(os.path.join(root, "package.json"), encoding="utf-8") as f:
            value = json.load(f)
    except (OSError, ValueError):
        value = {}
    return value if isinstance(value, dict) else {}


def release_version(root):
    value = package_settings(root).get("version")
    if isinstance(value, str) and VERSION_RE.match(value):
        return value
    return DEFAULT_VERSION


def package_visibility(root):
    value = package_settings(root).get("visibility")
    return value if value in VISIBILITIES else "unconfirmed"


def list_files(folder, errors, label):
    out = []
    for dirpath, dirs, files in os.walk(folder):
        dirs.sort()
        keep = []
        for d in dirs:
            full = os.path.join(dirpath, d)
            if os.path.islink(full):
                errors.append("C02-R15 %s: symbolic link %s" % (label, slash(os.path.relpath(full, folder))))
            elif d not in SKIP_DIRS:
                keep.append(d)
        dirs[:] = keep
        for name in files:
            full = os.path.join(dirpath, name)
            rel = slash(os.path.relpath(full, folder))
            if os.path.islink(full):
                errors.append("C02-R15 %s: symbolic link %s" % (label, rel))
                continue
            if name in SKIP_NAMES or name.endswith(SKIP_EXT):
                continue
            out.append((rel, full))
    out.sort(key=lambda p: p[0].encode("utf-8"))
    return out


def is_str_list(x):
    return isinstance(x, list) and all(isinstance(i, str) for i in x)


def check_skill(text, folder, kind, known_tools):
    v = []

    def add(rule, msg):
        v.append((rule, msg))

    front, body = split_frontmatter(text)
    if not front.strip():
        add("C02-R02", "no frontmatter")
        return v, None
    try:
        fm = parse_yaml(front)
    except ValueError as exc:
        add("C02-R02", "frontmatter does not parse: %s" % exc)
        return v, None
    name = fm.get("name")
    if not isinstance(name, str) or name != folder or not NAME_RE.match(name):
        add("C02-R01", "name %r is not folder %r in [a-z0-9-]" % (name, folder))
    desc = fm.get("description")
    meta = fm.get("metadata")
    legion = meta.get("legion") if isinstance(meta, dict) else None
    if not isinstance(desc, str) or not desc:
        add("C02-R02", "description missing")
    if not isinstance(legion, dict):
        add("C02-R02", "metadata.legion missing")
        legion = {}
    for key in ("domain", "tier"):
        if key not in legion:
            add("C02-R02", "metadata.legion.%s missing" % key)
    for key in fm:
        if key not in TOP_KEYS:
            add("C02-R03", "top-level key %s" % key)
    typed = (
        ("disable-model-invocation", lambda x: isinstance(x, bool)),
        ("paths", is_str_list),
        ("allowed-tools", is_str_list),
        ("argument-hint", lambda x: isinstance(x, str)),
        ("context", lambda x: isinstance(x, str)),
        ("agent", lambda x: isinstance(x, str)),
    )
    for key, fn in typed:
        if key in fm and not fn(fm[key]):
            add("C02-R03", "%s has the wrong type" % key)
    tools = fm.get("allowed-tools")
    for tool in tools if is_str_list(tools) else []:
        if tool.startswith("lg-"):
            if tool not in known_tools:
                add("C02-R03", "allowed-tools %s is not an lg tool" % tool)
        elif not TOOL_RE.match(tool):
            add("C02-R03", "allowed-tools %s is not a tool name" % tool)
    for key in legion:
        if key not in LEGION_KEYS:
            add("C02-R04", "metadata.legion.%s" % key)
    if "domain" in legion and legion["domain"] not in DOMAINS:
        add("C02-R04", "domain %r" % (legion["domain"],))
    tier = legion.get("tier")
    if "tier" in legion and tier not in TIERS:
        add("C02-R04", "tier %r" % (tier,))
    if "triggers" in legion and not is_str_list(legion["triggers"]):
        add("C02-R04", "triggers")
    if "roles" in legion and (not is_str_list(legion["roles"]) or any(r not in ROLE_NAMES for r in legion["roles"])):
        add("C02-R04", "roles")
    if "alias_of" in legion and not isinstance(legion["alias_of"], str):
        add("C02-R04", "alias_of")
    if isinstance(desc, str):
        limit = 200 if tier == "always" else 140
        if len(desc) > limit:
            add("C02-R05", "description %d characters, limit %d" % (len(desc), limit))
    size = len(body.encode("utf-8"))
    if size > SKILL_BODY_LIMIT:
        add("C02-R06", "body %d bytes, limit %d" % (size, SKILL_BODY_LIMIT))
    dmi = fm.get("disable-model-invocation")
    alias_of = legion.get("alias_of")
    if tier == "alias":
        if dmi is not True:
            add("C02-R07", "alias without disable-model-invocation")
        if alias_of is None or ALIASES.get(name) != alias_of:
            add("C02-R07", "alias %r of %r is not in the alias set" % (name, alias_of))
        elif body.strip() != "Alias of `legion:%s`. Load that skill." % alias_of:
            add("C02-R07", "alias body is not the one line")
    elif alias_of is not None:
        add("C02-R07", "alias_of on a tier that is not alias")
    paths = fm.get("paths")
    if tier == "paths" and not (isinstance(paths, list) and paths):
        add("C02-R08", "tier paths without a paths list")
    for p in paths if is_str_list(paths) else []:
        if p.startswith("/"):
            add("C02-R08", "path %s has a leading slash" % p)
    if tier == "user-only" and dmi is not True:
        add("C02-R09", "user-only without disable-model-invocation")
    if kind == "library":
        for key in LIBRARY_KEYS:
            if key not in legion:
                add("C02-R12", "metadata.legion.%s missing" % key)
        if "version" in legion and not (isinstance(legion["version"], str) and VERSION_RE.match(legion["version"])):
            add("C02-R12", "version is not MAJOR.MINOR.PATCH")
        for key in ("effects", "host_requirements"):
            vals = legion.get(key)
            if key in legion and not (is_str_list(vals) and all(KEBAB_RE.match(x) for x in vals)):
                add("C02-R12", "%s is not a list of lowercase hyphenated strings" % key)
        if "phone_capable" in legion and not isinstance(legion["phone_capable"], bool):
            add("C02-R12", "phone_capable is not a boolean")
        effects = legion.get("effects")
        reqs = legion.get("host_requirements")
        if legion.get("phone_capable") is True and (
            (is_str_list(effects) and "process-exec" in effects) or reqs
        ):
            add("C02-R14", "phone_capable with process-exec or a host requirement")
    else:
        for key in LIBRARY_KEYS:
            if key in legion:
                add("C02-R13", "agent command carries metadata.legion.%s" % key)
    return v, fm


def library_entry(fm, domain, folder, files):
    lg = fm["metadata"]["legion"]
    return {
        "id": fm["name"],
        "version": lg["version"],
        "path": "library/%s/%s" % (domain, folder),
        "digest": files_digest(files),
        "domain": lg["domain"],
        "tier": lg["tier"],
        "description": fm["description"],
        "paths": fm.get("paths", []),
        "triggers": lg.get("triggers", []),
        "roles": lg.get("roles", []),
        "disable_model_invocation": fm.get("disable-model-invocation", False),
        "effects": lg["effects"],
        "host_requirements": lg["host_requirements"],
        "phone_capable": lg["phone_capable"],
        "files": files,
    }


def known_lg_tools(root):
    tools = set(LG_TOOLS)
    bin_dir = os.path.join(root, "bin")
    if os.path.isdir(bin_dir):
        for name in os.listdir(bin_dir):
            if name.startswith("lg-"):
                tools.add(name)
    return tools


def scan_library(root, errors, warnings):
    lib = os.path.join(root, "library")
    entries = []
    names = {}
    if not os.path.isdir(lib):
        errors.append("C02-R10 library/ does not exist")
        return entries, names
    known_tools = known_lg_tools(root)
    for item in sorted(os.listdir(lib)):
        full = os.path.join(lib, item)
        if os.path.islink(full):
            errors.append("C02-R15 library/%s is a symbolic link" % item)
            continue
        if os.path.isfile(full):
            if os.path.splitext(item)[1] in CODE_EXT:
                errors.append("C02-R15 library/%s is an executable file" % item)
            continue
        if item == "_shared":
            for rel, _abs in list_files(full, errors, "library/_shared"):
                if os.path.splitext(rel)[1] in CODE_EXT and not (rel.startswith("assets/") or "/assets/" in rel):
                    errors.append("C02-R15 library/_shared holds the executable file %s" % rel)
            continue
        if item not in DOMAINS:
            errors.append("C02-R10 library/%s is not a domain folder" % item)
            continue
        for sub in sorted(os.listdir(full)):
            folder = os.path.join(full, sub)
            label = "library/%s/%s" % (item, sub)
            if os.path.islink(folder):
                errors.append("C02-R15 %s is a symbolic link" % label)
                continue
            if not os.path.isdir(folder):
                if os.path.splitext(sub)[1] in CODE_EXT:
                    errors.append("C02-R15 %s is an executable file" % label)
                continue
            skill_path = os.path.join(folder, "SKILL.md")
            if not os.path.isfile(skill_path):
                errors.append("C02-R10 %s has no SKILL.md" % label)
                continue
            listed = list_files(folder, errors, label)
            files = []
            for rel, absolute in listed:
                data = normalize(read_bytes(absolute))
                files.append({"path": rel, "sha256": sha_hex(data), "size": len(data)})
                if os.path.splitext(rel)[1] in CODE_EXT and not (rel.startswith("assets/") or "/assets/" in rel):
                    errors.append("C02-R15 %s holds the executable file %s" % (label, rel))
            text = read_text(skill_path)
            problems, fm = check_skill(text, sub, "library", known_tools)
            for rule, msg in problems:
                errors.append("%s %s: %s" % (rule, label, msg))
            if fm is None or problems:
                continue
            lg = fm["metadata"]["legion"]
            if lg["domain"] != item:
                errors.append("C02-R10 %s: domain %r is not the folder domain %r" % (label, lg["domain"], item))
                continue
            if fm["name"] in names:
                errors.append("C02-R01 %s: name %s is also used by %s" % (label, fm["name"], names[fm["name"]]))
                continue
            names[fm["name"]] = label
            if "RIGHTS.json" in [f["path"] for f in files]:
                warnings.append(fm["name"])
            entries.append(library_entry(fm, item, sub, files))
    entries.sort(key=lambda e: e["id"])
    return entries, names


def scan_commands(root, errors, names):
    base = os.path.join(root, "skills")
    if not os.path.isdir(base):
        return
    known_tools = known_lg_tools(root)
    for sub in sorted(os.listdir(base)):
        folder = os.path.join(base, sub)
        skill_path = os.path.join(folder, "SKILL.md")
        if os.path.islink(folder):
            errors.append("C02-R15 skills/%s is a symbolic link" % sub)
            continue
        if not os.path.isfile(skill_path):
            continue
        label = "skills/%s" % sub
        if sub not in COMMANDS:
            errors.append("C02-R13 %s is not an agent command" % label)
            continue
        problems, fm = check_skill(read_text(skill_path), sub, "command", known_tools)
        for rule, msg in problems:
            errors.append("%s %s: %s" % (rule, label, msg))
        if fm is not None and isinstance(fm.get("name"), str):
            if fm["name"] in names:
                errors.append("C02-R01 %s: name %s is also used by %s" % (label, fm["name"], names[fm["name"]]))
            else:
                names[fm["name"]] = label


def build_manifest(root, version=None, source_commit=None, visibility=None):
    errors = []
    warnings = []
    entries, names = scan_library(root, errors, warnings)
    scan_commands(root, errors, names)
    if errors:
        raise ManifestError(sorted(set(errors)))
    manifest = {
        "schema": 1,
        "package": {
            "kind": "skill-library",
            "name": "legion-skills",
            "version": version or release_version(root),
            "source_commit": source_commit,
            "visibility": visibility or package_visibility(root),
            "stand_in": "membrane-library-format",
        },
        "compat": {"manifest_schema": 1, "min_host_schema": None},
        "skills": entries,
    }
    return manifest, sorted(warnings)


def render(manifest):
    return (json.dumps(manifest, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def write_bytes(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "wb") as f:
        f.write(data)
    os.replace(tmp, path)


def main(argv=None):
    ap = argparse.ArgumentParser(prog="manifest.py")
    ap.add_argument("--root", default=os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    ap.add_argument("--out", default=None)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--version", default=None)
    ap.add_argument("--source-commit", default=None)
    ap.add_argument("--visibility", choices=VISIBILITIES, default=None)
    a = ap.parse_args(argv)
    root = os.path.abspath(a.root)
    out = a.out or os.path.join(root, "library", "manifest.json")
    try:
        manifest, warnings = build_manifest(root, a.version, a.source_commit, a.visibility)
    except ManifestError as exc:
        for line in exc.errors:
            sys.stderr.write(line + "\n")
        sys.stderr.write("%d library error(s)\n" % len(exc.errors))
        return 1
    data = render(manifest)
    if warnings:
        sys.stderr.write("rights not confirmed (C02-R16): %s\n" % ", ".join(warnings))
    if a.check:
        try:
            current = read_bytes(out)
        except OSError:
            current = None
        if current != data:
            sys.stderr.write("library manifest is out of date: %s\n" % slash(out))
            return 1
        sys.stdout.write("library manifest ok (%d skills)\n" % len(manifest["skills"]))
        return 0
    write_bytes(out, data)
    sys.stdout.write("wrote %s (%d skills)\n" % (slash(out), len(manifest["skills"])))
    return 0


if __name__ == "__main__":
    sys.exit(main())
