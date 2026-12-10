#!/usr/bin/env python3
"""Legion's Python lint (orthic V5, row A01): parse errors and undefined names, over every tracked Python file.

    python3 -I scripts/lint/python_lint.py install   # once per machine: the pinned ruff, hash-checked by pip
    python3 -I scripts/lint/python_lint.py check     # the Class A check (gate.json `python-lint`, CI)

`check` fails when:
- a tracked Python file (a `.py` name, or a first line that is a python shebang) is missing from the manifest
  `scripts/lint/python-files.txt`, or the manifest names a file that is not tracked or not Python; a new
  script cannot slip out of scope, and nothing is excluded without a written reason;
- the pinned ruff is not installed, or reports another version;
- ruff finds a parse error or one of F821, F822, F823 in a listed file.

JavaScript is not linted here. That is reported as a gap on every run, never as a pass.
"""
import hashlib
import os
import re
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
RUFF_VERSION = "0.17.6"
REQUIREMENTS = HERE / "ruff.requirements.txt"
MANIFEST_NAME = "scripts/lint/python-files.txt"
RULES = "F821,F822,F823"
SHEBANG = re.compile(rb"#!.*\bpython[0-9.]*\b")
JS_SUFFIXES = (".js", ".mjs", ".cjs")
GAP = ("GAP javascript: {n} tracked JavaScript files are not linted. ESLint no-undef waits for a pinned ESLint "
       "in the B02 bootstrap (orthic V5 A01). This is not a pass.")


def tools_home():
    return Path(os.environ.get("LEGION_TOOLS_HOME") or Path.home() / ".legion" / "tools")


def venv_dir():
    return tools_home() / f"ruff-{RUFF_VERSION}"


def ruff_path():
    v = venv_dir()
    return v / "Scripts" / "ruff.exe" if os.name == "nt" else v / "bin" / "ruff"


def git_files(root):
    out = subprocess.run(["git", "ls-files", "-z"], cwd=root, capture_output=True, check=True).stdout
    return [p for p in out.decode("utf-8").split("\0") if p]


def is_python(root, rel):
    if rel.endswith(".py"):
        return True
    path = Path(root, rel)
    if path.is_symlink() or not path.is_file():
        return False
    with open(path, "rb") as f:
        return bool(SHEBANG.match(f.readline(256)))


def read_manifest(root):
    """Return (lint, exclude, errors). An exclusion line is `exclude <path> -- <reason>`."""
    lint, exclude, errors = [], {}, []
    path = Path(root, MANIFEST_NAME)
    if not path.is_file():
        return lint, exclude, [f"{MANIFEST_NAME}: missing"]
    for n, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("exclude "):
            rel, sep, reason = line[len("exclude "):].partition(" -- ")
            if not sep or not reason.strip():
                errors.append(f"{MANIFEST_NAME}:{n}: an exclusion needs ` -- <reason>`: {line}")
                continue
            exclude[rel.strip()] = reason.strip()
        else:
            lint.append(line)
    seen = set()
    for rel in lint + list(exclude):
        if rel in seen:
            errors.append(f"{MANIFEST_NAME}: listed twice: {rel}")
        seen.add(rel)
    return lint, exclude, errors


def manifest_errors(root):
    lint, exclude, errors = read_manifest(root)
    tracked = set(git_files(root))
    python = {rel for rel in tracked if is_python(root, rel)}
    listed = set(lint) | set(exclude)
    for rel in sorted(python - listed):
        errors.append(f"not in {MANIFEST_NAME}: {rel} (a tracked Python file; add it, or exclude it with a reason)")
    for rel in sorted(listed - tracked):
        errors.append(f"{MANIFEST_NAME} names an untracked file: {rel}")
    for rel in sorted((listed & tracked) - python):
        errors.append(f"{MANIFEST_NAME} names a file that is not Python (no .py name, no python shebang): {rel}")
    return lint, exclude, errors


def ruff_version(ruff):
    try:
        out = subprocess.run([str(ruff), "--version"], capture_output=True, text=True)
    except OSError as e:
        return f"an error when run ({e.__class__.__name__}: {e.strerror or e})"
    return out.stdout.strip() if out.returncode == 0 else ""


def cmd_check(root):
    lint, exclude, errors = manifest_errors(root)
    for e in errors:
        print(f"python-lint: {e}", file=sys.stderr)
    ruff = ruff_path()
    if not ruff.is_file():
        print(f"python-lint: the pinned ruff {RUFF_VERSION} is not installed at {ruff}. "
              f"Run: python3 -I scripts/lint/python_lint.py install", file=sys.stderr)
        return 1
    got = ruff_version(ruff)
    if got != f"ruff {RUFF_VERSION}":
        print(f"python-lint: {ruff} reports {got or 'nothing'}, not ruff {RUFF_VERSION}. Reinstall it.", file=sys.stderr)
        return 1
    failed = bool(errors)
    if lint:
        res = subprocess.run([str(ruff), "check", "--isolated", "--no-cache", "--select", RULES,
                              "--output-format", "concise", "--", *lint], cwd=root)
        failed = failed or res.returncode != 0
    js = sum(1 for rel in git_files(root) if rel.endswith(JS_SUFFIXES))
    print(f"python-lint: {len(lint)} files linted with ruff {RUFF_VERSION} ({RULES} and parse errors); "
          f"{len(exclude)} excluded with a reason; manifest {'FAILED' if errors else 'complete'}")
    for rel, reason in sorted(exclude.items()):
        print(f"python-lint: excluded {rel}: {reason}")
    print(f"python-lint: {GAP.format(n=js)}")
    if failed:
        print("python-lint: FAILED", file=sys.stderr)
        return 1
    print("python-lint: python pass")
    return 0


def cmd_install():
    venv = venv_dir()
    ruff = ruff_path()
    if ruff.is_file() and ruff_version(ruff) == f"ruff {RUFF_VERSION}":
        print(f"python-lint: ruff {RUFF_VERSION} already installed at {ruff}")
        return 0
    venv.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run([sys.executable, "-m", "venv", "--clear", str(venv)], check=True)
    py = venv / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
    subprocess.run([str(py), "-m", "pip", "install", "--quiet", "--disable-pip-version-check", "--require-hashes",
                    "--only-binary", ":all:", "--no-deps", "-r", str(REQUIREMENTS)], check=True)
    got = ruff_version(ruff)
    if got != f"ruff {RUFF_VERSION}":
        print(f"python-lint: installed ruff reports {got or 'nothing'}, not ruff {RUFF_VERSION}", file=sys.stderr)
        return 1
    digest = hashlib.sha256(ruff.read_bytes()).hexdigest()
    print(f"python-lint: installed ruff {RUFF_VERSION} at {ruff} (wheel hash checked by pip; binary sha256 {digest})")
    return 0


def main(argv):
    if len(argv) >= 1 and argv[0] == "install":
        return cmd_install()
    if len(argv) >= 1 and argv[0] == "check":
        root = argv[2] if len(argv) >= 3 and argv[1] == "--root" else "."
        return cmd_check(Path(root).resolve())
    print(__doc__.strip(), file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
