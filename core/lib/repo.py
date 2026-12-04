from __future__ import annotations

import json
import os
import re
import subprocess
import sys

_HERE = os.path.dirname(os.path.abspath(__file__))
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

DEFAULT_IGNORE = [
    "*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
    "node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
]

STATE_DIR = ".legion"

HUNK_RE = re.compile(r"^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$")


def _lg():
    import lg
    return lg


def project(proj: str | None = None) -> str:
    return proj or _lg().project_root()


def slash(path: str) -> str:
    return (path or "").replace("\\", "/")


def git(proj: str | None, *args: str, timeout: float = 10) -> str:
    try:
        r = subprocess.run(["git", *args], cwd=project(proj), capture_output=True, text=True, timeout=timeout,
                           errors="replace")
        return r.stdout if r.returncode == 0 else ""
    except Exception:
        return ""


def head_sha(proj: str | None = None) -> str:
    return git(proj, "rev-parse", "HEAD").strip()


def head_tree(proj: str | None = None) -> str:
    return git(proj, "rev-parse", "HEAD^{tree}").strip()


def current_branch(proj: str | None = None) -> str:
    return git(proj, "rev-parse", "--abbrev-ref", "HEAD").strip()


def base_branch(proj: str | None = None) -> str:
    ref = git(proj, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD").strip()
    if ref:
        return ref.replace("refs/remotes/", "")
    for cand in ("origin/main", "origin/master", "main", "master"):
        if git(proj, "rev-parse", "--verify", "--quiet", cand).strip():
            return cand
    return "HEAD"


def merge_base(proj: str | None = None) -> str:
    ref = base_branch(proj)
    mb = git(proj, "merge-base", ref, "HEAD").strip()
    return mb or head_sha(proj)


def _glob_regex(pat: str):
    i, out = 0, []
    while i < len(pat):
        c = pat[i]
        if pat.startswith("**/", i):
            out.append("(?:.*/)?")
            i += 3
        elif pat.startswith("/**", i) and i + 3 == len(pat):
            out.append("(?:/.*)?")
            i += 3
        elif pat.startswith("**", i):
            out.append(".*")
            i += 2
        elif c == "*":
            out.append("[^/]*")
            i += 1
        elif c == "?":
            out.append("[^/]")
            i += 1
        elif c == "[" and "]" in pat[i + 2:]:
            j = pat.index("]", i + 2)
            out.append(pat[i:j + 1])
            i = j + 1
        else:
            out.append(re.escape(c))
            i += 1
    return re.compile("^" + "".join(out) + "$")


_GLOBS: dict = {}


def glob_match(path: str, pat: str) -> bool:
    p, pat = slash(path), slash(pat)
    rx = _GLOBS.get(pat)
    if rx is None:
        rx = _GLOBS[pat] = _glob_regex(pat)
    if rx.match(p):
        return True
    if "/" not in pat:
        return bool(rx.match(p.rsplit("/", 1)[-1]))
    return False


def ignored(path: str, patterns: list) -> bool:
    return any(glob_match(path, pat) for pat in patterns or [])


def ignore_list(cfg: dict | None) -> list:
    v = ((cfg or {}).get("verify") or {}).get("ignore")
    return v if isinstance(v, list) else list(DEFAULT_IGNORE)


def changed_paths(proj: str | None = None, base: str | None = None) -> list:
    proj = project(proj)
    base = base if base is not None else merge_base(proj)
    names = set()
    if base:
        names.update(git(proj, "diff", "--name-only", base).splitlines())
    names.update(git(proj, "ls-files", "--others", "--exclude-standard").splitlines())
    return sorted(slash(n) for n in names if n and not slash(n).startswith(STATE_DIR + "/"))


def changed_lines(proj: str | None = None, base: str | None = None) -> int:
    proj = project(proj)
    base = base if base is not None else merge_base(proj)
    total = 0
    for line in git(proj, "diff", "--numstat", base).splitlines() if base else []:
        parts = line.split("\t")
        if len(parts) >= 3:
            for v in parts[:2]:
                if v.isdigit():
                    total += int(v)
    for f in git(proj, "ls-files", "--others", "--exclude-standard").splitlines():
        if slash(f).startswith(STATE_DIR + "/"):
            continue
        try:
            with open(os.path.join(proj, f), "rb") as fh:
                data = fh.read(400000)
            if b"\0" not in data[:4096]:
                total += data.count(b"\n") + (1 if data and not data.endswith(b"\n") else 0)
        except OSError:
            continue
    return total


def dirty_paths(proj: str | None = None) -> list:
    out = git(proj, "status", "--porcelain=v1", "-z", "--untracked-files=all")
    paths = []
    parts = out.split("\0")
    i = 0
    while i < len(parts):
        entry = parts[i]
        i += 1
        if len(entry) < 4:
            continue
        status, path = entry[:2], entry[3:]
        if status[0] in "RC":
            i += 1
        if not slash(path).startswith(STATE_DIR + "/"):
            paths.append(slash(path))
    return paths


def normalize_command(c, index: int) -> dict | None:
    if isinstance(c, str):
        return {"name": f"cmd{index + 1}", "cmd": c, "rung": 2, "compiles": True}
    if isinstance(c, dict) and isinstance(c.get("cmd"), str) and c["cmd"].strip():
        rung = c.get("rung", 2)
        if isinstance(rung, bool) or not isinstance(rung, int) or not 0 <= rung <= 3:
            rung = 2
        compiles = c.get("compiles", True)
        return {"name": c.get("name") or f"cmd{index + 1}", "cmd": c["cmd"], "rung": rung,
                "compiles": compiles if isinstance(compiles, bool) else True}
    return None


def configured_commands(cfg: dict | None) -> list:
    conf = ((cfg or {}).get("verify") or {}).get("commands") or []
    out = []
    for i, c in enumerate(conf):
        entry = normalize_command(c, i)
        if entry:
            out.append(entry)
    return out


def _pkg_runner(proj: str) -> str:
    if os.path.exists(os.path.join(proj, "pnpm-lock.yaml")):
        return "pnpm -s"
    if os.path.exists(os.path.join(proj, "yarn.lock")):
        return "yarn -s"
    if os.path.exists(os.path.join(proj, "bun.lockb")) or os.path.exists(os.path.join(proj, "bun.lock")):
        return "bun run"
    return "npm run -s"


def _makefile_targets(path: str) -> set:
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            return set(re.findall(r"^([A-Za-z0-9_.-]+)\s*:(?!=)", f.read(), re.M))
    except OSError:
        return set()


def detect_entries(proj: str | None = None, cfg: dict | None = None) -> tuple:
    proj = project(proj)
    conf = configured_commands(cfg)
    if conf:
        return "configured", conf
    if not ((cfg or {}).get("verify") or {}).get("autodetect", False):
        return "managed (autodetect off; set verify.commands)", []

    def j(*p):
        return os.path.join(proj, *p)

    cmds: list = []
    labels = []

    def add(name, cmd, rung):
        cmds.append({"name": name, "cmd": cmd, "rung": rung, "compiles": True})

    mk = _makefile_targets(j("Makefile")) if os.path.exists(j("Makefile")) else set()
    if mk & {"check", "verify", "ci"}:
        t = next(x for x in ("verify", "check", "ci") if x in mk)
        return "make", [{"name": t, "cmd": f"make -s {t}", "rung": 3, "compiles": True}]

    if os.path.exists(j("package.json")):
        try:
            with open(j("package.json"), encoding="utf-8") as f:
                scripts = (json.load(f).get("scripts") or {})
        except Exception:
            scripts = {}
        run = _pkg_runner(proj)
        labels.append(f"node({run.split()[0]})")
        for name in ("typecheck", "type-check", "tsc", "check-types"):
            if name in scripts:
                add("typecheck", f"{run} {name}", 1)
                break
        if "lint" in scripts:
            add("lint", f"{run} lint", 0)
        test = scripts.get("test", "")
        if test and "no test specified" not in test:
            add("test", f"{run} test", 2)
        if "build" in scripts and not cmds:
            add("build", f"{run} build", 3)

    py_markers = [j("pyproject.toml"), j("setup.cfg"), j("pytest.ini"), j("tox.ini"), j("setup.py")]
    if any(os.path.exists(p) for p in py_markers):
        labels.append("python")
        pyproject = ""
        try:
            with open(j("pyproject.toml"), encoding="utf-8") as f:
                pyproject = f.read()
        except OSError:
            pass
        if "[tool.ruff" in pyproject or os.path.exists(j("ruff.toml")) or os.path.exists(j(".ruff.toml")):
            add("lint", "ruff check .", 0)
        if "[tool.mypy" in pyproject or os.path.exists(j("mypy.ini")):
            add("typecheck", "mypy .", 1)
        elif "[tool.pyright" in pyproject or os.path.exists(j("pyrightconfig.json")):
            add("typecheck", "pyright", 1)
        if ("pytest" in pyproject or os.path.exists(j("pytest.ini")) or os.path.isdir(j("tests"))
                or os.path.isdir(j("test"))):
            add("test", "python -m pytest -q", 2)

    if os.path.exists(j("Cargo.toml")):
        labels.append("rust")
        add("check", "cargo check -q --all-targets", 1)
        add("test", "cargo test -q", 2)
    if os.path.exists(j("go.mod")):
        labels.append("go")
        add("vet", "go vet ./...", 1)
        add("test", "go test ./...", 2)
    if os.path.exists(j("Gemfile")):
        labels.append("ruby")
        if os.path.isdir(j("spec")):
            add("test", "bundle exec rspec", 2)
    if not cmds and mk & {"test", "lint"}:
        labels.append("make")
        for t, rung in (("lint", 0), ("test", 2)):
            if t in mk:
                add(t, f"make -s {t}", rung)
    return "+".join(labels) or "unknown", cmds


def detect_commands(proj: str | None = None, cfg: dict | None = None) -> tuple:
    label, entries = detect_entries(proj, cfg)
    return label, [(e["name"], e["cmd"]) for e in entries]


def criteria_entries(criteria: list | None) -> list:
    out = []
    for c in criteria or []:
        if isinstance(c, dict) and c.get("cmd"):
            out.append({"name": c["id"], "cmd": c["cmd"], "rung": 2, "compiles": True, "criterion": True})
    return out


def verify_plan(proj: str | None = None, cfg: dict | None = None, criteria: list | None = None) -> list:
    _, cmds = detect_commands(proj, cfg)
    for c in criteria or []:
        if c.get("cmd"):
            cmds = cmds + [(c["id"], c["cmd"])]
    return cmds


def _run(args, cwd, ok_codes=(0,)):
    r = subprocess.run(args, cwd=cwd, capture_output=True, text=True, errors="replace")
    return r.stdout if r.returncode in ok_codes else ""


def diff_text(mode: str, base: str | None, proj: str) -> str:
    if mode == "staged":
        return _run(["git", "diff", "--cached", "-U3", "--no-color"], proj)
    if mode == "worktree":
        return _run(["git", "diff", "-U3", "--no-color"], proj) + untracked_diff(proj)
    ref = base or base_branch(proj)
    mb = _run(["git", "merge-base", ref, "HEAD"], proj).strip() or ref
    return _run(["git", "diff", "-U3", "--no-color", mb], proj) + untracked_diff(proj)


def untracked_diff(proj: str) -> str:
    out = ""
    for f in _run(["git", "ls-files", "--others", "--exclude-standard"], proj).splitlines():
        if slash(f).startswith(STATE_DIR + "/"):
            continue
        p = os.path.join(proj, f)
        try:
            if os.path.getsize(p) > 200_000:
                continue
            with open(p, "rb") as fh:
                if b"\0" in fh.read(4096):
                    continue
        except OSError:
            continue
        out += _run(["git", "diff", "--no-color", "--no-index", "--", "/dev/null", f], proj, ok_codes=(0, 1))
    return out


def parse_hunks(diff: str) -> list:
    hunks: list = []
    file_hdr: list = []
    path = None
    cur = None
    new_file = False

    def close():
        nonlocal cur
        if cur:
            cur["text"] = "\n".join(cur.pop("lines"))
            hunks.append(cur)
            cur = None

    for line in diff.split("\n"):
        if line.startswith("diff --git ") or line.startswith("diff --no-index"):
            close()
            file_hdr = [line]
            path = None
            new_file = False
            continue
        if cur is None and file_hdr and not line.startswith("@@"):
            file_hdr.append(line)
            if line.startswith("+++ "):
                p = line[4:].strip()
                path = p[2:] if p.startswith(("a/", "b/")) else p
            if line.startswith("--- ") and path is None:
                p = line[4:].strip()
                if p != "/dev/null":
                    path = p[2:] if p.startswith(("a/", "b/")) else p
            if line.startswith("new file mode") or line == "--- /dev/null":
                new_file = True
            continue
        m = HUNK_RE.match(line)
        if m:
            close()
            cur = {"id": f"h{len(hunks) + 1}", "file": path or "?", "header": line, "file_header": "\n".join(file_hdr),
                   "new_file": new_file, "add": 0, "del": 0, "lines": [line]}
            continue
        if cur is not None:
            if line.startswith("+"):
                cur["add"] += 1
            elif line.startswith("-"):
                cur["del"] += 1
            elif line.startswith("diff "):
                close()
                continue
            cur["lines"].append(line)
    close()
    return [h for h in hunks if not slash(h["file"]).startswith(STATE_DIR + "/")]


def first_change(h: dict) -> str:
    for ln in h["text"].split("\n")[1:]:
        if ln[:1] in "+-" and ln[1:].strip():
            return ln[:90]
    return ""


def conflicted_files(proj: str) -> list:
    return [x for x in _run(["git", "diff", "--name-only", "--diff-filter=U"], proj).splitlines() if x]


def parse_conflicts(path: str) -> list:
    with open(path, encoding="utf-8", errors="replace") as f:
        lines = f.read().split("\n")
    out, i = [], 0
    while i < len(lines):
        if lines[i].startswith("<<<<<<<"):
            start, ours, base, theirs = i, [], [], []
            i += 1
            section = "ours"
            while i < len(lines) and not lines[i].startswith(">>>>>>>"):
                if lines[i].startswith("|||||||"):
                    section = "base"
                elif lines[i].startswith("=======") and section in ("ours", "base"):
                    section = "theirs"
                else:
                    {"ours": ours, "base": base, "theirs": theirs}[section].append(lines[i])
                i += 1
            out.append({"start": start, "end": i, "ours": "\n".join(ours), "base": "\n".join(base),
                        "theirs": "\n".join(theirs)})
        i += 1
    return out


def resolve_conflict(path: str, index: int, how: str) -> bool:
    with open(path, encoding="utf-8", errors="replace") as f:
        lines = f.read().split("\n")
    blocks = parse_conflicts(path)
    if index >= len(blocks):
        return False
    b = blocks[index]
    if how == "ours":
        repl = b["ours"].split("\n") if b["ours"] else []
    elif how == "theirs":
        repl = b["theirs"].split("\n") if b["theirs"] else []
    elif how == "both":
        repl = (b["ours"].split("\n") if b["ours"] else []) + (b["theirs"].split("\n") if b["theirs"] else [])
    else:
        return False
    lines[b["start"]: b["end"] + 1] = repl
    with open(path, "w", encoding="utf-8") as f:
        f.write("\n".join(lines))
    return True
