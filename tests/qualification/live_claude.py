#!/usr/bin/env python3
import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import harness

LIVE_IDS = ["Q%02d" % number for number in range(1, 21)] + ["Q31", "Q32"]
DEFAULT_RUNS = 10
DEFAULT_MAX_TURNS = 30
RUN_TIMEOUT_S = 900
NOT_RUN = harness.NOT_RUN
RECORDED = "recorded"


def live_definitions(path):
    definitions = {}
    if not os.path.isfile(path):
        return definitions
    for row in harness.load_jsonl(path):
        if isinstance(row.get("live"), dict) and row.get("id"):
            definitions[row["id"]] = row["live"]
    return definitions


def unexecuted(identifier, reason):
    return {"id": identifier, "status": NOT_RUN, "reason": reason, "runs": []}


def run_once(claude_bin, prompt, sandbox, max_turns, index):
    command = [claude_bin, "-p", prompt, "--output-format", "json", "--max-turns", str(max_turns)]
    started = time.time()
    try:
        proc = subprocess.run(command, cwd=sandbox, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                              timeout=RUN_TIMEOUT_S)
        code = proc.returncode
        text = proc.stdout.decode("utf-8", "replace")
    except subprocess.TimeoutExpired:
        code = None
        text = ""
    return {"index": index, "exit": code, "seconds": round(time.time() - started, 1), "stdout_bytes": len(text),
            "stdout": text}


def execute(identifier, definition, claude_bin, runs, scratch):
    sandbox = tempfile.mkdtemp(prefix="l14-live-", dir=scratch)
    results = []
    for index in range(runs):
        results.append(run_once(claude_bin, definition["prompt"], sandbox,
                                int(definition.get("max_turns", DEFAULT_MAX_TURNS)), index))
    shutil.rmtree(sandbox, ignore_errors=True)
    return {"id": identifier, "status": RECORDED, "judged": False,
            "runs": [{key: value for key, value in item.items() if key != "stdout"} for item in results],
            "transcripts": [item["stdout"] for item in results]}


def main(argv):
    parser = argparse.ArgumentParser(prog="live_claude.py")
    parser.add_argument("--execute", action="store_true", help="spawn live Claude Code sessions; off by default")
    parser.add_argument("--ids", nargs="*", default=LIVE_IDS)
    parser.add_argument("--runs", type=int, default=DEFAULT_RUNS)
    parser.add_argument("--claude-bin", default="claude")
    parser.add_argument("--scenarios", default=harness.SCENARIOS)
    parser.add_argument("--scratch", default="/Volumes/D/scratch/legion-1.0.1-review/L14")
    parser.add_argument("--out", default="")
    args = parser.parse_args(argv)
    definitions = live_definitions(args.scenarios)
    claude_path = shutil.which(args.claude_bin) if args.execute else None
    results = []
    for identifier in args.ids:
        if not args.execute:
            results.append(unexecuted(identifier, "runner not executed: pass --execute in a live Claude Code session"))
        elif claude_path is None:
            results.append(unexecuted(identifier, "claude binary not found on PATH"))
        elif identifier not in definitions:
            results.append(unexecuted(identifier, "no live prompt defined in scenarios.jsonl"))
        else:
            results.append(execute(identifier, definitions[identifier], claude_path, args.runs, args.scratch))
    document = {"runner": "live_claude.py", "executed": bool(args.execute), "runs_per_scenario": args.runs,
                "results": results, "note": "live results are recorded, not judged, and are not verified here"}
    text = json.dumps(document, indent=2, sort_keys=True)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as handle:
            handle.write(text + "\n")
    sys.stdout.write(text + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
