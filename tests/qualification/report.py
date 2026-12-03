#!/usr/bin/env python3
import argparse
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import harness

PASS = harness.PASS
FAIL = harness.FAIL
NOT_RUN = harness.NOT_RUN


def load(path):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def scenario_rows(label, document):
    rows = []
    for item in document.get("scenarios", []):
        counts = item.get("counts", {})
        rows.append({"system": label, "id": item.get("id"), "q": item.get("q"),
                     "status": item.get("status"), "runs": counts.get("runs", 0),
                     "negative_runs": counts.get("negative_runs", 0),
                     "fail": counts.get("fail", 0), "not_run": counts.get("not_run", 0),
                     "outcome": item.get("outcome", ""), "notes": item.get("notes", [])})
    return rows


def overall(scenarios, latencies):
    statuses = [row["status"] for row in scenarios] + [item.get("status") for item in latencies]
    if not statuses:
        return NOT_RUN
    if FAIL in statuses:
        return FAIL
    if all(status == PASS for status in statuses):
        return PASS
    return NOT_RUN


def cell(value):
    return str(value).replace("|", "\\|").replace("\n", " ")


def render(systems, latencies):
    scenarios = []
    for label, document in systems:
        scenarios.extend(scenario_rows(label, document))
    verdict = overall(scenarios, latencies)
    lines = ["# Legion 1.0.1 qualification report", "",
             "Verdict: **%s**" % verdict, "",
             "A scenario or host that is not-run is not verified. Only a pass seen in this run counts.", ""]
    lines.append("## Scenarios")
    lines.append("")
    lines.append("| System | Scenario | Q | Status | Runs | Negative runs | Fail | Not run | Outcome |")
    lines.append("| --- | --- | --- | --- | ---: | ---: | ---: | ---: | --- |")
    for row in scenarios:
        lines.append("| %s | %s | %s | %s | %d | %d | %d | %d | %s |" % (
            cell(row["system"]), cell(row["id"]), cell(row["q"]), cell(row["status"]), row["runs"],
            row["negative_runs"], row["fail"], row["not_run"], cell(row["outcome"])))
    lines.append("")
    lines.append("## Summary by system")
    lines.append("")
    lines.append("| System | Scenarios | Pass | Fail | Not run | Negative share |")
    lines.append("| --- | ---: | ---: | ---: | ---: | ---: |")
    for label, document in systems:
        summary = document.get("summary", {})
        lines.append("| %s | %s | %s | %s | %s | %s |" % (
            cell(label), summary.get("scenarios", 0), summary.get("pass", 0), summary.get("fail", 0),
            summary.get("not_run", 0), summary.get("negative_share", 0)))
    lines.append("")
    lines.append("## Hook latency (C12)")
    lines.append("")
    lines.append("| Host | Status | Highest event p95 (ms, limit 150) | Stop max (ms, limit 2000) | Python | Reason |")
    lines.append("| --- | --- | ---: | ---: | --- | --- |")
    for item in latencies:
        lines.append("| %s | %s | %s | %s | %s | %s |" % (
            cell(item.get("host")), cell(item.get("status")), cell(item.get("highest_event_p95_ms", "-")),
            cell(item.get("stop_max_ms", "-")), cell(item.get("python", "-")), cell(item.get("reason", "-"))))
    lines.append("")
    failures = [row for row in scenarios if row["fail"]]
    if failures:
        lines.append("## Failures")
        lines.append("")
        for row in failures:
            lines.append("- %s %s: %d failing run(s)" % (row["system"], row["id"], row["fail"]))
        lines.append("")
    return "\n".join(lines) + "\n", verdict


def parse_system(text):
    if "=" not in text:
        raise argparse.ArgumentTypeError("expected LABEL=PATH")
    label, path = text.split("=", 1)
    return label, path


def self_check():
    failures = []
    doc = {"summary": {"scenarios": 2, "pass": 1, "fail": 0, "not_run": 1, "negative_share": 0.5},
           "scenarios": [{"id": "Q34", "q": "Q34", "status": PASS, "counts": {"runs": 2, "negative_runs": 0,
                                                                               "fail": 0, "not_run": 0}},
                         {"id": "Q33", "q": "Q33", "status": NOT_RUN, "counts": {"runs": 2, "negative_runs": 0,
                                                                                  "fail": 0, "not_run": 2},
                          "notes": ["module absent"]}]}
    lat = [{"host": "mac", "status": PASS, "highest_event_p95_ms": 12.5, "stop_max_ms": 80.0, "python": "3.14"}]
    text, verdict = render([("1.0.1", doc)], lat)
    if verdict != NOT_RUN:
        failures.append("mixed run must not read as pass: %s" % verdict)
    if "| 1.0.1 | Q34 | Q34 | pass |" not in text:
        failures.append("scenario row missing")
    if "| mac | pass | 12.5 | 80.0 |" not in text:
        failures.append("latency row missing")
    all_pass = {"summary": {}, "scenarios": [{"id": "Q34", "q": "Q34", "status": PASS,
                                              "counts": {"runs": 1, "negative_runs": 0, "fail": 0, "not_run": 0}}]}
    _, verdict = render([("1.0.1", all_pass)], [])
    if verdict != PASS:
        failures.append("all pass must read as pass: %s" % verdict)
    _, verdict = render([("1.0.1", {"scenarios": [{"id": "X", "status": FAIL, "counts": {"fail": 1}}]})], [])
    if verdict != FAIL:
        failures.append("a fail must read as fail: %s" % verdict)
    if failures:
        for line in failures:
            sys.stderr.write("FAIL %s\n" % line)
        return 1
    sys.stdout.write("report self-check: all checks passed\n")
    return 0


def main(argv):
    parser = argparse.ArgumentParser(prog="report.py")
    parser.add_argument("--self-check", action="store_true")
    parser.add_argument("--results", action="append", default=[], type=parse_system,
                        help="LABEL=PATH to a harness.py output")
    parser.add_argument("--latency", action="append", default=[], help="PATH to a hook_latency.py output")
    parser.add_argument("--out", default="")
    args = parser.parse_args(argv)
    if args.self_check:
        return self_check()
    systems = [(label, load(path)) for label, path in args.results]
    latencies = [load(path) for path in args.latency]
    text, verdict = render(systems, latencies)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as handle:
            handle.write(text)
    sys.stdout.write(text)
    return 1 if verdict == FAIL else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
