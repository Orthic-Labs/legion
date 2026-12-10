#!/usr/bin/env python3
"""python-lint tests (orthic V5 A01): the manifest is complete, and ruff's findings fail the check.

    python3 -I -m unittest discover -s tests/core -p test_python_lint.py

Each test builds a throwaway git repository holding the real script, a manifest and a few files, then runs
`scripts/lint/python_lint.py check` on it. The ruff cases need the pinned ruff installed
(`python3 -I scripts/lint/python_lint.py install`); without it they are skipped here, and the gate's own
`python-lint` check refuses to pass. No network, no build.
"""
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "lint" / "python_lint.py"
sys.path.insert(0, str(SCRIPT.parent))
import python_lint

RUFF = python_lint.ruff_path()
HAVE_RUFF = RUFF.is_file() and python_lint.ruff_version(RUFF) == f"ruff {python_lint.RUFF_VERSION}"
GIT_ENV = dict(GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@t", GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@t")
AUDIT_PARITY_95B = 'pre = {}\ncur = dict(pre, continue={"exit": 1})\n'


class PythonLintTests(unittest.TestCase):
    def setUp(self):
        self.repo = Path(tempfile.mkdtemp(prefix="lg-lint-"))
        self.addCleanup(shutil.rmtree, self.repo, True)
        self.env = {**os.environ, **GIT_ENV, "LEGION_TOOLS_HOME": str(python_lint.tools_home())}
        self.git("init", "-q", "-b", "main")
        self.write("scripts/lint/python_lint.py", SCRIPT.read_text(encoding="utf-8"))
        self.write("ok.py", "def f(x):\n    return x\n")
        self.write("bin/lg-tool", "#!/usr/bin/env python3\nprint('ok')\n")
        self.write("app.js", "console.log(1)\n")
        self.write("notes.txt", "#!/bin/sh\necho not python\n")
        self.manifest(["bin/lg-tool", "ok.py", "scripts/lint/python_lint.py"])

    def git(self, *a):
        subprocess.run(["git", *a], cwd=self.repo, env=self.env, check=True, capture_output=True)

    def write(self, rel, text):
        p = self.repo / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")
        self.git("add", rel)

    def manifest(self, lines):
        self.write(python_lint.MANIFEST_NAME, "# test manifest\n" + "".join(f"{l}\n" for l in lines))

    def errors(self):
        return python_lint.manifest_errors(self.repo)[2]

    def check(self):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), "check", "--root", str(self.repo)],
                              env=self.env, capture_output=True, text=True)

    def test_a_complete_manifest_has_no_errors(self):
        self.assertEqual(self.errors(), [])

    def test_a_new_py_file_missing_from_the_manifest_fails(self):
        self.write("tools/new.py", "x = 1\n")
        self.assertEqual(self.errors(), [f"not in {python_lint.MANIFEST_NAME}: tools/new.py (a tracked Python "
                                         "file; add it, or exclude it with a reason)"])

    def test_a_new_extensionless_script_with_a_python_shebang_missing_from_the_manifest_fails(self):
        self.write("bin/lg-new", "#!/usr/bin/env python3\nprint(1)\n")
        self.assertTrue(any("bin/lg-new" in e for e in self.errors()), self.errors())

    def test_a_manifest_line_for_an_untracked_or_non_python_file_fails(self):
        self.manifest(["bin/lg-tool", "ok.py", "scripts/lint/python_lint.py", "gone.py", "notes.txt"])
        errs = self.errors()
        self.assertTrue(any("untracked file: gone.py" in e for e in errs), errs)
        self.assertTrue(any("not Python" in e and "notes.txt" in e for e in errs), errs)

    def test_an_exclusion_without_a_reason_fails_and_one_with_a_reason_counts_as_listed(self):
        self.write("fixture.py", "this is not python\n")
        self.manifest(["bin/lg-tool", "ok.py", "scripts/lint/python_lint.py", "exclude fixture.py"])
        self.assertTrue(any("needs ` -- <reason>`" in e for e in self.errors()), self.errors())
        self.manifest(["bin/lg-tool", "ok.py", "scripts/lint/python_lint.py",
                       "exclude fixture.py -- a corpus fixture"])
        self.assertEqual(self.errors(), [])

    def test_the_manifest_fails_the_check_even_when_ruff_is_absent(self):
        self.write("tools/new.py", "x = 1\n")
        env = {**self.env, "LEGION_TOOLS_HOME": str(self.repo / "no-tools")}
        r = subprocess.run([sys.executable, "-I", str(SCRIPT), "check", "--root", str(self.repo)],
                           env=env, capture_output=True, text=True)
        self.assertEqual(r.returncode, 1)
        self.assertIn("not in scripts/lint/python-files.txt: tools/new.py", r.stderr)
        self.assertIn("is not installed", r.stderr)

    def test_legions_own_manifest_matches_its_tree(self):
        self.assertEqual(python_lint.manifest_errors(ROOT)[2], [])

    @unittest.skipUnless(HAVE_RUFF, "the pinned ruff is not installed; the gate's python-lint check refuses")
    def test_the_clean_tree_passes_and_reports_javascript_as_a_gap(self):
        r = self.check()
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertIn("python-lint: GAP javascript: 1 tracked JavaScript files are not linted", r.stdout)
        self.assertIn("This is not a pass.", r.stdout)
        self.assertIn("python-lint: python pass", r.stdout)

    @unittest.skipUnless(HAVE_RUFF, "the pinned ruff is not installed; the gate's python-lint check refuses")
    def test_a_seeded_undefined_name_fails(self):
        self.write("ok.py", "def f(x):\n    return undefined_name\n")
        r = self.check()
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        self.assertIn("ok.py:2:12: F821 Undefined name `undefined_name`", r.stdout)

    @unittest.skipUnless(HAVE_RUFF, "the pinned ruff is not installed; the gate's python-lint check refuses")
    def test_an_undefined_name_in_an_extensionless_script_fails(self):
        self.write("bin/lg-tool", "#!/usr/bin/env python3\nprint(missing)\n")
        r = self.check()
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        self.assertIn(os.path.join("bin", "lg-tool") + ":2:7: F821", r.stdout)

    @unittest.skipUnless(HAVE_RUFF, "the pinned ruff is not installed; the gate's python-lint check refuses")
    def test_the_audit_parity_parse_error_of_95b435759_fails(self):
        self.write("ok.py", AUDIT_PARITY_95B)
        r = self.check()
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        self.assertIn("ok.py:2:17: invalid-syntax", r.stdout)

    def test_another_ruff_version_is_refused(self):
        fake = self.repo / "tools" / f"ruff-{python_lint.RUFF_VERSION}" / ("Scripts" if os.name == "nt" else "bin")
        fake.mkdir(parents=True)
        exe = fake / ("ruff.exe" if os.name == "nt" else "ruff")
        exe.write_text("#!/bin/sh\necho ruff 0.0.1\n")
        exe.chmod(0o755)
        env = {**self.env, "LEGION_TOOLS_HOME": str(self.repo / "tools")}
        r = subprocess.run([sys.executable, "-I", str(SCRIPT), "check", "--root", str(self.repo)],
                           env=env, capture_output=True, text=True)
        self.assertEqual(r.returncode, 1, r.stderr)
        self.assertNotIn("Traceback", r.stderr)
        self.assertIn("not ruff 0.17.6", r.stderr)
        if os.name != "nt":
            self.assertIn("reports ruff 0.0.1, not ruff 0.17.6", r.stderr)

    def test_a_ruff_that_cannot_run_is_refused_without_a_traceback(self):
        fake = self.repo / "tools" / f"ruff-{python_lint.RUFF_VERSION}" / ("Scripts" if os.name == "nt" else "bin")
        fake.mkdir(parents=True)
        exe = fake / ("ruff.exe" if os.name == "nt" else "ruff")
        exe.write_bytes(b"not a program")
        exe.chmod(0o755)
        env = {**self.env, "LEGION_TOOLS_HOME": str(self.repo / "tools")}
        r = subprocess.run([sys.executable, "-I", str(SCRIPT), "check", "--root", str(self.repo)],
                           env=env, capture_output=True, text=True)
        self.assertEqual(r.returncode, 1, r.stderr)
        self.assertNotIn("Traceback", r.stderr)
        self.assertIn("reports an error when run", r.stderr)


if __name__ == "__main__":
    unittest.main()
