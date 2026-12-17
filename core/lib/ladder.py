from __future__ import annotations

import glob as _glob
import hashlib
import json
import os
import re
import subprocess
import sys
import time

_HERE = os.path.dirname(os.path.abspath(__file__))
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import lifecycle
import repo
import seam

RUNGS = ("R0", "R1", "R2", "R3")
VERDICT_SCHEMA = "rightkit.class-a-verdict/1"
PREFLIGHT_SCHEMA = "rustright.preflight/1"
_LEGACY_VERDICT = re.compile(r"^(.*)/verdicts/([^/]+)/([0-9a-f]{40})\.json$")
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
CODE_EXT = re.compile(
    r"\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|sql|sh|bash|zsh|"
    r"vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|tf|proto|graphql|json|ya?ml|toml|ini|cfg|gradle|cmake|mk)$"
    r"|(^|/)(Makefile|Dockerfile|Justfile)$", re.I)
DEFAULT_CRITICAL = [
    "**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**", "**/*.entitlements",
    "**/payments/**", "**/billing/**",
]
MANIFESTS = ("Cargo.toml", "package.json", "pyproject.toml", "Package.swift", "go.mod", "Gemfile")
DEP_LINE = (
    re.compile(r"^\+\s*([A-Za-z0-9_\-]+)\s*=\s*[\"{]"),
    re.compile(r"^\+\s*\"(@?[A-Za-z0-9_\-/.]+)\"\s*:\s*\"[\^~<>=*0-9a-zA-Z.\-:/ ]+\""),
    re.compile(r"^\+\s*(\.package\(.*)$"),
    re.compile(r"^\+\s*([a-z0-9.\-/]+)\s+v[0-9]"),
)


def _g(cfg: dict | None, dotted: str, default=None):
    node = cfg or {}
    for part in dotted.split("."):
        if not isinstance(node, dict) or part not in node:
            return default
        node = node[part]
    return node


def _lg():
    import lg
    return lg


def is_managed(cfg: dict) -> bool:
    return _g(cfg, "ladder.mode", "local") == "managed"


def _read_json(path: str) -> dict:
    try:
        with open(path, encoding="utf-8") as f:
            data = json.load(f)
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def user_config_path() -> str:
    return os.path.join(os.path.expanduser("~"), ".legion", "config.json")


def repo_config(proj: str) -> dict:
    return _read_json(os.path.join(proj, repo.STATE_DIR, "config.json"))


def ladder_configured(proj: str) -> bool:
    for data in (repo_config(proj), _read_json(user_config_path())):
        if isinstance(data.get("ladder"), dict) and data["ladder"]:
            return True
    return False


def repo_sets_local(proj: str) -> bool:
    return _g(repo_config(proj), "ladder.mode") == "local"


def expensive(cfg: dict, cmd: str) -> bool:
    pats = _g(cfg, "budget.expensive") or EXPENSIVE
    for pat in pats:
        try:
            if re.search(pat, cmd):
                return True
        except re.error:
            continue
    return False


def can_start(cfg: dict, proj: str, entry: dict) -> tuple:
    heavy = entry.get("compiles", True) or expensive(cfg, entry["cmd"])
    if is_managed(cfg):
        if heavy:
            return False, "managed-no-compile"
        return True, None
    if heavy and not repo_sets_local(proj):
        return False, "local-not-enabled"
    return True, None


def rung_obj(result: str, reason=None, source: str = "command", issuer: str = "self", verified: bool = False,
             receipt_path=None, job_id=None, started=None, ended=None) -> dict:
    return {"result": result, "reason": reason, "source": source, "issuer": issuer, "issuer_verified": verified,
            "receipt_path": receipt_path, "job_id": job_id, "started_at": started, "ended_at": ended}


def source_of(cfg: dict, rung: str) -> str:
    if rung == "R1":
        return "seam"
    if rung == "R0":
        return "verdict" if _g(cfg, "ladder.R0.source", "commands") == "verdict" else "command"
    src = _g(cfg, "ladder.%s.source" % rung, "commands")
    if rung == "R3" and _g(cfg, "push.qualification", "local") == "ci" and _g(cfg, "ladder.R3.ci_cmd"):
        return "ci"
    return "receipt" if src == "receipt" else "command"


def status_text(highest: int, missing: list) -> str:
    head = "verified@R%d" % highest if highest >= 0 else "unverified"
    return head + ((", " + " ".join(missing) + " not run") if missing else "")


def highest_rung(rungs: dict) -> int:
    top = -1
    for i, name in enumerate(RUNGS):
        if rungs[name]["result"] == "pass":
            top = i
    return top


def missing_rungs(required: list, rungs: dict) -> list:
    return [n for n in RUNGS if n in required and rungs[n]["result"] in ("not-run", "pending")]


def outcome(required: list, rungs: dict) -> tuple:
    failed = [n for n in RUNGS if n in required and rungs[n]["result"] == "fail"]
    if failed:
        return "failed", "required rung failed: " + " ".join(failed)
    other = [n for n in RUNGS if n in required and rungs[n]["result"] == "not-run"
             and rungs[n]["reason"] != "no-receipt"]
    if other:
        return "active", "required rung not run: " + ", ".join("%s (%s)" % (n, rungs[n]["reason"]) for n in other)
    waiting = [n for n in RUNGS if n in required and (rungs[n]["result"] == "pending"
                                                       or (rungs[n]["result"] == "not-run"))]
    if waiting:
        return "awaiting-run", "waiting on a broker run: " + " ".join(waiting)
    if all(rungs[n]["result"] == "pass" for n in required):
        return "verified", "every required rung passed"
    return "active", "required rung has no passing result"


def record_issuer(rungs: dict) -> tuple:
    top = highest_rung(rungs)
    if top < 0:
        return "self", False
    r = rungs[RUNGS[top]]
    return r["issuer"], bool(r["issuer_verified"])


def _is_code(path: str, ignore: list) -> bool:
    return not repo.ignored(path, ignore) and bool(CODE_EXT.search(path))


def _new_dependency(proj: str, paths: list, base: str) -> bool:
    for path in paths:
        if path.rsplit("/", 1)[-1] not in MANIFESTS and not re.match(r"^requirements[^/]*\.txt$",
                                                                     path.rsplit("/", 1)[-1]):
            continue
        diff = repo.git(proj, "diff", "-U0", base, "--", path) if base else ""
        added, removed = set(), set()
        for line in diff.splitlines():
            if line.startswith("-") and not line.startswith("---"):
                m = re.match(r"^-\s*\"?([A-Za-z0-9_@\-/.]+)\"?\s*[=:\s]", line)
                if m:
                    removed.add(m.group(1))
            elif line.startswith("+") and not line.startswith("+++"):
                for rx in DEP_LINE:
                    m = rx.match(line)
                    if m:
                        added.add(m.group(1))
                        break
                else:
                    m = re.match(r"^\+([A-Za-z0-9_.\-]+)\s*[=<>~]", line)
                    if m and path.rsplit("/", 1)[-1].startswith("requirements"):
                        added.add(m.group(1))
        if added - removed:
            return True
    return False


def diff_facts(proj: str, cfg: dict, tree: str, base: str | None = None) -> dict:
    base = base if base is not None else repo.merge_base(proj)
    if not tree:
        return _diff_facts(proj, cfg, tree, base)
    cached = repo.cached(proj, "facts:%s:%s" % (base, tree), lambda: _diff_facts(proj, cfg, tree, base))
    return cached if isinstance(cached, dict) else _diff_facts(proj, cfg, tree, base)


def _diff_facts(proj: str, cfg: dict, tree: str, base: str) -> dict:
    paths = repo.changed_paths(proj, base)
    aff = seam.affected(paths, tree, proj=proj)
    return {
        "paths": paths,
        "changed_lines": repo.changed_lines(proj, base),
        "packages": list(aff["packages"]) if aff["status"] == "ok" else [],
        "new_dependency": _new_dependency(proj, paths, base),
        "public_api": False,
        "affected": aff,
    }


def _fallback_depth(facts: dict, cfg: dict) -> int:
    ignore = repo.ignore_list(cfg)
    paths = [p for p in facts["paths"] if not repo.ignored(p, ignore)]
    if not paths:
        return 0
    critical = _g(cfg, "depth.critical_paths") or DEFAULT_CRITICAL
    if any(repo.glob_match(p, c) for p in paths for c in critical) or len(facts["packages"]) >= 3:
        return 3
    if len(facts["packages"]) >= 2 or facts["new_dependency"] or facts["public_api"]:
        return 2
    code = [p for p in paths if _is_code(p, ignore)]
    if len(paths) <= 1 and facts["changed_lines"] <= 19 and not code:
        return 0
    return 1


def depth_of(proj: str, cfg: dict, facts: dict, task_depth: int = 0) -> int:
    try:
        key = "depth:" + hashlib.sha1(json.dumps([facts, cfg, int(task_depth or 0)], sort_keys=True, default=str).encode("utf-8")).hexdigest()
    except (TypeError, ValueError):
        return _depth_of(proj, cfg, facts, task_depth)
    value = repo.cached(proj, key, lambda: {"depth": _depth_of(proj, cfg, facts, task_depth)})
    return int(value["depth"]) if isinstance(value, dict) and "depth" in value else _depth_of(proj, cfg, facts, task_depth)


def _depth_of(proj: str, cfg: dict, facts: dict, task_depth: int = 0) -> int:
    depth = None
    router = os.path.join(os.path.dirname(_HERE), "router")
    if os.path.isdir(router):
        if router not in sys.path:
            sys.path.insert(0, router)
        try:
            import classify
            ignore = repo.ignore_list(cfg)
            kept = [p for p in facts["paths"] if not repo.ignored(p, ignore)]
            value = classify.depth_from_diff(kept, facts["changed_lines"], facts["packages"],
                                             facts["new_dependency"], facts["public_api"], cfg)
            if isinstance(value, str) and re.match(r"^L[0-3]$", value):
                depth = int(value[1])
        except Exception:
            depth = None
    if depth is None:
        depth = _fallback_depth(facts, cfg)
    return max(depth, int(task_depth or 0))


def local_commands(cfg: dict, proj: str, criteria: list | None) -> list:
    _, entries = repo.detect_entries(proj, cfg)
    return list(entries) + repo.criteria_entries(criteria)


def applicability(cfg: dict, proj: str, entries: list, diag: dict | None) -> dict:
    app = {}
    by_rung = {n: [e for e in entries if e["rung"] == i] for i, n in enumerate(RUNGS)}
    for name in RUNGS:
        src = source_of(cfg, name)
        if name == "R1":
            app[name] = bool(by_rung["R1"]) or bool(diag and diag.get("status") == "ok")
        elif src in ("verdict", "receipt", "ci"):
            app[name] = True
        else:
            app[name] = bool(by_rung[name])
    return app


def completion_rungs(depth: int) -> list:
    return [["R0"], ["R0", "R1", "R2"], list(RUNGS), list(RUNGS)][min(max(depth, 0), 3)]


def required_rungs(depth: int, cfg: dict, context: str, app: dict, legacy: bool = False) -> list:
    policy = _g(cfg, "push.policy", "by_depth")
    qual = _g(cfg, "push.qualification", "local")
    if legacy:
        return ["R0"] if app.get("R0") else []
    if context == "commit":
        return [] if is_managed(cfg) else (["R0"] if app.get("R0") else [])
    base = set(completion_rungs(depth))
    strict = depth >= 2 or policy == "r3"
    forced = set()
    if context == "push":
        if qual == "ci":
            want = {"R0"} if strict else base
        else:
            want = {"R3"} if depth >= 2 else set(base)
            if policy == "r3":
                want.add("R3")
                forced = {"R3"}
    elif context == "delivery":
        want = {"R3"} if strict else base
        if policy == "r3":
            forced = {"R3"}
    else:
        want = base
    return [n for n in RUNGS if n in want and (app.get(n) or n in forced)]


def need_verified(depth: int, context: str, cfg: dict) -> bool:
    return context in ("push", "delivery") and depth >= 3


def read_verdict(proj: str, cfg: dict, commit: str, tree: str):
    pat = _g(cfg, "ladder.R0.verdict_file")
    if not pat:
        return None, "no-verdict", None
    full = None
    candidates = []
    for ident in dict.fromkeys((commit, commit[:12], commit[:7])):
        path = pat.replace("{commit}", ident).replace("{tree}", tree)
        candidate = path if os.path.isabs(path) else os.path.join(proj, path)
        m = _LEGACY_VERDICT.match(candidate.replace("\\", "/"))
        if m and m.group(3) == commit:
            candidates.append(os.path.normpath("%s/results/%s/%s/preflight.json" % (m.group(1), m.group(2), commit)))
        candidates.append(candidate)
    for candidate in candidates:
        if os.path.isfile(candidate):
            full = candidate
            break
    if full is None:
        return None, "no-verdict", None
    try:
        with open(full, encoding="utf-8") as f:
            data = json.load(f)
    except (OSError, ValueError):
        return None, "bad-verdict", full
    if not isinstance(data, dict) or data.get("schema") not in (VERDICT_SCHEMA, PREFLIGHT_SCHEMA, None) or \
            not isinstance(data.get("scans", []), list) or not isinstance(data.get("checks", []), list) or "status" not in data or "commit" not in data:
        return None, "bad-verdict", full
    return data, None, full


def eval_r0_verdict(proj: str, cfg: dict) -> tuple:
    ignore = repo.ignore_list(cfg)
    dirty = [p for p in repo.dirty_paths(proj) if not repo.ignored(p, ignore)]
    if dirty:
        return rung_obj("not-run", "dirty-tree", "verdict"), {"dirty": dirty[:10]}
    head = repo.head_sha(proj)
    data, why, full = read_verdict(proj, cfg, head, repo.head_tree(proj))
    if data is None:
        return rung_obj("not-run", why, "verdict"), {}
    stamp = int(os.path.getmtime(full)) if full and os.path.exists(full) else None
    if data.get("commit") != head:
        return rung_obj("not-run", "unbound", "verdict"), {"verdict_commit": data.get("commit")}
    if data.get("schema") == PREFLIGHT_SCHEMA and data.get("tree") != repo.head_tree(proj):
        return rung_obj("not-run", "unbound", "verdict"), {"verdict_commit": data.get("commit")}
    bad = [s.get("id") for s in data.get("scans", []) + data.get("checks", []) if s.get("status") != "pass"]
    if data.get("status") == "pass" and not bad:
        return rung_obj("pass", None, "verdict", "gate", True, started=stamp, ended=stamp), {}
    return rung_obj("fail", "class-a-failed", "verdict", "gate", True, started=stamp, ended=stamp), \
        {"failed_scans": [b for b in bad if b]}


def run_entries(proj: str, cfg: dict, entries: list, rung: str, tree: str) -> tuple:
    lg = _lg()
    if not entries:
        return rung_obj("not-run", "unavailable", "command"), {}
    timeout = _g(cfg, "verify.timeout_s", 900)
    results, blocked, failed_output = [], [], []
    started = int(time.time())
    skip = repo.ignore_list(cfg) + [repo.STATE_DIR + "/**"]
    fp_before = lg.worktree_tree(proj, ignore=skip)
    for entry in entries:
        ok, why = can_start(cfg, proj, entry)
        if not ok:
            blocked.append((entry["name"], why))
            continue
        t0 = time.time()
        try:
            r = subprocess.run(entry["cmd"], shell=True, cwd=proj, capture_output=True, text=True, errors="replace",
                               timeout=timeout,
                               env=dict(os.environ, CI=os.environ.get("CI", "1"), FORCE_COLOR="0",
                                        LEGION_TREE=tree, LEGION_GATE=entry["name"]), creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
            code, out = r.returncode, (r.stdout or "") + (("\n" + r.stderr) if r.stderr else "")
        except subprocess.TimeoutExpired as exc:
            partial = exc.stdout if isinstance(exc.stdout, str) else ""
            code, out = 124, "TIMEOUT after %ss\n%s" % (timeout, partial)
        log = lg.save_full_log(out, proj, prefix="verify-%s" % entry["name"])
        results.append({"name": entry["name"], "cmd": entry["cmd"], "code": code,
                        "secs": round(time.time() - t0, 1), "log": log})
        if code != 0:
            squeezed, _ = lg.squeeze(out, max_chars=3500, head=10, tail=40)
            failed_output.append((entry["name"], squeezed))
            break
    ended = int(time.time())
    details = {"commands": results, "blocked": blocked, "failed_output": failed_output}
    if any(r["code"] != 0 for r in results):
        return rung_obj("fail", "command-failed", "command", "legion", True, started=started, ended=ended), details
    if blocked:
        return rung_obj("not-run", blocked[0][1], "command"), details
    if lg.worktree_tree(proj, ignore=skip) != fp_before:
        return rung_obj("not-run", "changed-during-run", "command"), details
    return rung_obj("pass", None, "command", "legion", True, started=started, ended=ended), details


def eval_r1(proj: str, cfg: dict, entries: list, diag: dict, tree: str) -> tuple:
    if entries:
        return run_entries(proj, cfg, entries, "R1", tree)
    if diag["status"] != "ok":
        return rung_obj("not-run", "unavailable", "seam"), {"reason": diag.get("reason")}
    errors = [i for i in diag.get("items", []) if i.get("severity") == "error"]
    if errors:
        return rung_obj("fail", "diagnostics-errors", "seam", "legion", True), {"items": errors[:20]}
    return rung_obj("pass", None, "seam", "legion", True), {}


def run_kind(cmd) -> str | None:
    if not cmd:
        return None
    m = re.search(r"\b(?:rightkit-host-gate|gate\s+run)\b.*?--to[ =](\w+)", cmd)
    if m:
        return None if m.group(1) == "check" else "gate:" + m.group(1)
    m = re.search(r"\brustright\s+cargo\s+(\S+)", cmd)
    if m:
        return "cargo:" + m.group(1)
    m = re.search(r"\brustright\s+adapter\s+(\S+)", cmd)
    if m:
        return "adapter:" + m.group(1)
    m = re.search(r"\brun-batch\.sh\s+(\S+)", cmd)
    if m:
        return "batch:" + m.group(1)
    if re.search(r"\bgh\s+(workflow\s+run|run\s+rerun)\b", cmd):
        return "ci"
    return None


def _placeholders(cfg: dict, receipt: str, row: dict | None, prov: dict) -> dict:
    pins = _g(cfg, "receipt.pins") or {}
    row = row or {}
    return {
        "receipt": receipt,
        "public_key": pins.get("public_key"),
        "key_id": pins.get("key_id"),
        "host": pins.get("host"),
        "broker_digest": pins.get("broker_digest"),
        "nonce": row.get("nonce") or prov.get("nonce"),
        "request_digest": row.get("request_digest") or prov.get("requestDigest"),
        "job_id": row.get("job_id") or prov.get("jobId"),
    }


def _load_receipt(path: str) -> dict:
    data = _read_json(path)
    inner = data.get("receipt")
    return inner if isinstance(inner, dict) else data


def verify_receipt(proj: str, cfg: dict, path: str, row: dict | None) -> tuple:
    argv = _g(cfg, "receipt.verify_cmd")
    if not isinstance(argv, list) or not argv:
        return False, None, "no verify_cmd"
    rec = _load_receipt(path)
    prov = ((rec.get("provenance") or {}).get("payload") or {}) if isinstance(rec, dict) else {}
    values = _placeholders(cfg, path, row, prov if isinstance(prov, dict) else {})
    out = []
    for token in argv:
        for key, val in values.items():
            if "{%s}" % key in token:
                if val in (None, ""):
                    return False, None, "missing %s" % key
                token = token.replace("{%s}" % key, str(val))
        out.append(token)
    try:
        r = subprocess.run(out, cwd=proj, capture_output=True, text=True, errors="replace", timeout=60, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except (OSError, subprocess.TimeoutExpired) as exc:
        return False, None, "verify_cmd could not run: %s" % exc
    if r.returncode != 0:
        return False, None, "verify_cmd exit %d" % r.returncode
    try:
        data = json.loads(r.stdout)
    except ValueError:
        return False, None, "verify_cmd output is not JSON"
    if not isinstance(data, dict) or data.get("ok") is not True or not isinstance(data.get("payload"), dict):
        return False, None, "verify_cmd did not confirm"
    return True, data["payload"], None


def payload_ok(p: dict) -> bool:
    try:
        return (p["result"]["status"] == "SUCCEEDED" and p["result"]["exitCode"] == 0
                and p["descendants"]["status"] == "tree-contained"
                and p["inputBoundary"]["status"] in ("intact", "unrequested"))
    except (KeyError, TypeError):
        return False


def payload_tree(p: dict):
    gate = p.get("gate")
    if isinstance(gate, dict) and gate.get("tree"):
        return str(gate["tree"])
    return None


def _candidates(proj: str, cfg: dict, tree: str, st) -> list:
    out, seen = [], set()
    if st is not None:
        for row in st.rows("SELECT * FROM runs WHERE tree = ? AND receipt_path IS NOT NULL ORDER BY id DESC",
                           (tree,)):
            path = row["receipt_path"]
            full = path if os.path.isabs(path) else os.path.join(proj, path)
            seen.add(os.path.normcase(os.path.abspath(full)))
            out.append({"path": full, "row": row})
    pattern = _g(cfg, "receipt.glob")
    if pattern:
        full = pattern if os.path.isabs(pattern) else os.path.join(proj, pattern)
        names = sorted(_glob.glob(full, recursive=True), reverse=True)[:40]
        for name in names:
            key = os.path.normcase(os.path.abspath(name))
            if key in seen or not os.path.isfile(name):
                continue
            try:
                with open(name, encoding="utf-8", errors="replace") as f:
                    if tree not in f.read():
                        continue
            except OSError:
                continue
            seen.add(key)
            out.append({"path": name, "row": None})
    return out


def _kind_filter(cfg: dict, rung: str):
    if rung == "R3":
        kind = run_kind(_g(cfg, "ladder.R3.cmd"))
        return (lambda k: k == kind) if kind else (lambda k: str(k).startswith("gate:"))
    return lambda k: True


def eval_receipts(proj: str, cfg: dict, rung: str, tree: str, st) -> tuple:
    accept = _kind_filter(cfg, rung)
    best_fail = best_unbound = best_unverified = None
    for cand in _candidates(proj, cfg, tree, st):
        row = cand["row"]
        if row is not None and not accept(row["kind"]):
            continue
        ok, payload, why = verify_receipt(proj, cfg, cand["path"], row)
        import lg
        try:
            rel = lg.norm_path(cand["path"], proj)
        except ValueError:
            rel = repo.slash(cand["path"])
        job = (row or {}).get("job_id") or ((_load_receipt(cand["path"]).get("provenance") or {}).get("payload")
                                            or {}).get("jobId")
        if not ok:
            best_unverified = best_unverified or (rel, job, why)
            continue
        bound_tree = payload_tree(payload)
        bound = (bound_tree == tree) if bound_tree is not None else (row is not None and row.get("tree") == tree)
        if not bound:
            best_unbound = best_unbound or (rel, job)
            continue
        if payload_ok(payload):
            return rung_obj("pass", None, "receipt", "broker", True, receipt_path=rel, job_id=job), {}
        best_fail = best_fail or (rel, job, (row or {}).get("id", 0))
    if best_fail:
        newer = st.rows("SELECT id FROM runs WHERE tree = ? AND status = 'submitted' AND id > ?",
                        (tree, best_fail[2])) if st is not None else []
        if not newer:
            return rung_obj("fail", "run-failed", "receipt", "broker", True, receipt_path=best_fail[0],
                            job_id=best_fail[1]), {}
    if best_unbound:
        return rung_obj("not-run", "unbound", "receipt", "broker", True, receipt_path=best_unbound[0],
                        job_id=best_unbound[1]), {}
    if best_unverified:
        return rung_obj("not-run", "receipt-unverified", "receipt", "self", False, receipt_path=best_unverified[0],
                        job_id=best_unverified[1]), {"why": best_unverified[2]}
    submitted = []
    if st is not None:
        submitted = [r for r in st.rows("SELECT kind FROM runs WHERE tree = ? AND status = 'submitted'", (tree,))
                     if accept(r["kind"])]
    if submitted:
        return rung_obj("pending", "no-receipt", "receipt"), {}
    return rung_obj("not-run", "no-receipt", "receipt"), {}


def eval_ci(proj: str, cfg: dict, tree: str) -> tuple:
    cmd = _g(cfg, "ladder.R3.ci_cmd")
    try:
        r = subprocess.run(cmd, shell=True, cwd=proj, capture_output=True, text=True, errors="replace",
                           timeout=_g(cfg, "verify.timeout_s", 900), creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except (OSError, subprocess.TimeoutExpired):
        return rung_obj("pending", "no-receipt", "ci"), {}
    if r.returncode != 0:
        return rung_obj("pending", "no-receipt", "ci"), {}
    data = None
    for line in reversed((r.stdout or "").strip().splitlines()):
        try:
            data = json.loads(line)
            break
        except ValueError:
            continue
    if not isinstance(data, dict) or data.get("ok") is not True or data.get("verified") is not True:
        return rung_obj("pending", "no-receipt", "ci"), {}
    if str(data.get("tree")) not in (tree, repo.head_tree(proj)):
        return rung_obj("not-run", "unbound", "ci", "ci", True, job_id=str(data.get("run") or "") or None), {}
    return rung_obj("pass", None, "ci", "ci", True, job_id=str(data.get("run") or "") or None), {}


def tree_identity(proj: str, cfg: dict) -> bool:
    head = repo.head_sha(proj)
    data, _, _ = read_verdict(proj, cfg, head, repo.head_tree(proj))
    if not data or data.get("commit") != head or not data.get("tree"):
        return False
    return str(data["tree"]) == repo.head_tree(proj)


def evaluate(proj: str, cfg: dict, *, tree: str, want: list, skip_reason: str, entries: list, diag: dict,
             st=None) -> tuple:
    rungs, details, stopped = {}, {}, False
    for i, name in enumerate(RUNGS):
        src = source_of(cfg, name)
        if name not in want:
            rungs[name] = rung_obj("not-run", skip_reason, src)
            continue
        if stopped:
            rungs[name] = rung_obj("not-run", "earlier-rung-failed", src)
            continue
        mine = [e for e in entries if e["rung"] == i]
        if name == "R0":
            res, det = eval_r0_verdict(proj, cfg) if src == "verdict" else run_entries(proj, cfg, mine, name, tree)
        elif name == "R1":
            res, det = eval_r1(proj, cfg, mine, diag, tree)
        elif src == "ci":
            res, det = eval_ci(proj, cfg, tree)
        elif src == "receipt":
            res, det = eval_receipts(proj, cfg, name, tree, st)
        else:
            res, det = run_entries(proj, cfg, mine, name, tree)
        rungs[name] = res
        details[name] = det
        if res["result"] == "fail":
            stopped = True
    return rungs, details
