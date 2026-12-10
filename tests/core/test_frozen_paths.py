#!/usr/bin/env python3
"""frozen-paths Class A tests (orthic V5 A09): frozen files hold their recorded content.

    python3 -I -m unittest discover -s tests/core -p test_frozen_paths.py

Each test builds a throwaway git repository with a frozen list, an authorisations file and a recorded lock,
then runs the real `scripts/frozen/frozen_paths.py`. No network, no build.
"""
import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "frozen" / "frozen_paths.py"
GIT_ENV = dict(GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@t", GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@t")
AUTH = {"paths": ["docs/provenance/old.md"], "by": "Adrian", "words": "Fix the typo in old.md.",
        "where": "https://github.com/bogusyogi/orthic/issues/36#issuecomment-1", "until": "2999-12-31"}


class FrozenPathsCheckTests(unittest.TestCase):
    def setUp(self):
        self.repo = Path(tempfile.mkdtemp(prefix="lg-frozen-"))
        self.addCleanup(shutil.rmtree, self.repo, True)
        self.env = {**os.environ, **GIT_ENV}
        self.git("init", "-q")
        self.write("docs/provenance/old.md", "history line\n")
        self.write("docs/provenance/retirements.d/L01.md", "| row |\n")
        self.write("frozen-paths.json", json.dumps({"v": 1, "frozen": [
            {"path": "docs/provenance/*", "kind": "history", "why": "frozen history",
             "except": ["docs/provenance/retirements.d/*"]},
            {"path": "frozen-paths.json", "kind": "policy", "why": "this list"}]}))
        self.authorise()
        self.assertEqual(self.run_script("record").returncode, 0)
        self.git("add", "frozen-paths.lock")

    def git(self, *a):
        return subprocess.run(["git", *a], cwd=self.repo, env=self.env, check=True, capture_output=True, text=True)

    def write(self, rel, text):
        p = self.repo / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text)
        self.git("add", rel)

    def authorise(self, *auths):
        self.write("frozen-authorisations.json", json.dumps({"v": 1, "authorisations": list(auths)}))

    def run_script(self, cmd):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), cmd, "--root", str(self.repo)], env=self.env,
                              capture_output=True, text=True)

    def assert_fails(self, text):
        r = self.run_script("check")
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        self.assertIn(text, r.stderr)

    def test_a_recorded_tree_passes_and_the_retirement_fragment_is_not_recorded(self):
        r = self.run_script("check")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("2 frozen files hold their recorded content", r.stdout)
        self.assertNotIn("retirements.d", (self.repo / "frozen-paths.lock").read_text())

    def test_a_changed_frozen_file_fails(self):
        self.write("docs/provenance/old.md", "rewritten\n")
        self.assert_fails("docs/provenance/old.md changed.")

    def test_a_rename_fails_on_both_paths(self):
        self.git("mv", "docs/provenance/old.md", "docs/provenance/renamed.md")
        r = self.run_script("check")
        self.assertEqual(r.returncode, 1)
        self.assertIn("docs/provenance/old.md recorded but not tracked", r.stderr)
        self.assertIn("docs/provenance/renamed.md not recorded", r.stderr)

    def test_a_change_to_the_frozen_list_itself_fails(self):
        self.write("frozen-paths.json", json.dumps({"v": 1, "frozen": [
            {"path": "frozen-paths.json", "kind": "policy", "why": "this list"}]}))
        self.assert_fails("frozen-paths.json changed.")

    def test_record_refuses_an_unauthorised_change(self):
        self.write("docs/provenance/old.md", "rewritten\n")
        r = self.run_script("record")
        self.assertEqual(r.returncode, 1)
        self.assertIn("refused: docs/provenance/old.md changed with no current authorisation", r.stderr)

    def test_an_authorised_change_is_recorded_with_its_authorisation_and_then_passes(self):
        self.authorise(AUTH)
        self.write("docs/provenance/old.md", "fixed line\n")
        self.assertEqual(self.run_script("record").returncode, 0)
        self.git("add", "frozen-paths.lock")
        self.assertIn("\tdocs/provenance/old.md\t" + AUTH["where"], (self.repo / "frozen-paths.lock").read_text())
        r = self.run_script("check")
        self.assertEqual(r.returncode, 0, r.stderr)

    def test_a_lock_line_citing_a_missing_authorisation_fails(self):
        self.authorise(AUTH)
        self.write("docs/provenance/old.md", "fixed line\n")
        self.run_script("record")
        self.git("add", "frozen-paths.lock")
        self.authorise()
        self.assert_fails("cites the authorisation %s, which is not in frozen-authorisations.json" % AUTH["where"])

    def test_an_authorisation_missing_a_field_fails(self):
        self.authorise(dict(AUTH, words=""))
        self.assert_fails("authorisation 0 lacks words")

    def test_an_expired_authorisation_does_not_let_record_through(self):
        self.authorise(dict(AUTH, until="2000-01-01"))
        self.write("docs/provenance/old.md", "late fix\n")
        self.assertEqual(self.run_script("record").returncode, 1)


class LegionFrozenListTests(unittest.TestCase):
    def test_legions_generated_entries_are_exactly_what_generate_py_writes_plus_the_library_lock(self):
        spec = importlib.util.spec_from_file_location("legion_generate", ROOT / "adapters" / "generate.py")
        gen = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(gen)
        outputs, _warnings = gen.generate(str(ROOT), gen.previous_catalog(str(ROOT)), None)
        rules = json.loads((ROOT / "frozen-paths.json").read_text())["frozen"]
        generated = {r["path"] for r in rules if r["kind"] == "generated"}
        self.assertEqual(generated, set(outputs) | {"adapters/plugin/library.lock.json"})

    def test_legions_frozen_files_hold_their_recorded_content(self):
        r = subprocess.run([sys.executable, "-I", str(SCRIPT), "check", "--root", str(ROOT)], capture_output=True,
                           text=True)
        self.assertEqual(r.returncode, 0, r.stderr)


if __name__ == "__main__":
    unittest.main()
