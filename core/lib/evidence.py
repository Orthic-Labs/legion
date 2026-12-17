from __future__ import annotations

import json
import os
import re
import subprocess
import sys
import time

_HERE = os.path.dirname(os.path.abspath(__file__))
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

import ladder
import lifecycle
import repo
import seam

RUNGS = ladder.RUNGS
ISSUE_RE = re.compile(r"^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+$")
FIX_RE = re.compile(r"^(?:[^@\s]+@)?[0-9a-f]{7,40}$")
PURPOSES = ("compile", "package", "install", "app-behaviour", "cache")
NO_STATIC = ("JOB_GAP", "STOP", "CACHE_MISS")
REC_FIELDS = (
    "id", "task_id", "revision", "tree", "criteria_digest", "policy_digest", "env_digest", "rungs", "ts",
    "freshness_s", "issuer", "issuer_verified", "artifact_hash", "highest_rung", "status", "invalidated_at",
)
RUNG_FIELDS = ("result", "reason", "source", "issuer", "issuer_verified", "receipt_path", "job_id", "started_at",
               "ended_at")
RESULTS = ("pass", "fail", "blocked", "not-run", "pending")
ISSUERS = ("legion", "gate", "broker", "ci", "self")
SOURCES = ("command", "verdict", "receipt", "ci", "seam")

canonical = lifecycle.canonical
sha256 = lifecycle.sha256
criteria_digest = lifecycle.criteria_digest


def _lg():
    import lg
    return lg


def _g(cfg, dotted, default=None):
    return ladder._g(cfg, dotted, default)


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
    return sha256(canonical(obj))


def _read(proj: str, rel: str):
    try:
        with open(os.path.join(proj, rel), encoding="utf-8", errors="replace") as f:
            return f.read()
    except OSError:
        return None


def env_digest(proj: str, cfg: dict) -> str:
    parts = []
    for rel in ("rust-toolchain.toml", ".nvmrc"):
        text = _read(proj, rel)
        parts.append("%s\0%s" % (rel, text if text is not None else "-"))
    pkg = _read(proj, "package.json")
    fields = "-"
    if pkg is not None:
        try:
            data = json.loads(pkg)
            fields = canonical({"packageManager": data.get("packageManager"), "engines": data.get("engines")})
        except (ValueError, AttributeError):
            fields = "-"
    parts.append("package.json\0%s" % fields)
    py = _read(proj, "pyproject.toml")
    req = "-"
    if py is not None:
        m = re.search(r"^\s*requires-python\s*=\s*(.+?)\s*$", py, re.M)
        req = m.group(1) if m else "-"
    parts.append("pyproject.toml\0%s" % req)
    for name in sorted(_g(cfg, "budget.dedupe_env") or []):
        parts.append("env:%s\0%s" % (name, os.environ.get(name, "-")))
    return sha256("\n".join(parts))


def current_values(proj: str, cfg: dict, task: dict | None, tree: str | None = None) -> dict:
    lg = _lg()
    return {
        "revision": repo.head_sha(proj),
        "tree": tree if tree is not None else lg.worktree_tree(proj),
        "criteria_digest": criteria_digest((task or {}).get("criteria", [])),
        "policy_digest": policy_digest(cfg),
        "env_digest": env_digest(proj, cfg),
    }


def freshness(cfg: dict) -> int:
    v = _g(cfg, "ladder.freshness_s", 86400)
    return v if isinstance(v, int) and not isinstance(v, bool) and v > 0 else 86400


def invalid_reasons(rec: dict, cur: dict, at: int | None = None) -> list:
    at = at if at is not None else int(time.time())
    out = []
    if rec.get("invalidated_at") is not None:
        out.append("invalidated")
    if at > rec["ts"] + rec["freshness_s"]:
        out.append("expired")
    for key in ("revision", "tree", "criteria_digest", "policy_digest", "env_digest"):
        if rec.get(key) != cur.get(key):
            out.append(key)
    return out


def satisfies(rec: dict, required: list, verified: bool) -> bool:
    for name in required:
        r = rec["rungs"][name]
        if r["result"] != "pass":
            return False
        if verified and not r["issuer_verified"]:
            return False
    return True


def validate(rec: dict) -> list:
    errs = []
    for key in REC_FIELDS:
        if key not in rec:
            errs.append("missing %s" % key)
    for key in rec:
        if key not in REC_FIELDS:
            errs.append("unknown field %s" % key)
    if errs:
        return errs
    rungs = rec["rungs"]
    if not isinstance(rungs, dict) or tuple(sorted(rungs)) != RUNGS:
        return ["rungs keys"]
    for name in RUNGS:
        r = rungs[name]
        for key in RUNG_FIELDS:
            if key not in r:
                errs.append("%s.%s missing" % (name, key))
        if r.get("result") not in RESULTS:
            errs.append("%s.result" % name)
        if r.get("source") not in SOURCES or r.get("issuer") not in ISSUERS:
            errs.append("%s source or issuer" % name)
        if r.get("result") == "pass" and (r.get("issuer") == "self" or r.get("issuer_verified") is not True):
            errs.append("%s passes without a verified issuer" % name)
        if r.get("result") == "pending" and r.get("reason") != "no-receipt":
            errs.append("%s pending without no-receipt" % name)
    if rec["issuer"] not in ISSUERS:
        errs.append("issuer")
    top = ladder.highest_rung(rungs)
    if rec["highest_rung"] != top:
        errs.append("highest_rung %r but the highest pass is %d" % (rec["highest_rung"], top))
    if top >= 0:
        top_r = rungs[RUNGS[top]]
        if rec["issuer"] != top_r["issuer"] or rec["issuer_verified"] != top_r["issuer_verified"]:
            errs.append("record issuer is not the issuer of the highest proven rung")
    if not re.match(r"^(verified@R[0-3]|unverified)(, (R[0-3] ?)+ not run)?$", rec["status"] or ""):
        errs.append("status text %r" % rec["status"])
    return errs


def _row_record(st, row: dict) -> dict:
    rungs = {}
    for r in st.rows("SELECT * FROM rungs WHERE evidence_id = ? ORDER BY rung", (row["id"],)):
        rungs["R%d" % r["rung"]] = {
            "result": r["result"], "reason": r["reason"], "source": r["source"], "issuer": r["issuer"],
            "issuer_verified": bool(r["issuer_verified"]), "receipt_path": r["receipt_path"],
            "job_id": r["job_id"], "started_at": r["started_at"], "ended_at": r["ended_at"],
        }
    return {
        "id": row["id"], "task_id": row["task_id"], "revision": row["revision"], "tree": row["tree"],
        "criteria_digest": row["criteria_digest"], "policy_digest": row["policy_digest"],
        "env_digest": row["env_digest"], "rungs": rungs, "ts": row["ts"], "freshness_s": row["freshness_s"],
        "issuer": row["issuer"], "issuer_verified": bool(row["issuer_verified"]),
        "artifact_hash": row["artifact_hash"], "highest_rung": row["highest_rung"], "status": row["status"],
        "invalidated_at": row["invalidated_at"],
    }


def latest(st, task_id: str | None = None, tree: str | None = None):
    if task_id is not None:
        row = st.row("SELECT * FROM evidence WHERE task_id = ? ORDER BY id DESC LIMIT 1", (task_id,))
    elif tree is not None:
        row = st.row("SELECT * FROM evidence WHERE tree = ? ORDER BY id DESC LIMIT 1", (tree,))
    else:
        row = st.row("SELECT * FROM evidence ORDER BY id DESC LIMIT 1")
    return _row_record(st, row) if row else None


def record_evidence(st, rec: dict) -> int:
    with st.tx():
        st.update("evidence", {"invalidated_at": int(time.time())},
                  "task_id = ? AND invalidated_at IS NULL AND (tree <> ? OR revision <> ? OR criteria_digest <> ? "
                  "OR policy_digest <> ? OR env_digest <> ?)",
                  (rec["task_id"], rec["tree"], rec["revision"], rec["criteria_digest"], rec["policy_digest"],
                   rec["env_digest"]))
        eid = st.insert("evidence", {
            "task_id": rec["task_id"], "revision": rec["revision"], "tree": rec["tree"],
            "criteria_digest": rec["criteria_digest"], "policy_digest": rec["policy_digest"],
            "env_digest": rec["env_digest"], "highest_rung": rec["highest_rung"], "status": rec["status"],
            "issuer": rec["issuer"], "issuer_verified": 1 if rec["issuer_verified"] else 0,
            "artifact_hash": rec["artifact_hash"], "ts": rec["ts"], "freshness_s": rec["freshness_s"],
            "invalidated_at": None,
        })
        for i, name in enumerate(RUNGS):
            r = rec["rungs"][name]
            st.insert("rungs", {
                "evidence_id": eid, "rung": i, "result": r["result"], "reason": r["reason"], "source": r["source"],
                "issuer": r["issuer"], "issuer_verified": 1 if r["issuer_verified"] else 0,
                "receipt_path": r["receipt_path"], "job_id": r["job_id"], "started_at": r["started_at"],
                "ended_at": r["ended_at"],
            })
    return eid


def oracle_validated(st, tree: str) -> bool:
    for row in st.rows("SELECT data_json FROM events WHERE kind = 'oracle_validation' ORDER BY id DESC LIMIT 50"):
        try:
            data = json.loads(row["data_json"])
        except ValueError:
            continue
        if isinstance(data, dict) and data.get("tree") == tree and data.get("verdict") == "pass":
            return True
    return False


def plan(proj: str, cfg: dict, st, task: dict | None, context: str, tree: str, only: list | None = None) -> dict:
    legacy = not ladder.ladder_configured(proj)
    criteria = (task or {}).get("criteria", [])
    entries = ladder.local_commands(cfg, proj, criteria)
    if legacy:
        entries = [e for e in entries if e["rung"] == 0 and not e.get("criterion")]
    facts = ladder.diff_facts(proj, cfg, tree)
    depth = ladder.depth_of(proj, cfg, facts, (task or {}).get("depth", 0))
    need_diag = depth >= 1 or bool(only and "R1" in only)
    diag = seam.diagnostics(facts["paths"], tree, proj=proj) if need_diag else None
    app = ladder.applicability(cfg, proj, entries, diag)
    required = ladder.required_rungs(depth, cfg, context, app, legacy)
    return {"legacy": legacy, "entries": entries, "facts": facts, "depth": depth, "diag": diag, "app": app,
            "required": required, "verified_issuer": ladder.need_verified(depth, context, cfg)}


def evaluate_task(proj: str, cfg: dict, st, task: dict | None, *, context: str = "completion",
                  only: list | None = None) -> dict:
    lg = _lg()
    tree = lg.worktree_tree(proj)
    p = plan(proj, cfg, st, task, "completion", tree, only)
    if context == "completion":
        ctx_required = list(p["required"])
    else:
        ctx_required = ladder.required_rungs(p["depth"], cfg, context, p["app"], p["legacy"])
    want = [n for n in RUNGS if (n in only if only else (n in p["required"] or n in ctx_required))]
    if only:
        skip = "not-evaluated"
    elif p["legacy"]:
        skip = "unavailable"
    else:
        skip = "not-required"
    rungs, details = ladder.evaluate(proj, cfg, tree=tree, want=want, skip_reason=skip, entries=p["entries"],
                                     diag=p["diag"], st=st)
    required = [n for n in p["required"] if not only or n in only]
    shown = [n for n in RUNGS if n in required or n in ctx_required]
    top = ladder.highest_rung(rungs)
    issuer, verified = ladder.record_issuer(rungs)
    cur = current_values(proj, cfg, task, tree)
    rec = {
        "id": None, "task_id": (task or {}).get("id"), "revision": cur["revision"], "tree": tree,
        "criteria_digest": cur["criteria_digest"], "policy_digest": cur["policy_digest"],
        "env_digest": cur["env_digest"], "rungs": rungs, "ts": int(time.time()), "freshness_s": freshness(cfg),
        "issuer": issuer, "issuer_verified": verified, "artifact_hash": None, "highest_rung": top,
        "status": ladder.status_text(top, ladder.missing_rungs(shown, rungs)), "invalidated_at": None,
    }
    target, why = ladder.outcome(required, rungs)
    oracle_missing = False
    if target == "verified" and not only and p["depth"] >= 3 and st is not None and not oracle_validated(st, tree):
        target, why, oracle_missing = "active", "oracle-validation-missing", True
    ctx_verified = ladder.need_verified(p["depth"], context, cfg)
    ctx_ok = satisfies(rec, ctx_required, ctx_verified)
    ctx_failed = any(rungs[n]["result"] == "fail" for n in ctx_required)
    return {"record": rec, "required": required, "context_required": ctx_required, "context_ok": ctx_ok,
            "context_failed": ctx_failed, "depth": p["depth"], "context": context, "target": target, "why": why,
            "details": details, "legacy": p["legacy"], "facts": p["facts"], "app": p["app"],
            "entries": p["entries"], "oracle_missing": oracle_missing, "partial": bool(only)}


def apply_outcome(st, task: dict, target: str, why: str, evidence_id: int | None) -> tuple:
    tid = task["id"]
    cur = lifecycle.state_of(st, tid)
    note = None
    with st.tx():
        if cur in ("blocked", "halted", "complete", "failed"):
            return cur, "state %s is left by its own transition" % cur
        if cur == "pending-acceptance" and target == "verified":
            fresh = lifecycle.get_task(st, tid)
            if not lifecycle.manual_open(fresh):
                lifecycle.transition(tid, "complete", "manual criteria confirmed", store=st, evidence_id=evidence_id)
                return "complete", None
            return cur, None
        if cur != target:
            hops = lifecycle.route(cur, target)
            if hops is None:
                return cur, "no route from %s to %s" % (cur, target)
            for hop in hops:
                lifecycle.transition(tid, hop, why, store=st, evidence_id=evidence_id)
            cur = target
        if cur == "verified":
            fresh = lifecycle.get_task(st, tid)
            nxt = "pending-acceptance" if lifecycle.manual_open(fresh) else "complete"
            lifecycle.transition(tid, nxt, "manual criteria open" if nxt == "pending-acceptance" else
                                 "verified, no manual criteria", store=st, evidence_id=evidence_id)
            cur = nxt
    return cur, note


def status(proj: str, cfg: dict, st, *, context: str = "completion") -> dict:
    lg = _lg()
    tree = lg.worktree_tree(proj)
    task = lifecycle.active_task(st)
    rec = latest(st, task["id"]) if task else None
    other = latest(st, tree=tree) if tree else None
    p = plan(proj, cfg, st, task, context, tree)
    out = {"task": task["id"] if task else None, "lifecycle": lifecycle.state_of(st, task["id"]) if task else None,
           "depth": p["depth"], "required": p["required"], "context": context, "legacy": p["legacy"]}
    chosen, reasons = None, []
    for cand in (rec, other):
        if cand is None:
            continue
        owner = lifecycle.get_task(st, cand["task_id"])
        cur = current_values(proj, cfg, owner, tree)
        why = invalid_reasons(cand, cur)
        if chosen is None:
            chosen, reasons = cand, why
        if not why and satisfies(cand, p["required"], p["verified_issuer"]):
            chosen, reasons = cand, why
            break
    ok = chosen is not None and not reasons and satisfies(chosen, p["required"], p["verified_issuer"])
    failed = chosen is not None and not reasons and any(
        chosen["rungs"][n]["result"] == "fail" for n in p["required"])
    if ok and context == "push" and _g(cfg, "push.qualification", "local") == "ci" and \
            (p["depth"] >= 2 or _g(cfg, "push.policy", "by_depth") == "r3"):
        if not ladder.tree_identity(proj, cfg):
            ok, reasons = False, reasons + ["tree-identity"]
    if ok and context == "completion" and p["depth"] >= 3 and not oracle_validated(st, tree):
        ok, reasons = False, reasons + ["oracle-validation-missing"]
    out.update({"evidence": chosen, "invalid": reasons, "satisfied": ok, "failed": failed,
                "revision": chosen["revision"] if chosen and not reasons else None,
                "rungs": chosen["rungs"] if chosen and not reasons else None,
                "status": chosen["status"] if chosen and not reasons else
                ladder.status_text(-1, p["required"])})
    if not p["required"]:
        out["exit"] = 3 if context in ("completion",) and not p["app"].get("R0") and not any(p["app"].values()) else 0
    else:
        out["exit"] = 0 if ok else (1 if failed else 4)
    if task:
        try:
            lifecycle.require_supervision(st, task["id"])
        except lifecycle.Refused as exc:
            out.update(satisfied=False, exit=4, status=str(exc), invalid=reasons + ["supervision"],
                       revision=None, rungs=None)
    return out


def relevant_edit(proj: str, cfg: dict, paths: list, tree: str | None = None) -> bool:
    ignore = repo.ignore_list(cfg)
    tree = tree if tree is not None else _lg().worktree_tree(proj)
    for path in paths:
        p = repo.slash(path)
        if p.startswith(repo.STATE_DIR + "/") or repo.ignored(p, ignore):
            continue
        aff = seam.affected([p], tree, proj=proj)
        if aff["status"] == "ok":
            if p in aff["inputs"]:
                return True
        else:
            return True
    return False


REOPEN_FROM = ("implemented", "verifying", "awaiting-run", "verified", "pending-acceptance", "blocked", "failed")


def invalidate_on_edit(proj: str, cfg: dict, paths: list, *, writer: str = "post_tool", st=None):
    own = st is None
    st = st or lifecycle.open_store(proj, writer)
    try:
        task = lifecycle.active_task(st)
        if not task:
            return None
        cur = lifecycle.state_of(st, task["id"])
        if cur not in REOPEN_FROM:
            return None
        if not relevant_edit(proj, cfg, paths):
            return None
        lifecycle.transition(task["id"], "active", "relevant edit", store=st)
        return cur
    finally:
        if own:
            st.close()


def new_intent(st, *, repo_key: str, kind: str, commit: str, purpose: str, predictions: dict | None,
               task_id: str | None, session: str | None) -> int:
    return st.insert("run_records", {
        "type": "intent", "repo_key": repo_key, "kind": kind, "task_id": task_id, "commit_sha": commit,
        "purpose": purpose, "predictions_json": canonical(predictions) if predictions else None,
        "status": "open", "session": session, "created_at": int(time.time()),
    })


def check_after_failure_args(*, issue: str, cause: str, static: str | None, no_static: str | None,
                             receipts: list, fix: str | None) -> list:
    errs = []
    if not ISSUE_RE.match(issue or ""):
        errs.append("issue must look like #123 or owner/repo#123")
    if not 1 <= len(cause or "") <= 2000:
        errs.append("cause must be 1 to 2000 characters")
    if bool(static) == bool(no_static):
        errs.append("give exactly one of --static <scan id> or --no-static <class>")
    if no_static:
        if no_static not in NO_STATIC:
            errs.append("--no-static is one of JOB_GAP, STOP, CACHE_MISS")
        if not receipts:
            errs.append("--no-static needs at least one --receipt")
        if not fix or not FIX_RE.match(fix):
            errs.append("--fix is a commit sha or <repo>@<sha>")
    return errs


SLUG_RE = re.compile(r"^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+){1,2}$")
SHA_RE = re.compile(r"^[0-9a-fA-F]{7,64}$")


def target_ok(repo: str, sha: str) -> bool:
    return bool(SLUG_RE.match(repo or "") and SHA_RE.match(sha or ""))


def check_cancel_args(*, issue: str, cause: str) -> list:
    errs = []
    if not ISSUE_RE.match(issue or ""):
        errs.append("issue must look like #123 or owner/repo#123")
    if not 1 <= len(cause or "") <= 2000:
        errs.append("cause must be 1 to 2000 characters")
    return errs


def cancel_run(st, run: dict, issue: str, cause: str) -> str:
    """Close a run that was submitted and then cancelled. Returns why it was not closed, or an empty string."""
    status = run.get("status")
    if status == "cancelled":
        return ""
    if status != "submitted":
        return "run %s is %s, not a submitted run; a failed run needs --static or --no-static" % (run.get("id"), status)
    st.update("runs", {"status": "cancelled", "outcome": "cancelled", "result_at": int(time.time()),
                       "reason": ("%s: %s" % (issue, cause)).strip()}, "id = ? AND status = 'submitted'", (run["id"],))
    return ""


def new_after_failure(st, *, run: dict, issue: str, cause: str, static: str | None, no_static: str | None,
                      receipts: list, fix: str | None, task_id: str | None, session: str | None) -> int:
    return st.insert("run_records", {
        "type": "after_failure", "repo_key": run["repo_key"], "kind": run["kind"], "task_id": task_id,
        "run_id": run["id"], "commit_sha": run["commit_sha"], "issue": issue, "root_cause": cause,
        "class": "static" if static else "no-static-check", "static_check_id": static,
        "no_static_class": no_static, "receipts_json": canonical(receipts) if no_static else None,
        "fix_commit": fix if no_static else None, "status": "open", "session": session,
        "created_at": int(time.time()),
    })


def _git_ok(proj: str, *args: str) -> bool:
    try:
        return subprocess.run(["git", *args], cwd=proj, capture_output=True, timeout=15, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0)).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def resolve_repo(proj: str, name: str):
    if os.path.isabs(name) and os.path.isdir(name):
        return name
    top = repo.git(proj, "rev-parse", "--show-toplevel").strip() or proj
    cand = os.path.join(os.path.dirname(top), name)
    return cand if os.path.isdir(cand) else None


def external_fix_ok(proj: str, spec: str) -> tuple:
    name, _, sha = spec.rpartition("@")
    if not name or not sha:
        return False, "fix is not <repo>@<sha>"
    other = resolve_repo(proj, name)
    if other is None:
        return False, "repository %s was not found" % name
    if not _git_ok(other, "cat-file", "-e", sha + "^{commit}"):
        return False, "commit %s does not exist in %s" % (sha, name)
    full = repo.git(other, "rev-parse", sha + "^{commit}").strip()
    script = os.path.join(os.path.dirname(os.path.dirname(_HERE)), "bin", "lg-verify")
    env = dict(os.environ, LEGION_PROJECT_DIR=other)
    try:
        r = subprocess.run([sys.executable, script, "--status", "--json"], cwd=other, env=env, capture_output=True,
                           text=True, timeout=60, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        data = json.loads(r.stdout)
    except (OSError, subprocess.TimeoutExpired, ValueError):
        return False, "the status of %s could not be read" % name
    rec = data.get("evidence") if isinstance(data, dict) else None
    if not rec or rec.get("revision") != full or data.get("invalid"):
        return False, "%s has no valid evidence for %s" % (name, sha)
    if rec["rungs"]["R0"]["result"] != "pass":
        return False, "R0 of %s is not pass for %s" % (name, sha)
    return True, None


def accept_after_failure(proj: str, cfg: dict, record_id: int) -> tuple:
    with lifecycle.open_store(proj, "run_halt") as st:
        rec = st.row("SELECT * FROM run_records WHERE id = ? AND type = 'after_failure'", (record_id,))
        if rec is None:
            return False, "record %d does not exist" % record_id
        ok, why = _check_record(proj, cfg, st, rec)
        now = int(time.time())
        with st.tx():
            st.update("run_records", {"status": "accepted" if ok else "rejected",
                                      "reject_reason": None if ok else why, "resolved_at": now},
                      "id = ?", (record_id,))
            if ok and rec["class"] == "static":
                st.insert("run_records", {
                    "type": "plan_failure", "repo_key": rec["repo_key"], "kind": rec["kind"],
                    "task_id": rec["task_id"], "run_id": rec["run_id"], "commit_sha": rec["commit_sha"],
                    "static_check_id": rec["static_check_id"], "status": "accepted", "created_at": now,
                    "resolved_at": now,
                })
            if ok:
                for task in lifecycle.list_tasks(st):
                    if not task["active"] or lifecycle.state_of(st, task["id"]) != "halted":
                        continue
                    if lifecycle.history(st, task["id"])[-1]["writer"] == "run_halt":
                        lifecycle.transition(task["id"], "active", "after-failure record accepted", store=st)
        return ok, why


def _check_record(proj: str, cfg: dict, st, rec: dict) -> tuple:
    run = st.row("SELECT * FROM runs WHERE id = ?", (rec["run_id"],))
    if run is None or run["status"] not in ("failed", "refused"):
        return False, "run %s is not a failed run" % rec["run_id"]
    failed = rec["commit_sha"]
    if rec["class"] == "static":
        data, why, _ = ladder.read_verdict(proj, cfg, failed, repo.git(proj, "rev-parse", failed + "^{tree}").strip())
        if data is None or data.get("commit") != failed:
            return False, "no Class A verdict for the failed commit %s" % failed[:7]
        scans = [s for s in data.get("scans", []) if s.get("id") == rec["static_check_id"]]
        if not scans or scans[0].get("status") != "fail":
            return False, "the verdict for %s does not list %s as fail" % (failed[:7], rec["static_check_id"])
        return True, None
    receipts = json.loads(rec["receipts_json"] or "[]")
    for path in receipts:
        full = path if os.path.isabs(path) else os.path.join(proj, path)
        if not os.path.isfile(full):
            return False, "receipt %s does not exist" % path
        row = st.row("SELECT * FROM runs WHERE receipt_path IN (?, ?) ORDER BY id DESC LIMIT 1", (path, full))
        ok, _, why = ladder.verify_receipt(proj, cfg, full, row)
        if not ok:
            return False, "receipt %s does not verify: %s" % (path, why)
    fix = rec["fix_commit"]
    if "@" in fix:
        return external_fix_ok(proj, fix)
    if fix == failed or not _git_ok(proj, "cat-file", "-e", fix + "^{commit}"):
        return False, "fix commit %s does not exist" % fix
    if not _git_ok(proj, "merge-base", "--is-ancestor", failed, fix):
        return False, "fix commit %s does not descend from the failed commit" % fix
    return True, None
