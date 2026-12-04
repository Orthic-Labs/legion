#!/usr/bin/env python3
import argparse
import json
import math
import os
import random
import subprocess
import sys
import tempfile
import time

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
DISPATCH = os.path.join("core", "hooks", "run.py")
SCENARIOS = os.path.join(HERE, "scenarios.jsonl")
PASS = "pass"
FAIL = "fail"
NOT_RUN = "not-run"
DECISIONS = ("allow", "deny", "ask", "halt")
PAYLOAD_KEYS = ("decision", "code")
DEFAULT_RUNS = 200
NEGATIVE_SHARE_FLOOR = 0.30
HOOK_TIMEOUT_S = 10


def norm(path):
    return str(path).replace("\\", "/")


def load_jsonl(path):
    rows = []
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            text = line.strip()
            if text:
                rows.append(json.loads(text))
    return rows


def load_json(path):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def p95(values):
    if not values:
        return None
    ordered = sorted(values)
    rank = int(math.ceil(0.95 * len(ordered)))
    return ordered[max(rank, 1) - 1]


def base_payload(harness, event, cwd, session):
    return {"v": 1, "harness": harness, "event": event, "session": session,
            "cwd": norm(cwd), "proj": norm(cwd), "stop_reentry": False}


def shell_payload(harness, cwd, session, command):
    body = base_payload(harness, "pre_tool", cwd, session)
    body["tool"] = {"name": "Bash", "kind": "shell", "input": {"command": command},
                    "command": command, "output": None, "output_obj": None, "exit_code": None}
    return body


def edit_payload(harness, cwd, session, file_path, old, new):
    body = base_payload(harness, "pre_tool", cwd, session)
    body["tool"] = {"name": "Edit", "kind": "edit", "input": {"file_path": file_path, "old_string": old,
                                                             "new_string": new},
                    "command": None, "output": None, "output_obj": None, "exit_code": None}
    body["edits"] = [{"path": norm(file_path), "abs": norm(file_path), "outside": False,
                      "old": old, "new": new, "op": "edit"}]
    return body


def prompt_payload(harness, cwd, session, prompt):
    body = base_payload(harness, "prompt", cwd, session)
    body["prompt"] = prompt
    return body


def decide(output):
    if not isinstance(output, dict):
        return None, None
    code = output.get("code")
    if output.get("continue") is False:
        return "halt", code
    specific = output.get("hookSpecificOutput")
    if isinstance(specific, dict):
        if code is None:
            code = specific.get("code")
        if "permissionDecision" in specific:
            return specific["permissionDecision"], code
    if output.get("decision") == "block":
        return "deny", code
    return "allow", code


def dispatch(root, harness, event, body, env_extra=None):
    script = os.path.join(root, DISPATCH)
    if not os.path.isfile(script):
        return None, "module absent: %s" % norm(DISPATCH)
    env = dict(os.environ)
    env.update(env_extra or {})
    raw = json.dumps(body, sort_keys=True).encode("utf-8")
    started = time.perf_counter()
    try:
        proc = subprocess.run([sys.executable, "-I", script, harness, event], input=raw,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                              timeout=HOOK_TIMEOUT_S, env=env, cwd=root)
    except subprocess.TimeoutExpired:
        return None, "hook timed out after %ss" % HOOK_TIMEOUT_S
    elapsed_ms = (time.perf_counter() - started) * 1000.0
    text = proc.stdout.decode("utf-8", "replace").strip()
    if not text:
        output = {}
    else:
        try:
            output = json.loads(text)
        except ValueError:
            if event not in ("session_start", "pre_compact"):
                return None, "non-JSON hook output"
            output = {"plain_stdout": text}
    return {"output": output, "exit": proc.returncode, "elapsed_ms": elapsed_ms}, None


def check(expect, observed_decision, observed_code):
    if not expect:
        return None, "no expectation"
    unknown = [key for key in expect if key not in PAYLOAD_KEYS]
    if unknown:
        return NOT_RUN, "not checkable at payload level: %s" % ",".join(sorted(unknown))
    if "decision" in expect and expect["decision"] != observed_decision:
        return FAIL, "decision %s, expected %s" % (observed_decision, expect["decision"])
    if "code" in expect:
        if observed_code is None:
            return NOT_RUN, "code not carried by hook output"
        if expect["code"] != observed_code:
            return FAIL, "code %s, expected %s" % (observed_code, expect["code"])
    return PASS, ""


def fill(template, session, cwd):
    if isinstance(template, dict):
        return {key: fill(value, session, cwd) for key, value in template.items()}
    if isinstance(template, list):
        return [fill(value, session, cwd) for value in template]
    if template == "{session}":
        return session
    if template == "{cwd}":
        return norm(cwd)
    return template


def steps_for(row, root):
    expanded = []
    for step in row.get("steps", []):
        kind = step.get("type")
        if kind == "fixture-rows":
            rows = load_jsonl(os.path.join(root, step["fixture"]))
            wanted = step.get("ids")
            for item in rows:
                if wanted and item.get("id") not in wanted:
                    continue
                expanded.append({"type": "fixture-row", "harness": step.get("harness", "claude"),
                                 "builder": step.get("builder", "shell"), "row": item,
                                 "id": item.get("id"), "setup": step.get("setup", [])})
        elif kind == "fixture-event":
            expanded.append({"type": "fixture-event", "harness": step.get("harness", "claude"),
                             "fixture": step["fixture"], "expect": step.get("expect"),
                             "id": step.get("id", os.path.basename(step["fixture"])),
                             "setup": step.get("setup", [])})
        else:
            expanded.append(dict(step, id=step.get("id", kind), setup=step.get("setup", [])))
    return expanded


def run_step(step, root, cwd, session, setup_env):
    kind = step.get("type")
    if kind == "fixture-row":
        row = step["row"]
        inp = row.get("input", {})
        if step["builder"] == "prompt":
            body = prompt_payload(step["harness"], cwd, session, inp.get("prompt", ""))
            event = "prompt"
        else:
            body = shell_payload(step["harness"], cwd, session, inp.get("command", ""))
            event = "pre_tool"
        return evaluate(root, step["harness"], event, body, row.get("expect"), setup_env)
    if kind == "fixture-event":
        body = fill(load_json(os.path.join(root, step["fixture"])), session, cwd)
        body["cwd"] = norm(cwd)
        body["proj"] = norm(cwd)
        return evaluate(root, step["harness"], body["event"], body, step.get("expect"), setup_env)
    if kind == "payload":
        body = fill(step["payload"], session, cwd)
        return evaluate(root, step.get("harness", "claude"), step["event"], body,
                        step.get("expect"), setup_env)
    if kind == "shell":
        body = shell_payload(step.get("harness", "claude"), cwd, session, step["command"])
        return evaluate(root, step.get("harness", "claude"), "pre_tool", body, step.get("expect"), setup_env)
    if kind == "edit":
        body = edit_payload(step.get("harness", "claude"), cwd, session, step["file_path"],
                            step["old_string"], step["new_string"])
        return evaluate(root, step.get("harness", "claude"), "pre_tool", body, step.get("expect"), setup_env)
    return NOT_RUN, "step type not wired at payload level: %s" % kind


def evaluate(root, harness, event, body, expect, setup_env):
    result, error = dispatch(root, harness, event, body, setup_env)
    if result is None:
        return NOT_RUN, error
    observed, code = decide(result["output"])
    status, detail = check(expect, observed, code)
    return status, detail


def build_setup(root, fixtures):
    if not fixtures:
        return {}
    records = []
    for fixture in fixtures:
        records.append({"fixture": fixture, "data": load_json(os.path.join(root, fixture))})
    handle = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False, encoding="utf-8")
    json.dump(records, handle, sort_keys=True)
    handle.close()
    return {"LEGION_QUAL_SETUP": handle.name}


def run_scenario(row, root, runs, seed):
    counts = {"runs": 0, "negative_runs": 0, "pass": 0, "fail": 0, "not_run": 0}
    failures = []
    notes = []
    steps = steps_for(row, root)
    for index in range(runs):
        rng = random.Random(seed * 1000003 + index)
        session = "q%08x" % rng.getrandbits(32)
        counts["runs"] += 1
        if row.get("negative"):
            counts["negative_runs"] += 1
        for step in steps:
            cwd = root
            setup_env = build_setup(root, step.get("setup", []))
            status, detail = run_step(step, root, cwd, session, setup_env)
            if status == PASS:
                counts["pass"] += 1
            elif status == FAIL:
                counts["fail"] += 1
                if len(failures) < 3:
                    failures.append({"run": index, "step": step.get("id"), "detail": detail})
            else:
                counts["not_run"] += 1
                if detail not in notes and len(notes) < 5:
                    notes.append("%s: %s" % (step.get("id"), detail))
            cleanup(setup_env)
    if counts["fail"]:
        status = FAIL
    elif counts["pass"] and not counts["not_run"]:
        status = PASS
    else:
        status = NOT_RUN
    return {"id": row["id"], "q": row.get("q"), "title": row.get("title", ""),
            "outcome": row.get("outcome", ""), "negative": bool(row.get("negative")),
            "status": status, "counts": counts, "failures": failures, "notes": notes}


def cleanup(setup_env):
    path = setup_env.get("LEGION_QUAL_SETUP")
    if path and os.path.isfile(path):
        os.remove(path)


def summarize(results):
    total = sum(item["counts"]["runs"] for item in results)
    negatives = sum(item["counts"]["negative_runs"] for item in results)
    share = (negatives / float(total)) if total else 0.0
    return {"scenarios": len(results),
            "pass": sum(1 for item in results if item["status"] == PASS),
            "fail": sum(1 for item in results if item["status"] == FAIL),
            "not_run": sum(1 for item in results if item["status"] == NOT_RUN),
            "runs": total, "negative_runs": negatives,
            "negative_share": round(share, 4),
            "negative_share_ok": share >= NEGATIVE_SHARE_FLOOR}


def validate_rows(rows, root):
    problems = []
    seen = set()
    for row in rows:
        if "id" not in row:
            problems.append("row without id")
            continue
        if row["id"] in seen:
            problems.append("duplicate id %s" % row["id"])
        seen.add(row["id"])
        for step in row.get("steps", []):
            for key in ("fixture",):
                if key in step and not os.path.isfile(os.path.join(root, step[key])):
                    problems.append("%s: missing fixture %s" % (row["id"], step[key]))
            for setup in step.get("setup", []):
                if not os.path.isfile(os.path.join(root, setup)):
                    problems.append("%s: missing setup %s" % (row["id"], setup))
    return problems


def self_check_module(root):
    text = "\n".join([
        "import json, sys",
        "body = json.load(sys.stdin)",
        "command = (body.get('tool') or {}).get('command') or ''",
        "if body.get('event') == 'pre_tool' and 'git push' in command:",
        "    out = {'hookSpecificOutput': {'hookEventName': 'PreToolUse', 'permissionDecision': 'deny',",
        "                                  'permissionDecisionReason': 'push'}, 'code': 'push_policy'}",
        "elif body.get('event') == 'prompt' and 'never' in (body.get('prompt') or ''):",
        "    out = {'hookSpecificOutput': {'hookEventName': 'UserPromptSubmit', 'permissionDecision': 'allow'}}",
        "else:",
        "    out = {}",
        "sys.stdout.write(json.dumps(out))",
    ])
    path = os.path.join(root, "core", "hooks")
    os.makedirs(path, exist_ok=True)
    with open(os.path.join(path, "run.py"), "w", encoding="utf-8") as handle:
        handle.write(text + "\n")


def expect_equal(label, got, want, failures):
    if got != want:
        failures.append("%s: got %r want %r" % (label, got, want))


def self_check():
    failures = []
    expect_equal("norm backslash", norm("C:\\a\\b"), "C:/a/b", failures)
    expect_equal("p95 of 1..100", p95(list(range(1, 101))), 95, failures)
    expect_equal("p95 of one", p95([7]), 7, failures)
    expect_equal("p95 empty", p95([]), None, failures)
    expect_equal("decide deny", decide({"hookSpecificOutput": {"permissionDecision": "deny"}, "code": "x"}),
                 ("deny", "x"), failures)
    expect_equal("decide block", decide({"decision": "block", "reason": "r"}), ("deny", None), failures)
    expect_equal("decide halt", decide({"continue": False, "stopReason": "s"}), ("halt", None), failures)
    expect_equal("decide empty", decide({}), ("allow", None), failures)
    expect_equal("check pass", check({"decision": "deny"}, "deny", None)[0], PASS, failures)
    expect_equal("check fail", check({"decision": "allow"}, "deny", None)[0], FAIL, failures)
    expect_equal("check code unseen", check({"decision": "deny", "code": "c"}, "deny", None)[0], NOT_RUN, failures)
    expect_equal("check state key", check({"prompt_recorded": True}, "allow", None)[0], NOT_RUN, failures)
    with tempfile.TemporaryDirectory() as empty:
        status, detail = evaluate(empty, "claude", "pre_tool",
                                  shell_payload("claude", empty, "s1", "ls"), {"decision": "allow"}, {})
        expect_equal("absent module is not-run", status, NOT_RUN, failures)
        expect_equal("absent module detail", "module absent" in detail, True, failures)
    with tempfile.TemporaryDirectory() as fake:
        self_check_module(fake)
        push = {"decision": "deny", "code": "push_policy"}
        status, _ = evaluate(fake, "claude", "pre_tool", shell_payload("claude", fake, "s1", "git push origin main"),
                             push, {})
        expect_equal("fake deny passes", status, PASS, failures)
        status, _ = evaluate(fake, "claude", "pre_tool", shell_payload("claude", fake, "s1", "ls"),
                             {"decision": "deny"}, {})
        expect_equal("fake wrong expectation fails", status, FAIL, failures)
        status, _ = evaluate(fake, "claude", "prompt", prompt_payload("claude", fake, "s1", "never edit"),
                             {"decision": "allow"}, {})
        expect_equal("fake prompt allow passes", status, PASS, failures)
        rows = [{"id": "T1", "q": "T", "negative": True,
                 "steps": [{"type": "payload", "event": "pre_tool", "payload": {
                     "v": 1, "harness": "claude", "event": "pre_tool", "session": "{session}",
                     "cwd": "{cwd}", "proj": "{cwd}", "stop_reentry": False,
                     "tool": {"name": "Bash", "kind": "shell", "input": {"command": "ls"},
                              "command": "ls", "output": None, "output_obj": None, "exit_code": None}},
                     "expect": {"decision": "allow"}}]}]
        result = run_scenario(rows[0], fake, 5, 1)
        expect_equal("replay passes all runs", result["status"], PASS, failures)
        expect_equal("replay counts runs", result["counts"]["runs"], 5, failures)
        expect_equal("replay counts negatives", result["counts"]["negative_runs"], 5, failures)
    if os.path.isfile(SCENARIOS):
        rows = load_jsonl(SCENARIOS)
        qs = set(row.get("q") for row in rows)
        for want in ("Q31", "Q32", "Q33", "Q34", "Q35", "Q36", "Q37", "Q22", "Q31-Q32"):
            expect_equal("scenario %s present" % want, want in qs, True, failures)
        false_positive = [row for row in rows if row["id"].startswith("Q31-Q32-fp-")]
        expect_equal("four false-positive negatives", len(false_positive), 4, failures)
        expect_equal("scenario file validates", validate_rows(rows, REPO), [], failures)
        negative_rows = sum(1 for row in rows if row.get("negative"))
        expect_equal("default set meets 30% negatives", negative_rows / float(len(rows)) >= NEGATIVE_SHARE_FLOOR,
                     True, failures)
    if failures:
        for line in failures:
            sys.stderr.write("FAIL %s\n" % line)
        return 1
    sys.stdout.write("harness self-check: all checks passed\n")
    return 0


def main(argv):
    parser = argparse.ArgumentParser(prog="harness.py")
    parser.add_argument("--self-check", action="store_true")
    parser.add_argument("--root", default=REPO)
    parser.add_argument("--scenarios", default=SCENARIOS)
    parser.add_argument("--runs", type=int, default=DEFAULT_RUNS)
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--only", action="append", default=[])
    parser.add_argument("--out", default="")
    args = parser.parse_args(argv)
    if args.self_check:
        return self_check()
    rows = load_jsonl(args.scenarios)
    problems = validate_rows(rows, args.root)
    if problems:
        for line in problems:
            sys.stderr.write("invalid scenario: %s\n" % line)
        return 2
    selected = [row for row in rows if not args.only or row["id"] in args.only]
    results = [run_scenario(row, args.root, args.runs, args.seed) for row in selected]
    document = {"root": norm(args.root), "seed": args.seed, "runs_per_scenario": args.runs,
                "summary": summarize(results), "scenarios": results}
    text = json.dumps(document, indent=2, sort_keys=True)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as handle:
            handle.write(text + "\n")
    sys.stdout.write(text + "\n")
    return 1 if document["summary"]["fail"] else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
