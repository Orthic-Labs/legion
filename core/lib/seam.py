from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
import sys
import time

_HERE = os.path.dirname(os.path.abspath(__file__))
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import repo

TEST_RE = re.compile(
    r"(^|/)(tests?|__tests__|spec|specs)/|(^|/)test_[^/]*\.py$|_test\.(py|go|rs|swift)$|\.(test|spec)\.[cm]?[jt]sx?$"
    r"|Tests?\.swift$|(^|/)Tests/"
)
NPM_LOCKS = ("package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "pnpm-workspace.yaml",
             ".nvmrc", ".npmrc")
CARGO_SHARED = ("Cargo.toml", "Cargo.lock", ".cargo/config.toml", "rust-toolchain.toml")
PY_LOCKS = ("uv.lock", "poetry.lock", "requirements.txt", "requirements-dev.txt", "setup.cfg", "tox.ini",
            "pytest.ini")
SKIP_DIRS = ("node_modules/", ".build/", "target/", ".venv/", "__pycache__/")
DEP_KINDS = ("dependencies", "dev-dependencies", "build-dependencies")

_FILES: dict = {}


def _lg():
    import lg
    return lg


def _root(proj):
    return proj or _lg().project_root()


def _cfg(proj):
    try:
        return _lg().load_config(proj) or {}
    except Exception:
        return {}


def _unavailable(provider: str, reason: str, precision: str = "package") -> dict:
    return {"status": "unavailable", "packages": [], "tests": [], "inputs": [], "provider": provider,
            "precision": precision, "reason": reason[:200]}


def _files(proj: str, tree: str) -> list:
    key = (proj, tree)
    if tree and key in _FILES:
        return _FILES[key]
    out = repo.git(proj, "ls-files", "-co", "--exclude-standard", "-z", timeout=30)
    files = sorted(set(repo.slash(f) for f in out.split("\0")
                       if f and not repo.slash(f).startswith(repo.STATE_DIR + "/")))
    files = [f for f in files if not any(("/" + f).find("/" + d) >= 0 for d in SKIP_DIRS)]
    if tree:
        if len(_FILES) > 8:
            _FILES.clear()
        _FILES[key] = files
    return files


def _read(proj: str, rel: str) -> str:
    try:
        with open(os.path.join(proj, rel), encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return ""


def _strip_comment(line: str) -> str:
    quote = None
    for i, ch in enumerate(line):
        if quote:
            if ch == quote:
                quote = None
        elif ch in "\"'":
            quote = ch
        elif ch == "#":
            return line[:i]
    return line


def _unquote(v: str) -> str:
    v = v.strip()
    if len(v) >= 2 and v[0] == v[-1] and v[0] in "\"'":
        return v[1:-1]
    return v


def toml_lite(text: str) -> dict:
    tables: dict = {"": {}}
    cur = ""
    key = None
    buf: list = []
    depth = 0
    for raw in text.splitlines():
        line = _strip_comment(raw)
        if key is not None:
            buf.append(line)
            depth += sum(line.count(c) for c in "[{") - sum(line.count(c) for c in "]}")
            if depth <= 0:
                tables[cur][key] = " ".join(buf)
                key = None
            continue
        s = line.strip()
        if not s:
            continue
        if s.startswith("["):
            m = re.match(r"^\[\[?\s*(.+?)\s*\]\]?$", s)
            if m:
                cur = ".".join(_unquote(p) for p in re.findall(r"\"[^\"]*\"|'[^']*'|[^.\s]+", m.group(1)))
                tables.setdefault(cur, {})
            continue
        m = re.match(r"^([A-Za-z0-9_\-\.\"']+)\s*=\s*(.*)$", s)
        if not m:
            continue
        k, v = _unquote(m.group(1)), m.group(2)
        d = sum(v.count(c) for c in "[{") - sum(v.count(c) for c in "]}")
        if d > 0:
            key, buf, depth = k, [v], d
        else:
            tables[cur][k] = v
    if key is not None:
        tables[cur][key] = " ".join(buf)
    return tables


def _dir(rel: str) -> str:
    d = rel.rsplit("/", 1)[0] if "/" in rel else "."
    return d or "."


def _join(base: str, rel: str) -> str:
    p = os.path.normpath(os.path.join("" if base == "." else base, rel)).replace("\\", "/")
    return "." if p in ("", ".") else p


def _at(dirpath: str, name: str) -> str:
    return name if dirpath == "." else dirpath + "/" + name


def _owns(dirpath: str, path: str) -> bool:
    return dirpath == "." or path == dirpath or path.startswith(dirpath + "/")


def _cargo_dep_paths(tables: dict) -> tuple:
    paths, workspace_names = [], []
    for name, entries in tables.items():
        parts = name.split(".")
        leaf = next((i for i, p in enumerate(parts) if p in DEP_KINDS), None)
        if leaf is None:
            continue
        ws = parts[0] == "workspace" and leaf == 1
        if leaf == len(parts) - 1:
            for k, v in entries.items():
                if k.endswith(".workspace") and v.strip() == "true":
                    workspace_names.append(k[:-len(".workspace")])
                    continue
                if k.endswith(".path"):
                    paths.append((ws, k[:-len(".path")], _unquote(v)))
                    continue
                m = re.search(r"path\s*=\s*[\"']([^\"']+)[\"']", v)
                if m:
                    paths.append((ws, k, m.group(1)))
                elif re.search(r"workspace\s*=\s*true", v):
                    workspace_names.append(k)
        else:
            dep_name = ".".join(parts[leaf + 1:])
            if "path" in entries:
                paths.append((ws, dep_name, _unquote(entries["path"])))
            elif entries.get("workspace", "").strip() == "true":
                workspace_names.append(dep_name)
    return paths, workspace_names


def _discover_cargo(proj: str, files: list) -> list:
    manifests = [f for f in files if f.rsplit("/", 1)[-1] == "Cargo.toml"]
    parsed = {f: toml_lite(_read(proj, f)) for f in manifests}
    roots = {_dir(f): parsed[f] for f in manifests if "workspace" in parsed[f]}
    out = []
    for f in manifests:
        t = parsed[f]
        d = _dir(f)
        if "package" not in t:
            continue
        ws_dir = None
        for cand in sorted(roots, key=len, reverse=True):
            if _owns(cand, d):
                ws_dir = cand
                break
        deps, ws_names = _cargo_dep_paths(t)
        ws_paths = {}
        if ws_dir is not None:
            for _, name, p in _cargo_dep_paths(roots[ws_dir])[0]:
                ws_paths[name] = _join(ws_dir, p)
        dirs = set(_join(d, p) for _, _, p in deps)
        dirs.update(ws_paths[n] for n in ws_names if n in ws_paths)
        base = ws_dir if ws_dir is not None else d
        extra = [f] + [_at(base, n) for n in CARGO_SHARED]
        out.append({"eco": "cargo", "dir": d, "name": _unquote(t["package"].get("name", d)), "deps": dirs,
                    "extra": [e for e in extra if e in files]})
    return out


def _discover_npm(proj: str, files: list) -> list:
    manifests = [f for f in files if f.rsplit("/", 1)[-1] == "package.json"]
    data = {}
    for f in manifests:
        try:
            data[f] = json.loads(_read(proj, f) or "{}")
        except ValueError:
            data[f] = {}
        if not isinstance(data[f], dict):
            data[f] = {}
    roots = {}
    for f in manifests:
        ws = data[f].get("workspaces")
        if isinstance(ws, dict):
            ws = ws.get("packages")
        if isinstance(ws, list) and ws:
            roots[_dir(f)] = f
    names = {}
    for f in manifests:
        if _dir(f) not in roots:
            names[data[f].get("name") or _dir(f)] = _dir(f)
    out = []
    for f in manifests:
        d = _dir(f)
        if d in roots:
            continue
        deps = set()
        for field in ("dependencies", "devDependencies", "peerDependencies", "optionalDependencies"):
            for dep in (data[f].get(field) or {}):
                if dep in names and names[dep] != d:
                    deps.add(names[dep])
        ws_dir = None
        for cand in sorted(roots, key=len, reverse=True):
            if cand != d and _owns(cand, d):
                ws_dir = cand
                break
        base = ws_dir if ws_dir is not None else d
        extra = [f] + ([roots[ws_dir]] if ws_dir is not None else []) + [_at(base, n) for n in NPM_LOCKS]
        out.append({"eco": "npm", "dir": d, "name": data[f].get("name") or d, "deps": deps,
                    "extra": [e for e in extra if e in files]})
    return out


def _discover_swift(proj: str, files: list) -> list:
    out = []
    for f in files:
        if f.rsplit("/", 1)[-1] != "Package.swift":
            continue
        d = _dir(f)
        text = _read(proj, f)
        m = re.search(r"Package\(\s*name:\s*\"([^\"]+)\"", text)
        deps = set(_join(d, p) for p in re.findall(
            r"\.package\(\s*(?:name:\s*\"[^\"]*\"\s*,\s*)?path:\s*\"([^\"]+)\"", text))
        extra = [f, _at(d, "Package.resolved")]
        out.append({"eco": "swift", "dir": d, "name": m.group(1) if m else d, "deps": deps,
                    "extra": [e for e in extra if e in files]})
    return out


def _norm_name(name: str) -> str:
    return re.sub(r"[-_.]+", "-", str(name).strip().lower())


def _dep_name(spec: str) -> str:
    m = re.match(r"^\s*([A-Za-z0-9][A-Za-z0-9._\-]*)", spec)
    return _norm_name(m.group(1)) if m else ""


def _discover_python(proj: str, files: list) -> list:
    out = []
    for f in files:
        if f.rsplit("/", 1)[-1] != "pyproject.toml":
            continue
        d = _dir(f)
        t = toml_lite(_read(proj, f))
        name = _unquote((t.get("project") or {}).get("name") or (t.get("tool.poetry") or {}).get("name") or d)
        deps = set()
        for table, entries in t.items():
            if table.endswith(".dependencies") or table == "tool.uv.sources":
                for v in entries.values():
                    m = re.search(r"path\s*=\s*[\"']([^\"']+)[\"']", v)
                    if m:
                        deps.add(_join(d, m.group(1)))
        extra = [f] + [_at(d, n) for n in PY_LOCKS]
        named = set()
        for table, entries in t.items():
            if table == "project" or table.startswith("project.optional-dependencies") or \
                    table == "dependency-groups":
                for key, v in entries.items():
                    if key == "dependencies" or table != "project":
                        named.update(_dep_name(x) for x in re.findall(r"[\"']([^\"']+)[\"']", v))
            elif table.endswith("poetry.dependencies"):
                named.update(_norm_name(k) for k in entries)
        out.append({"eco": "python", "dir": d, "name": name, "deps": deps, "named": named,
                    "extra": [e for e in extra if e in files]})
    by_name = {_norm_name(p["name"]): p["dir"] for p in out}
    for p in out:
        p["deps"] = set(p["deps"]) | set(by_name[n] for n in p.pop("named") if n in by_name and by_name[n] != p["dir"])
    return out


def _discover_go(proj: str, files: list) -> list:
    out = []
    for f in files:
        if f.rsplit("/", 1)[-1] != "go.mod":
            continue
        d = _dir(f)
        text = _read(proj, f)
        m = re.search(r"^\s*module\s+(\S+)", text, re.M)
        deps = set(_join(d, p) for p in re.findall(r"=>\s*(\.{1,2}/\S*)", text))
        extra = [f, _at(d, "go.sum"), "go.work", "go.work.sum"]
        out.append({"eco": "go", "dir": d, "name": m.group(1) if m else d, "deps": deps,
                    "extra": [e for e in extra if e in files]})
    return out


def discover(proj: str, files: list) -> list:
    pkgs = []
    for fn in (_discover_cargo, _discover_npm, _discover_swift, _discover_python, _discover_go):
        pkgs += fn(proj, files)
    return pkgs


def _owners(path: str, pkgs: list) -> list:
    best, out = -1, []
    for p in pkgs:
        if not _owns(p["dir"], path):
            continue
        size = 0 if p["dir"] == "." else len(p["dir"])
        if size > best:
            best, out = size, [p]
        elif size == best:
            out.append(p)
    return out


def _owned_files(pkg: dict, pkgs: list, files: list) -> list:
    inner = [q["dir"] for q in pkgs if q["dir"] != pkg["dir"] and _owns(pkg["dir"], q["dir"])]
    out = []
    for f in files:
        if not _owns(pkg["dir"], f):
            continue
        if not any(_owns(d, f) for d in inner):
            out.append(f)
    return out


def _manifest_affected(paths: list, tree: str, proj: str, cfg: dict) -> dict:
    deadline = time.monotonic() + max(int(((cfg.get("seam") or {}).get("timeout_ms")) or 2000), 100) / 1000.0
    ignore = repo.ignore_list(cfg)
    norm = []
    for p in paths:
        p = repo.slash(p)
        norm.append(p[2:] if p.startswith("./") else p)
    relevant = sorted(set(p for p in norm if p and not repo.ignored(p, ignore)
                          and not p.startswith(repo.STATE_DIR + "/")))
    if not relevant:
        return {"status": "ok", "packages": [], "tests": [], "inputs": [], "provider": "manifest",
                "precision": "package"}
    files = _files(proj, tree)
    pkgs = discover(proj, files)
    if time.monotonic() > deadline:
        return _unavailable("manifest", "timeout while reading manifests")
    if not pkgs:
        return _unavailable("manifest", "no Cargo, npm, SwiftPM, pyproject or go.mod manifest found")
    shared: dict = {}
    for p in pkgs:
        for f in p["extra"]:
            shared.setdefault(f, []).append(p)
    changed, unowned = {}, []
    for path in relevant:
        hit = shared.get(path) or _owners(path, pkgs)
        if hit:
            for p in hit:
                changed[(p["eco"], p["dir"])] = p
        else:
            unowned.append(path)
    if not changed:
        return _unavailable("manifest", "no manifest package owns the changed paths: " + ", ".join(unowned[:3]))
    rdeps: dict = {}
    for p in pkgs:
        for d in p["deps"]:
            rdeps.setdefault(d, []).append(p)
    affected_pkgs = dict(changed)
    queue = list(changed.values())
    while queue:
        p = queue.pop()
        for q in rdeps.get(p["dir"], []):
            k = (q["eco"], q["dir"])
            if k not in affected_pkgs:
                affected_pkgs[k] = q
                queue.append(q)
    inputs = set()
    for p in affected_pkgs.values():
        seen, stack = set(), [p]
        while stack:
            q = stack.pop()
            k = (q["eco"], q["dir"])
            if k in seen:
                continue
            seen.add(k)
            inputs.update(_owned_files(q, pkgs, files))
            inputs.update(q["extra"])
            for d in q["deps"]:
                stack.extend(x for x in pkgs if x["dir"] == d)
        if time.monotonic() > deadline:
            return _unavailable("manifest", "timeout while collecting inputs")
    inputs = sorted(f for f in inputs if not repo.ignored(f, ignore))
    return {
        "status": "ok",
        "packages": sorted(set(p["dir"] for p in affected_pkgs.values())),
        "tests": [f for f in inputs if TEST_RE.search(f)],
        "inputs": inputs,
        "provider": "manifest",
        "precision": "package",
    }


def _blueprint_tool():
    for name in ("membrane", "pulse"):
        found = shutil.which(name)
        if found:
            return found
    return None


def _blueprint_affected(paths: list, tree: str, proj: str, cfg: dict):
    tool = _blueprint_tool()
    if tool is None:
        return None
    timeout = max(int(((cfg.get("seam") or {}).get("timeout_ms")) or 2000), 100) / 1000.0
    try:
        r = subprocess.run([tool, "blueprint", "affected", "--json", "--tree", tree] + list(paths), cwd=proj,
                           capture_output=True, text=True, timeout=timeout, errors="replace", creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except subprocess.TimeoutExpired:
        return _unavailable("blueprint", "timeout", "symbol")
    except OSError as exc:
        return _unavailable("blueprint", "cannot start: %s" % exc, "symbol")
    if r.returncode != 0:
        return _unavailable("blueprint", "exit-nonzero", "symbol")
    try:
        data = json.loads(r.stdout)
    except ValueError:
        return _unavailable("blueprint", "bad-output", "symbol")
    if not isinstance(data, dict) or data.get("status") not in ("ok", "unavailable"):
        return _unavailable("blueprint", "bad-output", "symbol")
    if data["status"] == "unavailable":
        return _unavailable("blueprint", str(data.get("reason") or "unavailable"), "symbol")
    for key in ("packages", "tests", "inputs"):
        if not isinstance(data.get(key), list) or not all(isinstance(x, str) for x in data[key]):
            return _unavailable("blueprint", "bad-output", "symbol")
    return {"status": "ok", "packages": data["packages"], "tests": data["tests"], "inputs": data["inputs"],
            "provider": "blueprint", "precision": "symbol" if data.get("precision") == "symbol" else "package"}


def affected(paths: list, tree: str, *, proj: str | None = None) -> dict:
    proj = _root(proj)
    cfg = _cfg(proj)
    if ((cfg.get("seam") or {}).get("provider")) == "blueprint":
        res = _blueprint_affected(paths, tree, proj, cfg)
        if res is not None and res["status"] == "ok":
            return res
    return _manifest_affected(list(paths), tree, proj, cfg)


def diagnostics(paths: list, tree: str, *, proj: str | None = None) -> dict:
    return {"status": "unavailable", "items": [], "reason": "the manifest provider has no diagnostics"}
