#!/usr/bin/env python3
"""lg-evidence (orthic V5, row E06): write a submission's evidence block from the gate's own JSON.

    python3 -I scripts/board/lg_evidence.py --gate-json run.json --commit <sha> --gate <gate binary> \
        --gate-source <gate source commit> --task "<task>" [--ci-run <id> --ci-conclusion <conclusion>] [--failed]

It refuses (exit 2, nothing written) when:
- the gate's `commit` is not the commit being submitted (both resolved to full SHAs);
- any field it reports is missing from the gate's output, or the gate binary cannot be read;
- the gate's `final` is not `pass`. With `--failed` a failed run is written, headed as a failure, and a
  passing run is refused instead.

The block names the gate binary's SHA-256, gives every time in IST with UTC in brackets (O10), lists each
check and each job step with its status, says what was cached and what was not run, and lists what is
unresolved. It posts nothing: the lane posts its output.
"""
import argparse
import hashlib
import json
import subprocess
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

IST = timezone(timedelta(hours=5, minutes=30), "IST")
STAGES = ("check", "b", "build")


class Refused(Exception):
    pass


def stamp(epoch):
    t = datetime.fromtimestamp(epoch, timezone.utc)
    return "%s IST (%s UTC)" % (t.astimezone(IST).strftime("%d %b %H:%M"), t.strftime("%H:%M"))


def need(obj, path):
    cur = obj
    for key in path.split("."):
        if not isinstance(cur, dict) or key not in cur or cur[key] is None:
            raise Refused("the gate's output has no `%s`" % path)
        cur = cur[key]
    return cur


def full_sha(repo, rev):
    r = subprocess.run(["git", "rev-parse", "--verify", "--quiet", rev + "^{commit}"], cwd=repo,
                       capture_output=True, text=True)
    if r.returncode != 0:
        raise Refused("`%s` is not a commit in %s" % (rev, repo))
    return r.stdout.strip()


def gate_digest(path):
    p = Path(path)
    if not p.is_file():
        raise Refused("the gate binary %s cannot be read" % path)
    return hashlib.sha256(p.read_bytes()).hexdigest()


def render(a, now=None):
    data = json.loads(Path(a.gate_json).read_text(encoding="utf-8"))
    commit = full_sha(a.repo, a.commit)
    ran = full_sha(a.repo, need(data, "commit"))
    if ran != commit:
        raise Refused("the gate ran %s, not the submitted commit %s" % (ran, commit))
    final = need(data, "final")
    if a.failed and final == "pass":
        raise Refused("--failed was given but the gate's final is pass")
    if not a.failed and final != "pass":
        raise Refused("the gate's final is %s, not pass; use --failed to report a failure as a failure" % final)
    to = need(data, "to")
    counts = need(data, "class_a.counts")
    for k in ("ran", "cached", "failed", "total"):
        need(data, "class_a.counts." + k)
    checks = need(data, "class_a.checks")
    for c in checks:
        for k in ("id", "status"):
            if k not in c:
                raise Refused("a Class A check has no `%s`" % k)
    results = need(data, "results")
    for j in results:
        for k in ("id", "outcome", "started", "ended", "steps"):
            if j.get(k) is None:
                raise Refused("a gate job has no `%s`" % k)
        for s in j["steps"]:
            for k in ("cmd", "status"):
                if k not in s:
                    raise Refused("a step of job %s has no `%s`" % (j["id"], k))
    digest = gate_digest(a.gate)
    now = now if now is not None else datetime.now(timezone.utc).timestamp()

    head = "FAILED" if final != "pass" else "pass"
    out = ["**Evidence (lg-evidence), written %s. Gate result: %s.**" % (stamp(now), head), ""]
    out.append("- **Task:** %s" % a.task)
    out.append("- **Source commit:** `%s`" % commit)
    out.append("- **Gate:** binary SHA-256 `%s`, built from `%s`; steps from %s; run to `%s`."
               % (digest, a.gate_source, data.get("steps_from", "not stated"), to))
    if a.ci_run:
        out.append("- **CI:** run %s, %s." % (a.ci_run, a.ci_conclusion or "conclusion not given"))
    out.append("")
    out.append("**Class A:** %s. %d of %d ran, %d cached, %d failed%s."
               % (need(data, "class_a.status"), counts["ran"], counts["total"], counts["cached"], counts["failed"],
                  ", %.1f s" % data["class_a"]["seconds"] if "seconds" in data["class_a"] else ""))
    for c in checks:
        extra = []
        if c.get("seconds") is not None:
            extra.append("%.1f s" % c["seconds"])
        if c.get("why"):
            extra.append(c["why"])
        out.append("- `%s`: %s%s" % (c["id"], c["status"], " (%s)" % ", ".join(extra) if extra else ""))
    out.append("")
    if results:
        for j in results:
            compiled = sum((s.get("cache") or {}).get("compiled", 0) for s in j["steps"])
            out.append("**Job `%s`:** %s, %s to %s, %.1f s, %d crates compiled."
                       % (j["id"], j["outcome"], stamp(j["started"]), stamp(j["ended"]), j["ended"] - j["started"],
                          compiled))
            for s in j["steps"]:
                cache = s.get("cache") or {}
                note = " (compiled %s, reused %s)" % (cache.get("compiled"), cache.get("reused")) if cache else ""
                out.append("- %s: `%s`%s" % (s["status"], s["cmd"], note))
            out.append("")
    skipped = ["`%s` cached: its result is reused from an earlier run on the same inputs" % c["id"]
               for c in checks if c["status"] == "cached"]
    if to in STAGES:
        skipped += ["stage `%s` not run (the run stopped at `%s`)" % (s, to) for s in STAGES[STAGES.index(to) + 1:]]
    out.append("**Skipped or not run:** " + ("; ".join(skipped) if skipped else "nothing") + ".")
    unresolved = list(a.unresolved or [])
    if not a.ci_run:
        unresolved.append("no CI run is named")
    out.append("**Unresolved:** " + ("; ".join(unresolved) if unresolved else "nothing") + ".")
    return "\n".join(out) + "\n"


def main(argv=None):
    ap = argparse.ArgumentParser(prog="lg-evidence", description="Write a submission's evidence from gate JSON.")
    ap.add_argument("--gate-json", required=True)
    ap.add_argument("--commit", required=True)
    ap.add_argument("--gate", required=True, help="the gate binary that ran, to name its SHA-256")
    ap.add_argument("--gate-source", required=True, help="the commit the gate binary was built from")
    ap.add_argument("--task", required=True)
    ap.add_argument("--repo", default=".")
    ap.add_argument("--ci-run")
    ap.add_argument("--ci-conclusion")
    ap.add_argument("--unresolved", action="append")
    ap.add_argument("--failed", action="store_true")
    a = ap.parse_args(argv)
    try:
        sys.stdout.write(render(a))
    except (Refused, OSError, ValueError) as e:
        sys.stderr.write("lg-evidence: refused: %s\n" % e)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
