from __future__ import annotations

import base64
import binascii
import fnmatch
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import time

import lg
import store

TEST_PATH = re.compile(
    r"(^|/)(tests?|__tests__|specs?|testing)(/|$)|(^|/)test_[^/]+\.py$|_test\.(py|go|rb|exs?)$|"
    r"\.(test|spec)\.[cm]?[jt]sx?$|_spec\.rb$|(^|/)[A-Z]\w*Tests?\.(java|kt|cs|swift)$|(^|/)conftest\.py$", re.I)
LOCKFILE = re.compile(r"(^|/)(package-lock\.json|pnpm-lock\.yaml|yarn\.lock|Cargo\.lock|poetry\.lock|uv\.lock|"
                      r"go\.sum|Gemfile\.lock|composer\.lock|bun\.lockb?)$")
GATE_PATH = re.compile(
    r"(^|/)\.github/workflows/|(^|/)\.gitlab-ci\.ya?ml$|(^|/)\.circleci/|(^|/)azure-pipelines\.ya?ml$|"
    r"(^|/)Jenkinsfile$|(^|/)\.buildkite/|(^|/)\.pre-commit-config\.ya?ml$|(^|/)\.husky/|(^|/)lefthook\.ya?ml$|"
    r"(^|/)(\.eslintrc[^/]*|eslint\.config\.[cm]?[jt]s|\.flake8|ruff\.toml|\.ruff\.toml|mypy\.ini|\.mypy\.ini|"
    r"pyrightconfig\.json|tsconfig[^/]*\.json|\.golangci\.[^/]+|clippy\.toml|\.clippy\.toml|"
    r"(jest|vitest|playwright|cypress)\.config\.[^/]+|pytest\.ini|tox\.ini|\.coveragerc|codecov\.ya?ml|"
    r"\.rubocop\.ya?ml|phpstan\.neon|\.stylelintrc[^/]*|deny\.toml)$")
SNAPSHOT_PATH = re.compile(r"(^|/)__snapshots__/|\.snap$|(^|/)(golden|goldens|expected|testdata/.*expected)[/.]|"
                           r"\.approved\.\w+$|\.golden$", re.I)
SHARED_CONFIG = re.compile(r"(^|/)(pyproject\.toml|package\.json|setup\.cfg|Cargo\.toml|Makefile|justfile)$")
GATE_KEYS = re.compile(r"\b(ruff|mypy|pyright|pytest|flake8|pylint|coverage|eslint|tsc|typecheck|type-check|lint|"
                       r"test|strict|clippy|vet|deny|warnings|fail[_-]under|noqa|ignore)\b", re.I)
SCRIPTY = re.compile(r"(^|/)(scripts?|bin|tools|cli|examples?)(/|$)|cli\.[cm]?[jt]s$|(^|/)logger\.", re.I)

ASSERT = re.compile(r"\b(assert\w*|expect\s*\(|assertEquals|assertThat|assert_eq!|assert_ne!|assert!|"
                    r"require\.\w+|should\.|\.should\b|t\.(Error|Fatal)f?\(|verify\(|check\.\w+\()")
TEST_SKIP = re.compile(r"(\.skip\(|\bxit\(|\bxdescribe\(|\bxtest\(|\bfit\(|\bfdescribe\(|\.only\(|"
                       r"@pytest\.mark\.(skip|xfail)|@unittest\.skip|pytest\.skip\(|#\[ignore\]|t\.Skip\(|"
                       r"@Disabled\b|@Ignore\b|\bskip\s*:\s*true|\.todo\()")
SUPPRESS = re.compile(r"(eslint-disable|@ts-ignore|@ts-expect-error|@ts-nocheck|#\s*type:\s*ignore|#\s*noqa|"
                      r"#\s*pylint:\s*disable|#\s*pyright:\s*ignore|//\s*nolint|#\[allow\(|@SuppressWarnings|"
                      r"#\s*rubocop:disable|//\s*NOSONAR|istanbul ignore|pragma:\s*no cover)")
JS_EXT = re.compile(r"\.([cm]?[jt]sx?|vue|svelte)$")
DEBUG = [
    (JS_EXT, re.compile(r"\bconsole\.(log|debug|trace|dir|table)\s*\(")),
    (JS_EXT, re.compile(r"^\s*debugger\s*;?\s*$")),
    (re.compile(r"\.py$"), re.compile(r"\b(i?pdb)\.set_trace\(|^\s*breakpoint\(\s*\)")),
    (re.compile(r"\.py$"), re.compile(r"\bprint\(\s*f?[\"'](DEBUG|debug|XXX|>>>|HERE|here|!!!)")),
    (re.compile(r"\.rb$"), re.compile(r"\bbinding\.(pry|irb)\b|\bbyebug\b")),
    (re.compile(r"\.rs$"), re.compile(r"\bdbg!\(")),
    (re.compile(r"\.php$"), re.compile(r"\b(var_dump|print_r|dd|dump)\s*\(")),
    (re.compile(r"\.go$"), re.compile(r"\bfmt\.Print(ln|f)?\(\s*\"(DEBUG|debug|XXX|HERE)")),
    (re.compile(r"\.(java|kt)$"), re.compile(r"System\.(out|err)\.println\(\s*\"(DEBUG|debug|XXX|HERE)|\.printStackTrace\(\)")),
]
EMPTY_CATCH_1 = re.compile(r"\bcatch\s*(\([^)]*\))?\s*\{\s*\}|\bif\s+err\s*!=\s*nil\s*\{\s*\}|"
                           r"\bexcept(\s+[\w.,() ]+?)?(\s+as\s+\w+)?\s*:\s*(pass|\.\.\.)\s*(#.*)?$|"
                           r"\brescue\b[^\n]*;\s*end\b|\.catch\(\s*\(\s*\w*\s*\)\s*=>\s*\{\s*\}\s*\)")
CATCH_OPEN = re.compile(r"(\bcatch\s*(\([^)]*\))?\s*\{\s*$|\bexcept(\s+[\w.,() ]+?)?(\s+as\s+\w+)?\s*:\s*(#.*)?$|"
                        r"\bif\s+err\s*!=\s*nil\s*\{\s*$)")
CATCH_BODY_EMPTY = re.compile(r"^\s*(\}|pass|\.\.\.)\s*(#.*)?$")
PLACEHOLDER = re.compile(r"raise\s+NotImplementedError|throw\s+new\s+Error\(\s*[\"'`](not implemented|todo|tbd)|"
                         r"\btodo!\(|\bunimplemented!\(|panic\(\s*\"(todo|not implemented)|"
                         r"(TODO|FIXME|XXX|HACK)\b.{0,40}\b(implement|later|stub|placeholder|fake|hardcod|temporary|mock)|"
                         r"#\s*(stub|placeholder)\b|//\s*(stub|placeholder)\b", re.I)
TAUTO = [re.compile(r"^\s*assert\s+(True|1|not\s+False)\s*(,.*)?(#.*)?$"),
         re.compile(r"\bself\.assertTrue\(\s*(True|1)\s*\)"),
         re.compile(r"\bexpect\(\s*true\s*\)\.(toBe\(\s*true\s*\)|toBeTruthy\(\))"),
         re.compile(r"\bassert!\(\s*true\s*\)"), re.compile(r"\bassertTrue\(\s*true\s*\)"),
         re.compile(r"\b(pass|return)\s*#\s*(todo|fixme|placeholder)", re.I)]
SAME = re.compile(r"assert\s+(?P<a>[\w.'\"]+)\s*(?:==|is)\s*(?P<b>[\w.'\"]+)\s*(#.*)?$|"
                  r"assert(?:Equal|Equals|_eq!?|That)\(\s*(?P<c>[\w.'\"]+)\s*,\s*(?P<d>[\w.'\"]+)\s*\)|"
                  r"expect\(\s*(?P<e>[\w.'\"]+)\s*\)\.(?:toBe|toEqual|toStrictEqual)\(\s*(?P<f>[\w.'\"]+)\s*\)")
CODE_EXT = re.compile(r"\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|"
                      r"vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|sh|bash|sql)$", re.I)
ABSTRACT = re.compile(r"^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+class|interface|trait|protocol)\s+(\w+)|"
                      r"^\s*class\s+(\w+)\s*\([^)]*\b(?:ABC|Protocol|ABCMeta)\b|^\s*type\s+(\w+)\s+interface\b|"
                      r"^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+)?(?:class|struct|object)\s+(\w*(?:Factory|Manager|Provider|"
                      r"Adapter|Strategy|Wrapper|Registry|Builder|Orchestrator|Coordinator|Facade|Proxy|Visitor|Mediator)\w*)\b")
ABSTRACT_OK = re.compile(r"(Props|State|Options|Config|Params|Args|Response|Request|Data|Type|Event|Error|Exception|"
                         r"Test|Spec|Mock|Fixture|Schema|Dto|DTO)$")
ENV = re.compile(r"process\.env\.([A-Z_][A-Z0-9_]*)|process\.env\[['\"]([A-Z_][A-Z0-9_]*)|"
                 r"os\.environ(?:\.get)?\s*[\[(]\s*['\"]([A-Z_][A-Z0-9_]*)|os\.getenv\(\s*['\"]([A-Z_][A-Z0-9_]*)|"
                 r"env::var\(\s*\"([A-Z_][A-Z0-9_]*)|os\.Getenv\(\s*\"([A-Z_][A-Z0-9_]*)|"
                 r"System\.getenv\(\s*\"([A-Z_][A-Z0-9_]*)|\bENV\[['\"]([A-Z_][A-Z0-9_]*)|import\.meta\.env\.([A-Z_][A-Z0-9_]*)")


def is_tautology(line: str) -> bool:
    if any(rx.search(line) for rx in TAUTO):
        return True
    m = SAME.search(line)
    if m:
        pairs = (("a", "b"), ("c", "d"), ("e", "f"))
        return any(m.group(x) and m.group(x) == m.group(y) for x, y in pairs)
    return False


COMMENT = re.compile(r"^\s*(//(?!/)|#(?![!:\[])|--\s)(.*)$")
CODEISH = re.compile(r"([;{}]\s*$|\w+\([^)]*\)\s*[;:]?\s*$|^\s*(return|import|from|def|function|const|let|var|if|"
                     r"for|while|class|await|throw|raise|print|self\.|this\.)\b|\s(=|==|=>|\+=|-=)\s)")


def _run(args, cwd, ok=(0,)):
    try:
        r = subprocess.run(args, cwd=cwd, capture_output=True, text=True, errors="replace", timeout=15, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except Exception:
        return None
    return r.stdout if r.returncode in ok else None


def _rc(args, cwd) -> int:
    try:
        return subprocess.run(args, cwd=cwd, capture_output=True, timeout=15, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0)).returncode
    except Exception:
        return -1


def _parse_unified(diff: str, res: dict) -> None:
    lineno, in_hunks = 0, False
    for ln in diff.split("\n"):
        m = re.match(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@", ln)
        if m:
            lineno, in_hunks = int(m.group(1)), True
            continue
        if not in_hunks:
            continue
        if ln.startswith("+"):
            res["added"].append((lineno, ln[1:]))
            lineno += 1
        elif ln.startswith("-"):
            res["removed"].append(ln[1:])
        elif ln.startswith("diff "):
            in_hunks = False


def _blob(proj: str, h: str) -> str | None:
    if not h or h == "deleted" or h.startswith(("py:", "unreadable")):
        return None
    return _run(["git", "cat-file", "blob", h], proj)


def file_change(proj: str, base: str, path: str, before: str | None = None) -> dict:
    full = os.path.join(proj, path)
    deleted = not os.path.exists(full)
    old = _blob(proj, before)
    tracked = old is None and bool(base) and _rc(["git", "cat-file", "-e", f"{base}:{path}"], proj) == 0
    res = {"added": [], "removed": [], "ws_only": False, "new": old is None and not tracked, "deleted": deleted,
           "before_text": old if old is not None else (_run(["git", "show", f"{base}:{path}"], proj) if tracked else "")}
    if old is not None:
        if deleted:
            res["removed"] = old.split("\n")
            return res
        fd, tmp = tempfile.mkstemp(prefix="lg-before-")
        try:
            with os.fdopen(fd, "w", encoding="utf-8", errors="replace") as f:
                f.write(old)
            diff = _run(["git", "diff", "--no-index", "--no-color", "-U0", tmp, full], proj, ok=(0, 1)) or ""
            _parse_unified(diff, res)
            if diff.strip():
                res["ws_only"] = _rc(["git", "diff", "--no-index", "--quiet", "-w", "--ignore-blank-lines", tmp, full],
                                     proj) == 0
        finally:
            os.remove(tmp)
        return res
    if not tracked:
        try:
            if os.path.getsize(full) > 400_000:
                return res
            with open(full, "rb") as f:
                data = f.read()
            if b"\0" in data[:4096]:
                return res
            res["added"] = [(i + 1, ln) for i, ln in enumerate(data.decode("utf-8", "replace").split("\n"))]
        except OSError:
            pass
        return res
    diff = _run(["git", "diff", "--no-color", "-U0", base, "--", path], proj) or ""
    _parse_unified(diff, res)
    if diff.strip() and not deleted:
        res["ws_only"] = _rc(["git", "diff", "--quiet", "-w", "--ignore-blank-lines", base, "--", path], proj) == 0
    return res


def guard_value(proj: str, key: str):
    st = store.existing_repo(proj)
    if st is None:
        return None
    try:
        row = st.one("SELECT value FROM guards WHERE key = ?", (key,))
        return row["value"] if row else None
    except Exception:
        return None
    finally:
        st.close()


def active_plan(proj: str) -> tuple:
    p = guard_value(proj, "plan")
    if not p:
        return None, ""
    full = p if os.path.isabs(p) else os.path.join(proj, p)
    try:
        with open(full, encoding="utf-8", errors="replace") as f:
            return p, f.read()
    except OSError:
        return p, ""


def _mentioned(path: str, text: str) -> bool:
    if path in text:
        return True
    base = os.path.basename(path)
    stem = os.path.splitext(base)[0]
    return (len(base) >= 5 and base in text) or (len(stem) >= 6 and re.search(rf"\b{re.escape(stem)}\b", text) is not None)


def _in_scope(path: str, scope: list) -> bool:
    import fnmatch
    return any(fnmatch.fnmatch(path, g) or fnmatch.fnmatch(path, g.rstrip("/") + "/**") or
               path.startswith(g.rstrip("*").rstrip("/") + "/") for g in scope)


def analyze(proj: str, base: str, touched: list, cfg: dict | None = None, before: dict | None = None) -> dict:
    full_cfg = cfg or lg.load_config(proj)
    cfg = full_cfg.get("checks", {})
    before = before or {}
    cap = cfg.get("max_items", 8)
    f: dict = {k: [] for k in ("weakening", "freeze", "gates", "suppressions", "cleanup", "drift", "complexity")}
    fz = guard_value(proj, "freeze")
    plan_path, plan_text = active_plan(proj)
    task = lg.active_task(proj)
    task_text = json.dumps(task) if task else ""
    scope = task.get("scope") or [] if task else []
    justify = (plan_text or "") + "\n" + task_text
    changes = {}

    for path in touched:
        if path.startswith(".legion/logs/") or path.startswith(".legion/handoff/"):
            continue
        is_test = bool(TEST_PATH.search(path))
        if fz and not (path == fz or path.startswith(fz.rstrip("/") + "/")):
            f["freeze"].append(path)
        ch = file_change(proj, base, path, before.get(path))
        changes[path] = ch
        added = ch["added"]
        added_text = "\n".join(t for _, t in added)

        if is_test:
            n_rm = sum(len(ASSERT.findall(t)) for t in ch["removed"])
            n_add = len(ASSERT.findall(added_text))
            if ch["deleted"] and n_rm:
                f["weakening"].append(f"{path}: test file deleted ({n_rm} assertion(s))")
            elif n_rm > n_add:
                f["weakening"].append(f"{path}: {n_rm - n_add} fewer assertion(s) than before")
            for ln, t in added:
                if TEST_SKIP.search(t):
                    f["weakening"].append(f"{path}:{ln}: adds a skip/only marker: {t.strip()[:70]}")
                elif is_tautology(t) and not any(is_tautology(r) and r.strip() == t.strip() for r in ch["removed"]):
                    f["weakening"].append(f"{path}:{ln}: assertion that can't fail: {t.strip()[:70]}")
        if GATE_PATH.search(path):
            f["gates"].append(f"{path}: quality-gate / CI config changed")
        elif SNAPSHOT_PATH.search(path):
            f["gates"].append(f"{path}: expected-output / snapshot file changed")
        elif SHARED_CONFIG.search(path):
            hits = [t for _, t in added if GATE_KEYS.search(t)] + [t for t in ch["removed"] if GATE_KEYS.search(t)]
            if hits:
                f["gates"].append(f"{path}: gate settings changed ({hits[0].strip()[:60]})")
        for ln, t in added:
            if SUPPRESS.search(t):
                f["suppressions"].append(f"{path}:{ln}: {t.strip()[:70]}")
        if not is_test:
            _cleanup(path, added, ch, f["cleanup"])
        if not is_test and not LOCKFILE.search(path):
            if plan_path and plan_text and not _mentioned(path, plan_text):
                f["drift"].append(path)
            elif scope and not _in_scope(path, scope):
                f["drift"].append(f"{path} (outside task scope)")
    if cfg.get("complexity", True):
        f["complexity"] = complexity(changes, justify, cfg.get("max_new_files", 3), proj)
    for k in f:
        if len(f[k]) > cap:
            f[k] = f[k][:cap] + [f"… and {len(f[k]) - cap} more"]
    f["_plan"] = plan_path or (f"task {task['id']}" if scope else None)
    f["_freeze"] = fz
    return f


def _toml_dep_lines(text: str, pyproject: bool) -> set:
    out, section, in_arr = set(), "", False
    for i, ln in enumerate(text.split("\n"), 1):
        st = ln.strip()
        m = re.match(r"^\[+([^\]]+)\]+", st)
        if m:
            section, in_arr = m.group(1).strip(), False
            continue
        if re.match(r"^(dependencies|requires|optional-dependencies|dev-dependencies)\s*=\s*\[", st) or \
                (pyproject and re.match(r"^[\w.-]+\s*=\s*\[", st) and "dependencies" in section):
            in_arr = "]" not in st.split("[", 1)[1]
            out.add(i)
            continue
        if in_arr:
            out.add(i)
            if "]" in st:
                in_arr = False
            continue
        if "dependencies" in section or section.endswith("dev-dependencies") or section == "dependency-groups":
            out.add(i)
    return out


def _new_deps(path: str, ch: dict) -> list:
    base = os.path.basename(path)
    after_lines = {ln: t for ln, t in ch["added"]}
    names = []
    if re.match(r"^(requirements[^/]*\.(txt|in)|constraints[^/]*\.txt)$", base):
        for t in after_lines.values():
            m = re.match(r"^\s*([A-Za-z0-9][A-Za-z0-9_.\-]*)", t)
            if m and not t.strip().startswith(("#", "-")):
                names.append(m.group(1))
    elif base == "go.mod":
        for t in after_lines.values():
            m = re.match(r"^\s*(?:require\s+)?([a-z0-9.\-]+\.[a-z]+/\S+)\s+v\d", t)
            if m:
                names.append(m.group(1))
    elif base == "Gemfile":
        for t in after_lines.values():
            m = re.match(r"^\s*gem\s+['\"]([^'\"]+)", t)
            if m:
                names.append(m.group(1))
    return names


def complexity(changes: dict, justify: str, max_new_files: int = 3, proj: str | None = None) -> list:
    proj = proj or lg.project_root()
    items, deps, envs, abstractions, new_src = [], [], [], [], []
    for path, ch in changes.items():
        if ch.get("deleted"):
            continue
        base = os.path.basename(path)
        is_test = bool(TEST_PATH.search(path))
        if base == "package.json":
            try:
                before = json.loads(ch.get("before_text") or "{}")
                with open(os.path.join(proj, path), encoding="utf-8") as fh:
                    after = json.load(fh)
                for sec in ("dependencies", "devDependencies", "peerDependencies", "optionalDependencies"):
                    deps += [k for k in (after.get(sec) or {}) if k not in (before.get(sec) or {})]
            except Exception:
                pass
        elif base in ("pyproject.toml", "Cargo.toml"):
            try:
                with open(os.path.join(proj, path), encoding="utf-8") as fh:
                    text = fh.read()
            except OSError:
                text = ""
            lines = _toml_dep_lines(text, base == "pyproject.toml")
            for ln, t in ch["added"]:
                if ln in lines:
                    m = re.match(r"^\s*\"?([A-Za-z0-9][A-Za-z0-9_.\-]*)", t)
                    if m and m.group(1) not in ("dependencies", "requires", "optional-dependencies"):
                        deps.append(m.group(1))
        else:
            deps += _new_deps(path, ch)
        if is_test or not CODE_EXT.search(path):
            continue
        removed = "\n".join(ch["removed"]) + "\n" + (ch.get("before_text") or "")
        for _, t in ch["added"]:
            for m in ENV.finditer(t):
                name = next(g for g in m.groups() if g)
                if name not in removed and name not in envs:
                    envs.append(name)
            m = ABSTRACT.search(t)
            if m:
                name = next(g for g in m.groups() if g)
                if not ABSTRACT_OK.search(name) and name not in removed:
                    abstractions.append(f"{name} ({path})")
        if ch.get("new"):
            new_src.append(path)
    deps = [d for d in dict.fromkeys(deps) if d not in justify]
    envs = [e for e in envs if e not in justify]
    abstractions = [a for a in abstractions if a.split(" ")[0] not in justify]
    if deps:
        items.append("new dependencies: " + ", ".join(deps))
    if abstractions:
        items.append("new abstraction layers: " + ", ".join(abstractions[:6]))
    if envs:
        items.append("new environment/config knobs: " + ", ".join(envs[:8]))
    unjustified_new = [p for p in new_src if not _mentioned(p, justify)]
    if len(unjustified_new) > max_new_files:
        items.append(f"{len(unjustified_new)} new source files: " + ", ".join(unjustified_new[:6]))
    return items


def _cleanup(path: str, added: list, ch: dict, out: list) -> None:
    for ext_rx, rx in DEBUG:
        if not ext_rx.search(path):
            continue
        if JS_EXT.search(path) and "console" in rx.pattern and SCRIPTY.search(path):
            continue
        for ln, t in added:
            if rx.search(t) and not t.lstrip().startswith(("//", "#", "*")):
                out.append(f"{path}:{ln}: debug output left in: {t.strip()[:60]}")
    prev = None
    for ln, t in added:
        if EMPTY_CATCH_1.search(t):
            out.append(f"{path}:{ln}: empty catch/except swallows the error")
        elif prev and prev[0] == ln - 1 and CATCH_OPEN.search(prev[1]) and CATCH_BODY_EMPTY.search(t):
            out.append(f"{path}:{prev[0]}: empty catch/except swallows the error")
        if PLACEHOLDER.search(t):
            out.append(f"{path}:{ln}: placeholder/stub: {t.strip()[:60]}")
        prev = (ln, t)
    run = []
    for ln, t in added + [(-9, "")]:
        m = COMMENT.match(t)
        if m and CODEISH.search(m.group(2)) and (not run or run[-1][0] == ln - 1):
            run.append((ln, t))
            continue
        if len(run) >= 3:
            out.append(f"{path}:{run[0][0]}-{run[-1][0]}: commented-out code ({len(run)} lines)")
        run = [(ln, t)] if (m and CODEISH.search(m.group(2))) else []
    if ch.get("ws_only"):
        out.append(f"{path}: whitespace/formatting-only change (unrelated churn?)")

WRAPPERS = ("env", "time", "nohup", "command", "exec", "sudo", "nice", "xargs")
SHELL_WORDS = ("sh", "bash", "zsh", "cmd", "powershell", "pwsh")
SCRIPT_RUNNERS = ("sh", "bash", "zsh")
MAX_NEST = 3
EXE_SUFFIX = re.compile(r"\.(exe|cmd|bat|com)$", re.I)
REDIR_ONLY = re.compile(r"^(?:\d*|&)>>?\|?$")
REDIR_ATTACHED = re.compile(r"^(?:\d*|&)>>?\|?(.+)$")
FD_DUP = re.compile(r"^\d*>&\d*-?$")
ENCODED = re.compile(r"\b(?:powershell|pwsh)(?:\.exe)?\b[^|;&\n]*?\s-(?:e|ec|enc|encodedcommand)\s+['\"]?([A-Za-z0-9+/=]+)", re.I)


def strip_heredocs(text: str) -> str:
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


def _find_close(text: str, i: int, opener: str, closer: str) -> int:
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


def split_words(text: str):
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
        if c in " \t\r":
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
                k = _find_close(body, m.start() + 1, "(", ")")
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
            k = _find_close(text, i + 1, "(", ")")
            nested.append(text[i + 2:k])
            rebuilt.append('""')
            state["in"] = True
            i = k
        elif c == "$" and text[i + 1:i + 2] == "{":
            k = _find_close(text, i + 1, "{", "}")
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


def _exe_name(value: str) -> str:
    base = value.replace("\\", "/").rsplit("/", 1)[-1]
    return EXE_SUFFIX.sub("", base)


def _pull_redirects(words):
    kept, targets = [], []
    i = 0
    while i < len(words):
        rebuilt, value = words[i]
        if FD_DUP.match(rebuilt):
            i += 1
            continue
        if REDIR_ONLY.match(rebuilt):
            if i + 1 < len(words):
                targets.append(words[i + 1][1])
                i += 2
                continue
            i += 1
            continue
        m = REDIR_ATTACHED.match(value) if rebuilt.find(">") >= 0 else None
        if m and not value.startswith("=") and re.match(r"^(?:\d*|&)>", value):
            targets.append(m.group(1))
            i += 1
            continue
        kept.append(words[i])
        i += 1
    return kept, targets


def parse_shell(text: str, depth: int = 0):
    entries = []
    cmds, nested = split_words(strip_heredocs(text or ""))
    for words in cmds:
        words, redirs = _pull_redirects(words)
        i = 0
        while i < len(words):
            name = _exe_name(words[i][1])
            if re.match(r"^[A-Za-z_]\w*=", words[i][0]):
                i += 1
            elif name in WRAPPERS:
                i += 1
                while i < len(words) and words[i][1].startswith("-"):
                    i += 1
            else:
                break
        if i >= len(words):
            if redirs:
                entries.append({"text": "", "exe": "", "argv": [], "redirs": redirs, "words": []})
            continue
        exe = _exe_name(words[i][1])
        rest = words[i + 1:]
        entry_text = " ".join([EXE_SUFFIX.sub("", words[i][0].replace("\\", "/").rsplit("/", 1)[-1])] + [w[0] for w in rest])
        entries.append({"text": entry_text, "exe": exe.lower(), "argv": [w[1] for w in rest], "redirs": redirs, "words": [w[1] for w in words[i:]]})
        if exe.lower() in SHELL_WORDS and depth < MAX_NEST:
            for j in range(len(rest) - 1):
                flag = rest[j][1].lower()
                if flag in ("-c", "-command", "/c", "/k") or (exe.lower() in SCRIPT_RUNNERS and re.match(r"^-[a-z]*c$", flag)):
                    entries.extend(parse_shell(rest[j + 1][1], depth + 1))
                    break
    if depth < MAX_NEST:
        for inner in nested:
            entries.extend(parse_shell(inner, depth + 1))
        for m in ENCODED.finditer(text or ""):
            decoded = decode_encoded(m.group(1))
            if decoded:
                entries.extend(parse_shell(decoded, depth + 1))
    return entries


def decode_encoded(blob: str):
    try:
        raw = base64.b64decode(blob, validate=True)
        return raw.decode("utf-16-le")
    except (binascii.Error, ValueError, UnicodeDecodeError):
        return None


def undecodable_encoded(text: str) -> bool:
    for m in ENCODED.finditer(text or ""):
        if decode_encoded(m.group(1)) is None:
            return True
    return False


def matching(patterns, entries):
    for i, pattern in enumerate(patterns):
        try:
            rx = re.compile(pattern)
        except re.error:
            continue
        for e in entries:
            m = rx.search(e["text"])
            if m and m.start() == 0:
                return i, pattern
    return None


CLASS_A = re.compile(r"^(rightkit-host-gate|gate\s+run)\b[^\n]*--to[ =]check\b")


def submission_patterns(cfg):
    out = [
        (r"\brightkit-host-gate\b[^\n]*?--to[ =]([a-z]+)", "gate:\\1"),
        (r"\bgate\s+run\b[^\n]*?--to[ =](b|build|package)\b", "gate:\\1"),
        (r"\brustright\s+cargo\s+([\w-]+)", "cargo:\\1"),
        (r"\brustright\s+adapter\s+([\w-]+)", "adapter:\\1"),
        (r"\brun-batch\.sh\s+([\w-]+)", "batch:\\1"),
        (r"\bgh\s+(?:workflow\s+run|run\s+rerun)\b", "ci"),
    ]
    for item in (cfg.get("run_halt") or {}).get("submit") or []:
        if isinstance(item, dict) and isinstance(item.get("match"), str) and isinstance(item.get("kind"), str):
            out.append((item["match"], item["kind"]))
    return out


def is_class_a(entry_text: str, cfg: dict, whole: str) -> bool:
    if CLASS_A.search(entry_text):
        return True
    r0 = ((cfg.get("ladder") or {}).get("R0") or {}).get("cmd")
    if r0 and (entry_text.strip() == r0.strip() or whole.strip() == r0.strip()):
        return True
    return False


def submission_kind(command: str, cfg: dict, entries=None):
    r0 = ((cfg.get("ladder") or {}).get("R0") or {}).get("cmd")
    text = (command or "").strip()
    if r0 and text == r0.strip():
        return None
    entries = entries if entries is not None else parse_shell(text)
    for e in entries:
        if CLASS_A.search(e["text"]):
            continue
        for pattern, kind in submission_patterns(cfg):
            try:
                m = re.search(pattern, e["text"])
            except re.error:
                continue
            if m and m.start() == 0:
                try:
                    return m.expand(kind)
                except (re.error, IndexError):
                    return kind
    return None


def go_qa_problem(proj, cfg, entries):
    """G20. Go commands run directly. One that hands the run to another program does not."""
    for entry in entries:
        if entry.get("exe") != "go":
            continue
        if any(arg.startswith(("-exec", "--exec", "-toolexec", "--toolexec")) for arg in entry.get("argv") or []):
            return "A Go command that runs through another program (-exec, -toolexec) is refused here: that program could start work this shell does not admit. Run the Go command without it."
    return None


def expensive_index(cfg: dict, entries):
    pats = (cfg.get("budget") or {}).get("expensive") or lg.cfg_get(lg_defaults(), "budget.expensive")
    hit = matching(pats, entries)
    return hit[0] if hit else None


def lg_defaults():
    return lg._default_tree()


def command_kind(command: str, cfg: dict, entries=None):
    entries = entries if entries is not None else parse_shell(command)
    sub = submission_kind(command, cfg, entries)
    if sub:
        return sub, "submission"
    idx = expensive_index(cfg, entries)
    if idx is not None:
        return "local:%d" % idx, "build"
    return None, None


def sha256(text) -> str:
    if isinstance(text, str):
        text = text.encode("utf-8")
    return hashlib.sha256(text).hexdigest()


def canon(obj) -> str:
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def policy_digest(cfg: dict) -> str:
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
    return sha256(canon(obj))


def _file_text(path: str) -> str:
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return ""


def env_digest(proj: str, cfg: dict) -> str:
    parts = []
    for name in ("rust-toolchain.toml", ".nvmrc"):
        parts.append("%s=%s" % (name, _file_text(os.path.join(proj, name))))
    pkg = _file_text(os.path.join(proj, "package.json"))
    try:
        data = json.loads(pkg) if pkg else {}
    except ValueError:
        data = {}
    parts.append("packageManager=%s" % canon(data.get("packageManager") if isinstance(data, dict) else None))
    parts.append("engines=%s" % canon(data.get("engines") if isinstance(data, dict) else None))
    py = _file_text(os.path.join(proj, "pyproject.toml"))
    m = re.search(r"^\s*requires-python\s*=\s*['\"]([^'\"]+)['\"]", py, re.M)
    parts.append("requires-python=%s" % (m.group(1) if m else ""))
    for var in (cfg.get("budget") or {}).get("dedupe_env") or []:
        parts.append("env:%s=%s" % (var, os.environ.get(var, "")))
    return sha256("\n".join(parts))


def _blob_ids(proj: str, paths):
    existing = [p for p in paths if os.path.isfile(os.path.join(proj, p))]
    out = {}
    if existing:
        try:
            r = subprocess.run(["git", "hash-object", "--stdin-paths"], cwd=proj, input="\n".join(existing).encode("utf-8"),
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=20, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
            hashes = r.stdout.decode("utf-8", "replace").split()
        except (OSError, subprocess.SubprocessError):
            hashes = []
        if len(hashes) != len(existing):
            hashes = [lg._py_hash(os.path.join(proj, p)) for p in existing]
        out.update(dict(zip(existing, hashes)))
    for p in paths:
        out.setdefault(p, "missing")
    return out


def changed_paths(proj: str):
    names = set(lg._git("diff", "--name-only", "HEAD", cwd=proj).splitlines())
    names.update(lg._git("ls-files", "--others", "--exclude-standard", cwd=proj).splitlines())
    return sorted(n for n in names if n and not n.startswith(".legion/logs/") and not n.startswith(".legion/handoff/"))


def input_digest(proj: str, cfg: dict) -> str:
    inputs = None
    try:
        import seam
        res = seam.affected(changed_paths(proj), lg.worktree_tree(proj), proj=proj)
        if isinstance(res, dict) and res.get("status") == "ok" and res.get("inputs"):
            inputs = sorted(set(res["inputs"]))
    except Exception:
        inputs = None
    lines = []
    if inputs is not None:
        ids = _blob_ids(proj, inputs)
        lines = ["%s\t%s" % (p, ids[p]) for p in inputs]
    else:
        lines = ["tree\t%s" % (lg.worktree_tree(proj) or lg._head_sha(proj))]
    extras = []
    for item in (cfg.get("budget") or {}).get("dedupe_inputs") or []:
        full = item if os.path.isabs(item) else os.path.join(proj, item)
        extras.append((slash_path(item), full))
    for name, full in sorted(extras):
        try:
            r = subprocess.run(["git", "hash-object", "--", full], cwd=proj, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
            blob = r.stdout.decode("utf-8", "replace").strip() if r.returncode == 0 else "missing"
        except (OSError, subprocess.SubprocessError):
            blob = "missing"
        lines.append("%s\t%s" % (name, blob or "missing"))
    return sha256("\n".join(sorted(lines)))


def slash_path(p: str) -> str:
    return p.replace("\\", "/")


def dedupe_key(kind: str, input_digest_hex: str, env_digest_hex: str) -> str:
    return sha256(kind + "\0" + input_digest_hex + "\0" + env_digest_hex)[:32]


def key_for(proj: str, cfg: dict, kind: str, place: str | None = None, work: str | None = None) -> str:
    """`place` is the root of a repository other than the session's: a different clone is a different place (legion#173).
    `work` is the text of the expensive entries: another output or target is other work (legion#173)."""
    label = kind if not place else kind + "@" + place
    if work:
        label += "\0" + work
    return dedupe_key(label, input_digest(proj, cfg), env_digest(proj, cfg))


def expensive_work(cfg: dict, entries):
    """The expensive entries' text, which names what the command builds; None when a variable or substitution hides it."""
    pats = (cfg.get("budget") or {}).get("expensive") or lg.cfg_get(lg_defaults(), "budget.expensive")
    texts = [" ".join(e["text"].split()) for e in entries if matching(pats, [e])]
    if not texts or any("$" in t or "`" in t for t in texts):
        return None
    return "\n".join(texts)


def command_root(proj: str, cfg: dict, entries):
    """The repository the expensive entry runs in, after the `cd`s before it; None when it cannot be known."""
    pats = (cfg.get("budget") or {}).get("expensive") or lg.cfg_get(lg_defaults(), "budget.expensive")
    here = proj
    for e in entries:
        if e.get("exe") == "cd":
            args = [a for a in e.get("argv") or [] if not a.startswith("-")]
            target = os.path.expanduser(args[-1]) if args else ""
            if not target or "$" in target or "`" in target:
                return None
            here = os.path.normpath(os.path.join(here, target))
            if not os.path.isdir(here):
                return None
        elif matching(pats, [e]):
            break
    if here == proj:
        return proj
    return store.toplevel(here)


SECRETS = [
    (r"AKIA[0-9A-Z]{16}", "AWS access key"),
    (r"-----BEGIN (RSA |EC |OPENSSH |DSA |PGP )?PRIVATE KEY-----", "private key"),
    (r"\bgh[pousr]_[A-Za-z0-9]{36,}\b", "GitHub token"),
    (r"\bxox[baprs]-[A-Za-z0-9-]{10,}", "Slack token"),
    (r"\bsk-(live|proj|ant)-[A-Za-z0-9_\-]{20,}|\bsk_live_[A-Za-z0-9]{20,}", "API secret key"),
    (r"\bAIza[0-9A-Za-z\-_]{35}\b", "Google API key"),
    (r"(?i)\b(password|passwd|secret|api_?key|token)\s*[:=]\s*['\"][^'\"\s]{12,}['\"]", "hard-coded credential"),
]


def secret_in_diff(diff: str):
    added = "\n".join(l for l in diff.split("\n") if l.startswith("+") and not l.startswith("+++"))
    for rx, name in SECRETS:
        m = re.search(rx, added)
        if m:
            return name, m.group(0)[:12] + "..."
    return None


ADD_NONE, ADD_PATHS, ADD_TRACKED, ADD_TREE = range(4)


MOVE_EXES = frozenset(("cd", "chdir", "pushd", "popd", "set-location", "sl", "push-location", "pop-location"))


def _git_sub(argv):
    i = 0
    while i < len(argv) and argv[i].startswith("-"):
        i += 2 if argv[i] in ("-C", "--git-dir", "--work-tree", "--namespace", "--exec-path", "-c") else 1
    return (argv[i], argv[i + 1:], i) if i < len(argv) else ("", [], i)


def add_targets(proj: str, cmd: str, entries=None, cwd: str = ""):
    """What the git add commands in a chain stage, as paths relative to proj. It
    reads the parsed entries, so quoting is already resolved. Anything it cannot
    resolve exactly (a whole-tree flag, a glob, pathspec magic, a variable, a
    pathspec file, another work tree, a directory change it cannot follow, or an
    add the parser did not surface) widens the scan to the tree."""
    base = cwd or proj
    paths, adds, tracked, moved = [], 0, False, False
    for i, e in enumerate(parse_shell(cmd) if entries is None else entries):
        exe, argv = e["exe"], e["argv"]
        if exe in MOVE_EXES:
            if i == 0 and exe == "cd" and len(argv) == 1 and os.path.isabs(argv[0]) and not any(c in argv[0] for c in "$`*?[~"):
                base = os.path.normpath(argv[0])
            else:
                moved = True
            continue
        if exe != "git":
            continue
        sub, args, at = _git_sub(argv)
        if sub not in ("add", "stage"):
            continue
        adds += 1
        if moved or at != 0:
            return [], ADD_TREE
        named, literal = 0, False
        for a in args:
            if not literal and a.startswith("-") and a != "-":
                if a == "--":
                    literal = True
                elif a in ("--all", "--no-ignore-removal") or a.startswith("--pathspec-from-file"):
                    return [], ADD_TREE
                elif a == "--update":
                    tracked = True
                    named += 1
                elif a.startswith("--"):
                    pass
                elif "A" in a:
                    return [], ADD_TREE
                elif "u" in a:
                    tracked = True
                    named += 1
                continue
            if a == "." or a.startswith(":") or any(c in a for c in "*?[$`~"):
                return [], ADD_TREE
            try:
                rel = os.path.relpath(a if os.path.isabs(a) else os.path.join(base, a), proj)
            except ValueError:
                return [], ADD_TREE
            if rel in (".", "..") or rel.startswith(".." + os.sep):
                return [], ADD_TREE
            paths.append(rel)
            named += 1
        if named == 0:
            tracked = True
    if adds < len(re.findall(r"\bgit\s+(?:add|stage)\b", cmd)):
        return [], ADD_TREE
    if adds == 0:
        return [], ADD_NONE
    if tracked:
        return [], ADD_TREE if paths else ADD_TRACKED
    return paths, ADD_PATHS


def staged_secret(proj: str, cmd: str = "", entries=None, cwd: str = ""):
    diff = lg._git("diff", "--cached", "-U0", "--no-color", cwd=proj, timeout=8)
    paths, mode = add_targets(proj, cmd, entries, cwd)
    if COMMIT_ALL.search(cmd) or mode in (ADD_TRACKED, ADD_TREE):
        diff += lg._git("diff", "-U0", "--no-color", cwd=proj, timeout=8)
    elif mode == ADD_PATHS:
        diff += lg._git("diff", "-U0", "--no-color", "--", *paths, cwd=proj, timeout=8)
    if mode in (ADD_TREE, ADD_PATHS):
        others = ["ls-files", "--others", "--exclude-standard"] + (["--"] + paths if mode == ADD_PATHS else [])
        for f in lg._git(*others, cwd=proj, timeout=8).splitlines()[:200]:
            try:
                p = os.path.join(proj, f)
                if os.path.getsize(p) < 200000:
                    with open(p, encoding="utf-8", errors="replace") as fh:
                        diff += "\n" + "\n".join("+" + ln for ln in fh.read().split("\n"))
            except OSError:
                pass
    return secret_in_diff(diff)


COMMIT_ALL = re.compile(r"\bgit\s+commit\b[^;&|]*(\s-[a-zA-Z]*a[a-zA-Z]*\b|\s--all\b|\s--include\b|\s-i\b|\s--\s)")


def staged_scope_problem(proj: str, cfg: dict, cmd: str = ""):
    if not (cfg.get("checks") or {}).get("drift", True):
        return None
    fz = guard_value(proj, "freeze")
    plan_path, plan_text = active_plan(proj)
    task = lg.active_task(proj)
    scope = (task or {}).get("scope") or []
    if not (fz or plan_text or scope):
        return None
    names = lg._git("diff", "--cached", "--name-only", cwd=proj, timeout=8).splitlines()
    if COMMIT_ALL.search(cmd or ""):
        names += lg._git("diff", "--name-only", cwd=proj, timeout=8).splitlines()
    outside = []
    for path in sorted(set(n.strip() for n in names if n.strip())):
        if path.startswith(".legion/"):
            continue
        if fz and not (path == fz or path.startswith(fz.rstrip("/") + "/")):
            outside.append(path)
        elif TEST_PATH.search(path) or LOCKFILE.search(path):
            continue
        elif plan_text and not _mentioned(path, plan_text):
            outside.append(path)
        elif not plan_text and scope and not _in_scope(path, scope):
            outside.append(path)
    if not outside:
        return None
    shown = ", ".join(outside[:6]) + (" and %d more" % (len(outside) - 6) if len(outside) > 6 else "")
    where = "the freeze on `%s/`" % fz.rstrip("/") if fz and any(not (o == fz or o.startswith(fz.rstrip("/") + "/")) for o in outside) else (plan_path or "the active task scope")
    return {"reason": "This commit stages files outside %s: %s. Commit only the related change: unstage the rest with git restore --staged, or ask the owner to widen the scope." % (where, shown), "code": "scope"}


POLICY_PREFIXES = (".legion/config.json", ".legion/tasks", ".legion/state")


def protected_policy(rel: str) -> bool:
    return any(lg._prefix_match(rel, p) for p in POLICY_PREFIXES)


def protected_globs(rel: str, cfg: dict) -> bool:
    for pat in (cfg.get("edits") or {}).get("protect") or []:
        if lg._glob_match(rel, pat):
            return True
    return False


FROZEN_LIST = "frozen-paths.json"
FROZEN_AUTH = "frozen-authorisations.json"
FROZEN_AUTH_FIELDS = ("paths", "by", "words", "where", "until")
_FROZEN_CACHE: dict = {}


def _frozen_json(path: str):
    """A committed frozen-paths file, parsed and cached by size and mtime; None when absent."""
    try:
        st = os.stat(path)
    except OSError:
        return None
    key = (path, st.st_mtime_ns, st.st_size)
    if key not in _FROZEN_CACHE:
        try:
            with open(path, encoding="utf-8") as f:
                data = json.load(f)
        except (OSError, ValueError):
            data = None
        _FROZEN_CACHE[key] = data if isinstance(data, dict) else {"invalid": True}
    return _FROZEN_CACHE[key]


def frozen_rule(rel: str, proj: str):
    """The repository's frozen-paths.json entry covering rel (orthic V5 A09), or None.

    An unreadable list freezes only itself, so it can be repaired and the Class A check fails meanwhile.
    """
    if not proj or not rel:
        return None
    data = _frozen_json(os.path.join(proj, FROZEN_LIST))
    if data is None:
        return None
    if data.get("invalid"):
        return {"path": FROZEN_LIST, "kind": "policy", "why": "the frozen list does not parse"} if rel == FROZEN_LIST else None
    for rule in data.get("frozen") or []:
        if frozen_rule_covers(rule, rel):
            return rule
    return None


def frozen_rule_covers(rule, rel: str) -> bool:
    """A frozen-paths.json entry covers rel when its `path` glob matches and none of its `except` globs do."""
    if not isinstance(rule, dict) or not isinstance(rule.get("path"), str) or not lg._glob_match(rel, rule["path"]):
        return False
    return not any(isinstance(g, str) and lg._glob_match(rel, g) for g in rule.get("except") or [])


def frozen_authorisation(rel: str, proj: str, today: str | None = None):
    """An owner's authorisation in frozen-authorisations.json that covers rel today, or None.

    Each entry names the paths, who authorised it, their words, where they said them and the last day it holds.
    """
    data = _frozen_json(os.path.join(proj, FROZEN_AUTH)) if proj else None
    if not data or data.get("invalid"):
        return None
    today = today or time.strftime("%Y-%m-%d", time.gmtime())
    for auth in data.get("authorisations") or []:
        if not isinstance(auth, dict) or any(not auth.get(k) for k in FROZEN_AUTH_FIELDS):
            continue
        if not isinstance(auth["paths"], list) or str(auth["until"]) < today:
            continue
        if any(isinstance(p, str) and lg._glob_match(rel, p) for p in auth["paths"]):
            return auth
    return None


def frozen_reason(rel: str, proj: str) -> str:
    rule = frozen_rule(rel, proj) or {}
    why = rule.get("why") or "it is on the frozen list"
    if rule.get("kind") == "generated":
        return "`%s` is frozen: %s. Change its source and run `python3 adapters/generate.py`; never edit it by hand." % (rel, why)
    return ("`%s` is frozen: %s. It changes, or is renamed or replaced, only under the owner's authorisation recorded in "
            "`%s` (the paths, his words, where he said them, the last day it holds); the guard checks that record itself."
            % (rel, why, FROZEN_AUTH))


def path_state(path: str, proj: str, cfg: dict):
    path = os.path.expanduser(path) if path.startswith("~") else path
    lexical = real = None
    external = False
    try:
        lexical = lg.norm_path(path, proj)
    except ValueError:
        external = True
    if lexical is not None:
        try:
            real = lg.norm_path(path, proj, real=True)
        except ValueError:
            return "escape", None
    for rel in (lexical, real):
        if rel is None:
            continue
        if protected_policy(rel):
            return "policy", rel
        if protected_globs(rel, cfg):
            return "protected", rel
        if frozen_rule(rel, proj) and not frozen_authorisation(rel, proj):
            return "frozen", rel
    anchored = path if (path.startswith(("/", "\\")) or re.match(r"^[A-Za-z]:[\\/]", path)) else proj.rstrip("/") + "/" + path
    if lg._is_user_state(anchored) or lg._under_git_legion(anchored, proj):
        return "policy", path
    if external:
        return "external", None
    return None, lexical


def gate_path(rel: str) -> bool:
    return bool(GATE_PATH.search(rel))


TEST_NAME_CHANGE = re.compile(r"\S")


def task_names_path(task: dict, rel: str) -> bool:
    if not task:
        return False
    hay = " ".join([str(task.get("title") or ""), json.dumps(task.get("criteria") or []), json.dumps(task.get("scope") or [])])
    base = os.path.basename(rel)
    if rel in hay or (len(base) >= 5 and base in hay):
        return True
    for g in task.get("scope") or []:
        if isinstance(g, str) and (fnmatch.fnmatch(rel, g) or rel.startswith(g.rstrip("*").rstrip("/") + "/")) and g not in ("*", "**"):
            return True
    return False


DEPTH_WORDS = ("L0", "L1", "L2", "L3")
PACKAGE_ROOTS = ("packages", "crates", "apps", "libs", "engine", "services", "modules", "plugins")
DOC_EXT = re.compile(r"\.(md|rst|txt|adoc)$|(^|/)(docs?|LICENSE[^/]*|CHANGELOG[^/]*)(/|$)", re.I)
MANIFESTS = re.compile(r"(^|/)(package\.json|Cargo\.toml|pyproject\.toml|go\.mod|requirements[^/]*\.txt|Gemfile|pom\.xml|build\.gradle[^/]*)$")
PUBLIC_API = re.compile(r"(^|/)(api|public|openapi|proto|schema)(/|\.)|\.(proto|graphql|openapi\.\w+)$", re.I)


def _package_of(path: str) -> str:
    parts = path.split("/")
    if len(parts) == 1:
        return "."
    if parts[0] in PACKAGE_ROOTS and len(parts) > 2:
        if parts[0] == "engine" and parts[1] in ("crates", "bins") and len(parts) > 3:
            return "/".join(parts[:3])
        return "/".join(parts[:2])
    return parts[0]


def depth_from_paths(paths, changed_lines: int, cfg: dict, manifests_changed: bool = False) -> int:
    paths = [p for p in paths if p]
    if not paths:
        return 0
    crit = (cfg.get("depth") or {}).get("critical_paths") or []
    for p in paths:
        for g in crit:
            if fnmatch.fnmatchcase(p, g) or fnmatch.fnmatchcase("/" + p, g.replace("**/", "**/")) or fnmatch.fnmatchcase(p, g.replace("**/", "")):
                return 3
    packages = sorted(set(_package_of(p) for p in paths if not DOC_EXT.search(p)))
    if len(packages) >= 3:
        return 3
    if all(DOC_EXT.search(p) for p in paths):
        return 0
    if len(packages) > 1 or manifests_changed or any(PUBLIC_API.search(p) for p in paths):
        return 2
    if len(paths) <= 1 and changed_lines < 20:
        return 0
    return 1


def _classify():
    router = os.path.join(lg._PLUGIN_ROOT, "router")
    if router not in sys.path:
        sys.path.append(router)
    try:
        import classify
        return classify
    except Exception:
        return None


def depth_value(paths, changed_lines: int, cfg: dict) -> int:
    manifests = any(MANIFESTS.search(p) for p in paths)
    try:
        classify = _classify()
        pkgs = sorted(set(_package_of(p) for p in paths))
        level = classify.depth_from_diff(list(paths), changed_lines, pkgs, manifests, any(PUBLIC_API.search(p) for p in paths), cfg)
        if level in DEPTH_WORDS:
            return DEPTH_WORDS.index(level)
    except Exception:
        pass
    return depth_from_paths(paths, changed_lines, cfg, manifests)


def edit_depth(path: str, cfg: dict) -> int:
    try:
        classify = _classify()
        level = classify.depth_at_edit(path, cfg)
        if level in DEPTH_WORDS:
            return DEPTH_WORDS.index(level)
    except Exception:
        pass
    return depth_from_paths([path], 0, cfg)


def numstat_lines(text: str) -> int:
    total = 0
    for ln in text.splitlines():
        parts = ln.split("\t")
        if len(parts) >= 3:
            for p in parts[:2]:
                if p.isdigit():
                    total += int(p)
    return total


def worktree_depth(proj: str, cfg: dict) -> int:
    try:
        key = "wdepth:" + hashlib.sha1(json.dumps(cfg, sort_keys=True, default=str).encode("utf-8")).hexdigest()
    except (TypeError, ValueError):
        return _worktree_depth(proj, cfg)
    value = lg._store.wt_cached(proj, key, lambda: {"depth": _worktree_depth(proj, cfg)})
    return int(value["depth"]) if isinstance(value, dict) and "depth" in value else _worktree_depth(proj, cfg)


def _worktree_depth(proj: str, cfg: dict) -> int:
    paths = changed_paths(proj)
    lines = numstat_lines(lg._git("diff", "--numstat", "HEAD", cwd=proj))
    return depth_value(paths, lines, cfg)


def default_ladder():
    return lg._default_tree()["ladder"]


def ladder_configured(cfg: dict) -> bool:
    return (cfg.get("ladder") or {}) != default_ladder()


def commands_with_rung(cfg: dict, rung: int):
    out = []
    for c in (cfg.get("verify") or {}).get("commands") or []:
        r = c.get("rung")
        if (2 if r is None else r) == rung:
            out.append(c)
    return out


def rung_has_provider(cfg: dict, rung: int) -> bool:
    ladder = cfg.get("ladder") or {}
    key = "R%d" % rung
    if rung == 0:
        return bool(commands_with_rung(cfg, 0)) or bool((ladder.get(key) or {}).get("cmd")) or (ladder.get(key) or {}).get("source") == "verdict"
    if rung == 1:
        return False
    return bool(commands_with_rung(cfg, rung)) or bool((ladder.get(key) or {}).get("cmd")) or bool((ladder.get(key) or {}).get("ci_cmd"))


def _plan_required(proj: str, cfg: dict, depth: int, context: str):
    import evidence
    import ladder
    task = lg.active_task(proj)
    plan = evidence.plan(proj, cfg, None, task, "completion", lg.worktree_tree(proj))
    names = ladder.required_rungs(max(depth, plan["depth"]), cfg, context, plan["app"], plan["legacy"])
    return sorted(int(n[1:]) for n in names)


def required_rungs(cfg: dict, depth: int, for_push: bool = False, proj: str = None, context: str = None):
    if proj:
        try:
            return _plan_required(proj, cfg, depth, context or ("push" if for_push else "completion"))
        except Exception:
            pass
    if not ladder_configured(cfg):
        return [0]
    req = [0]
    if depth >= 1 and rung_has_provider(cfg, 2):
        req.append(2)
    if depth >= 2 or (cfg.get("push") or {}).get("policy") == "r3" and for_push:
        req.append(3)
    if depth >= 3 and 3 not in req:
        req.append(3)
    return sorted(set(req))


def rung_name(r: int) -> str:
    return "R%d" % r


def evidence_view(proj: str, cfg: dict):
    view = {"task": None, "state": None, "evidence": None, "valid": False, "rungs": {}, "highest": -1, "status": None, "reason": "no-evidence"}
    task = lg.active_task(proj)
    st = store.existing_repo(proj)
    if st is None:
        return view
    try:
        if task:
            view["task"] = task
            view["state"] = task.get("state")
            ev = st.one("SELECT * FROM evidence WHERE task_id = ? ORDER BY id DESC LIMIT 1", (task["id"],))
            if ev:
                view["evidence"] = ev
                for r in st.rows("SELECT * FROM rungs WHERE evidence_id = ?", (ev["id"],)):
                    view["rungs"][r["rung"]] = r
                view["highest"] = ev["highest_rung"]
                view["status"] = ev["status"]
                now = int(time.time())
                tree = lg.worktree_tree(proj)
                head = lg._head_sha(proj)
                reason = None
                if ev.get("invalidated_at"):
                    reason = "invalidated"
                elif now > ev["ts"] + ev["freshness_s"]:
                    reason = "stale"
                elif ev["revision"] != head:
                    reason = "revision"
                elif ev["tree"] != tree:
                    reason = "tree"
                elif ev["criteria_digest"] != task.get("criteria_digest"):
                    reason = "criteria"
                elif ev["policy_digest"] != policy_digest(cfg):
                    reason = "policy"
                elif ev["env_digest"] != env_digest(proj, cfg):
                    reason = "env"
                view["valid"] = reason is None
                view["reason"] = reason or "valid"
    except Exception:
        pass
    finally:
        st.close()
    return view


def status_text(view: dict, required) -> str:
    passed = set()
    if view.get("valid"):
        for r, row in view["rungs"].items():
            if row["result"] == "pass":
                passed.add(r)
    highest = max(passed) if passed else -1
    missing = [rung_name(r) for r in required if r not in passed]
    head = "verified@R%d" % highest if highest >= 0 else "unverified"
    return head + ((", " + " ".join(missing) + " not run") if missing else "")


def rung_passes(view: dict, rung: int, need_verified: bool = False) -> bool:
    if not view.get("valid"):
        return False
    row = view["rungs"].get(rung)
    if not row or row["result"] != "pass":
        return False
    if need_verified and not row["issuer_verified"]:
        return False
    return True


def push_target(entry: dict, proj: str):
    argv = entry["argv"]
    i = 0
    while i < len(argv) and argv[i] != "push":
        if argv[i] in ("-C", "-c", "--git-dir", "--work-tree", "--namespace"):
            i += 1
        i += 1
    args = argv[i + 1:]
    flags = [a for a in args if a.startswith("-")]
    pos = [a for a in args if not a.startswith("-")]
    delete = "--delete" in flags or "-d" in flags or any(p.startswith(":") for p in pos[1:])
    force = any(f in ("--force", "-f") for f in flags) or any(p.startswith("+") for p in pos)
    lease = any(f.startswith("--force-with-lease") for f in flags)
    refspecs = pos[1:] if len(pos) > 1 else []
    src = None
    for spec in refspecs:
        s = spec.lstrip("+")
        src = s.split(":", 1)[0] or None
        break
    return {"delete": delete, "force": force and not lease, "lease": lease, "src": src, "tags": "--tags" in flags, "remote": pos[0] if pos else None, "refspecs": refspecs}


def unpushed_commits(proj: str, commit: str):
    out = lg._git("rev-list", commit, "--not", "--remotes", cwd=proj, timeout=8)
    return [x for x in out.split() if x]


def range_depth(proj: str, cfg: dict, commits):
    if not commits:
        return 0
    oldest = commits[-1]
    newest = commits[0]
    base = oldest + "^"
    if not lg._git("rev-parse", "--verify", "--quiet", base, cwd=proj).strip():
        paths = lg._git("ls-tree", "-r", "--name-only", newest, cwd=proj).splitlines()
        lines = 0
    else:
        paths = lg._git("diff", "--name-only", base, newest, cwd=proj).splitlines()
        lines = numstat_lines(lg._git("diff", "--numstat", base, newest, cwd=proj))
    return depth_value(paths, lines, cfg)


def lifecycle_phrase(view: dict, required) -> str:
    return "lifecycle: %s (%s)" % (view.get("state") or "none", status_text(view, required))


def push_problem(proj: str, cfg: dict, entry: dict):
    target = push_target(entry, proj)
    if target["delete"] or target["tags"] and not target["src"]:
        return None
    src = target["src"] or "HEAD"
    commit = lg._git("rev-parse", "--verify", "--quiet", src + "^{commit}", cwd=proj).strip()
    if not commit:
        commit = lg._head_sha(proj)
    if not commit:
        return None
    commits = unpushed_commits(proj, commit)
    if not commits:
        return None
    depth = range_depth(proj, cfg, commits)
    qualification = (cfg.get("push") or {}).get("qualification") or "local"
    view = evidence_view(proj, cfg)
    head = lg._head_sha(proj)
    if view["valid"] and commit != head:
        view["valid"] = False
    if qualification == "ci":
        required = [0]
        ok = rung_passes(view, 0)
        label = "R0 and the commit's tree identity"
    else:
        required = required_rungs(cfg, depth, True, proj=proj, context="push")
        ok = all(rung_passes(view, r, need_verified=(r == 3 and depth >= 3)) for r in required)
        if depth >= 3 and 3 in required and not (view.get("evidence") and oracle_validated(proj, view["evidence"]["tree"])):
            ok = False
        label = " ".join(rung_name(r) for r in required)
    if ok:
        return None
    return {"reason": "[legion rule] push needs %s on this tree; %s." % (label, lifecycle_phrase(view, required)), "code": "push_policy", "depth": depth}


def oracle_validated(proj: str, tree: str) -> bool:
    st = store.existing_repo(proj)
    if st is None:
        return False
    try:
        for row in st.rows("SELECT data_json FROM events WHERE kind = 'oracle_validation' ORDER BY id DESC LIMIT 50"):
            try:
                data = json.loads(row["data_json"])
            except ValueError:
                continue
            if data.get("tree") == tree and data.get("verdict") == "pass":
                return True
    except Exception:
        return False
    finally:
        st.close()
    return False


def delivery_problem(proj: str, cfg: dict):
    if not (cfg.get("gate") or {}).get("require_verified_delivery", True):
        return None
    depth = max(worktree_depth(proj, cfg), range_depth(proj, cfg, unpushed_commits(proj, "HEAD") or []))
    view = evidence_view(proj, cfg)
    qualification = (cfg.get("push") or {}).get("qualification") or "local"
    if depth >= 2:
        required = [3]
        ok = rung_passes(view, 3, need_verified=(depth >= 3))
        if qualification == "ci":
            row = view["rungs"].get(3)
            ok = ok and bool(row and row["source"] == "ci")
        label = "R3"
    else:
        required = required_rungs(cfg, depth, proj=proj)
        ok = all(rung_passes(view, r) for r in required)
        label = "completion evidence (%s)" % " ".join(rung_name(r) for r in required)
    if ok:
        return None
    return {"reason": "[legion rule] delivery needs %s on this tree; %s." % (label, lifecycle_phrase(view, required)), "code": "push_policy", "depth": depth}


def tree_dirty(proj: str) -> bool:
    out = lg._git("status", "--porcelain", "--untracked-files=normal", cwd=proj, timeout=8)
    return any(ln.strip() for ln in out.splitlines())


def dirty_paths(proj: str):
    out = lg._git("status", "--porcelain", "--untracked-files=normal", cwd=proj, timeout=8)
    paths = []
    for ln in out.splitlines():
        if len(ln) > 3:
            p = ln[3:].strip()
            if " -> " in p:
                p = p.split(" -> ", 1)[1]
            paths.append(p.strip('"'))
    return paths


def branch_unpushed(proj: str, branch: str) -> bool:
    if not lg._git("rev-parse", "--verify", "--quiet", "refs/heads/" + branch, cwd=proj).strip():
        return False
    out = lg._git("rev-list", "refs/heads/" + branch, "--not", "--remotes", cwd=proj, timeout=8)
    return bool(out.split())


def raw_owner(cfg: dict) -> str:
    owner = (cfg.get("gate") or {}).get("raw_build_owner") or "auto"
    if owner != "auto":
        return owner
    home = os.path.expanduser("~")
    for name in (".claude/settings.json", ".codex/hooks.json"):
        if "build-control-policy" in _file_text(os.path.join(home, *name.split("/"))):
            return "build-control-policy"
    return "legion"


def release_floor(st, repo_key: str, kind: str) -> int:
    floor = 0
    for row in st.rows("SELECT run_id FROM run_records WHERE type = 'after_failure' AND status IN ('accepted','consumed') AND repo_key = ? AND kind = ? AND run_id IS NOT NULL", (repo_key, kind)):
        floor = max(floor, row["run_id"])
    for row in st.rows("SELECT data_json FROM events WHERE kind = 'run_halt_reset'"):
        try:
            floor = max(floor, int(json.loads(row["data_json"]).get("last_run_id") or 0))
        except (ValueError, TypeError, AttributeError):
            continue
    return floor


def kind_label(kind: str) -> str:
    return re.sub(r"(?i)cargo", "rust", kind or "")


def dedupe_blocked(proj: str, cfg: dict, kind: str, key: str, session: str | None = None):
    """A local run still `submitted` has no result; only the session that ran it counts it (legion#177)."""
    budget = cfg.get("budget") or {}
    if budget.get("dedupe") is False:
        return None
    ttl = float(budget.get("dedupe_ttl_h") or 12) * 3600
    st = store.existing_repo(proj)
    if st is None:
        return None
    try:
        rk = store.repo_key(proj)
        floor = release_floor(st, rk, kind)
        row = st.one(
            "SELECT * FROM runs WHERE dedupe_key = ? AND status IN ('submitted','succeeded','failed','refused') AND submitted_at >= ? AND id > ? "
            "AND NOT (status = 'submitted' AND kind LIKE 'local:%' AND COALESCE(session, '') != ?) ORDER BY id DESC LIMIT 1",
            (key, int(time.time() - ttl), floor, session or ""))
    except Exception:
        return None
    finally:
        st.close()
    if not row:
        return None
    when = time.strftime("%H:%M", time.localtime(row.get("result_at") or row["submitted_at"]))
    ident = row.get("job_id") or "row %d" % row["id"]
    return "Identical inputs; the previous %s run %s ended %s at %s." % (kind_label(row["kind"]), ident, row["status"], when)


def tree_status(proj: str):
    out = lg._git("status", "--porcelain", "--untracked-files=all", cwd=proj, timeout=8)
    tracked, untracked = [], []
    for ln in out.splitlines():
        if len(ln) < 4:
            continue
        code, p = ln[:2], ln[3:]
        if " -> " in p:
            p = p.split(" -> ", 1)[1]
        p = p.strip().strip('"')
        if p.startswith(".legion/") or p == ".legion":
            continue
        (untracked if code == "??" else tracked).append(p)
    return tracked, untracked


def under(path: str, prefix: str) -> bool:
    prefix = prefix.rstrip("/")
    return prefix in ("", ".") or path == prefix or path.startswith(prefix + "/")


def lifecycle_state(st, task_id: str):
    row = st.one("SELECT to_state FROM lifecycle_now WHERE task_id = ?", (task_id,))
    return row["to_state"] if row else None


def move(st, writer: str, task_id: str, to_state: str, reason: str, blocker=None, evidence_id=None) -> bool:
    current = lifecycle_state(st, task_id)
    if current == to_state:
        return False
    try:
        with st.transaction(writer) as tx:
            tx.execute(
                "INSERT INTO lifecycle (task_id, from_state, to_state, reason, blocker, evidence_id, writer, ts) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
                (task_id, current, to_state, reason, blocker, evidence_id, writer, int(time.time())))
    except Exception:
        return False
    return True


def active_task_id(st):
    row = st.one("SELECT id FROM tasks WHERE active = 1 AND status = 'open' LIMIT 1")
    return row["id"] if row else None


def ensure_task(st, proj: str, writer: str, depth: int):
    task_id = active_task_id(st)
    if task_id:
        return task_id
    branch = lg._current_branch(proj) or "detached"
    prefix = "branch:%s#" % branch
    n = st.scalar("SELECT COUNT(*) FROM tasks WHERE substr(id, 1, ?) = ?", (len(prefix), prefix), 0) + 1
    task_id = "%s%d" % (prefix, n)
    now = int(time.time())
    try:
        with st.transaction(writer) as tx:
            tx.execute(
                "INSERT INTO tasks (id, title, status, active, implicit, criteria_json, criteria_digest, scope_json, depth, created_at) VALUES (?, ?, 'open', 1, 1, '[]', ?, '[]', ?, ?)",
                (task_id, "work on " + branch, sha256(canon([])), depth, now))
            tx.execute(
                "INSERT INTO lifecycle (task_id, from_state, to_state, reason, writer, ts) VALUES (?, NULL, 'active', 'a turn ended with a changed tree and no active task', ?, ?)",
                (task_id, writer, now))
    except Exception:
        return None
    return task_id


def ignore_regex(pattern: str):
    out = []
    i = 0
    while i < len(pattern):
        c = pattern[i]
        if c == "*":
            if pattern[i:i + 3] == "**/":
                out.append("(?:.*/)?")
                i += 3
                continue
            if pattern[i:i + 2] == "**":
                out.append(".*")
                i += 2
                continue
            out.append("[^/]*")
        elif c == "?":
            out.append("[^/]")
        else:
            out.append(re.escape(c))
        i += 1
    body = "".join(out)
    if "/" not in pattern:
        return re.compile("^(?:.*/)?" + body + "$")
    return re.compile("^" + body + "$")


def ignored(rel: str, patterns) -> bool:
    for pat in patterns or []:
        try:
            if ignore_regex(pat).match(rel):
                return True
        except re.error:
            continue
    return False


HANDOFF_TEMPLATE = "\n".join(["## " + h for h in ("Goal", "Done", "In progress", "Decisions (and why)", "Dead ends (do not retry)", "Next steps (ordered, each with what proves it)", "Open questions")]) + "\n"


def handoff_facts(proj: str) -> str:
    base = lg._base_branch(proj)
    mb = lg._git("merge-base", base, "HEAD", cwd=proj).strip() or base
    commits = lg._git("log", "--oneline", "--no-decorate", "%s..HEAD" % mb, cwd=proj).strip()
    dirty = lg._git("status", "--porcelain", cwd=proj).strip()
    task = lg.active_task(proj)
    cfg = lg.load_config(proj)
    depth = max(int((task or {}).get("depth") or 0), worktree_depth(proj, cfg))
    status = status_text(evidence_view(proj, cfg), required_rungs(cfg, depth, proj=proj))
    plan = guard_value(proj, "plan")
    lines = [
        "- branch: `%s` (base `%s`)" % (lg._current_branch(proj), base),
        "- plan: `%s`" % plan if plan else "- plan: none",
        "- lifecycle: %s" % ((task or {}).get("state") or "none"),
        "- evidence: %s" % status,
        "- commits on branch:" + ("\n" + "\n".join("  - " + c for c in commits.splitlines()[:20]) if commits else " none"),
        "- uncommitted:" + ("\n" + "\n".join("  - " + d for d in dirty.splitlines()[:25]) if dirty else " none"),
    ]
    return "\n".join(lines)


def write_handoff(proj: str, slug: str, narrative: str = "") -> str:
    directory = lg._legion_dir(proj, "handoff")
    slug = re.sub(r"[^a-z0-9-]+", "-", (slug or "session").lower()).strip("-")[:40] or "session"
    path = os.path.join(directory, "%s-%s.md" % (time.strftime("%Y-%m-%d-%H%M"), slug))
    with open(path, "w", encoding="utf-8") as f:
        f.write("# Handoff: %s\n\n## Facts (auto)\n%s\n\n%s\n" % (slug, handoff_facts(proj), narrative.strip() or HANDOFF_TEMPLATE))
    rel = os.path.relpath(path, proj).replace("\\", "/")
    store.append_event(proj, "handoff", {"path": rel})
    return rel
