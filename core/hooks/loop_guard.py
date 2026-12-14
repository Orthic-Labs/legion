import hashlib
import json
import os
import re
import shlex
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import harness
import lg
import store

READ_ONLY = re.compile(r"^\s*(cat|bat|less|head|tail|sed\s+-n|awk|grep|rg|ag|ls|tree|find|fd|wc|stat|file|jq|yq|git\s+(show|diff|log|blame|status|grep)|lg-(ctx|hunks|risk|files|stats|hotspots))\b")
READ_TOOLS = frozenset(["read", "grep", "glob", "ls", "read_file", "list_dir", "list_directory", "search", "find_by_name", "grep_search", "view_file", "notebookread", "todowrite", "todoread", "task", "agent"])
ERRLINE = re.compile(
    r"((^|[:\]]\s*|^E\s+)(error|fatal|panic|traceback|exception|failed|failure)\b"
    r"|\b\w+(Error|Exception):"
    r"|^(FAIL|FAILED|ERROR)\b"
    r"|exit (code|status) [1-9]"
    r"|command not found|no such file or directory|permission denied|undefined reference|assertion failed|timed out)", re.I)
REFUSAL = re.compile(r"(^|\n)\s*(\w+:\w+ hook error:|\[legion rule\])", re.I)
LEAD = re.compile(r"^\s*(?:(?:[A-Za-z_]\w*=\S*|cd\s+\S+)\s*(?:;|&&)\s*)+")
WINDOW_KEEP = 24
SAME_BATCH = "~same-batch"


GO_FAIL = re.compile(r"^\s*--- FAIL:\s+(\S+)")
GO_ASSERT = re.compile(r"^\s*([\w./\\-]+_test\.go):\d+(?::\d+)?:\s*(.*)$")
GO_TIME = re.compile(r"\s*\(\d+(?:\.\d+)?s\)\s*$")
GO_SUMMARY = re.compile(r"^\s*(FAIL|FAILED|ok)\b", re.I)
FAM_MARK = "~f"
RESOLVED = "~resolved"


def _norm(ln):
    s = ln.strip().lower()
    s = re.sub(r"0x[0-9a-f]+", "#", s)
    s = re.sub(r"(/tmp|/var/folders|/private/var)[^\s:'\"]*", "<tmp>", s)
    s = re.sub(r"\b[0-9a-f]{7,40}\b", "#", s)
    s = re.sub(r"\d+(\.\d+)?", "#", s)
    return re.sub(r"\s+", " ", s)


def _go_evidence(lines):
    """Go test evidence: failing test names (digits kept, timing dropped) and the assertion text of *_test.go:NN lines (line number dropped)."""
    out = []
    for ln in lines:
        m = GO_FAIL.match(ln)
        if m:
            out.append("go-fail " + m.group(1))
            continue
        m = GO_ASSERT.match(ln)
        if m:
            out.append("go-assert %s: %s" % (re.split(r"[\\/]", m.group(1))[-1].lower(), _norm(m.group(2))))
    return out


def first_error_line(text):
    lines = lg._ANSI.sub("", text or "").split("\n")
    for i, ln in enumerate(lines):
        if GO_FAIL.match(ln):
            head = GO_TIME.sub("", ln.strip())
            note = next((x.strip() for x in lines[i + 1:] if GO_ASSERT.match(x)), None) or next((x.strip() for x in lines if GO_ASSERT.match(x)), "")
            return ("%s | %s" % (head, note) if note else head)[:240]
    for ln in lines:
        if GO_ASSERT.match(ln):
            return ln.strip()[:240]
    for ln in lines:
        if ERRLINE.search(ln):
            return ln.strip()[:240]
    return ""


def error_signature(text, scope=""):
    if not text:
        return None
    all_lines = lg._ANSI.sub("", text[:20000]).split("\n")
    has_go = any(GO_FAIL.match(ln) or re.match(r"^FAIL\b", ln) for ln in all_lines)
    go = _go_evidence(all_lines) if has_go else []
    packages = ["go-package " + pkg for status, pkg in GO_RESULT.findall(lg._ANSI.sub("", text)) if status == "FAIL"]
    summary_only = bool(scope and packages and not go)
    go.extend(packages)
    lines = [ln for ln in all_lines if ERRLINE.search(ln) and not (go and (GO_SUMMARY.match(ln) or GO_FAIL.match(ln)))]
    if not lines and not go:
        return None
    norm = go + [_norm(ln) for ln in lines[:12]]
    if summary_only:
        norm.append("work " + scope)
    return hashlib.sha1("\n".join(sorted(set(norm))).encode("utf-8")).hexdigest()[:12]


def _parse_sig(s):
    """err_sig = <base>[~f<family>][~same-batch] -> (base, family, same_batch)."""
    batch = s.endswith(SAME_BATCH)
    if batch:
        s = s[:-len(SAME_BATCH)]
    base, _, fam = s.partition(FAM_MARK)
    return base, fam, batch


def _tag(base, fam, batch=False):
    return base + (FAM_MARK + fam if fam else "") + (SAME_BATCH if batch else "")


GO_TEST = re.compile(r"(?:^|[;&\n])\s*(?:go|go\.exe)\s+test(?:\s|$)", re.I)
GO_RESULT = re.compile(r"^(FAIL|ok)\s+(\S+)\s+(?:[\d.]+s|\(cached\)|\[build failed\])", re.M)


GO_PIPE_TAIL = re.compile(r"^[^;&|\n]*\|(?!\|)")


def _masked_go_failure(call, text):
    if (call.get("kind") or harness.kind_of(call.get("name") or "")) != "shell":
        return False
    data = call.get("input") if isinstance(call.get("input"), dict) else {}
    cmd = str(data.get("command") or data.get("CommandLine") or data.get("cmd") or "").strip()
    if not cmd or READ_ONLY.search(LEAD.sub("", cmd)):
        return False
    runs = list(GO_TEST.finditer(cmd))
    if len(runs) != 1:
        return False
    rest = re.sub(r"\d*>&\d+", " ", cmd[runs[0].end():])
    if not GO_PIPE_TAIL.match(rest):
        return False
    clean = lg._ANSI.sub("", text or "")
    return any(status == "FAIL" for status, _ in GO_RESULT.findall(clean))


def _command_family(call, text, passed, recovered=None):
    """Return a scope only when a later success could establish recovery."""
    if (call.get("kind") or harness.kind_of(call.get("name") or "")) != "shell":
        return ""
    data = call.get("input") if isinstance(call.get("input"), dict) else {}
    cmd = str(data.get("command") or data.get("CommandLine") or data.get("cmd") or "").strip()
    if not cmd or READ_ONLY.search(LEAD.sub("", cmd)):
        return ""
    code = call.get("exit_code")
    clean = lg._ANSI.sub("", text or "")
    if passed and (call.get("is_error") is True or code not in (None, 0) or isinstance(code, bool)
                   or re.search(r"(?m)^\s*(?:FAIL\b|--- FAIL:)", clean)):
        return ""
    explicit = code == 0 or call.get("is_error") is False
    runs = list(GO_TEST.finditer(cmd))
    if len(runs) == 1:
        rest = cmd[runs[0].end():]
        try:
            lexer = shlex.shlex(rest, posix=True, punctuation_chars=";&|")
            lexer.whitespace_split = True
            words = []
            for word in lexer:
                if word in ("|", "||", "&", "&&", ";", "2>"):
                    break
                words.append(word)
        except ValueError:
            return "" if passed else "cmd" + _h(cmd)
        filters, targets = {}, []
        it = iter(words)
        for word in it:
            name, eq, value = word.partition("=")
            flag = name.lstrip("-") if name.startswith("-") else ""
            if flag in ("run", "skip", "bench", "list", "tags", "count", "timeout"):
                value = value if eq else next(it, None)
                if value is None:
                    return "" if passed else "cmd" + _h(cmd)
                if flag not in ("count", "timeout"):
                    filters[flag] = value
            elif flag in ("short", "race", "failfast"):
                filters[flag] = value if eq else "true"
            else:
                targets.append(word)
        if passed and ("[no tests to run]" in clean or "list" in filters):
            return ""
        packages = sorted({pkg for status, pkg in GO_RESULT.findall(clean)
                           if status == ("ok" if passed else "FAIL")})
        if not packages and passed and (not explicit or re.search(r"[|;&\n]", LEAD.sub("", cmd))):
            return ""
        selection = filters.pop("run", "")
        package = "go" + _h([packages or [cmd[:runs[0].start()], targets], filters])
        if not selection:
            return package
        if passed and recovered is not None and re.fullmatch(r"\w+(?:\|\w+)+", selection):
            recovered.extend(package + ":" + _h(name) for name in set(selection.split("|")))
        return package + ":" + _h(selection)
    if passed and (not explicit or re.search(r"[|;&\n]", LEAD.sub("", cmd))):
        return ""
    return "cmd" + _h(cmd)


def _covers_recovery(passed, failed):
    return passed == failed or (passed.startswith("go") and ":" not in passed and failed.startswith(passed + ":"))


def _reset_family(tx, key, session, fam, seq):
    """Keep diagnostic history, excluding recovered failures from all loop rules."""
    suffix = "%" + FAM_MARK + fam
    if fam.startswith("go") and ":" not in fam:
        suffix += "%"
    tx.execute("UPDATE loop_calls SET err_sig = err_sig || ? WHERE session = ? AND seq < ? AND (err_sig LIKE ? OR err_sig LIKE ?)",
               (RESOLVED, session, seq, suffix, suffix + SAME_BATCH))
    rows = tx.rows("SELECT sig FROM failures WHERE task_key = ? AND sig LIKE ?", (key, suffix))
    tx.execute("DELETE FROM failures WHERE task_key = ? AND sig LIKE ?", (key, suffix))
    return [r["sig"] for r in rows]


def refusal_signature(text):
    m = REFUSAL.search(text or "")
    if not m:
        return None
    rest = lg._ANSI.sub("", text[m.start():m.start() + 4000]).strip().split("\n")
    why = next((ln for ln in rest if ln.strip().lower().startswith("why:")), rest[0])
    s = re.sub(r"\s+", " ", why.strip().lower())
    return "refusal-" + hashlib.sha1(s.encode("utf-8")).hexdigest()[:10]


def _failure_sig(call, text, scope=""):
    kind = call.get("kind") or harness.kind_of(call.get("name") or "")
    data = call.get("input") if isinstance(call.get("input"), dict) else {}
    refused = refusal_signature(text)
    if refused:
        return refused
    explicit_pass = call.get("is_error") is False or call.get("exit_code") == 0
    if explicit_pass and call.get("is_error") is not True and call.get("exit_code") in (None, 0):
        if not _masked_go_failure(call, text):
            return None
    if kind == "shell":
        cmd = str(data.get("command") or data.get("CommandLine") or data.get("cmd") or "")
        if READ_ONLY.search(LEAD.sub("", cmd)):
            return None
    elif kind not in ("edit", "write", "patch", "mcp", "other") or (call.get("name") or "").lower() in READ_TOOLS:
        return None
    sig = error_signature(text, scope)
    if sig is None and (call.get("is_error") is True or (call.get("exit_code") or 0) != 0):
        sig = hashlib.sha1(("exit|%s" % call.get("exit_code")).encode("utf-8")).hexdigest()[:12]
    return sig


def _h(value):
    return hashlib.sha1(json.dumps(value, sort_keys=True, default=str).encode("utf-8")).hexdigest()[:10]


def _ledger(st, key, sig, session, descr, sample, ttl_h):
    now = int(time.time())
    with st.transaction("loop_guard") as tx:
        tx.execute("DELETE FROM failures WHERE last_ts < ?", (now - int(ttl_h * 3600),))
        row = tx.one("SELECT * FROM failures WHERE task_key = ? AND sig = ?", (key, sig))
        if row is None:
            sessions, attempts = [session], [descr] if descr else []
            tx.execute(
                "INSERT INTO failures (task_key, sig, n, sessions_json, attempts_json, sample, first_ts, last_ts) VALUES (?, ?, 1, ?, ?, ?, ?, ?)",
                (key, sig, json.dumps(sessions), json.dumps(attempts), (sample or "")[:240], now, now))
            return {"n": 1, "sessions": sessions, "attempts": attempts, "sample": sample or ""}
        sessions = json.loads(row["sessions_json"])
        attempts = json.loads(row["attempts_json"])
        if session not in sessions:
            sessions = (sessions + [session])[-10:]
        if descr and descr not in attempts:
            attempts = (attempts + [descr])[-8:]
        n = row["n"] + 1
        sample_out = row["sample"] or (sample or "")[:240]
        tx.execute("UPDATE failures SET n = ?, sessions_json = ?, attempts_json = ?, sample = ?, last_ts = ? WHERE task_key = ? AND sig = ?",
                   (n, json.dumps(sessions), json.dumps(attempts), sample_out, now, key, sig))
        return {"n": n, "sessions": sessions, "attempts": attempts, "sample": sample_out}


def _stuck_report(proj, reason, window, entry, key):
    lines = ["# Stuck report (%s)" % time.strftime("%Y-%m-%d %H:%M"), "", "- task: %s" % key, "- why the run was stopped: %s" % reason]
    if entry:
        lines += ["- this failure: seen %d times across %d session(s)" % (entry["n"], len(entry["sessions"])), "- error: `%s`" % (entry.get("sample") or "?"), "", "## Attempts that hit it"]
        lines += ["- `%s`" % a[:160] for a in entry.get("attempts", [])]
    lines += ["", "## Last calls in this session"]
    lines += ["- `%s` -> %s" % (r["descr"][:140], ("ERROR " + _parse_sig(r["err_sig"])[0]) if r["err_sig"] else "ok") for r in window[-10:]]
    lines += ["", "## Reassess before continuing",
              "1. Which assumption do all the attempts above share? Test it directly with one experiment.",
              "2. Is the failing check itself right (wrong expectation, environment, flaky dependency)?",
              "3. What information or decision is missing? Ask the owner for exactly that.",
              "The owner clears the history once it is resolved with `lg-guard reset-failures`."]
    d = lg._legion_dir(proj, "reports")
    path = os.path.join(d, "stuck-%s.md" % time.strftime("%Y%m%d-%H%M%S"))
    try:
        with open(path, "w", encoding="utf-8") as f:
            f.write("\n".join(lines) + "\n")
    except OSError:
        return ""
    return os.path.relpath(path, proj).replace("\\", "/")


def record(event, cfg, calls):
    if not calls:
        return None
    lcfg = cfg.get("loops") or {}
    if lcfg.get("enabled") is False:
        return None
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    if not lg._is_git(proj):
        return None
    session = event.get("session") or "default"
    st = store.try_repo(proj)
    if st is None or st.newer:
        if st is not None:
            st.close()
        return None
    try:
        fp = lg.worktree_fingerprint(proj)
        rows = []
        failures = []
        for c in calls:
            resp = c.get("response")
            text = resp if isinstance(resp, str) else json.dumps(resp, default=str)
            base = _failure_sig(c, text, fp)
            descr = json.dumps(c.get("input"), default=str)[:160]
            passed = []
            family = "" if base and base.startswith("refusal-") else _command_family(c, text, not base, passed)
            fam = family if base else ""
            if fam.startswith("go"):
                base = _h([base, fam])
            if family and not base:
                passed.append(family)
            if base and any(_parse_sig(f[0])[0] == base for f in failures):
                esig = _tag(base, fam, True)
            elif base:
                esig = _tag(base, fam)
                failures.append((esig, descr, first_error_line(text)))
            else:
                esig = None
            if passed:
                failures = [f for f in failures if not any(_covers_recovery(p, _parse_sig(f[0])[1]) for p in passed)]
            rows.append((c.get("name") or "", _h(c.get("input")), _h(text[:4000] + "|" + fp), esig, descr, passed))
        now = int(time.time())
        key = lg._task_key(proj)
        reset_sigs = []
        with st.transaction("loop_guard") as tx:
            seq = tx.scalar("SELECT COALESCE(MAX(seq), 0) FROM loop_calls WHERE session = ?", (session,), 0)
            for tool, ih, rh, esig, descr, passed in rows:
                seq += 1
                tx.execute("INSERT INTO loop_calls (session, seq, tool, input_hash, result_hash, err_sig, descr, ts) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
                           (session, seq, tool, ih, rh, esig, descr, now))
                for fam in passed:
                    reset_sigs += _reset_family(tx, key, session, fam, seq)
            tx.execute("DELETE FROM loop_calls WHERE session = ? AND seq <= ?", (session, seq - max(int(lcfg.get("window", 12)), WINDOW_KEEP)))
        window_n = int(lcfg.get("window", 12))
        recent = st.rows("SELECT * FROM loop_calls WHERE session = ? ORDER BY seq DESC LIMIT ?", (session, window_n))[::-1]
        recent = [r for r in recent if not (r["err_sig"] or "").endswith((RESOLVED, SAME_BATCH))]
        n = int(lcfg.get("repeat_n", 3))
        reason = None
        entry = None
        keys = [(r["tool"], r["input_hash"], r["result_hash"]) for r in recent]
        for k in set(keys):
            if keys.count(k) >= n:
                dd = next(r["descr"] for r in recent if (r["tool"], r["input_hash"], r["result_hash"]) == k)
                reason = "%s called %d times with the same input and the same result (%s)" % (k[0], keys.count(k), dd[:100])
                break
        if not reason:
            counted = [r for r in recent if r["err_sig"] and not r["err_sig"].endswith(SAME_BATCH)]
            for sig in set(_parse_sig(r["err_sig"])[0] for r in counted):
                hits = [r for r in counted if _parse_sig(r["err_sig"])[0] == sig]
                if sig.startswith("refusal-"):
                    tools = set(r["tool"] for r in hits)
                    passed = [r["seq"] for r in recent if r["tool"] in tools and not r["err_sig"]]
                    hits = [r for r in hits if not passed or r["seq"] > max(passed)]
                attempts = [r["input_hash"] for r in hits]
                if len(attempts) >= n:
                    reason = "%d attempts (%d different) hit the same failure (error signature %s)" % (len(attempts), len(set(attempts)), sig)
                    break
        if not reason:
            es = [_parse_sig(r["err_sig"])[0] for r in recent if r["err_sig"] and not r["err_sig"].endswith(SAME_BATCH)]
            if len(es) >= 4 and es[-4] == es[-2] and es[-3] == es[-1] and es[-1] != es[-2]:
                reason = "oscillating between two failures (%s and %s): each fix breaks the other" % (es[-2], es[-1])
        if not reason and len(recent) >= 6:
            last6 = keys[-6:]
            if last6[0] == last6[2] == last6[4] and last6[1] == last6[3] == last6[5] and last6[0] != last6[1]:
                reason = "ping-pong between %s and %s" % (last6[0][0], last6[1][0])
        turn = lg._latest_turn(st, session)
        nudges = int((turn or {}).get("nudges") or 0)
        last_nudge = int((turn or {}).get("last_nudge_seq") if turn else -99)
        turn_calls = int((turn or {}).get("turn_calls") or 0)
        task_nudged = [s for s in json.loads((turn or {}).get("task_nudged_json") or "[]") if s not in reset_sigs]
        task_ctx = None
        for esig, descr, sample in failures:
            sig, fam, _ = _parse_sig(esig)
            if fam.startswith("go"):
                sig = esig
            e = _ledger(st, key, sig, session, descr, sample, float(lcfg.get("task_ttl_h", 72)))
            multi = len(e["sessions"]) >= 2
            if multi and e["n"] >= int(lcfg.get("task_halt_n", 8)):
                reason, entry = "the same failure has now happened %d times on this task across %d sessions" % (e["n"], len(e["sessions"])), e
                nudges = max(nudges, int(lcfg.get("hard_stop_after", 3)) - 1)
                last_nudge = -99
            elif multi and e["n"] >= int(lcfg.get("task_nudge_n", 5)) and sig not in task_nudged:
                task_nudged.append(sig)
                prev = "; ".join("`%s`" % a[:70] for a in e["attempts"][-4:])
                task_ctx = "legion: this failure (`%s`) has already happened %d times on this task across %d sessions. Earlier attempts: %s. Do not repeat them: change the approach, or tell the owner what is blocking." % ((e.get("sample") or sig)[:100], e["n"], len(e["sessions"]), prev)
        res = {}
        halted = False
        if reason and seq - last_nudge >= 3:
            nudges += 1
            last_nudge = seq
            hard = int(lcfg.get("hard_stop_after", 3))
            if hard and nudges >= hard:
                report = _stuck_report(proj, reason, recent, entry, key)
                tried = []
                for r in reversed(recent):
                    if r["descr"] not in tried:
                        tried.append(r["descr"])
                    if len(tried) == 4:
                        break
                res = {"decision": "halt", "reason": "legion stopped this run: %s, and earlier nudges did not change the approach. Recent attempts: %s%s. The owner decides what to change before it continues." % (
                    reason, " | ".join(t[:80] for t in reversed(tried)), (". Evidence for a reassessment: %s" % report) if report else "")}
                halted = True
            elif nudges == 1:
                res = {"context": "legion loop-guard: %s. Stop repeating. List the assumptions your attempts share, find the one that is probably false, and test it with ONE cheap experiment before trying again." % reason}
            else:
                res = {"context": "legion loop-guard (again): %s. Stop now. Summarize what you tried, what each attempt showed, and the one decision or piece of information you need from the owner. Another repeat will halt the run." % reason}
            store.append_event(proj, "loop", {"reason": reason, "nudge": nudges, "halt": halted}, session=session, harness=event.get("harness"))
        if not res and task_ctx:
            res = {"context": task_ctx}
            store.append_event(proj, "loop", {"reason": "task-ledger", "nudge": 0}, session=session, harness=event.get("harness"))
        turn_calls += len(calls)
        budget = int((cfg.get("budget") or {}).get("turn_calls") or 0)
        if not res and budget and turn_calls // budget != (turn_calls - len(calls)) // budget:
            res = {"context": "legion budget: %d tool calls since the owner's last message. Pause and check scope: is every step still serving what was asked? If you are exploring tangents or refactoring unrequested code, stop and report; otherwise say in one line what is left and continue." % turn_calls}
            store.append_event(proj, "budget", {"calls": turn_calls}, session=session, harness=event.get("harness"))
        if turn:
            with st.transaction("loop_guard") as tx:
                tx.execute("UPDATE turns SET nudges = ?, last_nudge_seq = ?, turn_calls = ?, halted = ?, task_nudged_json = ? WHERE session = ? AND turn = ?",
                           (nudges, last_nudge, turn_calls, 1 if (halted or int(turn.get("halted") or 0)) else 0, json.dumps(task_nudged), session, turn["turn"]))
        if halted:
            task_id = checks.active_task_id(st)
            if task_id:
                checks.move(st, "loop_guard", task_id, "halted", "the loop guard halted the run: " + reason[:200])
        return res or None
    except Exception as exc:
        store.hook_error(event.get("harness"), event.get("event"), "loop_guard", proj, "other", "%s: %s" % (type(exc).__name__, exc), "allowed")
        return None
    finally:
        st.close()


def _normalize_calls(event):
    if event.get("event") == "post_tool_batch":
        return [{"name": c.get("name"), "kind": c.get("kind"), "input": c.get("input"), "response": c.get("output"),
                 "exit_code": c.get("exit_code"), "is_error": c.get("is_error")} for c in event.get("calls") or []]
    tool = event.get("tool") or {}
    if not tool.get("name"):
        return []
    return [{"name": tool.get("name"), "kind": tool.get("kind"), "input": tool.get("input"), "response": tool.get("output") or "",
             "exit_code": tool.get("exit_code"), "is_error": tool["is_error"] if isinstance(tool.get("is_error"), bool) else harness.error_flag({}, tool.get("output_obj"))}]


def handle(event, cfg):
    if event.get("event") == "post_tool" and event.get("harness") == "claude":
        return None
    res = record(event, cfg, _normalize_calls(event))
    if res and event.get("harness") == "agy":
        proj = event.get("proj") or lg.project_root(event.get("cwd"))
        store.append_event(proj, "agy_nudge", {"decision": res.get("decision", "allow"), "context": res.get("context", ""), "reason": res.get("reason", "")}, session=event.get("session"), harness="agy")
        return None
    return res
