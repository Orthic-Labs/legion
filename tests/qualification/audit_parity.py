import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
SCHEMA = "legion-audit-parity/1"
CORPORA = ("bench", "audit-bench", "qualification")
CHECKS = ("findings", "evidence", "coverage", "false_positives", "failure_states", "continue", "run")
FALSE_POSITIVE_STATES = ("false-positive", "dismissed")
PATH_FIELDS = ("path", "file")
LINE_FIELDS = ("lineRange", "line", "range")
PROVIDER_FIELDS = ("provider", "lens", "rule", "id")
GAP_FIELDS = ("id", "code", "kind")
CONTINUE_ARGV = ["audit", "continue"]
RUN_TIMEOUT_S = 600
PASS = "pass"
FAIL = "fail"
EXIT_UNEXPLAINED = 1
EXIT_ERROR = 2


def norm(path):
    return str(path).replace("\\", "/")


def canon(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"))


def digest(value):
    return hashlib.sha256(canon(value).encode("utf-8")).hexdigest()


def first(item, names):
    for name in names:
        if item.get(name) not in (None, ""):
            return item[name]
    return None


def finding_key(item):
    if not isinstance(item, dict):
        return canon(item)
    path = first(item, PATH_FIELDS)
    return canon([norm(path) if path is not None else None, first(item, LINE_FIELDS), first(item, PROVIDER_FIELDS)])


def gap_name(gap):
    if isinstance(gap, dict):
        return str(first(gap, GAP_FIELDS))
    return str(gap)


def summarize(report):
    keyed = {}
    for item in report.get("findings", []) or []:
        keyed.setdefault(finding_key(item), item)
    evidence = {key: digest(item.get("evidence")) for key, item in keyed.items()}
    false_positives = sorted(
        key for key, item in keyed.items()
        if str(item.get("disposition", item.get("state", ""))) in FALSE_POSITIVE_STATES)
    coverage = {"coverage": report.get("coverage"), "providers": report.get("providers")}
    gaps = sorted(gap_name(gap) for gap in report.get("gaps", []) or [])
    return {"findings": sorted(keyed), "evidence": evidence, "coverage": digest(coverage),
            "false_positives": false_positives, "failure_states": gaps}


def load_report(run_dir):
    path = os.path.join(run_dir, "report.json")
    if not os.path.isfile(path):
        return None, "report.json missing"
    try:
        with open(path, encoding="utf-8") as handle:
            return json.load(handle), ""
    except ValueError:
        return None, "report.json is not JSON"


def invoke(argv, timeout=RUN_TIMEOUT_S):
    try:
        proc = subprocess.run(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout, check=False)
    except subprocess.TimeoutExpired:
        return {"exit": None, "error": "timed out after %ss" % timeout}
    except OSError as exc:
        return {"exit": None, "error": str(exc)}
    return {"exit": proc.returncode, "error": ""}


def capture(argv):
    try:
        proc = subprocess.run(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=60, check=False)
    except (OSError, subprocess.TimeoutExpired):
        return ""
    return proc.stdout.decode("utf-8", "replace").strip()


def run_audit(binary, root, run_dir, base=None):
    argv = [binary, "audit", root, "--out", run_dir, "--quiet"]
    if base:
        argv.extend(["--base", base])
    os.makedirs(os.path.dirname(run_dir), exist_ok=True)
    return invoke(argv)


def run_side(binary, target, label_dir):
    run_dir = os.path.join(label_dir, "run")
    result = run_audit(binary, target["root"], run_dir, target.get("base"))
    report, problem = load_report(run_dir)
    if report is None:
        return {"exit": result["exit"], "error": result["error"] or problem}
    summary = summarize(report)
    summary["exit"] = result["exit"]
    summary["error"] = result["error"]
    cont = invoke([binary] + CONTINUE_ARGV + [run_dir])
    cont_report, cont_problem = load_report(run_dir)
    continued = {"exit": cont["exit"], "error": cont["error"] or cont_problem}
    if cont_report is not None:
        continued["findings"] = sorted(summarize(cont_report)["findings"])
    summary["continue"] = continued
    return summary


def compare(pre, cur):
    diffs = []
    if pre.get("error") or cur.get("error"):
        if pre.get("error") != cur.get("error") or pre.get("exit") != cur.get("exit"):
            diffs.append({"check": "run", "key": "*", "pre": canon(pre.get("error") or pre.get("exit")),
                          "current": canon(cur.get("error") or cur.get("exit"))})
        return diffs
    pre_keys, cur_keys = set(pre["findings"]), set(cur["findings"])
    for key in sorted(pre_keys - cur_keys):
        diffs.append({"check": "findings", "key": key, "pre": "present", "current": "absent"})
    for key in sorted(cur_keys - pre_keys):
        diffs.append({"check": "findings", "key": key, "pre": "absent", "current": "present"})
    for key in sorted(pre_keys & cur_keys):
        if pre["evidence"].get(key) != cur["evidence"].get(key):
            diffs.append({"check": "evidence", "key": key, "pre": pre["evidence"].get(key),
                          "current": cur["evidence"].get(key)})
    if pre["coverage"] != cur["coverage"]:
        diffs.append({"check": "coverage", "key": "*", "pre": pre["coverage"], "current": cur["coverage"]})
    pre_fp, cur_fp = set(pre["false_positives"]), set(cur["false_positives"])
    for key in sorted(pre_fp ^ cur_fp):
        diffs.append({"check": "false_positives", "key": key, "pre": key in pre_fp, "current": key in cur_fp})
    pre_gaps, cur_gaps = pre["failure_states"], cur["failure_states"]
    if pre["exit"] != cur["exit"]:
        diffs.append({"check": "failure_states", "key": "exit", "pre": pre["exit"], "current": cur["exit"]})
    for gap in sorted(set(pre_gaps) ^ set(cur_gaps)):
        diffs.append({"check": "failure_states", "key": gap, "pre": gap in pre_gaps, "current": gap in cur_gaps})
    pre_c, cur_c = pre.get("continue", {}), cur.get("continue", {})
    if pre_c != cur_c:
        diffs.append({"check": "continue", "key": "*", "pre": canon(pre_c), "current": canon(cur_c)})
    return diffs


def explained_for(diff, corpus, target, rows):
    for row in rows:
        if row["corpus"] != corpus or row["check"] != diff["check"]:
            continue
        if row["target"] not in (target, "*") or row["key"] not in (diff["key"], "*"):
            continue
        return row
    return None


def load_explained(path):
    if not path:
        return []
    with open(path, encoding="utf-8") as handle:
        document = json.load(handle)
    rows = document.get("explained", []) if isinstance(document, dict) else document
    for row in rows:
        for field in ("corpus", "target", "check", "key", "reason"):
            if not str(row.get(field, "")).strip():
                raise ValueError("explained row missing %s: %s" % (field, canon(row)))
        if row["check"] not in CHECKS:
            raise ValueError("explained row has unknown check: %s" % row["check"])
    return rows


def bench_targets(repo):
    base = os.path.join(repo, "bench", "corpora")
    targets = []
    for name in sorted(os.listdir(base)):
        path = os.path.join(base, name)
        if os.path.isdir(path):
            targets.append({"id": name, "root": path, "base": None})
    return targets


def bundle_targets(repo, work):
    fixtures = os.path.join(repo, "evals", "audit-bench", "fixtures")
    targets = []
    for name in sorted(os.listdir(fixtures)):
        if not name.endswith(".cases.json"):
            continue
        fixture = name[: -len(".cases.json")]
        with open(os.path.join(fixtures, name), encoding="utf-8") as handle:
            cases = json.load(handle).get("cases", [])
        clone = os.path.join(work, "audit-bench", fixture, "clone")
        for case in cases:
            targets.append({"id": "%s/%s" % (fixture, case["id"]), "bundle": os.path.join(fixtures, fixture + ".bundle"),
                            "clone": clone, "case": case["id"], "root": clone, "base": None})
    return targets


def prepare_case(target):
    clone = target["clone"]
    if not os.path.isdir(os.path.join(clone, ".git")):
        os.makedirs(os.path.dirname(clone), exist_ok=True)
        result = invoke(["git", "clone", "--quiet", target["bundle"], clone])
        if result["exit"] != 0:
            return "git clone failed: %s" % (result["error"] or result["exit"])
    result = invoke(["git", "-C", clone, "checkout", "--quiet", "--detach", target["case"]])
    if result["exit"] != 0:
        return "git checkout %s failed: %s" % (target["case"], result["error"] or result["exit"])
    proc = subprocess.run(["git", "-C", clone, "rev-parse", "--verify", "--quiet", "base^{commit}"],
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
    if proc.returncode != 0:
        return "base tag missing in bundle"
    target["base"] = proc.stdout.decode("utf-8").strip()
    return ""


def corpus_targets(corpus, repo, work):
    if corpus == "bench":
        return bench_targets(repo)
    if corpus == "audit-bench":
        return bundle_targets(repo, work)
    return [{"id": "qualification", "root": os.path.join(repo, "qualification"), "base": None}]


def run_corpus(corpus, binaries, repo, work, rows):
    summary = {"corpus": corpus, "targets": [], "differences": 0, "unexplained": 0}
    for target in corpus_targets(corpus, repo, work):
        entry = {"id": target["id"], "differences": []}
        problem = prepare_case(target) if target.get("bundle") else ""
        if problem:
            entry["error"] = problem
            entry["differences"].append({"check": "run", "key": "*", "pre": problem, "current": problem})
        else:
            sides = {}
            for label, binary in binaries:
                label_dir = os.path.join(work, corpus, target["id"].replace("/", "__"), label)
                sides[label] = run_side(binary, target, label_dir)
            entry["pre"] = sides["pre"]
            entry["current"] = sides["current"]
            entry["differences"] = compare(sides["pre"], sides["current"])
        for diff in entry["differences"]:
            match = explained_for(diff, corpus, target["id"], rows)
            diff["explained"] = match["reason"] if match else None
            summary["differences"] += 1
            if match is None:
                summary["unexplained"] += 1
        summary["targets"].append(entry)
    return summary


def self_check():
    failures = []
    pre = {"exit": 0, "findings": ["[\"a\",1,\"sec\"]"], "evidence": {"[\"a\",1,\"sec\"]": "d1"},
           "coverage": "c1", "false_positives": [], "failure_states": [], "continue": {"exit": 0}}
    if compare(pre, dict(pre)):
        failures.append("identical summaries must not differ")
    cur = dict(pre, findings=[], evidence={})
    kinds = sorted(diff["check"] for diff in compare(pre, cur))
    if kinds != ["findings"]:
        failures.append("missing finding must be one findings difference: %s" % kinds)
    cur = dict(pre, evidence={"[\"a\",1,\"sec\"]": "d2"})
    if [diff["check"] for diff in compare(pre, cur)] != ["evidence"]:
        failures.append("evidence change must be an evidence difference")
    cur = dict(pre, **{"continue": {"exit": 1}})
    if [diff["check"] for diff in compare(pre, cur)] != ["continue"]:
        failures.append("continue change must be a continue difference")
    rows = [{"corpus": "bench", "target": "*", "check": "coverage", "key": "*", "reason": "documented"}]
    if explained_for({"check": "coverage", "key": "*"}, "bench", "python", rows) is None:
        failures.append("wildcard explained row must match")
    if explained_for({"check": "findings", "key": "*"}, "bench", "python", rows) is not None:
        failures.append("explained row must not match another check")
    sample = summarize({"findings": [{"path": "x.rs", "lineRange": [3, 4], "lens": "sec",
                                      "disposition": "dismissed", "evidence": {"q": 1}}],
                        "gaps": [{"id": "gap-a"}]})
    if len(sample["false_positives"]) != 1 or sample["failure_states"] != ["gap-a"]:
        failures.append("summarize must read dismissed findings and gap ids")
    if failures:
        for line in failures:
            sys.stderr.write("FAIL %s\n" % line)
        return 1
    sys.stdout.write("audit parity self-check: all checks passed\n")
    return 0


def main(argv):
    parser = argparse.ArgumentParser(prog="audit_parity.py")
    parser.add_argument("--self-check", action="store_true")
    parser.add_argument("--pre", default="", help="legion binary built at pre-1.0")
    parser.add_argument("--current", default="", help="legion binary built at the lane head")
    parser.add_argument("--corpus", action="append", default=[], choices=CORPORA)
    parser.add_argument("--explained", default="", help="JSON file of {explained: [{corpus, target, check, key, reason}]}")
    parser.add_argument("--work-dir", default="")
    parser.add_argument("--out", default="")
    args = parser.parse_args(argv)
    if args.self_check:
        return self_check()
    if not args.pre or not args.current:
        sys.stderr.write("--pre and --current are required\n")
        return EXIT_ERROR
    for path in (args.pre, args.current):
        if not os.path.isfile(path):
            sys.stderr.write("binary not found: %s\n" % norm(path))
            return EXIT_ERROR
    try:
        rows = load_explained(args.explained)
    except (ValueError, OSError) as exc:
        sys.stderr.write("invalid explained file: %s\n" % exc)
        return EXIT_ERROR
    work = args.work_dir or tempfile.mkdtemp(prefix="audit-parity-")
    os.makedirs(work, exist_ok=True)
    binaries = [("pre", args.pre), ("current", args.current)]
    corpora = args.corpus or list(CORPORA)
    results = [run_corpus(name, binaries, REPO, work, rows) for name in corpora]
    unexplained = sum(item["unexplained"] for item in results)
    document = {"schema": SCHEMA, "work_dir": norm(work),
                "pre": {"binary": norm(args.pre), "version": capture([args.pre, "--version"])},
                "current": {"binary": norm(args.current), "version": capture([args.current, "--version"])},
                "corpora": results, "differences": sum(item["differences"] for item in results),
                "explained": sum(item["differences"] - item["unexplained"] for item in results),
                "unexplained": unexplained, "verdict": PASS if unexplained == 0 else FAIL}
    text = json.dumps(document, indent=2, sort_keys=True)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as handle:
            handle.write(text + "\n")
    sys.stdout.write(text + "\n")
    return EXIT_UNEXPLAINED if unexplained else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
