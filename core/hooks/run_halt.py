import json
import os
import re
import subprocess
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store

PREFIX = "[legion rule] "
RESULT_LINE = re.compile(r"^rustright-result (\{.*\})\s*$", re.M)
PURPOSES = ("compile", "package", "install", "app-behaviour", "cache")


def _deny(event, proj, kind, missing, reason, run_id=None):
    store.append_event(proj, "run_halt_deny", {"kind": kind, "missing": missing, "run_id": run_id}, session=event.get("session"), harness=event.get("harness"))
    return {"decision": "deny", "reason": PREFIX + reason, "context": "", "code": "run_halt"}


def _verdict(proj, cfg, commit):
    r0 = (cfg.get("ladder") or {}).get("R0") or {}
    template = r0.get("verdict_file")
    if not template or not commit:
        return None
    for ident in (commit, commit[:7], commit[:12]):
        path = template.replace("{commit}", ident)
        full = path if os.path.isabs(path) else os.path.join(proj, path)
        try:
            with open(full, encoding="utf-8") as f:
                data = json.load(f)
        except (OSError, ValueError):
            continue
        if isinstance(data, dict):
            return data
    return None


def _infrastructure_twice(st, rk, kind):
    rows = st.rows("SELECT id, outcome FROM runs WHERE repo_key = ? AND kind = ? AND status IN ('succeeded','failed','refused') ORDER BY id DESC LIMIT 2", (rk, kind))
    if len(rows) == 2 and all(r["outcome"] == "infrastructure" for r in rows):
        return rows[0]["id"]
    return None


def _scan_status(verdict, scan_id):
    if not isinstance(verdict, dict):
        return None
    for row in verdict.get("scans") or []:
        if isinstance(row, dict) and row.get("id") == scan_id:
            return row.get("status")
    return None


def _accepted(st, rk, kind, run_id):
    row = st.one("SELECT id FROM run_records WHERE type = 'after_failure' AND status IN ('accepted','consumed') AND repo_key = ? AND kind = ? AND run_id >= ? LIMIT 1", (rk, kind, run_id))
    return row is not None


def _reset_covers(st, run_id):
    for row in st.rows("SELECT data_json FROM events WHERE kind = 'run_halt_reset'"):
        try:
            if int(json.loads(row["data_json"]).get("last_run_id") or 0) >= run_id:
                return True
        except (ValueError, TypeError, AttributeError):
            continue
    return False


def _static_scans_ok(st, proj, cfg, rk, kind, commit):
    rows = st.rows("SELECT static_check_id FROM run_records WHERE type = 'after_failure' AND class = 'static' AND status IN ('accepted','consumed') AND repo_key = ? AND kind = ?", (rk, kind))
    if not rows:
        return []
    verdict = _verdict(proj, cfg, commit)
    return [r["static_check_id"] for r in rows if _scan_status(verdict, r["static_check_id"]) != "pass"]


def _intent(st, rk, kind, commit):
    marks = ",".join("?" for _ in PURPOSES)
    return st.one(
        "SELECT * FROM run_records WHERE type = 'intent' AND status = 'open' AND repo_key = ? AND kind = ? AND commit_sha = ? AND purpose IN (%s) ORDER BY id LIMIT 1" % marks,
        (rk, kind, commit) + PURPOSES)


def _nonce(cmd):
    m = re.search(r"--nonce[ =]([^\s'\"]+)", cmd)
    return m.group(1) if m else None


def _record_submission(st, proj, event, cfg, kind, cmd, intent):
    head = lg._head_sha(proj)
    tree = lg.worktree_tree(proj)
    rk = store.repo_key(proj)
    now = int(time.time())
    key = checks.key_for(proj, cfg, kind)
    digest = store.sha256(cmd + "\0" + head)
    with st.transaction("run_halt") as tx:
        tx.execute(
            "INSERT INTO runs (repo_key, kind, job_id, dedupe_key, commit_sha, tree, status, exit_code, signal, refusal_code, receipt_path, nonce, request_digest, source, session, submitted_at, result_at) "
            "VALUES (?, ?, NULL, ?, ?, ?, 'submitted', NULL, NULL, NULL, NULL, ?, ?, 'submission', ?, ?, NULL)",
            (rk, kind, key, head, tree, _nonce(cmd), digest, event.get("session"), now))
        if intent is not None:
            tx.execute("UPDATE run_records SET status = 'consumed', resolved_at = ? WHERE id = ? AND status = 'open'", (now, intent["id"]))


def _pre(event, cfg):
    tool = event.get("tool") or {}
    if tool.get("kind") != "shell":
        return None
    cmd = (tool.get("command") or "").strip()
    if not cmd:
        return None
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    entries = checks.parse_shell(cmd)
    kind = checks.submission_kind(cmd, cfg, entries)
    if kind is None:
        idx = checks.expensive_index(cfg, entries)
        r0 = ((cfg.get("ladder") or {}).get("R0") or {}).get("cmd")
        if idx is None or (r0 and cmd == r0.strip()):
            return None
        if any(checks.CLASS_A.search(e["text"]) for e in entries):
            return None
        if checks.raw_owner(cfg) == "legion":
            return None
        st = store.try_repo(proj)
        if st is None or st.newer:
            return None
        try:
            _record_submission(st, proj, event, cfg, "local:%d" % idx, cmd, None)
        except Exception as exc:
            store.hook_error(event.get("harness"), "pre_tool", "run_halt", proj, "build", "%s: %s" % (type(exc).__name__, exc), "allowed")
        finally:
            st.close()
        return None
    st = store.try_repo(proj)
    if st is None:
        return {"decision": "deny", "reason": PREFIX + "The run record could not be opened, so this submission cannot be recorded. Try again.", "context": "", "code": "run_halt"}
    try:
        if st.newer:
            return None
        rk = store.repo_key(proj)
        head = lg._head_sha(proj)
        enforced = (cfg.get("run_halt") or {}).get("enforced_by") or "legion"
        if enforced == "check-app":
            store.append_event(proj, "run_halt_yield", {"kind": kind}, session=event.get("session"), harness=event.get("harness"))
            _record_submission(st, proj, event, cfg, kind, cmd, None)
            return None
        res = lg.broker_result(proj, kind)
        if res and res.get("result") == "fail" and res.get("outcome") == "infrastructure":
            twice = _infrastructure_twice(st, rk, kind)
            if twice and not _reset_covers(st, twice):
                task_id = checks.active_task_id(st)
                if task_id:
                    checks.move(st, "run_halt", task_id, "blocked", "two %s runs in a row failed on infrastructure" % checks.kind_label(kind), blocker="infrastructure: %s" % (res.get("reason") or "unknown"))
                return _deny(event, proj, kind, ["the owner"], "The last two %s runs failed on infrastructure (%s), not on the code. Do not change the code and do not ask again: report it to the owner. The task is blocked until the infrastructure is fixed." % (checks.kind_label(kind), res.get("reason") or "no reason given"), twice)
        elif res and res.get("result") == "fail" and res.get("outcome") in (None, "code-failure"):
            run_id = res.get("run_id") or 0
            if res.get("outcome") == "code-failure":
                _halt_if_unaccepted(st, st.one("SELECT * FROM runs WHERE id = ?", (run_id,)))
            if not _accepted(st, rk, kind, run_id) and not _reset_covers(st, run_id):
                label = checks.kind_label(kind)
                return _deny(event, proj, kind, ["the issue", "the root cause", "the static check or the no-static-check class", "the intent for the next request"],
                             "The last %s run failed (run %s) and no accepted after-failure record exists for it. Missing: the issue, the root cause, the static check (or the no-static-check class and its receipts), and an intent for the next request. Record them with lg-task after-failure; the next request of this kind is then allowed." % (label, run_id), run_id)
        failing = _static_scans_ok(st, proj, cfg, rk, kind, head)
        if failing:
            return _deny(event, proj, kind, failing, "An accepted after-failure record names the static check(s) %s; the current commit's check verdict must list each as pass before another %s request." % (", ".join(failing), checks.kind_label(kind)))
        intent = _intent(st, rk, kind, head)
        if intent is None:
            return _deny(event, proj, kind, ["intent"], "A %s request needs an intent record for this commit with a purpose (%s). Record it with lg-task intent; the request then consumes it." % (checks.kind_label(kind), ", ".join(PURPOSES)))
        _record_submission(st, proj, event, cfg, kind, cmd, intent)
    except Exception as exc:
        store.hook_error(event.get("harness"), "pre_tool", "run_halt", proj, "build", "%s: %s" % (type(exc).__name__, exc), "denied")
        return {"decision": "deny", "reason": PREFIX + "The run record failed, so this submission cannot be recorded. Try again.", "context": "", "code": "run_halt"}
    finally:
        st.close()
    return None


def _classify(obj):
    persisted = obj.get("receiptPersisted") is True
    out = {"signal": obj.get("signal"), "exit_code": obj.get("exit"), "refusal_code": None, "receipt_path": obj.get("receipt") if persisted else None}
    if "code" in obj:
        out.update(status="refused", refusal_code=obj["code"], exit_code=obj.get("exit", 125))
    elif obj.get("signal") is not None or obj.get("exit") != 0:
        out["status"] = "failed"
    else:
        out["status"] = "succeeded"
    return out


def _receipt_commit(path):
    if not path:
        return None
    try:
        with open(path, encoding="utf-8") as f:
            data = json.load(f)
    except (OSError, ValueError):
        return None
    if isinstance(data, dict):
        for key in ("commit", "commit_sha", "commitSha"):
            if isinstance(data.get(key), str):
                return data[key]
        inner = data.get("payload") or data.get("receipt")
        if isinstance(inner, dict):
            for key in ("commit", "commit_sha", "commitSha"):
                if isinstance(inner.get(key), str):
                    return inner[key]
    return None


def _apply(st, row_id, obj, cls, job_id):
    now = int(time.time())
    with st.transaction("run_halt") as tx:
        tx.execute(
            "UPDATE runs SET status = ?, exit_code = ?, signal = ?, refusal_code = ?, receipt_path = ?, job_id = COALESCE(job_id, ?), source = 'result-line', result_at = ? WHERE id = ? AND status = 'submitted'",
            (cls["status"], cls["exit_code"], cls["signal"], cls["refusal_code"], cls["receipt_path"], job_id, now, row_id))


def _halt_if_unaccepted(st, row):
    task_id = checks.active_task_id(st)
    if not task_id:
        return
    if _accepted(st, row["repo_key"], row["kind"], row["id"]) or _reset_covers(st, row["id"]):
        return
    checks.move(st, "run_halt", task_id, "halted", "a %s run failed and has no accepted after-failure record" % checks.kind_label(row["kind"]))


def _record_text(event, text, proj, post):
    if "rustright-result" not in (text or ""):
        return
    st = store.try_repo(proj)
    if st is None:
        return
    try:
        if st.newer:
            return
        rk = store.repo_key(proj)
        session = event.get("session")
        digest = None
        if post:
            cmd = ((event.get("tool") or {}).get("command") or "").strip()
            digest = store.sha256(cmd + "\0" + lg._head_sha(proj))
        for m in RESULT_LINE.finditer(text):
            try:
                obj = json.loads(m.group(1))
            except ValueError:
                obj = None
            if not isinstance(obj, dict):
                store.append_event(proj, "result_line_unparsed", {}, session=session, harness=event.get("harness"))
                continue
            rid = obj.get("requestId") if isinstance(obj.get("requestId"), str) else None
            cls = _classify(obj)
            row = st.one("SELECT * FROM runs WHERE job_id = ? AND repo_key = ?", (rid, rk)) if rid else None
            if row is not None:
                if row["status"] == "submitted":
                    _apply(st, row["id"], obj, cls, rid)
                    row = st.one("SELECT * FROM runs WHERE id = ?", (row["id"],))
                    if cls["status"] in ("failed", "refused"):
                        _halt_if_unaccepted(st, row)
                continue
            if row is None and rid and digest:
                row = st.one("SELECT * FROM runs WHERE repo_key = ? AND session IS ? AND request_digest = ? AND job_id IS NULL AND status = 'submitted' ORDER BY id DESC LIMIT 1", (rk, session, digest))
            if row is None:
                commit = _receipt_commit(obj.get("receipt"))
                if commit:
                    rows = st.rows("SELECT * FROM runs WHERE repo_key = ? AND job_id IS NULL AND status = 'submitted' AND commit_sha = ?", (rk, commit))
                    row = rows[0] if len(rows) == 1 else None
            if row is None:
                store.append_event(proj, "result_unmatched", {"requestId": rid, "status": cls["status"]}, session=session, harness=event.get("harness"))
                continue
            _apply(st, row["id"], obj, cls, rid)
            row = st.one("SELECT * FROM runs WHERE id = ?", (row["id"],))
            if cls["status"] in ("failed", "refused"):
                _halt_if_unaccepted(st, row)
    except Exception as exc:
        store.hook_error(event.get("harness"), event.get("event"), "run_halt", proj, "build", "%s: %s" % (type(exc).__name__, exc), "unverified")
    finally:
        st.close()


def _gate_reply(text):
    for line in reversed((text or "").strip().splitlines()):
        line = line.strip()
        if line.startswith("{"):
            try:
                obj = json.loads(line)
            except ValueError:
                continue
            if isinstance(obj, dict) and isinstance(obj.get("status"), str):
                return obj
    try:
        obj = json.loads((text or "").strip())
    except ValueError:
        return None
    return obj if isinstance(obj, dict) and isinstance(obj.get("status"), str) else None


def _record_gate_reply(event, proj, cmd, kind, text):
    reply = _gate_reply(text)
    st = store.existing_repo(proj)
    if st is None:
        return
    try:
        if st.newer:
            return
        rk = store.repo_key(proj)
        digest = store.sha256(cmd + "\0" + lg._head_sha(proj))
        row = st.one("SELECT * FROM runs WHERE repo_key = ? AND session IS ? AND request_digest = ? AND status = 'submitted' AND job_id IS NULL ORDER BY id DESC LIMIT 1",
                     (rk, event.get("session"), digest))
        if row is None:
            return
        if reply is None:
            store.append_event(proj, "gate_reply", {"kind": kind, "status": "no-json-reply"}, session=event.get("session"), harness=event.get("harness"))
            return
        now = int(time.time())
        status = reply.get("status")
        with st.transaction("run_halt") as tx:
            if status == "queued":
                jobs = [j for j in reply.get("jobs") or [] if isinstance(j, dict) and isinstance(j.get("job"), str)]
                if jobs:
                    tx.execute("UPDATE runs SET job_id = ? WHERE id = ?", (jobs[0]["job"], row["id"]))
                    for j in jobs[1:]:
                        tx.execute(
                            "INSERT INTO runs (repo_key, kind, job_id, dedupe_key, commit_sha, tree, status, nonce, request_digest, source, session, submitted_at) "
                            "VALUES (?, ?, ?, ?, ?, ?, 'submitted', ?, ?, 'submission', ?, ?)",
                            (rk, kind, j["job"], row["dedupe_key"], row["commit_sha"], row["tree"], row["nonce"], row["request_digest"], row["session"], now))
            elif status == "pass":
                tx.execute("UPDATE runs SET status = 'succeeded', outcome = 'pass', source = 'result-line', result_at = ? WHERE id = ?", (now, row["id"]))
            else:
                holder = None
                if status == "busy":
                    holder = next((b.get("job") for b in reply.get("busy") or [] if isinstance(b, dict) and b.get("job")), None)
                tx.execute("UPDATE runs SET status = 'unknown', reason = ?, source = 'result-line', result_at = ? WHERE id = ?", (status, now, row["id"]))
        if status not in ("queued", "pass"):
            store.append_event(proj, "gate_reply", {"kind": kind, "status": status, "busy": holder,
                                                    "exit_code": (event.get("tool") or {}).get("exit_code")}, session=event.get("session"), harness=event.get("harness"))
    except Exception as exc:
        store.hook_error(event.get("harness"), event.get("event"), "run_halt", proj, "build", "%s: %s" % (type(exc).__name__, exc), "unverified")
    finally:
        st.close()


def _finish_local(event, proj, cmd):
    code = (event.get("tool") or {}).get("exit_code")
    if code is None:
        return
    st = store.existing_repo(proj)
    if st is None:
        return
    try:
        if st.newer:
            return
        digest = store.sha256(cmd + "\0" + lg._head_sha(proj))
        row = st.one("SELECT id FROM runs WHERE repo_key = ? AND session IS ? AND request_digest = ? AND status = 'submitted' AND kind LIKE 'local:%' ORDER BY id DESC LIMIT 1",
                     (store.repo_key(proj), event.get("session"), digest))
        if row:
            with st.transaction("run_halt") as tx:
                tx.execute("UPDATE runs SET status = ?, exit_code = ?, result_at = ? WHERE id = ?", ("succeeded" if code == 0 else "failed", code, int(time.time()), row["id"]))
    except Exception:
        return
    finally:
        st.close()


def _post(event, cfg):
    tool = event.get("tool") or {}
    if tool.get("kind") != "shell":
        return None
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    text = tool.get("output") or ""
    obj = tool.get("output_obj")
    if isinstance(obj, dict):
        text += "\n" + (obj.get("stdout") or "") + "\n" + (obj.get("stderr") or "")
    _record_text(event, text, proj, True)
    cmd = (tool.get("command") or "").strip()
    if cmd and re.search(r"(^|[;&|]\s*)gate\s+run\b", cmd):
        kind = checks.submission_kind(cmd, cfg)
        if kind and kind.startswith("gate:"):
            _record_gate_reply(event, proj, cmd, kind, (obj.get("stdout") if isinstance(obj, dict) else None) or tool.get("output") or "")
    if cmd and checks.submission_kind(cmd, cfg) is None:
        _finish_local(event, proj, cmd)
    return None


def _prompt(event, cfg):
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    _record_text(event, event.get("prompt") or "", proj, False)
    return None


def handle(event, cfg):
    name = event.get("event")
    if name == "pre_tool":
        return _pre(event, cfg)
    if name == "post_tool":
        return _post(event, cfg)
    if name == "prompt":
        return _prompt(event, cfg)
    return None


def _receipt_payload(full):
    try:
        with open(full, encoding="utf-8") as f:
            data = json.load(f)
    except (OSError, ValueError):
        return {}
    if isinstance(data, dict) and isinstance(data.get("receipt"), dict):
        data = data["receipt"]
    prov = (data.get("provenance") or {}).get("payload") if isinstance(data, dict) else None
    return prov if isinstance(prov, dict) else {}


def _receipt_ok(proj, cfg, path, run):
    full = path if os.path.isabs(path) else os.path.join(proj, path)
    if not os.path.isfile(full):
        return False, "receipt %s does not exist" % path
    receipt = cfg.get("receipt") or {}
    command = receipt.get("verify_cmd")
    if not command:
        return False, "receipt.verify_cmd is not configured, so receipt %s cannot be verified" % path
    pins = receipt.get("pins") or {}
    own = _receipt_payload(full)
    run = run or {}
    values = {
        "receipt": full, "public_key": pins.get("public_key") or "", "key_id": pins.get("key_id") or "", "host": pins.get("host") or "",
        "broker_digest": pins.get("broker_digest") or "",
        "nonce": run.get("nonce") or own.get("nonce") or "",
        "request_digest": run.get("request_digest") or own.get("requestDigest") or "",
        "job_id": run.get("job_id") or own.get("jobId") or "",
    }
    argv = []
    for part in command:
        for key, val in values.items():
            if "{%s}" % key in part:
                if val in (None, ""):
                    return False, "receipt %s cannot be verified: %s is missing" % (path, key)
                part = part.replace("{%s}" % key, str(val))
        argv.append(part)
    try:
        r = subprocess.run(argv, cwd=proj, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=15, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    except (OSError, subprocess.SubprocessError) as exc:
        return False, "receipt verification could not start (%s)" % type(exc).__name__
    if r.returncode != 0:
        return False, "receipt %s did not verify" % path
    try:
        answer = json.loads(r.stdout.decode("utf-8", "replace"))
    except ValueError:
        return False, "receipt verification printed no answer for %s" % path
    if not isinstance(answer, dict) or answer.get("ok") is not True:
        return False, "receipt %s did not verify" % path
    return True, ""


def _commit_exists(proj, sha):
    return bool(lg._git("cat-file", "-t", sha + "^{commit}", cwd=proj).strip() == "commit")


def _fix_shown(proj, cfg, rec, run):
    fix = rec.get("fix_commit") or ""
    failed = rec.get("commit_sha") or ""
    if "@" in fix:
        repo, sha = fix.rsplit("@", 1)
        base = repo if os.path.isabs(repo) else os.path.join(os.path.dirname(proj), repo)
        if not lg._git("cat-file", "-t", sha + "^{commit}", cwd=base).strip() == "commit":
            return False, "the fix %s does not exist in %s" % (sha, repo)
        verdict = _repo_status(base, sha)
        if not verdict:
            return False, "the fix %s is not shown as passing the cheap check in %s" % (sha, repo)
        return True, ""
    if fix:
        if not _commit_exists(proj, fix):
            return False, "the fix commit %s does not exist" % fix
        failed_full = lg._git("rev-parse", "--verify", failed + "^{commit}", cwd=proj).strip()
        fix_full = lg._git("rev-parse", "--verify", fix + "^{commit}", cwd=proj).strip()
        if failed_full and failed_full == fix_full:
            return False, "the fix commit %s is the failed commit itself" % fix
        r = subprocess.run(["git", "merge-base", "--is-ancestor", failed, fix], cwd=proj, stdout=subprocess.PIPE, stderr=subprocess.PIPE, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        if r.returncode == 0:
            return True, ""
        return False, "the fix commit %s does not descend from the failed commit" % fix
    return False, "no fix is named"


def _repo_status(repo, sha):
    exe = os.path.join(lg._PLUGIN_ROOT, "..", "bin", "lg-verify")
    try:
        env = dict(os.environ, LEGION_PROJECT_DIR=repo)
        r = subprocess.run([sys.executable, exe, "--status", "--json"], cwd=repo, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=15, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        data = json.loads(r.stdout.decode("utf-8", "replace"))
    except (OSError, ValueError, subprocess.SubprocessError):
        return False
    rungs = (data or {}).get("rungs") or {}
    r0 = rungs.get("R0") or rungs.get("0") or {}
    return (r0.get("result") == "pass") and (data.get("revision") in (None, sha) or str(data.get("revision", "")).startswith(sha[:7]))


def verify_after_failure(proj, cfg, record_id):
    st = store.try_repo(proj)
    if st is None:
        return False, "the state store could not be opened"
    try:
        rec = st.one("SELECT * FROM run_records WHERE id = ? AND type = 'after_failure'", (record_id,))
        if rec is None:
            return False, "the record does not exist"
        run = st.one("SELECT * FROM runs WHERE id = ?", (rec["run_id"],))
        ok, why = False, ""
        if rec["class"] == "static":
            verdict = _verdict(proj, cfg, rec["commit_sha"])
            if verdict is None:
                why = "the check verdict for commit %s could not be read" % (rec["commit_sha"] or "")[:7]
            elif verdict.get("commit") not in (rec["commit_sha"], (rec["commit_sha"] or "")[:7]) and not str(verdict.get("commit") or "").startswith((rec["commit_sha"] or "?")[:7]):
                why = "the verdict is for another commit"
            elif _scan_status(verdict, rec["static_check_id"]) != "fail":
                why = "the verdict has no failing scan %s" % rec["static_check_id"]
            else:
                ok = True
        else:
            try:
                receipts = json.loads(rec["receipts_json"] or "[]")
            except ValueError:
                receipts = []
            if not receipts:
                why = "no receipts are cited"
            else:
                ok = True
                for path in receipts:
                    good, msg = _receipt_ok(proj, cfg, path, run)
                    if not good:
                        ok, why = False, msg
                        break
            if ok:
                shown, msg = _fix_shown(proj, cfg, rec, run)
                if not shown:
                    budget = cfg.get("budget") or {}
                    if budget.get("dedupe_inputs") and run and checks.key_for(proj, cfg, run["kind"]) != run["dedupe_key"]:
                        shown, msg = True, ""
                if not shown:
                    ok, why = False, msg
        now = int(time.time())
        with st.transaction("run_halt") as tx:
            if ok:
                tx.execute("UPDATE run_records SET status = 'accepted', resolved_at = ? WHERE id = ?", (now, record_id))
                if rec["class"] == "static":
                    tx.execute(
                        "INSERT INTO run_records (type, repo_key, kind, task_id, run_id, commit_sha, static_check_id, status, session, created_at, resolved_at) VALUES ('plan_failure', ?, ?, ?, ?, ?, ?, 'accepted', ?, ?, ?)",
                        (rec["repo_key"], rec["kind"], rec["task_id"], rec["run_id"], rec["commit_sha"], rec["static_check_id"], rec["session"], now, now))
            else:
                tx.execute("UPDATE run_records SET status = 'rejected', reject_reason = ?, resolved_at = ? WHERE id = ?", (why[:500], now, record_id))
        store.append_event(proj, "after_failure_accepted" if ok else "after_failure_rejected", {"record": record_id, "reason": why}, harness="lg-task")
        return ok, why
    except Exception as exc:
        return False, "%s: %s" % (type(exc).__name__, exc)
    finally:
        st.close()
