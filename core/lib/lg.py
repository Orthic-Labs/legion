import copy
import fnmatch
import hashlib
import json
import math
import os
import re
import shutil
import subprocess
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import store as _store

_PLUGIN_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

_EXPENSIVE = [
    r"\bcargo\s+(build|test|check|clippy|run|nextest)\b",
    r"\b(npm|pnpm|yarn|bun)\s+(run\s+)?(build|test|typecheck|lint|e2e)\b",
    r"\bnpx\s+(tsc|jest|vitest|playwright|cypress)\b",
    r"(^|[;&|]\s*|\s)(pytest|tox|nox)\b|\bpython3?\s+-m\s+pytest\b",
    r"\b(mvn|gradle|gradlew|bazel|buck2?|xcodebuild|dotnet\s+(build|test))\b",
    r"\bswift\s+(build|test)\b",
    r"\bdocker\s+(build|compose\s+build)\b",
    r"\bmake\b",
]
_VERIFY_IGNORE = [
    "*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
    "node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
]
_CRITICAL_PATHS = [
    "**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**",
    "**/*.entitlements", "**/payments/**", "**/billing/**",
]
_EDITS_PROTECT = [".env", ".env.*", "*.pem", "*.key", "id_rsa*", ".git/*"]
_EDITS_NOTE = [
    "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "poetry.lock", "uv.lock", "go.sum",
]
_SQUEEZE_EXEMPT = [
    r"^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b",
    r"#\s*no-squeeze",
    "LEGION_NO_SQUEEZE=1",
]
_DECIDE_BACKENDS = "off|auto|scaledown|subq|typesafe|openrouter|scaledown-or|cloudflare|systemone"

_SCHEMA = [
    ("verify.commands", "cmdlist", []),
    ("verify.timeout_s", "int", 900),
    ("verify.autodetect", "bool", False),
    ("verify.ignore", "liststr", _VERIFY_IGNORE),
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
    ("budget.expensive", "liststr", _EXPENSIVE),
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
    ("gate.rules", "rulelist", []),
    ("gate.require_verified_delivery", "bool", True),
    ("gate.protected_branches", "liststr", ["main", "master", "production", "prod", "release"]),
    ("gate.secret_scan_on_commit", "bool", True),
    ("gate.raw_build_owner", "enum:auto|legion|build-control-policy", "auto"),
    ("gate.use_model", "bool", False),
    ("gate.deny_p", "num", 0.85),
    ("gate.ask_p", "num", 0.55),
    ("edits.protect", "liststr", _EDITS_PROTECT),
    ("edits.note", "liststr", _EDITS_NOTE),
    ("approvals.ttl_s", "int", 900),
    ("interrupt.policy", "enum:minimal|none", "minimal"),
    ("run_halt.scope", "enum:repo_kind", "repo_kind"),
    ("run_halt.enforced_by", "enum:legion|check-app", "legion"),
    ("run_halt.submit", "submitlist", []),
    ("signer.command", "liststr?", None),
    ("signer.mode", "enum:unsigned|signed", "unsigned"),
    ("blueprint.enabled", "bool", False),
    ("blueprint.command", "liststr?", None),
    ("blueprint.timeout_ms", "int", 2000),
    ("conditions.source", "enum:blueprint?", None),
    ("depth.critical_paths", "liststr", _CRITICAL_PATHS),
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
    ("squeeze.exempt", "liststr", _SQUEEZE_EXEMPT),
    ("screen.enabled", "bool", True),
    ("screen.min_chars", "int", 400),
    ("screen.flag_p", "num", 0.80),
    ("compact.auto_handoff", "bool", True),
    ("model_switch.warn_over_usd", "num", 0.50),
    ("decide.backend", "enum:" + _DECIDE_BACKENDS, "off"),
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
_SCHEMA_KEYS = dict((k, (t, d)) for k, t, d in _SCHEMA)
_LEAF_OBJECTS = ("receipt.pins",)
_PROTECTED_KEYS = frozenset([
    "ladder.mode", "ladder.freshness_s", "ladder.R0.source", "ladder.R0.verdict_file", "ladder.R0.cmd",
    "ladder.R1.source", "ladder.R2.source", "ladder.R3.source", "ladder.R2.cmd", "ladder.R3.cmd",
    "ladder.R3.ci_cmd", "push.policy", "push.qualification", "receipt.pins", "receipt.verify_cmd",
    "budget.dedupe", "budget.dedupe_ttl_h", "checks.enabled", "checks.weakening", "checks.freeze",
    "checks.gates", "checks.cleanup", "checks.suppressions", "checks.drift", "checks.complexity",
    "stop_verify.enabled", "stop_verify.require_full", "stop_verify.require_commands", "gate.enabled",
    "gate.rules", "gate.require_verified_delivery", "gate.protected_branches", "gate.secret_scan_on_commit",
    "gate.raw_build_owner", "edits.protect", "approvals.ttl_s", "interrupt.policy", "run_halt.enforced_by",
    "run_halt.submit", "signer.command", "signer.mode", "depth.critical_paths",
])

_DEFAULT_VERIFY_IGNORE = list(_VERIFY_IGNORE)

_GENERATED = re.compile(
    r"(^|/)(__pycache__|node_modules|\.pytest_cache|\.mypy_cache|\.ruff_cache|\.tox|\.venv|\.next|"
    r"\.turbo|coverage|htmlcov)(/|$)|\.pyc$|(^|/)\.DS_Store$|(^|/)\.coverage(\.|$)|^(dist|build|target)/"
)

_CODE_EXT = re.compile(
    r"\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|"
    r"sql|sh|bash|zsh|vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|tf|proto|graphql|"
    r"json|ya?ml|toml|ini|cfg|gradle|cmake|mk)$|(^|/)(Makefile|Dockerfile|Justfile)$",
    re.I,
)


def _default_tree():
    cfg = {}
    for key, tag, default in _SCHEMA:
        node = cfg
        parts = key.split(".")
        for part in parts[:-1]:
            node = node.setdefault(part, {})
        node[parts[-1]] = copy.deepcopy(default)
    return cfg


def _set_path(tree, dotted, value):
    node = tree
    parts = dotted.split(".")
    for part in parts[:-1]:
        nxt = node.get(part)
        if not isinstance(nxt, dict):
            nxt = {}
            node[part] = nxt
        node = nxt
    node[parts[-1]] = value


def _get_path(tree, dotted, default=None):
    node = tree
    for part in dotted.split("."):
        if not isinstance(node, dict) or part not in node:
            return default
        node = node[part]
    return node


def cfg_get(cfg, dotted, default=None):
    return _get_path(cfg, dotted, default)


def _type_ok(tag, value):
    if tag.endswith("?") and value is None:
        return True
    base = tag.rstrip("?")
    if base.startswith("enum:"):
        return isinstance(value, str) and value in base[5:].split("|")
    if base == "int":
        return isinstance(value, int) and not isinstance(value, bool)
    if base == "num":
        return isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value)
    if base == "bool":
        return isinstance(value, bool)
    if base == "str":
        return isinstance(value, str)
    if base == "liststr":
        return isinstance(value, list) and all(isinstance(x, str) for x in value)
    if base == "obj":
        return isinstance(value, dict)
    if base == "cmdlist":
        return isinstance(value, list) and all(
            isinstance(x, dict) and isinstance(x.get("cmd"), str) and isinstance(x.get("name", ""), str)
            and (x.get("rung") is None or (isinstance(x.get("rung"), int) and not isinstance(x.get("rung"), bool) and 0 <= x["rung"] <= 3))
            and (x.get("compiles") is None or isinstance(x.get("compiles"), bool))
            for x in value
        )
    if base == "rulelist":
        return isinstance(value, list) and all(
            isinstance(x, dict) and isinstance(x.get("match"), str) and x.get("decision") in ("deny", "ask")
            and isinstance(x.get("reason", ""), str) and x.get("owner") in (None, "build")
            for x in value
        )
    if base == "submitlist":
        return isinstance(value, list) and all(
            isinstance(x, dict) and isinstance(x.get("match"), str) and isinstance(x.get("kind"), str) for x in value
        )
    return False


def _read_json(path):
    try:
        with open(path, encoding="utf-8") as f:
            return json.load(f), True
    except FileNotFoundError:
        return {}, True
    except (OSError, ValueError):
        return {}, False


def _walk_unknown(layer, prefix, out):
    for key, value in layer.items():
        dotted = prefix + "." + key if prefix else key
        if dotted in _SCHEMA_KEYS or dotted in _LEAF_OBJECTS:
            continue
        if isinstance(value, dict) and any(k == dotted or k.startswith(dotted + ".") for k in _SCHEMA_KEYS):
            _walk_unknown(value, dotted, out)
        else:
            out.append(dotted)


def _sanitize(layer, problems):
    flat = {}
    if not isinstance(layer, dict):
        return flat
    unknown = []
    _walk_unknown(layer, "", unknown)
    for dotted in unknown:
        problems["unknown_keys"].append(dotted)
    for dotted, (tag, default) in _SCHEMA_KEYS.items():
        node = _get_path(layer, dotted, _MISSING)
        if node is _MISSING:
            continue
        if _type_ok(tag, node):
            flat[dotted] = copy.deepcopy(node)
        else:
            problems["invalid_keys"].append(dotted)
    return flat


_MISSING = object()
_CONFIG_CACHE = {}
_CONFIG_PROBLEMS = {}


def _user_config_path():
    return os.path.join(_store.legion_home(), "config.json")


def _repo_config_path(proj):
    return os.path.join(proj, ".legion", "config.json")


def load_config(proj=None):
    proj = proj or project_root()
    if proj in _CONFIG_CACHE:
        return _CONFIG_CACHE[proj]
    problems = {"invalid_files": [], "invalid_keys": [], "unknown_keys": [], "managed_invalid": False}
    cfg = _default_tree()
    for path in (_user_config_path(), _repo_config_path(proj)):
        layer, ok = _read_json(path)
        if not ok:
            problems["invalid_files"].append(path)
            continue
        for dotted, value in _sanitize(layer, problems).items():
            _set_path(cfg, dotted, value)
    if cfg["ladder"]["mode"] == "managed":
        ladder = cfg["ladder"]
        ok = (ladder["R0"]["source"] == "verdict" and ladder["R0"]["verdict_file"]
              and ladder["R2"]["source"] == "receipt" and ladder["R3"]["source"] == "receipt")
        if not ok:
            cfg["ladder"]["mode"] = "local"
            problems["managed_invalid"] = True
    _CONFIG_CACHE[proj] = cfg
    _CONFIG_PROBLEMS[proj] = problems
    return cfg


def _config_problems(proj=None):
    proj = proj or project_root()
    load_config(proj)
    return _CONFIG_PROBLEMS.get(proj, {})


def _reset_caches():
    _CONFIG_CACHE.clear()
    _CONFIG_PROBLEMS.clear()
    _store._COMMON_CACHE.clear()


def project_root(cwd=None):
    env = None if cwd else (os.environ.get("LEGION_PROJECT_DIR") or os.environ.get("CLAUDE_PROJECT_DIR"))
    if env:
        return _store.slash(env)
    start = cwd or os.getcwd()
    top = _store.toplevel(start)
    return top or _store.slash(start)


def git_common_dir(proj=None):
    proj = proj or project_root()
    return _store.slash(_store.git_common_dir(proj))


def state_db(proj=None):
    return _store.repo_db_path(proj or project_root())


def user_db():
    return _store.user_db_path()


def _git(*args, **kw):
    cwd = kw.get("cwd") or project_root()
    timeout = kw.get("timeout", 5)
    out = _store.git_run(list(args), cwd, timeout)
    return out if out is not None else ""


def _is_git(proj):
    if _store.repo_facts(proj):
        return True
    return bool(_git("rev-parse", "--git-dir", cwd=proj).strip())


def _current_branch(proj):
    facts = _store.repo_facts(proj)
    if facts:
        return facts["branch"]
    return _git("rev-parse", "--abbrev-ref", "HEAD", cwd=proj).strip()


def _head_sha(proj):
    facts = _store.repo_facts(proj)
    if facts:
        return facts["head"]
    return _git("rev-parse", "HEAD", cwd=proj).strip()


def _base_branch(proj):
    facts = _store.repo_facts(proj)
    if facts:
        link = _store._read_file(os.path.join(facts["common"], "refs", "remotes", "origin", "HEAD"))
        if link and link.strip().startswith("ref:"):
            return link.strip()[4:].strip().replace("refs/remotes/", "")
        for cand, ref in (("origin/main", "refs/remotes/origin/main"), ("origin/master", "refs/remotes/origin/master"),
                          ("main", "refs/heads/main"), ("master", "refs/heads/master")):
            if _store.resolve_ref(facts["common"], ref):
                return cand
        return "HEAD"
    ref = _git("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD", cwd=proj).strip()
    if ref:
        return ref.replace("refs/remotes/", "")
    for cand in ("origin/main", "origin/master", "main", "master"):
        if _git("rev-parse", "--verify", "--quiet", cand, cwd=proj).strip():
            return cand
    return "HEAD"


def _session_id(raw):
    return re.sub(r"[^A-Za-z0-9_-]", "", raw or "default")[:40] or "default"


_DRIVE = re.compile(r"^[A-Za-z]:/")


def _prep(path, plat):
    p = _store.slash(path)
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


def _lexical(p, unc=False):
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


def _split_parts(path, proj, plat):
    p = _prep(path, plat)
    base = _prep(proj, plat)
    if not (p.startswith("/") or _DRIVE.match(p)):
        p = base.rstrip("/") + "/" + p
    unc = plat == "win32" and p.startswith("//")
    prefix, segs = _lexical(p, unc)
    bprefix, bsegs = _lexical(base, plat == "win32" and base.startswith("//"))
    if plat == "win32":
        segs = [s.split(":")[0].rstrip(". ") for s in segs]
        segs = [s for s in segs if s]
        bsegs = [s.split(":")[0].rstrip(". ") for s in bsegs]
    fold = (lambda s: s.lower()) if plat in ("win32", "darwin") else (lambda s: s)
    inside = fold(prefix) == fold(bprefix) and [fold(s) for s in segs[:len(bsegs)]] == [fold(s) for s in bsegs]
    return inside, (prefix, segs, bsegs, unc)


def _norm_parts(path, proj, plat):
    inside, parts = _split_parts(path, proj, plat)
    if inside:
        return parts
    if plat == _store.platform_name() and not parts[3]:
        prefix, segs = parts[0], parts[1]
        try:
            target = os.path.realpath(prefix + "/" + "/".join(segs))
            base = os.path.realpath(proj)
        except (OSError, ValueError):
            raise ValueError("outside the repository")
        inside, real_parts = _split_parts(target, base, plat)
        if inside:
            return real_parts
    raise ValueError("outside the repository")


def norm_path(path, proj, *, real=False):
    plat = _store.platform_name()
    prefix, segs, bsegs, unc = _norm_parts(path, proj, plat)
    rest = segs[len(bsegs):]
    text = "/".join(rest) if rest else "."
    if real and not unc:
        target = prefix + "/" + "/".join(segs)
        try:
            resolved = os.path.realpath(target)
            rproj = os.path.realpath(proj)
        except (OSError, ValueError):
            return text
        rprefix, rsegs, rbsegs, runc = _norm_parts(resolved, rproj, plat)
        if os.path.lexists(target):
            rrest = rsegs[len(rbsegs):]
            return "/".join(rrest) if rrest else "."
    return text


def _home_rel(path):
    plat = _store.platform_name()
    home = _store.slash(os.path.expanduser("~"))
    try:
        prefix, segs, bsegs, unc = _norm_parts(path, home, plat)
    except ValueError:
        return None
    rest = segs[len(bsegs):]
    return "/".join(rest) if rest else "."


def _is_user_state(path):
    rel = _home_rel(path)
    if rel is None:
        return False
    key = rel.lower() if _store.platform_name() in ("win32", "darwin") else rel
    return key == ".legion" or key.startswith(".legion/")


def _under_git_legion(path, proj):
    common = _store.git_common_dir(proj)
    if not common:
        return False
    plat = _store.platform_name()
    try:
        prefix, segs, bsegs, unc = _norm_parts(path, _store.slash(os.path.join(common, "legion")), plat)
    except ValueError:
        return False
    return True


def _prefix_match(rel, prefix):
    if _store.platform_name() in ("win32", "darwin"):
        rel, prefix = rel.lower(), prefix.lower()
    return rel == prefix or rel.startswith(prefix + "/")


def _glob_match(rel, pattern):
    if _store.platform_name() in ("win32", "darwin"):
        rel, pattern = rel.lower(), pattern.lower()
    target = rel if "/" in pattern else rel.rsplit("/", 1)[-1]
    return fnmatch.fnmatchcase(target, pattern)


def _git_path(cwd, name):
    facts = _store.repo_facts(cwd)
    if facts and name == "index":
        return facts["index"]
    out = _git("rev-parse", "--git-path", name, cwd=cwd).strip()
    if not out:
        return ""
    return out if os.path.isabs(out) else os.path.join(cwd, out)


def _pathspec_excludes(ignore):
    out = [":(exclude).legion", ":(exclude,glob).legion/**"]
    for g in ignore:
        g = g.strip()
        if not g:
            continue
        if "/" not in g:
            g = "**/" + g
        out.append(":(exclude,glob)%s" % g)
    return out


def _tree_restricted(cwd, state, ignore, tmp):
    real_index = state["index"]
    if not os.path.exists(real_index):
        return None
    paths = [p for _, p in state["tracked"]] + state["untracked"]
    if len(paths) > 3000 or any(xy == "UU" for xy, _ in state["tracked"]):
        return None
    shutil.copy2(real_index, tmp)
    env = dict(os.environ)
    env["GIT_INDEX_FILE"] = tmp
    if paths:
        specs = [":(literal)" + p for p in paths] + _pathspec_excludes(ignore)
        r = subprocess.run(["git", "add", "-A", "--ignore-errors", "--pathspec-from-file=-", "--pathspec-file-nul"], cwd=cwd, env=env,
                           input="\0".join(specs).encode("utf-8", "surrogateescape"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=60, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        if r.returncode not in (0, 1):
            return None
    r = subprocess.run(["git", "write-tree"], cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    return r.stdout.decode("utf-8", "replace").strip() if r.returncode == 0 else None


def _build_tree(cwd, gd, ignore):
    cache = os.path.join(gd, "legion-index")
    tmp = "%s.%d.%d" % (cache, os.getpid(), int(time.time() * 1000) % 100000)
    real_index = _git_path(cwd, "index")
    try:
        state = _store.wt_state(cwd) if _store.MEMO["on"] else None
        if state is not None:
            tree = _tree_restricted(cwd, state, ignore, tmp)
            if tree:
                return tree
        src = cache if os.path.exists(cache) else (real_index if real_index and os.path.exists(real_index) else None)
        if src:
            shutil.copy2(src, tmp)
        env = dict(os.environ)
        env["GIT_INDEX_FILE"] = tmp
        subprocess.run(["git", "add", "-A", "--ignore-errors", "--", "."] + _pathspec_excludes(ignore), cwd=cwd, env=env,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=60, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        r = subprocess.run(["git", "write-tree"], cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        tree = r.stdout.decode("utf-8", "replace").strip() if r.returncode == 0 else ""
        if tree:
            os.replace(tmp, cache)
        return tree
    except (OSError, subprocess.SubprocessError):
        return ""
    finally:
        if os.path.exists(tmp):
            try:
                os.remove(tmp)
            except OSError:
                pass


def worktree_tree(proj=None, ignore=None):
    cwd = proj or project_root()
    facts = _store.repo_facts(cwd)
    gd = facts["gitdir"] if facts else _git("rev-parse", "--absolute-git-dir", cwd=cwd).strip()
    if not gd:
        return ""
    if ignore is None:
        ignore = load_config(cwd)["verify"]["ignore"]
    name = "tree:" + hashlib.sha1(json.dumps(list(ignore)).encode("utf-8")).hexdigest()
    return _store.wt_cached(cwd, name, lambda: _build_tree(cwd, gd, ignore))


def _py_hash(path):
    h = hashlib.sha1()
    try:
        with open(path, "rb") as f:
            for chunk in iter(lambda: f.read(1 << 20), b""):
                h.update(chunk)
    except OSError:
        return "unreadable"
    return "py:" + h.hexdigest()


def _worktree_snapshot(proj, extra_base=None, write=False):
    name = "snap:%s:%d" % (extra_base or "", 1 if write else 0)
    return _store.wt_cached(proj, name, lambda: _snapshot_compute(proj, extra_base, write))


def _snapshot_compute(proj, extra_base, write):
    names = set()
    mb = _git("merge-base", _base_branch(proj), "HEAD", cwd=proj).strip()
    if mb:
        names.update(_git("diff", "--name-only", mb, cwd=proj).splitlines())
    else:
        names.update(_git("diff", "HEAD", "--name-only", cwd=proj).splitlines())
    if extra_base:
        names.update(_git("diff", "--name-only", extra_base, cwd=proj).splitlines())
    names.update(_git("ls-files", "--others", "--exclude-standard", cwd=proj).splitlines())
    files = sorted(n for n in names if n and not n.startswith(".legion/") and not _GENERATED.search(n))
    existing = [f for f in files if os.path.isfile(os.path.join(proj, f))]
    out = dict((f, "deleted") for f in files if f not in existing)
    if existing:
        try:
            args = ["git", "hash-object"] + (["-w"] if write else []) + ["--stdin-paths"]
            r = subprocess.run(args, cwd=proj, input="\n".join(existing).encode("utf-8"), stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
            hashes = r.stdout.decode("utf-8", "replace").split()
        except (OSError, subprocess.SubprocessError):
            hashes = []
        if len(hashes) != len(existing):
            hashes = [_py_hash(os.path.join(proj, f)) for f in existing]
        out.update(dict(zip(existing, hashes)))
    return out


def worktree_fingerprint(proj=None, code_only=True):
    cwd = proj or project_root()
    tree = worktree_tree(cwd)
    if tree:
        return tree[:16]
    if not _is_git(cwd):
        return ""
    snap = _worktree_snapshot(cwd)
    return "f" + hashlib.sha1((_head_sha(cwd) + json.dumps(snap, sort_keys=True)).encode("utf-8")).hexdigest()[:15]


def _touched_files(before, after, proj):
    out = []
    for f in sorted(set(before) | set(after)):
        b, a = before.get(f), after.get(f)
        if a is not None and a != b:
            out.append(f)
        elif a is None and b is not None and not os.path.exists(os.path.join(proj, f)) and b != "deleted":
            out.append(f)
    return out


def _legion_dir(proj, sub=""):
    d = os.path.join(proj, ".legion", sub) if sub else os.path.join(proj, ".legion")
    os.makedirs(d, exist_ok=True)
    gi = os.path.join(proj, ".legion", ".gitignore")
    if not os.path.exists(gi):
        try:
            with open(gi, "w") as f:
                f.write("logs/\nhandoff/\n")
        except OSError:
            pass
    return d


def save_full_log(text, proj=None, prefix="bash"):
    proj = proj or project_root()
    d = _legion_dir(proj, "logs")
    name = "%s-%s-%s.log" % (prefix, time.strftime("%Y%m%d-%H%M%S"), hashlib.sha1(text[:5000].encode("utf-8", "replace")).hexdigest()[:6])
    path = os.path.join(d, name)
    try:
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        logs = sorted((os.path.join(d, x) for x in os.listdir(d) if x.endswith(".log")), key=os.path.getmtime)
        for old in logs[:-200]:
            os.remove(old)
    except OSError:
        pass
    return _store.slash(os.path.relpath(path, proj))


_ANSI = re.compile(r"\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07")
_SIGNAL = re.compile(
    r"(error|err!|fail|failed|failure|exception|traceback|panic|fatal|assert|expected|received|"
    r"undefined|cannot|can't|unable|denied|refused|not found|no such|segfault|timeout|timed out|"
    r"warning:|warn\b|✗|✘|×|\bFAIL\b|^E\s|^\s+at\s|\w+\.\w+:\d+(:\d+)?|line \d+|exit (code|status) [1-9])",
    re.I,
)
_NOISE = re.compile(
    r"^\s*$|^\s*[\|/\\\-]\s*$|\d{1,3}%\s*[|\[]|[█▓▒░#=]{6,}|^\s*(Downloading|Downloaded|Fetching|Resolving|"
    r"Compiling|Installing|Collecting|Using cached|Requirement already|Progress|Receiving objects|"
    r"Resolving deltas|remote: (Counting|Compressing|Enumerating)|npm (WARN|notice)|added \d+ packages)",
    re.I,
)
_PASSLINE = re.compile(r"^\s*(✓|✔|√|PASS\b|ok\b|\[ok\]|passed\b|test .* \.\.\. ok$|•|\.+$)", re.I)


def squeeze(text, max_chars=6000, head=25, tail=60):
    raw_len = len(text)
    text = _ANSI.sub("", text)
    lines = [ln.split("\r")[-1] for ln in text.split("\n")]
    if len(text) <= max_chars:
        return text, {"raw": raw_len, "out": len(text), "squeezed": False}
    kept = []
    passes = 0
    prev = None
    dup = 0
    for ln in lines:
        if _NOISE.search(ln) and not _SIGNAL.search(ln):
            continue
        if _PASSLINE.search(ln) and not _SIGNAL.search(ln):
            passes += 1
            continue
        norm = re.sub(r"\d+", "#", ln.strip())
        if norm == prev:
            dup += 1
            continue
        if dup:
            kept.append("    … [previous line repeated %d×]" % dup)
            dup = 0
        prev = norm
        kept.append(ln)
    if dup:
        kept.append("    … [previous line repeated %d×]" % dup)
    n = len(kept)
    keep_idx = set(range(min(head, n))) | set(range(max(0, n - tail), n))
    for i, ln in enumerate(kept):
        if _SIGNAL.search(ln):
            keep_idx.update(range(max(0, i - 2), min(n, i + 3)))
    out = []
    last = -1
    for i in sorted(keep_idx):
        if i != last + 1:
            out.append("    … [%d lines omitted]" % (i - last - 1))
        out.append(kept[i])
        last = i
    if passes:
        out.append("[legion: %d passing/ok lines omitted]" % passes)
    result = "\n".join(out)
    if len(result) > max_chars:
        budget = max_chars - 200
        result = result[: budget // 3] + "\n    … [trimmed] …\n" + result[-(2 * budget // 3):]
    return result, {"raw": raw_len, "out": len(result), "squeezed": True, "lines": len(lines)}


def _task_row_to_dict(row, state):
    def load(text, default):
        try:
            return json.loads(text) if text else default
        except ValueError:
            return default
    out = dict(row)
    out["criteria"] = load(row.get("criteria_json"), [])
    out["scope"] = load(row.get("scope_json"), [])
    out["state"] = state
    return out


def _task_state(st, task_id):
    row = st.one("SELECT to_state FROM lifecycle_now WHERE task_id = ?", (task_id,))
    return row["to_state"] if row else None


def active_task(proj=None):
    proj = proj or project_root()
    st = _store.existing_repo(proj)
    if st is None:
        return {}
    try:
        row = st.one("SELECT * FROM tasks WHERE active = 1 AND status = 'open' LIMIT 1")
        if not row:
            return {}
        return _task_row_to_dict(row, _task_state(st, row["id"]))
    except Exception:
        return {}
    finally:
        st.close()


def _task_key(proj, task=None):
    t = task if task is not None else active_task(proj)
    if t:
        return "task:%s" % t["id"]
    return "branch:%s" % (_current_branch(proj) or "detached")


def record_event(proj, kind, data):
    data = data if isinstance(data, dict) else {"value": data}
    proj = proj or project_root()
    _store.append_event(proj, kind, data, session=data.get("session"), harness=data.get("harness"), task_id=data.get("task_id"))


def _is_typed(prompt):
    text = prompt if isinstance(prompt, str) else ""
    try:
        hooks = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "hooks")
        if hooks not in sys.path:
            sys.path.insert(0, hooks)
        import orders
        return bool(orders.typed(text))
    except Exception:
        return bool(text.strip())


def _latest_turn(st, session):
    return st.one("SELECT * FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", (session,))


def record_turn(event, cfg):
    proj = event.get("proj") or project_root(event.get("cwd"))
    if not _is_git(proj):
        return None
    if not _is_typed(event.get("prompt")):
        return None
    session = _session_id(event.get("session"))
    st = _store.try_repo(proj)
    if st is None:
        return None
    try:
        if st.newer:
            return None
        head = _head_sha(proj)
        fp = worktree_fingerprint(proj)
        files = _worktree_snapshot(proj, head, write=True)
        last = st.scalar("SELECT MAX(turn) FROM turns WHERE session = ?", (session,), 0)
        now = int(time.time())
        with st.transaction("record_turn") as tx:
            tx.execute(
                "INSERT INTO turns (session, turn, fp, head, files_json, prompt, reopened, nudges, last_nudge_seq, turn_calls, halted, task_nudged_json, ts) "
                "VALUES (?, ?, ?, ?, ?, ?, 0, 0, -99, 0, 0, '[]', ?)",
                (session, last + 1, fp or "", head or None, _store.canon(files), (event.get("prompt") or "")[:300], now),
            )
        task = st.one("SELECT id FROM tasks WHERE active = 1 AND status = 'open' LIMIT 1")
        if task and _task_state(st, task["id"]) == "blocked":
            with st.transaction("record_turn") as tx:
                tx.execute(
                    "INSERT INTO lifecycle (task_id, from_state, to_state, reason, writer, ts) VALUES (?, 'blocked', 'active', 'a new human turn', 'record_turn', ?)",
                    (task["id"], now),
                )
    except Exception as exc:
        _store.hook_error(event.get("harness"), "prompt", "record_turn", proj, "other", "%s: %s" % (type(exc).__name__, exc), "allowed")
    finally:
        st.close()
    return None


def resolve_python():
    for cand in (["py", "-3"], ["python"], ["python3"]):
        try:
            r = subprocess.run(cand + ["-c", ""], stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        except (OSError, subprocess.SubprocessError):
            continue
        if r.returncode == 0:
            return cand
    return [sys.executable] if sys.executable else ["python3"]


def signer_mode(cfg):
    value = _get_path(cfg or {}, "signer.mode", "unsigned")
    return value if value in ("unsigned", "signed") else "unsigned"


def verify_signature(action_digest, cfg, *, action="", request="", client=""):
    import signer as _signer
    return _signer.verify(action_digest, cfg, action=action, request=request, client=client)


def conditions_open(proj, branch):
    return None


_BROKER_STATUS = {"SUCCEEDED": "succeeded", "FAILED": "failed", "REJECTED": "refused", "CANCELLED": "cancelled", "TIMED_OUT": "failed"}


def _broker_objects(text):
    objs = []
    text = (text or "").strip()
    if not text:
        return objs
    try:
        whole = json.loads(text)
        objs.append(whole)
    except ValueError:
        for line in text.splitlines():
            line = line.strip()
            if line.startswith("{") or line.startswith("["):
                try:
                    objs.append(json.loads(line))
                except ValueError:
                    continue
    flat = []
    stack = list(objs)
    while stack:
        item = stack.pop(0)
        if isinstance(item, list):
            stack = list(item) + stack
        elif isinstance(item, dict):
            flat.append(item)
            for key in ("result", "event", "job", "jobs", "items", "payload"):
                if key in item and isinstance(item[key], (dict, list)):
                    stack.append(item[key])
    return flat


def _broker_read(row):
    exe = shutil.which("rustright")
    if not exe:
        return None
    if row.get("job_id"):
        args = [exe, "status", row["job_id"]]
    else:
        args = [exe, "list"]
    try:
        r = subprocess.run(args, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=2.0, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except (OSError, subprocess.SubprocessError) as exc:
        _store.hook_error("-", "pre_tool", "run_halt", None, "build", "broker store read failed: %s" % type(exc).__name__, "allowed")
        return None
    if r.returncode != 0:
        _store.hook_error("-", "pre_tool", "run_halt", None, "build", "broker store read exited %d" % r.returncode, "allowed")
        return None
    for obj in _broker_objects(r.stdout.decode("utf-8", "replace")):
        status = obj.get("status") or obj.get("state")
        if status not in _BROKER_STATUS:
            continue
        ident = obj.get("id") or obj.get("requestId") or obj.get("job_id") or obj.get("jobId")
        commit = obj.get("commit") or obj.get("commitSha")
        if row.get("job_id"):
            if ident != row["job_id"]:
                continue
        elif not (commit and commit == row.get("commit_sha")):
            continue
        code = obj.get("code")
        if not code and status == "REJECTED":
            reason = obj.get("reason")
            code = reason if isinstance(reason, str) and re.match(r"^[A-Z][A-Z0-9_]+$", reason) else None
        return {
            "status": _BROKER_STATUS[status], "job_id": ident, "exit_code": obj.get("exitCode"),
            "receipt_path": obj.get("receiptPath"), "refusal_code": code if status == "REJECTED" else None,
        }
    return None


GATE_PENDING = ("queued", "running", "testing", "unknown")
GATE_STATUS = {"pass": "succeeded", "code-failure": "failed", "infrastructure": "failed", "refused": "refused", "cancelled": "cancelled"}


def gate_outcome(obj):
    if not isinstance(obj, dict) or obj.get("status") in GATE_PENDING or not obj.get("status"):
        return None
    status = obj.get("status")
    outcome = obj.get("outcome")
    if outcome not in GATE_STATUS:
        outcome = status if status in ("pass", "refused", "cancelled") else "infrastructure"
    reason = obj.get("reason")
    if not reason:
        reason = next((s.get("reason") for s in obj.get("steps") or [] if isinstance(s, dict) and s.get("status") == "fail" and s.get("reason")), None)
    return {"status": GATE_STATUS[outcome], "outcome": outcome, "reason": reason if isinstance(reason, str) else None,
            "job_id": obj.get("job"), "exit_code": None, "receipt_path": None,
            "refusal_code": reason if outcome == "refused" and isinstance(reason, str) else None}


def _gate_read(row):
    exe = shutil.which("gate")
    if not exe:
        return None
    try:
        r = subprocess.run([exe, "status", row["job_id"], "--json"], stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=2.0, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except (OSError, subprocess.SubprocessError) as exc:
        _store.hook_error("-", "pre_tool", "run_halt", None, "build", "gate status read failed: %s" % type(exc).__name__, "allowed")
        return None
    try:
        obj = json.loads(r.stdout.decode("utf-8", "replace"))
    except ValueError:
        return None
    found = gate_outcome(obj)
    if found is not None and found.get("job_id") not in (None, row["job_id"]):
        return None
    return found


def broker_result(proj, kind):
    proj = proj or project_root()
    key = _store.repo_key(proj)
    if not key:
        return None
    st = _store.try_repo(proj)
    if st is None:
        return None
    try:
        sql = ("SELECT id, status, commit_sha, job_id, tree, receipt_path, refusal_code, outcome, reason FROM runs "
               "WHERE repo_key = ? AND kind = ? AND status IN ('succeeded','failed','refused') ORDER BY id DESC LIMIT 1")
        newest = st.one(sql, (key, kind))
        floor = newest["id"] if newest else 0
        pending = st.one("SELECT * FROM runs WHERE repo_key = ? AND kind = ? AND status = 'submitted' AND id > ? ORDER BY id DESC LIMIT 1", (key, kind, floor))
        if pending is not None and not st.newer:
            go_gate = kind.startswith("gate:") and bool(pending.get("job_id")) and shutil.which("gate") is not None
            found = _gate_read(pending) if go_gate else _broker_read(pending)
            if found is not None:
                now = int(time.time())
                try:
                    st.execute(
                        "run_halt",
                        "UPDATE runs SET status = ?, exit_code = ?, refusal_code = ?, receipt_path = ?, job_id = COALESCE(job_id, ?), outcome = ?, reason = ?, source = 'broker-store', result_at = ? WHERE id = ? AND status = 'submitted'",
                        (found["status"], found["exit_code"], found["refusal_code"], found["receipt_path"], found["job_id"], found.get("outcome"), found.get("reason"), now, pending["id"]),
                    )
                except Exception as exc:
                    _store.hook_error("-", "pre_tool", "run_halt", proj, "build", "broker-store write failed: %s" % type(exc).__name__, "allowed")
                newest = st.one(sql, (key, kind))
        if newest is None:
            return None
        out = {"result": "pass" if newest["status"] == "succeeded" else "fail", "commit": newest["commit_sha"], "run_id": newest["id"]}
        for src, dst in (("job_id", "job_id"), ("tree", "tree"), ("receipt_path", "receipt"), ("refusal_code", "code"), ("outcome", "outcome"), ("reason", "reason")):
            if newest.get(src):
                out[dst] = newest[src]
        return out
    except Exception:
        return None
    finally:
        st.close()


_BACKENDS = {
    "typesafe": {"url": lambda: os.environ.get("TYPESAFE_BASE_URL", "https://api.typesafe.ai").rstrip("/") + "/v1/systemone",
                 "key": ("TYPESAFE_API_KEY",), "model": "jev-latest"},
    "subq": {"url": lambda: os.environ.get("SUBQ_BASE_URL", "https://api.subq.ai/v1").rstrip("/") + "/systemone",
             "key": ("SUBQ_API_KEY", "SUBQUADRATIC_API_KEY"), "model": "subq-snap-1.2"},
    "openrouter": {"url": lambda: "https://openrouter.ai/api/alpha/decisions",
                   "key": ("OPENROUTER_API_KEY",), "model": "typesafe/jev-1.13"},
    "scaledown": {"url": lambda: os.environ.get("SCALEDOWN_BASE_URL", "https://api.scaledown.xyz").rstrip("/") + "/v1/scaledown",
                  "key": ("SCALEDOWN_API_KEY", "DECISIONS_API_KEY"), "model": "classify-1", "auth": "x-api-key", "text_state": True},
    "scaledown-or": {"url": lambda: "https://openrouter.ai/api/alpha/decisions",
                     "key": ("OPENROUTER_API_KEY",), "model": "scaledown/classify-1"},
    "cloudflare": {"url": lambda: "https://api.cloudflare.com/client/v4/accounts/%s/ai/run/@cf/cloudflare/{model}" % os.environ.get("CLOUDFLARE_ACCOUNT_ID", "MISSING_ACCOUNT_ID"),
                   "key": ("CLOUDFLARE_API_TOKEN",), "model": "clef-flash"},
    "systemone": {"url": lambda: os.environ.get("LEGION_DECIDE_URL", "http://127.0.0.1:8088/v1/systemone"),
                  "key": ("LEGION_DECIDE_KEY",), "model": os.environ.get("LEGION_DECIDE_MODEL", "laya")},
}


class _DecideError(Exception):
    pass


def _cache_dir():
    d = os.path.join(_store.legion_home(), "cache")
    os.makedirs(d, exist_ok=True)
    return d


def _env_key(names):
    for n in names:
        v = os.environ.get(n) or os.environ.get("CLAUDE_PLUGIN_OPTION_" + n)
        if v:
            return v
    return None


def _resolve_backend(cfg):
    d = cfg["decide"]
    want = (os.environ.get("LEGION_DECIDE_BACKEND") or d.get("backend") or "off").lower()
    if want in ("off", "none", ""):
        return None, None
    if want == "auto":
        if os.environ.get("LEGION_DECIDE_URL"):
            want = "systemone"
        elif _env_key(("SCALEDOWN_API_KEY", "DECISIONS_API_KEY")):
            want = "scaledown"
        elif _env_key(("SUBQ_API_KEY", "SUBQUADRATIC_API_KEY")):
            want = "subq"
        elif _env_key(("TYPESAFE_API_KEY",)):
            want = "typesafe"
        elif _env_key(("OPENROUTER_API_KEY",)):
            want = "openrouter"
        elif _env_key(("CLOUDFLARE_API_TOKEN",)) and os.environ.get("CLOUDFLARE_ACCOUNT_ID"):
            want = "cloudflare"
        else:
            return None, None
    if want not in _BACKENDS:
        return None, None
    spec = _BACKENDS[want]
    if want != "systemone" and not _env_key(spec["key"]):
        return None, None
    model = os.environ.get("LEGION_DECIDE_MODEL") or d.get("model") or spec["model"]
    return want, model


def _read_plain_json(path):
    try:
        with open(path, encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return {}


def _breaker_path():
    return os.path.join(_cache_dir(), "breaker.json")


def _breaker_open():
    return _read_plain_json(_breaker_path()).get("open_until", 0) > time.time()


def _breaker_record(ok, cfg):
    p = _breaker_path()
    b = _read_plain_json(p)
    if ok:
        if b:
            try:
                os.remove(p)
            except OSError:
                pass
        return
    b["fails"] = b.get("fails", 0) + 1
    if b["fails"] >= cfg["decide"]["breaker_failures"]:
        b["open_until"] = time.time() + cfg["decide"]["breaker_cooldown_s"]
        b["fails"] = 0
    try:
        with open(p, "w") as f:
            json.dump(b, f)
    except OSError:
        pass


def _finite_prob(x):
    return isinstance(x, (int, float)) and math.isfinite(x) and -1e-6 <= x <= 1 + 1e-6


def _normalize_answer(qtype, a, criteria):
    if not isinstance(a, dict):
        return None
    if qtype == "noul":
        for k in ("noul", "probability", "p", "yes", "value"):
            if _finite_prob(a.get(k)):
                return {"type": "noul", "p": float(a[k])}
        return None
    probs = a.get("probabilities") or a.get("probs") or {}
    if probs and not all(_finite_prob(v) for v in probs.values()):
        return None
    if probs and abs(sum(probs.values()) - 1.0) > 0.05:
        return None
    conf = a.get("confidence")
    if qtype == "choice":
        choice = a.get("choice") or a.get("selected") or a.get("answer")
        if not choice and probs:
            choice = max(probs, key=probs.get)
        if not choice:
            return None
        top = probs.get(choice, conf if _finite_prob(conf) else 0.0)
        return {"type": "choice", "choice": choice, "p": float(top), "probs": probs,
                "confidence": float(conf) if _finite_prob(conf) else float(top)}
    if qtype == "score":
        score = a.get("score")
        if not isinstance(score, (int, float)):
            return None
        legend = a.get("legend") or {}
        idx = int(round(score))
        level = legend.get(str(idx)) or (criteria[idx] if isinstance(criteria, list) and 0 <= idx < len(criteria) else str(idx))
        return {"type": "score", "score": float(score), "level": level, "index": idx, "probs": probs,
                "confidence": float(conf) if _finite_prob(conf) else 0.0}
    return None


def _render_state_text(state):
    if isinstance(state, str):
        return state
    out = []

    def walk(obj, path):
        if isinstance(obj, dict):
            for k, v in obj.items():
                walk(v, "%s.%s" % (path, k) if path else str(k))
        elif isinstance(obj, list) and all(not isinstance(x, (dict, list)) for x in obj):
            out.append("### %s\n" % path + "\n".join("- %s" % x for x in obj))
        elif isinstance(obj, list):
            for i, v in enumerate(obj):
                walk(v, "%s.%d" % (path, i))
        else:
            out.append("### %s\n%s" % (path, obj))

    walk(state, "")
    return "\n\n".join(out)


def _fold_criteria(q):
    if q.get("type") == "noul" and isinstance(q.get("criteria"), dict):
        c = q["criteria"]
        q = dict((k, v) for k, v in q.items() if k != "criteria")
        q["instructions"] = ("%s Answer yes when: %s Answer no when: %s" % (q.get("instructions", ""), c.get("true", "yes"), c.get("false", "no"))).strip()
    return q


def _usage(rec):
    try:
        rec["ts"] = round(time.time(), 3)
        with open(os.path.join(_cache_dir(), "decide-usage.jsonl"), "a") as f:
            f.write(json.dumps(rec) + "\n")
    except (OSError, ValueError):
        pass


def decide(state, questions, *, timeout=None, hook=False, cfg=None, label=""):
    try:
        return _decide(state, questions, timeout, hook, cfg, label)
    except _DecideError:
        if hook:
            return None
        raise
    except Exception as exc:
        if hook:
            return None
        raise _DecideError("decision request failed: %s" % exc)


decide.DecideError = _DecideError


def _decide(state, questions, timeout, hook, cfg, label):
    cfg = cfg or load_config()
    if cfg["decide"].get("local_only") or os.environ.get("LEGION_DECIDE_LOCAL_ONLY", "").strip().lower() in ("1", "true", "yes", "on"):
        if hook:
            return None
        raise _DecideError("decision model is in local-only mode, which the Go client implements; this reference client sent nothing")
    backend, model = _resolve_backend(cfg)
    size = len(json.dumps(state, ensure_ascii=False)) if not isinstance(state, str) else len(state)
    lb = cfg["decide"].get("long_backend")
    if size > cfg["decide"].get("long_context_chars", 90000) and lb in _BACKENDS and backend != lb and _env_key(_BACKENDS[lb]["key"]):
        backend, model = lb, _BACKENDS[lb]["model"]
    if not backend:
        if hook:
            return None
        raise _DecideError("decision model is off; set decide.backend in .legion/config.json or LEGION_DECIDE_BACKEND")
    if _breaker_open():
        if hook:
            return None
        raise _DecideError("circuit breaker open after repeated failures; retry later")
    body = {"model": model, "state": state, "questions": questions}
    key = hashlib.sha256(json.dumps([backend, body], sort_keys=True, ensure_ascii=False).encode("utf-8")).hexdigest()
    cpath = os.path.join(_cache_dir(), "decide", key[:2], key + ".json")
    cached = _read_plain_json(cpath)
    shadow = bool(cfg["decide"].get("shadow", True))
    if cached and time.time() - cached.get("ts", 0) < cfg["decide"]["cache_ttl_s"]:
        _usage({"backend": backend, "model": model, "label": label, "cache": True, "n": len(questions)})
        if hook and shadow:
            return None
        return cached["answers"]
    spec = _BACKENDS[backend]
    url = spec["url"]()
    if backend == "cloudflare":
        url = url.replace("{model}", model)
        payload = {"state": state, "questions": questions}
    elif spec.get("text_state"):
        payload = {"model": model, "state": {"text": _render_state_text(state)},
                   "questions": dict((qid, _fold_criteria(q)) for qid, q in questions.items())}
    else:
        payload = body
    headers = {"Content-Type": "application/json", "User-Agent": "legion/1.0"}
    k = _env_key(spec["key"])
    if k:
        if spec.get("auth") == "x-api-key":
            headers["x-api-key"] = k
        else:
            headers["Authorization"] = "Bearer " + k
    t = timeout or (cfg["decide"]["hook_timeout_s"] if hook else cfg["decide"]["timeout_s"])
    t0 = time.time()
    import urllib.error
    import urllib.request
    try:
        req = urllib.request.Request(url, data=json.dumps(payload).encode("utf-8"), headers=headers, method="POST")
        with urllib.request.urlopen(req, timeout=t) as resp:
            data = json.loads(resp.read().decode("utf-8", "replace"))
    except (urllib.error.URLError, TimeoutError, OSError, ValueError) as e:
        _breaker_record(False, cfg)
        _usage({"backend": backend, "model": model, "label": label, "error": str(e)[:200], "ms": int((time.time() - t0) * 1000)})
        if hook:
            return None
        raise _DecideError("%s request failed: %s" % (backend, e))
    if isinstance(data, dict) and isinstance(data.get("result"), dict):
        data = data["result"]
    raw = data.get("answers") if isinstance(data, dict) else None
    if not isinstance(raw, dict):
        _breaker_record(False, cfg)
        if hook:
            return None
        raise _DecideError("unexpected response shape: %s" % str(data)[:300])
    answers = {}
    for qid, q in questions.items():
        norm = _normalize_answer(q.get("type", ""), raw.get(qid), q.get("criteria"))
        if norm is not None:
            answers[qid] = norm
    _breaker_record(True, cfg)
    usage = data.get("usage") or {}
    _usage({"backend": backend, "model": data.get("model", model), "label": label, "n": len(questions), "ok": len(answers),
            "ms": int((time.time() - t0) * 1000), "in_tok": usage.get("input_tokens"), "cost": usage.get("cost")})
    try:
        os.makedirs(os.path.dirname(cpath), exist_ok=True)
        with open(cpath, "w") as f:
            json.dump({"ts": time.time(), "answers": answers}, f)
    except OSError:
        pass
    if hook and shadow:
        _usage({"backend": backend, "model": data.get("model", model), "label": label, "shadow": True,
                "answers": dict((qk, dict((kk, vv) for kk, vv in qv.items() if kk in ("choice", "p", "score", "level"))) for qk, qv in answers.items())})
        return None
    return answers


def _noul(instructions, yes=None, no=None):
    q = {"type": "noul", "instructions": instructions}
    if yes or no:
        q["criteria"] = {"true": yes or "Yes.", "false": no or "No."}
    return q
