#!/usr/bin/env python3
import argparse
import json
import os
import platform
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import harness

EVENTS = ("session_start", "prompt", "pre_tool", "post_tool", "post_tool_batch", "stop",
          "pre_compact", "post_compact", "subagent_start", "model_switch")
P95_BUDGET_MS = 150.0
STOP_BUDGET_MS = 2000.0
DEFAULT_RUNS = 50
HARNESS = "claude"


def sample(event, cwd, session):
    base = harness.base_payload(HARNESS, event, cwd, session)
    if event == "session_start":
        base["source"] = "startup"
        return base
    if event == "prompt":
        base["prompt"] = "Summarize the open tasks."
        return base
    if event == "pre_tool":
        return harness.shell_payload(HARNESS, cwd, session, "ls")
    if event == "post_tool":
        base["tool"] = {"name": "Bash", "kind": "shell", "input": {"command": "ls"}, "command": "ls",
                        "output": "README.md", "output_obj": None, "exit_code": 0}
        return base
    if event == "post_tool_batch":
        base["calls"] = [{"name": "Bash", "kind": "shell", "input": {"command": "ls"}, "output": "README.md"}]
        return base
    if event == "stop":
        base["final_message"] = "Listed the directory."
        return base
    if event in ("pre_compact", "post_compact"):
        base["trigger"] = "manual"
        return base
    if event == "model_switch":
        base["extra"] = {"to_model": "claude-haiku-5-5", "source": "user", "context_tokens": 1200}
        return base
    return base


def measure(root, runs):
    per_event = {}
    stop_ms = []
    unavailable = None
    for event in EVENTS:
        samples = []
        for index in range(runs):
            body = sample(event, root, "lat%08x" % index)
            result, error = harness.dispatch(root, HARNESS, event, body)
            if result is None:
                unavailable = error
                break
            samples.append(result["elapsed_ms"])
        if unavailable:
            break
        per_event[event] = {"n": len(samples), "p95_ms": round(harness.p95(samples), 3),
                            "max_ms": round(max(samples), 3)}
        if event == "stop":
            stop_ms = samples
    return per_event, stop_ms, unavailable


def run(root, host, runs, out):
    started = time.time()
    per_event, stop_ms, unavailable = measure(root, runs)
    interpreter = sys.version.split()[0]
    if unavailable:
        document = {"host": host, "status": harness.NOT_RUN, "reason": unavailable,
                    "python": interpreter, "platform": platform.system(), "runs": runs}
    else:
        highest_p95 = max(item["p95_ms"] for item in per_event.values())
        stop_max = round(max(stop_ms), 3)
        passed = highest_p95 <= P95_BUDGET_MS and stop_max <= STOP_BUDGET_MS
        document = {"host": host, "status": harness.PASS if passed else harness.FAIL,
                    "python": interpreter, "platform": platform.system(), "runs": runs,
                    "events": per_event, "highest_event_p95_ms": highest_p95,
                    "p95_budget_ms": P95_BUDGET_MS, "stop_max_ms": stop_max,
                    "stop_budget_ms": STOP_BUDGET_MS, "started_at": int(started),
                    "measured_seconds": round(time.time() - started, 1)}
    text = json.dumps(document, indent=2, sort_keys=True)
    if out:
        with open(out, "w", encoding="utf-8") as handle:
            handle.write(text + "\n")
    sys.stdout.write(text + "\n")
    return 0 if document["status"] in (harness.PASS, harness.NOT_RUN) else 1


def main(argv):
    parser = argparse.ArgumentParser(prog="hook_latency.py")
    parser.add_argument("--root", default=harness.REPO)
    parser.add_argument("--host", required=True, help="host label written to the output, e.g. mac or dell")
    parser.add_argument("--runs", type=int, default=DEFAULT_RUNS)
    parser.add_argument("--out", default="")
    args = parser.parse_args(argv)
    return run(args.root, args.host, args.runs, args.out)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
