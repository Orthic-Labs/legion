#!/usr/bin/env python3
"""Frozen paths, Class A (orthic V5 A09): the frozen history and policy files hold their recorded content.

    python3 -I scripts/frozen/frozen_paths.py check    # gate.json `frozen-paths`, and CI
    python3 -I scripts/frozen/frozen_paths.py record   # after an authorised change: rewrites frozen-paths.lock

`frozen-paths.json` lists the frozen paths. For every tracked file under a `history` or `policy` entry,
`frozen-paths.lock` records its git blob id (the lock itself is the one policy file it does not record).
`check` fails when such a file differs from its line, is missing from the lock (added, or renamed in), or
has a line but is no longer tracked (deleted, or renamed away). It also fails when either JSON file does not
parse or an authorisation lacks a field. `generated` entries are checked by `adapters/generate.py --check`.

`record` writes the lock from the index and refuses unless each path that changed is covered by a current
owner authorisation in `frozen-authorisations.json`. That authorisation's `where` goes on the path's line.
`check` then also requires that every line citing an authorisation cites one that exists and covers it.
The edit guard and the shell gate refuse edits to the same paths by the same rules (core/lib/checks.py).
"""
import json
import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "core" / "lib"))
import checks  # noqa: E402
import lg  # noqa: E402

LOCK = "frozen-paths.lock"
KINDS = ("history", "policy", "generated")
CONTENT_KINDS = ("history", "policy")


class Bad(Exception):
    pass


def load(root, name):
    path = Path(root, name)
    if not path.is_file():
        raise Bad("%s: missing" % name)
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except ValueError as e:
        raise Bad("%s: does not parse (%s)" % (name, e))
    if not isinstance(data, dict):
        raise Bad("%s: not an object" % name)
    return data


def validate(root):
    errors = []
    rules = load(root, checks.FROZEN_LIST).get("frozen")
    if not isinstance(rules, list) or not rules:
        raise Bad("%s: no `frozen` list" % checks.FROZEN_LIST)
    for n, r in enumerate(rules):
        if not isinstance(r, dict) or not r.get("path") or not r.get("why") or r.get("kind") not in KINDS:
            errors.append("%s: entry %d needs path, why and kind (%s)" % (checks.FROZEN_LIST, n, "|".join(KINDS)))
        elif not isinstance(r.get("except", []), list):
            errors.append("%s: entry %d: except must be a list of globs" % (checks.FROZEN_LIST, n))
    auths = load(root, checks.FROZEN_AUTH).get("authorisations")
    if not isinstance(auths, list):
        raise Bad("%s: no `authorisations` list" % checks.FROZEN_AUTH)
    for n, a in enumerate(auths):
        missing = [k for k in checks.FROZEN_AUTH_FIELDS if not (isinstance(a, dict) and a.get(k))]
        if missing:
            errors.append("%s: authorisation %d lacks %s" % (checks.FROZEN_AUTH, n, ", ".join(missing)))
        elif not isinstance(a["paths"], list) or not all(isinstance(p, str) for p in a["paths"]):
            errors.append("%s: authorisation %d: paths must be a list of globs" % (checks.FROZEN_AUTH, n))
    return rules, auths, errors


def index_blobs(root):
    out = subprocess.run(["git", "ls-files", "-s", "-z"], cwd=root, capture_output=True, check=True).stdout
    blobs = {}
    for rec in out.decode("utf-8").split("\0"):
        if rec:
            meta, path = rec.split("\t", 1)
            blobs[path] = meta.split()[1]
    return blobs


def content_paths(root, rules, blobs):
    want = {}
    for path, blob in blobs.items():
        if path == LOCK:
            continue
        for r in rules:
            if isinstance(r, dict) and r.get("kind") in CONTENT_KINDS and checks.frozen_rule_covers(r, path):
                want[path] = blob
                break
    return want


def read_lock(root):
    path = Path(root, LOCK)
    lines = {}
    if not path.is_file():
        return lines
    for raw in path.read_text(encoding="utf-8").splitlines():
        if not raw or raw.startswith("#"):
            continue
        parts = raw.split("\t")
        lines[parts[1]] = (parts[0], parts[2] if len(parts) > 2 else "")
    return lines


def differences(want, lock):
    changed = sorted(p for p in want if p in lock and lock[p][0] != want[p])
    added = sorted(p for p in want if p not in lock)
    removed = sorted(p for p in lock if p not in want)
    return changed, added, removed


def cmd_check(root):
    try:
        rules, auths, errors = validate(root)
    except Bad as e:
        print("frozen-paths: %s" % e, file=sys.stderr)
        return 1
    if not Path(root, LOCK).is_file():
        print("frozen-paths: %s: missing; run: python3 -I scripts/frozen/frozen_paths.py record" % LOCK,
              file=sys.stderr)
        return 1
    want = content_paths(root, rules, index_blobs(root))
    lock = read_lock(root)
    changed, added, removed = differences(want, lock)
    for label, paths in (("changed", changed), ("not recorded (added, or renamed in)", added),
                         ("recorded but not tracked (deleted, or renamed away)", removed)):
        for p in paths:
            errors.append("%s %s. Restore it, or record the owner's authorisation in %s and run "
                          "`python3 -I scripts/frozen/frozen_paths.py record`" % (p, label, checks.FROZEN_AUTH))
    wheres = {a.get("where"): a for a in auths if isinstance(a, dict)}
    for p, (_blob, where) in sorted(lock.items()):
        if where and (where not in wheres or not any(lg._glob_match(p, g) for g in wheres[where].get("paths") or [])):
            errors.append("%s: %s cites the authorisation %s, which is not in %s or does not cover it"
                          % (LOCK, p, where, checks.FROZEN_AUTH))
    for e in errors:
        print("frozen-paths: %s" % e, file=sys.stderr)
    if errors:
        print("frozen-paths: FAILED", file=sys.stderr)
        return 1
    print("frozen-paths: %d frozen files hold their recorded content; %d authorisation(s) on record"
          % (len(want), len(auths)))
    return 0


def cmd_record(root):
    try:
        rules, _auths, errors = validate(root)
    except Bad as e:
        print("frozen-paths: %s" % e, file=sys.stderr)
        return 1
    if errors:
        for e in errors:
            print("frozen-paths: %s" % e, file=sys.stderr)
        return 1
    want = content_paths(root, rules, index_blobs(root))
    lock = read_lock(root)
    first = not Path(root, LOCK).is_file()
    changed, added, removed = differences(want, lock)
    cited = {}
    refused = []
    if not first:
        for p in changed + added + removed:
            auth = checks.frozen_authorisation(p, str(root))
            if auth is None:
                refused.append(p)
            else:
                cited[p] = auth["where"]
    if refused:
        for p in refused:
            print("frozen-paths: refused: %s changed with no current authorisation in %s" % (p, checks.FROZEN_AUTH),
                  file=sys.stderr)
        return 1
    out = ["# The recorded content of every frozen history and policy file (orthic V5 A09): git blob id, path,",
           "# and the authorisation it was last changed under. Written only by scripts/frozen/frozen_paths.py record."]
    for p in sorted(want):
        where = cited.get(p, lock.get(p, ("", ""))[1])
        out.append("\t".join([want[p], p] + ([where] if where else [])))
    Path(root, LOCK).write_text("\n".join(out) + "\n", encoding="utf-8")
    print("frozen-paths: recorded %d files%s" % (len(want), "" if first else
          "; %d changed under an authorisation" % len(cited)))
    return 0


def main(argv):
    root = Path(argv[2] if len(argv) >= 3 and argv[1] == "--root" else ".").resolve()
    if argv[:1] == ["check"]:
        return cmd_check(root)
    if argv[:1] == ["record"]:
        return cmd_record(root)
    print(__doc__.strip(), file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
