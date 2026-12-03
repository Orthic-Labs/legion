#!/usr/bin/env python3
import argparse
import csv
import os
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
LEDGER = os.path.join(REPO, "docs", "legion-1.0", "MIGRATION-LEDGER.csv")
LAST = "engine/bins/legion-hook/"

HOOK = """#!/bin/sh
root="$(git rev-parse --show-toplevel)"
if [ -z "$LEGION_LANE" ]; then
  echo "legion ledger: set LEGION_LANE to the lane this commit belongs to (L00-L14 or INT)" >&2
  exit 1
fi
for py in "py -3" python python3; do
  if $py -c "" >/dev/null 2>&1; then
    exec $py -I "$root/contracts/tools/check_ledger.py" --staged --lane "$LEGION_LANE"
  fi
done
echo "legion ledger: no Python interpreter found" >&2
exit 1
"""


def git(*args):
    r = subprocess.run(["git", "-C", REPO, *args], capture_output=True, check=True)
    return r.stdout.decode("utf-8")


def load():
    with open(LEDGER, newline="", encoding="utf-8") as f:
        return list(csv.DictReader(f))


def owned(rows, lane):
    add, remove, change = set(), set(), set()
    for r in rows:
        if r["lane"] != lane:
            continue
        a = r["action"]
        if a in ("create", "generate"):
            add.add(r["path"])
            change.add(r["path"])
        elif a == "edit":
            change.add(r["path"])
        elif a == "delete":
            remove.add(r["path"])
        elif a == "move":
            remove.add(r["path"])
            add.add(r["dest"])
            change.add(r["dest"])
    return add, remove, change


def changes(args):
    out = git(*args, "--name-status", "--no-renames", "-z")
    parts = [p for p in out.split("\0") if p]
    return list(zip(parts[0::2], parts[1::2]))


def check_lane(rows, lane, items):
    add, remove, change = owned(rows, lane)
    errors = []
    for status, path in items:
        kind = status[0]
        if kind == "A" and path not in add:
            errors.append(f"{lane} may not add {path}")
        elif kind == "D" and path not in remove:
            errors.append(f"{lane} may not delete {path}")
        elif kind in ("M", "T") and path not in change:
            errors.append(f"{lane} may not edit {path}")
        elif kind not in ("A", "D", "M", "T"):
            errors.append(f"unexpected change {status} {path}")
    return errors


def check_final(rows, head, defer_last):
    tree = set(p for p in git("ls-tree", "-r", "-z", "--name-only", head).split("\0") if p)
    expected, errors = set(), []
    for r in rows:
        p, a = r["path"], r["action"]
        late = defer_last and p.startswith(LAST) and a == "delete"
        if a in ("keep", "edit", "create", "generate") or late:
            expected.add(p)
            if p not in tree:
                errors.append(f"missing ({a}): {p}")
        elif a == "delete":
            if p in tree:
                errors.append(f"still present (delete): {p}")
        elif a == "move":
            expected.add(r["dest"])
            if p in tree:
                errors.append(f"source still present (move): {p}")
            if r["dest"] not in tree:
                errors.append(f"destination missing (move): {r['dest']}")
    errors += [f"outside the ledger: {p}" for p in sorted(tree - expected)]
    return errors


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--lane")
    ap.add_argument("--head", default="HEAD")
    ap.add_argument("--base")
    ap.add_argument("--staged", action="store_true")
    ap.add_argument("--final", action="store_true")
    ap.add_argument("--defer-hook-delete", action="store_true")
    ap.add_argument("--print-hook", action="store_true")
    a = ap.parse_args()
    if a.print_hook:
        sys.stdout.write(HOOK)
        return
    rows = load()
    lanes = {r["lane"] for r in rows}
    if a.base:
        r = subprocess.run(["git", "-C", REPO, "merge-base", "--is-ancestor", a.base, a.head])
        if r.returncode != 0:
            sys.exit(f"{a.base} is not an ancestor of {a.head}")
    if a.final:
        errors = check_final(rows, a.head, a.defer_hook_delete)
    else:
        if a.lane not in lanes:
            sys.exit(f"unknown lane: {a.lane}")
        if a.staged:
            items = changes(["diff", "--cached"])
        else:
            items = changes(["diff-tree", "--no-commit-id", "-r", a.head])
        if not items:
            sys.exit("nothing to check")
        errors = check_lane(rows, a.lane, items)
    if errors:
        sys.exit("\n".join(errors[:60]) + f"\n{len(errors)} ledger error(s)")
    print("ledger ok")


if __name__ == "__main__":
    main()
