"""End-to-end journey: package the library, install it the way the suite does, and have a built
`membrane` ingest and serve it. Linux and macOS (a throwaway HOME). Run:

    python3 -I skill-library/tools/journey.py --membrane "$CARGO_TARGET_DIR/release/membrane"
"""
import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import package as P


def suite_tools(home):
    if sys.platform == "darwin":
        base = os.path.join(home, "Library", "Application Support")
    else:
        base = os.path.join(home, ".local", "share")
    return os.path.join(base, "Orthic Labs", "shared", "tools", P.KIND)


def run(membrane, home, *args):
    env = {k: v for k, v in os.environ.items() if not k.startswith("XDG_")}
    env["HOME"] = home
    r = subprocess.run([membrane, "memory"] + list(args), env=env, cwd=home, capture_output=True, text=True, timeout=120)
    return r.returncode, r.stdout, r.stderr


def last_json(text):
    for line in reversed(text.strip().splitlines()):
        try:
            value = json.loads(line)
        except ValueError:
            continue
        if isinstance(value, dict) and "event" not in value:
            return value
    return {}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--membrane", required=True)
    a = ap.parse_args()
    membrane = os.path.abspath(a.membrane)
    root = os.path.dirname(HERE)
    manifest, data, members, _ = P.build(root)
    version = manifest["package"]["version"]
    failures = []

    def check(ok, what):
        sys.stdout.write("%s %s\n" % ("ok  " if ok else "FAIL", what))
        if not ok:
            failures.append(what)

    home = tempfile.mkdtemp(prefix="skill-library-journey-")
    try:
        tools = suite_tools(home)
        P.write_tree(os.path.join(tools, version), members)
        shutil.copytree(os.path.join(tools, version), os.path.join(tools, "current"))
        current = os.path.join(tools, "current")

        code, out, err = run(membrane, home, "ingest-skills")
        report = last_json(out)
        check(code == 0 and report.get("source") == "library", "ingest-skills reads the installed library with no flags")
        check(report.get("skills_ingested") == len(manifest["skills"]) and report.get("skills_refused") == [],
              "every skill in the manifest is ingested (%s)" % report.get("skills_ingested"))
        check(report.get("manifest_sha256") == hashlib.sha256(data).hexdigest(), "the ingest names the manifest it read by digest")

        first = manifest["skills"][0]
        skill_md = os.path.join(current, *first["path"].split("/"), "SKILL.md")
        with open(skill_md, "rb") as f:
            want = f.read()
        code, out, err = run(membrane, home, "skill-read", first["id"])
        check(code == 0 and out.encode("utf-8") == want and last_json(err).get("source") == "library",
              "skill-read %s returns the installed text, source library" % first["id"])

        with open(skill_md, "ab") as f:
            f.write(b"\nAn edit made after the manifest was sealed.\n")
        code, out, err = run(membrane, home, "ingest-skills")
        check(first["id"] in last_json(out).get("skills_refused", []), "a skill whose text no longer matches its digest is refused")
        code, out, err = run(membrane, home, "skill-read", first["id"])
        check(code == 0 and out.encode("utf-8") == want and last_json(err).get("source") == "engine",
              "the engine store still serves the last verified text of that skill")

        shutil.rmtree(current)
        second = manifest["skills"][1]
        code, out, err = run(membrane, home, "skill-read", second["id"])
        check(code == 0 and last_json(err).get("source") == "engine" and len(out) > 0,
              "with the library removed, skill-read serves %s from the engine store" % second["id"])
        code, out, err = run(membrane, home, "skill-read", "no-such-skill")
        check(code != 0, "an unknown skill is an error, not empty text")
    finally:
        shutil.rmtree(home, ignore_errors=True)
    sys.stdout.write("%d failure(s)\n" % len(failures))
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
